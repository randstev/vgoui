package ui

import (
	"image/color"
	"testing"
)

func TestCanvas(t *testing.T) {
	var pts [][2]float64
	var lastIn CanvasInput
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		p, in := u.Canvas("draw")
		lastIn = in
		if in.Down {
			pts = append(pts, [2]float64{in.X, in.Y})
		}
		w, h := p.Size()
		p.Rect(0, 0, w, h, 0, color.NRGBA{255, 255, 255, 255})
		for _, q := range pts {
			p.Circle(q[0], q[1], 3, color.NRGBA{200, 0, 0, 255})
		}
	})
	defer tt.Close()
	r, ok := tt.Find("draw")
	if !ok || r.Dx() < 200 || r.Dy() < 100 {
		t.Fatalf("canvas box %v", r)
	}
	tt.Drag(r.Min.X+10, r.Min.Y+10, r.Min.X+60, r.Min.Y+30)
	if len(pts) < 3 || pts[0] != [2]float64{10, 10} {
		t.Fatalf("points %v", pts)
	}
	if lastIn.Down {
		t.Fatal("still down after the release")
	}
	n := len(pts)
	tt.Move(r.Min.X+100, r.Min.Y+50) // hover moves run passes
	if !lastIn.Hovered || lastIn.X != 100 || len(pts) != n {
		t.Fatalf("hover %+v", lastIn)
	}
	img := tt.Render()
	at := img.RGBAAt(r.Min.X+10, r.Min.Y+10)
	if at.R < 150 || at.G > 80 {
		t.Fatalf("no dot drawn: %v", at)
	}
}
