package ui

import (
	"image/color"
	"testing"

	"github.com/randstev/vgoui/gl"
)

// The picture is made again for a new key or size only, and what the
// painter draws lies over it
func TestGLView(t *testing.T) {
	if _, err := gl.Default(); err != nil {
		t.Skip(err)
	}
	key, drawn := 1, 0
	tt := NewTester(Options{Width: 200, Height: 150}, func(u *Ctx) {
		u.WindowPadding(0)
		p, _, err := u.GLView("scene", key, func(g *gl.GL, w, h int) {
			drawn++
			g.ClearColor(0, 1, 0, 1)
			if key == 2 {
				g.ClearColor(1, 0, 0, 1)
			}
			g.Clear(gl.COLOR_BUFFER_BIT)
		})
		if err != nil {
			t.Error(err)
		}
		p.Rect(0, 0, 20, 20, 0, color.NRGBA{0, 0, 255, 255})
	})
	defer tt.Close()
	see := func(x, y int, want color.RGBA) {
		t.Helper()
		if got := tt.Render().RGBAAt(x, y); got != want {
			t.Errorf("at %d,%d: %v, want %v", x, y, got, want)
		}
	}
	see(100, 100, color.RGBA{0, 255, 0, 255})
	see(5, 5, color.RGBA{0, 0, 255, 255})
	was := drawn
	tt.Move(50, 50)
	tt.Render()
	if drawn != was {
		t.Error("drawn again with the same key")
	}
	key = 2
	tt.Ctx.Wake()
	tt.Settle()
	see(100, 100, color.RGBA{255, 0, 0, 255})
	see(5, 5, color.RGBA{0, 0, 255, 255})
	if drawn != was+1 {
		t.Error("drawn", drawn-was, "times for the new key")
	}
	tt.Resize(300, 220)
	tt.Settle()
	see(290, 210, color.RGBA{255, 0, 0, 255})
}
