package platform

import (
	"os"
	"time"
)

// The input methods with Wayland: the compositor stands between them and
// the programs (text-input-v3). For the rest it is a server of input methods
// as those of ime_dbus_linux.go, but the keys do not come here at all while
// it composes. VGOUI_IM=ibus or fcitx goes round it, over D-Bus.

type wlTextInput struct {
	d      *wlDisplay
	id     uint32
	server *imeServer
	on     bool

	// until the event done
	preedit string
	caret   int
	commit  string
}

func (x *wlTextInput) open(d *wlDisplay, manager uint32) {
	x.d = d
	if len(imeKinds(os.Getenv)) == 0 || os.Getenv("VGOUI_IM") != "" {
		return
	}
	x.id = d.new(x.event)
	d.req(manager, 1, x.id, d.seat.id)
	x.server = &imeServer{
		wayland: true,
		alive:   func() bool { return true },
		close:   func() {},
		call:    x.call,
	}
	ime.server = x.server
}

// call does what is asked of a server of input methods
func (x *wlTextInput) call(_ time.Duration, method string, args ...any) (bool, error) {
	d := x.d
	switch method {
	case "FocusIn", "Reset":
		x.on = true
		d.req(x.id, 1)       // enable
		d.req(x.id, 5, 0, 0) // an ordinary text
		d.req(x.id, 7)
	case "FocusOut":
		x.on = false
		d.req(x.id, 2)
		d.req(x.id, 7)
	case "SetCursorLocation":
		if len(args) == 4 {
			d.req(x.id, 6, int(args[0].(int32)), int(args[1].(int32)), int(args[2].(int32)), int(args[3].(int32)))
			d.req(x.id, 7)
		}
	}
	return false, nil
}

func (x *wlTextInput) event(m *wlMsg) {
	switch m.op {
	case 0: // enter: the surface has the keys; enable after it
		if x.on {
			x.call(0, "FocusIn")
		}
	case 2:
		x.preedit = m.str()
		x.caret = m.int()
	case 3:
		x.commit = m.str()
	case 5: // done
		preedit, caret, commit := x.preedit, x.caret, x.commit
		x.preedit, x.caret, x.commit = "", 0, ""
		if caret < 0 || caret > len(preedit) {
			caret = len(preedit)
		}
		ime.keep, ime.hidden = true, false
		if commit != "" {
			imeShow("", 0)
			imeType(commit)
		}
		if preedit != ime.preedit || preedit != "" {
			imeShow(preedit, caret)
		}
	}
}
