package ui

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// A clock asks WakeIn in every run of view: the runs an event makes must
// not leave more and more timers behind
func TestWakeInDoesNotPileUp(t *testing.T) {
	tt := NewTester(Options{}, func(u *Ctx) {
		u.Label("x")
		u.WakeIn(40 * time.Millisecond)
	})
	defer tt.Close()
	for i := range 200 {
		tt.Move(10+i, 20)
	}
	if n := len(tt.Ctx.wakes); n != 1 {
		t.Fatalf("%d timers", n)
	}
	runs := tt.Ctx.stats.Runs
	for range 20 {
		time.Sleep(10 * time.Millisecond)
		tt.Settle()
	}
	if n := tt.Ctx.stats.Runs - runs; n < 2 || n > 6 {
		t.Fatalf("%d runs in 200 ms, want about 5", n)
	}
}

func TestCloseAfterQuestion(t *testing.T) {
	ask := false
	tt := NewTester(Options{Title: "a"}, func(u *Ctx) {
		u.SetTitle("b")
		if u.CloseRequested() {
			ask = true
		}
		if u.Confirm("c", "Close?", "Really?", "Yes", "No", &ask) == DialogAccept {
			u.Close()
		}
	})
	if tt.Title() != "b" {
		t.Error("no title")
	}
	if tt.RequestClose() || !tt.Has("Really?") {
		t.Fatal("no question")
	}
	tt.Click("No")
	if ask {
		t.Fatal("the question stayed")
	}
	tt.RequestClose()
	tt.Click("Yes")
	tt.Settle()
	select {
	case <-tt.Ctx.Done():
	default:
		t.Fatal("not closed")
	}
	if !tt.w.Closed() {
		t.Fatal("the window stayed")
	}
}

func TestFileDialogs(t *testing.T) {
	var got []string
	tt := NewTester(Options{}, func(u *Ctx) {
		if u.Button("Open") {
			u.OpenFile(FileDialog{Title: "x", Multiple: true, Filters: []FileFilter{{"Text", []string{"*.txt"}}}},
				func(p []string, err error) { got = append(p, "open") })
		}
		if u.Button("Save") {
			u.SaveFile(FileDialog{}, func(p string, err error) { got = []string{p, "save"} })
		}
		if u.Button("Folder") {
			u.SelectFolder(FileDialog{}, func(p string, err error) { got = []string{p, "folder"} })
		}
		u.Label(strings.Join(got, " "))
	})
	defer tt.Close()
	for _, x := range []struct {
		button string
		answer []string
		want   string
	}{
		{"Open", []string{"a", "b"}, "a b open"}, {"Open", nil, "open"},
		{"Save", []string{"c"}, "c save"}, {"Save", nil, " save"}, {"Folder", []string{"d"}, "d folder"},
	} {
		if x.answer != nil {
			tt.Answer(x.answer...)
		}
		tt.Click(x.button)
		tt.Settle()
		if strings.Join(got, " ") != x.want {
			t.Errorf("%s: %q, want %q", x.button, got, x.want)
		}
	}
	if !tt.Has("d folder") {
		t.Error("view did not run after the answer")
	}
}

func TestMinimizeRequested(t *testing.T) {
	watch, hide := false, true
	asked := 0
	tt := NewTester(Options{}, func(u *Ctx) {
		if watch && u.MinimizeRequested() {
			asked++
			if hide {
				u.Hide()
			} else {
				u.Minimize()
			}
		}
	})
	defer tt.Close()
	if !tt.RequestMinimize() || !tt.w.Minimized() {
		t.Error("not minimized by itself")
	}
	tt.Ctx.Show()
	if tt.w.Minimized() {
		t.Error("Show left it minimized")
	}
	watch = true
	tt.Ctx.Wake()
	tt.Settle()
	if tt.RequestMinimize() || tt.w.Minimized() || tt.w.Visible() || asked != 1 {
		t.Errorf("not hidden, asked %d times", asked)
	}
	tt.Ctx.Show()
	tt.Settle()
	if !tt.w.Visible() || asked != 1 {
		t.Errorf("hidden again, asked %d times", asked)
	}
	hide = false
	tt.RequestMinimize()
	if !tt.w.Minimized() || !tt.w.Visible() || asked != 2 {
		t.Error("view did not minimize it")
	}
}

func TestTesterSystem(t *testing.T) {
	platform.SetHeadless()
	n := 0
	tt := NewTester(Options{SystemTheme: true}, func(u *Ctx) {})
	defer tt.Close()
	tr, err := NewTray(nil, "t")
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	tr.OnClick(func() { n++ })
	tr.SetMenu(TrayItem{Text: "Quit", OnClick: func() { n += 10 }})
	Notify("a", "b", func() { n += 100 })
	OpenURL("http://x")
	if !tt.TrayClick() || !tt.TrayPick("Quit") {
		t.Error("no tray")
	}
	if a, b := tt.Notification(true); a != "a" || b != "b" || n != 111 {
		t.Error("no notification", n)
	}
	if o := tt.Opened(); len(o) == 0 || o[len(o)-1] != "http://x" {
		t.Error("not opened")
	}
	tt.SystemDark(true)
	tt.Settle()
	if !tt.Ctx.Theme().Dark {
		t.Error("not dark")
	}
	tt.SystemDark(false)
	if KeepAwake(true) != nil || !platform.Headless.Awake || RevealFile("f") != nil || SystemLanguage() == "" {
		t.Error("system")
	}
	KeepAwake(false)
}

// What each call of the painter draws is where it should be
func TestPainterShapes(t *testing.T) {
	red := color.NRGBA{255, 0, 0, 255}
	pic := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(pic.Pix); i += 4 {
		pic.Pix[i], pic.Pix[i+3] = 255, 255
	}
	for _, x := range []struct {
		name    string
		f       func(p *Painter)
		in, out [2]int // a point drawn, a point not
	}{
		{"Rect", func(p *Painter) { p.Rect(10, 10, 20, 20, 0, red) }, [2]int{20, 20}, [2]int{32, 20}},
		{"Rect round", func(p *Painter) { p.Rect(10, 10, 20, 20, 8, red) }, [2]int{20, 20}, [2]int{10, 10}},
		{"StrokeRect", func(p *Painter) { p.StrokeRect(10, 10, 20, 20, 0, 2, red) }, [2]int{10, 20}, [2]int{20, 20}},
		{"StrokeRect turned", func(p *Painter) { p.Translate(50, 50); p.Rotate(0.785398); p.StrokeRect(-20, -20, 40, 40, 5, 4, red) }, [2]int{50, 50 - 28 + 3}, [2]int{50, 50}},
		{"Circle", func(p *Painter) { p.Circle(50, 50, 20, red) }, [2]int{50, 65}, [2]int{65, 65}},
		{"Circle squeezed", func(p *Painter) { p.Scale(1, 0.5); p.Circle(50, 50, 20, red) }, [2]int{65, 25}, [2]int{50, 40}},
		{"StrokeCircle", func(p *Painter) { p.StrokeCircle(50, 50, 20, 4, red) }, [2]int{70, 50}, [2]int{50, 50}},
		{"Line", func(p *Painter) { p.Line(10, 10, 60, 60, 4, red) }, [2]int{30, 30}, [2]int{30, 40}},
		{"DashLine", func(p *Painter) { p.DashLine(10, 50, 90, 50, 4, 10, red) }, [2]int{14, 50}, [2]int{25, 50}},
		{"Polyline", func(p *Painter) { p.Polyline(4, red, 10, 10, 50, 10, 50, 60) }, [2]int{50, 40}, [2]int{30, 30}},
		{"Polygon", func(p *Painter) { p.Polygon(red, 10, 10, 60, 10, 10, 60) }, [2]int{20, 20}, [2]int{50, 50}},
		{"Arc", func(p *Painter) { p.Arc(50, 50, 20, 0, 3.14159, 4, red) }, [2]int{50, 70}, [2]int{50, 30}},
		{"Gradient", func(p *Painter) { p.Gradient(10, 10, 50, 50, red, red, true) }, [2]int{30, 30}, [2]int{70, 30}},
		{"Image", func(p *Painter) { p.Image(pic, 10, 10, 40, 40) }, [2]int{30, 30}, [2]int{60, 30}},
		{"ImagePixels", func(p *Painter) { p.ImagePixels(pic, 10, 10, 40, 40) }, [2]int{30, 30}, [2]int{60, 30}},
		{"Clip", func(p *Painter) { p.Clip(0, 0, 30, 100); p.Rect(10, 10, 50, 50, 0, red) }, [2]int{20, 20}, [2]int{40, 20}},
		{"Restore", func(p *Painter) { p.Save(); p.Translate(40, 0); p.Restore(); p.Rect(10, 10, 20, 20, 0, red) }, [2]int{20, 20}, [2]int{60, 20}},
		{"FillEvenOdd", func(p *Painter) {
			var t Path
			t.Circle(50, 50, 40)
			t.Circle(50, 50, 20)
			p.FillEvenOdd(&t, red)
		}, [2]int{80, 50}, [2]int{50, 50}},
		{"Path.Arc", func(p *Painter) {
			var t Path
			t.Rect(0, 0, 5, 5)
			t.Reset()
			t.MoveTo(50, 50)
			t.Arc(50, 50, 30, 0, 1.5708)
			t.Close()
			p.Fill(&t, red)
		}, [2]int{60, 60}, [2]int{3, 3}},
	} {
		img := DrawImage(100, 100, 1, x.f)
		if c := img.RGBAAt(x.in[0], x.in[1]); c.R < 200 || c.A < 200 {
			t.Errorf("%s: not drawn at %v: %v", x.name, x.in, c)
		}
		if c := img.RGBAAt(x.out[0], x.out[1]); c.A > 20 {
			t.Errorf("%s: drawn at %v: %v", x.name, x.out, c)
		}
	}
	// the text: where TextIn puts it
	mid := func(a Align) int {
		img := DrawImage(200, 30, 1, func(p *Painter) {
			if w, h := p.MeasureText("Hi", Bold, 14); w <= 0 || h <= 0 {
				t.Error("no size of a text")
			}
			p.TextIn(0, 0, 200, 30, "Hi", red, a)
		})
		sum, n := 0, 0
		for x := range 200 {
			for y := range 30 {
				if img.RGBAAt(x, y).A > 100 {
					sum, n = sum+x, n+1
				}
			}
		}
		return sum / max(n, 1)
	}
	if l, c, r := mid(AlignStart), mid(AlignCenter), mid(AlignEnd); l > 20 || c < 90 || c > 110 || r < 180 {
		t.Error("TextIn at", l, c, r)
	}
}

func TestLayoutOfParts(t *testing.T) {
	frac, sel, pad := 0.25, 0, 0
	tt := NewTester(Options{Width: 408, Height: 200}, func(u *Ctx) {
		u.WindowPadding(pad)
		u.SplitH("split", &frac, func() {
			u.Group("Title", func() {
				u.Canvas("left")
				u.SetCursor(CursorCross)
			})
		}, func() {
			u.TabBar("bar", &sel, []string{"one", "two", "three"})
			u.IconLabel(IconBell)
			u.Canvas("right")
		})
	})
	defer tt.Close()
	l, ok1 := tt.Find("left")
	r, ok2 := tt.Find("right")
	if !ok1 || !ok2 || l.Dx() > 100 || r.Dx() < 290 || l.Min.Y < 20 {
		t.Fatal(l, r, tt.Dump())
	}
	tt.Move(l.Min.X+5, l.Min.Y+5)
	if tt.w.Cursor() != platform.MouseCursorCross {
		t.Error("the cursor")
	}
	for _, want := range []int{1, 2, 0} { // Ctrl+PgDn goes round
		tt.Key(KeyPageDown, Mods{Ctrl: true})
		if sel != want {
			t.Fatal("tab", sel)
		}
	}
	tt.Key(KeyPageUp, Mods{Ctrl: true})
	if sel != 2 {
		t.Fatal("tab", sel)
	}
	if a, b := tt.Render(), tt.Redraw(); !bytes.Equal(a.Pix, b.Pix) {
		t.Error("the picture is not whole")
	}
}

func TestEditorMoves(t *testing.T) {
	d := NewTextDoc("one two\nthree")
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		u.Editor("e", d, &EditorOptions{Highlight: func(int, string) []Span { return []Span{{0, 3, color.NRGBA{255, 0, 0, 255}, Bold}} }})
		u.Focus()
	})
	defer tt.Close()
	d.Select(Pos{}, Pos{})
	ctrl := Mods{Ctrl: true}
	at := func(want Pos) {
		t.Helper()
		if _, c := d.Selection(); c != want {
			t.Fatalf("at %v, want %v", c, want)
		}
	}
	tt.Key(KeyRight, ctrl)
	at(Pos{0, 3})
	tt.Key(KeyRight, ctrl)
	tt.Key(KeyRight, ctrl)
	if _, c := d.Selection(); c.Line != 1 {
		t.Fatal(c)
	}
	d.Select(Pos{1, 0}, Pos{1, 0})
	tt.Key(KeyLeft, Mods{})
	at(Pos{0, 7})
	tt.Key(KeyRight, Mods{})
	at(Pos{1, 0})
	tt.Key(KeyLeft, ctrl)
	tt.Key(KeyLeft, ctrl)
	at(Pos{0, 4})
	tt.Key(KeyDelete, ctrl)
	if d.Line(0) != "one " {
		t.Fatalf("%q", d.Line(0))
	}
	tt.Render()
}

func TestTexts(t *testing.T) {
	defer SetTexts(TextsFor("en-US"))
	SetTexts(TextsFor("ru_RU"))
	open, name := true, ""
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC) // a Sunday
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) {
		u.Calendar("c", &day)
		u.Prompt("p", "Имя", "Имя:", &name, &open)
	})
	defer tt.Close()
	if !tt.Has("Март 2026") || !tt.Has("Отмена") {
		t.Fatal(tt.Dump())
	}
	mon, _ := tt.Find("Пн")
	sun, _ := tt.Find("Вс")
	first, _ := tt.Find("2026-03-01")
	if mon.Min.X > sun.Min.X || first.Min.X > sun.Max.X || first.Max.X < sun.Min.X {
		t.Error("the days of the week", mon, sun, first)
	}
	us := TextsFor("de") // English for what is not known
	us.FirstDay = time.Sunday
	SetTexts(us)
	tt.Click("Отмена")
	tt.Ctx.Wake()
	tt.Settle()
	sun, _ = tt.Find("Su")
	first, _ = tt.Find("2026-03-01")
	if !tt.Has("March 2026") || first.Min.X > sun.Max.X || sun.Min.X > first.Max.X {
		t.Error("from Sunday", sun, first, tt.Dump())
	}
}
