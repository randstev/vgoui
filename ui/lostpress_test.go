package ui

import (
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

// A press is forgotten when the window loses the activation: the release
// that comes later is no click, and a slider no longer follows the pointer
func TestPressLostWithActivation(t *testing.T) {
	v, clicks := 50.0, 0
	tt := NewTester(Options{Width: 300, Height: 120}, func(u *Ctx) {
		u.Size(200, 0).Slider("s", &v, 0, 100, 1)
		if u.Button("OK") {
			clicks++
		}
	})
	defer tt.Close()
	s, ok1 := tt.Find("s")
	b, ok2 := tt.Find("OK")
	if !ok1 || !ok2 {
		t.Fatal(tt.Dump())
	}
	sx, sy := (s.Min.X+s.Max.X)/2, (s.Min.Y+s.Max.Y)/2
	tt.mouseMove(sx, sy)
	tt.mouseDown(platform.MouseButtonLeft, sx, sy)
	tt.Ctx.lostActive()
	was := v
	tt.mouseMove(s.Min.X+5, sy)
	tt.mouseUp(platform.MouseButtonLeft, s.Min.X+5, sy)
	if v != was {
		t.Error("the slider followed the pointer after the press was lost:", was, v)
	}
	bx, by := (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2
	tt.mouseMove(bx, by)
	tt.mouseDown(platform.MouseButtonLeft, bx, by)
	tt.Ctx.lostActive()
	tt.mouseUp(platform.MouseButtonLeft, bx, by)
	if clicks != 0 {
		t.Error("a lost press made a click")
	}
	tt.Click("OK")
	if clicks != 1 {
		t.Error("a click after it did not come:", clicks)
	}
}
