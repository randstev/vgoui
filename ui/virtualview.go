package ui

import (
	"image"
	"math"

	"github.com/randstev/vgoui/internal/platform"
)

// virtual is what a VirtualView keeps in its Scroller: where it is (a row
// and the place of its top in the view) and the heights of the rows
// measured so far. The rows not measured are as high as the average.
type virtual struct {
	heights map[uint64]int32 // by key, at the width w
	w       int
	sum     float64 // of the heights measured: their average is the estimate
	n       float64
	has     bool    // the anchor is set
	anchor  uint64  // the key of the row across the top of the view
	idx     int     // its index when it was seen
	y       float64 // its top from the top of the view (≤ 0, or the padding at the start)
	atEnd   bool
	started bool
	reveal  int // RevealRow: the row + 1, 0 none
	fits    bool

	drag       bool // the thumb of the bar
	grab       int
	off0       float64
	p0, pEnd   float64 // the positions (a row and its part) of the start and the end
	shown      [2]int  // the rows seen, -1 none
	first      int     // the rows recorded
	keys       []uint64
	key        func(int) uint64 // of the last run, and its count
	count      int
	tops, bots []int // of the rows recorded, from the top of the view, after the layout
}

// the largest number of heights kept; beyond it they are forgotten
const virtualKeep = 1 << 16

func (s *Scroller) virt() *virtual {
	if s.v == nil {
		s.v = &virtual{shown: [2]int{-1, -1}}
	}
	return s.v
}

// RevealRow scrolls a VirtualView to show row i in its middle at the next
// run, unless it is seen whole already
func (s *Scroller) RevealRow(i int) { s.virt().reveal = i + 1 }

// Rows are the first and the last row of a VirtualView in sight, -1 when
// none is
func (s *Scroller) Rows() (first, last int) {
	if s.v == nil {
		return -1, -1
	}
	return s.v.shown[0], s.v.shown[1]
}

// est is the height of a row not measured yet
func (v *virtual) est(def int) float64 {
	if v.n > 0 {
		return v.sum / v.n
	}
	return float64(def)
}

func (v *virtual) measured(k uint64, h int) {
	if v.heights == nil {
		v.heights = map[uint64]int32{}
	}
	if old, ok := v.heights[k]; ok {
		v.sum += float64(h - int(old))
	} else {
		if len(v.heights) >= virtualKeep {
			avg := v.sum / v.n
			clear(v.heights)
			v.sum, v.n = avg*64, 64
		}
		v.sum += float64(h)
		v.n++
	}
	v.heights[k] = int32(h)
}

// vgeom answers the heights of the rows of one run
type vgeom struct {
	v     *virtual
	key   func(int) uint64
	count int
	gap   float64
	def   float64
}

// slot is the height of row i with the gap after it
func (g *vgeom) slot(i int) float64 {
	h := g.def
	if h0, ok := g.v.heights[g.key(i)]; ok {
		h = float64(h0)
	}
	if i < g.count-1 {
		h += g.gap
	}
	return h
}

// norm moves the anchor to the row across the top of the view
func (g *vgeom) norm(idx int, y float64) (int, float64) {
	idx = max(0, min(idx, g.count-1))
	for y > 0 && idx > 0 {
		idx--
		y -= g.slot(idx)
	}
	for idx < g.count-1 && y+g.slot(idx) <= 0 {
		y += g.slot(idx)
		idx++
	}
	return idx, y
}

// end is the anchor at the end: the last row's bottom on the padding at
// the bottom of the view of height h; the start when all of it fits
func (g *vgeom) end(h, pad float64) (int, float64) {
	i := g.count - 1
	y := h - pad - g.slot(i)
	for y > 0 && i > 0 {
		i--
		y -= g.slot(i)
	}
	if i == 0 && y > pad {
		return 0, pad
	}
	return i, y
}

// pos is the place of an anchor as a fractional row
func (g *vgeom) pos(idx int, y float64) float64 {
	if g.count == 0 {
		return 0
	}
	return float64(idx) - y/math.Max(g.slot(idx), 1)
}

// at is the anchor of a fractional row
func (g *vgeom) at(p float64) (int, float64) {
	idx := max(0, min(int(math.Floor(p)), g.count-1))
	return idx, -(p - float64(idx)) * g.slot(idx)
}

// findKey is the index of the row of key k, looked for near the last
// index, then by halves (keys that grow with the index), then in all.
// When it is gone: where it would be in keys that grow, else near.
func findKey(count int, key func(int) uint64, k uint64, hint int) (int, bool) {
	hint = max(0, min(hint, count-1))
	for d := 0; d < 1024; d++ {
		if i := hint + d; i < count && key(i) == k {
			return i, true
		}
		if i := hint - d; d > 0 && i >= 0 && key(i) == k {
			return i, true
		}
		if hint+d >= count && hint-d < 0 {
			return hint, false
		}
	}
	lo, hi := 0, count
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if key(m) < k {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < count && key(lo) == k {
		return lo, true
	}
	sorted := key(0) <= key(count-1)
	if count <= 1<<22 {
		for i := range count {
			if key(i) == k {
				return i, true
			}
		}
	}
	if sorted {
		return min(lo, count-1), false
	}
	return hint, false
}

// VirtualView is a ScrollView of count rows of any heights that records
// only the rows in sight: a log of millions of lines, a chat of a long
// history. row(i) records row i (in a column of its own, under the ID of
// its key); key(i) is a number that stays with the row when rows are
// added or removed before it (nil: the index). Keys that grow with i are
// found quickest. The heights of the rows are measured when they are
// shown; the others are taken to be as high as the average. What is read
// stays in place when rows above it are added, removed or change their
// height; with s.End it follows the end (see Scroller). s.RevealRow(i)
// shows row i, s.Rows() tells what is in sight. Its bar moves through the
// rows in proportion to their number. It takes the keyboard focus: the
// arrows, Page Up and Down, Home and End scroll it.
func (c *Ctx) VirtualView(id string, s *Scroller, count int, key func(i int) uint64, row func(i int)) {
	i := c.add(kVirtual, id, fHover|fFocus|fWheel|fClip)
	n := &c.rec.nodes[i]
	nid := n.id
	if key == nil {
		key = func(i int) uint64 { return uint64(i) }
	}
	count = max(count, 0)
	v := s.virt()
	pad := float64(n.padding())
	lineH := c.lineH()
	g := &vgeom{v: v, key: key, count: count, gap: float64(c.gapOf(n)), def: v.est(lineH + 4)}
	if !v.started {
		v.started, v.atEnd = true, s.End
		v.y = pad
	}
	p := c.prev(nid)
	viewH := 0
	var at image.Point
	if p != nil {
		at = p.r.Size()
		viewH = p.r.Dy()
	} else {
		_, viewH = c.win.Size()
	}
	c.assumed = append(c.assumed, assumedSize{nid, at})
	H := float64(viewH)

	// where it was: the row of the anchor, wherever it went
	if count > 0 && v.has {
		if k, ok := findKey(count, key, v.anchor, v.idx); ok {
			v.idx = k
		} else {
			v.idx, v.y = k, 0
		}
	} else {
		v.idx = max(0, min(v.idx, count-1))
	}
	toEnd := false
	switch s.cmd {
	case 1:
		v.idx, v.y, v.atEnd = 0, pad, false
	case 2:
		v.atEnd, toEnd = true, true
	}
	s.cmd = 0
	// a row to show, once it was laid out: is it in sight already?
	if r := v.reveal - 1; r >= 0 && r < count && p != nil {
		if r < v.first || r >= v.first+len(v.tops) || v.tops[r-v.first] < 0 || v.bots[r-v.first] > viewH {
			h := g.slot(r) - g.gap
			v.idx, v.y, v.atEnd = r, 0, false
			if h < H {
				v.y = math.Round((H - h) / 2)
			}
		}
	}
	if p != nil || v.reveal > count {
		v.reveal = 0
	}
	// the user: the wheel, the bar, the keys
	moved := false
	if p != nil && count > 0 {
		bar := c.barOf(p.r) // on the left right to left
		content, off := p.content, p.hi
		maxOff := float64(content - viewH)
		switch c.ev.kind {
		case evWheel:
			if c.wheelTarget == nid && !c.ev.used && !v.fits {
				_, dy := c.wheelBy(3 * float64(lineH))
				v.y += dy
				moved = true
				c.ev.used = true
			}
		case evDown:
			if c.active == nid && c.ptr.In(bar) && p.sub {
				y0, y1 := scrollThumb(bar, content, off)
				switch {
				case c.ptr.Y < y0:
					v.y += H - float64(lineH)
					moved = true
				case c.ptr.Y >= y1:
					v.y -= H - float64(lineH)
					moved = true
				default:
					v.drag, v.grab, v.off0 = true, c.ptr.Y, off
				}
			}
		case evMove:
			if c.active == nid && v.drag && maxOff > 0 {
				y0, y1 := scrollThumb(bar, content, v.off0)
				if room := float64(bar.Dy() - (y1 - y0)); room > 0 {
					f := math.Max(0, math.Min(1, (v.off0+float64(c.ptr.Y-v.grab)*maxOff/room)/maxOff))
					v.idx, v.y = g.at(v.p0 + f*(v.pEnd-v.p0))
					if f <= 0 {
						v.idx, v.y = 0, pad
					}
					moved = true
					if f >= 1 {
						v.atEnd, toEnd, moved = true, true, false
					}
				}
			}
		case evKey:
			if c.focus == nid && !c.ev.used {
				used := true
				switch c.ev.key {
				case platform.KeyArrowUp:
					v.y += float64(lineH)
				case platform.KeyArrowDown:
					v.y -= float64(lineH)
				case platform.KeyPageUp:
					v.y += H - float64(lineH)
				case platform.KeyPageDown:
					v.y -= H - float64(lineH)
				case platform.KeyHome:
					v.idx, v.y = 0, pad
				case platform.KeyEnd:
					v.atEnd, toEnd = true, true
				default:
					used = false
				}
				moved = used && !toEnd
				c.ev.used = c.ev.used || used
			}
		}
		if c.active != nid {
			v.drag = false
		}
	}
	if moved {
		v.atEnd = false
	}
	// the rows to record
	bottom := count > 0 && v.atEnd && (s.End || toEnd)
	first, last, ord := 0, -1, -1
	if count > 0 {
		if bottom {
			ei, ey := g.end(H, pad)
			v.idx, v.y = ei, ey
			first, last = max(0, ei-1), count-1
		} else {
			v.idx, v.y = g.norm(v.idx, v.y)
			if v.idx == 0 && v.y > pad {
				v.y = pad
			}
			if ei, ey := g.end(H, pad); v.idx > ei || v.idx == ei && v.y < ey {
				v.idx, v.y = ei, ey
				v.atEnd = true
			}
			first = max(0, v.idx-1)
			acc, j := v.y, v.idx
			for j < count && acc < H {
				acc += g.slot(j)
				j++
			}
			last = min(count-1, j)
			ord = v.idx - first
		}
	}
	n = &c.rec.nodes[i]
	n.ival, n.cols, n.val, n.ext = first, ord, v.y, s
	n.sub = count > 0 && !v.fits
	if p != nil {
		n.content, n.hi = p.content, p.hi
	}
	v.first, v.key, v.count = first, key, count
	v.keys = v.keys[:0]
	old := c.begin(i)
	for r := first; r <= last; r++ {
		k := key(r)
		v.keys = append(v.keys, k)
		c.PushID(int(k))
		ri := c.add(kCol, "", 0)
		o := c.begin(ri)
		row(r)
		c.nx.clear()
		c.end(o)
		c.PopID()
	}
	c.end(old)
	c.feeds = append(c.feeds, nid)
	c.last, c.lastIdx = nid, i
}

// placeVirtual places the rows recorded: the anchor at its place, the
// others above and below it; at the end, the last one at the bottom
func (c *Ctx) placeVirtual(t *tree, n *node, r image.Rectangle) {
	pad := n.padding()
	x0, x1 := r.Min.X+pad, r.Max.X-pad
	if n.sub {
		x1 = min(x1, r.Max.X-c.theme.ScrollBarSize)
	}
	gap := c.gapOf(n)
	total, before, k := 0, 0, 0
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		if k == n.cols {
			before = total
		}
		if k > 0 {
			total += gap
		}
		total += t.nodes[ch].nh
		k++
	}
	var y int
	if n.cols < 0 { // at the end
		y = r.Max.Y - pad - total
		if n.ival == 0 && y > r.Min.Y+pad {
			y = r.Min.Y + pad
		}
	} else {
		y = r.Min.Y + int(math.Round(n.val)) - before
		if n.cols > 0 {
			y -= gap
		}
	}
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		h := t.nodes[ch].nh
		c.place(t, ch, image.Rect(x0, y, x1, y+h))
		y += h + gap
	}
}

// afterVirtual measures the rows placed, keeps the view inside its rows
// (a correction runs view again) and sets what the Scroller tells
func (c *Ctx) afterVirtual(t *tree, i int32) {
	n := &t.nodes[i]
	s, _ := n.ext.(*Scroller)
	if s == nil || s.v == nil {
		return
	}
	v := s.v
	top, viewH := n.r.Min.Y, n.r.Dy()
	pad := n.padding()
	gap := c.gapOf(n)
	v.tops, v.bots = v.tops[:0], v.bots[:0]
	k := 0
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		if k == 0 {
			if w := m.r.Dx(); w != v.w { // another width: other heights
				clear(v.heights)
				v.w = w
			}
		}
		if k < len(v.keys) {
			v.measured(v.keys[k], m.r.Dy())
		}
		v.tops = append(v.tops, m.r.Min.Y-top)
		v.bots = append(v.bots, m.r.Max.Y-top)
		k++
	}
	rows := len(v.tops)
	if rows == 0 {
		v.has, v.atEnd = false, v.atEnd || s.End
		v.shown = [2]int{-1, -1}
		v.fits = true
		set := func(st, en bool) {
			if s.start != st || s.end != en {
				c.again = true
			}
			s.start, s.end = st, en
		}
		set(true, true)
		s.above, s.below, s.view, s.content = 0, 0, viewH, 0
		return
	}
	lastIdx := v.first + rows - 1
	cnt := v.count
	firstTop, lastBot := v.tops[0], v.bots[rows-1]
	// inside its rows: no room above the first, none below the last
	d := 0
	switch {
	case v.first == 0 && firstTop > pad:
		d = pad - firstTop
	case lastIdx == cnt-1 && lastBot < viewH-pad && !(v.first == 0 && firstTop >= pad):
		d = viewH - pad - lastBot
		if v.first == 0 {
			d = min(d, pad-firstTop)
		}
	}
	if d != 0 {
		for j := range v.tops {
			v.tops[j] += d
			v.bots[j] += d
		}
		c.again = true
		firstTop, lastBot = v.tops[0], v.bots[rows-1]
	}
	// the anchor: the row across the top
	a := rows - 1
	for j := range rows {
		if v.bots[j]+gap > 0 {
			a = j
			break
		}
	}
	v.has, v.anchor, v.idx, v.y = true, v.keys[a], v.first+a, float64(v.tops[a])
	// more rows are needed: rows were higher or lower than taken
	if firstTop > 0 && v.first > 0 || lastBot < viewH && lastIdx < cnt-1 {
		c.again = true
	}
	v.atEnd = lastIdx == cnt-1 && lastBot <= viewH-pad+1
	fits := v.first == 0 && lastIdx == cnt-1 && firstTop >= pad-1 && lastBot <= viewH-pad+1
	if fits != v.fits {
		v.fits = fits
		c.again = true
	}
	was := v.shown
	v.shown = [2]int{-1, -1}
	defer func() {
		if v.shown != was { // view asks Rows: once more with the answer
			c.again = true
		}
	}()
	for j := range rows {
		if v.bots[j] > 0 && v.tops[j] < viewH {
			if v.shown[0] < 0 {
				v.shown[0] = v.first + j
			}
			v.shown[1] = v.first + j
		}
	}
	// the bar: the rows in proportion to their number
	g := &vgeom{v: v, key: v.key, count: cnt, gap: float64(gap), def: v.est(c.lineH() + 4)}
	v.p0 = g.pos(0, float64(pad))
	ei, ey := g.end(float64(viewH), float64(pad))
	v.pEnd = g.pos(ei, ey)
	cur := g.pos(v.idx, v.y)
	avg := (v.est(c.lineH()+4) + float64(gap))
	content := int(math.Round(float64(cnt)*avg)) + 2*pad
	content = max(content, viewH+1)
	frac := 0.0
	if v.pEnd > v.p0 {
		frac = math.Max(0, math.Min(1, (cur-v.p0)/(v.pEnd-v.p0)))
	}
	if v.atEnd {
		frac = 1
	}
	if fits {
		content = viewH
	}
	n.content, n.hi = content, frac*float64(content-viewH)
	start := v.first == 0 && firstTop >= pad-1
	if v.reveal != 0 { // a row to show at the next run: not yet where it goes
		start, v.atEnd = false, false
		c.again = true
	}
	if start != s.start || v.atEnd != s.end {
		c.again = true
	}
	s.start, s.end = start, v.atEnd
	s.view, s.content = viewH, content
	s.above = int(math.Round(n.hi))
	s.below = max(0, content-viewH-s.above)
}

// paintVirtualBar draws the bar of a VirtualView
func (c *Ctx) paintVirtualBar(p *painter, n *node) {
	if !n.sub {
		return
	}
	bar := n.r
	bar.Min.X = bar.Max.X - c.theme.ScrollBarSize
	c.paintBar(p, bar, n.content, n.hi)
}
