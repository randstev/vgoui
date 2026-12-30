package ui

import (
	"image"
	"testing"
)

// A press on a tab does not frame it; the keys do, and only the chosen tab
func TestFocusRing(t *testing.T) {
	sel := 0
	tt := NewTester(Options{Width: 400, Height: 100}, func(u *Ctx) {
		u.Tabs("tabs", &sel, []string{"One", "Two", "Three"})
	})
	defer tt.Close()
	tt.Render()
	row, ok := tt.Find("tabs")
	if !ok {
		t.Fatal(tt.Dump())
	}
	accent := func() image.Rectangle { // where the accent's colour is on the top line
		img := tt.Render()
		a := tt.Ctx.theme.Accent
		var r image.Rectangle
		for x := row.Min.X; x < row.Max.X; x++ {
			if c := img.RGBAAt(x, row.Min.Y); c.R == a.R && c.G == a.G && c.B == a.B {
				r = r.Union(image.Rect(x, row.Min.Y, x+1, row.Min.Y+1))
			}
		}
		return r
	}
	tt.Click("Two")
	if r := accent(); sel != 1 || !r.Empty() {
		t.Fatalf("framed after a click: %v", r)
	}
	tt.Key(KeyRight, Mods{})
	three, _ := tt.Find("Three")
	if r := accent(); sel != 2 || r.Empty() || r.Min.X < three.Min.X-1 || r.Max.X > three.Max.X+1 {
		t.Fatalf("the frame %v of the tab %d at %v", r, sel, three)
	}
	tt.Click("One")
	if r := accent(); !r.Empty() {
		t.Fatalf("framed after a click again: %v", r)
	}
}

// In a dialog the button that Enter presses is always seen
func TestFocusRingDialog(t *testing.T) {
	open := false
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		if u.Button("Ask") {
			open = true
		}
		u.Confirm("c", "Question", "Really?", "Yes", "No", &open)
	})
	defer tt.Close()
	tt.Click("Ask")
	img := tt.Render()
	r, _ := tt.Find("Yes")
	a := tt.Ctx.theme.Accent
	if c := img.RGBAAt(r.Min.X+r.Dx()/2, r.Min.Y); c.R != a.R || c.G != a.G || c.B != a.B {
		t.Fatalf("the frame of the button is %v", c)
	}
}
