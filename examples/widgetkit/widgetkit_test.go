package widgetkit

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/randstev/vgoui/ui"
)

func open(t *testing.T, view func(u *ui.Ctx)) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(ui.Options{Width: 500, Height: 300}, view)
	t.Cleanup(tt.Close)
	return tt
}

func find(t *testing.T, tt *ui.Tester, s string) image.Rectangle {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q in\n%s", s, tt.Dump())
	}
	return r
}

func has(t *testing.T, tt *ui.Tester, want string) {
	t.Helper()
	if acc := tt.AccessTree(); !strings.Contains(acc, want) {
		t.Fatalf("no %s in\n%s", want, acc)
	}
}

func TestKnob(t *testing.T) {
	v := 50.0
	changes := 0
	tt := open(t, func(u *ui.Ctx) {
		u.Label("Volume")
		if Knob(u, "knob", &v, 0, 100, 1) {
			changes++
		}
	})
	has(t, tt, `slider "Volume" value="50" num=50`)
	tt.Key(ui.KeyTab, ui.Mods{})
	tt.Key(ui.KeyUp, ui.Mods{})
	tt.Key(ui.KeyRight, ui.Mods{})
	tt.Key(ui.KeyPageDown, ui.Mods{})
	if v != 42 || changes != 3 {
		t.Fatal(v, changes)
	}
	tt.Key(ui.KeyEnd, ui.Mods{})
	tt.Key(ui.KeyUp, ui.Mods{})
	if v != 100 {
		t.Fatal(v)
	}
	r := find(t, tt, "knob")
	c := r.Min.Add(r.Size().Div(2))
	tt.Drag(c.X, c.Y, c.X, c.Y+100) // down: half the range less
	if v != 50 {
		t.Fatal(v)
	}
	tt.Move(c.X, c.Y)
	tt.Wheel(-3)
	if v != 47 {
		t.Fatal(v)
	}
	has(t, tt, `slider "Volume" value="47" num=47 focused`)
}

func TestChips(t *testing.T) {
	on := []bool{false, true, false}
	names := []string{"One", "Two", "Three"}
	tt := open(t, func(u *ui.Ctx) { Chips(u, "chips", on, names) })
	has(t, tt, `checkbox "Two" checked 2/3`)
	tt.Click("One")
	if !on[0] {
		t.Fatal(on)
	}
	tt.Key(ui.KeyRight, ui.Mods{})
	tt.Key(ui.KeyRight, ui.Mods{})
	tt.Key(ui.KeySpace, ui.Mods{})
	if !on[2] {
		t.Fatal(on)
	}
	has(t, tt, `checkbox "Three" checked 3/3 focused`)
	// narrow, they go on below
	one := find(t, tt, "One")
	tt.Resize(120, 300)
	tt.Resize(121, 300)
	if three := find(t, tt, "Three"); three.Min.Y <= one.Min.Y {
		t.Fatal("not wrapped", three, one)
	}
}

func TestSwatches(t *testing.T) {
	sel := 0
	cols := []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {0, 0, 0, 255}, {255, 255, 255, 255}}
	names := []string{"Red", "Green", "Blue", "Black", "White"}
	tt := open(t, func(u *ui.Ctx) { Swatches(u, "sw", &sel, cols, names, 3) })
	tt.Click("Blue")
	if sel != 2 {
		t.Fatal(sel)
	}
	tt.Key(ui.KeyDown, ui.Mods{}) // under it is nothing
	if sel != 2 {
		t.Fatal(sel)
	}
	tt.Key(ui.KeyLeft, ui.Mods{})
	tt.Key(ui.KeyDown, ui.Mods{})
	if sel != 4 {
		t.Fatal(sel)
	}
	has(t, tt, `listitem "White" selected 5/5 focused`)
}

func TestRangeSlider(t *testing.T) {
	a, b := 20.0, 80.0
	tt := open(t, func(u *ui.Ctx) { RangeSlider(u, "range", &a, &b, 0, 100, 1) })
	r := find(t, tt, "range")
	y := r.Min.Y + r.Dy()/2
	x := func(v float64) int { return r.Min.X + 10 + int(v/100*float64(r.Dx()-20)) }
	tt.Drag(x(20), y, x(40), y)
	if a < 39 || a > 41 || b != 80 {
		t.Fatal(a, b)
	}
	tt.Drag(x(80), y, x(10), y) // not past the other
	if b != a {
		t.Fatal(a, b)
	}
	tt.Key(ui.KeyEnd, ui.Mods{}) // the one dragged last
	if b != 100 {
		t.Fatal(a, b)
	}
	tt.Key(ui.KeySpace, ui.Mods{})
	tt.Key(ui.KeyHome, ui.Mods{})
	if a != 0 {
		t.Fatal(a, b)
	}
	has(t, tt, `slider "From" value="0" num=0 1/2 focused`)
	has(t, tt, `group "range" value="0 – 100"`)
}

func TestStepper(t *testing.T) {
	v := 3
	tt := open(t, func(u *ui.Ctx) {
		u.Label("Guests")
		Stepper(u, "n", &v, 1, 5)
	})
	r := find(t, tt, "n")
	tt.ClickAt(r.Max.X-5, r.Min.Y+5)
	tt.ClickAt(r.Max.X-5, r.Min.Y+5)
	tt.ClickAt(r.Max.X-5, r.Min.Y+5) // not past 5
	if v != 5 {
		t.Fatal(v)
	}
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	tt.Key(ui.KeyDown, ui.Mods{})
	tt.Type("-")
	if v != 2 {
		t.Fatal(v)
	}
	tt.Type("+")
	has(t, tt, `spinner "Guests" value="3" num=3 focused`)
}

func TestSparkline(t *testing.T) {
	values := []float64{1, 5, 3, 9}
	at := -2
	tt := open(t, func(u *ui.Ctx) { at = Sparkline(u, "s", values, nil) })
	if at != -1 {
		t.Fatal(at)
	}
	r := find(t, tt, "s")
	tt.Move(r.Max.X-2, r.Min.Y+20)
	if at != 3 {
		t.Fatal(at)
	}
	tt.Move(400, 250)
	tt.Click("s")
	tt.Move(400, 250)
	tt.Key(ui.KeyHome, ui.Mods{})
	tt.Key(ui.KeyRight, ui.Mods{})
	if at != 1 {
		t.Fatal(at)
	}
	has(t, tt, `image "s" value="point 2 of 4: 5" focused`)
}

func TestProgressRing(t *testing.T) {
	f := 0.3
	tt := open(t, func(u *ui.Ctx) {
		u.Label("Upload")
		ProgressRing(u, "ring", f)
	})
	has(t, tt, `progressbar "Upload" value="30%" num=30`)
	f = -1
	tt.Resize(501, 300)
	if !strings.Contains(tt.AccessTree(), `progressbar "Upload"`) {
		t.Fatal(tt.AccessTree())
	}
}

func TestSearchField(t *testing.T) {
	var s, s2 string
	submitted, hovered := 0, false
	tt := open(t, func(u *ui.Ctx) {
		if _, ok := SearchField(u, "one", "Search", &s); ok {
			submitted++
		}
		hovered = u.Hovered()
		SearchField(u, "two", "Other", &s2)
	})
	tt.Click("text")
	tt.Type("abc")
	tt.Key(ui.KeyEnter, ui.Mods{})
	if s != "abc" || s2 != "" || submitted != 1 || !hovered {
		t.Fatal(s, s2, submitted, hovered)
	}
	has(t, tt, `edit "Search" value="abc" focused`)
	tt.Click("Clear")
	if s != "" || tt.Has("Clear") {
		t.Fatal(s)
	}
}

// Every widget right to left, in the dark, disabled: no panic, nothing
// takes input while disabled
func TestKitRTLDisabled(t *testing.T) {
	v, n, a, b, sel := 5.0, 2, 1.0, 3.0, 0
	on := []bool{true, false}
	s := ""
	off := false
	tt := open(t, func(u *ui.Ctx) {
		u.SetRTL(true)
		u.SetTheme(ui.DarkTheme())
		u.Enabled(!off).Col(func() {
			Knob(u, "k", &v, 0, 10, 1)
			Chips(u, "c", on, []string{"A", "B"})
			Swatches(u, "w", &sel, []color.NRGBA{{1, 2, 3, 255}, {4, 5, 6, 255}}, nil, 2)
			RangeSlider(u, "r", &a, &b, 0, 10, 1)
			Stepper(u, "s", &n, 0, 10)
			Sparkline(u, "p", []float64{1, 2}, nil)
			ProgressRing(u, "g", 0.5)
			SearchField(u, "f", "Find", &s)
		})
	})
	r := find(t, tt, "s")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5) // right to left the left button is "more"
	if n != 3 {
		t.Fatal(n)
	}
	off = true
	tt.Resize(502, 300)
	for range 10 {
		tt.Key(ui.KeyTab, ui.Mods{})
		tt.Key(ui.KeyRight, ui.Mods{})
	}
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	if v != 5 || n != 3 || sel != 0 || !on[0] || on[1] {
		t.Fatal(v, n, sel, on)
	}
	tt.Render()
}
