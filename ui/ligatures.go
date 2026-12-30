package ui

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"sync"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// Ligatures of the code font: its "calt" (contextual alternates) put a
// joined sign in place of -> != <= ===. In JetBrains Mono each sign of a
// ligature keeps its width: all but the last become empty and the last
// draws the whole ligature to its left. So the text keeps its layout: the
// signs replaced are left out of the text and the glyphs that replace them
// drawn over it.

// gsub is the part of a font's GSUB table the ligatures need
type gsub struct {
	data    []byte
	lookups []int // the offsets of the lookups
	calt    []int // the lookups of the feature calt, in order
}

var gsubs [8]struct {
	once sync.Once
	g    *gsub
}

// gsubOf is the table of a built-in font, nil if it has none
func gsubOf(style FontStyle) *gsub {
	e := &gsubs[style&7]
	e.once.Do(func() {
		ff := builtinFont(style)
		e.g = parseGSUB(ff.data)
	})
	return e.g
}

func u16(b []byte, o int) int {
	if o < 0 || o+2 > len(b) {
		return 0
	}
	return int(binary.BigEndian.Uint16(b[o:]))
}

func parseGSUB(font []byte) *gsub {
	if len(font) < 12 {
		return nil
	}
	n := u16(font, 4)
	for i := range n {
		rec := 12 + 16*i
		if rec+16 > len(font) || string(font[rec:rec+4]) != "GSUB" {
			continue
		}
		off := int(binary.BigEndian.Uint32(font[rec+8:]))
		ln := int(binary.BigEndian.Uint32(font[rec+12:]))
		if off+ln > len(font) {
			return nil
		}
		d := font[off : off+ln]
		g := &gsub{data: d}
		fl, ll := u16(d, 6), u16(d, 8)
		for k := range u16(d, ll) {
			g.lookups = append(g.lookups, ll+u16(d, ll+2+2*k))
		}
		seen := map[int]bool{}
		for k := range u16(d, fl) {
			r := fl + 2 + 6*k
			if r+6 > len(d) || string(d[r:r+4]) != "calt" {
				continue
			}
			fo := fl + u16(d, r+4)
			for j := range u16(d, fo+2) {
				li := u16(d, fo+4+2*j)
				if !seen[li] {
					seen[li] = true
					g.calt = append(g.calt, li)
				}
			}
		}
		if len(g.calt) == 0 {
			return nil
		}
		// the lookups in the order of the list
		for i := 1; i < len(g.calt); i++ {
			for j := i; j > 0 && g.calt[j-1] > g.calt[j]; j-- {
				g.calt[j-1], g.calt[j] = g.calt[j], g.calt[j-1]
			}
		}
		return g
	}
	return nil
}

// coverage is the place of the glyph in a coverage table, -1 if it is not in it
func (g *gsub) coverage(o, gl int) int {
	d := g.data
	switch u16(d, o) {
	case 1:
		n := u16(d, o+2)
		lo, hi := 0, n-1
		for lo <= hi {
			m := (lo + hi) / 2
			v := u16(d, o+4+2*m)
			switch {
			case v == gl:
				return m
			case v < gl:
				lo = m + 1
			default:
				hi = m - 1
			}
		}
	case 2:
		n := u16(d, o+2)
		lo, hi := 0, n-1
		for lo <= hi {
			m := (lo + hi) / 2
			r := o + 4 + 6*m
			s, e := u16(d, r), u16(d, r+2)
			switch {
			case gl < s:
				hi = m - 1
			case gl > e:
				lo = m + 1
			default:
				return u16(d, r+4) + gl - s
			}
		}
	}
	return -1
}

// single applies a lookup of single substitutions at the place
func (g *gsub) single(li int, gl int) (int, bool) {
	if li < 0 || li >= len(g.lookups) {
		return gl, false
	}
	d := g.data
	lo := g.lookups[li]
	if u16(d, lo) != 1 {
		return gl, false
	}
	for s := range u16(d, lo+4) {
		st := lo + u16(d, lo+6+2*s)
		k := g.coverage(st+u16(d, st+2), gl)
		if k < 0 {
			continue
		}
		switch u16(d, st) {
		case 1:
			return (gl + u16(d, st+4)) & 0xFFFF, true
		case 2:
			if k < u16(d, st+4) {
				return u16(d, st+6+2*k), true
			}
		}
	}
	return gl, false
}

// apply runs a lookup over the glyphs
func (g *gsub) apply(li int, gls []int, depth int) {
	if li < 0 || li >= len(g.lookups) || depth > 4 {
		return
	}
	d := g.data
	lo := g.lookups[li]
	switch u16(d, lo) {
	case 1:
		for i := range gls {
			if v, ok := g.single(li, gls[i]); ok {
				gls[i] = v
			}
		}
	case 6:
		for i := 0; i < len(gls); {
			step := 1
			for s := range u16(d, lo+4) {
				st := lo + u16(d, lo+6+2*s)
				if u16(d, st) != 3 {
					continue
				}
				if n, ok := g.chain3(st, gls, i, depth); ok {
					step = max(n, 1)
					break
				}
			}
			i += step
		}
	}
}

// chain3 matches a chained context of coverages (format 3) at i and makes
// its substitutions; the length of its input
func (g *gsub) chain3(st int, gls []int, i, depth int) (int, bool) {
	d := g.data
	o := st + 2
	nb := u16(d, o)
	for k := range nb { // backtrack, back from i
		j := i - 1 - k
		if j < 0 || g.coverage(st+u16(d, o+2+2*k), gls[j]) < 0 {
			return 0, false
		}
	}
	o += 2 + 2*nb
	ni := u16(d, o)
	for k := range ni {
		j := i + k
		if j >= len(gls) || g.coverage(st+u16(d, o+2+2*k), gls[j]) < 0 {
			return 0, false
		}
	}
	o += 2 + 2*ni
	na := u16(d, o)
	for k := range na {
		j := i + ni + k
		if j >= len(gls) || g.coverage(st+u16(d, o+2+2*k), gls[j]) < 0 {
			return 0, false
		}
	}
	o += 2 + 2*na
	for k := range u16(d, o) {
		r := o + 2 + 4*k
		at, li := i+u16(d, r), u16(d, r+2)
		if at >= len(gls) {
			continue
		}
		if v, ok := g.single(li, gls[at]); ok {
			gls[at] = v
		} else if li < len(g.lookups) && u16(d, g.lookups[li]) == 6 {
			g.apply(li, gls[at:at+1], depth+1)
		}
	}
	return ni, true
}

// ligature is a glyph of a ligature at the byte at of a text
type ligature struct {
	at  int
	gid int // 0: the sign is left out
}

var ligSigns = "-<>=!:|&*/+.~#%?_;\\$^[]{}()@w"

// ligaturesOf are the glyphs that join the signs of an ASCII text in the
// font, nil if none does
func ligaturesOf(s string, style FontStyle) []ligature {
	if style&Mono == 0 {
		return nil
	}
	any := false
	for i := 0; i+1 < len(s); i++ {
		if c := s[i]; c < 0x80 && c != ' ' && indexByte(ligSigns, c) && indexByte(ligSigns, s[i+1]) {
			any = true
			break
		}
	}
	if !any {
		return nil
	}
	g := gsubOf(style)
	if g == nil {
		return nil
	}
	ff := builtinFont(style)
	gls := make([]int, len(s))
	orig := make([]int, len(s))
	ff.mu.Lock()
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			gls[i] = 0
			continue
		}
		gi, _ := ff.f.GlyphIndex(&ff.buf, rune(c))
		gls[i] = int(gi)
	}
	ff.mu.Unlock()
	copy(orig, gls)
	for _, li := range g.calt {
		g.apply(li, gls, 0)
	}
	var out []ligature
	for i := range gls {
		if gls[i] != orig[i] && s[i] < 0x80 {
			out = append(out, ligature{at: i, gid: gls[i]})
		}
	}
	return out
}

func indexByte(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return true
		}
	}
	return false
}

// glyphFaces are the faces that draw glyphs by their numbers
var glyphFaces = map[faceKey]*glyphFace{}

type glyphFace struct {
	style FontStyle
	px    float64
	asc   float64
	masks map[[2]int]*glyphMask
	buf   sfnt.Buffer
}

func glyphFaceOf(style FontStyle, px float64) *glyphFace {
	k := faceKey{style & 7, max(4, int(px*4+0.5))}
	if f := glyphFaces[k]; f != nil {
		return f
	}
	f := &glyphFace{style: style & 7, px: float64(k.px4) / 4, masks: map[[2]int]*glyphMask{}}
	ff := builtinFont(style)
	m, _ := ff.f.Metrics(&f.buf, fixed.Int26_6(f.px*64), 0)
	f.asc = fix(m.Ascent)
	glyphFaces[k] = f
	return f
}

// mask is the glyph's mask with its origin k quarters into a pixel
func (f *glyphFace) mask(gid, k int) *glyphMask {
	key := [2]int{gid, k}
	if m := f.masks[key]; m != nil {
		return m
	}
	m := &glyphMask{}
	f.masks[key] = m
	ff := builtinFont(f.style)
	ff.mu.Lock()
	segs, err := ff.f.LoadGlyph(&f.buf, sfnt.GlyphIndex(gid), fixed.Int26_6(f.px*64), nil)
	ff.mu.Unlock()
	if err != nil || len(segs) == 0 {
		return m
	}
	b := segs.Bounds()
	dx := float64(k) / 4
	x0, y0 := int(math.Floor(fix(b.Min.X)+dx))-1, int(math.Floor(fix(b.Min.Y)))-1
	x1, y1 := int(math.Ceil(fix(b.Max.X)+dx))+1, int(math.Ceil(fix(b.Max.Y)))+1
	w, h := x1-x0, y1-y0
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return m
	}
	r := vector.NewRasterizer(w, h)
	pt := func(p fixed.Point26_6) (float32, float32) {
		return float32(fix(p.X) + dx - float64(x0)), float32(fix(p.Y) - float64(y0))
	}
	for _, s := range segs {
		switch s.Op {
		case sfnt.SegmentOpMoveTo:
			r.MoveTo(pt(s.Args[0]))
		case sfnt.SegmentOpLineTo:
			r.LineTo(pt(s.Args[0]))
		case sfnt.SegmentOpQuadTo:
			ax, ay := pt(s.Args[0])
			bx, by := pt(s.Args[1])
			r.QuadTo(ax, ay, bx, by)
		case sfnt.SegmentOpCubeTo:
			ax, ay := pt(s.Args[0])
			bx, by := pt(s.Args[1])
			cx, cy := pt(s.Args[2])
			r.CubeTo(ax, ay, bx, by, cx, cy)
		}
	}
	a := image.NewAlpha(image.Rect(0, 0, w, h))
	r.Draw(a, a.Bounds(), image.Opaque, image.Point{})
	m.r = image.Rect(x0, y0, x1, y1)
	m.pix = a.Pix
	return m
}

// draw draws the glyph with its origin at x on the baseline of a line
// whose top is y
func (f *glyphFace) draw(img *image.RGBA, gid int, col color.NRGBA, x, y float64, clip image.Rectangle) {
	at := fixed.Int26_6(math.Round(x*64)) + 8
	m := f.mask(gid, int(at&63)>>4)
	if len(m.pix) > 0 {
		blendMask(img, m, at.Floor(), int(math.Round(y+f.asc)), col, clip.Intersect(img.Rect))
	}
}
