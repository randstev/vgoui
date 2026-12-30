package ui

import (
	"image"
	"image/color"
	"time"
)

// Items that move by dragging: where a thing dragged would go among the
// items of a container (DropIndex), what follows the pointer (DragPreview).
// The motion of what makes room is in motion.go.

// Drop is what is dragged over a container of items (the widgets given a
// DragSource in it), and where it would go among them
type Drop struct {
	// Payload is what the DragSource gave; nil when nothing is dragged
	// over the container
	Payload any
	// At is the place it would take among the items: 0 before the first,
	// the number of items after the last. The item dragged is not counted:
	// remove it, then insert it at At.
	At int
	// Dropped: it was released here in this pass; the program moves it
	Dropped bool
	// Size is the size of the item dragged, in logical pixels: a gap as
	// big at At shows where it goes
	Size image.Point
}

// dndState is what reorder.go and motion.go keep between passes
type dndState struct {
	// the drag under way, as it was taken
	src        uint64
	from       image.Point
	size, grab image.Point // of the item dragged; where in it the pointer took it
	glideKey   int         // of the item dragged, when it glides
	glides     bool
	preview    image.Point // where the preview was last shown
	previewOn  bool
	landedDone bool
	// the containers told of it: the place told, -1 when not over it
	told  map[uint64]int
	taken []uint64 // told of the drop
	// motion.go
	marks      []glideMark
	moving     map[int]*glide
	shift      map[uint64]image.Point
	winSize    image.Point
	scrolledAt time.Time
}

// DropIndex tells, after a container (a Col, a Row, a Wrap, a Scroll...) of
// items that each have a DragSource, what is dragged over it and where it
// would go among them, along the way they are laid out (in the order of
// reading for a Wrap). The items may lie deeper in it (in a Scroll in a
// column); an item in an item is not counted. The program shows a gap or a
// line at At, from the Drop of the last run, and moves the item when
// Dropped; it looks at the type of the Payload, as several containers may
// be under the pointer.
//
//	u.Col(func() {
//		for k, c := range cards {
//			if k == a.drop.At && a.drop.Payload != nil {
//				u.Size(0, a.drop.Size.Y).Look(gap).Col(func() {})
//			}
//			u.ID(c.id, func() { a.card(u, c); u.DragSource(c, "") })
//		}
//	})
//	a.drop = u.DropIndex()
func (c *Ctx) DropIndex() Drop {
	id := c.last
	if id == 0 {
		return Drop{}
	}
	if c.dnd.told == nil {
		c.dnd.told = map[uint64]int{}
	}
	was, seen := c.dnd.told[id]
	if !seen {
		was = -1
	}
	t := c.shown
	i, ok := t.byID[id]
	if !c.drag.on || !ok || !c.seenAt(i, c.ptr) {
		if was >= 0 {
			c.dnd.told[id] = -1
			c.again = true // the gap goes at once
		}
		return Drop{}
	}
	at := c.dropAt(t, i)
	d := Drop{Payload: c.drag.payload, At: at, Size: c.dnd.size}
	if c.drag.landed {
		for _, k := range c.dnd.taken {
			if k == id {
				return Drop{}
			}
		}
		c.dnd.taken = append(c.dnd.taken, id)
		c.dnd.told[id] = -1
		d.Dropped = true
		c.changed = true
		return d
	}
	if at != was {
		c.dnd.told[id] = at
		c.again = true // the gap moves at once
	}
	return d
}

// seenAt tells whether the point is in the shown node i where it is seen:
// not clipped away by what holds it
func (c *Ctx) seenAt(i int32, pt image.Point) bool {
	t := c.shown
	if pt == nowhere || !pt.In(t.nodes[i].r) {
		return false
	}
	for a := t.nodes[i].parent; a > rootOverlay; a = t.nodes[a].parent {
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
	return true
}

// dropAt is where the pointer would put what is dragged among the items
// of the shown node i
func (c *Ctx) dropAt(t *tree, i int32) int {
	var items []image.Rectangle
	var walk func(j int32)
	walk = func(j int32) {
		for ch := t.nodes[j].first; ch >= 0; ch = t.nodes[ch].next {
			m := &t.nodes[ch]
			if m.flags&fDrag == 0 {
				walk(ch)
				continue
			}
			if m.id != c.drag.src {
				items = append(items, c.targetBox(t, ch))
			}
		}
	}
	walk(i)
	pt := c.ptr
	across := false // the items go from left to right
	wraps := false  // and on below
	if len(items) >= 2 {
		across = items[1].Min.X >= items[0].Max.X-1 || items[1].Min.Y < items[0].Max.Y-items[0].Dy()/2
		for _, r := range items[1:] {
			wraps = wraps || across && r.Min.Y >= items[0].Max.Y
		}
	} else {
		switch t.nodes[i].kind {
		case kRow, kWrap, kToolbar, kMenuBar:
			across = true
		case kScroll:
			across = t.nodes[i].on // a ScrollX
		}
	}
	n := 0
	for _, r := range items {
		mid := r.Min.Add(r.Size().Div(2))
		var before bool
		switch {
		case wraps:
			before = r.Max.Y <= pt.Y || r.Min.Y <= pt.Y && mid.X < pt.X
		case across:
			before = mid.X < pt.X
		default:
			before = mid.Y < pt.Y
		}
		if before {
			n++
		}
	}
	return n
}

// targetBox is the box of the shown node where the layout put it, before
// a glide moved it
func (c *Ctx) targetBox(t *tree, i int32) image.Rectangle {
	r := t.nodes[i].r
	if len(c.dnd.shift) == 0 {
		return r
	}
	for a := i; a > rootOverlay; a = t.nodes[a].parent {
		if d, ok := c.dnd.shift[t.nodes[a].id]; ok {
			return r.Sub(d) // the shift of the nearest one holds those above
		}
	}
	return r
}

// dragPreview marks the column of a DragPreview in the overlay
type dragPreview struct{}

// DragPreview shows what f records under the pointer while a DragSource
// is dragged, held where the pointer took the item: the card itself in
// the hand (give that DragSource an empty label). It is as wide as the
// item dragged; Look before it gives it a look of its own. Call it in
// every run, as a Dialog; it takes no input.
func (c *Ctx) DragPreview(f func()) {
	if !c.drag.on || c.drag.landed || c.active != c.drag.src || c.drag.src == 0 {
		c.nx.clear()
		return
	}
	last, idx := c.last, c.lastIdx
	old := c.begin(rootOverlay)
	c.PushIDString("#drag-preview")
	i := c.add(kCol, "", 0)
	n := &c.rec.nodes[i]
	n.ext = dragPreview{}
	if n.look == nil { // a panel: its shadow
		n.look = &look{style: &WidgetStyle{}}
	}
	if n.fixW == 0 {
		n.fixW = c.dnd.size.X
	}
	if n.pad < 0 {
		n.pad = 0
	}
	c.begin(i)
	f()
	for j := int(i); j < len(c.rec.nodes); j++ { // a picture: the pointer goes through it
		c.rec.nodes[j].flags &^= fHover | fFocus | fWheel | fText | fTrack
	}
	c.PopID()
	c.end(old)
	c.last, c.lastIdx = last, idx
}

// paintLift paints the shadow of a DragPreview: it is lifted above the
// window
func (c *Ctx) paintLift(p *painter, n *node, rad float64) {
	if _, ok := n.ext.(dragPreview); !ok {
		return
	}
	rad = max(rad, 6)
	for k := 4; k >= 1; k-- {
		p.fill(n.r.Add(image.Pt(0, 2+k)).Inset(-k), rad+float64(k), color.NRGBA{0, 0, 0, 14})
	}
}

// placeDragPreview puts the preview under the pointer; false if the node
// is no preview
func (c *Ctx) placeDragPreview(t *tree, i int32) bool {
	m := &t.nodes[i]
	if _, ok := m.ext.(dragPreview); !ok || m.kind != kCol {
		return false
	}
	at := c.ptr.Sub(c.dnd.grab)
	c.place(t, i, image.Rectangle{at, at.Add(image.Pt(m.nw, m.nh))})
	return true
}

// dndAfterLayout follows the drag in the tree just laid out: the item
// taken, the scrolls under the pointer near their edges, the glides
func (c *Ctx) dndAfterLayout() {
	t := c.shown
	if c.drag.src != c.dnd.src || c.drag.from != c.dnd.from {
		// another drag (or none): what was kept of the last one goes
		c.dnd.src, c.dnd.from = c.drag.src, c.drag.from
		c.dnd.size, c.dnd.grab, c.dnd.glides, c.dnd.previewOn, c.dnd.landedDone = image.Point{}, image.Point{}, false, false, false
		c.dnd.taken = c.dnd.taken[:0]
		clear(c.dnd.told)
		if i, ok := t.byID[c.drag.src]; ok && c.drag.src != 0 {
			r := c.targetBox(t, i)
			c.dnd.size, c.dnd.grab = r.Size(), c.drag.from.Sub(r.Min)
			for _, m := range c.dnd.marks {
				if int(m.at) < len(t.nodes) && t.nodes[m.at].id == c.drag.src {
					c.dnd.glideKey, c.dnd.glides = m.key, true
				}
			}
		}
	}
	if c.drag.landed && !c.dnd.landedDone {
		c.dnd.landedDone = true
		if c.dnd.glides && c.dnd.previewOn {
			c.landGlide(c.dnd.glideKey, c.dnd.preview)
		}
	}
	c.dnd.previewOn = false
	for ch := t.nodes[rootOverlay].first; ch >= 0; ch = t.nodes[ch].next {
		if _, ok := t.nodes[ch].ext.(dragPreview); ok {
			c.dnd.preview, c.dnd.previewOn = t.nodes[ch].r.Min, true
		}
	}
	c.dragScroll()
	c.glideAll()
}

// pressedIn tells whether the shown node id is a passive one in the item
// in, not in an item or a widget of its own in it: a label with a
// tooltip, whose press is the item's
func (c *Ctx) pressedIn(id, in uint64) bool {
	t := c.shown
	i, ok := t.byID[id]
	if !ok || id == 0 || t.nodes[i].flags&(fFocus|fDrag) != 0 {
		return false
	}
	for a := t.nodes[i].parent; a >= 0; a = t.nodes[a].parent {
		if t.nodes[a].id == in {
			return true
		}
		if t.nodes[a].flags&(fFocus|fDrag) != 0 {
			return false
		}
	}
	return false
}
