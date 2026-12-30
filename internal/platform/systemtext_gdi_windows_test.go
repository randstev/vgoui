package platform

import (
	"image"
	"image/color"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// Fonts no longer used give their objects back to GDI: a zoom that opens a
// face of every size does not run out of them
func TestSystemFontGDIObjects(t *testing.T) {
	user32 := syscall.NewLazyDLL("user32.dll")
	guiResources, process := user32.NewProc("GetGuiResources"), syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentProcess")
	count := func() int {
		p, _, _ := process.Call()
		n, _, _ := guiResources.Call(p, 0) // GR_GDIOBJECTS
		return int(n)
	}
	settle := func() {
		for range 3 {
			runtime.GC()
			time.Sleep(20 * time.Millisecond)
		}
	}
	settle()
	before := count()
	dst := image.NewRGBA(image.Rect(0, 0, 200, 40))
	for i := range 3000 {
		f, err := OpenSystemFont(SystemUIFontName(), 8+float64(i%400)/4, i%2 == 0, false)
		if err != nil {
			t.Skip(err)
		}
		f.Draw(dst, "Zoom", color.RGBA{0, 0, 0, 255}, 0, 0, dst.Rect)
	}
	settle()
	if after := count(); after-before > 300 {
		t.Errorf("GDI objects: %d before, %d after 3000 fonts", before, after)
	} else {
		t.Logf("GDI objects: %d before, %d after", before, after)
	}
}
