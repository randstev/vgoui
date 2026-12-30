package ui

import (
	"bytes"
	"compress/gzip"
	"embed"
	"image"
	"image/color"
	"io"
	"math"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"

	"github.com/randstev/vgoui/internal/platform"
)

// Text: the built-in fonts are Noto Sans and JetBrains Mono (SIL Open Font
// License, fonts/*-OFL.txt) in four styles each.
//
// On Windows the text is drawn by the system's own engine: the built-in
// files are handed to GDI for this process and drawn with ClearType and the
// hinting of the file, so small text is as sharp as in the other programs.
// Characters the built-in font lacks (Chinese, Japanese...) are drawn with
// the system's interface font, whose font linking finds them. Elsewhere,
// and in the headless mode (so that test pictures are the same on every
// machine), the library's rasterizer draws the text.
//
// Text is measured with the face that draws it, at the size in device
// pixels, and divided by the scale: what was measured is what is drawn.

// FontStyle is a combination of Bold, Italic and Mono
type FontStyle uint8

const (
	Regular FontStyle = 0
	Bold    FontStyle = 1
	Italic  FontStyle = 2
	Mono    FontStyle = 4 // the monospaced family
)

// NativeText draws the text with the system's engine where there is one
// that takes the built-in fonts (Windows: GDI with ClearType). Set it
// before the first window opens.
var NativeText = true

// SystemFont draws the interface's text (all but Mono) in the system's
// interface font (Segoe UI on Windows) instead of the built-in Noto Sans,
// where the text is the system's (NativeText on Windows). Set it before
// the first window opens.
var SystemFont = false

//go:embed fonts/*.ttf fonts/*.ttf.gz
var fontFS embed.FS

var fontFileNames = [8]string{
	Regular:              "NotoSans-Regular.ttf",
	Bold:                 "NotoSans-Bold.ttf.gz",
	Italic:               "NotoSans-Italic.ttf.gz",
	Bold | Italic:        "NotoSans-BoldItalic.ttf.gz",
	Mono:                 "JetBrainsMono-Regular.ttf",
	Mono | Bold:          "JetBrainsMono-Bold.ttf.gz",
	Mono | Italic:        "JetBrainsMono-Italic.ttf.gz",
	Mono | Bold | Italic: "JetBrainsMono-BoldItalic.ttf.gz",
}

// fontFile is a built-in font, loaded on first use
type fontFile struct {
	once sync.Once
	data []byte
	f    *opentype.Font

	nativeOnce sync.Once
	native     platform.FontData
	nativeErr  error

	mu     sync.Mutex
	buf    sfnt.Buffer
	covers map[rune]bool
}

var fontFiles [8]fontFile

func builtinFont(style FontStyle) *fontFile {
	ff := &fontFiles[style&7]
	ff.once.Do(func() {
		name := fontFileNames[style&7]
		data, err := fontFS.ReadFile("fonts/" + name)
		if err != nil {
			panic(err)
		}
		if strings.HasSuffix(name, ".gz") {
			zr, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				panic(err)
			}
			if data, err = io.ReadAll(zr); err != nil {
				panic(err)
			}
		}
		ff.data = data
		if ff.f, err = opentype.Parse(data); err != nil {
			panic(err)
		}
		ff.covers = map[rune]bool{}
	})
	return ff
}

// hasAll tells whether the font has every character of s
func (ff *fontFile) hasAll(s string) bool {
	ff.mu.Lock()
	defer ff.mu.Unlock()
	for _, r := range s {
		if !ff.has(r) {
			return false
		}
	}
	return true
}

// has tells whether the font has the character r; ff.mu is held
func (ff *fontFile) has(r rune) bool {
	if r < 0x80 && r >= 0x20 {
		return true
	}
	has, ok := ff.covers[r]
	if !ok {
		i, err := ff.f.GlyphIndex(&ff.buf, r)
		has = err == nil && i != 0
		ff.covers[r] = has
	}
	return has
}

// split cuts s into runs the font has and runs it lacks; f gets each
func (ff *fontFile) split(s string, f func(run string, has bool)) {
	ff.mu.Lock()
	type cut struct {
		at  int
		has bool
	}
	var cuts []cut
	for i, r := range s {
		h := ff.has(r) || r == 0x200d || r >= 0xfe00 && r <= 0xfe0f // joiners stay in their run
		if len(cuts) == 0 || cuts[len(cuts)-1].has != h {
			cuts = append(cuts, cut{i, h})
		}
	}
	ff.mu.Unlock()
	for k, c := range cuts {
		end := len(s)
		if k+1 < len(cuts) {
			end = cuts[k+1].at
		}
		f(s[c.at:end], c.has)
	}
}

// face draws and measures text of one style at one size in device pixels
type face interface {
	// metrics: the ascent and the height of a line, in device pixels
	metrics() (ascent, height float64)
	advance(s string) float64
	// positions appends the x of each rune boundary of s (the start of each
	// rune, then the end of the text) to out
	positions(s string, out []float64) []float64
	// draw draws s with the top-left corner of its line at (x, y)
	draw(img *image.RGBA, s string, col color.NRGBA, x, y float64, clip image.Rectangle)
}

// nativeFace is drawn by the system's engine
type nativeFace struct {
	main     platform.SystemFont
	file     *fontFile
	style    FontStyle
	px       float64
	fallback platform.SystemFont // the system's interface font, for what the file lacks
	fbTried  bool
	asc, h   float64
}

func newNativeFace(style FontStyle, px float64) *nativeFace {
	if SystemFont && style&Mono == 0 {
		sf, err := platform.OpenSystemFont(platform.SystemUIFontName(), px, style&Bold != 0, style&Italic != 0)
		if err == nil {
			a, d := sf.Metrics()
			// the system links it to fonts for what it lacks: one run
			return &nativeFace{main: sf, style: style, px: px, asc: float64(a), h: float64(a + d)}
		}
	}
	ff := builtinFont(style)
	ff.nativeOnce.Do(func() { ff.native, ff.nativeErr = platform.RegisterFontData(ff.data) })
	if ff.nativeErr != nil {
		return nil
	}
	sf, err := platform.OpenFontData(ff.native, px)
	if err != nil {
		return nil
	}
	a, d := sf.Metrics()
	return &nativeFace{main: sf, file: ff, style: style, px: px, asc: float64(a), h: float64(a + d)}
}

// fallbackFont is the system's interface font, for the characters the
// file lacks (the system links it further to fonts that have them)
func (n *nativeFace) fallbackFont() (platform.SystemFont, float64) {
	if !n.fbTried {
		n.fbTried = true
		n.fallback, _ = platform.OpenSystemFont(platform.SystemUIFontName(), n.px, n.style&Bold != 0, n.style&Italic != 0)
	}
	if n.fallback == nil {
		return n.main, 0
	}
	a, _ := n.fallback.Metrics()
	return n.fallback, n.asc - float64(a)
}

// runs calls f with each run of s in the font that draws it, the run's x
// and the shift down of its baseline
func (n *nativeFace) runs(s string, f func(run string, sf platform.SystemFont, x, dy float64) float64) {
	if n.file == nil || n.file.hasAll(s) {
		f(s, n.main, 0, 0)
		return
	}
	x := 0.0
	n.file.split(s, func(run string, has bool) {
		sf, dy := n.main, 0.0
		if !has {
			sf, dy = n.fallbackFont()
		}
		x += f(run, sf, x, dy)
	})
}

func (n *nativeFace) metrics() (float64, float64) { return n.asc, n.h }

func (n *nativeFace) advance(s string) float64 {
	w := 0.0
	n.runs(s, func(run string, sf platform.SystemFont, x, _ float64) float64 {
		p := sf.Positions(run)
		w = x + float64(p[len(p)-1])
		return float64(p[len(p)-1])
	})
	return w
}

func (n *nativeFace) positions(s string, out []float64) []float64 {
	first := true
	n.runs(s, func(run string, sf platform.SystemFont, x, _ float64) float64 {
		p := sf.Positions(run)
		if !first {
			p = p[1:] // the run's start is the previous run's end
		}
		first = false
		for _, v := range p {
			out = append(out, x+float64(v))
		}
		return float64(p[len(p)-1])
	})
	if len(out) == 0 {
		out = append(out, 0)
	}
	return out
}

func (n *nativeFace) draw(img *image.RGBA, s string, col color.NRGBA, x, y float64, clip image.Rectangle) {
	if s == "" {
		return
	}
	pre := premul(col)
	if n.file == nil || n.file.hasAll(s) {
		n.main.Draw(img, s, pre, int(math.Round(x)), int(math.Round(y)), clip)
		return
	}
	n.runs(s, func(run string, sf platform.SystemFont, rx, dy float64) float64 {
		sf.Draw(img, run, pre, int(math.Round(x+rx)), int(math.Round(y+dy)), clip)
		p := sf.Positions(run)
		return float64(p[len(p)-1])
	})
}

type faceKey struct {
	style FontStyle
	px4   int // quarters of device pixels
}

type widthKey struct {
	s  string
	fk faceKey
}

// fonts keeps the faces of all the windows, on the UI thread
type fonts struct {
	native  bool
	faces   map[faceKey]*richFace
	last    *richFace // of lastKey
	lastKey faceKey
	widths  map[widthKey]float64
}

var allFonts *fonts

// sharedFonts are the fonts of all the windows
func sharedFonts() *fonts {
	native := NativeText && runtime.GOOS == "windows" && !platform.IsHeadless()
	if allFonts == nil || allFonts.native != native {
		allFonts = &fonts{
			native: native,
			faces:  map[faceKey]*richFace{},
			widths: map[widthKey]float64{},
		}
	}
	return allFonts
}

// maxFacePx is the largest face drawn by masks (device pixels): a letter's
// mask grows with the square of the size. Larger text measures in
// proportion; a Painter draws it as shapes.
const maxFacePx = 1024

// maxFaces is the most faces kept: a face of the system's fonts takes
// objects of the system, which are few
const maxFaces = 256

func (f *fonts) key(style FontStyle, px float64) faceKey {
	if !(px > 0) { // NaN too
		px = 1
	}
	return faceKey{style & 7, max(4, int(math.Min(px, maxFacePx)*4+0.5))}
}

func (f *fonts) face(style FontStyle, px float64) *richFace {
	k := f.key(style, px)
	if f.last != nil && k == f.lastKey { // mostly the same one
		return f.last
	}
	if fc, ok := f.faces[k]; ok {
		f.last, f.lastKey = fc, k
		return fc
	}
	if len(f.faces) >= maxFaces {
		// sizes that change all the time (a zoom by the wheel): the faces
		// not used again go, with what the system has for them
		clear(f.faces)
		clear(f.widths)
	}
	fc := &richFace{px: float64(k.px4) / 4}
	if f.native {
		if n := newNativeFace(k.style, fc.px); n != nil {
			fc.plainFace, fc.emoji = n, platform.ColorEmoji()
		}
	}
	if fc.plainFace == nil {
		fc.plainFace = newGoFace(k.style, fc.px)
		fc.ask = runtime.GOOS == "linux" || runtime.GOOS == "darwin"
	}
	f.faces[k] = fc
	return fc
}

func (f *fonts) width(s string, style FontStyle, px float64) float64 {
	if s == "" {
		return 0
	}
	if px > maxFacePx {
		return f.width(s, style, maxFacePx) * (px / maxFacePx)
	}
	k := widthKey{s, f.key(style, px)}
	if w, ok := f.widths[k]; ok {
		return w
	}
	if len(f.widths) > 16384 {
		clear(f.widths)
	}
	w := f.face(style, px).advance(s)
	f.widths[k] = w
	return w
}

// fontSpec is a font in logical pixels
type fontSpec struct {
	style FontStyle
	size  float64
}

func (c *Ctx) defaultFont() fontSpec { return fontSpec{0, c.theme.FontSize} }

// fontOf is the font of a node: its own settings over the theme's
func (c *Ctx) fontOf(n *node) fontSpec {
	f := fontSpec{n.fstyle, c.theme.FontSize}
	if n.fsize > 0 {
		f.size = n.fsize
	}
	return f
}

// measure is the advance of s in logical pixels
func (c *Ctx) measure(s string, f fontSpec) float64 {
	return c.fonts.width(s, f.style, f.size*c.scale) / c.scale
}

// lineMetrics are the ascent and the height of a line in logical pixels
func (c *Ctx) lineMetrics(f fontSpec) (ascent, height float64) {
	px := f.size * c.scale
	a, h := c.fonts.face(f.style, px).metrics()
	if px > maxFacePx && !math.IsInf(px, 0) {
		a, h = a*px/maxFacePx, h*px/maxFacePx
	}
	return a / c.scale, math.Ceil(h / c.scale)
}

// runeX returns the x (logical) of each rune boundary of s, by byte
// offset: xs[i] for the rune starting at byte offs[i]
func (c *Ctx) runeX(s string, f fontSpec) (offs []int, xs []float64) {
	xs = c.fonts.face(f.style, f.size*c.scale).positions(s, make([]float64, 0, len(s)+1))
	offs = make([]int, 0, len(xs))
	for i := range s {
		offs = append(offs, i)
	}
	offs = append(offs, len(s))
	for i := range xs {
		xs[i] /= c.scale
	}
	if len(xs) != len(offs) { // should not happen; keep them aligned
		n := min(len(xs), len(offs))
		xs, offs = xs[:n], offs[:n]
	}
	return offs, xs
}

// xAt is the x (logical) of the byte offset i in s
func (c *Ctx) xAt(s string, i int, f fontSpec) float64 {
	if i <= 0 {
		return 0
	}
	if i >= len(s) {
		return c.measure(s, f)
	}
	for !utf8.RuneStart(s[i]) {
		i--
	}
	offs, xs := c.runeX(s, f)
	for k, o := range offs {
		if o == i {
			return xs[k]
		}
	}
	return c.measure(s[:i], f)
}
