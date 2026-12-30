package platform

import (
	"fmt"
	"image"
	"math"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Wayland without X11 (a trial). Where there is an X server, XWayland in a
// Wayland session too, the windows are of X11 as they were; VGOUI_WAYLAND=1
// asks for Wayland, and it is used by itself where there is no X at all.
// VGOUI_WAYLAND=0: never.
//
// What Wayland lets no program do: know or choose the place of its windows,
// keep one above the rest, take keys of other programs.
//
// All is on the UI thread: the event loop (runLoopUntil) waits for both.

// wl is the connection to the compositor, nil with X11
var wl *wlDisplay

var wlTried bool

// wlDisplay is the compositor: what it has and what we have of it
type wlDisplay struct {
	*wlConn
	globals map[string]wlGlobal

	compositor, shm, wm                           uint32
	subcompositor, viewporter, fractional         uint32
	decorations, cursorShapes, dialogs, activator uint32
	xdgOutputs, icons, exporter                   uint32
	compositorV                                   int

	outputs []*wlOutput
	seat    wlSeat
	data    wlData
	input   wlTextInput

	surfaces map[uint32]wlTarget // who has the pointer or the keys of a surface
	popups   []*wlPopup
	lastWin  uintptr // the windows are numbered
	token    string  // from who lets the program bring a window to the front, for once
}

type wlGlobal struct {
	name    uint32
	version int
}

type wlOutput struct {
	id, name   uint32
	w, h       int
	scale      int
	x, y       int
	transposed bool
	lw, lh     int // logical, as the compositor tells; 0: it does not
}

// wlTarget is what a surface is of: a window, its frame or a popup
type wlTarget struct {
	win   *nativeWindow
	frame bool
	popup *wlPopup
}

// wlWanted tells whether to try Wayland
func wlWanted(getenv func(string) string) bool {
	switch getenv("VGOUI_WAYLAND") {
	case "0":
		return false
	case "1":
		return true
	}
	return getenv("DISPLAY") == "" && (getenv("WAYLAND_DISPLAY") != "" || getenv("WAYLAND_SOCKET") != "")
}

// onWayland tells whether the windows are of Wayland, connecting first
func onWayland() bool {
	if !wlTried && !IsHeadless() {
		wlTried = true
		// (or there is an X server told of, but it is not there)
		if wlWanted(os.Getenv) || os.Getenv("VGOUI_WAYLAND") != "0" && os.Getenv("WAYLAND_DISPLAY") != "" && tryOpenDisplay() != nil {
			d, err := wlOpen()
			if err != nil {
				fmt.Fprintln(os.Stderr, "vgoui: no Wayland:", err)
			} else {
				wl = d
			}
		}
	}
	return wl != nil
}

func wlOpen() (*wlDisplay, error) {
	if !loadXkb() {
		return nil, fmt.Errorf("no libxkbcommon")
	}
	conn, err := wlDial()
	if err != nil {
		return nil, err
	}
	d := &wlDisplay{wlConn: conn, globals: map[string]wlGlobal{}, surfaces: map[uint32]wlTarget{}}
	var registry uint32
	registry = d.new(func(m *wlMsg) {
		name := m.u32()
		switch m.op {
		case 0:
			iface := m.str()
			g := wlGlobal{name, m.int()}
			if iface == "wl_output" {
				d.addOutput(registry, g)
				return
			}
			if _, dup := d.globals[iface]; !dup {
				d.globals[iface] = g
			}
		case 1:
			d.removeOutput(name)
		}
	})
	d.req(1, 1, registry)
	d.roundtrip()
	bind := func(iface string, version int, h func(m *wlMsg)) (uint32, int) {
		g, ok := d.globals[iface]
		if !ok {
			return 0, 0
		}
		version = min(version, g.version)
		id := d.new(h)
		d.req(registry, 0, g.name, iface, version, id)
		return id, version
	}
	d.compositor, d.compositorV = bind("wl_compositor", 6, nil)
	d.shm, _ = bind("wl_shm", 1, nil)
	d.wm, _ = bind("xdg_wm_base", 5, func(m *wlMsg) {
		if m.op == 0 {
			d.req(d.wm, 3, m.u32()) // ping: pong
		}
	})
	if d.compositor == 0 || d.compositorV < 4 || d.shm == 0 || d.wm == 0 {
		if d.err == nil {
			d.err = fmt.Errorf("the compositor lacks what is needed")
		}
		d.close()
		return nil, d.err
	}
	d.subcompositor, _ = bind("wl_subcompositor", 1, nil)
	d.viewporter, _ = bind("wp_viewporter", 1, nil)
	if d.viewporter != 0 {
		d.fractional, _ = bind("wp_fractional_scale_manager_v1", 1, nil)
	}
	if os.Getenv("VGOUI_WAYLAND_FRAME") != "1" { // it draws the frames of the windows by itself, for trying
		d.decorations, _ = bind("zxdg_decoration_manager_v1", 1, nil)
	}
	d.cursorShapes, _ = bind("wp_cursor_shape_manager_v1", 1, nil)
	d.dialogs, _ = bind("xdg_wm_dialog_v1", 1, nil)
	d.activator, _ = bind("xdg_activation_v1", 1, nil)
	d.icons, _ = bind("xdg_toplevel_icon_manager_v1", 1, nil)
	d.exporter, _ = bind("zxdg_exporter_v2", 1, nil)
	d.token = os.Getenv("XDG_ACTIVATION_TOKEN") // of who started the program
	os.Unsetenv("XDG_ACTIVATION_TOKEN")         // and it is not for those it starts
	if d.xdgOutputs, _ = bind("zxdg_output_manager_v1", 3, nil); d.xdgOutputs != 0 {
		for _, o := range d.outputs {
			d.askOutput(o)
		}
	}
	var seatV int
	d.seat.id, seatV = bind("wl_seat", 8, d.seat.event)
	d.seat.d, d.seat.version = d, seatV
	if d.seat.id != 0 {
		var manager uint32
		var v int
		if manager, v = bind("wl_data_device_manager", 3, nil); v == 3 {
			d.data.open(d, manager)
		}
		if manager, _ = bind("zwp_text_input_manager_v3", 1, nil); manager != 0 {
			d.input.open(d, manager)
		}
	}
	d.roundtrip()
	d.roundtrip() // what the answers asked for
	if d.err != nil {
		d.close()
		return nil, d.err
	}
	return d, nil
}

func (d *wlDisplay) addOutput(registry uint32, g wlGlobal) {
	o := &wlOutput{name: g.name, scale: 1}
	o.id = d.new(func(m *wlMsg) {
		switch m.op {
		case 0: // geometry
			o.x, o.y = m.int(), m.int()
			m.int()
			m.int()
			m.int()
			m.str()
			m.str()
			o.transposed = m.int()%2 == 1
		case 1: // mode
			if flags, w, h := m.u32(), m.int(), m.int(); flags&1 != 0 {
				o.w, o.h = w, h
			}
		case 3:
			o.scale = max(1, m.int())
		}
	})
	d.req(registry, 0, g.name, "wl_output", min(g.version, 2), o.id)
	d.outputs = append(d.outputs, o)
	d.askOutput(o)
}

// askOutput asks for the logical size of the screen: with a scale of 1.5
// wl_output tells 2
func (d *wlDisplay) askOutput(o *wlOutput) {
	if d.xdgOutputs == 0 {
		return
	}
	id := d.new(func(m *wlMsg) {
		switch m.op {
		case 0:
			o.x, o.y = m.int(), m.int()
		case 1:
			o.lw, o.lh = m.int(), m.int()
		}
	})
	d.req(d.xdgOutputs, 1, id, o.id)
}

func (d *wlDisplay) removeOutput(name uint32) {
	for i, o := range d.outputs {
		if o.name == name {
			d.outputs = append(d.outputs[:i], d.outputs[i+1:]...)
			return
		}
	}
}

// size is the size of the screen in logical pixels, as near as it is known
func (o *wlOutput) size() (w, h int) {
	if o.lw > 0 && o.lh > 0 {
		return o.lw, o.lh
	}
	w, h = o.w/o.scale, o.h/o.scale
	if o.transposed {
		w, h = h, w
	}
	return w, h
}

// screens are the screens, without what the compositor tells nobody: the
// panels
func (d *wlDisplay) screens() []Screen {
	var all []Screen
	for i, o := range d.outputs {
		w, h := o.size()
		r := image.Rect(o.x, o.y, o.x+w, o.y+h)
		scale := float64(o.scale)
		if pw := o.w; w > 0 && pw > 0 && !o.transposed { // the exact one, with its fraction
			scale = math.Round(float64(pw)/float64(w)*120) / 120
		}
		all = append(all, Screen{Bounds: r, Work: r, Scale: scale, Primary: i == 0})
	}
	return all
}

// startScale is the scale of a window the compositor has not told of yet
func (d *wlDisplay) startScale() float64 {
	if len(d.outputs) == 1 {
		return float64(d.outputs[0].scale)
	}
	return 1
}

// step does what came from the compositor; in each turn of the event loop
func (d *wlDisplay) step() {
	d.dispatch()
	d.seat.repeat()
	for _, p := range append([]*wlPopup(nil), d.popups...) {
		p.idle()
	}
	d.flush()
	if d.err != nil {
		// As with X11: without the display there is no program
		fmt.Fprintln(os.Stderr, "vgoui:", d.err)
		os.Exit(1)
	}
}

// nextTimer is when there is something to do without an event
func (d *wlDisplay) nextTimer(most time.Duration) time.Duration {
	if t := d.seat.repeatAt; !t.IsZero() {
		most = min(most, time.Until(t))
	}
	for _, p := range d.popups {
		if p.needPaint.Load() && p.canPaint() {
			return 0
		}
	}
	return max(most, 0)
}

// --- the pictures -----------------------------------------------------------

// wlBuffer is memory shared with the compositor, for one picture
type wlBuffer struct {
	id     uint32
	data   []byte
	w, h   int
	busy   bool // the compositor reads it
	gone   bool
	dirty  []image.Rectangle // what is newer in the window's picture
	format uint32
}

const (
	wlARGB = 0
	wlXRGB = 1
)

// wlSurface is a surface and its pictures
type wlSurface struct {
	d        *wlDisplay
	id       uint32
	viewport uint32
	faded    uint32 // how much of it is not there: 0 opaque, 255 all
	bufs     []*wlBuffer
	waiting  bool // for the compositor to show the last picture
	gen      int  // counts: an event of a surface before is not of this one
}

func (s *wlSurface) open(d *wlDisplay, t wlTarget, h func(m *wlMsg)) {
	s.d = d
	s.id = d.new(h)
	d.req(d.compositor, 0, s.id)
	d.surfaces[s.id] = t
	if d.viewporter != 0 {
		s.viewport = d.new(nil)
		d.req(d.viewporter, 1, s.viewport, s.id)
	}
	s.waiting = false
	s.gen++
}

func (s *wlSurface) close() {
	if s.id == 0 {
		return
	}
	d := s.d
	delete(d.surfaces, s.id)
	d.seat.gone(s.id)
	if s.viewport != 0 {
		d.req(s.viewport, 0)
	}
	d.req(s.id, 0)
	for _, b := range s.bufs {
		b.free(d)
	}
	s.id, s.viewport, s.bufs, s.waiting = 0, 0, nil, false
	s.gen++
}

func (b *wlBuffer) free(d *wlDisplay) {
	if !b.gone {
		b.gone = true
		d.req(b.id, 0)
		unix.Munmap(b.data)
		b.data = nil
	}
}

// ready tells whether a picture may be shown now
func (s *wlSurface) ready() bool {
	if s.id == 0 || s.waiting {
		return false
	}
	if len(s.bufs) < 3 {
		return true
	}
	for _, b := range s.bufs {
		if !b.busy {
			return true
		}
	}
	return false
}

// buffer is a free picture of the size
func (s *wlSurface) buffer(w, h int, format uint32) *wlBuffer {
	keep := s.bufs[:0]
	var free *wlBuffer
	for _, b := range s.bufs {
		if b.w != w || b.h != h || b.format != format {
			b.free(s.d)
			continue
		}
		keep = append(keep, b)
		if !b.busy && free == nil {
			free = b
		}
	}
	s.bufs = keep
	if free != nil {
		return free
	}
	b := s.d.newBuffer(w, h, format)
	if b != nil {
		s.bufs = append(s.bufs, b)
	}
	return b
}

// fade makes the surface see-through, from its next picture on, which is to
// be whole
func (s *wlSurface) fade(seeThrough float64) {
	v := uint32(math.Round(seeThrough * 255))
	if v != s.faded {
		s.faded = v
		for _, b := range s.bufs {
			b.dirty = append(b.dirty[:0], image.Rect(0, 0, b.w, b.h))
		}
	}
}

// fadePixels leaves part/255 of the pixels, premultiplied, in r
func fadePixels(pix []uint32, stride int, r image.Rectangle, part uint32) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := pix[y*stride+r.Min.X : y*stride+r.Max.X]
		for x, v := range row {
			// two colors at a time, rounded
			rb := (v&0xFF00FF)*part + 0x800080
			ag := (v>>8&0xFF00FF)*part + 0x800080
			rb = (rb + rb>>8&0xFF00FF) >> 8 & 0xFF00FF
			ag = (ag + ag>>8&0xFF00FF) & 0xFF00FF00
			row[x] = rb | ag
		}
	}
}

// newBuffer makes a picture, nil if there is no memory
func (d *wlDisplay) newBuffer(w, h int, format uint32) *wlBuffer {
	size := w * h * 4
	fd, err := unix.MemfdCreate("vgoui", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil
	}
	if unix.Ftruncate(fd, int64(size)) != nil {
		unix.Close(fd)
		return nil
	}
	data, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		unix.Close(fd)
		return nil
	}
	b := &wlBuffer{data: data, w: w, h: h, format: format, dirty: []image.Rectangle{image.Rect(0, 0, w, h)}}
	pool := d.new(nil)
	d.req(d.shm, 0, pool, wlFd(fd), size)
	b.id = d.new(func(m *wlMsg) { b.busy = false })
	d.req(pool, 0, b.id, 0, w, h, w*4, format)
	d.req(pool, 1)
	return b
}

// show shows what changed of the picture; w and h are its logical size.
// done is called when the next one may come.
func (s *wlSurface) show(img *image.RGBA, damage []image.Rectangle, w, h int, scale float64, format uint32, done func()) bool {
	iw, ih := img.Rect.Dx(), img.Rect.Dy()
	if s.faded > 0 {
		format = wlARGB
	}
	b := s.buffer(iw, ih, format)
	if b == nil {
		return false
	}
	for _, o := range s.bufs {
		if len(o.dirty) > 32 {
			o.dirty = []image.Rectangle{img.Rect}
		} else {
			o.dirty = append(o.dirty, damage...)
		}
	}
	pix := wordsOf(b.data)
	for _, r := range b.dirty {
		if r = r.Intersect(img.Rect); !r.Empty() {
			copyRGBAToBGRA(pix, iw, img, r)
			if s.faded > 0 {
				fadePixels(pix, iw, r, 255-s.faded)
			}
		}
	}
	b.dirty = b.dirty[:0]
	d := s.d
	if s.viewport != 0 {
		d.req(s.viewport, 2, w, h)
	} else {
		d.req(s.id, 8, max(1, int(scale)))
	}
	d.req(s.id, 1, b.id, 0, 0)
	for _, r := range damage {
		d.req(s.id, 9, r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	}
	b.busy = true
	if done != nil {
		s.waiting = true
		gen := s.gen
		cb := d.new(func(*wlMsg) {
			if gen == s.gen {
				s.waiting = false
				done()
			}
		})
		d.req(s.id, 3, cb)
	}
	d.req(s.id, 6)
	return true
}

// activate asks to bring the surface to the front: the compositor does it,
// or marks the window in the taskbar
func (d *wlDisplay) activate(surface uint32) {
	if d.activator == 0 || surface == 0 {
		return
	}
	if s := d.token; s != "" {
		d.token = ""
		d.req(d.activator, 2, s, surface)
		return
	}
	var token uint32
	token = d.new(func(m *wlMsg) {
		if m.op == 0 {
			s := m.str()
			d.req(token, 4)
			if _, ok := d.surfaces[surface]; ok {
				d.req(d.activator, 2, s, surface)
			}
		}
	})
	d.req(d.activator, 1, token)
	if d.seat.serial != 0 {
		d.req(token, 0, d.seat.serial, d.seat.id)
	}
	d.req(token, 3)
}

// wlToken takes a token of activation: the next window shown comes to the front
func wlToken(token string) {
	if wl != nil {
		wl.token = token
	}
}

// --- the mouse and the keyboard -----------------------------------------------

type wlSeat struct {
	d        *wlDisplay
	id       uint32
	version  int
	pointer  uint32
	keyboard uint32
	shapes   uint32    // sets the cursor
	drawn    wlCursors // the cursors without cursor-shape-v1
	serial   uint32    // of the last press: proves that the user did something

	// the pointer
	over        wlTarget
	overID      uint32
	enterSerial uint32
	x, y        float64
	held        int // buttons
	axis        wlAxis

	// the keyboard
	focus    uint32 // the surface with the keys
	keymap   wlKeymap
	rate     int // repeats a second
	delay    int // ms
	repeatAt time.Time
	repKey   uint32
}

// wlAxis is what the wheel did until the end of a frame of events
type wlAxis struct {
	x, y          float64
	x120, y120    int
	have, have120 bool
}

func (s *wlSeat) event(m *wlMsg) {
	if m.op != 0 { // capabilities
		return
	}
	caps := m.u32()
	d := s.d
	if caps&1 != 0 && s.pointer == 0 {
		s.pointer = d.new(s.pointerEvent)
		d.req(s.id, 0, s.pointer)
		if d.cursorShapes != 0 {
			s.shapes = d.new(nil)
			d.req(d.cursorShapes, 1, s.shapes, s.pointer)
		}
	}
	if caps&2 != 0 && s.keyboard == 0 {
		s.keyboard = d.new(s.keyboardEvent)
		d.req(s.id, 1, s.keyboard)
	}
}

// gone: the surface is no more
func (s *wlSeat) gone(surface uint32) {
	if s.overID == surface {
		s.over, s.overID = wlTarget{}, 0
	}
	if s.focus == surface {
		s.focus, s.repeatAt = 0, time.Time{}
	}
}

func (s *wlSeat) pointerEvent(m *wlMsg) {
	switch m.op {
	case 0: // enter
		s.enterSerial = m.u32()
		id := m.u32()
		s.x, s.y = m.fixed(), m.fixed()
		s.overID, s.over = id, s.d.surfaces[id]
		s.setCursor()
		if c := s.over.win; c != nil && !s.over.frame && !c.inputBlocked() && c.onMouseEnter != nil {
			c.onMouseEnter()
		}
		s.moved()
	case 1: // leave
		m.u32()
		t := s.over
		if m.u32() != s.overID {
			return
		}
		s.over, s.overID, s.held = wlTarget{}, 0, 0
		switch {
		case t.popup != nil:
			t.popup.mouseLeave()
		case t.frame:
			t.win.platform.wl.frame.leave()
		case t.win != nil && !t.win.inputBlocked() && t.win.onMouseLeave != nil:
			t.win.onMouseLeave()
		}
	case 2: // motion
		m.u32()
		s.x, s.y = m.fixed(), m.fixed()
		s.moved()
	case 3: // button
		serial := m.u32()
		m.u32()
		code, down := m.u32(), m.u32() == 1
		var b MouseButton
		switch code {
		case 0x110:
			b = MouseButtonLeft
		case 0x111:
			b = MouseButtonRight
		case 0x112:
			b = MouseButtonMiddle
		case 0x113, 0x116: // BTN_SIDE, BTN_BACK
			b = MouseButtonBack
		case 0x114, 0x115: // BTN_EXTRA, BTN_FORWARD
			b = MouseButtonForward
		default:
			return
		}
		if down {
			s.serial = serial
			s.held++
		} else {
			s.held = max(s.held-1, 0)
			if o := s.d.data.out; o != nil {
				o.ended = true // the button comes here: the compositor drags nothing
			}
		}
		s.button(b, down)
	case 4: // axis
		m.u32()
		kind, v := m.u32(), m.fixed()
		s.axis.have = true
		if kind == 0 {
			s.axis.y += v
		} else {
			s.axis.x += v
		}
	case 8: // axis_discrete, before value120
		kind, v := m.u32(), m.int()*120
		s.axisStep(kind, v)
	case 9: // axis_value120
		kind, v := m.u32(), m.int()
		s.axisStep(kind, v)
	case 5: // frame
		s.wheel()
	}
	if s.version < 5 && m.op == 4 {
		s.wheel()
	}
}

func (s *wlSeat) axisStep(kind uint32, v int) {
	s.axis.have120 = true
	if kind == 0 {
		s.axis.y120 += v
	} else {
		s.axis.x120 += v
	}
}

// wlNotch is how far the touchpad goes for a notch of a wheel
const wlNotch = 15

func (s *wlSeat) wheel() {
	a := s.axis
	s.axis = wlAxis{}
	if !a.have && !a.have120 {
		return
	}
	dx, dy := -a.x/wlNotch, -a.y/wlNotch
	if a.have120 {
		dx, dy = -float64(a.x120)/120, -float64(a.y120)/120
	}
	if dx == 0 && dy == 0 {
		return
	}
	switch t := s.over; {
	case t.popup != nil:
		if t.popup.onWheelFine != nil {
			t.popup.onWheelFine(dx, dy)
		} else {
			t.popup.mouseWheel(int(dx), int(dy))
		}
	case t.win != nil && !t.frame && !t.win.inputBlocked():
		if t.win.onWheelFine != nil {
			t.win.onWheelFine(dx, dy)
		} else if t.win.onMouseWheel != nil {
			t.win.onMouseWheel(int(dx), int(dy))
		}
	}
}

func wlFloor(v float64) int {
	n := int(v)
	if float64(n) > v {
		n--
	}
	return n
}

func (s *wlSeat) moved() {
	x, y := wlFloor(s.x), wlFloor(s.y)
	switch t := s.over; {
	case t.popup != nil:
		t.popup.mouseMove(x, y)
	case t.frame:
		t.win.platform.wl.frame.moved(x, y)
	case t.win != nil && !t.win.inputBlocked() && t.win.onMouseMove != nil:
		t.win.onMouseMove(x, y)
	}
}

func (s *wlSeat) button(b MouseButton, down bool) {
	x, y := wlFloor(s.x), wlFloor(s.y)
	t := s.over
	if p := t.popup; p != nil {
		if down {
			p.mouseButtonDown(b, x, y)
		} else {
			p.mouseButtonUp(b, x, y)
		}
		return
	}
	c := t.win
	if c == nil || c.platform.closed {
		return
	}
	if c.inputBlocked() {
		if down && b <= MouseButtonRight {
			if d := c.topDialog(); d != nil && d.onDeactivate != nil && d.onActivate != nil {
				d.onDeactivate() // its menus close, also where it keeps the focus
				d.onActivate()
			}
			if !t.frame {
				c.activateDialog()
			}
		}
		if !t.frame || b != MouseButtonLeft || c.platform.wl.frame.onButton(x, y) {
			return
		}
	}
	if t.frame {
		c.platform.wl.frame.button(b, down, x, y)
		return
	}
	if !down {
		if c.onMouseButtonUp != nil {
			c.onMouseButtonUp(b, x, y)
		}
		return
	}
	if c.onMouseButtonDown != nil {
		c.onMouseButtonDown(b, x, y)
	}
	if b <= MouseButtonRight && c.secondClick(b, x, y) && c.onMouseButtonDblClick != nil && !c.inputBlocked() && !c.platform.closed {
		c.onMouseButtonDblClick(b, x, y)
	}
}

// secondClick tells whether the press makes a double click
func (c *nativeWindow) secondClick(b MouseButton, x, y int) bool {
	dx, dy := x-c.lastMouseDownX, y-c.lastMouseDownY
	if b == c.lastMouseButton && time.Since(c.lastMouseDownTime) < 500*time.Millisecond && dx*dx+dy*dy < 25 {
		c.lastMouseDownTime = time.Time{} // the third is the first again
		return true
	}
	c.lastMouseDownX, c.lastMouseDownY, c.lastMouseButton, c.lastMouseDownTime = x, y, b, time.Now()
	return false
}

// wlCursorShapes are the cursors of cursor-shape-v1
var wlCursorShapes = map[MouseCursor]uint32{
	MouseCursorArrow: 1, MouseCursorPointer: 4, MouseCursorResizeHor: 26, MouseCursorResizeVer: 27,
	MouseCursorIBeam: 9, MouseCursorCross: 8, MouseCursorMove: 32,
}

// setCursor shows the cursor of what the pointer is over
func (s *wlSeat) setCursor() {
	shape := uint32(1)
	switch t := s.over; {
	case t.popup != nil:
		shape = wlCursorShapes[t.popup.cursor]
	case t.frame:
		shape = t.win.platform.wl.frame.cursor()
	case t.win != nil:
		shape = wlCursorShapes[t.win.currentCursor]
	}
	shape = max(shape, 1)
	switch {
	case s.overID == 0:
	case s.shapes != 0:
		s.d.req(s.shapes, 1, s.enterSerial, shape)
	case s.pointer != 0:
		s.drawn.show(s, shape, s.cursorScale())
	}
}

// cursorScale is the scale of a drawn cursor over what the pointer is over
func (s *wlSeat) cursorScale() int {
	scale := s.d.startScale()
	switch t := s.over; {
	case t.popup != nil:
		scale = t.popup.scale
	case t.win != nil && t.win.platform.wl != nil:
		scale = t.win.platform.wl.scale
	}
	return wlCursorScale(scale)
}

// keyWindow is the window with the keys
func (s *wlSeat) keyWindow() *nativeWindow {
	if t := s.d.surfaces[s.focus]; s.focus != 0 {
		return t.win
	}
	return nil
}

func (s *wlSeat) keyboardEvent(m *wlMsg) {
	switch m.op {
	case 0: // keymap
		fd := m.fd()
		if format, size := m.u32(), m.int(); format == 1 {
			s.keymap.load(fd, size)
		} else if fd >= 0 {
			unix.Close(fd)
		}
	case 1: // enter
		s.serial = m.u32()
		s.focus = m.u32()
		if c := s.keyWindow(); c != nil {
			c.wlFocus(true)
		}
	case 2: // leave
		m.u32()
		c := s.d.surfaces[m.u32()].win
		s.focus, s.repeatAt = 0, time.Time{}
		if c != nil {
			c.wlFocus(false)
		}
	case 3: // key
		serial := m.u32()
		at, code, down := m.u32(), m.u32()+8, m.u32() == 1
		if down {
			s.serial = serial
		}
		if s.repKey == code && !down {
			s.repeatAt = time.Time{}
		}
		if down && s.rate > 0 && s.keymap.repeats(code) {
			s.repKey, s.repeatAt = code, time.Now().Add(time.Duration(s.delay)*time.Millisecond)
		}
		s.key(code, down, at)
	case 4: // modifiers
		m.u32()
		s.keymap.update(m.u32(), m.u32(), m.u32(), m.u32())
	case 5:
		s.rate, s.delay = m.int(), m.int()
	}
}

// repeat presses the key held again, if it is time
func (s *wlSeat) repeat() {
	if s.repeatAt.IsZero() || time.Now().Before(s.repeatAt) {
		return
	}
	step := time.Second / time.Duration(max(s.rate, 1))
	s.repeatAt = s.repeatAt.Add(step)
	if now := time.Now(); s.repeatAt.Before(now) { // the program was busy: not all at once
		s.repeatAt = now.Add(step)
	}
	s.key(s.repKey, true, 0)
}

func (s *wlSeat) key(code uint32, down bool, at uint32) {
	c := s.keyWindow()
	if c == nil || c.platform.closed || c.inputBlocked() {
		return
	}
	state := s.keymap.mods()
	if c.imeKeyOf(s.keymap.sym(code), code, state, !down, at) || c.platform.closed {
		return
	}
	c.wlKey(code, state, down)
}

// wlKey presses or releases a key in the window
func (c *nativeWindow) wlKey(code, state uint32, down bool) {
	key := ConvertLinuxKeyToXgKey(int(code))
	if !down {
		if c.onKeyUp != nil {
			c.onKeyUp(key, keyModifiersOf(key, state, false))
		}
		return
	}
	text, composed, taken := wl.seat.keymap.press(code)
	if taken {
		return
	}
	if !composed && c.onKeyDown != nil && c.onKeyDown(key, keyModifiersOf(key, state, true)) {
		return
	}
	c.wlType(text)
}

// wlType types the text
func (c *nativeWindow) wlType(text string) {
	for _, r := range strings.ToValidUTF8(text, "") {
		if r > 0 && r != 127 && c.onChar != nil && !c.platform.closed {
			c.onChar(r)
		}
	}
}

// wlFocus: the window got the keyboard or lost it
func (c *nativeWindow) wlFocus(on bool) {
	p := &c.platform
	if p.closed {
		return
	}
	defer c.setInputFocus(on) // the input method and the readers are told
	if p.wl.frame != nil {
		p.wl.frame.redraw()
	}
	if c.inputBlocked() && c.topDialog() != nil {
		p.focused = false
		p.focusWhileBlocked = on
		if on {
			c.activateDialog()
		}
		return
	}
	p.focused, p.focusWhileBlocked = on, false
	if f := c.onActivate; on && f != nil {
		f()
	}
	if f := c.onDeactivate; !on && f != nil {
		f()
	}
}
