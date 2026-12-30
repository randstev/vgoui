package ui

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// edgeViews are views at the edges of what the widgets take: they must
// lay out, paint and take input without a panic
func edgeViews() map[string]func(u *Ctx) {
	var (
		f, nan      = 5.0, math.NaN()
		sel, neg    = 7, -3
		frac, frac2 = 3.5, -2.0
		b           bool
		s           string
		col         = color.NRGBA{1, 2, 3, 4}
		date        = time.Date(2024, 2, 29, 12, 0, 0, 0, time.UTC)
		open        = true
		empty       []string
		one         = []string{"only"}
	)
	return map[string]func(u *Ctx){
		"weights": func(u *Ctx) {
			u.Weight(-1).Button("neg")
			u.Weight(0).Button("zero")
			u.Weight(math.NaN()).Button("nan")
			u.Weight(1e300).Button("huge")
			u.Size(5000, 5000).Button("big")
			u.Size(-10, -10).Button("negsize")
			u.Padding(-5).Spacing(-5).Row(func() { u.Label("a"); u.Label("b") })
			u.Padding(10000).Col(func() { u.Label("c") })
		},
		"nested": func(u *Ctx) {
			var rec func(d int)
			rec = func(d int) {
				if d == 0 {
					u.Button("leaf")
					return
				}
				if d%2 == 0 {
					u.Row(func() { rec(d - 1) })
				} else {
					u.Weight(1).Col(func() { rec(d - 1) })
				}
			}
			rec(200)
		},
		"grid": func(u *Ctx) {
			u.Grid(3, []float64{1}, func() { u.Label("a") })
			u.Grid(2, []float64{1, -1, 5, 7}, func() {
				for range 7 {
					u.Button("x")
				}
			})
			u.Grid(0, nil, func() {})
			u.Grid(-4, []float64{-1, -1}, func() { u.Label("b"); u.Label("c") })
			u.Grid(3, []float64{0, 0, 0}, nil2)
		},
		"wrap": func(u *Ctx) {
			u.Wrap(func() {
				u.Size(2000, 0).Button("wide")
				u.Button("small")
				u.Size(2000, 0).Button("wide2")
			})
			u.Wrap(func() {})
		},
		"split": func(u *Ctx) {
			u.SplitH("h", &frac, func() { u.Label("l") }, func() { u.Label("r") })
			u.SplitV("v", &frac2, func() { u.Label("t") }, func() { u.Label("b") })
		},
		"choices": func(u *Ctx) {
			u.Tabs("t0", &sel, empty)
			u.Tabs("t1", &neg, one)
			u.Segments("s0", &sel, empty)
			u.Segments("s1", &neg, one)
			u.Combo("c0", &sel, empty)
			u.Combo("c1", &neg, one)
			u.Radio("r", &neg, 3)
			u.TabBar("tb0", &sel, empty)
			u.TabBar("tb1", &neg, one)
		},
		"numbers": func(u *Ctx) {
			u.Slider("s0", &f, 3, 3, 0)
			u.Slider("s1", &f, 10, 0, 1)
			u.Slider("s2", &nan, 0, 10, 0)
			u.Number("n0", &f, 3, 3, 0)
			u.Number("n1", &f, 10, 0, -1)
			u.Number("n2", &nan, 0, 10, 0.1)
			u.Number("n3", &f, math.Inf(-1), math.Inf(1), 1e-12)
			u.Progress(nan)
			u.Progress(7)
			u.Progress(-7)
		},
		"pickers": func(u *Ctx) {
			u.ColorButton("cb", &col)
			u.ColorPicker("cp", &col)
			u.DateButton("db", &date)
			u.Calendar("cal", &date)
		},
		"overlays": func(u *Ctx) {
			u.Button("tip")
			u.Tooltip("a tooltip that is much wider than the window, much much wider than the window")
			u.Popover("pop", &open, func() { u.Size(3000, 3000).Label("big popover") })
			u.ContextMenu("menu", func() { u.MenuItem("x", "") })
			u.Toast("a toast much wider than the window is, wider wider wider wider")
			u.Foldout("fold", &open, func() { u.Text(s) })
			u.Checkbox("check", &b)
		},
		"scroll": func(u *Ctx) {
			u.Scroll("sc", func() {
				for i := range 100 {
					u.ID(i, func() { u.Button("row") })
				}
			})
			u.ScrollXY("sxy", func() { u.Size(3000, 3000).Label("x") })
			u.List("l", 0, &neg, func(int) {})
			u.List("l2", 3, &sel, func(i int) { u.Label("r") })
		},
		"ids": func(u *Ctx) {
			u.PushID(1)
			u.PushID(2)
			u.Button("a")
			u.PopID()
			u.PopID()
			u.PopID()
			u.PopID()
			u.PushIDString("never popped")
			u.Button("a")
			u.Button("a")
			u.Button("a##2")
			u.Button("##")
			u.Button("")
		},
	}
}

func nil2() {}

func TestZZEdgesNoPanic(t *testing.T) {
	keys := []Key{KeyTab, KeyRight, KeyLeft, KeyUp, KeyDown, KeyHome, KeyEnd, KeyPageUp, KeyPageDown, KeyEnter, KeySpace, KeyEsc}
	for name, view := range edgeViews() {
		t.Run(name, func(t *testing.T) {
			for _, sz := range []image.Point{{400, 300}, {1, 1}, {0, 0}, {30, 2000}, {2000, 30}} {
				tt := NewTester(Options{Width: sz.X, Height: sz.Y, Dialogs: DialogsInside}, view)
				tt.Render()
				for i := range 40 {
					tt.ClickAt((i*37)%max(sz.X, 1), (i*53)%max(sz.Y, 1))
					tt.Key(keys[i%len(keys)], Mods{Shift: i%5 == 0, Ctrl: i%7 == 0})
					tt.Wheel(1 - 2*(i%2))
				}
				tt.Resize(0, 0)
				tt.Render()
				tt.Resize(1, 1)
				tt.Render()
				tt.Resize(sz.X+100, sz.Y+100)
				tt.Render()
				tt.Close()
			}
		})
	}
}

// A value the program left NaN has not changed: Slider and Number do not
// report a change in every run, and the number's text takes what is typed
func TestZZNaNValues(t *testing.T) {
	s, n := math.NaN(), math.NaN()
	sch, nch := 0, 0
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		if u.Slider("s", &s, 0, 10, 0) {
			sch++
		}
		if u.Number("n", &n, 0, 10, 1) {
			nch++
		}
	})
	defer tt.Close()
	tt.Move(5, 5)
	tt.Move(6, 6)
	if sch != 0 || nch != 0 {
		t.Fatalf("changes reported: slider %d, number %d", sch, nch)
	}
	r, _ := tt.Find("n")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Type("7")
	if n != 7 || nch != 1 {
		t.Fatalf("typed 7 over NaN: %v, %d changes", n, nch)
	}
}

// The text of a Number shows as many decimals as its step has
func TestZZNumberDecimals(t *testing.T) {
	q, d, third, big := 0.25, 0.1, 1.0/3, 1000.0
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Number("q", &q, 0, 10, 0.25)
		u.Number("d", &d, 0, 10, 0.1)
		u.Number("third", &third, 0, 10, 1.0/3)
		u.Number("big", &big, 0, 1e6, 100)
	})
	defer tt.Close()
	for _, want := range []string{"0.25", "0.1", "0.3333", "1000"} {
		if !tt.Has(want) {
			t.Errorf("no %q in\n%s", want, tt.Dump())
		}
	}
	r, _ := tt.Find("q")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	tt.Key(KeyUp, Mods{})
	tt.Key(KeyUp, Mods{})
	if q != 0.75 || !tt.Has("0.75") {
		t.Errorf("stepped to %v:\n%s", q, tt.Dump())
	}
}

// Tabs and Combo without names keep the choice under the keys
func TestZZEmptyChoices(t *testing.T) {
	tab, sel := 0, -1
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Tabs("tabs", &tab, nil)
		u.Combo("combo", &sel, nil)
	})
	defer tt.Close()
	tt.Click("tabs")
	for _, k := range []Key{KeyRight, KeyEnd, KeyLeft} {
		tt.Key(k, Mods{})
	}
	if tab != 0 {
		t.Errorf("tabs: %d", tab)
	}
	tt.Click("combo")
	for _, k := range []Key{KeyDown, KeyEnter, KeyDown, KeyEnd, KeyUp, KeySpace, KeyEnter} {
		tt.Key(k, Mods{})
	}
	if sel != -1 {
		t.Errorf("combo: %d", sel)
	}
}

// Submenus deeper than the menus keep track of: shown, not opened, no
// panic; nor in the system's bar
func TestZZDeepMenus(t *testing.T) {
	view := func(u *Ctx) {
		u.MenuBar(func() {
			u.Menu("&File", func() {
				var rec func(d int)
				rec = func(d int) {
					if d == 12 {
						u.MenuItem("Deep", "")
						u.MenuCheck("Deeper", "", new(bool))
						return
					}
					u.Menu("Sub"+strconv.Itoa(d), func() { rec(d + 1) })
				}
				rec(0)
			})
		})
	}
	tt := NewTester(Options{Width: 1400, Height: 600, Menus: MenuInWindow}, view)
	tt.Key(KeyF, Mods{Alt: true})
	for range 14 {
		tt.Key(KeyRight, Mods{})
	}
	tt.Key(KeyEnter, Mods{})
	for i := range 14 { // and by the pointer
		if r, ok := tt.Find("Sub" + strconv.Itoa(i)); ok {
			tt.Move(r.Min.X+5, r.Min.Y+5)
			tt.ClickAt(r.Min.X+5, r.Min.Y+5)
		}
	}
	if !tt.Has("Sub7") || tt.Has("Sub8") {
		t.Error(tt.Dump())
	}
	tt.Close()

	var bar []*platform.NativeMenu
	nativeMenus, setNativeBar = true, func(_ string, m []*platform.NativeMenu) bool { bar = m; return true }
	defer func() { nativeMenus, setNativeBar = false, platform.SetNativeMenuBar }()
	tt = NewTester(Options{Width: 300, Height: 200}, view)
	defer tt.Close()
	if len(bar) != 1 {
		t.Fatal(bar)
	}
}

// The keys move the handle of a split from where it is shown, and tell a
// change only when there was one
func TestZZSplitKeys(t *testing.T) {
	frac, changes := 3.5, 0
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		if u.SplitH("split", &frac, func() { u.Label("L") }, func() { u.Label("R") }) {
			changes++
		}
	})
	defer tt.Close()
	tt.Click("split")
	tt.Key(KeyLeft, Mods{})
	if frac != 0.95 || changes != 1 {
		t.Fatalf("from 3.5 left: %v, %d changes", frac, changes)
	}
	tt.Key(KeyRight, Mods{})
	if frac != 0.95 || changes != 1 {
		t.Fatalf("right at the end: %v, %d changes", frac, changes)
	}
	frac = -1
	tt.Key(KeyRight, Mods{})
	if math.Abs(frac-0.05) > 1e-9 {
		t.Fatalf("from -1 right: %v", frac)
	}
}

// A focused widget that is disabled loses the focus: it takes no keys
func TestZZDisabledLosesFocus(t *testing.T) {
	v, n, on := 5.0, 5.0, true
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Enabled(on).Slider("s", &v, 0, 10, 1)
		u.Enabled(on).Number("n", &n, 0, 10, 1)
	})
	defer tt.Close()
	tt.Click("s")
	on = false
	tt.Move(2, 2)
	tt.Key(KeyRight, Mods{})
	if v != 5 {
		t.Errorf("a disabled slider took a key: %v", v)
	}
	on = true
	tt.Move(3, 3)
	r, _ := tt.Find("n")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	on = false
	tt.Move(2, 2)
	tt.Key(KeyUp, Mods{})
	tt.Type("9")
	if n != 5 {
		t.Errorf("a disabled number took a key: %v", n)
	}
	if tt.Ctx.focus != 0 {
		t.Error("the focus stayed")
	}
}

// What is zero in a theme comes back zero when read over another theme
func TestZZThemeJSONZeros(t *testing.T) {
	th := DarkTheme()
	th.BlinkMs, th.Radius, th.Padding, th.Spacing, th.TooltipMs = 0, 0, 0, 0, 0
	th.Border = color.NRGBA{}
	b, err := json.Marshal(th)
	if err != nil {
		t.Fatal(err)
	}
	back := LightTheme()
	back.Palette[0] = color.NRGBA{1, 2, 3, 255}
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back != th {
		t.Fatalf("%s", b)
	}
	for _, bad := range []string{`[]`, `{"Accent":5}`, `{"FontSize":"x"}`, `{"Styles":{"Button":{"Radius":"a"}}}`, `{"Palette":"x"}`} {
		was := LightTheme()
		got := was
		if err := json.Unmarshal([]byte(bad), &got); err == nil || got != was {
			t.Errorf("%s: %v, the theme changed: %v", bad, err, got != was)
		}
	}
}

// HSV and hex give back the colour they were made of
func TestZZColorRoundTrip(t *testing.T) {
	for r := 0; r < 256; r += 3 {
		for g := 0; g < 256; g += 5 {
			for b := 0; b < 256; b += 7 {
				c := color.NRGBA{uint8(r), uint8(g), uint8(b), uint8(r ^ g)}
				o := c
				o.A = 255
				if back := HSV(ToHSV(o)); back != o {
					t.Fatalf("HSV: %v -> %v", o, back)
				}
				if v, ok := parseHex(hexOf(c)); !ok || v != c {
					t.Fatalf("hex: %v -> %v", c, v)
				}
			}
		}
	}
	// the alpha strip keeps the colour, also of a grey
	for _, col := range []color.NRGBA{{200, 100, 50, 255}, {128, 128, 128, 255}, {0, 0, 0, 255}} {
		want := col
		tt := NewTester(Options{Width: 400, Height: 400}, func(u *Ctx) { u.ColorPicker("cp", &col) })
		r, _ := tt.Find("alpha")
		tt.ClickAt(r.Min.X+r.Dx()/2, r.Min.Y+5)
		tt.Close()
		if col.R != want.R || col.G != want.G || col.B != want.B || col.A == 255 {
			t.Errorf("%v -> %v", want, col)
		}
	}
}

// The calendar turns over the ends of months and years, and picks the
// 29th of February with the time of the day kept
func TestZZCalendarMonths(t *testing.T) {
	d := time.Date(2024, 1, 31, 10, 30, 0, 0, time.UTC)
	tt := NewTester(Options{Width: 400, Height: 400}, func(u *Ctx) { u.Calendar("cal", &d) })
	defer tt.Close()
	tt.Click(texts.NextMonth)
	if !tt.Has(texts.Months[1] + " 2024") {
		t.Fatal(tt.Dump())
	}
	tt.Click("2024-02-29")
	if d != time.Date(2024, 2, 29, 10, 30, 0, 0, time.UTC) {
		t.Fatal(d)
	}
	for range 11 {
		tt.Click(texts.NextMonth)
	}
	if !tt.Has(texts.Months[0] + " 2025") {
		t.Fatal(tt.Dump())
	}
	for range 13 {
		tt.Click(texts.PreviousMonth)
	}
	if !tt.Has(texts.Months[11] + " 2023") {
		t.Fatal(tt.Dump())
	}
	// a day whose midnight a change of the clocks skips
	if loc, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		d2 := time.Date(2018, 11, 3, 12, 0, 0, 0, loc)
		t2 := NewTester(Options{Width: 400, Height: 400}, func(u *Ctx) { u.Calendar("cal", &d2) })
		defer t2.Close()
		t2.Click("2018-11-04")
		if d2.Day() != 4 || d2.Hour() != 12 {
			t.Log(t2.Dump())
			t.Fatal(d2)
		}
		if strings.Count(t2.Dump(), `"2018-11-04"`) != 1 {
			t.Fatal(t2.Dump())
		}
	}
}

// Content that shrinks brings a scrolled area back into its range
func TestZZScrollShrinks(t *testing.T) {
	n := 100
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Scroll("sc", func() {
			for i := range n {
				u.ID(i, func() { u.Button("row") })
			}
		})
	})
	defer tt.Close()
	tt.Move(50, 50)
	for range 50 {
		tt.Wheel(-1)
	}
	n = 3
	tt.Move(51, 51)
	tt.Move(52, 52)
	r, _ := tt.Find("row")
	if r.Min.Y != tt.Ctx.theme.Padding {
		t.Fatalf("the first row at %v", r)
	}
}

// Two widgets of one label are two widgets; "##" tells them apart by
// what is not shown
func TestZZSameLabels(t *testing.T) {
	a, b, c := false, false, false
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Checkbox("On", &a)
		u.Checkbox("On", &b)
		u.Checkbox("On##2", &c)
	})
	defer tt.Close()
	r, _ := tt.Find("On##2")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	if a || b || !c {
		t.Fatal(a, b, c)
	}
	var boxes []image.Rectangle
	for i := range tt.Ctx.shown.nodes {
		if n := &tt.Ctx.shown.nodes[i]; n.kind == kCheck {
			boxes = append(boxes, n.r)
		}
	}
	tt.ClickAt(boxes[1].Min.X+5, boxes[1].Min.Y+5)
	if a || !b || !c {
		t.Fatal(a, b, c)
	}
}

// A grid with fewer weights or children than columns places what it has
// inside itself
func TestZZGridShort(t *testing.T) {
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Grid(3, []float64{1}, func() {
			u.Label("a")
			u.Label("b")
			u.Label("c")
			u.Label("d")
		})
		u.Grid(2, []float64{-1, 1, 5}, func() { u.Label("e"); u.Label("f") })
	})
	defer tt.Close()
	for _, s := range []string{"a", "b", "c", "d", "e", "f"} {
		r, ok := tt.Find(s)
		if !ok || !r.In(image.Rect(0, 0, 400, 300)) {
			t.Errorf("%s at %v", s, r)
		}
	}
	ra, _ := tt.Find("a")
	rb, _ := tt.Find("b")
	if rb.Min.X < 300 || ra.Max.X > rb.Min.X {
		t.Errorf("the first column grows: a %v, b %v", ra, rb)
	}
}

// Focus on a disabled widget gives it nothing, and runs view no more
func TestZZFocusDisabled(t *testing.T) {
	runs := 0
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		runs++
		u.Enabled(false).Button("grey")
		u.Focus()
	})
	defer tt.Close()
	runs = 0
	tt.Key(KeyA, Mods{})
	if tt.Ctx.focus != 0 || runs > 1 {
		t.Fatalf("focus %x, %d runs", tt.Ctx.focus, runs)
	}
}

// Ctrl+PageUp and PageDown from no tab chosen go to the last and the first
func TestZZPageKeysNone(t *testing.T) {
	for _, c := range []struct {
		sel  int
		key  Key
		want int
	}{{-1, KeyPageDown, 0}, {-1, KeyPageUp, 2}, {-7, KeyPageUp, 2}, {9, KeyPageDown, 0}, {0, KeyPageUp, 2}, {2, KeyPageDown, 0}} {
		sel := c.sel
		tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) { u.TabBar("docs", &sel, []string{"a", "b", "c"}) })
		tt.Key(c.key, Mods{Ctrl: true})
		tt.Close()
		if sel != c.want {
			t.Errorf("from %d: %d, not %d", c.sel, sel, c.want)
		}
	}
}

// A split at NaN is shown halfway, and its keys move it from there
func TestSplitNaN(t *testing.T) {
	frac := math.NaN()
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		u.SplitH("s", &frac, func() { u.Label("left") }, func() { u.Label("right") })
	})
	defer tt.Close()
	r, ok := tt.Find("right")
	if !ok || r.Min.X < 150 || r.Min.X > 250 {
		t.Fatalf("right at %v\n%s", r, tt.Dump())
	}
	for _, n := range tt.Ctx.shown.nodes {
		if n.kind == kSplit {
			tt.Ctx.focus = n.id
		}
	}
	tt.Key(KeyRight, Mods{})
	if math.Abs(frac-0.55) > 1e-9 {
		t.Fatalf("frac %v", frac)
	}
}

// Number shows the decimals of a step finer than a billionth, too
func TestNumberTinyStep(t *testing.T) {
	v := 0.5
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) { u.Number("n", &v, 0, 1, 1e-10) })
	defer tt.Close()
	if !tt.Has("0.5000000000") {
		t.Fatal(tt.Dump())
	}
}
