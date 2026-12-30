package ui

import (
	"fmt"
	"image"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// A toast with a button, a double click, a box that takes the focus.

// toastAct is the button of a ToastAction
type toastAct struct {
	label string
	do    func()
	key   string
}

const toastActPad = 12

var toastSeq int

// ToastAction shows a short message with a button at the bottom of the
// window for some seconds, longer while the pointer is on it: "Card
// deleted  Undo". A click on the button runs do on the UI thread (and runs
// view again) and takes the toast away.
//
//	if u.Shortcut(ui.KeyDelete, ui.Mods{}) {
//		a.remove(card)
//		u.ToastAction("Card deleted", "Undo", a.undo)
//	}
func (c *Ctx) ToastAction(text, action string, do func()) {
	toastSeq++
	c.toasts = append(c.toasts, toast{text: text, until: time.Now().Add(time.Duration(5000+40*len(text)) * time.Millisecond),
		act: &toastAct{label: action, do: do, key: fmt.Sprintf("#toast%d", toastSeq)}})
	if len(c.toasts) > 4 {
		c.toasts = c.toasts[1:]
	}
	if c.inPass {
		c.again = true
	} else {
		c.Wake()
	}
}

// recordToastAction records a toast with a button; a click on the button
// runs it
func (c *Ctx) recordToastAction(t toast) {
	i := c.add(kToast, t.act.key, fHover)
	n := &c.rec.nodes[i]
	n.text, n.short = t.text, t.act.label
	id := n.id
	k := -1
	for j := range c.toasts {
		if c.toasts[j].act == t.act {
			k = j
		}
	}
	if c.hot == id && k >= 0 { // read: it stays
		c.toasts[k].until = later(c.toasts[k].until, time.Now().Add(2*time.Second))
		t.until = c.toasts[k].until
	}
	if p := c.prev(id); p != nil && c.clicked == id && c.ptr.In(c.toastActBox(p)) {
		if k >= 0 {
			c.toasts = append(c.toasts[:k], c.toasts[k+1:]...)
		}
		n.short, n.text = "", "" // gone at the next run
		c.again = true
		if t.act.do != nil {
			t.act.do()
		}
	}
	c.wakeBy(t.until)
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// toastActBox is the button of the toast's action
func (c *Ctx) toastActBox(n *node) image.Rectangle {
	w := c.textWf(n.short, fontSpec{Bold, c.theme.FontSize}) + 2*toastActPad
	return image.Rect(n.r.Max.X-w, n.r.Min.Y, n.r.Max.X, n.r.Max.Y)
}

func (c *Ctx) paintToastAction(p *painter, n *node, hot bool) {
	th := &c.theme
	b := c.toastActBox(n)
	col := mixed(th.Accent, th.TooltipText, 0.45) // reads on the dark or the light of a tooltip
	if hot && c.ptr.In(b) {
		p.fill(b.Inset(3), th.Radius, mixed(th.Tooltip, th.TooltipText, 0.15))
	}
	p.fill(image.Rect(b.Min.X, n.r.Min.Y+8, b.Min.X+1, n.r.Max.Y-8), 0, mixed(th.Tooltip, th.TooltipText, 0.3))
	f := fontSpec{Bold, th.FontSize}
	p.textF(float64(b.Min.X+toastActPad), center(n.r, c.lineHf(f)), n.short, col, f)
}

// DoubleClicked tells whether the widget just added was double-clicked:
// also a Label, an Image, a Col or a Row (a card, whose title is edited
// then); not a box when the click was on a widget in it
func (c *Ctx) DoubleClicked() bool {
	if c.last == 0 || c.ev.kind != evDown || !c.ev.dbl || c.ev.btn != platform.MouseButtonLeft || c.ev.used {
		return false
	}
	n := &c.rec.nodes[c.lastIdx]
	if c.hot == c.last || n.id == c.last && n.kind.box() && c.passiveIn(c.hot, c.last) {
		c.changed = true
		return true
	}
	if n.id != c.last || n.flags&(fHover|fFocus|fDisabled) != 0 {
		return false
	}
	t := c.shown
	i, ok := t.byID[c.last]
	if !ok || !c.seenAt(i, c.ptr) {
		return false
	}
	if h, ok := t.byID[c.hot]; ok && c.hot != 0 {
		for a := h; a >= 0; a = t.nodes[a].parent {
			if a == i {
				return false // on a widget in it
			}
		}
		if c.inOverlay(c.hot) {
			return false
		}
	}
	c.changed = true
	return true
}

// Focusable makes the Col, Row, Wrap or Grid just added take the keyboard
// focus, as a widget: a click or Tab gives it the focus; Focused after it
// tells, and the program takes the keys it wants with Shortcut. With a
// Look it shows the focus of the keyboard by a ring. A card of a board,
// a tile.
func (c *Ctx) Focusable() {
	if c.last == 0 {
		return
	}
	n := &c.rec.nodes[c.lastIdx]
	if n.id != c.last || n.flags&fDisabled != 0 {
		return
	}
	n.flags |= fHover | fFocus
}

// paintBoxFocus rings a box that has the focus of the keyboard
func (c *Ctx) paintBoxFocus(p *painter, n *node, rad float64) {
	if n.flags&fFocus != 0 && c.focus == n.id && c.focusRing {
		p.stroke(n.r.Inset(-1), rad+1, 2, c.theme.Accent)
	}
}
