package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/randstev/vgoui/internal/platform"
)

// A menu, a list or a tooltip that has no room in its window is shown in a
// borderless window of its own, up to the edges of the screen. For the
// rest of the package nothing changes: it is a node of the overlay whose
// box lies partly outside the window; the pointer over the window of its
// own comes in the coordinates of the main one.

// popout is a window for one node of the overlay, kept for the next one
// when it is hidden
type popout struct {
	win   platform.PopupWindow
	host  *dialogWin // the dialog it belongs to; nil: the main window
	tip   bool       // the mouse passes through
	shown bool
	node  uint64
	kind  kind
	r     image.Rectangle
	dl    displayList
	hash  uint64 // of what is painted
}

// nowhere is where the pointer is when it is outside: an open menu may lie
// at negative coordinates
var nowhere = image.Pt(-1<<20, -1<<20)

func popsOut(k kind) bool {
	return k == kMenu || k == kPopup || k == kPopover || k == kTooltip
}

// popArea is where a pop-up by the point at may lie: the screen's part
// around it, or the window alone
func (c *Ctx) popArea(at image.Point, hw *host) image.Rectangle {
	win := hw.box
	// (those of a window under a dialog lie inside it: they would cover
	// the dialog)
	if c.inactive || c.closed || c.noPopouts || !hw.own && (c.hidden || len(c.dialogWins) > 0) {
		return win // nothing of ours lies above other programs
	}
	ox, oy := hw.win.ClientToScreen(0, 0)
	x, y, w, h := hw.win.ScreenWorkArea(ox+at.X-hw.org.X, oy+at.Y-hw.org.Y)
	area := image.Rect(x, y, x+w, y+h).Sub(image.Pt(ox, oy)).Add(hw.org)
	if !area.Overlaps(win) {
		return win
	}
	return area
}

// markPopouts finds the pop-ups that do not fit into the window; those
// above one must lie above its window too
func (c *Ctx) markPopouts(t *tree) {
	out := false
	var last *dialogWin
	c.eachOverlay(t, func(ch int32, h *host) {
		n := &t.nodes[ch]
		if n.kind == kBackdrop {
			return // out: in a window of its own
		}
		if h.dlg != last {
			last, out = h.dlg, false
		}
		n.out = false
		if h.own { // all that is over a dialog is in windows of its own
			n.out = (popsOut(n.kind) || n.kind == kDragLabel) && h.dlg != nil && !n.r.Empty() && !c.inactive && !c.noPopouts
			return
		}
		if popsOut(n.kind) && !n.r.Empty() && (out || !n.r.In(h.box)) && !c.inactive && !c.hidden && !c.noPopouts && len(c.dialogWins) == 0 {
			n.out, out = true, true
		}
	})
}

// syncPopouts shows, moves and hides the windows as the shown tree says
func (c *Ctx) syncPopouts() {
	t := c.shown
	if len(t.nodes) <= rootOverlay {
		return
	}
	var taken map[*popout]bool
	c.eachOverlay(t, func(ch int32, h *host) {
		n := &t.nodes[ch]
		if !n.out || n.kind == kBackdrop || c.closed || c.hidden && !h.own || c.noPopouts {
			return
		}
		po := c.popoutFor(n, taken, h)
		if po == nil {
			c.noPopouts = true // the system has none: all lie in the window
			c.Wake()
			return
		}
		if taken == nil {
			taken = map[*popout]bool{}
		}
		taken[po] = true
		if !po.shown || po.r != n.r || po.node != n.id {
			po.node, po.kind, po.r, po.shown = n.id, n.kind, n.r, true
			x, y := h.win.ClientToScreen(n.r.Min.X-h.org.X, n.r.Min.Y-h.org.Y)
			po.win.ShowAt(x, y, n.r.Dx(), n.r.Dy())
		}
	})
	for _, po := range c.popouts {
		if po.shown && !taken[po] {
			c.hidePopout(po)
		}
	}
}

func (c *Ctx) popoutFor(n *node, taken map[*popout]bool, h *host) *popout {
	tip := n.kind == kTooltip || n.kind == kDragLabel
	var free *popout
	for _, po := range c.popouts {
		if po.tip != tip || po.host != h.dlg || taken[po] {
			continue
		}
		if po.shown && po.node == n.id && po.kind == n.kind {
			return po
		}
		if free == nil && !po.shown {
			free = po
		}
	}
	if free == nil {
		pw := platform.CreatePopupWindow(rawWin(h.win), !tip)
		if pw == nil {
			return nil
		}
		w := zoomPopup{pw, zoomWin{c: c}}
		free = &popout{win: w, tip: tip, host: h.dlg}
		c.connectPopout(free)
		c.popouts = append(c.popouts, free)
	}
	return free
}

func (c *Ctx) connectPopout(po *popout) {
	w := po.win
	w.OnPaint(func(img *image.RGBA) { c.paintPopout(po, img) })
	in := func(f func(x, y int)) func(x, y int) {
		return func(x, y int) {
			if po.shown && !c.closed {
				f(x+po.r.Min.X, y+po.r.Min.Y)
			}
		}
	}
	w.OnMouseMove(in(func(x, y int) {
		c.over = po
		c.mouseMove(x, y)
	}))
	w.OnMouseButtonDown(func(b platform.MouseButton, x, y int) {
		in(func(x, y int) { c.mouseDown(b, x, y, false) })(x, y)
	})
	w.OnMouseButtonUp(func(b platform.MouseButton, x, y int) {
		in(func(x, y int) { c.mouseUp(b, x, y) })(x, y)
	})
	w.OnMouseWheel(func(dx, dy int) {
		if po.shown && !c.closed {
			c.mouseWheel(dx, dy)
		}
	})
	w.OnMouseWheelFine(func(dx, dy float64) {
		if po.shown && !c.closed {
			c.mouseWheelFine(dx, dy)
		}
	})
	w.OnScroll(func(dx, dy float64) {
		if po.shown && !c.closed {
			c.mouseScroll(dx, dy)
		}
	})
	w.OnMouseLeave(func() {
		if c.over == po && !c.closed {
			c.over = nil
			c.mouseLeave()
		}
	})
}

func (c *Ctx) hidePopout(po *popout) {
	po.shown = false
	if c.over == po {
		c.over = nil
	}
	po.win.Hide()
}

func (c *Ctx) hidePopouts() {
	for _, po := range c.popouts {
		if po.shown {
			c.hidePopout(po)
		}
	}
}

func (c *Ctx) closePopouts() {
	for _, po := range c.popouts {
		po.shown = false
		po.win.Close()
	}
	c.popouts, c.over = nil, nil
}

func (c *Ctx) anyPopout() bool {
	for _, po := range c.popouts {
		if po.shown {
			return true
		}
	}
	return false
}

// recordPopout makes the display list of the pop-out; the box in pixels
// has the coordinates of the main window
func (c *Ctx) recordPopout(po *popout, scale float64, size image.Point) (image.Rectangle, bool) {
	i, ok := int32(-1), false
	t := c.shown
	for ch := t.nodes[rootOverlay].first; ch >= 0; ch = t.nodes[ch].next {
		if n := &t.nodes[ch]; n.out && n.id == po.node && n.kind == po.kind {
			i, ok = ch, true
		}
	}
	if !ok {
		return image.Rectangle{}, false
	}
	at := image.Pt(int(math.Round(float64(po.r.Min.X)*scale)), int(math.Round(float64(po.r.Min.Y)*scale)))
	box := image.Rectangle{Min: at, Max: at.Add(size)}
	po.dl.items = po.dl.items[:0]
	p := &painter{c: c, dl: &po.dl, scale: scale, bound: box, clip: t.nodes[i].r}
	t.nodes[i].out = false // it is to be painted here
	c.atScale(scale, func() { c.paintNode(p, i) })
	t.nodes[i].out = true
	return box, true
}

// refreshPopouts paints again the windows whose content changed
func (c *Ctx) refreshPopouts() {
	for _, po := range c.popouts {
		if !po.shown {
			continue
		}
		s := po.win.Scale()
		size := image.Pt(int(math.Ceil(float64(po.r.Dx())*s)), int(math.Ceil(float64(po.r.Dy())*s)))
		if _, ok := c.recordPopout(po, s, size); !ok {
			continue
		}
		h := hasher(fnvOffset)
		h.put(uint64(c.themeGen))
		for k := range po.dl.items {
			h.put(po.dl.items[k].hash)
			h.put(uint64(po.dl.items[k].ver))
		}
		if uint64(h) != po.hash {
			po.hash = uint64(h)
			po.win.Update()
		}
	}
}

// paintPopout is the OnPaint of a pop-out
func (c *Ctx) paintPopout(po *popout, img *image.RGBA) {
	if !po.shown || c.closed || len(img.Pix) == 0 {
		return
	}
	s := po.win.Scale()
	box, ok := c.recordPopout(po, s, img.Rect.Size())
	if !ok {
		return
	}
	// the same pixels, at the place they have by the main window
	at := *img
	at.Rect = box
	cv := &canvas{img: &at, clip: box}
	var bg color.NRGBA = c.theme.Popup
	if po.tip {
		bg = c.theme.Tooltip
	}
	cv.fill(bg)
	c.drawItems(cv, po.dl.items, box, s)
}
