package ui

import (
	"image"
	"math"
)

// ScrollX is a row that scrolls sideways: the columns of a board, a strip
// of pictures, a timeline. Its children are as high as it is (a Scroll in
// one scrolls up and down by itself); it takes the free space, as a
// Scroll. The wheel scrolls it over its own background, Shift with the
// wheel and a sideways swipe of a touchpad anywhere in it.
func (c *Ctx) ScrollX(id string, f func()) {
	i := c.add(kScroll, id, fHover|fWheel|fClip)
	nid := c.rec.nodes[i].id
	st := state[scrollState](c, nid)
	if p := c.prev(nid); p != nil && !p.inner.Empty() {
		view := p.inner
		hbar := image.Rect(p.r.Min.X, view.Max.Y, p.r.Max.X, p.r.Max.Y)
		maxX := math.Max(0, float64(p.cols-view.Dx()))
		switch c.ev.kind {
		case evWheel:
			if !c.ev.used && maxX > 0 {
				dx, dy := c.wheelBy(3 * float64(c.lineH()))
				switch {
				case c.wheelTarget == nid: // on its own background: any way
					st.offX -= dx + dy
					c.ev.used = true
				case c.within(c.wheelTarget, nid) && (c.ev.mods.Shift || math.Abs(dx) > math.Abs(dy)):
					if c.ev.mods.Shift && !c.ev.pixels {
						dx += dy
					}
					st.offX -= dx
					c.ev.used = true
				}
			}
		case evDown:
			if c.active == nid && c.ptr.In(hbar) && maxX > 0 {
				x0, x1 := hThumb(hbar, p.cols, st.offX, view.Dx())
				switch {
				case c.ptrX(p.r) < x0:
					st.offX -= float64(view.Dx())
				case c.ptrX(p.r) >= x1:
					st.offX += float64(view.Dx())
				default:
					st.dragX, st.grab, st.off0 = true, c.ptrX(p.r), st.offX
				}
			}
		case evMove:
			if c.active == nid && st.dragX {
				st.offX = st.off0 + float64(c.ptrX(p.r)-st.grab)*float64(p.cols)/float64(max(view.Dx(), 1))
			}
		}
		if c.active != nid {
			st.dragX = false
		}
		st.offX = math.Max(0, math.Min(st.offX, maxX))
	}
	n := &c.rec.nodes[i]
	n.val, n.sub, n.on, n.sel0 = 0, true, true, int(st.offX)
	old := c.begin(i)
	f()
	c.end(old)
	c.last, c.lastIdx = nid, i
}

// hThumb is the thumb of a bar across r for content of the width
func hThumb(r image.Rectangle, content int, off float64, view int) (x0, x1 int) {
	if content <= view || view <= 0 {
		return r.Min.X, r.Max.X
	}
	w := max(int(float64(r.Dx())*float64(view)/float64(content)), 20)
	x0 = r.Min.X + int(off/float64(content-view)*float64(r.Dx()-w))
	return x0, x0 + w
}

// within tells whether the shown node id is the node in or in it
func (c *Ctx) within(id, in uint64) bool {
	t := c.shown
	i, ok := t.byID[id]
	for ok && i >= 0 {
		if t.nodes[i].id == in {
			return true
		}
		i = t.nodes[i].parent
	}
	return false
}

// measureScrollX: a ScrollX is as high as its row, and a bar
func (c *Ctx) measureScrollX(t *tree, n *node) {
	c.measureStack(t, n, false)
	n.cols, n.content = n.nw, n.nh
	n.nh += c.theme.ScrollBarSize
}

// placeScrollX lays out the row of a ScrollX in in, moved by its offset
func (c *Ctx) placeScrollX(t *tree, n *node, in image.Rectangle) {
	if n.cols > in.Dx() {
		in.Max.Y -= c.theme.ScrollBarSize
	}
	n.inner = in
	offX := max(0, min(n.sel0, n.cols-in.Dx()))
	n.sel0, n.val, n.content = offX, 0, in.Dy()
	if s, ok := c.states[n.id]; ok {
		if st, ok := s.v.(*scrollState); ok {
			st.off, st.offX = 0, float64(offX)
		}
	}
	row := in
	row.Max.X = row.Min.X + max(n.cols-2*n.padding(), in.Dx())
	c.placeStack(t, n, row.Sub(image.Pt(offX, 0)), false, 0)
}

// revealX scrolls the scroll sn that scrolls sideways to show r (in the
// middle, or just), and moves r with it
func (c *Ctx) revealX(sn *node, st *scrollState, r *image.Rectangle, middle bool) bool {
	if !sn.sub || sn.inner.Empty() {
		return false
	}
	view := sn.inner
	d := 0
	switch {
	case r.Min.X >= view.Min.X && r.Max.X <= view.Max.X:
	case r.Dx() >= view.Dx() || r.Min.X < view.Min.X && !middle:
		d = r.Min.X - view.Min.X
	case !middle:
		d = r.Max.X - view.Max.X
	default:
		d = (r.Min.X+r.Max.X)/2 - (view.Min.X+view.Max.X)/2
	}
	if d == 0 {
		return false
	}
	to := max(0, st.offX+float64(d))
	if maxX := float64(sn.cols - view.Dx()); to > maxX {
		to = math.Max(maxX, 0)
	}
	d = int(to - st.offX)
	st.offX = to
	*r = r.Sub(image.Pt(d, 0))
	return d != 0
}
