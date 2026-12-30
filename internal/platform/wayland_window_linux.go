package platform

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"unsafe"

	"golang.org/x/image/draw"
)

// wlWindow is what a window has of Wayland; the rest is in nativeWindow.
// A hidden window has no surface at all: one is made by each Show.
type wlWindow struct {
	c *nativeWindow
	d *wlDisplay

	surf                  wlSurface
	xdg, toplevel         uint32
	decoration, fraction  uint32
	dialog                uint32
	configured            bool
	maximized, fullscreen bool
	serverFrame           bool // the compositor draws the frame
	frame                 *wlFrame

	w, h           int // the size of the content, logical
	normW, normH   int // not maximized
	askW, askH     int // of the configure going on
	askMax, askFul bool
	boundW, boundH int // the most the window should be, with its frame (configure_bounds); 0: not told
	minW, minH     int
	scale          float64
	title          string
	dark           bool
	modal          bool
	seeThrough     float64 // 0 opaque, 1 not seen at all
	icon           *image.RGBA
	iconBuf        *wlBuffer
	exported       uint32
	handle         string // by which other programs know the window, "" for none yet
}

// PlaceKnown tells whether Pos is where the window is: with Wayland nobody
// tells
func (c *nativeWindow) PlaceKnown() bool { return c.platform.wl == nil }

func wordsOf(b []byte) []uint32 {
	if len(b) < 4 {
		return nil
	}
	return unsafe.Slice((*uint32)(unsafe.Pointer(&b[0])), len(b)/4)
}

// wlCreateWindow is createWindow with Wayland
func wlCreateWindow(title string, width, height int, maximized bool) *nativeWindow {
	c := &nativeWindow{showMaximized: maximized}
	p := &c.platform
	p.bgColor = color.RGBA{0, 50, 0, 255}
	p.allowMinimize, p.allowMaximize = true, true
	p.prevSetPosX, p.prevSetPosY = -1, -1
	p.done = make(chan struct{})
	wl.lastWin++
	p.window = wl.lastWin
	w := &wlWindow{c: c, d: wl, title: title, w: max(width, 1), h: max(height, 1), scale: wl.startScale()}
	w.normW, w.normH = w.w, w.h
	w.frame = &wlFrame{w: w}
	p.wl = w
	w.sized()
	hwndsMu.Lock()
	hwnds[windowId(p.window)] = c
	hwndsMu.Unlock()
	atspiStart()
	return c
}

// sized sets the sizes in pixels by the logical ones
func (w *wlWindow) sized() {
	w.c.scale = w.scale
	w.c.windowWidth = max(1, int(math.Round(float64(w.w)*w.scale)))
	w.c.windowHeight = max(1, int(math.Round(float64(w.h)*w.scale)))
}

func (w *wlWindow) setScale(s float64) {
	if s <= 0 || s == w.scale {
		return
	}
	w.scale = s
	w.sized()
	w.frame.redraw()
	w.c.platform.needPaint.Store(true)
	if w.c.onResize != nil {
		w.c.onResize(w.w, w.h)
	}
}

func (w *wlWindow) show() {
	if w.surf.id != 0 {
		w.d.activate(w.surf.id)
		return
	}
	d := w.d
	w.configured = false
	w.surf.open(d, wlTarget{win: w.c}, func(m *wlMsg) {
		if m.op == 2 && w.fraction == 0 { // preferred_buffer_scale
			w.setScale(float64(m.int()))
		}
	})
	if d.fractional != 0 {
		w.fraction = d.new(func(m *wlMsg) { w.setScale(float64(m.u32()) / 120) })
		d.req(d.fractional, 1, w.fraction, w.surf.id)
	}
	// (an event may come yet to what is destroyed: it is not of the new one)
	var xdg, toplevel uint32
	xdg = d.new(func(m *wlMsg) {
		if m.op == 0 && w.xdg == xdg {
			w.configure(m.u32())
		}
	})
	w.xdg = xdg
	d.req(d.wm, 2, w.xdg, w.surf.id)
	toplevel = d.new(func(m *wlMsg) {
		if w.toplevel == toplevel {
			w.toplevelEvent(m)
		}
	})
	w.toplevel = toplevel
	d.req(w.xdg, 1, w.toplevel)
	d.req(w.toplevel, 2, w.title)
	d.req(w.toplevel, 3, filepath.Base(os.Args[0]))
	if p := w.c.platform.modalParent; p != nil && p.platform.wl.toplevel != 0 {
		d.req(w.toplevel, 1, p.platform.wl.toplevel)
		if d.dialogs != 0 && w.modal && modalHintWanted() {
			w.dialog = d.new(nil)
			d.req(d.dialogs, 1, w.dialog, w.toplevel)
			d.req(w.dialog, 1)
		}
	}
	w.serverFrame = false
	if d.decorations != 0 {
		var decoration uint32
		decoration = d.new(func(m *wlMsg) {
			if w.decoration == decoration {
				w.serverFrame = m.u32() == 2
			}
		})
		w.decoration = decoration
		d.req(d.decorations, 1, w.decoration, w.toplevel)
		d.req(w.decoration, 1, 2)
	}
	if w.c.showMaximized {
		d.req(w.toplevel, 9)
		w.c.showMaximized = false
	}
	if w.c.platform.fullscreen {
		d.req(w.toplevel, 11, 0)
	}
	w.limits()
	w.showIcon()
	w.surf.fade(w.seeThrough)
	if d.exporter != 0 {
		var exported uint32
		exported = d.new(func(m *wlMsg) {
			if m.op == 0 && w.exported == exported {
				w.handle = m.str()
			}
		})
		w.exported = exported
		d.req(d.exporter, 1, w.exported, w.surf.id)
	}
	if d.token != "" {
		d.activate(w.surf.id)
	}
	d.req(w.surf.id, 6)
}

// setOpacity makes the whole window see-through
func (w *wlWindow) setOpacity(v float64) {
	w.seeThrough = 1 - max(0, min(v, 1))
	w.surf.fade(w.seeThrough)
	w.frame.redraw()
	w.c.platform.exposed = true
	w.c.Update()
}

func (w *wlWindow) setIcon(icon *image.RGBA) {
	w.icon = icon
	w.showIcon()
}

// showIcon gives the icon to the compositor
func (w *wlWindow) showIcon() {
	d := w.d
	if w.icon == nil || w.toplevel == 0 || d.icons == 0 {
		return
	}
	src := fitIcon(w.icon, 256*256)
	n := max(src.Rect.Dx(), src.Rect.Dy()) // it is to be a square
	if n <= 0 {
		return
	}
	b := d.newBuffer(n, n, wlARGB)
	if b == nil {
		return
	}
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	at := image.Pt((n-src.Rect.Dx())/2, (n-src.Rect.Dy())/2)
	draw.Draw(img, src.Rect.Sub(src.Rect.Min).Add(at), src, src.Rect.Min, draw.Src)
	copyRGBAToBGRA(wordsOf(b.data), n, img, img.Rect)
	id := d.new(nil)
	d.req(d.icons, 1, id)
	d.req(id, 2, b.id, 1)
	d.req(d.icons, 2, w.toplevel, id)
	d.req(id, 0)
	if w.iconBuf != nil {
		w.iconBuf.free(d)
	}
	w.iconBuf = b
}

// hide takes the window off the screen, with all it has there
func (w *wlWindow) hide() {
	if w.surf.id == 0 {
		return
	}
	d := w.d
	for _, p := range append([]*wlPopup(nil), d.popups...) {
		if p.owner == w.c {
			p.unmap()
		}
	}
	// the dialogs over it stay, without it
	for _, c := range openWindows() {
		if o := c.platform.wl; c.platform.modalParent == w.c && o.toplevel != 0 {
			d.req(o.toplevel, 1, 0)
		}
	}
	w.frame.close()
	w.handle = ""
	for _, id := range []*uint32{&w.exported, &w.dialog, &w.decoration, &w.fraction, &w.toplevel, &w.xdg} {
		if *id != 0 {
			d.req(*id, 0)
			*id = 0
		}
	}
	focused := w.c.platform.focused
	w.surf.close()
	w.configured = false
	if focused {
		w.c.wlFocus(false) // no event comes of a surface that is no more
	}
}

func (w *wlWindow) toplevelEvent(m *wlMsg) {
	switch m.op {
	case 0: // configure: in force with that of the surface
		w.askW, w.askH = m.int(), m.int()
		w.askMax, w.askFul = false, false
		states := m.bytes()
		for _, s := range wordsOf(states) {
			switch s {
			case 1:
				w.askMax = true
			case 2:
				w.askFul = true
			}
		}
	case 1: // close
		w.closeAsked()
	case 2: // configure_bounds: the work area, as it were
		w.boundW, w.boundH = m.int(), m.int()
	}
}

func (w *wlWindow) closeAsked() {
	c := w.c
	if c.inputBlocked() || c.platform.closed {
		return
	}
	if c.onCloseRequest == nil || c.onCloseRequest() {
		c.Close()
	}
}

// configure takes the size and the state the compositor wants
func (w *wlWindow) configure(serial uint32) {
	w.d.req(w.xdg, 4, serial)
	was := w.maximized || w.fullscreen
	w.maximized, w.fullscreen = w.askMax, w.askFul
	w.c.platform.fullscreen = w.fullscreen
	now := w.maximized || w.fullscreen
	nw, nh := w.askW, w.askH
	if nw > 0 && nh > 0 {
		nh -= w.titleHeight()
	} else {
		nw, nh = w.w, w.h
		if was && !now {
			nw, nh = w.normW, w.normH
		}
		// shown for the first time bigger than the screen: what fits
		if !w.configured && !now && !w.c.platform.dialog && w.boundW > 0 && w.boundH > 0 {
			nw = min(nw, max(w.boundW, w.minW))
			nh = min(nh, max(w.boundH-w.titleHeight(), w.minH))
		}
	}
	w.askW, w.askH = 0, 0
	w.frame.redraw()
	w.resize(max(nw, 1), max(nh, 1))
	if !now {
		w.normW, w.normH = w.w, w.h
	}
	w.configured = true
	w.c.platform.exposed = true
	w.c.platform.needPaint.Store(true)
}

// resize makes the content of the size
func (w *wlWindow) resize(nw, nh int) {
	if nw == w.w && nh == w.h {
		return
	}
	w.w, w.h = nw, nh
	w.sized()
	w.frame.redraw()
	w.c.platform.needPaint.Store(true)
	if w.c.onResize != nil {
		w.c.onResize(nw, nh)
	}
}

// ownFrame tells whether the program draws the frame
func (w *wlWindow) ownFrame() bool {
	return !w.serverFrame && !w.fullscreen && w.d.subcompositor != 0
}

func (w *wlWindow) titleHeight() int {
	if w.ownFrame() {
		return wlTitle
	}
	return 0
}

// limits tells the smallest and the largest size
func (w *wlWindow) limits() {
	if w.toplevel == 0 {
		return
	}
	t := w.titleHeight()
	tall := func(h int) int {
		if h > 0 {
			return h + t
		}
		return 0
	}
	if w.c.platform.dialog {
		w.d.req(w.toplevel, 8, w.w, tall(w.h))
		w.d.req(w.toplevel, 7, w.w, tall(w.h))
		return
	}
	w.d.req(w.toplevel, 8, w.minW, tall(w.minH))
}

func (w *wlWindow) canPaint() bool { return w.configured && w.surf.ready() }

// present shows the picture of the window
func (w *wlWindow) present(img *image.RGBA, damage []image.Rectangle, all bool) {
	if !w.configured || w.surf.id == 0 {
		return
	}
	if all {
		damage = []image.Rectangle{img.Rect}
	}
	framed := w.frame.update()
	if len(damage) == 0 && !framed {
		return
	}
	t := w.titleHeight()
	w.d.req(w.xdg, 3, 0, -t, w.w, w.h+t)
	w.limits()
	w.surf.show(img, damage, w.w, w.h, w.scale, wlXRGB, func() {})
}

func (w *wlWindow) setTitle(s string) {
	w.title = s
	if w.toplevel != 0 {
		w.d.req(w.toplevel, 2, s)
	}
	w.frame.redraw()
	w.c.Update()
}

// workArea is where the pop-ups and dialogs of the window may lie, by its
// own corner: where the window is on the screen nobody tells, so it is taken
// to be in the middle. The compositor moves what does not fit after all.
func (w *wlWindow) workArea() (x, y, aw, ah int) {
	for _, o := range w.d.outputs {
		if ow, oh := o.size(); ow > 0 && oh > 0 && (aw == 0 || ow*oh < aw*ah) {
			aw, ah = ow, oh
		}
	}
	if aw == 0 {
		aw, ah = 1280, 720
	}
	aw, ah = max(aw, w.w), max(ah, w.h)
	return -(aw - w.w) / 2, -(ah - w.h) / 2, aw, ah
}

// --- the pop-ups --------------------------------------------------------------

// wlPopup is a menu, a list or a tooltip: a popup of xdg-shell. It takes no
// grab: the keys stay with the window, and it closes the popup itself.
type wlPopup struct {
	popupCallbacks
	owner       *nativeWindow
	interactive bool
	closed      bool
	cursor      MouseCursor

	surf       wlSurface
	xdg, popup uint32
	configured bool
	fresh      bool     // nothing of it is shown yet
	x, y, w, h int      // by the corner of the window's content
	parent     *wlPopup // it is tied to this one; nil: to the window
	canvas     []byte
	needPaint  atomic.Bool
}

func wlCreatePopup(owner *nativeWindow, interactive bool) PopupWindow {
	p := &wlPopup{owner: owner, interactive: interactive, cursor: MouseCursorArrow}
	p.scale = owner.Scale()
	wl.popups = append(wl.popups, p)
	return p
}

// ShowAt puts the popup at a point of the window (see ClientToScreen)
func (p *wlPopup) ShowAt(x, y, width, height int) {
	o := p.owner.platform.wl
	if p.closed || width <= 0 || height <= 0 || o.xdg == 0 || !o.configured {
		return
	}
	kids := p.unmap()
	d := o.d
	p.scale = p.owner.Scale()
	p.x, p.y, p.w, p.h = x, y, width, height
	defer func() {
		for _, k := range kids { // those tied to it
			k.ShowAt(k.x, k.y, k.w, k.h)
		}
	}()
	p.surf.open(d, wlTarget{popup: p}, nil)
	if !p.interactive { // the mouse passes through
		region := d.new(nil)
		d.req(d.compositor, 1, region)
		d.req(p.surf.id, 5, region)
		d.req(region, 0)
	}
	var xdg, popup uint32
	xdg = d.new(func(m *wlMsg) {
		if m.op == 0 && p.xdg == xdg {
			d.req(p.xdg, 4, m.u32())
			p.configured = true
			p.needPaint.Store(true)
		}
	})
	p.xdg = xdg
	d.req(d.wm, 2, p.xdg, p.surf.id)
	place := d.new(nil)
	d.req(d.wm, 1, place)
	d.req(place, 1, width, height)
	// It is tied to a point inside its parent, the rest is an offset; all is
	// by the corner of the parent with its frame. GNOME has it that a popup
	// touches its parent.
	t := o.titleHeight()
	base, parent := image.Rect(0, -t, o.w, o.h), o.xdg
	me := image.Rect(x, y, x+width, y+height)
	p.parent = nil
	if !wlTouch(me, base) {
		for _, q := range d.popups {
			box := image.Rect(q.x, q.y, q.x+q.w, q.y+q.h)
			if q != p && q.owner == p.owner && q.xdg != 0 && q.configured && !q.fresh && q.interactive && wlTouch(me, box) {
				p.parent, base, parent = q, box, q.xdg
				break
			}
		}
		x = min(max(x, base.Min.X-width), base.Max.X)
		y = min(max(y, base.Min.Y-height), base.Max.Y)
	}
	ax, ay := min(max(x, base.Min.X), base.Max.X-1), min(max(y, base.Min.Y), base.Max.Y-1)
	d.req(place, 2, ax-base.Min.X, ay-base.Min.Y, 1, 1)
	d.req(place, 3, 5) // the anchor: the corner at the left top
	d.req(place, 4, 8) // and it lies to the right and down
	d.req(place, 6, x-ax, y-ay)
	d.req(place, 5, 1|2) // what is off the screen slides back
	popup = d.new(func(m *wlMsg) {
		if m.op == 1 && p.popup == popup { // popup_done: the compositor has closed it
			p.unmap()
		}
	})
	p.popup = popup
	d.req(p.xdg, 2, p.popup, parent, place)
	d.req(place, 0)
	d.req(p.xdg, 3, 0, 0, width, height)
	d.req(p.surf.id, 6)
	p.fresh = true
}

// wlTouch tells whether the boxes have a point or an edge in common
func wlTouch(a, b image.Rectangle) bool {
	return a.Min.X <= b.Max.X && b.Min.X <= a.Max.X && a.Min.Y <= b.Max.Y && b.Min.Y <= a.Max.Y
}

// unmap takes the popup off the screen, those tied to it first: they are
// returned
func (p *wlPopup) unmap() (kids []*wlPopup) {
	if p.surf.id == 0 {
		return nil
	}
	d := p.surf.d
	for _, k := range append([]*wlPopup(nil), d.popups...) {
		if k.parent == p && k.surf.id != 0 {
			k.unmap()
			kids = append(kids, k)
		}
	}
	d.req(p.popup, 0)
	d.req(p.xdg, 0)
	p.popup, p.xdg, p.parent, p.configured = 0, 0, nil, false
	p.surf.close()
	return kids
}

func (p *wlPopup) canPaint() bool { return p.configured && p.surf.ready() }

func (p *wlPopup) idle() {
	if p.canPaint() && p.needPaint.Swap(false) {
		p.paint()
	}
}

func (p *wlPopup) paint() {
	w := min(max(1, int(math.Round(float64(p.w)*p.scale))), maxCanvasWidth)
	h := min(max(1, int(math.Round(float64(p.h)*p.scale))), maxCanvasHeight)
	buf := growBuffer(&p.canvas, w*h*4)
	fillCanvasBuffer(buf, color.RGBA{0, 0, 0, 255})
	img := &image.RGBA{Pix: buf, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	if p.onPaint != nil {
		p.onPaint(img)
	}
	p.fresh = false
	p.surf.show(img, []image.Rectangle{img.Rect}, p.w, p.h, p.scale, wlXRGB, func() {})
}

func (p *wlPopup) Hide() { p.unmap() }

func (p *wlPopup) SetMouseCursor(cursor MouseCursor) {
	p.cursor = cursor
	if wl.seat.over.popup == p {
		wl.seat.setCursor()
	}
}

func (p *wlPopup) Update() {
	p.needPaint.Store(true)
	if !isUIThread() {
		wakeUIThread()
	}
}

func (p *wlPopup) Close() {
	if p.closed {
		return
	}
	p.closed = true
	p.unmap()
	for i, o := range wl.popups {
		if o == p {
			wl.popups = append(wl.popups[:i], wl.popups[i+1:]...)
			break
		}
	}
}

// wlClosePopups closes the pop-ups of a window that closes
func wlClosePopups(owner *nativeWindow) {
	for _, p := range append([]*wlPopup(nil), wl.popups...) {
		if p.owner == owner {
			p.Close()
		}
	}
}
