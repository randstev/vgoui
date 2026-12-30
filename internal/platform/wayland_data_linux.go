package platform

import (
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"time"

	"golang.org/x/sys/unix"
)

// The clipboard and dragging of files with Wayland: both are offers of
// data in some formats, which go through a pipe when somebody takes them.

const wlDataTime = 3 * time.Second // the other program has to send it

// wlMaxData is the most taken from another program
const wlMaxData = 1 << 28

var wlTextTypes = []string{"text/plain;charset=utf-8", "text/plain;charset=UTF-8", "UTF8_STRING", "text/plain", "STRING", "TEXT"}

const wlURIs = "text/uri-list"

type wlData struct {
	d               *wlDisplay
	manager, device uint32

	offers    map[uint32][]string // the formats of each
	action    uint32              // what is to be done with what is dragged
	selection uint32              // the offer on the clipboard, 0 none
	own       *wlSource           // the clipboard is ours

	// files dragged over a window
	drag       uint32
	dragSerial uint32
	dragWin    *nativeWindow
	dragX      int
	dragY      int

	out *wlSource // dragged out of a window
}

// wlSource is data offered to the others
type wlSource struct {
	id     uint32
	items  map[string][]byte
	ended  bool
	gone   bool // destroyed: an event may be on its way still
	effect DragEffect
	taken  bool
}

func (x *wlData) open(d *wlDisplay, manager uint32) {
	x.d, x.manager = d, manager
	x.offers = map[uint32][]string{}
	x.device = d.new(x.event)
	d.req(manager, 1, x.device, d.seat.id)
}

func (x *wlData) event(m *wlMsg) {
	d := x.d
	switch m.op {
	case 0: // data_offer
		id := m.u32()
		x.offers[id] = nil
		d.handlers[id] = func(m *wlMsg) {
			if _, ok := x.offers[id]; !ok {
				return
			}
			switch m.op {
			case 0:
				x.offers[id] = append(x.offers[id], m.str())
			case 2:
				x.action = m.u32()
			}
		}
	case 5: // selection
		old := x.selection
		x.selection = m.u32()
		if old != x.selection {
			x.forget(old)
		}
	case 1: // enter
		x.dragSerial = m.u32()
		surface := m.u32()
		x.dragX, x.dragY = wlFloor(m.fixed()), wlFloor(m.fixed())
		x.drag = m.u32()
		t := d.surfaces[surface]
		x.dragWin, x.action = nil, 0
		if x.drag == 0 {
			return
		}
		if c := t.win; c != nil && !t.frame && c.onFilesDropped != nil && !c.inputBlocked() &&
			slices.Contains(x.offers[x.drag], wlURIs) {
			x.dragWin = c
			d.req(x.drag, 0, x.dragSerial, wlURIs)
			d.req(x.drag, 4, 1, 1) // to copy
		} else {
			d.req(x.drag, 0, x.dragSerial, 0)
		}
	case 2: // leave
		x.forget(x.drag)
		x.drag, x.dragWin = 0, nil
	case 3: // motion
		m.u32()
		x.dragX, x.dragY = wlFloor(m.fixed()), wlFloor(m.fixed())
	case 4: // drop
		id, c := x.drag, x.dragWin
		x.drag, x.dragWin = 0, nil
		if id == 0 {
			return
		}
		if c == nil || c.platform.closed {
			x.forget(id)
			return
		}
		px, py := x.dragX, x.dragY
		if x.out != nil { // our own files, over our own window
			data := x.out.items[wlURIs]
			if x.action != 0 {
				d.req(id, 3) // finish: an error where nothing is to be done
			}
			x.forget(id)
			if files := parseURIList(string(data)); len(files) > 0 {
				Post(func() { c.dropped(files, px, py) })
			}
			return
		}
		// the other program may take its time: the windows live meanwhile
		r, action := x.receive(id, wlURIs), x.action
		go func() {
			data, err := wlReadPipe(r)
			Post(func() {
				if err == nil && action != 0 {
					d.req(id, 3)
				}
				x.forget(id)
				if files := parseURIList(string(data)); len(files) > 0 {
					c.dropped(files, px, py)
				}
			})
		}()
	}
}

func (c *nativeWindow) dropped(files []string, x, y int) {
	if c.onFilesDropped != nil && !c.platform.closed && !c.inputBlocked() {
		c.onFilesDropped(files, x, y)
	}
}

// forget ends an offer
func (x *wlData) forget(id uint32) {
	if _, ok := x.offers[id]; ok && id != 0 {
		delete(x.offers, id)
		delete(x.d.handlers, id)
		x.d.req(id, 2)
	}
}

// receive asks for the data of an offer; it comes through the pipe
func (x *wlData) receive(id uint32, mime string) *os.File {
	var p [2]int
	if unix.Pipe2(p[:], unix.O_CLOEXEC|unix.O_NONBLOCK) != nil {
		return nil
	}
	// the other program writes into an ordinary pipe
	unix.SetNonblock(p[1], false)
	x.d.req(id, 1, mime, wlFd(p[1]))
	x.d.flush()
	return os.NewFile(uintptr(p[0]), "pipe")
}

var errWlData = errors.New("wayland: the data did not come")

func wlReadPipe(r *os.File) ([]byte, error) {
	if r == nil {
		return nil, errWlData
	}
	defer r.Close()
	r.SetReadDeadline(time.Now().Add(wlDataTime))
	data, err := io.ReadAll(io.LimitReader(r, wlMaxData))
	if err != nil {
		return nil, errWlData
	}
	return data, nil
}

// drop ends a source, once
func (x *wlData) drop(s *wlSource) {
	s.ended = true
	if x.own == s {
		x.own = nil
	}
	if !s.gone {
		s.gone = true
		x.d.req(s.id, 1)
	}
}

// source offers the data
func (x *wlData) source(items map[string][]byte) *wlSource {
	s := &wlSource{items: items}
	d := x.d
	s.id = d.new(func(m *wlMsg) {
		switch m.op {
		case 1: // send
			fd := m.fd()
			mime := m.str()
			if fd < 0 {
				return
			}
			data := s.items[mime]
			go func() {
				f := os.NewFile(uintptr(fd), "pipe")
				f.Write(data)
				f.Close()
			}()
		case 2: // cancelled
			x.drop(s)
		case 4: // dnd_finished
			s.taken = true
			x.drop(s)
		case 5: // action
			switch m.u32() {
			case 1:
				s.effect = DragEffectCopy
			case 2:
				s.effect = DragEffectMove
			default:
				s.effect = DragEffectNone
			}
		}
	})
	d.req(x.manager, 0, s.id)
	for mime := range items {
		d.req(s.id, 0, mime)
	}
	return s
}

// --- the clipboard ------------------------------------------------------------

var errWlClipboard = errors.New("clipboard: the compositor has none")

func (x *wlData) set(items []ClipboardItem) error {
	if x.device == 0 {
		return errWlClipboard
	}
	all := map[string][]byte{}
	for _, it := range items {
		data := bytes.Clone(it.Data)
		if isTextMIME(it.MIME) {
			for _, t := range wlTextTypes {
				all[t] = data
			}
		} else {
			all[it.MIME] = data
		}
	}
	old := x.own
	x.own = x.source(all)
	x.d.req(x.device, 1, x.own.id, x.d.seat.serial)
	if old != nil {
		x.drop(old)
	}
	x.d.flush()
	return nil
}

func (x *wlData) get(mime string) ([]byte, bool, error) {
	names := []string{mime}
	if isTextMIME(mime) {
		names = wlTextTypes
	}
	if x.own != nil {
		data, ok := x.own.items[names[0]]
		return bytes.Clone(data), ok, nil
	}
	if x.selection == 0 {
		return nil, false, nil
	}
	for _, name := range names {
		if slices.Contains(x.offers[x.selection], name) {
			data, err := wlReadPipe(x.receive(x.selection, name))
			return data, err == nil, err
		}
	}
	return nil, false, nil
}

func (x *wlData) formats() []string {
	var all []string
	add := func(name string) {
		if isTextMIME(name) || slices.Contains(wlTextTypes, name) {
			name = MIMEText
		}
		if !slices.Contains(all, name) {
			all = append(all, name)
		}
	}
	if x.own != nil {
		for name := range x.own.items {
			add(name)
		}
	} else {
		for _, name := range x.offers[x.selection] {
			add(name)
		}
	}
	return all
}

// --- dragging out -------------------------------------------------------------

// dragOut drags files out of the window, until they are dropped
func (x *wlData) dragOut(c *nativeWindow, files []string) (effect DragEffect, dropped, started bool) {
	w := c.platform.wl
	list := fileURIList(files)
	if x.device == 0 || x.out != nil || x.d.seat.held == 0 || w.surf.id == 0 || len(list) == 0 {
		return DragEffectNone, false, false
	}
	s := x.source(map[string][]byte{wlURIs: list})
	x.d.req(s.id, 2, 3) // to copy or to move
	x.out = s
	x.d.req(x.device, 0, s.id, w.surf.id, 0, x.d.seat.serial)
	runLoopUntil(func() bool { return s.ended || c.platform.closed })
	x.out = nil
	x.drop(s)
	x.d.seat.held = 0
	return s.effect, s.taken, true
}
