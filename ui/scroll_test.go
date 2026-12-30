package ui

import "testing"

// A touchpad tells pixels: a list goes by as many; what counts notches
// gets them
func TestScrollPixels(t *testing.T) {
	var sel int
	var in CanvasInput
	v := 10.0
	notches, parts, zoom := 0, 0.0, 1.0
	tt := NewTester(Options{Width: 400, Height: 400}, func(u *Ctx) {
		u.Size(0, 100).List("list", 1000, &sel, func(i int) { u.Labelf("row %d", i) })
		u.Number("n", &v, 0, 100, 1)
		_, in = u.Size(0, 100).Canvas("c")
		notches += in.Wheel
		parts += in.WheelFine
		zoom *= in.Pinch
	})
	defer tt.Close()
	over := func(id string) {
		r, ok := tt.Find(id)
		if !ok {
			t.Fatal("no", id)
		}
		tt.Move(r.Min.X+10, r.Min.Y+10)
	}
	row := func() int {
		r, ok := tt.Find("row 3")
		if !ok {
			t.Fatal(tt.Dump())
		}
		return r.Min.Y
	}
	over("list")
	y := row()
	tt.Ctx.mouseScroll(0, -7)
	tt.Ctx.mouseScroll(0, -6)
	if d := y - row(); d != 13 {
		t.Errorf("by %d", d)
	}
	over("n")
	for range 4 {
		tt.Ctx.mouseScroll(0, scrollNotch/2)
	}
	if v != 12 {
		t.Errorf("the number %v", v)
	}
	over("c")
	notches, parts = 0, 0
	tt.Ctx.mouseScroll(0, scrollNotch)
	if notches != 1 || parts != 1 {
		t.Errorf("%d notches, %v", notches, parts)
	}
	zoom = 1
	tt.Ctx.magnify(1.5)
	if zoom != 1.5 {
		t.Errorf("zoomed by %v", zoom)
	}
}
