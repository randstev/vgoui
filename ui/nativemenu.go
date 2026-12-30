package ui

import (
	"runtime"
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

// The menu bar of a Mac is the system's, at the top of the screen. MenuBar
// records its menus there as it does in the window: every run of view
// records all of them, the items, their checks, which are enabled; what the
// system shows is made of the last run. A pick comes back as a pass in
// which the item's MenuItem is true.

// MenuPlace is where MenuBar puts the menus
type MenuPlace uint8

const (
	MenuAuto     MenuPlace = iota // in the system's bar on a Mac, else in the window
	MenuInWindow                  // in the window everywhere
)

// setNativeBar puts the menus in the system's bar; the tests look at them
var setNativeBar = platform.SetNativeMenuBar

// nativeMenus makes the tests use the system's bar without a system
var nativeMenus bool

func (c *Ctx) useNativeBar() bool {
	if c.opts.Menus == MenuInWindow {
		return false
	}
	return nativeMenus || runtime.GOOS == "darwin" && !platform.IsHeadless()
}

// nativeBar records the menus of the bar off the window, for the system's
func (c *Ctx) nativeBar(f func()) {
	t := c.rec
	bar := int32(len(t.nodes))
	id := hashString(c.idStack[len(c.idStack)-1], "#nativebar")
	t.nodes = append(t.nodes, node{kind: kMenuBar, id: id, scope: id, parent: -1, first: -1, last: -1, next: -1, weight: -1, pad: -1, gap: -1, mnem: -1})
	t.byID[id] = bar
	saved := c.cur
	c.cur = bar
	lvl, inBar := c.menu.level, c.menu.inBar
	c.menu.level, c.menu.inBar, c.menu.native = -1, true, true
	f()
	c.menu.level, c.menu.inBar, c.menu.native = lvl, inBar, false
	c.cur = saved
	c.syncNativeBar(t, bar)
}

// syncNativeBar gives the system the menus recorded
func (c *Ctx) syncNativeBar(t *tree, bar int32) {
	if c.nativeItems == nil {
		c.nativeItems = map[uint64][]platform.NativeMenuItem{}
	}
	clear(c.nativeItems)
	h := hasher(fnvOffset)
	var menus []*platform.NativeMenu
	for ch := t.nodes[bar].first; ch >= 0; ch = t.nodes[ch].next {
		n := &t.nodes[ch]
		if n.kind != kMenuTitle {
			continue
		}
		id := n.id
		if list := childOf(t, ch, kMenu); list >= 0 {
			c.nativeItems[id] = c.nativeItemsOf(t, list)
		}
		disabled := n.flags&fDisabled != 0
		h.str(n.text)
		h.put(uint64(b2i(disabled)))
		menus = append(menus, &platform.NativeMenu{Title: n.text, Items: func() []platform.NativeMenuItem {
			if disabled {
				return nil
			}
			return c.nativeItems[id]
		}})
	}
	c.nativeOn, c.nativeRec = true, true
	if uint64(h) != c.nativeSig || nativeOwner != c {
		if setNativeBar("", menus) {
			c.nativeSig, nativeOwner = uint64(h), c
		}
	}
}

// nativeOwner is the window whose menus the bar shows
var nativeOwner *Ctx

// dropNativeBar leaves the application's menu alone in the bar, if it
// shows the window's menus
func (c *Ctx) dropNativeBar() {
	if nativeOwner == c {
		setNativeBar("", nil)
		nativeOwner, c.nativeSig = nil, 0
	}
}

func childOf(t *tree, i int32, k kind) int32 {
	for ch := t.nodes[i].first; ch >= 0; ch = t.nodes[ch].next {
		if t.nodes[ch].kind == k {
			return ch
		}
	}
	return -1
}

func (c *Ctx) nativeItemsOf(t *tree, list int32) []platform.NativeMenuItem {
	var out []platform.NativeMenuItem
	blocked := c.modal != 0 // nothing behind a dialog
	for ch := t.nodes[list].first; ch >= 0; ch = t.nodes[ch].next {
		n := &t.nodes[ch]
		switch n.kind {
		case kMenuSep:
			if len(out) > 0 && !out[len(out)-1].Separator {
				out = append(out, platform.NativeMenuItem{Separator: true})
			}
		case kMenuItem:
			it := platform.NativeMenuItem{Title: n.text, Disabled: n.flags&fDisabled != 0 || blocked, Checked: n.check && n.val == 1}
			it.KeyEquivalent, it.Shift, it.Ctrl, it.Alt, it.Cmd = macKeyEquivalent(n.short)
			id := n.id
			if n.sub {
				sub := childOf(t, ch, kMenu)
				if sub >= 0 {
					c.nativeItems[id] = c.nativeItemsOf(t, sub)
				}
				it.Submenu = &platform.NativeMenu{Title: n.text, Items: func() []platform.NativeMenuItem { return c.nativeItems[id] }}
			} else {
				it.OnClick = func() { c.nativePick(id) }
			}
			out = append(out, it)
		}
	}
	if len(out) > 0 && out[len(out)-1].Separator {
		out = out[:len(out)-1]
	}
	return out
}

// nativePick is a pick of an item of the system's bar
func (c *Ctx) nativePick(id uint64) {
	platform.Post(func() {
		if c.closed {
			return
		}
		c.menu.pick = id
		c.ev = event{}
		c.pass()
	})
}

// macKeyEquivalent is a shortcut as a Mac's menu takes it: the key and
// the modifiers. Keys with no Cmd or Ctrl are shown only by the program's
// own menus: in the bar they would be taken from the text boxes.
func macKeyEquivalent(s string) (key string, shift, ctrl, alt, cmd bool) {
	if s == "" {
		return
	}
	parts := strings.Split(s, "+")
	last := parts[len(parts)-1]
	if last == "" && len(parts) > 1 { // "Cmd++"
		last, parts = "+", parts[:len(parts)-1]
	}
	for _, m := range parts[:len(parts)-1] {
		switch strings.ToLower(m) {
		case "cmd", "command", "⌘":
			cmd = true
		case "ctrl", "control":
			ctrl = true
		case "shift":
			shift = true
		case "alt", "option", "opt":
			alt = true
		}
	}
	named := map[string]rune{"up": 0xF700, "down": 0xF701, "left": 0xF702, "right": 0xF703, "del": 0xF728, "delete": 0xF728,
		"ins": 0xF727, "insert": 0xF727, "home": 0xF729, "end": 0xF72B, "pgup": 0xF72C, "pageup": 0xF72C, "pgdn": 0xF72D,
		"pagedown": 0xF72D, "enter": '\r', "return": '\r', "esc": 0x1B, "escape": 0x1B, "tab": '\t', "space": ' ',
		"backspace": 0x08, "plus": '+', "minus": '-'}
	l := strings.ToLower(last)
	fkey := false
	switch {
	case len([]rune(last)) == 1:
		key = strings.ToLower(last)
	case named[l] != 0:
		key = string(named[l])
	case len(l) >= 2 && l[0] == 'f' && l[1] >= '1' && l[1] <= '9':
		n := 0
		for _, d := range l[1:] {
			n = n*10 + int(d-'0')
		}
		if n >= 1 && n <= 24 {
			key, fkey = string(rune(0xF704+n-1)), true
		}
	}
	if !cmd && !ctrl && !fkey {
		return "", false, false, false, false
	}
	return key, shift, ctrl, alt, cmd
}
