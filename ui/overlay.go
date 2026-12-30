package ui

import (
	"image"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// What lies above the window's content: pop-over panels, short messages,
// what is being dragged from widget to widget.

// Popover shows f's content in a panel by the widget just added while
// *open. A press outside it or Escape closes it.
//
//	if u.Button("Options") {
//		app.open = !app.open
//	}
//	u.Popover("options", &app.open, func() { ... })
func (c *Ctx) Popover(id string, open *bool, f func()) {
	if !*open || c.last == 0 {
		return
	}
	anchor, idx := c.last, c.lastNode()
	old := c.begin(rootOverlay)
	c.idStack = append(c.idStack, anchor)
	i := c.add(kPopover, id, fHover)
	n := &c.rec.nodes[i]
	nid := n.id
	n.anchor = anchor
	if n.pad < 0 {
		n.pad = c.theme.Padding
	}
	if c.dialogClose != 0 { // the cross of the dialog's window is a press elsewhere
		*open = false
	}
	if p := c.prev(nid); p != nil && c.keysAllowed() {
		a := c.prev(anchor)
		onAnchor := a != nil && c.ptr.In(a.r)
		above := c.inOverlay(c.hot) // a list opened from it
		switch {
		case c.ev.kind == evDown && !c.ptr.In(p.r) && !onAnchor && !above:
			*open = false
			c.again = true
		case c.ev.kind == evKey && !c.ev.used && c.ev.key == platform.KeyEsc:
			*open = false
			c.ev.used, c.again = true, true
		}
	}
	c.begin(i)
	f()
	c.PopID()
	c.end(old)
	c.last, c.lastIdx = anchor, idx
}

// --- Toasts --------------------------------------------------------------------

type toast struct {
	text  string
	until time.Time
	act   *toastAct // ToastAction
}

// Toast shows a short message at the bottom of the window for a few seconds
func (c *Ctx) Toast(text string) {
	c.toasts = append(c.toasts, toast{text: text, until: time.Now().Add(time.Duration(2500+40*len(text)) * time.Millisecond)})
	if len(c.toasts) > 4 {
		c.toasts = c.toasts[1:]
	}
	if c.inPass {
		c.again = true
	} else {
		c.Wake()
	}
}

func (c *Ctx) recordToasts() {
	now := time.Now()
	kept := c.toasts[:0]
	for _, t := range c.toasts {
		if now.Before(t.until) {
			kept = append(kept, t)
		}
	}
	c.toasts = kept
	c.cur = rootOverlay
	for _, t := range c.toasts {
		if t.act != nil {
			c.recordToastAction(t)
			continue
		}
		i := c.add(kToast, "", 0)
		c.rec.nodes[i].text = t.text
		c.wakeBy(t.until)
	}
	c.cur = rootMain
}

// wakeBy asks for a pass at the time, or before
func (c *Ctx) wakeBy(t time.Time) {
	if c.wakeAt.IsZero() || t.Before(c.wakeAt) {
		c.wakeAt = t
	}
}

// --- Dragging from widget to widget ---------------------------------------------

// dragging is a widget's thing on its way
type dragging struct {
	src     uint64
	payload any
	label   string
	on      bool
	from    image.Point
	landed  bool // released in this pass
}

// dragTarget is the node a DragSource or a DropTarget speaks of: the
// widget just added, or the row of a list or a table it is in
func (c *Ctx) dragTarget() int32 {
	if c.last == 0 {
		return -1
	}
	i, ok := c.rec.byID[c.last]
	if !ok {
		return -1
	}
	for j := i; j > rootOverlay; j = c.rec.nodes[j].parent {
		switch n := &c.rec.nodes[j]; {
		case n.kind == kListRow || n.kind == kTableRow || n.kind == kTreeItem:
			return j
		case j == i && n.flags&(fHover|fDisabled) != 0:
			return i
		}
	}
	return i
}

// DragSource lets the user drag the widget just added (or the row of a
// list it is in): payload is given to the DropTarget it lands on; label
// follows the pointer
func (c *Ctx) DragSource(payload any, label string) {
	i := c.dragTarget()
	if i < 0 {
		return
	}
	n := &c.rec.nodes[i]
	if n.flags&(fHover|fDisabled) == 0 {
		n.flags |= fHover
	}
	n.flags |= fDrag
	if c.active != n.id && !c.pressedIn(c.active, n.id) { // pressed on it, or on a label with a tooltip in it
		return
	}
	switch {
	case c.ev.kind == evDown:
		c.drag = dragging{src: n.id, from: c.ptr}
	case c.ev.kind == evMove && c.drag.src == n.id && !c.drag.on:
		if d := c.ptr.Sub(c.drag.from); d.X*d.X+d.Y*d.Y > 25 {
			c.drag.on = true
			c.active = n.id // the item is in the hand
		}
	}
	if c.drag.src == n.id {
		c.drag.payload, c.drag.label = payload, label
	}
}

// DropTarget takes what a DragSource gave when it is dropped on the widget
// just added (or the row of a list it is in); the program looks at the
// type of the payload
func (c *Ctx) DropTarget() (payload any, ok bool) {
	c.markDrop()
	if c.drag.landed && c.dropOver() {
		c.drag.landed = false
		c.changed = true
		return c.drag.payload, true
	}
	return nil, false
}

// DropHovering tells whether something is being dragged over the widget
// just added, and what
func (c *Ctx) DropHovering() (payload any, ok bool) {
	if c.drag.on && !c.drag.landed && c.dropOver() {
		return c.drag.payload, true
	}
	return nil, false
}

func (c *Ctx) dropOver() bool {
	i := c.dragTarget()
	if i < 0 {
		return false
	}
	p := c.prev(c.rec.nodes[i].id)
	return p != nil && c.ptr.In(p.r)
}

// Dragging is what is being dragged in the window by a DragSource, nil if
// nothing is
func (c *Ctx) Dragging() any {
	if c.drag.on && !c.drag.landed {
		return c.drag.payload
	}
	return nil
}

func (c *Ctx) recordDrag() {
	if c.drag.on && c.drag.label != "" && c.active == c.drag.src {
		c.cur = rootOverlay
		i := c.add(kDragLabel, "", 0)
		c.rec.nodes[i].text = c.drag.label
		c.cur = rootMain
	}
}
