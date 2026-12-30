package ui

import (
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

// The side buttons of a mouse: a canvas and a widget of one's own tell their
// press and release, the window their release anywhere
func TestSideButtons(t *testing.T) {
	var cin []CanvasInput
	var win []WidgetInput
	var back, forward int
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Button("Off")
		_, in := u.Size(100, 50).Canvas("c")
		cin = append(cin, in)
		w := u.Widget("w", WidgetSpec{Width: 100, Height: 50})
		win = append(win, w.In)
		if u.BackButton() {
			back++
		}
		if u.ForwardButton() {
			forward++
		}
	})
	defer tt.Close()
	find := func(s string) (int, int) {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatal(s)
		}
		return r.Min.X + 3, r.Min.Y + 3
	}
	// off any canvas: the window's
	x, y := find("Off")
	cin = nil
	tt.BackClickAt(x, y)
	tt.ForwardClickAt(x, y)
	tt.ForwardClickAt(x, y)
	if back != 1 || forward != 2 {
		t.Fatal("window:", back, forward)
	}
	for _, in := range cin {
		if in.BackPress || in.BackReleased || in.ForwardPress || in.ForwardReleased {
			t.Fatalf("the canvas got a press off it: %+v", in)
		}
	}
	// on the canvas: its press, held, its release; the window still has it
	x, y = find("c")
	back, cin = 0, nil
	tt.Move(x, y)
	cin = nil
	tt.mouseDown(platform.MouseButtonBack, x, y)
	var pressed bool
	for _, in := range cin {
		pressed = pressed || in.BackPress
		if in.ForwardPress {
			t.Fatalf("press: %+v", in)
		}
	}
	if n := len(cin); !pressed || !cin[n-1].BackDown {
		t.Fatalf("press: %+v", cin)
	}
	tt.Move(x+5, y+5)
	if n := len(cin); !cin[n-1].BackDown || cin[n-1].BackPress {
		t.Fatalf("held: %+v", cin[n-1])
	}
	if back != 0 {
		t.Fatal("the press is not the button's release")
	}
	cin = nil
	tt.mouseUp(platform.MouseButtonBack, x+5, y+5)
	var released bool
	for _, in := range cin {
		released = released || in.BackReleased
	}
	if n := len(cin); !released || cin[n-1].BackDown {
		t.Fatalf("release: %+v", cin)
	}
	if back != 1 {
		t.Fatal("window over the canvas:", back)
	}
	// the forward button on a widget of one's own
	x, y = find("w")
	win = nil
	tt.ForwardClickAt(x, y)
	var press, rel bool
	for _, in := range win {
		press = press || in.ForwardPress
		rel = rel || in.ForwardReleased
		if in.BackPress || in.Pressed || in.Clicked {
			t.Fatalf("not the forward button: %+v", in)
		}
	}
	if !press || !rel || forward != 3 {
		t.Fatal("widget:", press, rel, forward)
	}
	if platform.MouseButtonBack.String() != "Back" || platform.MouseButtonForward.String() != "Forward" {
		t.Fatal(platform.MouseButtonBack, platform.MouseButtonForward)
	}
}
