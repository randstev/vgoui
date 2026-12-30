package platform

import (
	"image"
	"image/color"
	"math/bits"
	"unsafe"
)

// The pixels of the X server's screen: nearly everywhere 24 bits in words of
// 32, but some have 16 bits (VNC, remote desktops) or 30 (10 for a color).

// xPixelFormat is how a pixel of the screen's own visual is made
type xPixelFormat struct {
	visual           uintptr
	depth            uint32
	red, green, blue xChannel
	plain            bool // 0xRRGGBB, as copyRGBAToBGRA makes it
}

// xChannel is the place of a color in a pixel
type xChannel struct{ shift, size int }

func channelOf(mask uint64) xChannel {
	return xChannel{bits.TrailingZeros64(mask), bits.OnesCount64(mask)}
}

// of puts a color of 8 bits there
func (c xChannel) of(v uint32) uint32 {
	if c.size >= 8 {
		// the upper bits again in the lower, so that white is white
		return (v<<(c.size-8) | v>>(16-c.size)) << c.shift
	}
	return v >> (8 - c.size) << c.shift
}

func newXPixelFormat(visual uintptr, depth uint32, red, green, blue uint64) *xPixelFormat {
	f := &xPixelFormat{visual: visual, depth: depth,
		red: channelOf(red), green: channelOf(green), blue: channelOf(blue)}
	// (a screen of a palette has no masks: what is shown there is not right)
	usable := func(c xChannel) bool { return c.size >= 1 && c.size <= 16 && c.shift+c.size <= 32 }
	if !usable(f.red) || !usable(f.green) || !usable(f.blue) {
		f.red, f.green, f.blue = xChannel{16, 8}, xChannel{8, 8}, xChannel{0, 8}
	}
	f.plain = f.red == xChannel{16, 8} && f.green == xChannel{8, 8} && f.blue == xChannel{0, 8}
	return f
}

var xScreenPixels *xPixelFormat

// xVisual is the beginning of Visual, field order per Xlib.h
type xVisual struct {
	ExtData          uintptr
	VisualID         uintptr
	Class            int32
	Red, Green, Blue uint64
}

// xPixelsOf is the format of the screen
func xPixelsOf(display uintptr) *xPixelFormat {
	if xScreenPixels == nil {
		screen := xDefaultScreen(display)
		visual := xDefaultVisual(display, screen)
		v := (*xVisual)(unsafe.Pointer(visual))
		xScreenPixels = newXPixelFormat(visual, uint32(xDefaultDepth(display, screen)), v.Red, v.Green, v.Blue)
	}
	return xScreenPixels
}

func (f *xPixelFormat) pixel(r, g, b uint32) uint32 {
	return f.red.of(r) | f.green.of(g) | f.blue.of(b)
}

// color is a color as a pixel
func (f *xPixelFormat) color(c color.RGBA) uintptr {
	return uintptr(f.pixel(uint32(c.R), uint32(c.G), uint32(c.B)))
}

// write copies the pixels of img in r to the same place of dst, rows of
// stride bytes of pixels of size bytes, 2 or 4
func (f *xPixelFormat) write(dst []byte, stride, size int, img *image.RGBA, r image.Rectangle) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		src := img.Pix[y*img.Stride+r.Min.X*4 : y*img.Stride+r.Max.X*4]
		out := dst[y*stride+r.Min.X*size:]
		for x := 0; x < len(src)/4; x++ {
			v := f.pixel(uint32(src[x*4]), uint32(src[x*4+1]), uint32(src[x*4+2]))
			out[x*size], out[x*size+1] = byte(v), byte(v>>8)
			if size == 4 {
				out[x*4+2], out[x*4+3] = byte(v>>16), byte(v>>24)
			}
		}
	}
}
