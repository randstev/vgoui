package ui

import (
	"image/color"
	"slices"
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

// TokenList is what a Tokens field holds: the addresses of a mail, the
// tags of a note, each a chip. It lives in the program's data.
type TokenList struct {
	Items []string
	Text  string // typed and not yet a chip
	// Suggest gives the candidates for what is typed, the best first (8
	// are shown); nil: none
	Suggest func(text string) []string
	// Valid tells whether an item is right; a wrong one is marked. nil: all are
	Valid func(item string) bool
	// Label is what the chip of an item shows (a name of "Name <address>");
	// nil: the item. The whole item is its tooltip.
	Label func(item string) string
	// Avatars puts the initials of each label before it, as Avatar has them
	Avatars bool
	// Separators end an item as they are typed or pasted, outside quotes
	// and <>; "": "," and ";"
	Separators string
	// Repeat lets the same item in twice
	Repeat bool

	sel  int // the chip chosen by the keys + 1; 0 none
	hl   int // the suggestion lit + 1
	open bool
	was  bool // the field had the focus
}

// Add adds an item, as typed: false if it is there already (without
// Repeat) or empty
func (t *TokenList) Add(item string) bool {
	item = strings.TrimSpace(item)
	if item == "" || !t.Repeat && slices.Contains(t.Items, item) {
		return false
	}
	t.Items = append(t.Items, item)
	return true
}

// Remove takes the item i away
func (t *TokenList) Remove(i int) {
	if i >= 0 && i < len(t.Items) {
		t.Items = slices.Delete(t.Items, i, i+1)
		t.sel = 0
	}
}

// Invalid are the items Valid finds wrong
func (t *TokenList) Invalid() []string {
	var out []string
	for _, it := range t.Items {
		if t.Valid != nil && !t.Valid(it) {
			out = append(out, it)
		}
	}
	return out
}

// SplitTokens cuts text at the separators (",;" if ""), not inside quotes
// or <>, and trims the pieces: "Ann <a@x.org>, b@y.org" is two
func SplitTokens(text, separators string) []string {
	if separators == "" {
		separators = ",;"
	}
	var out []string
	quote, angle := false, false
	start := 0
	for i, r := range text {
		switch {
		case r == '"':
			quote = !quote
		case r == '<' && !quote:
			angle = true
		case r == '>' && !quote:
			angle = false
		case !quote && !angle && (strings.ContainsRune(separators, r) || r == '\n'):
			if s := strings.TrimSpace(text[start:i]); s != "" {
				out = append(out, s)
			}
			start = i + len(string(r))
		}
	}
	if s := strings.TrimSpace(text[start:]); s != "" {
		out = append(out, s)
	}
	return out
}

// lastSep is the byte after the last separator of text outside quotes and
// <>, 0 if none
func lastSep(text, separators string) int {
	if separators == "" {
		separators = ",;"
	}
	quote, angle := false, false
	at := 0
	for i, r := range text {
		switch {
		case r == '"':
			quote = !quote
		case r == '<' && !quote:
			angle = true
		case r == '>' && !quote:
			angle = false
		case !quote && !angle && (strings.ContainsRune(separators, r) || r == '\n'):
			at = i + len(string(r))
		}
	}
	return at
}

// Tokens is a field of chips: what is typed becomes a chip at a
// separator, Enter or Tab, or when the field loses the focus; the
// suggestions open under it as it is typed, the first lit (Up and Down
// light another, Enter or Tab take it, Escape closes them). Backspace in the empty field chooses the last chip, again deletes
// it; Left and Right go along the chips, Delete deletes the one chosen; a
// click on a chip chooses it, its cross deletes it. Pasted text with
// separators makes several chips. True when the items changed.
// Placeholder, Enabled and Weight before it are the field's; Focus and
// Focused after it are of its text.
func (c *Ctx) Tokens(id string, t *TokenList) bool {
	hint := c.nx.hint
	c.nx.hint = ""
	th := &c.theme
	c.PushIDString(id)
	defer c.PopID()
	tid := c.idOf("#text")
	focused := c.focus == tid
	changed := false
	label := func(it string) string {
		if t.Label != nil {
			if s := t.Label(it); s != "" {
				return s
			}
		}
		return it
	}
	commit := func(s string) {
		for _, it := range SplitTokens(s, t.Separators) {
			if t.Add(it) {
				changed = true
			}
		}
	}
	if t.sel > len(t.Items) {
		t.sel = 0
	}
	var found []string
	if t.Suggest != nil && focused && strings.TrimSpace(t.Text) != "" {
		for _, s := range t.Suggest(strings.TrimSpace(t.Text)) {
			if !t.Repeat && slices.Contains(t.Items, s) {
				continue
			}
			if found = append(found, s); len(found) == 8 {
				break
			}
		}
	}
	if len(found) == 0 {
		t.open = false
	}
	t.hl = min(t.hl, len(found))
	ts := state[textState](c, tid)
	pick := -1

	// the keys of the chips and of the suggestions, before the text takes them
	if focused && c.ev.kind == evKey && !c.ev.used {
		k := c.ev.key
		atStart := ts.caret == 0 && ts.anchor == 0
		used := true
		switch {
		case t.open && k == platform.KeyArrowDown:
			t.hl = t.hl%len(found) + 1
		case t.open && k == platform.KeyArrowUp:
			t.hl = (t.hl+len(found)-2)%len(found) + 1
		case !t.open && len(found) > 0 && k == platform.KeyArrowDown:
			t.open, t.hl = true, 1
		case t.open && k == platform.KeyEsc:
			t.open, t.hl = false, 0
		case t.open && t.hl > 0 && (k == platform.KeyEnter || k == platform.KeyTab && !c.ev.mods.Shift):
			pick = t.hl - 1
		case (k == platform.KeyEnter || k == platform.KeyTab && !c.ev.mods.Shift) && strings.TrimSpace(t.Text) != "":
			commit(t.Text)
			t.Text = ""
			used = k == platform.KeyEnter
		case k == platform.KeyBackspace && atStart && len(t.Items) > 0:
			if t.sel > 0 {
				t.Remove(t.sel - 1)
				changed = true
			} else {
				t.sel = len(t.Items)
			}
		case k == platform.KeyDelete && t.sel > 0:
			t.Remove(t.sel - 1)
			changed = true
		case k == platform.KeyArrowLeft && atStart && len(t.Items) > 0:
			if t.sel == 0 {
				t.sel = len(t.Items)
			} else {
				t.sel = max(t.sel-1, 1)
			}
		case k == platform.KeyArrowRight && t.sel > 0:
			if t.sel++; t.sel > len(t.Items) {
				t.sel = 0
			}
		default:
			used = false
			if t.sel > 0 && k != platform.KeyShift {
				t.sel = 0
			}
		}
		c.ev.used = used
	}
	if focused && c.ev.kind == evChar && t.sel > 0 {
		t.sel = 0
	}

	border := th.Border
	if focused {
		border = th.Accent
	}
	var textIdx int32
	c.Look(WidgetStyle{Fill: th.Field, Border: border, Radius: th.Radius}).Padding(3).Spacing(4).Wrap(func() {
		for k, it := range t.Items {
			c.PushIDString(it)
			bad := t.Valid != nil && !t.Valid(it)
			fill := shade(th.Text, th.Field, 0.09)
			text := th.Text
			if bad {
				fill = mixColor(th.Field, th.Danger, 0.16)
				text = th.Danger
			}
			if t.sel == k+1 && focused {
				fill, text = th.Accent, th.AccentText
			}
			lb := label(it)
			c.Look(WidgetStyle{Fill: fill, Radius: 13}).Padding(2).Spacing(5).Row(func() {
				if t.Avatars {
					c.Size(20, 20).Avatar(lb, nil)
				} else {
					c.Space(4)
				}
				c.Color(text).Label(lb)
				c.Look(WidgetStyle{Text: text}).Size(18, 18).IconButton(IconClose, "Remove "+lb)
				if c.Clicked() {
					t.Remove(k)
					changed = true
				}
			})
			c.Tooltip(it)
			if c.Clicked() {
				t.sel = k + 1
				c.setFocus(tid)
			}
			c.PopID()
		}
		w := max(80, c.textW(t.Text)+24)
		if len(t.Items) == 0 && hint != "" {
			w = max(w, c.textW(hint)+24)
		}
		c.Look(WidgetStyle{NoBorder: true, Fill: th.Field, Accent: th.Field}).Size(w, 26)
		if len(t.Items) == 0 {
			c.Placeholder(hint)
		}
		if c.TextBox("#text", &t.Text) {
			// the first is lit: Enter takes it
			t.open, t.hl = true, 1
			if at := lastSep(t.Text, t.Separators); at > 0 { // typed or pasted a separator
				commit(t.Text[:at])
				t.Text = strings.TrimLeft(t.Text[at:], " ")
				ts.caret, ts.anchor = len(t.Text), len(t.Text)
			}
		}
		textIdx = c.lastIdx
	})
	if c.Clicked() { // on the field around the chips
		c.setFocus(tid)
		t.sel = 0
	}
	if pick < 0 && t.open && len(found) > 0 && focused {
		old := c.begin(rootOverlay)
		c.idStack = append(c.idStack, tid)
		pi := c.add(kPopup, "#suggest", fHover|fClip)
		c.rec.nodes[pi].anchor, c.rec.nodes[pi].pad = tid, 4
		c.begin(pi)
		for j, s := range found {
			c.PushID(j)
			fill := color.NRGBA{}
			if j+1 == t.hl {
				fill = th.Selection
			}
			lb := label(s)
			c.Look(WidgetStyle{Fill: fill, FillHover: shade(th.Text, th.Popup, 0.08), Radius: 4}).Padding(4).Spacing(8).Row(func() {
				if t.Avatars {
					c.Size(26, 26).Avatar(lb, nil)
				}
				c.Spacing(0).Col(func() {
					c.Label(lb)
					if lb != s {
						c.Color(th.DimText).Label(s)
					}
				})
			})
			if c.Clicked() {
				pick = j
			}
			c.PopID()
		}
		c.idStack = c.idStack[:len(c.idStack)-1]
		c.end(old)
	}
	if pick >= 0 && pick < len(found) {
		if t.Add(found[pick]) {
			changed = true
		}
		t.Text, t.open, t.hl = "", false, 0
		ts.caret, ts.anchor = 0, 0
		c.setFocus(tid)
		c.changed = true
	}
	// the focus went away: what is typed becomes a chip
	if t.was && !focused && strings.TrimSpace(t.Text) != "" {
		commit(t.Text)
		t.Text = ""
	}
	t.was = focused
	if !focused {
		t.sel, t.open = 0, false
	}
	if changed {
		c.changed = true
	}
	c.last, c.lastIdx = tid, textIdx
	return changed
}
