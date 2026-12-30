package platform

import (
	"image"
	"image/color"
	"math"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Emoji are drawn by CoreText with the font Apple Color Emoji, which joins
// the families, the flags and the colours of the skin by itself.

var ctEmoji struct {
	once sync.Once
	ok   bool

	attrStringCreate  func(alloc, str, attributes uintptr) uintptr
	dictionaryCreate  func(alloc uintptr, keys, values *uintptr, n int, keyCalls, valueCalls uintptr) uintptr
	arrayCount        func(array uintptr) int
	arrayAt           func(array uintptr, i int) uintptr
	dictionaryGet     func(dict, key uintptr) uintptr
	lineCreate        func(attrString uintptr) uintptr
	lineRuns          func(line uintptr) uintptr
	lineWidth         func(line uintptr, ascent, descent, leading *float64) float64
	lineDraw          func(line, ctx uintptr)
	runAttributes     func(run uintptr) uintptr
	bitmapCreate      func(data unsafe.Pointer, w, h, bits, stride, space uintptr, info uint32) uintptr
	contextRelease    func(ctx uintptr)
	setTextPosition   func(ctx uintptr, x, y float64)
	spaceByName       func(name uintptr) uintptr
	fontName          uintptr // a CFString, kept
	fontAttribute     uintptr // kCTFontAttributeName
	keyCalls, valCall uintptr
	space             uintptr // sRGB
}

// emojiFontName is the PostScript name of the font
const emojiFontName = "AppleColorEmoji"

func loadEmoji() {
	e := &ctEmoji
	if loadCoreText() != nil {
		return
	}
	open := func(name string) uintptr {
		h, _ := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		return h
	}
	cf, text, cg := open("CoreFoundation"), open("CoreText"), open("CoreGraphics")
	if cf == 0 || text == 0 || cg == 0 {
		return
	}
	purego.RegisterLibFunc(&e.attrStringCreate, cf, "CFAttributedStringCreate")
	purego.RegisterLibFunc(&e.dictionaryCreate, cf, "CFDictionaryCreate")
	purego.RegisterLibFunc(&e.arrayCount, cf, "CFArrayGetCount")
	purego.RegisterLibFunc(&e.arrayAt, cf, "CFArrayGetValueAtIndex")
	purego.RegisterLibFunc(&e.dictionaryGet, cf, "CFDictionaryGetValue")
	purego.RegisterLibFunc(&e.lineCreate, text, "CTLineCreateWithAttributedString")
	purego.RegisterLibFunc(&e.lineRuns, text, "CTLineGetGlyphRuns")
	purego.RegisterLibFunc(&e.lineWidth, text, "CTLineGetTypographicBounds")
	purego.RegisterLibFunc(&e.lineDraw, text, "CTLineDraw")
	purego.RegisterLibFunc(&e.runAttributes, text, "CTRunGetAttributes")
	purego.RegisterLibFunc(&e.bitmapCreate, cg, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&e.contextRelease, cg, "CGContextRelease")
	purego.RegisterLibFunc(&e.setTextPosition, cg, "CGContextSetTextPosition")
	purego.RegisterLibFunc(&e.spaceByName, cg, "CGColorSpaceCreateWithName")
	// the variables hold the CFStrings, or are the structures themselves
	variable := func(lib uintptr, name string) (at, value uintptr) {
		p, err := purego.Dlsym(lib, name)
		if err != nil || p == 0 {
			return 0, 0
		}
		return p, **(**uintptr)(unsafe.Pointer(&p))
	}
	var srgb uintptr
	_, e.fontAttribute = variable(text, "kCTFontAttributeName")
	_, srgb = variable(cg, "kCGColorSpaceSRGB")
	e.keyCalls, _ = variable(cf, "kCFTypeDictionaryKeyCallBacks")
	e.valCall, _ = variable(cf, "kCFTypeDictionaryValueCallBacks")
	e.fontName = ct.cfStringCreateWithCString(0, emojiFontName, cfStringEncodingUTF8)
	if e.fontAttribute == 0 || srgb == 0 || e.keyCalls == 0 || e.valCall == 0 || e.fontName == 0 {
		return
	}
	e.space = e.spaceByName(srgb)
	e.ok = e.space != 0 && emojiLine("😀", 16, func(uintptr) {})
}

func colorEmoji() bool {
	ctEmoji.once.Do(loadEmoji)
	return ctEmoji.ok
}

// emojiLine calls f with the CTLine of the emoji; false: the font has no
// such one
func emojiLine(s string, px float64, f func(line uintptr)) bool {
	e := &ctEmoji
	font := ct.ctFontCreateWithName(e.fontName, px, 0)
	if font == 0 {
		return false
	}
	defer ct.cfRelease(font)
	str := ct.cfStringCreateWithCString(0, s, cfStringEncodingUTF8)
	if str == 0 {
		return false
	}
	defer ct.cfRelease(str)
	attributes := e.dictionaryCreate(0, &e.fontAttribute, &font, 1, e.keyCalls, e.valCall)
	defer ct.cfRelease(attributes)
	text := e.attrStringCreate(0, str, attributes)
	defer ct.cfRelease(text)
	line := e.lineCreate(text)
	if line == 0 {
		return false
	}
	defer ct.cfRelease(line)
	// what the font lacks CoreText takes from another one
	runs := e.lineRuns(line)
	n := e.arrayCount(runs)
	for i := range n {
		name := ct.ctFontCopyPostScriptName(e.dictionaryGet(e.runAttributes(e.arrayAt(runs, i)), e.fontAttribute))
		same := cfString(name) == emojiFontName
		if name != 0 {
			ct.cfRelease(name)
		}
		if !same {
			return false
		}
	}
	if n == 0 {
		return false
	}
	f(line)
	return true
}

func drawEmojiPic(s string, px float64, _ color.NRGBA) *emojiPic {
	pic := &emojiPic{}
	if !colorEmoji() || s == "" || px <= 0 || px > 2048 {
		return pic
	}
	emojiLine(s, px, func(line uintptr) {
		e := &ctEmoji
		var ascent, descent, leading float64
		width := e.lineWidth(line, &ascent, &descent, &leading)
		const margin = 1 // of the smooth edges
		up, down := int(math.Ceil(ascent))+margin, int(math.Ceil(descent))+margin
		w, h := int(math.Ceil(width))+2*margin, up+down
		if width <= 0 || w > 4096 || h > 4096 {
			return
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		ctx := e.bitmapCreate(unsafe.Pointer(&img.Pix[0]), uintptr(w), uintptr(h), 8, uintptr(img.Stride), e.space,
			cgImageAlphaPremultipliedLast|cgBitmapByteOrder32Big)
		if ctx == 0 {
			return
		}
		e.setTextPosition(ctx, margin, float64(down))
		e.lineDraw(line, ctx)
		e.contextRelease(ctx)
		pic.pix, pic.adv, pic.ox, pic.base = img, int(math.Ceil(width)), margin, up
	})
	return pic
}
