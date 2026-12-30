package ui

import (
	"errors"
	"runtime"
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

// More keys for Shortcut and Chord, by their place on a US keyboard
const (
	KeySemicolon  Key = platform.KeySemicolon
	KeyApostrophe Key = platform.KeyApostrophe
	KeyComma      Key = platform.KeyComma
	KeyPeriod     Key = platform.KeyDot
	KeySlash      Key = platform.KeySlash
)

// Chord is a key with its modifiers: a shortcut the user sets in a
// KeyCapture and the program checks with Pressed. Ctrl stands for Cmd on a
// Mac, as in Shortcut. It is saved as text: "Ctrl+Shift+P".
type Chord struct {
	Key  Key
	Mods Mods
}

// IsZero tells whether the chord is none
func (k Chord) IsZero() bool { return k.Key == 0 }

// chordKeys are the names of the keys in a Chord's text; the letters and
// the digits are themselves
var chordKeys = map[Key]string{
	KeyEsc: "Esc", KeyEnter: "Enter", KeyTab: "Tab", KeySpace: "Space", KeyBackspace: "Backspace",
	KeyDelete: "Delete", KeyInsert: "Insert", KeyHome: "Home", KeyEnd: "End", KeyPageUp: "PageUp",
	KeyPageDown: "PageDown", KeyLeft: "Left", KeyRight: "Right", KeyUp: "Up", KeyDown: "Down",
	KeyF1: "F1", KeyF2: "F2", KeyF3: "F3", KeyF4: "F4", KeyF5: "F5", KeyF6: "F6", KeyF7: "F7", KeyF8: "F8",
	KeyF9: "F9", KeyF10: "F10", KeyF11: "F11", KeyF12: "F12",
	KeyMinus: "-", KeyEqual: "=", KeyLeftBracket: "[", KeyRightBracket: "]", KeyBackslash: "\\", KeyGrave: "`",
	KeySemicolon: ";", KeyApostrophe: "'", KeyComma: ",", KeyPeriod: ".", KeySlash: "/",
}

// chordAlias are other names ParseChord takes
var chordAlias = map[string]Key{
	"escape": KeyEsc, "return": KeyEnter, "del": KeyDelete, "ins": KeyInsert, "pgup": KeyPageUp, "pgdn": KeyPageDown,
	"pagedn": KeyPageDown, "arrowup": KeyUp, "arrowdown": KeyDown, "arrowleft": KeyLeft, "arrowright": KeyRight,
	"minus": KeyMinus, "plus": KeyEqual, "equal": KeyEqual, "comma": KeyComma, "period": KeyPeriod, "dot": KeyPeriod,
	"slash": KeySlash, "backslash": KeyBackslash, "grave": KeyGrave, "backquote": KeyGrave, "semicolon": KeySemicolon,
}

func keyText(k Key) string {
	switch {
	case k >= KeyA && k <= KeyZ, k >= Key0 && k <= Key9:
		return string(rune(k))
	}
	if s, ok := chordKeys[k]; ok {
		return s
	}
	return ""
}

// modsText is the modifiers as a chord's text writes them, with a "+"
// after each
func modsText(m Mods) string {
	s := ""
	if m.Ctrl {
		s += "Ctrl+"
	}
	if m.Alt {
		s += "Alt+"
	}
	if m.Shift {
		s += "Shift+"
	}
	if m.Cmd {
		s += "Cmd+"
	}
	return s
}

// String is the chord as it is saved and given to MenuItem: "Ctrl+Shift+P",
// "" for none
func (k Chord) String() string {
	if k.Key == 0 {
		return ""
	}
	name := keyText(k.Key)
	if name == "" {
		name = platform.Key(k.Key).String()
	}
	return modsText(k.Mods) + name
}

// Shown is the chord as the user's system writes it: Cmd for Ctrl on a Mac
func (k Chord) Shown() string { return shownShortcut(k.String()) }

// ParseChord reads a chord's text: "Ctrl+Shift+P", "Alt+F4", "Ctrl+,";
// "Cmd+" is read as Ctrl, the primary modifier. "" is no chord.
func ParseChord(s string) (Chord, error) {
	var k Chord
	s = strings.TrimSpace(s)
	if s == "" {
		return k, nil
	}
	parts := strings.Split(s, "+")
	last := parts[len(parts)-1]
	if last == "" && len(parts) > 1 { // "Ctrl++"
		last, parts = "=", parts[:len(parts)-1]
		if len(parts) > 0 && parts[len(parts)-1] == "" {
			parts = parts[:len(parts)-1]
		}
	}
	for _, m := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "ctrl", "control", "cmd", "command", "mod":
			k.Mods.Ctrl = true
		case "shift":
			k.Mods.Shift = true
		case "alt", "option", "opt":
			k.Mods.Alt = true
		case "meta", "win", "super":
			k.Mods.Cmd = true
		default:
			return Chord{}, errors.New("ui: no modifier " + m + " in " + s)
		}
	}
	last = strings.TrimSpace(last)
	if len(last) == 1 {
		r := last[0]
		switch {
		case r >= 'a' && r <= 'z':
			k.Key = Key(r - 'a' + 'A')
			return k, nil
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			k.Key = Key(r)
			return k, nil
		}
	}
	for key, name := range chordKeys {
		if strings.EqualFold(name, last) {
			k.Key = key
			return k, nil
		}
	}
	if key, ok := chordAlias[strings.ToLower(last)]; ok {
		k.Key = key
		return k, nil
	}
	return Chord{}, errors.New("ui: no key " + last + " in " + s)
}

// MarshalText writes the chord as String does, for JSON
func (k Chord) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// UnmarshalText reads the chord as ParseChord does, for JSON
func (k *Chord) UnmarshalText(b []byte) error {
	c, err := ParseChord(string(b))
	if err == nil {
		*k = c
	}
	return err
}

// Pressed is Shortcut of the chord: true once when it was pressed; never
// for no chord
func (c *Ctx) Pressed(k Chord) bool {
	return k.Key != 0 && c.Shortcut(k.Key, k.Mods)
}

// captureState marks a KeyCapture in the states: while it has the focus
// the keys are its own
type captureState struct{}

// capturing tells whether the widget with the focus is a KeyCapture: no
// Shortcut takes the keys from it
func (c *Ctx) capturing() bool {
	if c.focus == 0 {
		return false
	}
	e, ok := c.states[c.focus]
	if !ok {
		return false
	}
	_, ok = e.v.(*captureState)
	return ok
}

// modifierKey tells whether k is a modifier pressed alone
func modifierKey(k Key) bool {
	switch k {
	case platform.KeyShift, platform.KeyCtrl, platform.KeyAlt, platform.KeyWin, platform.KeyCommand,
		platform.KeyFunction, platform.KeyCapsLock:
		return true
	}
	return false
}

// KeyCapture is a field that records a shortcut: the user clicks it (or
// tabs to it) and presses the keys, which go to *k and not to the program's
// shortcuts; true when *k changed. Esc leaves it as it was, Backspace
// clears it, Tab goes on. Placeholder is what it shows for no chord.
func (c *Ctx) KeyCapture(id string, k *Chord) bool {
	if c.nx.fixW == 0 {
		c.nx.fixW = 150
	}
	hint := c.nx.hint
	i := c.add(kButton, id, fHover|fFocus)
	nid := c.rec.nodes[i].id
	state[captureState](c, nid)
	changed := false
	focused := c.focus == nid
	if focused && c.keysAllowed() {
		switch c.ev.kind {
		case evKey:
			m := c.ev.mods
			key := c.ev.key
			switch {
			case c.ev.used, modifierKey(key):
			case key == KeyEsc && m == (Mods{}):
				c.setFocus(0)
				focused = false
				c.ev.used = true
			case (key == KeyBackspace || key == KeyDelete) && m == (Mods{}):
				changed = !k.IsZero()
				*k = Chord{}
				c.ev.used = true
			default:
				if runtime.GOOS == "darwin" && m.Cmd && !m.Ctrl { // the primary modifier
					m.Cmd, m.Ctrl = false, true
				}
				nk := Chord{key, m}
				changed = nk != *k
				*k = nk
				c.ev.used = true
				c.setFocus(0) // done: the next key is the program's
				focused = false
			}
		case evChar:
			c.ev.used = true
		}
	}
	n := &c.rec.nodes[i]
	n.on = focused
	switch {
	case focused:
		n.text = modsText(c.KeyMods()) + "…"
		if n.text == "…" {
			n.text = texts.PressKeys
		}
		n.text = shownShortcut(n.text)
	case k.IsZero():
		n.text = hint
		if hint == "" {
			n.text = "—"
		}
	default:
		n.text = k.Shown()
	}
	if changed {
		c.changed = true
	}
	return changed
}
