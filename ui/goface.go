package ui

import (
	"image"
	"image/color"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/randstev/vgoui/internal/platform"
)

// goFace is drawn by the library's rasterizer. The masks of the letters
// are kept, each at four places within a pixel: drawing a text is mixing
// its colour over them.
type goFace struct {
	f      font.Face
	style  FontStyle
	px     float64
	asc, h float64
	glyphs map[rune]*goGlyph
	ascii  [128]*goGlyph
	kerns  map[[2]rune]fixed.Int26_6
	others map[*sfnt.Font]font.Face // for the characters the built-in font lacks
	masks  int                      // the bytes of the masks kept
}

type goGlyph struct {
	f     font.Face
	adv   fixed.Int26_6
	main  bool // of the built-in font
	drawn [4]bool
	mask  [4]glyphMask
}

type glyphMask struct {
	r   image.Rectangle // from the letter's origin on the baseline
	pix []uint8
}

func newGoFace(style FontStyle, px float64) *goFace {
	fc, err := newFace(builtinFont(style).f, px)
	if err != nil {
		panic(err)
	}
	m := fc.Metrics()
	return &goFace{f: fc, style: style, px: px, asc: fix(m.Ascent), h: math.Ceil(fix(m.Ascent) + fix(m.Descent)),
		glyphs: map[rune]*goGlyph{}, kerns: map[[2]rune]fixed.Int26_6{}}
}

func newFace(f *sfnt.Font, px float64) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingNone})
}

func fix(v fixed.Int26_6) float64 { return float64(v) / 64 }

func (g *goFace) metrics() (float64, float64) { return g.asc, g.h }

func (g *goFace) glyph(r rune) *goGlyph {
	if r >= 0 && r < 128 {
		if gl := g.ascii[r]; gl != nil {
			return gl
		}
	}
	gl := g.glyphs[r]
	if gl != nil {
		return gl
	}
	gl = &goGlyph{f: g.f, main: true}
	ff := builtinFont(g.style)
	ff.mu.Lock()
	has := ff.has(r)
	ff.mu.Unlock()
	if !has && r > 0x20 {
		if o := fallbackFont(r); o != nil {
			fc := g.others[o]
			if fc == nil {
				if fc, _ = newFace(o, g.px); fc != nil {
					if g.others == nil {
						g.others = map[*sfnt.Font]font.Face{}
					}
					g.others[o] = fc
				}
			}
			if fc != nil {
				gl.f, gl.main = fc, false
			}
		}
	}
	if r == 0x200d || r >= 0xfe00 && r <= 0xfe0f || bidiMark(r) { // joiners, marks of direction: nothing to see
		gl.drawn = [4]bool{true, true, true, true}
	} else {
		gl.adv, _ = gl.f.GlyphAdvance(r)
	}
	if r >= 0 && r < 128 {
		g.ascii[r] = gl
	} else {
		g.glyphs[r] = gl
	}
	return gl
}

func (g *goFace) kern(a, b rune) fixed.Int26_6 {
	if g.style&Mono != 0 {
		return 0
	}
	k := [2]rune{a, b}
	v, ok := g.kerns[k]
	if !ok {
		if len(g.kerns) > 1<<14 {
			clear(g.kerns)
		}
		v = g.f.Kern(a, b)
		g.kerns[k] = v
	}
	return v
}

// each calls f with each letter of s and its place, and returns the end
func (g *goFace) each(s string, f func(r rune, gl *goGlyph, x fixed.Int26_6)) fixed.Int26_6 {
	var x fixed.Int26_6
	var prev rune = -1
	for _, r := range s {
		gl := g.glyph(r)
		if prev >= 0 && gl.main {
			x += g.kern(prev, r)
		}
		f(r, gl, x)
		x += gl.adv
		prev = r
		if !gl.main {
			prev = -1
		}
	}
	return x
}

func (g *goFace) advance(s string) float64 {
	return fix(g.each(s, func(rune, *goGlyph, fixed.Int26_6) {}))
}

func (g *goFace) positions(s string, out []float64) []float64 {
	end := g.each(s, func(_ rune, _ *goGlyph, x fixed.Int26_6) { out = append(out, fix(x)) })
	return append(out, fix(end))
}

// maskOf is the letter's mask with its origin k quarters into a pixel
func (g *goFace) maskOf(gl *goGlyph, r rune, k int) *glyphMask {
	m := &gl.mask[k]
	if gl.drawn[k] {
		return m
	}
	gl.drawn[k] = true
	dr, mask, mp, _, ok := gl.f.Glyph(fixed.Point26_6{X: fixed.Int26_6(k * 16)}, r)
	if !ok || dr.Empty() {
		return m
	}
	a, ok := mask.(*image.Alpha)
	if !ok {
		return m
	}
	m.r = dr
	m.pix = make([]uint8, dr.Dx()*dr.Dy())
	for y := range dr.Dy() {
		copy(m.pix[y*dr.Dx():(y+1)*dr.Dx()], a.Pix[a.PixOffset(mp.X, mp.Y+y):])
	}
	g.masks += len(m.pix)
	return m
}

func (g *goFace) draw(img *image.RGBA, s string, col color.NRGBA, x, y float64, clip image.Rectangle) {
	clip = clip.Intersect(img.Rect)
	if clip.Empty() || s == "" {
		return
	}
	if g.masks > 4<<20 { // of thousands of Chinese letters, say
		clear(g.glyphs)
		g.masks = 0
	}
	base := int(math.Round(y + g.asc))
	x0 := fixed.Int26_6(math.Round(x * 64))
	g.each(s, func(r rune, gl *goGlyph, gx fixed.Int26_6) {
		at := x0 + gx + 8 // to the nearest quarter
		px := at.Floor()
		if px-2*int(g.asc) > clip.Max.X { // an accent reaches back over its letter
			return
		}
		m := g.maskOf(gl, r, int(at&63)>>4)
		if len(m.pix) > 0 {
			blendMask(img, m, px, base, col, clip)
		}
	})
}

func blendMask(img *image.RGBA, m *glyphMask, px, py int, col color.NRGBA, clip image.Rectangle) {
	at := m.r.Add(image.Pt(px, py))
	r := at.Intersect(clip)
	if r.Empty() {
		return
	}
	w := m.r.Dx()
	ca := uint32(col.A)
	cr, cg, cb := uint32(col.R), uint32(col.G), uint32(col.B)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		si := (y-at.Min.Y)*w + r.Min.X - at.Min.X
		src := m.pix[si : si+r.Dx()]
		di := img.PixOffset(r.Min.X, y)
		dst := img.Pix[di : di+4*len(src)]
		for k, v := range src {
			if v == 0 {
				continue
			}
			a := uint32(v)
			if ca != 255 {
				a = div255(a * ca)
			}
			d := dst[k*4 : k*4+4 : k*4+4]
			na := 255 - a
			d[0] = uint8(div255(cr*a + uint32(d[0])*na))
			d[1] = uint8(div255(cg*a + uint32(d[1])*na))
			d[2] = uint8(div255(cb*a + uint32(d[2])*na))
			d[3] = uint8(a + div255(uint32(d[3])*na))
		}
	}
}

// --- The system's fonts for what the built-in ones lack -------------------------

// Fonts with many characters, by the start of the file's name, the best
// first; looked for in the system's folders
var fallbackNames = map[string][]string{
	"darwin": {"PingFang", "Hiragino Sans GB", "STHeiti Medium", "AppleSDGothicNeo", "ヒラギノ角ゴシック W3",
		"Arial Unicode", "Apple Symbols", "Symbol", "GeezaPro", "ArialHB", "Kohinoor", "Thonburi"},
	"linux": {"NotoSansCJK-Regular", "NotoSansCJKsc-Regular", "SourceHanSans", "wqy-microhei", "wqy-zenhei", "DroidSansFallback",
		"DejaVuSans.", "NotoSansSymbols-Regular", "NotoSansSymbols2", "NotoSansMath", "NotoSansArabic-Regular", "NotoSansHebrew-Regular",
		"NotoSansDevanagari-Regular", "NotoSansThai-Regular", "FreeSans.", "Symbola", "unifont"},
}

var fallback struct {
	mu     sync.Mutex
	looked bool
	files  []string // found, not loaded yet
	fonts  []*sfnt.Font
	runes  map[rune]*sfnt.Font
}

// fallbackFont is a font of the system that has the character, nil if
// there is none
func fallbackFont(r rune) *sfnt.Font {
	if platform.IsHeadless() && !fallbackInTests { // test pictures are the same on every machine
		return nil
	}
	fb := &fallback
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if f, ok := fb.runes[r]; ok {
		return f
	}
	if fb.runes == nil {
		fb.runes = map[rune]*sfnt.Font{}
	}
	if !fb.looked {
		fb.looked = true
		fb.files = fallbackFiles(runtime.GOOS)
	}
	var buf sfnt.Buffer
	has := func(f *sfnt.Font) bool {
		i, err := f.GlyphIndex(&buf, r)
		return err == nil && i != 0
	}
	for _, f := range fb.fonts {
		if has(f) {
			fb.runes[r] = f
			return f
		}
	}
	for len(fb.files) > 0 {
		name := fb.files[0]
		fb.files = fb.files[1:]
		data, err := os.ReadFile(name)
		if err != nil {
			continue
		}
		c, err := sfnt.ParseCollection(data)
		if err != nil || c.NumFonts() == 0 {
			continue
		}
		f, err := c.Font(0)
		if err != nil {
			continue
		}
		fb.fonts = append(fb.fonts, f)
		if has(f) {
			fb.runes[r] = f
			return f
		}
	}
	fb.runes[r] = nil
	return nil
}

// fallbackFiles are the files of the fallback fonts there are
func fallbackFiles(goos string) []string {
	names := fallbackNames[goos]
	if names == nil {
		return nil
	}
	var dirs []string
	home, _ := os.UserHomeDir()
	if goos == "darwin" {
		dirs = []string{"/System/Library/Fonts", "/System/Library/AssetsV2", "/Library/Fonts"}
	} else {
		dirs = []string{"/usr/share/fonts", "/usr/local/share/fonts"}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".local/share/fonts"), filepath.Join(home, ".fonts"))
		}
	}
	type hit struct {
		rank int
		path string
	}
	var hits []hit
	for _, d := range dirs {
		filepath.WalkDir(d, func(path string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			for k, n := range names {
				if strings.HasPrefix(e.Name(), n) {
					hits = append(hits, hit{k, path})
					break
				}
			}
			return nil
		})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].rank < hits[j].rank })
	var out []string
	for _, h := range hits {
		out = append(out, h.path)
	}
	return out
}
