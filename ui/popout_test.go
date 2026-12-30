package ui

import (
	"fmt"
	"image"
	"testing"
)

func comboView(sel *int, pop *bool, on *bool) func(u *Ctx) {
	var items []string
	for i := range 8 {
		items = append(items, fmt.Sprint("item ", i))
	}
	return func(u *Ctx) {
		u.Combo("combo", sel, items)
		u.Tooltip("a tooltip that is wider than the window is")
		u.ContextMenu("menu", func() {
			u.MenuItem("First", "")
			u.Menu("More", func() { u.MenuItem("Deep", "") })
		})
		u.Button("Options")
		u.Popover("pop", pop, func() {
			u.Checkbox("On", on)
			u.Combo("inner", sel, items)
		})
	}
}

// A list has room below the window, and is used there
func TestPopoutCombo(t *testing.T) {
	sel, pop, on := 0, false, false
	tt := NewTester(Options{Width: 160, Height: 90}, comboView(&sel, &pop, &on))
	defer tt.Close()
	tt.w.Move(300, 300)
	tt.Click("combo")
	r, ok := tt.Find("item 6")
	if !ok || r.Max.Y <= 90 {
		t.Fatalf("the list is in the window: %v\n%s", r, tt.Dump())
	}
	if n := len(tt.Ctx.popouts); n != 1 || !tt.Ctx.popouts[0].shown {
		t.Fatalf("%d windows", n)
	}
	tt.Click("item 6")
	if sel != 6 || tt.Ctx.anyPopout() {
		t.Errorf("selected %d", sel)
	}
	// again: the same window serves
	tt.Click("combo")
	tt.ClickAt(150, 85) // in the main window: closes it
	if len(tt.Ctx.popouts) != 1 || tt.Ctx.anyPopout() {
		t.Error("not closed by a press elsewhere")
	}
}

// At the edge of the screen a pop-up opens to the other side
func TestPopoutScreenEdge(t *testing.T) {
	sel, pop, on := 0, false, false
	tt := NewTester(Options{Width: 160, Height: 90}, comboView(&sel, &pop, &on))
	defer tt.Close()
	tt.w.Move(1920-160, 1080-90)
	tt.Click("combo")
	r, _ := tt.Find("item 0")
	if r.Min.Y >= 0 {
		t.Errorf("not above: %v", r)
	}
	tt.Click("item 0")
	box, _ := tt.Find("combo")
	tt.RightClickAt(box.Max.X-3, box.Min.Y+5)
	tt.Click("More")
	screen := image.Rect(0, 0, 1920, 1080).Sub(image.Pt(1920-160, 1080-90))
	for _, s := range []string{"First", "More", "Deep"} {
		if r, ok := tt.Find(s); !ok || !r.In(screen) {
			t.Errorf("%s at %v", s, r)
		}
	}
	tt.Click("Deep")
	if tt.Ctx.menuOpen() {
		t.Error("the menu is open")
	}
}

func TestPopoutPopover(t *testing.T) {
	sel, pop, on := 0, true, false
	tt := NewTester(Options{Width: 120, Height: 70}, comboView(&sel, &pop, &on))
	defer tt.Close()
	tt.w.Move(300, 300)
	tt.Ctx.Wake()
	tt.Settle()
	tt.Click("On")
	tt.Click("inner")
	tt.Click("item 5")
	if !on || sel != 5 || !pop {
		t.Errorf("on %v, selected %d, open %v", on, sel, pop)
	}
	// another program: nothing stays above it
	tt.Click("inner")
	NewTester(Options{}, func(u *Ctx) {}).Close()
	if tt.Ctx.anyPopout() || tt.Ctx.popup != 0 {
		t.Error("left above another program")
	}
	tt.Ctx.Hide()
	tt.Ctx.Wake()
	tt.Settle()
	if tt.Ctx.anyPopout() {
		t.Error("shown by a hidden window")
	}
	tt.Close()
	if len(tt.Ctx.popouts) != 0 {
		t.Error("left after the window")
	}
}

// What a window of its own shows is what the main one would
func TestPopoutPixels(t *testing.T) {
	for _, scale := range []float64{1, 1.5, 2} {
		sel, pop, on := 0, false, false
		small := NewTester(Options{Width: 160, Height: 90}, comboView(&sel, &pop, &on))
		small.w.MoveToScreen(scale)
		small.Render()
		small.Click("combo")
		po := small.Ctx.popouts[0]
		px := func(v int) int { return int(float64(v)*scale + 0.5) }
		got := image.NewRGBA(image.Rect(0, 0, px(po.r.Dx()), px(po.r.Dy())))
		small.Ctx.paintPopout(po, got)

		big := NewTester(Options{Width: 160, Height: 500}, comboView(&sel, &pop, &on))
		big.w.MoveToScreen(scale)
		big.Render()
		big.Click("combo")
		want := big.Render()
		at := image.Pt(px(po.r.Min.X), px(po.r.Min.Y))
		// the pointer is elsewhere in the two; the corners show what is below
		for y := 6; y < got.Rect.Dy()-6; y++ {
			for x := 6; x < got.Rect.Dx()-6; x++ {
				if got.RGBAAt(x, y) != want.RGBAAt(x+at.X, y+at.Y) {
					t.Fatalf("scale %v: differs at %d,%d", scale, x, y)
				}
			}
		}
		small.Close()
		big.Close()
	}
}
