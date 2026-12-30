package platform

import (
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// The keyboard of Wayland: the compositor sends the layout as a text and
// the numbers of the keys; libxkbcommon turns them into characters.

var xkb struct {
	tried, ok bool
	ctx       unsafe.Pointer

	contextNew     func(flags uint32) unsafe.Pointer
	keymapNew      func(ctx unsafe.Pointer, text *byte, format, flags uint32) unsafe.Pointer
	keymapUnref    func(keymap unsafe.Pointer)
	keyRepeats     func(keymap unsafe.Pointer, key uint32) int32
	stateNew       func(keymap unsafe.Pointer) unsafe.Pointer
	stateUnref     func(state unsafe.Pointer)
	stateUpdate    func(state unsafe.Pointer, depressed, latched, locked, group0, group1, group uint32) uint32
	stateMods      func(state unsafe.Pointer, components uint32) uint32
	keySym         func(state unsafe.Pointer, key uint32) uint32
	keyText        func(state unsafe.Pointer, key uint32, buf *byte, size uintptr) int32
	composeTable   func(ctx unsafe.Pointer, locale string, flags uint32) unsafe.Pointer
	composeNew     func(table unsafe.Pointer, flags uint32) unsafe.Pointer
	composeFeed    func(state unsafe.Pointer, sym uint32) uint32
	composeStatus  func(state unsafe.Pointer) uint32
	composeText    func(state unsafe.Pointer, buf *byte, size uintptr) int32
	composeReset   func(state unsafe.Pointer)
	composeSymbols unsafe.Pointer
}

func loadXkb() bool {
	if xkb.tried {
		return xkb.ok
	}
	xkb.tried = true
	h, err := dlopenFirst("libxkbcommon.so.0", "libxkbcommon.so")
	if err != nil {
		return false
	}
	for _, f := range []struct {
		ptr  any
		name string
	}{
		{&xkb.contextNew, "xkb_context_new"},
		{&xkb.keymapNew, "xkb_keymap_new_from_string"},
		{&xkb.keymapUnref, "xkb_keymap_unref"},
		{&xkb.keyRepeats, "xkb_keymap_key_repeats"},
		{&xkb.stateNew, "xkb_state_new"},
		{&xkb.stateUnref, "xkb_state_unref"},
		{&xkb.stateUpdate, "xkb_state_update_mask"},
		{&xkb.stateMods, "xkb_state_serialize_mods"},
		{&xkb.keySym, "xkb_state_key_get_one_sym"},
		{&xkb.keyText, "xkb_state_key_get_utf8"},
		{&xkb.composeTable, "xkb_compose_table_new_from_locale"},
		{&xkb.composeNew, "xkb_compose_state_new"},
		{&xkb.composeFeed, "xkb_compose_state_feed"},
		{&xkb.composeStatus, "xkb_compose_state_get_status"},
		{&xkb.composeText, "xkb_compose_state_get_utf8"},
		{&xkb.composeReset, "xkb_compose_state_reset"},
	} {
		sym, err := purego.Dlsym(h, f.name)
		if err != nil {
			return false
		}
		purego.RegisterFunc(f.ptr, sym)
	}
	xkb.ctx = xkb.contextNew(0)
	xkb.ok = xkb.ctx != nil
	if xkb.ok {
		if t := xkb.composeTable(xkb.ctx, xkbLocale(), 0); t != nil {
			xkb.composeSymbols = xkb.composeNew(t, 0)
		}
	}
	return xkb.ok
}

// xkbLocale is the locale whose dead keys there are
func xkbLocale() string {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return "C"
}

// wlKeymap is the layout of a keyboard and what is held on it
type wlKeymap struct {
	keymap, state unsafe.Pointer
}

// load takes the layout from the file of the compositor
func (k *wlKeymap) load(fd, size int) {
	if fd < 0 {
		return
	}
	defer unix.Close(fd)
	if size <= 0 || size > 16<<20 {
		return
	}
	data, err := unix.Mmap(fd, 0, size, unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return
	}
	defer unix.Munmap(data)
	text := append(append([]byte(nil), data...), 0)
	keymap := xkb.keymapNew(xkb.ctx, &text[0], 1, 0)
	if keymap == nil {
		return
	}
	state := xkb.stateNew(keymap)
	if state == nil {
		xkb.keymapUnref(keymap)
		return
	}
	if k.keymap != nil {
		xkb.stateUnref(k.state)
		xkb.keymapUnref(k.keymap)
	}
	k.keymap, k.state = keymap, state
}

func (k *wlKeymap) update(depressed, latched, locked, group uint32) {
	if k.state != nil {
		xkb.stateUpdate(k.state, depressed, latched, locked, 0, 0, group)
	}
}

// mods are the modifiers in effect, the bits as of X11
func (k *wlKeymap) mods() uint32 {
	if k.state == nil {
		return 0
	}
	return xkb.stateMods(k.state, 1<<3)
}

func (k *wlKeymap) sym(key uint32) uint32 {
	if k.state == nil {
		return 0
	}
	return xkb.keySym(k.state, key)
}

func (k *wlKeymap) repeats(key uint32) bool {
	return k.keymap != nil && xkb.keyRepeats(k.keymap, key) != 0
}

// press is what a key types. composed: it ended a composition (a dead key
// and a letter); taken: it is a part of one.
func (k *wlKeymap) press(key uint32) (text string, composed, taken bool) {
	if k.state == nil {
		return "", false, false
	}
	var buf [64]byte
	if c := xkb.composeSymbols; c != nil && xkb.composeFeed(c, k.sym(key)) != 0 {
		switch xkb.composeStatus(c) {
		case 1: // going on
			return "", false, true
		case 2: // done
			n := xkb.composeText(c, &buf[0], uintptr(len(buf)))
			xkb.composeReset(c)
			return string(buf[:min(max(n, 0), int32(len(buf)-1))]), true, false
		case 3: // it came to nothing
			xkb.composeReset(c)
			return "", false, true
		}
	}
	n := xkb.keyText(k.state, key, &buf[0], uintptr(len(buf)))
	return string(buf[:min(max(n, 0), int32(len(buf)-1))]), false, false
}
