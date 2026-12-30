//go:build !arm64

package platform

import (
	"image"
	"image/color"
	"math"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// GDI draws emoji in one colour; DirectWrite and Direct2D draw them as the
// other programs have them. They draw into a bitmap of GDI, and the picture
// is kept. (Not on ARM64: the functions take floating point numbers where
// syscall cannot put them there.)

var (
	d2d1                    = systemDLL("d2d1.dll")
	dwrite                  = systemDLL("dwrite.dll")
	procD2D1CreateFactory   = d2d1.NewProc("D2D1CreateFactory")
	procDWriteCreateFactory = dwrite.NewProc("DWriteCreateFactory")
)

type d2dRect struct{ left, top, right, bottom float32 }

// dwriteLine is DWRITE_LINE_METRICS
type dwriteLine struct {
	length, trailing, newline uint32
	height, baseline          float32
	trimmed                   int32
}

// dwriteCluster is DWRITE_CLUSTER_METRICS
type dwriteCluster struct {
	width  float32
	length uint16
	flags  uint16
}

var emojiDraw emojiDrawer

type emojiDrawer struct {
	tried   bool
	ok      bool
	write   uintptr // IDWriteFactory
	target  uintptr // ID2D1DCRenderTarget
	dc      uintptr
	dib     uintptr
	bits    unsafe.Pointer
	size    int
	formats map[float64]uintptr // IDWriteTextFormat
}

func comFailed(hr uintptr) bool { return int32(hr) < 0 }

func float32Arg(v float64) uintptr { return uintptr(math.Float32bits(float32(v))) }

func colorEmoji() bool {
	e := &emojiDraw
	if !e.tried {
		e.tried = true
		e.ok = e.open()
	}
	return e.ok
}

func (e *emojiDrawer) open() bool {
	if procD2D1CreateFactory.Find() != nil || procDWriteCreateFactory.Find() != nil {
		return false
	}
	iidD2D := syscall.GUID{Data1: 0x06152247, Data2: 0x6f50, Data3: 0x465a, Data4: [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07}}
	iidWrite := syscall.GUID{Data1: 0xb859ee5a, Data2: 0xd838, Data3: 0x4b5b, Data4: [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}}
	var factory uintptr
	if hr, _, _ := procD2D1CreateFactory.Call(0, uintptr(unsafe.Pointer(&iidD2D)), 0, uintptr(unsafe.Pointer(&factory))); comFailed(hr) {
		return false
	}
	defer comCall(factory, 2)
	if hr, _, _ := procDWriteCreateFactory.Call(0, uintptr(unsafe.Pointer(&iidWrite)), uintptr(unsafe.Pointer(&e.write))); comFailed(hr) {
		return false
	}
	props := struct { // D2D1_RENDER_TARGET_PROPERTIES
		kind, format, alpha uint32
		dpiX, dpiY          float32
		usage, level        uint32
	}{1, 87, 1, 96, 96, 0, 0} // in software, B8G8R8A8, premultiplied
	if comFailed(comCall(factory, 16, uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&e.target)))) { // CreateDCRenderTarget
		return false
	}
	e.dc, _, _ = procCreateCompatibleDC.Call(0)
	e.formats = map[float64]uintptr{}
	return e.dc != 0
}

func (e *emojiDrawer) format(px float64) uintptr {
	if f := e.formats[px]; f != 0 {
		return f
	}
	name, _ := syscall.UTF16PtrFromString("Segoe UI Emoji")
	locale, _ := syscall.UTF16PtrFromString("en-us")
	var f uintptr
	// CreateTextFormat: the weight, the style, the stretch, the size
	if comFailed(comCall(e.write, 15, uintptr(unsafe.Pointer(name)), 0, 400, 0, 5, float32Arg(px), uintptr(unsafe.Pointer(locale)), uintptr(unsafe.Pointer(&f)))) {
		return 0
	}
	comCall(f, 5, 1) // SetWordWrapping: none
	if len(e.formats) > 64 {
		for _, f := range e.formats {
			comCall(f, 2)
		}
		clear(e.formats)
	}
	e.formats[px] = f
	return f
}

// bitmap makes the bitmap at least n x n
func (e *emojiDrawer) bitmap(n int) bool {
	if e.dib != 0 && n <= e.size {
		return true
	}
	n = max(n, 64)
	bi := bitmapInfoHeader{biWidth: int32(n), biHeight: -int32(n), biPlanes: 1, biBitCount: 32}
	bi.biSize = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	dib, _, _ := procCreateDIBSection.Call(e.dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 {
		return false
	}
	procSelectObject.Call(e.dc, dib)
	if e.dib != 0 {
		procDeleteObject.Call(e.dib)
	}
	e.dib, e.bits, e.size = dib, bits, n
	return true
}

func drawEmojiPic(s string, px float64, col color.NRGBA) *emojiPic {
	pic := &emojiPic{}
	e := &emojiDraw
	if !colorEmoji() || s == "" || px <= 0 {
		return pic
	}
	format := e.format(px)
	if format == 0 {
		return pic
	}
	text := utf16.Encode([]rune(s))
	var layout uintptr
	if comFailed(comCall(e.write, 18, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)), format, float32Arg(1e5), float32Arg(1e5), uintptr(unsafe.Pointer(&layout)))) {
		return pic
	}
	defer comCall(layout, 2)
	var line [4]dwriteLine
	var n uint32
	if comFailed(comCall(layout, 59, uintptr(unsafe.Pointer(&line[0])), uintptr(len(line)), uintptr(unsafe.Pointer(&n)))) || n == 0 { // GetLineMetrics
		return pic
	}
	clusters := make([]dwriteCluster, len(text))
	if comFailed(comCall(layout, 62, uintptr(unsafe.Pointer(&clusters[0])), uintptr(len(clusters)), uintptr(unsafe.Pointer(&n)))) { // GetClusterMetrics
		return pic
	}
	var w float64
	for _, c := range clusters[:n] {
		w += float64(c.width)
	}
	pic.adv = int(math.Ceil(w))
	pic.ox = 2 + int(px/4)
	pic.base = int(math.Round(float64(line[0].baseline)))
	width, height := pic.adv+2*pic.ox, int(math.Ceil(float64(line[0].height)))+2
	if max(width, height) > 4096 || !e.bitmap(max(width, height)) {
		return pic
	}
	box := rect{right: int32(width), bottom: int32(height)}
	if comFailed(comCall(e.target, 57, e.dc, uintptr(unsafe.Pointer(&box)))) { // BindDC
		return pic
	}
	comCall(e.target, 34, 2) // SetTextAntialiasMode: gray
	comCall(e.target, 48)    // BeginDraw
	comCall(e.target, 47, 0) // Clear: transparent
	var brush uintptr
	c := [4]float32{float32(col.R) / 255, float32(col.G) / 255, float32(col.B) / 255, 1}
	if !comFailed(comCall(e.target, 8, uintptr(unsafe.Pointer(&c)), 0, uintptr(unsafe.Pointer(&brush)))) { // CreateSolidColorBrush
		r := d2dRect{float32(pic.ox), 0, 1e5, 1e5}
		// DrawText, with the fonts' colours
		comCall(e.target, 27, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)), format, uintptr(unsafe.Pointer(&r)), brush, 4, 0)
		comCall(brush, 2)
	}
	if hr := comCall(e.target, 49, 0, 0); comFailed(hr) { // EndDraw
		return pic
	}
	procGdiFlush.Call()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		src := unsafe.Slice((*uint32)(unsafe.Add(e.bits, y*e.size*4)), width)
		dst := pixelRow(img, 0, y, width)
		for x, v := range src { // BGRA to RGBA
			dst[x] = v&0xFF<<16 | v&0xFF00FF00 | v>>16&0xFF
		}
	}
	pic.pix = img
	return pic
}
