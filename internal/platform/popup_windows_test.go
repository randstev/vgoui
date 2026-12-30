package platform

import (
	"image"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// What a pop-up's window paints the second time gets to the screen too:
// the item under the pointer in a menu
func TestPopupPaintsAgain(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), 0, c_WS_POPUP, 0, 0, 20, 10, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Skip("no window here")
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	var screen backBuffer // stands for it
	if !screen.ensure(20, 10) {
		t.Skip("no bitmap here")
	}
	defer screen.release()

	p := &popupWindow{hwnd: syscall.Handle(hwnd)}
	defer p.back.release()
	var v byte
	p.OnPaint(func(img *image.RGBA) {
		for i := range img.Pix {
			img.Pix[i] = v
		}
	})
	for _, v = range []byte{10, 200, 90} {
		p.paint(screen.dc)
		procGdiFlush.Call()
		if got := *(*byte)(screen.bits); got != v {
			t.Fatalf("shown %d, painted %d", got, v)
		}
	}
}
