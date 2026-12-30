package ui

import (
	"image"
	"image/color"
	"testing"
)

// An underlay is a hole in the window's own picture, with what is drawn over
// it later; another surface in the same place draws nothing.
func TestUnderlay(t *testing.T) {
	red, half := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 128}
	surface, keep := uintptr(7), &struct{ x int }{}
	tt := NewTester(Options{Width: 300, Height: 200, Zoom: 2}, func(u *Ctx) {
		p, _ := u.Canvas("c")
		w, h := p.Size()
		p.Rect(0, 0, w, h, 0, red)
		if surface != 0 {
			p.Underlay(Underlay{surface, keep}, 10, 10, 20, 10)
		}
		p.Rect(10, 10, 5, 5, 0, half)
	})
	defer tt.Close()
	tt.Render()
	tt.AllowUnderlays(true)
	tt.Ctx.Wake()
	tt.Settle()
	tt.Render()
	if len(tt.ShownUnderlays()) != 1 {
		t.Fatal("there is no underlay")
	}
	o := tt.ShownUnderlays()[0].Rect.Min.Sub(image.Pt(20, 20)) // the canvas
	tt.AllowUnderlays(false)
	tt.Ctx.Wake()
	tt.Settle()
	img := tt.Render()
	at := func(x, y int) color.RGBA { return img.RGBAAt(x, y) }
	if c := at(o.X+50, o.Y+30); c.A != 255 {
		t.Errorf("without underlays the box is %v", c)
	}
	tt.AllowUnderlays(true)
	tt.Ctx.Wake()
	tt.Settle()
	img = tt.Render()
	if c := at(o.X+50, o.Y+30); c != (color.RGBA{}) {
		t.Errorf("the box is %v, not transparent", c)
	}
	if c := at(o.X+24, o.Y+24); c.A != 128 || c.B != 128 || c.R != 0 {
		t.Errorf("what is over it is %v", c)
	}
	if c := at(o.X+70, o.Y+30); c != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("beside it there is %v", c)
	}
	want := image.Rect(20, 20, 60, 40).Add(o)
	if l := tt.ShownUnderlays(); len(l) != 1 || l[0].Surface != 7 || l[0].Keep != any(keep) || l[0].Rect != want || l[0].Crop != [4]float64{0, 0, 1, 1} {
		t.Errorf("the window shows %+v, not one in %v", l, want)
	}
	surface = 8
	tt.Ctx.Wake()
	tt.Settle()
	tt.Render()
	if l, d := tt.ShownUnderlays(), tt.Ctx.stats.Damage; len(l) != 1 || l[0].Surface != 8 || len(d) != 0 {
		t.Errorf("another surface: %+v, drawn %v", l, d)
	}
	surface = 0
	tt.Ctx.Wake()
	tt.Settle()
	img = tt.Render()
	if c := at(o.X+50, o.Y+30); c != (color.RGBA{255, 0, 0, 255}) || len(tt.ShownUnderlays()) != 0 {
		t.Errorf("without it there is %v and %v", c, tt.ShownUnderlays())
	}
}
