package ui

import "testing"

// With a larger text and the touch density, the marks of check boxes and
// switches and the icons grow with the text; at the usual size they stay
func TestMarksGrow(t *testing.T) {
	var normal, big [3]int
	for k, th := range []Theme{LightTheme(), LightTheme().WithFontSize(18).WithDensity(DensityTouch)} {
		on := true
		tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
			u.SetTheme(th)
			u.Checkbox("Check", &on)
			u.Switch("Switch", &on)
		})
		got := [3]int{tt.Ctx.checkSz(), tt.Ctx.switchSz().Y, tt.Ctx.iconSz()}
		if k == 0 {
			normal = got
		} else {
			big = got
		}
		tt.Close()
	}
	if normal != [3]int{checkSize, 16, 16} {
		t.Fatalf("at the usual size %v", normal)
	}
	for i := range big {
		if big[i] <= normal[i] {
			t.Fatalf("%v at 18 px and touch, %v usual", big, normal)
		}
	}
}

// Tabs too many for their width take less room and cut their titles; a
// click still picks the one under it, the last one too
func TestTabsSqueezed(t *testing.T) {
	sel := 0
	names := []string{"Widgets", "List", "Split", "Canvas", "Controls", "Layout", "Dialogs", "About"}
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) { u.Tabs("tabs", &sel, names) })
	defer tt.Close()
	r, ok := tt.Find("About")
	if !ok || r.Max.X > 300 {
		t.Fatalf("About at %v, %v", r, ok)
	}
	tt.Click("About")
	if sel != 7 {
		t.Fatalf("sel %d after a click on About", sel)
	}
}
