package ui

import (
	"image"
	"math"
	"time"
)

// Motion: nodes that glide to their new places instead of jumping, and
// the scrolls that move by themselves while something is dragged near
// their edges.

// glideTime is how long a glide takes
const glideTime = 200 * time.Millisecond

// glideMark is a Glide of the run: the index of the node it was given to
type glideMark struct {
	at  int32
	key int
}

// glide is a node that glides: where the layout put it last, and the
// offset it is shown at, going to nothing
type glide struct {
	pos   image.Point // its place, the scrolls around it left out
	from  [2]float64  // the offset at start
	start time.Time
	seen  uint32
	land  *image.Point // where it was let go, in the window: it glides from there
}

// at is the offset of the node at the time
func (g *glide) at(now time.Time) (float64, float64) {
	if g.from == [2]float64{} {
		return 0, 0
	}
	k := float64(now.Sub(g.start)) / float64(glideTime)
	if k >= 1 {
		g.from = [2]float64{}
		return 0, 0
	}
	k = 1 - k
	e := k * k * k // the end of an ease-out cubic
	return g.from[0] * e, g.from[1] * e
}

// Glide makes the next node glide to its new place when its place changes,
// instead of jumping there: a card moved to another column, the cards that
// make room for it, a row of a list sorted. key names it among the nodes
// that glide in the window (the id of the item); with it the node glides
// from one container to another too. What the window's size or a scroll
// moves does not glide. It costs nothing while nothing moves.
//
//	u.Glide(card.id).Look(cardLook).Col(func() { ... })
func (c *Ctx) Glide(key int) *Ctx {
	c.dnd.marks = append(c.dnd.marks, glideMark{at: int32(len(c.rec.nodes)), key: key})
	return c
}

// unscrolled is the place of the shown node with the scrolls around it at
// their starts
func unscrolled(t *tree, i int32) image.Point {
	p := t.nodes[i].r.Min
	for a := t.nodes[i].parent; a > rootOverlay; a = t.nodes[a].parent {
		if m := &t.nodes[a]; m.kind == kScroll {
			p.Y += int(m.val)
			if m.sub && t.rtl { // mirrored: what scrolls on moves right
				p.X -= m.sel0
			} else if m.sub {
				p.X += m.sel0
			}
		}
	}
	return p
}

// shiftTree moves the node i and what it holds by d
func shiftTree(t *tree, i int32, d image.Point) {
	n := &t.nodes[i]
	n.r = n.r.Add(d)
	if !n.inner.Empty() {
		n.inner = n.inner.Add(d)
	}
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		shiftTree(t, ch, d)
	}
}

// landGlide makes the node of the key glide from where it was let go, at
// the next layout
func (c *Ctx) landGlide(key int, at image.Point) {
	if c.dnd.moving == nil {
		c.dnd.moving = map[int]*glide{}
	}
	g := c.dnd.moving[key]
	if g == nil {
		g = &glide{}
		c.dnd.moving[key] = g
	}
	g.land = &at
	g.seen = c.runs
}

// glideAll moves the nodes given a Glide from where they were shown to
// where the layout put them, a little more each frame
func (c *Ctx) glideAll() {
	t := c.shown
	marks := c.dnd.marks
	c.dnd.marks = c.dnd.marks[:0]
	clear(c.dnd.shift)
	if len(marks) == 0 && len(c.dnd.moving) == 0 {
		return
	}
	if c.dnd.moving == nil {
		c.dnd.moving = map[int]*glide{}
		c.dnd.shift = map[uint64]image.Point{}
	}
	now := time.Now()
	size := t.nodes[rootMain].r.Size()
	resized := size != c.dnd.winSize
	c.dnd.winSize = size
	for _, m := range marks {
		if int(m.at) >= len(t.nodes) || m.at <= rootOverlay {
			continue
		}
		n := &t.nodes[m.at]
		// what a gliding node around it moved it by: its place is without it
		var held image.Point
		for a := n.parent; a > rootOverlay; a = t.nodes[a].parent {
			if d, ok := c.dnd.shift[t.nodes[a].id]; ok {
				held = d
				break
			}
		}
		pos := unscrolled(t, m.at).Sub(held)
		g := c.dnd.moving[m.key]
		switch {
		case g == nil:
			c.dnd.moving[m.key] = &glide{pos: pos, seen: c.runs}
			continue
		case g.seen == c.runs && g.land == nil:
			continue // a key given twice: the first
		case g.land != nil:
			win := n.r.Min.Sub(held) // where it is in the window
			g.from = [2]float64{float64(g.land.X - win.X), float64(g.land.Y - win.Y)}
			g.start, g.land, g.pos = now, nil, pos
		case resized:
			g.pos, g.from = pos, [2]float64{}
		case pos != g.pos:
			x, y := g.at(now) // from where it is shown now
			g.from = [2]float64{x + float64(g.pos.X-pos.X), y + float64(g.pos.Y-pos.Y)}
			g.start, g.pos = now, pos
		}
		g.seen = c.runs
		x, y := g.at(now)
		own := image.Pt(int(math.Round(x)), int(math.Round(y)))
		if own != (image.Point{}) {
			c.animating = true
		}
		if d := own.Sub(held); d != (image.Point{}) {
			shiftTree(t, m.at, d)
		}
		if own != (image.Point{}) || held != (image.Point{}) {
			c.dnd.shift[n.id] = own
		}
	}
	for k, g := range c.dnd.moving {
		if g.seen != c.runs {
			delete(c.dnd.moving, k)
		}
	}
}

// dragScroll scrolls the scrolls whose edge the pointer is near while a
// DragSource is dragged: the faster the nearer, and on beyond an edge at
// the window's
func (c *Ctx) dragScroll() {
	if !c.drag.on || c.drag.landed || c.active == 0 {
		c.dnd.scrolledAt = time.Time{}
		return
	}
	now := time.Now()
	dt := now.Sub(c.dnd.scrolledAt).Seconds()
	if c.dnd.scrolledAt.IsZero() || dt > 0.1 {
		dt = 1.0 / 60
	}
	c.dnd.scrolledAt = now
	t := c.shown
	win := t.nodes[rootMain].r
	pt := c.ptr
	// speed is how fast a scroll goes, in pixels a second, for the pointer
	// at x of the line from lo to hi
	speed := func(x, lo, hi int, atLo, atHi bool) float64 {
		zone := max(min(48, (hi-lo)/4), 8)
		const fast = 1400.0
		switch {
		case x < lo && atLo, x >= hi && atHi:
			k := 1.0
			if x < lo {
				k = -1
			}
			return k * fast
		case x < lo || x >= hi:
			return 0
		case x < lo+zone:
			k := float64(lo+zone-x) / float64(zone)
			return -k * k * fast
		case x >= hi-zone:
			k := float64(x-(hi-zone)+1) / float64(zone)
			return k * k * fast
		}
		return 0
	}
	moved := false
	for i := range t.nodes {
		n := &t.nodes[i]
		if n.kind != kScroll || int32(i) <= rootOverlay {
			continue
		}
		e, ok := c.states[n.id]
		if !ok {
			continue
		}
		st := scrollOf(e.v)
		if st == nil {
			continue
		}
		view := n.r // its padding is in the zone
		viewH := n.r.Dy()
		if !n.inner.Empty() {
			viewH = n.inner.Dy() + 2*n.padding()
		}
		// up and down
		if maxOff := float64(n.content - viewH); maxOff > 0 && pt.X >= view.Min.X && pt.X < view.Max.X {
			v := speed(pt.Y, view.Min.Y, view.Max.Y, view.Min.Y <= win.Min.Y+2, view.Max.Y >= win.Max.Y-2)
			if to := math.Max(0, math.Min(st.off+v*dt, maxOff)); v != 0 && to != st.off {
				st.off, moved = to, true
			}
		}
		// across
		if maxX := float64(n.cols - n.inner.Dx()); n.sub && !n.inner.Empty() && maxX > 0 && pt.Y >= view.Min.Y && pt.Y < view.Max.Y {
			v := speed(pt.X, view.Min.X, view.Max.X, view.Min.X <= win.Min.X+2, view.Max.X >= win.Max.X-2)
			if to := math.Max(0, math.Min(st.offX+v*dt, maxX)); v != 0 && to != st.offX {
				st.offX, moved = to, true
			}
		}
	}
	if moved {
		c.animating = true // on while the pointer stays there
	}
}
