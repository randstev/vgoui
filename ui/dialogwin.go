package ui

import (
	"image"
	"image/color"
	"math"
	"runtime"

	"github.com/randstev/vgoui/internal/platform"
)

// A dialog in a window of its own, of the system: it has a title bar and
// may be dragged to another screen. For view nothing changes: the dialog
// is a node of the overlay all the same, only its box lies far away from
// the main window's, where nothing else is, and what is there is painted
// in the dialog's window. Its input comes in those coordinates.

// DialogStyle is where the dialogs are shown, see Options
type DialogStyle int

const (
	// DialogsAuto: in windows of their own; in the tests (Tester) inside
	// the window of the program
	DialogsAuto DialogStyle = iota
	// DialogsInside: a panel inside the window, over its shaded content
	DialogsInside
	// DialogsWindows: in windows of their own
	DialogsWindows
)

// SetDialogs changes where the dialogs opened from now on are shown
func (c *Ctx) SetDialogs(s DialogStyle) { c.opts.Dialogs = s }

// dialogSpan is how far from each other the boxes of the dialogs lie
const dialogSpan = 1 << 14

// dialogWin is the window of a dialog
type dialogWin struct {
	id    uint64 // of the backdrop
	win   platform.Window
	org   image.Point // where its corner is in the coordinates of the package
	size  image.Point
	title string
	scale float64
	dl    displayList
	hash  uint64
	acc   accWin
	// closed: the system may tell of a few events more
	closed bool
}

// ownWindows tells whether a dialog opened now gets a window
func (c *Ctx) ownWindows(id uint64) bool {
	for _, d := range c.dialogs {
		if d.id == id {
			return d.own // as it was when it opened
		}
	}
	if k := len(c.dialogs); k > 0 && !c.dialogs[k-1].own {
		return false // over one that is inside
	}
	switch c.opts.Dialogs {
	case DialogsWindows:
		return true
	case DialogsInside:
		return false
	}
	return !platform.IsHeadless()
}

func (c *Ctx) dialogWinOf(id uint64) *dialogWin {
	for _, d := range c.dialogWins {
		if d.id == id {
			return d
		}
	}
	return nil
}

// inputWin is the window that has the input: of the top dialog, or the main
func (c *Ctx) inputWin() platform.Window {
	if k := len(c.dialogWins); k > 0 {
		return c.dialogWins[k-1].win
	}
	return c.win
}

// host is the window a node of the overlay belongs to
type host struct {
	win   platform.Window
	dlg   *dialogWin      // nil: the main window, or one not made yet
	own   bool            // a dialog's
	org   image.Point     // its corner
	box   image.Rectangle // its client area
	scale float64
}

// eachOverlay calls f with the nodes of the overlay and their windows. A
// node belongs to the last dialog before it; messages that pass by belong
// to the main window.
func (c *Ctx) eachOverlay(t *tree, f func(ch int32, h *host)) {
	main := host{win: c.win, box: t.nodes[rootMain].r, scale: c.scale}
	h, k := main, 0
	for ch := t.nodes[rootOverlay].first; ch >= 0; ch = t.nodes[ch].next {
		n := &t.nodes[ch]
		if n.kind == kToast || n.kind == kPopover && t.inMain(n.anchor) {
			f(ch, &main)
			continue
		}
		if n.kind == kBackdrop && n.out {
			k++
			h = host{win: c.win, own: true, org: image.Pt(k*dialogSpan, 0), scale: c.scale}
			if d := c.dialogWinOf(n.id); d != nil {
				h.win, h.dlg, h.scale = d.win, d, d.win.Scale()
			}
			h.box = n.r
		}
		f(ch, &h)
		if n.kind == kBackdrop && n.out {
			h.box = t.nodes[ch].r
		}
	}
}

// inMain tells whether the node is of the window's own content, not of
// the overlay
func (t *tree) inMain(id uint64) bool {
	i, ok := t.byID[id]
	for ok && i > rootOverlay {
		i = t.nodes[i].parent
	}
	return ok && i == rootMain
}

// atScale runs f with the texts measured for the screen of the scale
func (c *Ctx) atScale(scale float64, f func()) {
	old := c.scale
	if scale > 0 {
		c.scale = scale
	}
	f()
	c.scale = old
}

// placeDialog puts a dialog with a window of its own in its box
func (c *Ctx) placeDialog(t *tree, i int32, h *host) {
	m := &t.nodes[i]
	m.r = image.Rectangle{Min: h.org, Max: h.org}
	d := m.first
	if d < 0 {
		return
	}
	x, y := h.win.ClientToScreen(0, 0)
	_, _, aw, ah := h.win.ScreenWorkArea(x, y)
	w, hh := t.nodes[d].nw, t.nodes[d].nh
	w, hh = max(w, 160), max(hh, 40)
	if aw > 200 && ah > 200 { // the frame takes some
		w, hh = min(w, aw-40), min(hh, ah-60)
	}
	m.r.Max = h.org.Add(image.Pt(w, hh))
	c.place(t, d, m.r)
}

// syncDialogs opens, sizes and closes the windows as the shown tree says
func (c *Ctx) syncDialogs() {
	t := c.shown
	if !c.opened || c.closed || len(t.nodes) <= rootOverlay {
		return
	}
	var now []int32
	for ch := t.nodes[rootOverlay].first; ch >= 0; ch = t.nodes[ch].next {
		if n := &t.nodes[ch]; n.kind == kBackdrop && n.out {
			now = append(now, ch)
		}
	}
	// those that stay are the first ones; the rest close, the deepest first
	same := 0
	for same < len(now) && same < len(c.dialogWins) && c.dialogWins[same].id == t.nodes[now[same]].id {
		same++
	}
	for len(c.dialogWins) > same {
		c.closeDialogWin()
	}
	for k, i := range now {
		n := &t.nodes[i]
		size, title := n.r.Size(), n.text
		if k < len(c.dialogWins) {
			d := c.dialogWins[k]
			if s := d.win.Scale(); d.size != size || d.scale != s {
				d.size, d.scale = size, s
				d.win.Resize(size.X, size.Y)
			}
			if d.title != title {
				d.title = title
				d.win.SetTitle(title)
			}
			continue
		}
		c.openDialogWin(n.id, n.r, title)
	}
}

func (c *Ctx) openDialogWin(id uint64, r image.Rectangle, title string) {
	parent := c.inputWin()
	z := zoomWin{c: c}
	z.Window = platform.CreateWindow(title, -1, -1, z.out(r.Dx()), z.out(r.Dy()), false, false)
	w := platform.Window(z)
	d := &dialogWin{id: id, win: w, org: r.Min, size: r.Size(), title: title}
	w.SetDialogFrame()
	c.dialogTheme(d)
	c.connectDialog(d)
	d.center(parent)
	c.dialogWins = append(c.dialogWins, d)
	c.compose, c.altDown = "", false
	// the release of a button held now comes to nobody
	c.active, c.grab, c.hot, c.drag = 0, 0, 0, dragging{}
	// Before it is shown, which puts it above the rest; but the window
	// managers of Linux hear of it only for a window that is shown
	late := runtime.GOOS == "linux"
	if c.onTop && !late {
		w.SetAlwaysOnTop(true)
	}
	w.ShowModal(rawWin(parent))
	if c.onTop && late {
		w.SetAlwaysOnTop(true)
	}
	if s := w.Scale(); s != d.scale { // it has come to a screen of another scale
		d.center(parent)
	}
	c.Wake() // its texts are measured for it, its pop-ups get windows
}

// center puts the window in the middle of its parent, on the screen
func (d *dialogWin) center(parent platform.Window) {
	px, py := parent.ClientToScreen(0, 0)
	pw, ph := parent.Size()
	x, y := px+(pw-d.size.X)/2, py+(ph-d.size.Y)/2
	const title = 32
	ax, ay, aw, ah := parent.ScreenWorkArea(px+pw/2, py+ph/2)
	if aw > 0 && ah > 0 {
		x = max(ax+8, min(x, ax+aw-d.size.X-8))
		y = max(ay+title, min(y, ay+ah-d.size.Y-8))
	}
	d.win.Resize(d.size.X, d.size.Y)
	for range 2 { // the first move may change the scale
		k := 1.0
		if a, b := parent.Scale(), d.win.Scale(); a > 0 && b > 0 && runtime.GOOS == "windows" {
			k = a / b // its logical pixels are those of the window's own screen
		}
		d.win.MoveClient(int(math.Round(float64(x)*k)), int(math.Round(float64(y)*k)))
	}
	d.win.Resize(d.size.X, d.size.Y)
	d.scale = d.win.Scale()
}

func (c *Ctx) dialogTheme(d *dialogWin) {
	d.win.SetBackgroundColor(rgbaOf(c.theme.Popup))
	d.win.SetDarkMode(c.theme.Dark)
}

// closeDialogWin closes the window of the deepest dialog
func (c *Ctx) closeDialogWin() {
	k := len(c.dialogWins) - 1
	d := c.dialogWins[k]
	keep := c.popouts[:0]
	for _, po := range c.popouts { // they go with it
		if po.host == d {
			if c.over == po {
				c.over = nil
			}
			po.shown = false
			po.win.Close()
			continue
		}
		keep = append(keep, po)
	}
	c.popouts = keep
	c.dialogWins = c.dialogWins[:k]
	c.compose = ""
	d.closed = true
	d.win.Close()
}

func (c *Ctx) connectDialog(d *dialogWin) {
	w := d.win
	live := func() bool { return !c.closed && !d.closed }
	at := func(f func(x, y int)) func(x, y int) {
		return func(x, y int) {
			if live() {
				f(x+d.org.X, y+d.org.Y)
			}
		}
	}
	w.OnPaint(func(img *image.RGBA) { c.paintDialogWin(d, img) })
	w.OnMouseMove(at(func(x, y int) {
		c.over = nil
		c.mouseMove(x, y)
	}))
	w.OnMouseButtonDown(func(b platform.MouseButton, x, y int) {
		at(func(x, y int) { c.mouseDown(b, x, y, false) })(x, y)
	})
	w.OnMouseButtonDblClick(func(b platform.MouseButton, x, y int) {
		at(func(x, y int) { c.mouseDown(b, x, y, true) })(x, y)
	})
	w.OnMouseButtonUp(func(b platform.MouseButton, x, y int) {
		at(func(x, y int) { c.mouseUp(b, x, y) })(x, y)
	})
	w.OnMouseLeave(func() {
		if c.over == nil && live() {
			c.mouseLeave()
		}
	})
	w.OnMouseWheel(func(dx, dy int) {
		if live() {
			c.mouseWheel(dx, dy)
		}
	})
	w.OnMouseWheelFine(func(dx, dy float64) {
		if live() {
			c.mouseWheelFine(dx, dy)
		}
	})
	w.OnScroll(func(dx, dy float64) {
		if live() {
			c.mouseScroll(dx, dy)
		}
	})
	w.OnMagnify(func(zoom float64) {
		if live() {
			c.magnify(zoom)
		}
	})
	w.OnTouch(func(ev platform.TouchEvent) {
		if !live() {
			return
		}
		ev.X += float64(d.org.X)
		ev.Y += float64(d.org.Y)
		c.onTouch(ev)
	})
	w.OnFilesDropped(func(files []string, x, y int) {
		if live() {
			c.filesDropped(files, x+d.org.X, y+d.org.Y)
		}
	})
	w.SetAccess(accessProvider{c, d})
	w.OnCompose(func(text string, caret int) {
		if live() {
			c.composed(text, caret)
		}
	})
	w.OnKeyDown(func(k platform.Key, mods platform.KeyModifiers) bool {
		if !live() {
			return true // a key held: not for the window below
		}
		return c.keyDown(k, mods)
	})
	w.OnKeyUp(func(k platform.Key, _ platform.KeyModifiers) { c.keyUp(k) })
	w.OnChar(func(ch rune) {
		if live() {
			c.char(ch)
		}
	})
	w.OnMove(func(int, int) {
		if live() {
			c.movedWindow()
		}
	})
	w.OnResize(func(int, int) {
		if w.Scale() != d.scale && live() { // another screen
			c.Wake()
		}
	})
	w.OnActivate(func() {
		if live() {
			c.gotActive()
		}
	})
	w.OnDeactivate(func() {
		if live() {
			c.lostActive()
		}
	})
	w.OnCloseRequest(func() bool {
		if !live() {
			return true
		}
		c.closeMenus()
		c.popup = 0
		c.dialogClose = d.id // as Escape: the program closes it
		c.ev = event{}
		c.pass()
		return false
	})
}

// recordDialogWin makes the display list of the dialog's window
func (c *Ctx) recordDialogWin(d *dialogWin, scale float64, size image.Point) (image.Rectangle, bool) {
	i, ok := c.shown.byID[d.id]
	if !ok || c.shown.nodes[i].first < 0 {
		return image.Rectangle{}, false
	}
	at := image.Pt(int(math.Round(float64(d.org.X)*scale)), int(math.Round(float64(d.org.Y)*scale)))
	box := image.Rectangle{Min: at, Max: at.Add(size)}
	d.dl.items = d.dl.items[:0]
	p := &painter{c: c, dl: &d.dl, scale: scale, bound: box, clip: c.shown.nodes[i].r}
	c.atScale(scale, func() {
		t := c.shown
		for ch := t.nodes[t.nodes[i].first].first; ch >= 0; ch = t.nodes[ch].next {
			c.paintNode(p, ch)
		}
	})
	return box, true
}

func (c *Ctx) paintDialogWin(d *dialogWin, img *image.RGBA) {
	if c.closed || d.closed || len(img.Pix) == 0 || len(c.shown.nodes) <= rootOverlay {
		return
	}
	if d.scale != 0 && d.win.Scale() != d.scale {
		c.Wake() // it is on another screen: the layout follows
	}
	box, ok := c.recordDialogWin(d, d.win.Scale(), img.Rect.Size())
	at := *img
	at.Rect = img.Rect.Add(box.Min)
	cv := &canvas{img: &at, clip: at.Rect}
	var bg color.NRGBA = c.theme.Popup
	cv.fill(bg)
	if ok {
		c.drawItems(cv, d.dl.items, at.Rect, d.win.Scale())
	}
}

// refreshDialogs paints again the dialogs whose content changed
func (c *Ctx) refreshDialogs() {
	for _, d := range c.dialogWins {
		s := d.win.Scale()
		size := image.Pt(int(math.Ceil(float64(d.size.X)*s)), int(math.Ceil(float64(d.size.Y)*s)))
		if _, ok := c.recordDialogWin(d, s, size); !ok {
			continue
		}
		h := hasher(fnvOffset)
		h.put(uint64(c.themeGen))
		for k := range d.dl.items {
			h.put(d.dl.items[k].hash)
			h.put(uint64(d.dl.items[k].ver))
		}
		if uint64(h) != d.hash {
			d.hash = uint64(h)
			d.win.Update()
		}
	}
}

// update paints what changed in all the windows
func (c *Ctx) update() {
	c.win.Update()
	if len(c.dialogWins) > 0 {
		c.refreshDialogs()
		c.refreshPopouts() // the main window may be out of sight
	}
}
