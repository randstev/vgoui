package platform

import (
	"image"
	"image/color"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/image/draw"
)

// Emoji in colour come from the emoji font of the system, found by
// fontconfig and drawn by FreeType: pictures in the font (Noto Color Emoji)
// or layers of outlines (COLR version 0; FreeType does not draw version 1
// by itself, and such a font is passed by). Families, flags and the colours
// of the skin are several characters with one picture: HarfBuzz knows which
// one. Without it there is the picture of the first character.

// FT_FaceRec and FT_Bitmap_Size, see systemtext_linux.go
const (
	ftFaceNumFixedSizes  = 56
	ftFaceAvailableSizes = 64
	ftBitmapSizeBytes    = 32
	ftBitmapSizeYPpem    = 24

	ftFaceFlagColor = 1 << 14
	ftLoadColor     = 1 << 20
	ftPixelBGRA     = 7
)

// emojiFont is guarded by emojiMu
var emojiFont struct {
	tried      bool
	ok         bool
	face       unsafe.Pointer // FT_Face
	hbFont     unsafe.Pointer // hb_font_t, nil without HarfBuzz
	selectSize func(face unsafe.Pointer, strike int32) int32
}

var hb struct {
	tried            bool
	ok               bool
	blobFromFile     func(path string) unsafe.Pointer
	faceCreate       func(blob unsafe.Pointer, index uint32) unsafe.Pointer
	fontCreate       func(face unsafe.Pointer) unsafe.Pointer
	fontDestroy      func(font unsafe.Pointer)
	faceDestroy      func(face unsafe.Pointer)
	blobDestroy      func(blob unsafe.Pointer)
	bufferCreate     func() unsafe.Pointer
	bufferDestroy    func(buf unsafe.Pointer)
	bufferAdd        func(buf unsafe.Pointer, text string, length int32, offset uint32, count int32)
	bufferDirection  func(buf unsafe.Pointer, dir uint32)
	bufferGuess      func(buf unsafe.Pointer)
	bufferSetFlags   func(buf unsafe.Pointer, flags uint32)
	shape            func(font, buf, features unsafe.Pointer, count uint32)
	bufferGlyphInfos func(buf unsafe.Pointer, count *uint32) unsafe.Pointer
}

func loadHarfBuzz() bool {
	if hb.tried {
		return hb.ok
	}
	hb.tried = true
	h, err := dlopenFirst("libharfbuzz.so.0", "libharfbuzz.so")
	if err != nil {
		return false
	}
	for _, f := range []struct {
		ptr  any
		name string
	}{
		{&hb.blobFromFile, "hb_blob_create_from_file"}, // HarfBuzz 1.7.7
		{&hb.faceCreate, "hb_face_create"},
		{&hb.fontCreate, "hb_font_create"},
		{&hb.fontDestroy, "hb_font_destroy"},
		{&hb.faceDestroy, "hb_face_destroy"},
		{&hb.blobDestroy, "hb_blob_destroy"},
		{&hb.bufferCreate, "hb_buffer_create"},
		{&hb.bufferDestroy, "hb_buffer_destroy"},
		{&hb.bufferAdd, "hb_buffer_add_utf8"},
		{&hb.bufferDirection, "hb_buffer_set_direction"},
		{&hb.bufferGuess, "hb_buffer_guess_segment_properties"},
		{&hb.bufferSetFlags, "hb_buffer_set_flags"},
		{&hb.shape, "hb_shape"},
		{&hb.bufferGlyphInfos, "hb_buffer_get_glyph_infos"},
	} {
		sym, err := purego.Dlsym(h, f.name)
		if err != nil {
			return false
		}
		purego.RegisterFunc(f.ptr, sym)
	}
	hb.ok = true
	return true
}

func colorEmoji() bool {
	e := &emojiFont
	if !e.tried {
		e.tried = true
		e.ok = openEmojiFont()
	}
	return e.ok
}

func openEmojiFont() bool {
	if loadFreeType() != nil {
		return false
	}
	h, err := dlopenFirst("libfreetype.so.6", "libfreetype.so")
	if err != nil {
		return false
	}
	sym, err := purego.Dlsym(h, "FT_Select_Size")
	if err != nil {
		return false
	}
	purego.RegisterFunc(&emojiFont.selectSize, sym)
	// the one the user has chosen, else any in colour
	var files []fcFont
	if fc, ok := fcMatch("emoji"); ok {
		files = append(files, fc)
	}
	for k := 0; ; k++ {
		if k == len(files) {
			if k > 1 {
				return false
			}
			files = append(files, colorFonts()...)
			if k == len(files) {
				return false
			}
		}
		if tryEmojiFont(files[k]) {
			return true
		}
	}
}

// colorFonts are the fonts in colour there are
func colorFonts() []fcFont {
	out, err := exec.Command("fc-list", "-f", "%{file}\t%{index}\n", ":color=true").Output()
	if err != nil {
		return nil
	}
	var fonts []fcFont
	for line := range strings.Lines(string(out)) {
		if file, index, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			// the upper bits are of a named instance of a variable font
			if n, err := strconv.Atoi(index); err == nil && n < 1<<16 {
				fonts = append(fonts, fcFont{file: file, index: int64(n)})
			}
		}
	}
	return fonts
}

// tryEmojiFont opens the font if it draws emoji in colour here
func tryEmojiFont(fc fcFont) bool {
	e := &emojiFont
	ftLibMu.Lock()
	failed := ft.newFace(ft.lib, fc.file, fc.index, &e.face) != 0
	ftLibMu.Unlock()
	if failed {
		e.face = nil
		return false
	}
	if *(*int64)(unsafe.Add(e.face, ftFaceFlags))&ftFaceFlagColor != 0 {
		if p, ok := emojiGlyph(ft.getCharIndex(e.face, '😀'), 16, color.NRGBA{A: 255}); ok && p.colored && p.pix != nil {
			if loadHarfBuzz() {
				blob := hb.blobFromFile(fc.file)
				face := hb.faceCreate(blob, uint32(fc.index))
				e.hbFont = hb.fontCreate(face)
				hb.faceDestroy(face) // the font keeps them
				hb.blobDestroy(blob)
			}
			return true
		}
	}
	ftLibMu.Lock()
	ft.doneFace(e.face)
	ftLibMu.Unlock()
	e.face = nil
	return false
}

// emojiGlyphs are the glyphs of the text; false: the font lacks some
func emojiGlyphs(s string) ([]uint32, bool) {
	e := &emojiFont
	var ids []uint32
	if e.hbFont == nil {
		r, _ := utf8.DecodeRuneInString(s)
		ids = append(ids, ft.getCharIndex(e.face, uint64(r)))
	} else {
		buf := hb.bufferCreate()
		defer hb.bufferDestroy(buf)
		hb.bufferAdd(buf, s, int32(len(s)), 0, int32(len(s)))
		hb.bufferDirection(buf, 4) // from left to right
		hb.bufferGuess(buf)
		hb.bufferSetFlags(buf, 8) // without what is not seen: the joiners
		hb.shape(e.hbFont, buf, nil, 0)
		var n uint32
		infos := hb.bufferGlyphInfos(buf, &n)
		for k := range int(n) { // hb_glyph_info_t: 20 bytes, the glyph first
			ids = append(ids, *(*uint32)(unsafe.Add(infos, k*20)))
		}
	}
	for _, id := range ids {
		if id == 0 {
			return nil, false
		}
	}
	return ids, len(ids) > 0
}

// emojiPart is a drawn glyph
type emojiPart struct {
	pix       *image.RGBA // premultiplied; nil: empty
	left, top int         // from the pen on the baseline; top goes up
	adv       float64
	colored   bool
}

// emojiGlyph draws a glyph of the size
func emojiGlyph(id uint32, px float64, col color.NRGBA) (p emojiPart, ok bool) {
	face := emojiFont.face
	k := 1.0
	if n := int(*(*int32)(unsafe.Add(face, ftFaceNumFixedSizes))); n > 0 {
		// pictures: the smallest of those that are large enough
		sizes := *(*unsafe.Pointer)(unsafe.Add(face, ftFaceAvailableSizes))
		best, bestPx := 0, 0.0
		for i := range n {
			size := float64(*(*int64)(unsafe.Add(sizes, i*ftBitmapSizeBytes+ftBitmapSizeYPpem))) / 64
			if i == 0 || bestPx < px && size > bestPx || size >= px && size < bestPx {
				best, bestPx = i, size
			}
		}
		if bestPx <= 0 || emojiFont.selectSize(face, int32(best)) != 0 {
			return p, false
		}
		k = px / bestPx
	} else if ft.setCharSize(face, 0, int64(math.Round(px*64)), 72, 72) != 0 {
		return p, false
	}
	if id == 0 || ft.loadGlyph(face, id, ftLoadColor) != 0 {
		return p, false
	}
	slot := *(*unsafe.Pointer)(unsafe.Add(face, ftFaceGlyph))
	p.adv = float64(*(*int64)(unsafe.Add(slot, ftSlotAdvanceX))) / 64 * k
	if ft.renderGlyph(slot, ftRenderNormal) != 0 {
		return p, false
	}
	bm := unsafe.Add(slot, ftSlotBitmap)
	h, w := int(*(*uint32)(bm)), int(*(*uint32)(unsafe.Add(bm, 4)))
	pitch := int(*(*int32)(unsafe.Add(bm, 8)))
	buffer := *(*unsafe.Pointer)(unsafe.Add(bm, 16))
	mode := *(*uint8)(unsafe.Add(bm, 26))
	if w == 0 || h == 0 || buffer == nil {
		return p, true
	}
	bytes := 4
	if mode == ftPixelGray {
		bytes = 1
	} else if mode != ftPixelBGRA {
		return p, false
	}
	if pitch < w*bytes || max(w, h) > 4096 {
		return p, false
	}
	p.colored = mode == ftPixelBGRA
	src := unsafe.Slice((*byte)(buffer), h*pitch)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		from, to := src[y*pitch:], img.Pix[y*img.Stride:]
		for x := range w {
			d := to[x*4 : x*4+4]
			if p.colored { // premultiplied, as RGBA is
				s := from[x*4 : x*4+4]
				d[0], d[1], d[2], d[3] = s[2], s[1], s[0], s[3]
			} else {
				a := uint32(from[x])
				d[0], d[1], d[2], d[3] = uint8(uint32(col.R)*a/255), uint8(uint32(col.G)*a/255), uint8(uint32(col.B)*a/255), uint8(a)
			}
		}
	}
	left := float64(*(*int32)(unsafe.Add(slot, ftSlotLeft)))
	top := float64(*(*int32)(unsafe.Add(slot, ftSlotTop)))
	if k != 1 {
		to := image.Rect(0, 0, max(1, int(math.Round(float64(w)*k))), max(1, int(math.Round(float64(h)*k))))
		small := image.NewRGBA(to)
		draw.CatmullRom.Scale(small, to, img, img.Rect, draw.Src, nil)
		img = small
	}
	p.pix, p.left, p.top = img, int(math.Round(left*k)), int(math.Round(top*k))
	return p, true
}

func drawEmojiPic(s string, px float64, col color.NRGBA) *emojiPic {
	pic := &emojiPic{}
	if !colorEmoji() || s == "" || px <= 0 || px > 2048 {
		return pic
	}
	ids, ok := emojiGlyphs(s)
	if !ok {
		return pic
	}
	var parts []emojiPart
	var box image.Rectangle // from the pen on the baseline, y down
	pen := 0.0
	for _, id := range ids {
		p, ok := emojiGlyph(id, px, col)
		if !ok {
			return pic
		}
		if p.pix != nil {
			p.left += int(math.Round(pen))
			box = box.Union(p.pix.Rect.Add(image.Pt(p.left, -p.top)))
			parts = append(parts, p)
		}
		pen += p.adv
	}
	if len(parts) == 0 || box.Dx() > 4096 {
		return pic
	}
	pic.adv = int(math.Ceil(pen))
	pic.ox, pic.base = -box.Min.X, -box.Min.Y
	pic.pix = image.NewRGBA(image.Rectangle{Max: box.Size()})
	for _, p := range parts {
		at := p.pix.Rect.Add(image.Pt(p.left, -p.top).Sub(box.Min))
		draw.Draw(pic.pix, at, p.pix, image.Point{}, draw.Over)
	}
	return pic
}
