package ui

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// A goroutine brings its result by Post and Wake: the next pass shows it
func TestCorePostWake(t *testing.T) {
	text := "waiting"
	var tt *Tester
	tt = NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Label(text)
		if u.Button("Load") {
			go func() {
				Post(func() { text = "loaded"; u.Wake() })
			}()
		}
	})
	defer tt.Close()
	tt.Click("Load")
	deadline := time.Now().Add(2 * time.Second)
	for !tt.Has("loaded") && time.Now().Before(deadline) {
		tt.Settle()
		time.Sleep(time.Millisecond)
	}
	if !tt.Has("loaded") {
		t.Fatal(tt.Dump())
	}
}

// Many goroutines waking at once: no race, no lost wake
func TestCoreWakeMany(t *testing.T) {
	n := 0
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) { u.Labelf("%d", n) })
	defer tt.Close()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Post(func() { n++; tt.Ctx.Wake() })
		}()
	}
	wg.Wait()
	tt.Settle()
	tt.Settle()
	if !tt.Has("50") {
		t.Fatal(tt.Dump())
	}
}

// A view that asks for another run each time must not loop for ever
func TestCoreChangedEveryRun(t *testing.T) {
	runs := 0
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		runs++
		u.Changed()
		u.Label("x")
	})
	defer tt.Close()
	runs = 0
	tt.ClickAt(10, 10)
	if runs > 12 {
		t.Fatalf("%d runs for one event", runs)
	}
}

// Without CloseRequested the window closes by itself; with it, only by Close
func TestCoreClose(t *testing.T) {
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) { u.Label("a") })
	tt.RequestClose()
	select {
	case <-tt.Ctx.Done():
	default:
		t.Fatal("the window did not close")
	}
	tt.Ctx.Wake() // after the close: nothing happens
	tt.Settle()
	tt.Close() // twice: nothing happens

	asked, lose := 0, false
	tt = NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		if u.CloseRequested() {
			asked++
			lose = true
		}
		if lose && u.Button("Really") {
			u.Close()
		}
	})
	tt.RequestClose()
	select {
	case <-tt.Ctx.Done():
		t.Fatal("closed while view watches the close")
	default:
	}
	if asked != 1 {
		t.Fatalf("CloseRequested %d times", asked)
	}
	tt.Click("Really")
	tt.Settle()
	select {
	case <-tt.Ctx.Done():
	default:
		t.Fatal("Close in view did not close")
	}
	tt.Click("Really") // a closed window: no panic
}

// WakeIn called by every run of a clock does not pile up timers
func TestCoreWakeInClock(t *testing.T) {
	runs := 0
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		runs++
		u.Labelf("%d", runs)
		u.WakeIn(time.Hour)
		for i := 0; i < 3; i++ { // one line in a loop: the soonest
			u.WakeIn(time.Duration(i+1) * time.Minute)
		}
	})
	defer tt.Close()
	for i := 0; i < 20; i++ {
		tt.ClickAt(5, 5)
	}
	tt.Ctx.wakeMu.Lock()
	n := len(tt.Ctx.wakes)
	tt.Ctx.wakeMu.Unlock()
	if n != 2 {
		t.Fatalf("%d timers for two lines", n)
	}
}

// Ids: the same label in rows of a loop, by ID; a changed set of rows
// keeps the state of each row with its key
func TestCoreIDsFollowKeys(t *testing.T) {
	keys := []string{"a", "b", "c"}
	checked := map[string]bool{}
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		for _, k := range keys {
			u.PushIDString(k)
			b := checked[k]
			u.Row(func() {
				u.Label(k)
				if u.Checkbox("On", &b) {
					checked[k] = b
				}
			})
			u.PopID()
		}
	})
	defer tt.Close()
	r, ok := tt.Find("On")
	if !ok {
		t.Fatal(tt.Dump())
	}
	tt.ClickAt(r.Min.X+5, r.Min.Y+r.Dy()/2)
	if !checked["a"] || checked["b"] {
		t.Fatalf("%v", checked)
	}
	keys = []string{"c", "b", "a"}
	tt.ClickAt(1, 1)
	if !checked["a"] || checked["b"] || checked["c"] {
		t.Fatalf("%v", checked)
	}
}

// Every key and click over a busy window: nothing panics
func TestCoreKeysEverywhere(t *testing.T) {
	var s string
	var f float64 = 5
	var n int
	var b bool
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.TextBox("t", &s)
		u.Slider("s", &f, 0, 10, 1)
		u.Combo("c", &n, []string{"x", "y"})
		u.Checkbox("b", &b)
		u.Button("go")
	})
	defer tt.Close()
	for k := Key(0); k < 200; k++ {
		for _, m := range []Mods{{}, {Ctrl: true}, {Shift: true}, {Alt: true}, {Ctrl: true, Shift: true}} {
			tt.Key(k, m)
		}
		if k%10 == 0 {
			tt.Key(KeyTab, Mods{})
		}
	}
	tt.Key(KeyEsc, Mods{})
	_ = fmt.Sprint(s, f, n, b)
	if strings.Contains(tt.Dump(), "panic") {
		t.Fatal("panic")
	}
}

// An edit at many carets: the text and where each caret ends, against a
// plain string (the carets are shifted all at once, not one by one)
func TestCoreEditAllModel(t *testing.T) {
	ins := []string{"x", "", "\n", "ab\ncd", "\n\n", "é"}
	for seed := int64(1); seed <= 300; seed++ {
		r := rand.New(rand.NewSource(seed))
		text := strings.Repeat("abc de\nf\n\nghij\n", 1+r.Intn(4))
		d := NewTextDoc(text)
		// distinct offsets, as Pos
		offs := map[int]bool{}
		for k := 0; k < 1+r.Intn(12); k++ {
			offs[r.Intn(len(text)+1)] = true
		}
		var sorted []int
		for o := range offs {
			sorted = append(sorted, o)
		}
		slices.Sort(sorted)
		posOf := func(s string, o int) Pos {
			l := strings.Count(s[:o], "\n")
			return Pos{l, o - (strings.LastIndex(s[:o], "\n") + 1)}
		}
		var sels []Sel
		for _, o := range sorted {
			p := posOf(text, o)
			sels = append(sels, Sel{p, p})
		}
		r.Shuffle(len(sels), func(i, j int) { sels[i], sels[j] = sels[j], sels[i] })
		d.SetSelections(sels)
		got := d.Selections()
		s := ins[r.Intn(len(ins))]
		del := r.Intn(3) == 0 // or each takes the letter before it
		d.editAll(stepType, func(i int, sl Sel) (Pos, Pos, string) {
			if del {
				a := sl.Caret
				if a.Col > 0 {
					a.Col--
				}
				return a, sl.Caret, s
			}
			return sl.Caret, sl.Caret, s
		})
		// the model: from the last to the first
		model := text
		want := map[Pos]bool{}
		type e struct{ a, b int }
		var es []e
		for _, sl := range got {
			b := offsetOf(text, sl.Caret)
			a := b
			if del && sl.Caret.Col > 0 {
				a--
			}
			es = append(es, e{a, b})
		}
		slices.SortFunc(es, func(x, y e) int { return y.b - x.b })
		var ends []int
		last := len(text) + 1
		for _, x := range es {
			b := min(x.b, last)
			a := min(x.a, b)
			model = model[:a] + s + model[b:]
			for k := range ends {
				ends[k] += len(s) - (b - a)
			}
			ends = append(ends, a+len(s))
			last = a
		}
		for _, o := range ends {
			want[posOf(model, o)] = true
		}
		if d.Text() != model {
			t.Fatalf("seed %d: %q, want %q", seed, d.Text(), model)
		}
		for _, sl := range d.Selections() {
			if !want[sl.Caret] {
				t.Fatalf("seed %d: caret %v not in %v", seed, sl.Caret, want)
			}
		}
	}
}

// A word wider than the line is cut into pieces that fit, whole letters,
// quickly
func TestCoreWrapLongWord(t *testing.T) {
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {})
	defer tt.Close()
	c := tt.Ctx
	f := fontSpec{size: c.theme.FontSize}
	for _, word := range []string{
		strings.Repeat("abcdefghij", 50),
		strings.Repeat("👩‍👩‍👧éx", 60),
		strings.Repeat("Ж", 9000),
	} {
		t0 := time.Now()
		lines := c.wrap("start "+word+" end", 120, f)
		if d := time.Since(t0); d > 300*time.Millisecond {
			t.Errorf("%d bytes: %v", len(word), d)
		}
		if got := strings.Join(lines, ""); !strings.Contains(strings.ReplaceAll(got, " ", ""), strings.ReplaceAll(word, " ", "")) {
			t.Fatalf("pieces lost letters: %q", lines)
		}
		for _, l := range lines {
			if c.measure(l, f) > 121 && clusterStart(l, len(l)) != 0 {
				t.Errorf("%q is %v wide", l, c.measure(l, f))
			}
		}
		for i := 1; i < len(lines); i++ { // no piece starts inside a cluster of the word
			if r, _ := utf8.DecodeRuneInString(lines[i]); r == 0x301 || r == 0x200D {
				t.Errorf("piece %d starts with %U", i, r)
			}
		}
	}
}

// DrawImage of sizes that are no sizes: a picture of a pixel, no panic
func TestCoreDrawImageOddSizes(t *testing.T) {
	inf, nan := math.Inf(1), math.NaN()
	for _, v := range [][3]float64{{inf, 10, 1}, {10, inf, 1}, {nan, nan, nan}, {-5, 10, 2}, {10, 10, inf}, {1e300, 1e300, 1}} {
		img := DrawImage(v[0], v[1], v[2], func(p *Painter) {
			w, h := p.Size()
			p.Rect(0, 0, w, h, 2, color.NRGBA{255, 0, 0, 255})
			p.Text(0, 0, "x", color.NRGBA{0, 0, 0, 255})
		})
		if img.Bounds().Dx() < 1 || img.Bounds().Dx() > 1<<20 {
			t.Fatalf("%v: %v", v, img.Bounds())
		}
	}
}
