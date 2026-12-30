//go:build linux

package platform

import (
	"testing"
	"time"
	"unsafe"
)

// X11 buttons 8 and 9 are the side buttons of a mouse, back and forward;
// 4 to 7 stay the wheel
func TestX11SideButtons(t *testing.T) {
	needX(t)
	if onWayland() {
		t.Skip("Wayland")
	}
	w := createWindow("side buttons", 0, 0, 200, 200, false, false)
	defer w.Close()
	w.Show()
	time.Sleep(200 * time.Millisecond)
	processXEvents()

	type press struct {
		down bool
		b    MouseButton
		x, y int
	}
	var got []press
	var wheel []int
	w.OnMouseButtonDown(func(b MouseButton, x, y int) { got = append(got, press{true, b, x, y}) })
	w.OnMouseButtonUp(func(b MouseButton, x, y int) { got = append(got, press{false, b, x, y}) })
	w.OnMouseButtonDblClick(func(b MouseButton, x, y int) { t.Errorf("a double click of %v", b) })
	w.OnMouseWheel(func(dx, dy int) { wheel = append(wheel, dx, dy) })

	d, win := w.platform.display, w.platform.window
	send := func(typ int32, button uint32) {
		ev := xButtonEvent{Type: typ, Display: d, Window: win, X: 20, Y: 30, Button: button, SameScreen: 1}
		var e xEvent
		*(*xButtonEvent)(unsafe.Pointer(&e)) = ev
		mask := int64(xButtonPressMask)
		if typ == xButtonRelease {
			mask = xButtonReleaseMask
		}
		xSendEvent(d, win, xFalse, mask, unsafe.Pointer(&e))
	}
	for _, b := range []uint32{8, 9, 8} {
		send(xButtonPress, b)
		send(xButtonRelease, b)
	}
	send(xButtonPress, 4) // a notch of the wheel
	send(xButtonRelease, 4)
	xFlush(d)
	time.Sleep(100 * time.Millisecond)
	processXEvents()

	k := w.Scale()
	at := func(v int) int { return int(float64(v) / k) }
	want := []press{
		{true, MouseButtonBack, at(20), at(30)}, {false, MouseButtonBack, at(20), at(30)},
		{true, MouseButtonForward, at(20), at(30)}, {false, MouseButtonForward, at(20), at(30)},
		{true, MouseButtonBack, at(20), at(30)}, {false, MouseButtonBack, at(20), at(30)},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i].down != want[i].down || got[i].b != want[i].b {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if len(wheel) != 2 || wheel[0] != 0 || wheel[1] != 1 {
		t.Errorf("wheel %v, want [0 1]", wheel)
	}
}
