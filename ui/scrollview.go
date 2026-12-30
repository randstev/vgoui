package ui

import (
	"image"
	"math"
)

// Scroller is a scrolling column the program moves and asks about: a chat,
// a log, a feed. It lives in the program's data and is given to ScrollView.
//
// What is shown stays where it is when the content changes above it: rows
// added at the top (the history of a chat, loaded as the user comes to the
// start) do not move what the user reads.
type Scroller struct {
	// End: it starts at the end and stays there while the user is at the
	// end: what is added there is shown, as in a chat or a log. Once the
	// user scrolls up it stays where it is, until he comes back down or
	// ToEnd.
	End bool

	cmd           int8 // 1: to the start, 2: to the end
	start, end    bool
	above, below  int
	view, content int
	v             *virtual // of a VirtualView (virtualview.go)
}

// ToStart scrolls to the start at the next run
func (s *Scroller) ToStart() { s.cmd = 1 }

// ToEnd scrolls to the end at the next run; with End it follows the end
// again
func (s *Scroller) ToEnd() { s.cmd = 2 }

// AtStart tells whether the start is shown (also when all of it is): the
// time to load what comes before
func (s *Scroller) AtStart() bool { return s.start }

// AtEnd tells whether the end is shown
func (s *Scroller) AtEnd() bool { return s.end }

// Hidden is how much of the content is above and below what is shown, in
// logical pixels
func (s *Scroller) Hidden() (above, below int) { return s.above, s.below }

// feedState is what ScrollView keeps besides the offset
type feedState struct {
	scrollState
	laid    float64 // the offset of the last layout
	rec     float64 // the offset recorded: another after it is a Reveal's
	moved   bool    // by the user (the wheel, the bar, the keys) since then
	atEnd   bool
	started bool
	anchor  uint64  // the node at the top of the view, and where it was:
	anchorY float64 // its place in the view
}

// ScrollView is a Scroll that the program moves and asks about through s
// (see Scroller)
func (c *Ctx) ScrollView(id string, s *Scroller, f func()) {
	i := c.add(kScroll, id, fHover|fWheel|fClip)
	nid := c.rec.nodes[i].id
	st := state[feedState](c, nid)
	if !st.started {
		st.started, st.atEnd = true, s.End
	}
	if p := c.prev(nid); p != nil {
		bar := p.r
		bar.Min.X = bar.Max.X - c.theme.ScrollBarSize
		c.scrollInput(nid, &st.scrollState, bar, p.content, float64(c.lineH()))
	}
	switch s.cmd {
	case 1:
		st.off, st.laid, st.atEnd, st.anchor = 0, 0, false, 0
	case 2:
		st.atEnd, st.anchor = true, 0
		st.off = math.Inf(1) // the layout keeps it to the end
	}
	s.cmd = 0
	st.moved = st.moved || st.off != st.laid
	n := &c.rec.nodes[i]
	n.val, n.ext = st.off, s
	st.rec = st.off
	c.feeds = append(c.feeds, nid)
	old := c.begin(i)
	f()
	c.end(old)
	c.last, c.lastIdx = nid, i
}

// Reveal scrolls the scrolling columns around the widget just added to
// show it, after this run: the message a reply points to, a row found
func (c *Ctx) Reveal() {
	if c.last != 0 {
		c.reveal = c.last
	}
}

// afterLayout keeps the scroll views where they should be, now that the
// content is placed: at the end, or with the same node at the same place;
// a correction runs view again
func (c *Ctx) afterLayout() {
	t := c.shown
	if c.reveal != 0 {
		if c.scrollToMiddle(c.reveal) {
			c.again = true
		}
		c.reveal = 0
	}
	for _, id := range c.feeds {
		i, ok := t.byID[id]
		if !ok {
			continue
		}
		n := &t.nodes[i]
		if n.kind == kVirtual {
			c.afterVirtual(t, i)
			continue
		}
		s, _ := n.ext.(*Scroller)
		e, ok := c.states[id]
		if !ok || s == nil {
			continue
		}
		st, ok := e.v.(*feedState)
		if !ok {
			continue
		}
		pad := n.padding()
		view := n.r.Dy() // its padding is in the content
		top := n.r.Min.Y + pad
		maxOff := math.Max(0, float64(n.content-view))
		off := n.val // as it was laid out
		want := off
		revealed := st.off != st.rec && !math.IsInf(st.rec, 1)
		switch {
		case revealed:
			want = st.off
			st.atEnd = want >= maxOff-1
		case st.moved:
			st.atEnd = off >= maxOff-1
		case st.atEnd && s.End:
			want = maxOff
		case st.anchor != 0:
			if k, ok := t.byID[st.anchor]; ok && k != i {
				// its place in the content now, less where it was in the view
				want = float64(t.nodes[k].r.Min.Y-top) + off - st.anchorY
			}
		}
		want = math.Max(0, math.Min(math.Round(want), maxOff))
		if want != off {
			c.again = true
		}
		st.off, st.laid, st.moved = want, want, false
		if want >= maxOff-1 && s.End {
			st.atEnd = true
		}
		// the node at the top of the view, to keep in place
		st.anchor, st.anchorY = 0, 0
		line := top + int(want-off) // the top of the view in this layout
		if k := c.anchorAt(t, i, line); k >= 0 {
			st.anchor = t.nodes[k].id
			st.anchorY = float64(t.nodes[k].r.Min.Y - line)
		}
		s.view, s.content = view, n.content
		s.above, s.below = int(want), int(maxOff-want)
		start, end := want <= 1, want >= maxOff-1
		if start != s.start || end != s.end { // view asks AtStart and AtEnd: once more with the answers
			c.again = true
		}
		s.start, s.end = start, end
	}
	c.feeds = c.feeds[:0]
}

// anchorAt is the node of the scroll i that crosses or follows the line y:
// of the rows of data (recorded under an ID deeper than the scroll), as
// deep as rows go; else a child of the scroll. A spinner or a title above
// the rows stays where it is when rows are added: it is no anchor.
func (c *Ctx) anchorAt(t *tree, i int32, y int) int32 {
	d0 := t.nodes[i].depth
	var keyed func(i int32) int32
	keyed = func(i int32) int32 {
		for ch := t.nodes[i].first; ch >= 0; ch = t.nodes[ch].next {
			m := &t.nodes[ch]
			if m.r.Max.Y <= y || m.r.Dy() <= 0 {
				continue
			}
			if m.kind.container() && m.kind != kScroll && m.r.Min.Y < y {
				if k := keyed(ch); k >= 0 {
					return k
				}
			}
			if m.depth > d0 {
				return ch
			}
			if m.kind.container() && m.kind != kScroll {
				if k := keyed(ch); k >= 0 {
					return k
				}
			}
		}
		return -1
	}
	if k := keyed(i); k >= 0 {
		return k
	}
	for ch := t.nodes[i].first; ch >= 0; ch = t.nodes[ch].next {
		if t.nodes[ch].r.Max.Y > y && t.nodes[ch].r.Dy() > 0 {
			return ch
		}
	}
	return -1
}

// scrollToMiddle scrolls the scrolls around the shown node to show it in
// the middle of each, unless it is seen whole already; one higher than
// the view shows its top
func (c *Ctx) scrollToMiddle(id uint64) bool {
	t := c.shown
	i, ok := t.byID[id]
	if !ok {
		return false
	}
	moved := false
	r := t.nodes[i].r
	for p := t.nodes[i].parent; p >= 0; p = t.nodes[p].parent {
		sn := &t.nodes[p]
		if sn.kind != kScroll {
			continue
		}
		s, ok := c.states[sn.id]
		if !ok {
			continue
		}
		st := scrollOf(s.v)
		if st == nil {
			continue
		}
		view := sn.r
		d := 0
		switch {
		case r.Min.Y >= view.Min.Y && r.Max.Y <= view.Max.Y:
		case r.Dy() >= view.Dy():
			d = r.Min.Y - view.Min.Y
		default:
			d = (r.Min.Y+r.Max.Y)/2 - (view.Min.Y+view.Max.Y)/2
		}
		if d != 0 {
			st.off = max(0, st.off+float64(d))
			moved = true
		}
		r = r.Sub(image.Pt(0, d))
		moved = c.revealX(sn, st, &r, true) || moved
	}
	return moved
}
