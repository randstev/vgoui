package ui

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// edRows maps the document's lines to the rows the editor shows: a row a
// line, or with Wrap the rows each line is wrapped into at the editor's
// width
type edRows struct {
	wrap   bool // the rows are made line by line: wrapped, or some hidden by folds
	lines  int
	cum    []int   // wrap: the first row of each line; the total at the end
	starts [][]int // wrap: the byte offset where each row of a line starts

	// what the rows were made for
	doc            *TextDoc
	ver, width, ts int
	foldVer        int
	folded         bool // some lines are hidden
	f              fontSpec
	scale          float64
	cache          map[string][]int // the rows of a line's text, at this width
}

func (r *edRows) total() int {
	if !r.wrap {
		return r.lines
	}
	return r.cum[len(r.cum)-1]
}

// lineRow is the first row of the line
func (r *edRows) lineRow(l int) int {
	if !r.wrap {
		return l
	}
	return r.cum[l]
}

// rowsOf are the starts of the rows of the line
func (r *edRows) rowsOf(l int) []int {
	if !r.wrap {
		return zeroStart
	}
	return r.starts[l]
}

var zeroStart = []int{0}

// noRows are the rows of a hidden line
var noRows = []int{}

// span is the bytes [s, e) of the line that its row k shows
func (r *edRows) span(line string, l, k int) (s, e int) {
	st := r.rowsOf(l)
	if len(st) == 0 {
		return 0, 0
	}
	k = max(0, min(k, len(st)-1))
	s, e = min(st[k], len(line)), len(line)
	if k+1 < len(st) {
		e = max(s, min(st[k+1], len(line)))
	}
	return s, e
}

// rowOf is the row the position is shown on
func (r *edRows) rowOf(p Pos) int {
	st := r.rowsOf(p.Line)
	k := 0
	for k+1 < len(st) && st[k+1] <= p.Col {
		k++
	}
	return r.lineRow(p.Line) + k
}

// at is the line of a row and the row's index in it
func (r *edRows) at(row int) (l, k int) {
	if !r.wrap {
		return row, 0
	}
	row = max(0, min(row, r.total()-1))
	l = sort.Search(r.lines, func(i int) bool { return r.cum[i+1] > row })
	return l, row - r.cum[l]
}

// updateRows makes the rows for the document as it is now
func (c *Ctx) updateRows(r *edRows, d *TextDoc, wrap bool, width, ts int, f fontSpec) {
	width = max(width, 40)
	if !wrap && len(d.folds) == 0 {
		*r = edRows{lines: d.Lines(), cache: r.cache}
		return
	}
	if r.wrap && r.doc == d && r.ver == d.Version() && r.lines == d.Lines() && r.width == width && r.ts == ts && r.f == f && r.scale == c.scale &&
		r.foldVer == d.foldVer && r.folded == (len(d.folds) > 0) {
		return
	}
	hidden := d.hidden()
	r.foldVer, r.folded = d.foldVer, len(d.folds) > 0
	if r.cache == nil || r.width != width || r.ts != ts || r.f != f || r.scale != c.scale || len(r.cache) > 4*d.Lines()+1024 {
		r.cache = map[string][]int{}
	}
	r.doc = d
	r.wrap, r.lines, r.ver, r.width, r.ts, r.f, r.scale = true, d.Lines(), d.Version(), width, ts, f, c.scale
	r.cum = append(r.cum[:0], 0)
	r.starts = r.starts[:0]
	cw := c.measure("0", f) // the mono font's advance, for a quick test of short lines
	for l, line := range d.lines {
		var st []int
		if hidden != nil && hidden[l] {
			st = noRows
		} else if !wrap || short(line, ts, cw, float64(width)) {
			st = zeroStart
		} else if cached, ok := r.cache[line]; ok {
			st = cached
		} else {
			st = c.wrapLine(line, float64(width), ts, f)
			r.cache[line] = st
		}
		r.starts = append(r.starts, st)
		r.cum = append(r.cum, r.cum[len(r.cum)-1]+len(st))
	}
}

// short tells whether an ASCII line surely fits in the width
func short(line string, ts int, cw, width float64) bool {
	cols := 0
	for i := 0; i < len(line); i++ {
		switch b := line[i]; {
		case b == '\t':
			cols += ts - cols%ts
		case b >= utf8.RuneSelf:
			return false
		default:
			cols++
		}
	}
	return float64(cols)*cw <= width
}

// wrapLine is where the rows of a line start: after the last space that
// lets a row fit, or between characters in a word longer than a row
func (c *Ctx) wrapLine(line string, width float64, ts int, f fontSpec) []int {
	offs, xs := c.lineXsNew(line, ts, f, true)
	starts := []int{0}
	s, sx := 0, 0.0 // the row's start and its x
	brk := -1       // the index in offs of the last break, after a space
	for k := 1; k < len(offs); k++ {
		o := offs[k]
		if xs[k]-sx > width && offs[k-1] > s {
			// the rune before o overflows: break at the last space, or before it
			at := k - 1
			if brk > 0 && offs[brk] > s {
				at = brk
			}
			// not inside a character of several runes (an emoji, an accent)
			for at > 0 && offs[at] > s && clusterStart(line, offs[at]) != offs[at] {
				at--
			}
			if offs[at] <= s { // a character wider than the row: the row ends after it
				at = k - 1
				for at+1 < len(offs) && clusterStart(line, offs[at]) != offs[at] {
					at++
				}
				if offs[at] >= len(line) {
					break
				}
			}
			s, sx = offs[at], xs[at]
			starts = append(starts, s)
			brk = -1
			k = at
			continue
		}
		if o < len(line) && line[o-1] == ' ' && line[o] != ' ' {
			brk = k
		}
	}
	return starts
}

// rowAlone tells that the row [s, e) of a line is laid out by itself: in a
// text that goes right to left the rows are not parts of one long line
func rowAlone(line string, s, e int) bool {
	return (s > 0 || e < len(line)) && hasRTL(line)
}

// rowColX is the x of the column in the row [s, e) of the line
func (c *Ctx) rowColX(line string, s, e, col, ts int, f fontSpec) float64 {
	if rowAlone(line, s, e) {
		return c.colX(line[s:e], col-s, ts, f)
	}
	return c.colX(line, col, ts, f) - c.colX(line, s, ts, f)
}

// lineW is the width of a line
func (c *Ctx) lineW(line string, ts int, f fontSpec) float64 {
	if hasRTL(line) {
		disp, _ := expandTabs(line, ts)
		return c.measure(disp, f)
	}
	return c.colX(line, len(line), ts, f)
}

// lineSpans are the places of the columns [a, b) of a line
func (c *Ctx) lineSpans(line string, a, b, ts int, f fontSpec) [][2]float64 {
	if !hasRTL(line) {
		return [][2]float64{{c.colX(line, a, ts, f), c.colX(line, b, ts, f)}}
	}
	disp, m := expandTabs(line, ts)
	if m != nil {
		a, b = m[a], m[b]
	}
	return c.selSpans(disp, a, b, f)
}

// colAtIn is the offset in [s, e] of the line nearest to x from the row's start
func (c *Ctx) colAtIn(line string, x float64, s, e, ts int, f fontSpec) int {
	if rowAlone(line, s, e) {
		return s + c.colAtIn(line[s:e], x, 0, e-s, ts, f)
	}
	offs, xs := c.lineXs(line, ts, f)
	x += c.colX(line, s, ts, f)
	best, bestD := s, -1.0
	for k, o := range offs {
		if o < s || o > e {
			continue
		}
		d := xs[k] - x
		if d < 0 {
			d = -d
		}
		if (bestD < 0 || d < bestD) && clusterStart(line, o) == o {
			best, bestD = o, d
		}
	}
	return best
}

var _ = strings.IndexByte
