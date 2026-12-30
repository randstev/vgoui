package ui

import "image"

// A Col, Row, Wrap or Grid with a Look is a panel: a bubble of a chat, a
// card, a row lit under the pointer (FillHover).

// paintBox paints the panel of the box i under its children
func (c *Ctx) paintBox(p *painter, i int32, s *WidgetStyle) {
	n := &c.shown.nodes[i]
	fill := s.Fill
	if s.FillHover.A > 0 && c.boxHovered(i, c.ptr) {
		fill = s.FillHover
	}
	rad := c.theme.Radius
	switch {
	case s.Radius < 0:
		rad = 0
	case s.Radius > 0:
		rad = s.Radius
	}
	rad = min(rad, float64(min(n.r.Dx(), n.r.Dy()))/2)
	c.paintLift(p, n, rad)
	if fill.A > 0 {
		p.fill(n.r, rad, fill)
	}
	if s.Border.A > 0 && !s.NoBorder {
		p.stroke(n.r, rad, 1, s.Border)
	}
	c.paintBoxFocus(p, n, rad)
}

// boxHovered tells whether the point is in the shown box i where it is
// seen (not clipped away), and not on something above it
func (c *Ctx) boxHovered(i int32, pt image.Point) bool {
	t := c.shown
	if pt == nowhere || int(i) >= len(t.nodes) || !pt.In(t.nodes[i].r) {
		return false
	}
	for a := t.nodes[i].parent; a >= 0; a = t.nodes[a].parent {
		m := &t.nodes[a]
		if m.flags&fClip != 0 {
			clip := m.r
			if !m.inner.Empty() {
				clip = m.inner
			}
			if !pt.In(clip) {
				return false
			}
		}
	}
	h, ok := t.byID[c.hot]
	if c.hot == 0 || !ok {
		return true
	}
	// what is under the pointer is in the box, or holds it
	for a := h; a >= 0; a = t.nodes[a].parent {
		if a == i {
			return true
		}
	}
	for a := t.nodes[i].parent; a >= 0; a = t.nodes[a].parent {
		if a == h {
			return true
		}
	}
	return false
}

// crossedBox tells whether the pointer went into or out of a box whose
// hover matters
func (c *Ctx) crossedBox(from, to image.Point) bool {
	for _, id := range c.hoverWatch {
		if i, ok := c.shown.byID[id]; ok {
			r := c.shown.nodes[i].r
			if from.In(r) != to.In(r) {
				return true
			}
		}
	}
	return false
}

// passiveIn tells whether the shown node id is in the node in, and takes no
// focus: a label with a tooltip in a row of a list, whose press is the row's
func (c *Ctx) passiveIn(id, in uint64) bool {
	t := c.shown
	i, ok := t.byID[id]
	if !ok || id == 0 || t.nodes[i].flags&fFocus != 0 {
		return false
	}
	for a := t.nodes[i].parent; a >= 0; a = t.nodes[a].parent {
		if t.nodes[a].id == in {
			return true
		}
		if t.nodes[a].flags&fFocus != 0 {
			return false
		}
	}
	return false
}

// textCapOf is how wide a paragraph wants to be at most: its MaxWidth, the
// one of the container around it, or 360
func (c *Ctx) textCapOf(n *node) int {
	switch {
	case n.maxW > 0:
		return n.maxW
	case c.textCap > 0:
		return c.textCap
	}
	return 360
}

// Clicked tells whether the widget just added was clicked: a button as
// its own result says, and also what takes no clicks of its own: a Col,
// Row, Wrap or Grid (a card, a quote, a bubble), an Image, an Avatar, a
// Label. A click on a widget inside a box is the widget's, not the box's.
func (c *Ctx) Clicked() bool {
	if c.last == 0 {
		return false
	}
	n := &c.rec.nodes[c.lastIdx]
	if c.clicked == c.last || n.id == c.last && n.kind.box() && c.passiveIn(c.clicked, c.last) {
		return true // on it, or on a label with a tooltip in it
	}
	if n.id != c.last || n.flags&(fHover|fFocus|fDisabled) != 0 || c.ev.kind != evUp || !c.upClick {
		return false
	}
	t := c.shown
	i, ok := t.byID[c.last]
	if !ok || !c.downAt.In(t.nodes[i].r) || !c.boxHovered(i, c.ptr) {
		return false
	}
	if h, ok := t.byID[c.hot]; ok && c.hot != 0 {
		for a := h; a >= 0; a = t.nodes[a].parent {
			if a == i {
				return false // on a widget in it
			}
		}
	}
	c.changed = true
	return true
}
