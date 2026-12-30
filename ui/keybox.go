package ui

import (
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

// KeyBox is a field that takes a shortcut: while it has the focus, the next
// key pressed with its modifiers becomes *key and *mods (Backspace or
// Delete alone clears them; Tab, Escape and Enter alone go on as ever). It
// shows them as ShortcutText does; with none, its Placeholder. True when
// they changed. It takes the keys before what is recorded after it.
//
//	u.Placeholder("Press the keys").KeyBox("find-key", &a.findKey, &a.findMods)
func (c *Ctx) KeyBox(id string, key *Key, mods *Mods) bool {
	i := c.add(kTextBox, id, fHover|fFocus)
	nid := c.rec.nodes[i].id
	changed := false
	if c.clicked == nid || c.active == nid && c.ev.kind == evDown {
		c.setFocus(nid)
	}
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used {
		k, m := c.ev.key, c.ev.mods
		plain := !m.Ctrl && !m.Alt && !m.Cmd && !m.Shift
		switch {
		case k == platform.KeyShift || k == platform.KeyCtrl || k == platform.KeyAlt || k == platform.KeyWin || k == platform.KeyCommand || k == platform.KeyFunction:
		case plain && (k == platform.KeyTab || k == platform.KeyEsc || k == platform.KeyEnter):
		case plain && (k == platform.KeyBackspace || k == platform.KeyDelete):
			changed = *key != 0 || *mods != (Mods{})
			*key, *mods = 0, Mods{}
			c.ev.used = true
		default:
			changed = *key != k || *mods != m
			*key, *mods = k, m
			c.ev.used = true
		}
	}
	n := &c.rec.nodes[i]
	n.text = ""
	if *key != 0 {
		n.text = ShortcutText(*key, *mods)
	}
	n.sel0, n.sel1 = len(n.text), len(n.text)
	if p := c.prev(nid); p != nil { // right to left on the right
		f := c.fontOf(n)
		n.val = c.rtlScroll(0, c.measure(n.text, f), float64(c.textInner(p.r, f).Dx()))
	}
	if changed {
		c.changed = true
	}
	return changed
}

// ShortcutText is a key with its modifiers as menus show it: "Ctrl+Shift+K"
func ShortcutText(k Key, m Mods) string {
	var b strings.Builder
	for _, p := range []struct {
		on   bool
		name string
	}{{m.Ctrl, "Ctrl"}, {m.Alt, "Alt"}, {m.Shift, "Shift"}, {m.Cmd, "Cmd"}} {
		if p.on {
			b.WriteString(p.name + "+")
		}
	}
	name := platform.Key(k).String()
	switch k {
	case platform.KeyArrowUp:
		name = "Up"
	case platform.KeyArrowDown:
		name = "Down"
	case platform.KeyArrowLeft:
		name = "Left"
	case platform.KeyArrowRight:
		name = "Right"
	case platform.KeyEsc:
		name = "Esc"
	}
	b.WriteString(name)
	return b.String()
}
