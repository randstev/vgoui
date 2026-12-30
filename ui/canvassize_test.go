package ui

import "testing"

// After a change of the window's size view has seen the canvas's new size
func TestCanvasNewSize(t *testing.T) {
	var w, h float64
	tt := NewTester(Options{Width: 200, Height: 150}, func(u *Ctx) {
		u.WindowPadding(0)
		p, _ := u.Canvas("c")
		w, h = p.Size()
	})
	defer tt.Close()
	tt.Resize(300, 220)
	if w != 300 || h != 220 {
		t.Error(w, h)
	}
}
