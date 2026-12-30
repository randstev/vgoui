package ui

import (
	"image/color"
	"testing"
)

// A list shows its focus by the colour of its selection, not by a ring;
// the ring comes when the focus came by the keyboard
func TestListFocusRing(t *testing.T) {
	sel := 0
	name := ""
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.TextBox("name", &name)
		u.Size(0, 200).List("l", 10, &sel, func(i int) { u.Labelf("row %d", i) })
	})
	defer tt.Close()
	r, _ := tt.Find("l")
	edge := func() color.RGBA { return tt.Render().RGBAAt(r.Min.X, r.Min.Y+r.Dy()/2) }
	row, _ := tt.Find("row 0")
	selPix := func() color.RGBA { return tt.Render().RGBAAt(row.Max.X+20, row.Min.Y+row.Dy()/2) }
	accent := rgbaOf(tt.Ctx.theme.Accent)
	unfocused := selPix()
	tt.Click("row 1")
	row, _ = tt.Find("row 1")
	if edge() == accent {
		t.Fatal("a click lit the ring")
	}
	tt.Key(KeyDown, Mods{})
	if edge() == accent {
		t.Fatal("an arrow in the list lit the ring")
	}
	row, _ = tt.Find("row 2")
	if selPix() == unfocused {
		t.Fatal("the selection of the focused list looks as the unfocused one")
	}
	focused := selPix()
	tt.Click("name")
	if selPix() == focused {
		t.Fatal("the selection is as bright without the focus")
	}
	tt.Key(KeyTab, Mods{})
	if edge() != accent {
		t.Fatalf("Tab into the list: the edge is %v, not the accent", edge())
	}
}
