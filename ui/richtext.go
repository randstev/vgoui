package ui

import (
	"image"
	"image/color"
	"math"
	"sort"

	"github.com/randstev/vgoui/internal/platform"
)

// A text of one font that is more than letters one after another: with
// parts that go right to left and, where the system draws them, emoji in
// colour. It is cut into pieces, each with its place.

// plainFace is a face that draws what goes in one direction
type plainFace interface {
	face
	// the same for a text that goes right to left: the widths up to each
	// rune boundary, counted from the right, and the drawing
	positionsRTL(s string) []float64
	drawRTL(img *image.RGBA, s string, col color.NRGBA, x, y float64, clip image.Rectangle)
}

type richFace struct {
	plainFace
	px      float64
	emoji   bool // there are some in colour
	ask     bool // emoji is not known yet: to look for a font takes time
	layouts map[string]*textLayout
}

// textPiece is a part of a text that is drawn at once
type textPiece struct {
	s, e  int // bytes
	rtl   bool
	emoji bool
	x, w  float64
	offs  []int     // the bytes of its rune boundaries
	adv   []float64 // the advance up to each
}

// at is the x of the boundary k
func (p *textPiece) at(k int) float64 {
	if p.rtl {
		return p.x + p.w - p.adv[k]
	}
	return p.x + p.adv[k]
}

type textLayout struct {
	pieces []textPiece // as the text goes
	w      float64
}

// emojiRune tells whether the rune is a picture by itself
func emojiRune(r rune) bool {
	if r < 0x231A {
		return false
	}
	if r >= 0x1F000 {
		return r >= 0x1F300 && r <= 0x1F64F || r >= 0x1F680 && r <= 0x1F6FF || r >= 0x1F900 && r <= 0x1FAFF ||
			r >= 0x1F7E0 && r <= 0x1F7F0 || regional(r) || r == 0x1F004 || r == 0x1F0CF || r == 0x1F18E ||
			r >= 0x1F191 && r <= 0x1F19A || r == 0x1F201 || r == 0x1F21A || r == 0x1F22F ||
			r >= 0x1F232 && r <= 0x1F236 || r >= 0x1F238 && r <= 0x1F23A || r >= 0x1F250 && r <= 0x1F251
	}
	if r > 0x2B55 {
		return false
	}
	k := sort.Search(len(emojiBMP), func(i int) bool { return emojiBMP[i][1] >= r })
	return k < len(emojiBMP) && emojiBMP[k][0] <= r
}

var emojiBMP = [][2]rune{{0x231A, 0x231B}, {0x23E9, 0x23EC}, {0x23F0, 0x23F0}, {0x23F3, 0x23F3}, {0x25FD, 0x25FE},
	{0x2614, 0x2615}, {0x2648, 0x2653}, {0x267F, 0x267F}, {0x2693, 0x2693}, {0x26A1, 0x26A1}, {0x26AA, 0x26AB},
	{0x26BD, 0x26BE}, {0x26C4, 0x26C5}, {0x26CE, 0x26CE}, {0x26D4, 0x26D4}, {0x26EA, 0x26EA}, {0x26F2, 0x26F3},
	{0x26F5, 0x26F5}, {0x26FA, 0x26FA}, {0x26FD, 0x26FD}, {0x2705, 0x2705}, {0x270A, 0x270B}, {0x2728, 0x2728},
	{0x274C, 0x274C}, {0x274E, 0x274E}, {0x2753, 0x2755}, {0x2757, 0x2757}, {0x2795, 0x2797}, {0x27B0, 0x27B0},
	{0x27BF, 0x27BF}, {0x2B1B, 0x2B1C}, {0x2B50, 0x2B50}, {0x2B55, 0x2B55}}

// emojiCluster tells whether the cluster is a picture
func emojiCluster(s string) bool {
	first := true
	for _, r := range s {
		if first && emojiRune(r) || r == 0xFE0F || r == 0x20E3 {
			return true
		}
		if r == 0xFE0E {
			return false
		}
		first = false
	}
	return false
}

// hasEmoji tells whether there are emoji in colour
func (f *richFace) hasEmoji() bool {
	if f.ask {
		f.ask, f.emoji = false, platform.ColorEmoji()
	}
	return f.emoji
}

// plain tells whether the text is letters one after another
func (f *richFace) plain(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0xD6 {
			continue
		}
		for _, r := range s[i:] {
			if rtlRune(r) || (emojiRune(r) || r == 0xFE0F || r == 0x20E3) && f.hasEmoji() {
				return false
			}
		}
		return true
	}
	return true
}

func (f *richFace) layout(s string) *textLayout {
	if l := f.layouts[s]; l != nil {
		return l
	}
	l := &textLayout{}
	rs := []rune(s)
	var levels []int8
	if hasRTL(s) {
		levels = bidiLevels(rs)
	} else {
		levels = make([]int8, len(rs))
	}
	var lv []int8 // of the pieces
	k := 0        // the rune
	for i := 0; i < len(s); {
		end := nextCluster(s, i)
		// (one the font lacks has no width, and is drawn as letters)
		emoji := emojiCluster(s[i:end]) && f.hasEmoji() && platform.EmojiWidth(s[i:end], f.px) > 0
		last := len(l.pieces) - 1
		if !emoji && last >= 0 && !l.pieces[last].emoji && lv[last] == levels[k] {
			l.pieces[last].e = end
		} else {
			l.pieces = append(l.pieces, textPiece{s: i, e: end, rtl: levels[k]&1 != 0, emoji: emoji})
			lv = append(lv, levels[k])
		}
		for range s[i:end] {
			k++
		}
		i = end
	}
	for i := range l.pieces {
		p := &l.pieces[i]
		t := s[p.s:p.e]
		for o := range t {
			p.offs = append(p.offs, p.s+o)
		}
		p.offs = append(p.offs, p.e)
		switch {
		case p.emoji:
			p.adv = make([]float64, len(p.offs)) // the caret does not stop inside
			p.adv[len(p.offs)-1] = platform.EmojiWidth(t, f.px)
		case p.rtl:
			p.adv = f.positionsRTL(t)
		default:
			p.adv = f.plainFace.positions(t, nil)
		}
		for len(p.adv) < len(p.offs) { // should not happen
			p.adv = append(p.adv, p.adv[len(p.adv)-1])
		}
		p.w = p.adv[len(p.offs)-1]
	}
	for _, i := range visualOrder(lv) {
		l.pieces[i].x = l.w
		l.w += l.pieces[i].w
	}
	if f.layouts == nil || len(f.layouts) > 1024 {
		f.layouts = map[string]*textLayout{}
	}
	f.layouts[s] = l
	return l
}

func (f *richFace) advance(s string) float64 {
	if f.plain(s) {
		return f.plainFace.advance(s)
	}
	return f.layout(s).w
}

// positions are the places of the caret
func (f *richFace) positions(s string, out []float64) []float64 {
	if f.plain(s) {
		return f.plainFace.positions(s, out)
	}
	l := f.layout(s)
	for i := range l.pieces {
		p := &l.pieces[i]
		for k := range p.offs[1:] {
			out = append(out, p.at(k))
		}
	}
	p := &l.pieces[len(l.pieces)-1]
	return append(out, p.at(len(p.offs)-1))
}

// logical are the widths of the text up to each rune boundary
func (f *richFace) logical(s string) []float64 {
	if f.plain(s) {
		return f.plainFace.positions(s, nil)
	}
	l := f.layout(s)
	var out []float64
	w := 0.0
	for i := range l.pieces {
		p := &l.pieces[i]
		for k := range p.offs[1:] {
			out = append(out, w+p.adv[k])
		}
		w += p.w
	}
	return append(out, w)
}

// spans are the places [x0, x1) of the bytes [a, b)
func (f *richFace) spans(s string, a, b int) [][2]float64 {
	var out [][2]float64
	if f.plain(s) || a >= b {
		return nil
	}
	l := f.layout(s)
	for i := range l.pieces {
		p := &l.pieces[i]
		x0, x1 := math.Inf(1), math.Inf(-1)
		for k, o := range p.offs[1:] {
			if from := p.offs[k]; from >= a && from < b || from < a && o > a {
				x0 = min(x0, p.at(k), p.at(k+1))
				x1 = max(x1, p.at(k), p.at(k+1))
			}
		}
		if x0 < x1 {
			out = append(out, [2]float64{x0, x1})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	n := 0
	for _, v := range out {
		if n > 0 && v[0] <= out[n-1][1]+0.01 {
			out[n-1][1] = v[1]
			continue
		}
		out[n] = v
		n++
	}
	return out[:n]
}

func (f *richFace) draw(img *image.RGBA, s string, col color.NRGBA, x, y float64, clip image.Rectangle) {
	if f.plain(s) {
		f.plainFace.draw(img, s, col, x, y, clip)
		return
	}
	asc, _ := f.metrics()
	l := f.layout(s)
	for i := range l.pieces {
		p := &l.pieces[i]
		t := s[p.s:p.e]
		switch {
		case p.emoji:
			platform.DrawEmoji(img, t, f.px, col, int(math.Round(x+p.x)), int(math.Round(y+asc)), clip)
		case p.rtl:
			f.drawRTL(img, t, col, x+p.x, y, clip)
		default:
			f.plainFace.draw(img, t, col, x+p.x, y, clip)
		}
	}
}

// selSpans are the places (logical pixels) of the bytes [a, b) of the text
func (c *Ctx) selSpans(s string, a, b int, f fontSpec) [][2]float64 {
	if a >= b {
		return nil
	}
	if !hasRTL(s) {
		return [][2]float64{{c.xAt(s, a, f), c.xAt(s, b, f)}}
	}
	out := c.fonts.face(f.style, f.size*c.scale).spans(s, a, b)
	for i := range out {
		out[i][0] /= c.scale
		out[i][1] /= c.scale
	}
	return out
}

// logicalX is runeX by the widths of what is before: not where the caret is
func (c *Ctx) logicalX(s string, f fontSpec) (offs []int, xs []float64) {
	for i := range s {
		offs = append(offs, i)
	}
	offs = append(offs, len(s))
	xs = append(xs, c.fonts.face(f.style, f.size*c.scale).logical(s)...)
	for i := range xs {
		xs[i] /= c.scale
	}
	for len(xs) < len(offs) {
		xs = append(xs, xs[len(xs)-1])
	}
	return offs, xs
}

// --- right to left in the two faces ---------------------------------------

// runsRTL is runs for a text that goes right to left
func (n *nativeFace) runsRTL(s string, f func(run string, sf platform.SystemFont, adv []int, x, dy float64)) float64 {
	type part struct {
		run string
		sf  platform.SystemFont
		adv []int
		dy  float64
	}
	var parts []part
	w := 0.0
	add := func(run string, sf platform.SystemFont, dy float64) {
		adv := sf.Positions(run)
		w += float64(adv[len(adv)-1])
		parts = append(parts, part{run, sf, adv, dy})
	}
	if n.file == nil {
		add(s, n.main, 0)
	} else {
		n.file.split(s, func(run string, has bool) {
			if has {
				add(run, n.main, 0)
			} else {
				sf, dy := n.fallbackFont()
				add(run, sf, dy)
			}
		})
	}
	x := w
	for _, p := range parts {
		x -= float64(p.adv[len(p.adv)-1])
		f(p.run, p.sf, p.adv, x, p.dy)
	}
	return w
}

func (n *nativeFace) positionsRTL(s string) []float64 {
	out := []float64{0}
	n.runsRTL(s, func(_ string, _ platform.SystemFont, adv []int, _, _ float64) {
		from := out[len(out)-1]
		for _, v := range adv[1:] {
			out = append(out, from+float64(v))
		}
	})
	return out
}

func (n *nativeFace) drawRTL(img *image.RGBA, s string, col color.NRGBA, x, y float64, clip image.Rectangle) {
	pre := premul(col)
	n.runsRTL(s, func(run string, sf platform.SystemFont, _ []int, rx, dy float64) {
		px, py := int(math.Round(x+rx)), int(math.Round(y+dy))
		if r, ok := sf.(platform.SystemFontRTL); ok {
			r.DrawRTL(img, run, pre, px, py, clip)
		} else {
			sf.Draw(img, run, pre, px, py, clip)
		}
	})
}

func premul(col color.NRGBA) color.RGBA {
	a := uint32(col.A)
	return color.RGBA{uint8(uint32(col.R) * a / 255), uint8(uint32(col.G) * a / 255), uint8(uint32(col.B) * a / 255), col.A}
}

// rtlRunes are the letters as they are shown right to left
func (g *goFace) rtlRunes(s string) []rune {
	rs := joinArabic([]rune(s), func(r rune) bool { return !g.glyph(r).main })
	for i, r := range rs {
		rs[i] = mirrored(r)
	}
	return rs
}

func (g *goFace) positionsRTL(s string) []float64 {
	out := []float64{0}
	w := 0.0
	for _, r := range g.rtlRunes(s) {
		w += fix(g.glyph(r).adv)
		out = append(out, w)
	}
	return out
}

func (g *goFace) drawRTL(img *image.RGBA, s string, col color.NRGBA, x, y float64, clip image.Rectangle) {
	adv := g.positionsRTL(s)
	w := adv[len(adv)-1]
	for i, r := range g.rtlRunes(s) {
		g.draw(img, string(r), col, x+w-adv[i+1], y, clip)
	}
}
