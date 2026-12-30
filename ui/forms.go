package ui

import (
	"image"
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/randstev/vgoui/internal/platform"
)

// Forms: fields checked as they are filled (Invalid, FocusInvalid), the
// marks of a field for screen readers (Required, Mixed), the keys of a
// form (mnemonics, OnEnter, OnEscape), what is said to screen readers
// (Announce), and the steps of a wizard (Steps).

// marks are what a node is marked with, besides its kind
type marks uint8

const (
	mRequired marks = 1 << iota
	mMixed          // a checkbox neither on nor off: some of what it stands for
	mEnter          // a button that Enter presses when no widget took it
	mEscape         // ... Escape
	mLabelFor       // a FieldLabel: its mnemonic focuses the field after it
	mToggle         // an IconToggle: on or off for screen readers
)

// forms is what a window keeps of the forms in it
type forms struct {
	run     uint32         // the run of view invalid is of
	invalid []invalidField // the invalid fields recorded so far in the run
	say     []string       // Announce: told to the screen readers after the pass
	said    []string       // those told, until Tester.Said takes them
	dir     int8           // SetRTL: 0 as the texts are, 1 left to right, 2 right to left
}

type invalidField struct {
	id  uint64
	msg string
}

// touchState is what a validated field remembers: whether the user was in
// it and left it, so that its error may show
type touchState struct {
	had, left bool // it had the focus; it lost it after
	shown     bool // FocusInvalid showed its error
	said      bool // the error was announced
}

const touchSalt = 0x70C4ED

func (c *Ctx) formRun() *forms {
	f := &c.forms
	if f.run != c.runs {
		f.run = c.runs
		f.invalid = f.invalid[:0]
	}
	return f
}

// Invalid makes the next field invalid, with msg saying why (and what to
// do): "" is valid. Call it on every run, before a TextBox, Password,
// TextArea, Combo, Checkbox... The error shows once the user has left the
// field, or after FocusInvalid: a red border, msg under the field, and
// screen readers hear the field is invalid, msg as its description.
//
//	u.Invalid(a.emailError()).TextBox("email", &a.email)
func (c *Ctx) Invalid(msg string) *Ctx {
	c.nx.check = true
	c.nx.err = msg
	return c
}

// Required marks the next field as one that must be filled: screen readers
// say so. What it shows is the program's ("Name *"); an empty required field
// is made Invalid by the program too.
func (c *Ctx) Required() *Ctx { c.nx.mark |= mRequired; return c }

// Mixed shows the next Checkbox neither on nor off, when on: a parent of
// checkboxes of which some are on. A click turns it on; the program then
// turns on all it stands for. Screen readers hear "mixed".
func (c *Ctx) Mixed(on bool) *Ctx {
	if on {
		c.nx.mark |= mMixed
	}
	return c
}

// OnEnter makes Enter press the next button when no widget took the key:
// the default button of a form ("Next", "OK")
func (c *Ctx) OnEnter() *Ctx { c.nx.mark |= mEnter; return c }

// OnEscape makes Escape press the next button when no widget took the key:
// "Cancel", "Close"
func (c *Ctx) OnEscape() *Ctx { c.nx.mark |= mEscape; return c }

// AllValid tells whether no field recorded so far in this run of view was
// Invalid: for a button after the fields, u.Enabled(u.AllValid())
func (c *Ctx) AllValid() bool { return len(c.formRun().invalid) == 0 }

// FocusInvalid shows the errors of all the invalid fields recorded so far
// in this run, moves the focus to the first one, scrolls to it and tells
// screen readers its error; false if there is none. For the button after
// the fields:
//
//	if u.OnEnter().Primary().Button("&Next") && !u.FocusInvalid() {
//		a.page++
//	}
func (c *Ctx) FocusInvalid() bool {
	f := c.formRun()
	if len(f.invalid) == 0 {
		return false
	}
	for _, v := range f.invalid {
		st := state[touchState](c, mix(v.id, touchSalt))
		st.shown, st.said = true, true
	}
	first := f.invalid[0]
	c.setFocus(first.id)
	c.focusRing = true
	c.reveal = first.id
	c.Announce(first.msg)
	c.changed, c.again = true, true
	return true
}

// Announce tells screen readers text, after this pass, without moving the
// focus: that the work is done, that a search found 3 settings. A Toast
// is announced by itself.
func (c *Ctx) Announce(text string) {
	if text != "" {
		c.forms.say = append(c.forms.say, text)
	}
}

// sayAll tells the readers what was announced
func (c *Ctx) sayAll() {
	f := &c.forms
	if len(f.say) == 0 {
		return
	}
	if c.win != nil && c.win.AccessWanted() {
		for _, s := range f.say {
			c.win.AccessChanged(platform.AccessSaid, 0, s)
		}
	}
	f.said = append(f.said, f.say...)
	if len(f.said) > 32 {
		f.said = append(f.said[:0], f.said[len(f.said)-32:]...)
	}
	f.say = f.say[:0]
}

// addChecked records a field after Invalid: by itself while its error is
// not shown, else in a column with the error under it
func (c *Ctx) addChecked(k kind, key string, fl flags) int32 {
	nx := c.nx
	c.nx.check = false
	f := c.formRun()
	id := c.idOf(key) // a passive column around does not change it
	st := state[touchState](c, mix(id, touchSalt))
	if c.focus == id {
		st.had = true
	} else if st.had {
		st.left = true
	}
	if nx.err == "" {
		st.shown, st.said = false, false
	} else if !nx.disabled && c.rec.nodes[c.cur].flags&fDisabled == 0 { // a disabled field stops nothing
		f.invalid = append(f.invalid, invalidField{id, nx.err})
	}
	if nx.err == "" || !st.left && !st.shown || nx.disabled {
		c.nx.err = ""
		return c.add(k, key, fl)
	}
	if !st.said && c.focus != id { // it shows as the user leaves it
		st.said = true
		c.Announce(nx.err)
	}
	// the column takes the place of the field
	c.nx = next{pad: -1, gap: 2, weight: nx.weight, weightSet: nx.weightSet, fixW: nx.fixW, align: nx.align, maxW: nx.maxW}
	w := c.add(kCol, "#invalid", 0)
	old := c.begin(w)
	in := nx
	in.check, in.weight, in.weightSet, in.align, in.maxW = false, 0, false, AlignDefault, 0
	c.nx = in
	i := c.add(k, key, fl)
	c.rec.nodes[i].err = nx.err
	last, lastIdx := c.last, c.lastIdx
	c.nx.clear()
	c.nx.col = c.theme.Danger
	m := c.add(kText, "#error", 0)
	c.rec.nodes[m].text = nx.err
	c.end(old)
	c.last, c.lastIdx = last, lastIdx
	return i
}

// paintInvalid marks the field as invalid: its border red
func (c *Ctx) paintInvalid(p *painter, n *node, focused bool) {
	th := &c.theme
	r, rad := n.r, th.Radius
	switch n.kind {
	case kCheck, kRadio:
		cy := r.Min.Y + r.Dy()/2
		s := c.checkSz()
		r = image.Rect(r.Min.X, cy-s/2, r.Min.X+s, cy+s/2)
		rad = 3 * c.markK()
		if n.kind == kRadio {
			rad = float64(s / 2)
		}
	case kSwitch:
		cy := r.Min.Y + r.Dy()/2
		sz := c.switchSz()
		r, rad = image.Rect(r.Min.X, cy-sz.Y/2, r.Min.X+sz.X, cy+sz.Y/2), float64(sz.Y/2)
	}
	w := 1.0
	if focused {
		w = 2
	}
	p.stroke(r, rad, w, th.Danger)
}

// --- mnemonics: Alt and a letter -------------------------------------------

// labelText sets the text of a button, a checkbox, a radio, a switch and
// its mnemonic: "&" before a letter or a digit underlines it while Alt is
// held, and Alt with it presses the widget; "&&" is an "&"
func (c *Ctx) labelText(i int32, label string) {
	n := &c.rec.nodes[i]
	n.text, n.mnem, n.mkey = widgetMnemonic(splitLabel(label))
}

// widgetMnemonic cuts the "&" out of s: the byte of the letter after it
// (-1 if none), its key (0 if it has none: a letter of another alphabet)
func widgetMnemonic(s string) (text string, at int, key Key) {
	if !strings.Contains(s, "&") {
		return s, -1, 0
	}
	var b strings.Builder
	at = -1
	for i := 0; i < len(s); i++ {
		if s[i] == '&' && i+1 < len(s) {
			if s[i+1] == '&' {
				b.WriteByte('&')
				i++
				continue
			}
			r, _ := utf8.DecodeRuneInString(s[i+1:])
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				if at < 0 {
					switch {
					case r >= 'a' && r <= 'z':
						at, key = b.Len(), Key(r-'a'+'A')
					case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
						at, key = b.Len(), Key(r)
					}
				}
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String(), at, key
}

// mnemIn is the mnemonic of the node in s, the text shown: none if the
// text was cut to fit
func (n *node) mnemIn(s string) int {
	if s != n.text {
		return -1
	}
	return n.mnem
}

// textMnemF draws a text in the font and, while the cues are on, the line
// under its mnemonic
func (p *painter) textMnemF(x, y float64, s string, mnem int, col color.NRGBA, f fontSpec) {
	p.textF(x, y, s, col, f)
	if mnem < 0 || mnem >= len(s) || !(p.c.altDown || p.c.menu.kbd) {
		return
	}
	_, size := utf8.DecodeRuneInString(s[mnem:])
	var x0, x1 float64
	for _, v := range p.c.selSpans(s, mnem, mnem+size, f) {
		x0, x1 = x+v[0], x+v[1]
	}
	if p.flip != nil { // the text keeps its order: the line goes where its letter is
		w := p.c.measure(s, f)
		x0, x1 = 2*x+w-x1, 2*x+w-x0
	}
	asc, _ := p.c.lineMetrics(f)
	uy := float64(int(y + asc + 2.5))
	p.fillF(rectF{x0, uy, x1, uy + 1}, 0, col)
}

// FieldLabel is a Label that names the field after it: "&" before a letter
// makes Alt with the letter move the focus to the field (see Button). A
// screen reader names the field by it, as by any Label before a field.
//
//	u.FieldLabel("&Name:")
//	u.TextBox("name", &a.name)
func (c *Ctx) FieldLabel(text string) {
	c.nx.mark |= mLabelFor
	i := c.add(kLabel, text, 0)
	c.labelText(i, text)
}

// unusedKey is what a key no widget took does: a mnemonic, the default
// and the cancel buttons
func (c *Ctx) unusedKey(k platform.Key, mods platform.KeyModifiers) bool {
	switch {
	case c.popup != 0 || c.menuOpen():
		return false
	case mods.Alt && !mods.Ctrl && !mods.Cmd && !c.optionTypes():
		return c.pressMnemonic(k)
	case mods.Alt || mods.Ctrl || mods.Cmd || mods.Shift:
		return false
	case k == platform.KeyEnter:
		return c.pressMarked(mEnter)
	case k == platform.KeyEsc:
		return c.pressMarked(mEscape)
	}
	return false
}

// formOrder is the shown nodes where the keys go now, in tree order: the
// modal dialog's, else the window's and its panels'
func (c *Ctx) formOrder() []int32 {
	t := c.shown
	var order []int32
	var walk func(i int32)
	walk = func(i int32) {
		order = append(order, i)
		t.children(i, walk)
	}
	if len(t.nodes) <= rootOverlay {
		return nil
	}
	if i, ok := t.byID[c.modal]; ok && c.modal != 0 {
		walk(i)
		return order
	}
	walk(rootMain)
	t.children(rootOverlay, walk)
	return order
}

func (c *Ctx) pressMarked(m marks) bool {
	t := c.shown
	for _, i := range c.formOrder() {
		if n := &t.nodes[i]; n.mark&m != 0 && n.flags&fDisabled == 0 && n.flags&fHover != 0 {
			c.press(n.id)
			return true
		}
	}
	return false
}

// press clicks the widget, wherever it is
func (c *Ctx) press(id uint64) {
	c.clicked = id
	c.ev = event{}
	c.pass()
}

func (c *Ctx) pressMnemonic(k platform.Key) bool {
	if k == 0 {
		return false
	}
	t := c.shown
	order := c.formOrder()
	for j, i := range order {
		n := &t.nodes[i]
		if n.mkey != k || n.flags&fDisabled != 0 || n.kind == kMenuTitle || n.kind == kMenuItem {
			continue
		}
		if n.mark&mLabelFor != 0 { // the field after the label
			for _, f := range order[j+1:] {
				if m := &t.nodes[f]; m.flags&fFocus != 0 {
					c.finishCompose()
					c.setFocus(m.id)
					c.tabbed, c.focusRing = true, true
					c.scrollIntoView(m.id)
					c.ev = event{}
					c.pass()
					return true
				}
			}
			return false
		}
		if n.flags&fFocus != 0 {
			c.setFocus(n.id)
			c.focusRing = true
		}
		c.press(n.id)
		return true
	}
	return false
}

// --- the strength of a password ---------------------------------------------

// PasswordStrength guesses how hard the password is to guess: 0 (very
// weak) to 4 (strong), by its length, the kinds of its characters, and
// what is easy in it (repeats, runs like "1234" or "abcd", common words).
// For a meter under a Password field; it is no replacement for a check on
// the server.
func PasswordStrength(s string) int {
	if s == "" {
		return 0
	}
	rs := []rune(s)
	var lower, upper, digit, other bool
	for _, r := range rs {
		switch {
		case unicode.IsLower(r):
			lower = true
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsDigit(r):
			digit = true
		default:
			other = true
		}
	}
	kinds := 0
	for _, b := range []bool{lower, upper, digit, other} {
		if b {
			kinds++
		}
	}
	// the characters that tell something: a repeat or the next of a run
	// adds little
	eff := 0.0
	for i, r := range rs {
		switch {
		case i > 0 && r == rs[i-1]:
			eff += 0.2
		case i > 0 && (r == rs[i-1]+1 || r == rs[i-1]-1):
			eff += 0.4
		default:
			eff++
		}
	}
	low := strings.ToLower(s)
	for _, w := range commonPasswords {
		if strings.Contains(low, w) {
			eff -= float64(len(w)) * 0.7
		}
	}
	score := 0
	switch {
	case eff >= 14:
		score = 4
	case eff >= 11:
		score = 3
	case eff >= 8:
		score = 2
	case eff >= 5:
		score = 1
	}
	if kinds >= 3 && eff >= 8 {
		score++
	}
	if kinds == 1 && score > 2 && eff < 16 {
		score = 2
	}
	return max(0, min(score, 4))
}

var commonPasswords = []string{"password", "qwerty", "letmein", "welcome", "admin", "dragon", "monkey", "iloveyou", "secret", "login", "abc123", "111111", "123123"}

// --- what screen readers are told of a widget ------------------------------

// accNames are what AccessName and AccessDescription gave a widget
type accNames struct{ name, desc string }

// AccessName names the next widget for screen readers, when the Label
// before it does not: a field under a title in a card, a slider whose
// name is shown above it in another column.
func (c *Ctx) AccessName(name string) *Ctx {
	c.accNx().name = name
	return c
}

// AccessDescription tells screen readers more of the next widget, after
// its name: what a setting does, the format a field wants
func (c *Ctx) AccessDescription(text string) *Ctx {
	c.accNx().desc = text
	return c
}

func (c *Ctx) accNx() *accNames {
	if c.nx.acc == nil {
		c.nx.acc = &accNames{}
	}
	return c.nx.acc
}

// joinHelp is an error and the description after it
func joinHelp(err, help string) string {
	if help == "" || help == err {
		return err
	}
	return err + ". " + help
}

// accNamesOf is what the node was named: by AccessName before it, or
// before the Number it is the field of
func (c *Ctx) accNamesOf(i int32) *accNames {
	n := &c.shown.nodes[i]
	if n.acc == nil && n.kind == kTextBox && n.key == "value" && n.parent >= 0 {
		if p := &c.shown.nodes[n.parent]; p.kind == kRow {
			return p.acc
		}
	}
	return n.acc
}

// enterToDefault: Enter on a checkbox, a radio or a switch presses the
// button of OnEnter, if there is one, as Space is what changes them
func (c *Ctx) enterToDefault(k platform.Key, mods platform.KeyModifiers) bool {
	if k != platform.KeyEnter || mods != (platform.KeyModifiers{}) || c.menuOpen() || c.popup != 0 {
		return false
	}
	n := c.shown.find(c.focus)
	if n == nil || n.kind != kCheck && n.kind != kRadio && n.kind != kSwitch {
		return false
	}
	return c.pressMarked(mEnter)
}
