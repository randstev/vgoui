package ui

import (
	"github.com/randstev/vgoui/internal/platform"
)

// A dialog is a window of the system's (dialogwin.go). Inside
// the window, a modal dialog is a shade over the window holding a panel, in the
// overlay. While one is shown, the pointer reaches only it (and what lies
// above it), Tab cycles inside it, and keys reach no widget outside it nor
// a Shortcut recorded outside it. The deepest dialog shown is the modal
// one: dialogs may open inside dialogs. When it appears the focus moves to
// its first widget; when it goes the focus returns where it was.

// DialogResult is what the keys did to a dialog in this pass
type DialogResult int

const (
	DialogNone   DialogResult = iota
	DialogAccept              // Enter that no widget took
	DialogCancel              // Escape
)

type shownDialog struct {
	id  uint64
	ret uint64 // the focus to return to
	own bool   // it has a window of its own
}

// Dialog shows a modal dialog while *open; f records its content. The
// program closes it by clearing *open (on Accept, Cancel or its own
// buttons).
func (c *Ctx) Dialog(id, title string, open *bool, f func()) DialogResult {
	if !*open {
		return DialogNone
	}
	level := c.recLevel + 1
	old := c.begin(rootOverlay)
	b := c.add(kBackdrop, id, fHover)
	bid := c.rec.nodes[b].id
	own := c.ownWindows(bid)
	c.rec.nodes[b].ival, c.rec.nodes[b].out, c.rec.nodes[b].text = level, own, title
	c.begin(b)
	d := c.add(kDialog, "#panel", fHover)
	c.rec.nodes[d].pad = c.theme.Padding + 4
	c.rec.nodes[d].gap = c.theme.Spacing + 2
	c.rec.nodes[d].text = title
	c.begin(d)
	saved := c.recLevel
	c.recLevel = level
	if title != "" && !own {
		i := c.add(kLabel, title, 0)
		c.rec.nodes[i].text = title
		c.rec.nodes[i].on = true // the title
		c.Separator()
	}
	if d := c.dialogWinOf(bid); d != nil {
		c.atScale(d.win.Scale(), f)
	} else {
		f()
	}
	c.recLevel = saved
	c.end(old)

	res := DialogNone
	if c.modal == bid && c.ev.kind == evKey && !c.ev.used && noMods(c.ev.mods) {
		switch c.ev.key {
		case platform.KeyEnter:
			res = DialogAccept
			c.ev.used = true
		case platform.KeyEsc:
			res = DialogCancel
			c.ev.used = true
		}
	}
	if c.modal == bid && c.dialogClose == bid { // the close button of its window
		res, c.dialogClose = DialogCancel, 0
	}
	if res != DialogNone {
		c.changed = true
	}
	return res
}

// buttonRow records the buttons of a dialog at the right; the index of
// the one clicked, or -1
func (c *Ctx) buttonRow(labels ...string) int {
	hit := -1
	c.Row(func() {
		c.Spacer()
		for i, l := range labels {
			if c.Size(max(c.textW(splitLabel(l))+2*c.theme.ControlPad, 80), 0).Button(l) {
				hit = i
			}
		}
	})
	return hit
}

func (c *Ctx) lines(text string) {
	c.Text(text)
}

// Message shows text with an OK button while *open; true when the user
// dismissed it (it clears *open itself)
func (c *Ctx) Message(id, title, text string, open *bool) bool {
	ok := false
	res := c.Dialog(id, title, open, func() {
		c.lines(text)
		ok = c.buttonRow(texts.OK) == 0
	})
	if ok || res != DialogNone {
		*open = false
		c.again = true
		return true
	}
	return false
}

// Confirm asks a question with two buttons while *open: DialogAccept for
// yes (or Enter), DialogCancel for no (or Escape); it clears *open itself
func (c *Ctx) Confirm(id, title, text, yes, no string, open *bool) DialogResult {
	hit := -1
	res := c.Dialog(id, title, open, func() {
		c.lines(text)
		hit = c.buttonRow(yes, no)
	})
	switch hit {
	case 0:
		res = DialogAccept
	case 1:
		res = DialogCancel
	}
	if res != DialogNone {
		*open = false
		c.again = true
	}
	return res
}

// Prompt asks for a line of text while *open: the box starts with *text,
// selected. DialogAccept for OK (or Enter), DialogCancel for Cancel (or
// Escape): *text holds what was typed either way; it clears *open itself.
func (c *Ctx) Prompt(id, title, label string, text *string, open *bool) DialogResult {
	hit := -1
	res := c.Dialog(id, title, open, func() {
		if label != "" {
			c.lines(label)
		}
		c.Size(320, 0).TextBox("#prompt", text)
		hit = c.buttonRow(texts.OK, texts.Cancel)
	})
	switch hit {
	case 0:
		res = DialogAccept
	case 1:
		res = DialogCancel
	}
	if res != DialogNone {
		*open = false
		c.again = true
	}
	return res
}

// updateModal follows the dialogs of the shown tree: the deepest is the
// modal one; a new one takes the focus, a closed one gives it back
func (c *Ctx) updateModal() {
	t := c.shown
	var now []shownDialog
	for ch := t.nodes[rootOverlay].first; ch >= 0; ch = t.nodes[ch].next {
		if n := &t.nodes[ch]; n.kind == kBackdrop {
			now = append(now, shownDialog{id: n.id, own: n.out})
		}
	}
	find := func(list []shownDialog, id uint64) int {
		for i, d := range list {
			if d.id == id {
				return i
			}
		}
		return -1
	}
	// closed ones, the deepest first, give the focus back
	for i := len(c.dialogs) - 1; i >= 0; i-- {
		if find(now, c.dialogs[i].id) < 0 {
			if t.find(c.dialogs[i].ret) != nil {
				c.setFocus(c.dialogs[i].ret)
			} else {
				c.setFocus(0)
			}
		}
	}
	for i := range now {
		if j := find(c.dialogs, now[i].id); j >= 0 {
			now[i].ret = c.dialogs[j].ret
			continue
		}
		// a new dialog: the menus and pop-ups close, the focus moves in
		now[i].ret = c.focus
		c.popup = 0
		if c.menuOpen() {
			c.menu.chain = c.menu.chain[:0]
		}
		c.setFocus(c.firstFocusable(now[i].id))
		c.tabbed = true // a text box there has its text selected
		c.again = true
	}
	c.dialogs = append(c.dialogs[:0], now...)
	c.modal, c.modalLevel = 0, 0
	if len(now) > 0 {
		c.modal = now[len(now)-1].id
		c.modalLevel = t.find(c.modal).ival
	}
}

// firstFocusable is the first widget taking the focus under the node
func (c *Ctx) firstFocusable(id uint64) uint64 {
	t := c.shown
	i, ok := t.byID[id]
	if !ok {
		return 0
	}
	var found uint64
	var walk func(i int32)
	walk = func(i int32) {
		if found != 0 {
			return
		}
		if n := &t.nodes[i]; n.flags&fFocus != 0 {
			found = n.id
			return
		}
		t.children(i, walk)
	}
	walk(i)
	return found
}
