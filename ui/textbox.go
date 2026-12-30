package ui

import (
	"image"
	"math"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/randstev/vgoui/internal/platform"
)

type textState struct {
	caret, anchor int // byte offsets in the text
	scroll        float64
	undo, redo    []textSnap
	typing        int8   // the last edit was typed (1) or deleted (2): the next one of its kind joins it
	last          string // the text after the last pass: another one is the program's
}

// textSnap is a text box's text before an edit
type textSnap struct {
	text          string
	caret, anchor int
}

// TextBox edits the one-line text *s in place; true when the text changed.
// The caret and the selection are kept by the library under the id.
func (c *Ctx) TextBox(id string, s *string) bool { return c.textBox(id, s, false) }

// Password is a TextBox that shows dots; its text cannot be copied
func (c *Ctx) Password(id string, s *string) bool { return c.textBox(id, s, true) }

// dots is the text a password box shows; maskAt and unmaskAt turn the
// offsets in the text and in the dots into each other
func dots(s string) string { return strings.Repeat("•", utf8.RuneCountInString(s)) }

func maskAt(s string, at int) int { return utf8.RuneCountInString(s[:at]) * len("•") }

func unmaskAt(s string, at int) int {
	for i := range s {
		if at <= 0 {
			return i
		}
		at -= len("•")
	}
	return len(s)
}

func (c *Ctx) textBox(id string, s *string, secret bool) bool {
	i := c.add(kTextBox, id, fHover|fFocus|fText)
	nid := c.rec.nodes[i].id
	st := state[textState](c, nid)
	text := *s
	st.caret = runeStart(text, min(max(st.caret, 0), len(text)))
	st.anchor = runeStart(text, min(max(st.anchor, 0), len(text)))
	edited := false
	focused := c.focus == nid
	p := c.prev(nid)
	if focused && c.ev.kind == evKey && !c.ev.used && c.ev.key == platform.KeyEnter && noMods(c.ev.mods) && !c.ev.mods.Shift {
		c.submitted = nid // the program may use the key too, as it did before Submitted
	}

	if focused && c.tabbed {
		st.anchor, st.caret = 0, len(text)
	}
	if focused && c.focusMoved { // by Focus: what is typed next goes after the text
		st.anchor, st.caret = len(text), len(text)
		c.focusMoved = false
	}
	if focused && c.selectAll == nid { // by SelectAll: what is typed next replaces the text
		st.anchor, st.caret = 0, len(text)
		c.selectAll = 0
	}
	if text != st.last { // the program changed it: its history no longer applies
		st.undo, st.redo, st.typing = st.undo[:0], st.redo[:0], 0
	}
	replace := func(with string) {
		a, b := min(st.anchor, st.caret), max(st.anchor, st.caret)
		if a == b && with == "" {
			return
		}
		var kind int8
		switch {
		case c.ev.kind == evChar:
			kind = 1
		case c.ev.kind == evKey && (c.ev.key == platform.KeyBackspace || c.ev.key == platform.KeyDelete):
			kind = 2
		}
		if kind == 0 || kind != st.typing {
			if len(st.undo) >= 100 {
				st.undo = append(st.undo[:0], st.undo[1:]...)
			}
			st.undo = append(st.undo, textSnap{text, st.caret, st.anchor})
		}
		st.redo = st.redo[:0]
		st.typing = kind
		if with == " " {
			st.typing = 0 // a word is a step
		}
		text = text[:a] + with + text[b:]
		st.caret = a + len(with)
		st.anchor = st.caret
		edited = true
	}
	moveTo := func(pos int, extend bool) {
		st.caret = pos
		if !extend {
			st.anchor = pos
		}
	}
	if focused {
		switch c.ev.kind {
		case evChar:
			if !c.ev.mods.Ctrl && !c.ev.mods.Cmd {
				replace(string(c.ev.ch))
				c.ev.used = true
			}
		case evKey:
			if c.textUndo(st, &text) {
				c.ev.used = true
				edited = true
				c.showCaret()
			} else if secret && c.copyKey() {
				c.ev.used = true
			} else if c.textKey(st, &text, replace, moveTo) {
				c.ev.used = true
				c.showCaret()
				if c.ev.key != platform.KeyBackspace && c.ev.key != platform.KeyDelete {
					st.typing = 0
				}
			}
		}
	}
	f := c.fontOf(&c.rec.nodes[i])
	posAt := func(x float64) int {
		if secret {
			return unmaskAt(text, c.posAt(dots(text), x, f))
		}
		return c.posAt(text, x, f)
	}
	if p != nil && c.active == nid {
		inner := c.textInner(p.r, f)
		switch c.ev.kind {
		case evDown:
			if c.ev.btn == platform.MouseButtonLeft {
				st.typing = 0
				pos := posAt(float64(c.ptr.X-inner.Min.X) + st.scroll)
				if c.ev.dbl {
					st.anchor, st.caret = wordAround(text, pos)
				} else {
					moveTo(pos, c.ev.mods.Shift)
				}
				c.showCaret()
			}
		case evMove:
			st.caret = posAt(float64(c.ptr.X-inner.Min.X) + st.scroll)
		}
	}
	// the context menu: the same edits as the keys
	c.last = nid
	a, b := min(st.anchor, st.caret), max(st.anchor, st.caret)
	switch act := c.editMenu(len(st.undo) > 0, len(st.redo) > 0, a != b, true, secret); act {
	case editUndo, editRedo:
		k, m := Key(platform.KeyZ), Mods{Ctrl: true}
		if act == editRedo {
			k = platform.KeyY
		}
		ev := c.ev
		c.ev = event{kind: evKey, key: k, mods: m}
		if c.textUndo(st, &text) {
			edited = true
		}
		c.ev = ev
	case editCut:
		platform.ClipboardSetText(text[a:b])
		replace("")
	case editCopy:
		platform.ClipboardSetText(text[a:b])
	case editPaste:
		if s, err := platform.ClipboardGetText(); err == nil && s != "" {
			replace(oneLine(s))
		}
	case editDelete:
		replace("")
	case editSelectAll:
		st.anchor, st.caret = 0, len(text)
	}
	if edited {
		*s = text
		c.changed = true
		c.showCaret()
	}

	// keep the caret in view
	if p != nil {
		w := float64(c.textInner(p.r, f).Dx())
		shown, at := text, st.caret
		if secret {
			shown, at = dots(text), maskAt(text, at)
		}
		cx := c.xAt(shown, at, f)
		tw := c.measure(shown, f)
		if cx-st.scroll > w-1 {
			st.scroll = cx - w + 1
		}
		if cx < st.scroll {
			st.scroll = cx
		}
		st.scroll = math.Max(0, math.Min(st.scroll, math.Max(0, tw-w+1)))
		st.scroll = c.rtlScroll(st.scroll, tw, w) // rtl.go: on the right
		if focused {
			in := c.textInner(p.r, f)
			x := in.Min.X + int(cx-st.scroll)
			c.textRect = image.Rect(x, in.Min.Y, x+1, in.Max.Y)
		}
	}
	st.last = text
	n := &c.rec.nodes[i]
	n.text = text
	n.sel0, n.sel1 = st.anchor, st.caret
	n.sub = secret
	if secret {
		n.text, n.sel0, n.sel1 = dots(text), maskAt(text, st.anchor), maskAt(text, st.caret)
	}
	n.val = st.scroll
	return edited
}

// textInner is the text area of a text box of the box r
func (c *Ctx) textInner(r image.Rectangle, f fontSpec) image.Rectangle {
	p := c.theme.ControlPad / 2
	lh := c.lineHf(f)
	y := r.Min.Y + (r.Dy()-lh)/2
	return image.Rect(r.Min.X+p+2, y, r.Max.X-p-2, y+lh)
}

func isMod(m Mods) bool { return m.Ctrl || m.Cmd }

// macLine: on a Mac Cmd with Backspace or Delete erases to the end of the line
func macLine(m Mods) bool {
	return runtime.GOOS == "darwin" && m.Cmd && !m.Ctrl && !m.Alt
}

// textUndo handles Ctrl+Z, Ctrl+Y and Ctrl+Shift+Z in a text box
func (c *Ctx) textUndo(st *textState, text *string) bool {
	m := c.ev.mods
	if !isMod(m) || m.Alt {
		return false
	}
	from, to := &st.undo, &st.redo
	switch {
	case c.ev.key == platform.KeyZ && !m.Shift:
	case c.ev.key == platform.KeyY || c.ev.key == platform.KeyZ && m.Shift:
		from, to = to, from
	default:
		return false
	}
	if len(*from) == 0 {
		return true
	}
	s := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, textSnap{*text, st.caret, st.anchor})
	*text, st.caret, st.anchor = s.text, s.caret, s.anchor
	st.typing = 0
	return true
}

// copyKey tells whether the key copies the selection or cuts it
func (c *Ctx) copyKey() bool {
	m := c.ev.mods
	switch c.ev.key {
	case platform.KeyC, platform.KeyX:
		return isMod(m)
	case platform.KeyInsert:
		return m.Ctrl && !m.Shift
	}
	return false
}

// textKey handles a key of a focused text box
func (c *Ctx) textKey(st *textState, text *string, replace func(string), moveTo func(int, bool)) bool {
	t := *text
	m := c.ev.mods
	sh := m.Shift
	a, b := min(st.anchor, st.caret), max(st.anchor, st.caret)
	switch arrowKey(c.ev.key, t, st.caret) {
	case platform.KeyArrowLeft:
		switch {
		case isMod(m) || m.Alt:
			moveTo(prevWord(t, st.caret), sh)
		case a != b && !sh:
			moveTo(a, false)
		default:
			moveTo(prevRune(t, st.caret), sh)
		}
	case platform.KeyArrowRight:
		switch {
		case isMod(m) || m.Alt:
			moveTo(nextWord(t, st.caret), sh)
		case a != b && !sh:
			moveTo(b, false)
		default:
			moveTo(nextRune(t, st.caret), sh)
		}
	case platform.KeyHome:
		moveTo(0, sh)
	case platform.KeyEnd:
		moveTo(len(t), sh)
	case platform.KeyBackspace:
		if a == b {
			if macLine(m) {
				st.anchor = 0
			} else if isMod(m) || m.Alt {
				st.anchor = prevWord(t, st.caret)
			} else {
				st.anchor = prevRune(t, st.caret)
			}
		}
		replace("")
	case platform.KeyDelete:
		if a == b {
			if macLine(m) {
				st.anchor = len(t)
			} else if isMod(m) || m.Alt {
				st.anchor = nextWord(t, st.caret)
			} else {
				st.anchor = nextRune(t, st.caret)
			}
		}
		replace("")
	case platform.KeyA:
		if !isMod(m) {
			return false
		}
		st.anchor, st.caret = 0, len(t)
	case platform.KeyC, platform.KeyX:
		if !isMod(m) {
			return false
		}
		if a != b {
			platform.ClipboardSetText(t[a:b])
			if c.ev.key == platform.KeyX {
				replace("")
			}
		}
	case platform.KeyV:
		if !isMod(m) {
			return false
		}
		if s, err := platform.ClipboardGetText(); err == nil && s != "" {
			replace(oneLine(s))
		}
	case platform.KeyInsert:
		switch {
		case m.Shift:
			if s, err := platform.ClipboardGetText(); err == nil && s != "" {
				replace(oneLine(s))
			}
		case m.Ctrl && a != b:
			platform.ClipboardSetText(t[a:b])
		default:
			return false
		}
	default:
		return false
	}
	return true
}

// arrowKey turns the left and the right arrows into each other where the
// text goes right to left
func arrowKey(k Key, s string, caret int) Key {
	if (k == platform.KeyArrowLeft || k == platform.KeyArrowRight) && rtlAt(s, caret) {
		if k == platform.KeyArrowLeft {
			return platform.KeyArrowRight
		}
		return platform.KeyArrowLeft
	}
	return k
}

// oneLine drops the control characters of a pasted text; line breaks become spaces
func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case r < 32 || r == 127:
			return -1
		}
		return r
	}, s)
}

// posAt is the byte offset of the rune boundary nearest to x (logical
// pixels from the start of the text)
func (c *Ctx) posAt(t string, x float64, f fontSpec) int {
	offs, xs := c.runeX(t, f)
	best, bestD := 0, math.Inf(1)
	for k, o := range offs {
		if d := math.Abs(xs[k] - x); d < bestD && clusterStart(t, o) == o {
			best, bestD = o, d
		}
	}
	return best
}

// runeStart moves i back to the start of the rune it is inside; a stray
// byte of invalid UTF-8 is a rune of its own, as DecodeRune reads it
func runeStart(s string, i int) int {
	if i <= 0 || i >= len(s) || utf8.RuneStart(s[i]) {
		return i
	}
	for k := 1; k <= utf8.UTFMax-1 && k <= i; k++ {
		if utf8.RuneStart(s[i-k]) {
			if _, n := utf8.DecodeRuneInString(s[i-k:]); n > k {
				return i - k
			}
			break
		}
	}
	return i
}

// prevRune is the start of the character before i: a grapheme cluster
// (a letter with its accents, an emoji sequence, a flag), so the caret
// never stops inside one
func prevRune(s string, i int) int { return prevCluster(s, i) }

// nextRune is the end of the character at i, a grapheme cluster
func nextRune(s string, i int) int { return nextCluster(s, i) }

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

func prevWord(s string, i int) int {
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if isWordRune(r) {
			break
		}
		i -= n
	}
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if !isWordRune(r) {
			break
		}
		i -= n
	}
	return i
}

func nextWord(s string, i int) int {
	for i < len(s) {
		r, n := utf8.DecodeRuneInString(s[i:])
		if isWordRune(r) {
			break
		}
		i += n
	}
	for i < len(s) {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !isWordRune(r) {
			break
		}
		i += n
	}
	return i
}

// wordAround is the word at i (for a double click)
func wordAround(s string, i int) (int, int) {
	a, b := i, i
	for a > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:a])
		if !isWordRune(r) {
			break
		}
		a -= n
	}
	for b < len(s) {
		r, n := utf8.DecodeRuneInString(s[b:])
		if !isWordRune(r) {
			break
		}
		b += n
	}
	return a, b
}
