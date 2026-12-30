package platform

import (
	"image"
	"image/color"
	"testing"
)

func TestXPixels(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 1))
	img.SetRGBA(0, 0, color.RGBA{255, 255, 255, 255})
	img.SetRGBA(1, 0, color.RGBA{255, 0, 0, 255})
	img.SetRGBA(2, 0, color.RGBA{0x12, 0x34, 0x56, 255})
	for _, x := range []struct {
		name             string
		depth            uint32
		red, green, blue uint64
		plain            bool
		size             int
		want             [3]uint32
	}{
		{"24", 24, 0xFF0000, 0xFF00, 0xFF, true, 4, [3]uint32{0xFFFFFF, 0xFF0000, 0x123456}},
		{"24 the other way", 24, 0xFF, 0xFF00, 0xFF0000, false, 4, [3]uint32{0xFFFFFF, 0xFF, 0x563412}},
		{"30", 30, 0x3FF00000, 0xFFC00, 0x3FF, false, 4, [3]uint32{0x3FFFFFFF, 0x3FF00000, 0x048<<20 | 0x0D0<<10 | 0x159}},
		{"16", 16, 0xF800, 0x7E0, 0x1F, false, 2, [3]uint32{0xFFFF, 0xF800, 2<<11 | 0xD<<5 | 0xA}},
		{"15", 15, 0x7C00, 0x3E0, 0x1F, false, 2, [3]uint32{0x7FFF, 0x7C00, 2<<10 | 6<<5 | 0xA}},
		{"a palette", 8, 0, 0, 0, true, 4, [3]uint32{0xFFFFFF, 0xFF0000, 0x123456}},
	} {
		f := newXPixelFormat(0, x.depth, x.red, x.green, x.blue)
		if f.plain != x.plain {
			t.Errorf("%s: plain %v", x.name, f.plain)
		}
		buf := make([]byte, 3*x.size)
		f.write(buf, len(buf), x.size, img, img.Rect)
		for i, want := range x.want {
			got := uint32(buf[i*x.size]) | uint32(buf[i*x.size+1])<<8
			if x.size == 4 {
				got |= uint32(buf[i*4+2])<<16 | uint32(buf[i*4+3])<<24
			}
			if got != want {
				t.Errorf("%s: pixel %d is %#x, not %#x", x.name, i, got, want)
			}
		}
	}
}

func TestWMClass(t *testing.T) {
	if got := string(wmClass("/usr/bin/my-program")); got != "my-program\x00my-program\x00" {
		t.Errorf("%q", got)
	}
}
