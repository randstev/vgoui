package ui

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// RichOptions set up a RichEditor
type RichOptions struct {
	ReadOnly bool // a message read: it is selected and copied, its links clicked
	// Fit makes it as high as its content, without a scroll of its own: a
	// message among others in a Scroll
	Fit bool
	// Padding is the room around the text; 0: 8, below 0: none
	Padding int
	// Spacing is the room between paragraphs; 0: 4
	Spacing  int
	FontSize float64 // 0: the theme's
	// NoContextMenu leaves the right press to the program's ContextMenu
	NoContextMenu bool
}

// RichResult is what happened to a RichEditor in this pass
type RichResult struct {
	Changed bool   // the user changed the text, its styles or its paragraphs
	Link    string // the link clicked: a click when read only, Ctrl+click (Cmd on a Mac) when editing
}

// richClip is what a RichEditor copied last: pasted back as it was while
// the clipboard still has its text
var richClip struct {
	text   string
	paras  []richPara
	styles []RichStyle
}

type richEditState struct {
	scrollState
	lay       richLayout
	wantX     float64
	drag      int // 1 text, 2 words, 3 paragraphs
	dragFrom  Pos
	dragTo    Pos
	dblAt     time.Time
	dblPt     image.Point
	linkDown  string
	lastVer   int
	lastCaret Pos
	view      richEditView
}

// richEditView is what a RichEditor recorded for painting; the node is a
// kEditor
type richEditView struct {
	doc  *RichDoc
	st   *richEditState
	opts RichOptions
	text string // the plain text, for screen readers
	tver int
}

// richLine is a line of the layout: the bytes [s, e) of a paragraph
type richLine struct {
	para   int
	s, e   int
	y, h   int
	x0     int // the indent
	f0, f1 int // its pieces in richLayout.frags
	last   bool
}

// richPiece is a piece of a line in one style
type richPiece struct {
	s, e int
	x, w float64
	st   RichStyle
	font fontSpec
}

// richLayout is a RichDoc cut into lines at a width
type richLayout struct {
	doc        *RichDoc
	w, ver     int
	size, sc   float64
	space      int
	lines      []richLine
	frags      []richPiece
	paraLine   []int // the first line of each paragraph
	nums       []int
	imgs       []image.Image // of each paragraph that is a picture
	h          int
	contentTop int
}

// RichEditor edits a RichDoc (or shows it, ReadOnly): a mail written or
// read. The keys of a text field, and Ctrl+B, Ctrl+I, Ctrl+U for bold,
// italic, underlined, Ctrl+Shift+X struck, Ctrl+Shift+7 and 8 numbered and
// bulleted lists, Ctrl+Shift+9 a quote, Ctrl+Alt+1, 2 and 0 a heading, a
// subheading and text, Ctrl+\ plain; Tab and Shift+Tab move an item of a
// list in and out. "- ", "1. " and "> " typed at the start of a paragraph
// begin a list or a quote. Copied text is plain for other programs and
// keeps its styles when pasted back. It takes the free space by itself (with
// Fit: it is as high as its text); Placeholder shows a hint while it is
// empty. A toolbar asks the document: d.Has(ui.FormatBold), d.Block().
func (c *Ctx) RichEditor(id string, d *RichDoc, o *RichOptions) RichResult {
	if o == nil {
		o = &RichOptions{}
	}
	d.init()
	i := c.add(kEditor, id, fHover|fFocus|fWheel|fText|fClip)
	nid := c.rec.nodes[i].id
	st := state[richEditState](c, nid)
	focused := c.focus == nid
	editable := !o.ReadOnly
	ver0 := d.stateID
	var res RichResult
	moved := false

	p := c.prev(nid)
	inner, area := c.richArea(p, o)
	lay := &st.lay
	if p != nil {
		c.layRich(lay, d, o, area.Dx())
	}
	view := area.Dy()
	if !o.Fit && p != nil {
		bar := inner
		bar.Min.X = bar.Max.X - c.theme.ScrollBarSize
		c.scrollInput(nid, &st.scrollState, bar, lay.h+2*richPad(o), float64(c.lineH()))
	}
	// toContent is a point of the window in the content's coordinates
	toContent := func(pt image.Point) (float64, float64) {
		return float64(pt.X - area.Min.X), float64(pt.Y-area.Min.Y) + st.off
	}

	move := func(to Pos, extend bool) {
		to = d.clamp(to)
		if extend {
			d.Select(d.anchor, to)
		} else {
			d.Select(to, to)
		}
		moved = true
	}

	// --- keys ---------------------------------------------------------------------------
	if focused && c.ev.kind == evChar && editable && !c.ev.mods.Ctrl && !c.ev.mods.Cmd && !c.ev.used {
		d.insert(string(c.ev.ch), stepType)
		if c.ev.ch == ' ' {
			d.autoBlock()
		}
		c.ev.used, moved = true, true
	}
	if focused && c.ev.kind == evKey && !c.ev.used && p != nil {
		k, m := c.ev.key, c.ev.mods
		sh, mod := m.Shift, isMod(m)
		car := d.caret
		a, b := order(d.anchor, d.caret)
		used, keepX := true, false
		k = arrowKey(k, d.paras[car.Line].text, car.Col)
		para := d.paras[car.Line]
		switch {
		case k == platform.KeyArrowLeft:
			switch {
			case a != b && !sh && !mod:
				move(a, false)
			case mod || m.Alt:
				move(d.wordLeft(car), sh)
			default:
				move(d.runeLeft(car), sh)
			}
		case k == platform.KeyArrowRight:
			switch {
			case a != b && !sh && !mod:
				move(b, false)
			case mod || m.Alt:
				move(d.wordRight(car), sh)
			default:
				move(d.runeRight(car), sh)
			}
		case k == platform.KeyArrowUp || k == platform.KeyArrowDown || k == platform.KeyPageUp || k == platform.KeyPageDown:
			if st.wantX < 0 || d.version != st.lastVer {
				st.wantX, _ = c.richXY(lay, d, car)
			}
			_, y := c.richXY(lay, d, car)
			li := lay.lineOf(d, car)
			var to Pos
			switch k {
			case platform.KeyArrowUp:
				if li == 0 {
					to = Pos{}
				} else {
					l := lay.lines[li-1]
					to = c.richPosAt(lay, d, st.wantX, float64(l.y+l.h/2))
				}
			case platform.KeyArrowDown:
				if li >= len(lay.lines)-1 {
					to = d.End()
				} else {
					l := lay.lines[li+1]
					to = c.richPosAt(lay, d, st.wantX, float64(l.y+l.h/2))
				}
			case platform.KeyPageUp:
				to = c.richPosAt(lay, d, st.wantX, y-float64(view))
				st.off -= float64(view)
			case platform.KeyPageDown:
				to = c.richPosAt(lay, d, st.wantX, y+float64(view))
				st.off += float64(view)
			}
			if to == car && a == b && !sh {
				used = false // nowhere to go: the program may use the key
				break
			}
			move(to, sh)
			keepX = true
		case k == platform.KeyHome:
			if mod {
				move(Pos{}, sh)
			} else if li := lay.lineOf(d, car); li >= 0 {
				move(Pos{car.Line, lay.lines[li].s}, sh)
			}
		case k == platform.KeyEnd:
			if mod {
				move(d.End(), sh)
			} else if li := lay.lineOf(d, car); li >= 0 {
				l := lay.lines[li]
				e := l.e
				if !l.last && e > l.s {
					e = prevRune(para.text, e)
				}
				move(Pos{car.Line, e}, sh)
			}
		case k == platform.KeyA && mod:
			d.SelectAll()
		case (k == platform.KeyC || k == platform.KeyInsert) && mod && !sh:
			if a != b {
				d.copySel()
			}
		case k == platform.KeyX && mod && !sh:
			if a != b {
				d.copySel()
				if editable {
					d.remove(a, b, stepOther)
					moved = true
				}
			}
		case (k == platform.KeyV && mod || k == platform.KeyInsert && sh) && editable:
			if s, err := platform.ClipboardGetText(); err == nil && s != "" {
				d.paste(s)
				moved = true
			}
		case k == platform.KeyZ && mod && !sh && editable:
			d.Undo()
			moved = true
		case (k == platform.KeyY && mod || k == platform.KeyZ && mod && sh) && editable:
			d.Redo()
			moved = true
		case k == platform.KeyB && mod && !sh && editable:
			d.Toggle(FormatBold)
		case k == platform.KeyI && mod && !sh && editable:
			d.Toggle(FormatItalic)
		case k == platform.KeyU && mod && !sh && editable:
			d.Toggle(FormatUnderline)
		case k == platform.KeyX && mod && sh && editable:
			d.Toggle(FormatStrike)
		case k == platform.Key7 && mod && sh && editable:
			d.ToggleBlock(BlockNumber)
		case k == platform.Key8 && mod && sh && editable:
			d.ToggleBlock(BlockBullet)
		case k == platform.Key9 && mod && sh && editable:
			d.ToggleBlock(BlockQuote)
		case k == platform.Key1 && mod && m.Alt && editable:
			d.SetBlock(BlockHeading)
		case k == platform.Key2 && mod && m.Alt && editable:
			d.SetBlock(BlockSubheading)
		case k == platform.Key0 && mod && m.Alt && editable:
			d.SetBlock(BlockText)
		case k == platform.KeyBackslash && mod && editable:
			d.ClearFormat()
		case k == platform.KeyTab && editable && !mod && richIndented(para.block):
			d.Indent(map[bool]int{true: -1, false: 1}[sh])
		case k == platform.KeyBackspace && editable:
			switch {
			case a == b && car.Col == 0 && para.block != BlockText && !para.object() && !para.br:
				if para.level > 0 && richIndented(para.block) {
					d.Indent(-1)
				} else {
					d.SetBlock(BlockText)
				}
			case a == b && car.Col == 0 && car.Line > 0 && d.paras[car.Line-1].object():
				d.removePara(car.Line - 1)
			case a == b:
				from := d.runeLeft(car)
				if macLine(m) && car.Col > 0 {
					from = Pos{car.Line, 0}
				} else if mod || m.Alt {
					from = d.wordLeft(car)
				}
				d.remove(from, car, stepDelete)
			default:
				d.remove(a, b, stepDelete)
			}
			moved = true
		case k == platform.KeyDelete && editable && a == b && car.Col == len(para.text) && car.Line+1 < len(d.paras) &&
			(d.paras[car.Line+1].object() || para.object()):
			if d.paras[car.Line+1].object() {
				d.removePara(car.Line + 1)
			}
		case k == platform.KeyDelete && editable:
			if a == b {
				b = d.runeRight(car)
				if mod || m.Alt {
					b = d.wordRight(car)
				}
			}
			d.remove(a, b, stepDelete)
			moved = true
		case k == platform.KeyEnter && editable && !mod && sh:
			d.softBreak()
		case k == platform.KeyEnter && editable && !mod:
			d.enter()
			moved = true
		default:
			used = false
		}
		if used {
			c.ev.used = true
			c.showCaret()
			if !keepX {
				st.wantX = -1
			}
			if k != platform.KeyBackspace && k != platform.KeyDelete {
				d.merging = false
			}
		}
	}

	// --- the mouse ------------------------------------------------------------------------
	if p != nil {
		bar := inner
		bar.Min.X = bar.Max.X - c.theme.ScrollBarSize
		onBar := !o.Fit && c.ptr.In(bar) && lay.h+2*richPad(o) > inner.Dy()
		at := func() Pos {
			x, y := toContent(c.ptr)
			return c.richPosAt(lay, d, x, y)
		}
		switch c.ev.kind {
		case evDown:
			if c.active == nid && c.ev.btn == platform.MouseButtonLeft && !onBar {
				pos := at()
				x, y := toContent(c.ptr)
				st.linkDown = c.richLinkAt(lay, d, x, y)
				switch {
				case !c.ev.dbl && time.Since(st.dblAt) < 500*time.Millisecond && absInt(c.ptr.X-st.dblPt.X) < 4 && absInt(c.ptr.Y-st.dblPt.Y) < 4:
					// a third press: the paragraph
					st.dragFrom, st.dragTo = Pos{pos.Line, 0}, Pos{pos.Line, len(d.paras[pos.Line].text)}
					d.Select(st.dragFrom, st.dragTo)
					st.drag, st.dblAt = 3, time.Time{}
				case c.ev.dbl:
					wa, wb := wordAround(d.paras[pos.Line].text, pos.Col)
					st.dragFrom, st.dragTo = Pos{pos.Line, wa}, Pos{pos.Line, wb}
					d.Select(st.dragFrom, st.dragTo)
					st.drag, st.dblAt, st.dblPt = 2, time.Now(), c.ptr
				case c.ev.mods.Shift:
					d.Select(d.anchor, pos)
					st.drag = 1
				default:
					d.Select(pos, pos)
					st.drag = 1
				}
				if !(isMod(c.ev.mods) || o.ReadOnly) {
					st.linkDown = ""
				}
				st.wantX = -1
				c.showCaret()
			}
		case evMove:
			if c.active == nid && st.drag > 0 {
				pos := at()
				switch st.drag {
				case 1:
					d.Select(d.anchor, pos)
				case 2, 3:
					var wa, wb Pos
					if st.drag == 2 {
						x, y := wordAround(d.paras[pos.Line].text, pos.Col)
						wa, wb = Pos{pos.Line, x}, Pos{pos.Line, y}
					} else {
						wa, wb = Pos{pos.Line, 0}, Pos{pos.Line, len(d.paras[pos.Line].text)}
					}
					if wa.Less(st.dragFrom) {
						d.Select(st.dragTo, wa)
					} else {
						d.Select(st.dragFrom, wb)
					}
				}
				moved = true
			}
		}
		if c.clicked == nid && st.linkDown != "" && d.anchor == d.caret {
			x, y := toContent(c.ptr)
			if l := c.richLinkAt(lay, d, x, y); l == st.linkDown {
				res.Link = l
				c.changed = true
			}
			st.linkDown = ""
		}
		if c.active != nid {
			st.drag = 0
		}
		if c.hot == nid && !onBar && (o.ReadOnly || isMod(c.ev.mods)) {
			x, y := toContent(c.ptr)
			if c.richLinkAt(lay, d, x, y) != "" {
				c.rec.nodes[i].cursor = CursorHand
			}
		}
	}

	if !o.NoContextMenu {
		c.last = nid
		a, b := order(d.anchor, d.caret)
		switch c.editMenu(d.CanUndo(), d.CanRedo(), a != b, editable, false) {
		case editUndo:
			d.Undo()
		case editRedo:
			d.Redo()
		case editCut:
			d.copySel()
			d.remove(a, b, stepOther)
		case editCopy:
			d.copySel()
		case editPaste:
			if s, err := platform.ClipboardGetText(); err == nil && s != "" {
				d.paste(s)
			}
		case editDelete:
			d.remove(a, b, stepOther)
		case editSelectAll:
			d.SelectAll()
		}
	}

	if d.version != st.lastVer || d.caret != st.lastCaret {
		moved = true
	}
	if d.stateID != ver0 {
		res.Changed = true
		c.changed = true
		c.showCaret()
	}
	if p != nil {
		c.layRich(lay, d, o, area.Dx())
		if moved && (focused || st.drag > 0) {
			_, cy := c.richXY(lay, d, d.caret)
			lh := float64(c.lineH() + 3)
			if li := lay.lineOf(d, d.caret); li >= 0 {
				lh = float64(lay.lines[li].h)
			}
			if !o.Fit {
				if cy < st.off {
					st.off = cy
				}
				if cy+lh > st.off+float64(view) {
					st.off = cy + lh - float64(view)
				}
			}
		}
		if o.Fit {
			st.off = 0
		} else {
			st.off = math.Max(0, math.Min(st.off, float64(lay.h+2*richPad(o)-inner.Dy())))
		}
	}
	st.lastVer, st.lastCaret = d.version, d.caret

	v := &st.view
	v.doc, v.st, v.opts = d, st, *o
	if v.tver != d.version || v.text == "" {
		v.text, v.tver = d.Text(), d.version
	}
	n := &c.rec.nodes[i]
	n.ext = v
	n.val = st.off
	n.on = editable && richIndented(d.paras[d.caret.Line].block) // Tab is its own in a list
	if o.Fit {
		h := 4 * c.lineH()
		if p != nil {
			h = lay.h + 2*richPad(o) + 2
		} else {
			c.again = true
		}
		n.fixH = h
		var at image.Point
		if p != nil {
			at = p.r.Size()
			at.Y = n.fixH
		}
		c.assumed = append(c.assumed, assumedSize{nid, at})
	}
	if focused && p != nil {
		x, y := c.richXY(lay, d, d.caret)
		h := c.lineH()
		if li := lay.lineOf(d, d.caret); li >= 0 {
			h = lay.lines[li].h
		}
		px, py := area.Min.X+int(x), area.Min.Y+int(y-st.off)
		c.textRect = image.Rect(px, py, px+1, py+h)
	}
	return res
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func richIndented(b Block) bool { return b == BlockBullet || b == BlockNumber || b == BlockQuote }

func richPad(o *RichOptions) int {
	switch {
	case o.Padding < 0:
		return 0
	case o.Padding == 0:
		return 8
	}
	return o.Padding
}

// richArea is the box inside the border, and where the text goes in it
// (its left, right and top; without the scroll bar)
func (c *Ctx) richArea(p *node, o *RichOptions) (inner, area image.Rectangle) {
	if p == nil {
		return image.Rect(0, 0, 400, 300), image.Rect(8, 8, 392, 292)
	}
	inner = p.r.Inset(1)
	pad := richPad(o)
	area = image.Rect(inner.Min.X+pad, inner.Min.Y+pad, inner.Max.X-pad, inner.Max.Y-pad)
	if !o.Fit {
		area.Max.X -= c.theme.ScrollBarSize / 2
	}
	if area.Dx() < 20 {
		area.Max.X = area.Min.X + 20
	}
	return inner, area
}

// --- Edits the keys make -------------------------------------------------------------------

func (d *RichDoc) runeLeft(p Pos) Pos {
	if p.Col > 0 {
		if d.paras[p.Line].object() {
			return Pos{p.Line, 0}
		}
		return Pos{p.Line, prevRune(d.paras[p.Line].text, p.Col)}
	}
	if p.Line > 0 {
		return Pos{p.Line - 1, len(d.paras[p.Line-1].text)}
	}
	return p
}

func (d *RichDoc) runeRight(p Pos) Pos {
	t := d.paras[p.Line].text
	if p.Col < len(t) {
		if d.paras[p.Line].object() {
			return Pos{p.Line, len(t)}
		}
		return Pos{p.Line, nextRune(t, p.Col)}
	}
	if p.Line < len(d.paras)-1 {
		return Pos{p.Line + 1, 0}
	}
	return p
}

func (d *RichDoc) wordLeft(p Pos) Pos {
	if p.Col == 0 || d.paras[p.Line].object() {
		return d.runeLeft(p)
	}
	return Pos{p.Line, prevWord(d.paras[p.Line].text, p.Col)}
}

func (d *RichDoc) wordRight(p Pos) Pos {
	if p.Col >= len(d.paras[p.Line].text) || d.paras[p.Line].object() {
		return d.runeRight(p)
	}
	return Pos{p.Line, nextWord(d.paras[p.Line].text, p.Col)}
}

// remove deletes [a, b) as a step of the kind
func (d *RichDoc) remove(a, b Pos, kind stepKind) {
	a, b = order(d.clamp(a), d.clamp(b))
	if a == b {
		return
	}
	d.step(kind)
	end := d.splice(a, b, nil)
	d.anchor, d.caret = end, end
	d.typingOn = false
}

// removePara deletes the paragraph i (a picture) as a step
func (d *RichDoc) removePara(i int) {
	d.step(stepOther)
	d.paras = slices.Delete(d.paras, i, i+1)
	if len(d.paras) == 0 {
		d.paras = []richPara{{}}
	}
	at := d.caret
	if at.Line > i {
		at.Line--
	}
	d.anchor, d.caret = d.clamp(at), d.clamp(at)
	d.merging = false
	d.version++
}

// enter breaks the paragraph; in an empty item of a list it ends the list
func (d *RichDoc) enter() {
	a, b := order(d.anchor, d.caret)
	p := d.paras[a.Line]
	if a == b && p.text == "" && p.block != BlockText {
		if p.level > 0 && richIndented(p.block) {
			d.Indent(-1)
		} else {
			d.SetBlock(BlockText)
		}
		return
	}
	style := d.styleAt(a)
	d.insert("\n", stepOther)
	at := d.caret.Line
	if q := d.paras[at]; (q.block == BlockHeading || q.block == BlockSubheading) && q.text == "" {
		q.block = BlockText
		d.paras[at] = q
	}
	style.Link = ""
	d.typing, d.typingOn, d.typingAt = style, true, d.caret // the formats go on
}

// softBreak breaks the line, not the paragraph (Shift+Enter)
func (d *RichDoc) softBreak() {
	if d.paras[d.caret.Line].object() {
		d.enter()
		return
	}
	style := d.styleAt(d.caret)
	d.insert("\n", stepOther)
	p := d.paras[d.caret.Line]
	p.br = true
	d.paras[d.caret.Line] = p
	style.Link = ""
	d.typing, d.typingOn, d.typingAt = style, true, d.caret
}

// autoBlock turns "- ", "* ", "1. " and "> " typed at the start of a
// paragraph into a list or a quote
func (d *RichDoc) autoBlock() {
	p := d.paras[d.caret.Line]
	if p.block != BlockText || d.anchor != d.caret {
		return
	}
	head := p.text[:d.caret.Col]
	var b Block
	switch head {
	case "- ", "* ":
		b = BlockBullet
	case "1. ":
		b = BlockNumber
	case "> ":
		b = BlockQuote
	default:
		return
	}
	d.merging = false
	d.step(stepOther)
	p.text, p.style, p.block = p.text[len(head):], p.style[len(head):], b
	d.paras[d.caret.Line] = p
	d.caret.Col, d.anchor.Col = 0, 0
	d.merging = false
	d.version++
}

// copySel puts the selection on the clipboard: plain text, and as it is
// for a paste back
func (d *RichDoc) copySel() {
	a, b := order(d.anchor, d.caret)
	text := d.Range(a, b)
	richClip.text, richClip.paras, richClip.styles = text, d.fragment(a, b), slices0(d.styles)
	platform.ClipboardSetText(text)
}

func slices0(s []RichStyle) []RichStyle { return append([]RichStyle(nil), s...) }

// paste puts text from the clipboard at the selection: with its styles if
// it was copied from a RichEditor
func (d *RichDoc) paste(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if s != richClip.text || len(richClip.paras) == 0 {
		d.insert(s, stepOther)
		return
	}
	frag := make([]richPara, len(richClip.paras))
	for i, p := range richClip.paras {
		q := p
		q.style = make([]uint16, len(p.style))
		for k, id := range p.style {
			if int(id) < len(richClip.styles) {
				q.style[k] = d.styleID(richClip.styles[id])
			}
		}
		frag[i] = q
	}
	a, b := order(d.anchor, d.caret)
	d.step(stepOther)
	end := d.splice(a, b, frag)
	d.anchor, d.caret = end, end
	d.merging, d.typingOn = false, false
}

// --- Layout --------------------------------------------------------------------------------------

func (c *Ctx) richBase(o *RichOptions) fontSpec {
	f := c.defaultFont()
	if o.FontSize > 0 {
		f.size = o.FontSize
	}
	return f
}

// paraFont is the font of the paragraphs of the kind
func paraFont(b Block, base fontSpec) fontSpec {
	switch b {
	case BlockHeading:
		return fontSpec{Bold, base.size * 1.45}
	case BlockSubheading:
		return fontSpec{Bold, base.size * 1.2}
	case BlockCode:
		return fontSpec{Mono, base.size * 0.95}
	}
	return base
}

func fragFont(pf fontSpec, st RichStyle) fontSpec {
	if st.Format&FormatBold != 0 {
		pf.style |= Bold
	}
	if st.Format&FormatItalic != 0 {
		pf.style |= Italic
	}
	if st.Format&FormatCode != 0 {
		pf.style |= Mono
	}
	return pf
}

// paraIndent is where the text of a paragraph starts
func paraIndent(p *richPara) int {
	switch p.block {
	case BlockBullet, BlockNumber:
		return 24 + int(p.level)*22
	case BlockQuote:
		return 14 + int(p.level)*14
	case BlockCode:
		return 10
	}
	return 0
}

// layRich lays the document out at the width w, if it is not yet
func (c *Ctx) layRich(lay *richLayout, d *RichDoc, o *RichOptions, w int) {
	base := c.richBase(o)
	space := o.Spacing
	if space == 0 {
		space = 4
	}
	space = max(space, 0)
	if lay.doc == d && lay.w == w && lay.ver == d.version && lay.size == base.size && lay.sc == c.scale && lay.space == space && len(lay.paraLine) == len(d.paras) {
		return
	}
	lay.doc, lay.w, lay.ver, lay.size, lay.sc, lay.space = d, w, d.version, base.size, c.scale, space
	lay.lines, lay.frags, lay.paraLine = lay.lines[:0], lay.frags[:0], lay.paraLine[:0]
	lay.nums = d.numbers()
	if cap(lay.imgs) < len(d.paras) {
		lay.imgs = make([]image.Image, len(d.paras))
	}
	lay.imgs = lay.imgs[:len(d.paras)]
	y := 0
	for pi := range d.paras {
		p := &d.paras[pi]
		lay.imgs[pi] = nil
		if pi > 0 {
			prev := d.paras[pi-1].block
			switch {
			case p.br && prev == p.block:
			case p.block == BlockHeading || p.block == BlockSubheading:
				y += space + int(base.size*0.6)
			case prev == p.block && (p.block == BlockCode || richIndented(p.block)):
				y += 2
			default:
				y += space
			}
		}
		lay.paraLine = append(lay.paraLine, len(lay.lines))
		pf := paraFont(p.block, base)
		x0 := paraIndent(p)
		avail := float64(max(w-x0, 20))
		lh := c.lineHf(pf) + 3
		if p.object() {
			h := 13
			if p.block == BlockImage {
				iw, ih := 240, 120
				var img image.Image
				if d.ImageFor != nil && p.src != "" {
					img = d.ImageFor(p.src)
				}
				if img != nil && !nilImage(img) {
					lay.imgs[pi] = img
					b := img.Bounds()
					iw, ih = b.Dx(), b.Dy()
				}
				if float64(iw) > avail && iw > 0 {
					ih = int(float64(ih) * avail / float64(iw))
					iw = int(avail)
				}
				h = max(ih, 8)
				lay.frags = append(lay.frags, richPiece{s: 0, e: len(p.text), x: float64(x0), w: float64(iw)})
			}
			lay.lines = append(lay.lines, richLine{para: pi, s: 0, e: len(p.text), y: y, h: h, x0: x0, f0: len(lay.frags) - b2i(p.block == BlockImage), f1: len(lay.frags), last: true})
			y += h
			continue
		}
		line := richLine{para: pi, s: 0, y: y, x0: x0, f0: len(lay.frags)}
		x := 0.0
		endLine := func(at int, last bool) {
			line.e, line.last, line.f1 = at, last, len(lay.frags)
			h := lh
			for _, f := range lay.frags[line.f0:line.f1] {
				h = max(h, c.lineHf(f.font)+3)
			}
			line.h = h
			lay.lines = append(lay.lines, line)
			y += h
			line = richLine{para: pi, s: at, y: y, x0: x0, f0: len(lay.frags)}
			x = 0
		}
		put := func(s, e int, st RichStyle, f fontSpec, w float64) {
			if k := len(lay.frags) - 1; k >= line.f0 && lay.frags[k].e == s && lay.frags[k].st == st && lay.frags[k].font == f {
				lay.frags[k].e = e
				lay.frags[k].w = c.measure(p.text[lay.frags[k].s:e], f)
			} else {
				lay.frags = append(lay.frags, richPiece{s: s, e: e, x: float64(x0) + x, w: w, st: st, font: f})
			}
			x += w
		}
		d.runs(pi, func(s, e int, st RichStyle) {
			f := fragFont(pf, st)
			for s < e {
				// a word with the spaces after it, within the run
				k := s
				for k < e && p.text[k] != ' ' {
					k++
				}
				for k < e && p.text[k] == ' ' {
					k++
				}
				word := p.text[s:k]
				ww := c.measure(word, f)
				bare := c.measure(strings.TrimRight(word, " "), f)
				if x > 0 && x+bare > avail {
					endLine(s, false)
				}
				if bare <= avail-x || x > 0 {
					put(s, k, st, f, ww)
					s = k
					continue
				}
				// wider than the line: cut between its letters
				offs, xs := c.runeX(word, f)
				from := 0
				for from < len(offs)-1 {
					to := from + 1
					for to+1 < len(offs) && xs[to+1]-xs[from] <= avail {
						to++
					}
					for to > from+1 && clusterStart(word, offs[to]) != offs[to] {
						to--
					}
					put(s+offs[from], s+offs[to], st, f, xs[to]-xs[from])
					from = to
					if from < len(offs)-1 {
						endLine(s+offs[from], false)
					}
				}
				s = k
			}
		})
		endLine(len(p.text), true)
	}
	lay.h = y
}

// lineOf is the line of the layout where p is shown, -1 if none
func (lay *richLayout) lineOf(d *RichDoc, p Pos) int {
	if p.Line < 0 || p.Line >= len(lay.paraLine) {
		return -1
	}
	first := lay.paraLine[p.Line]
	end := len(lay.lines)
	if p.Line+1 < len(lay.paraLine) {
		end = lay.paraLine[p.Line+1]
	}
	at := first
	for k := first; k < end; k++ {
		if lay.lines[k].s <= p.Col {
			at = k
		}
	}
	return at
}

// richXY is where the caret at p is, in the content's coordinates (its top)
func (c *Ctx) richXY(lay *richLayout, d *RichDoc, p Pos) (x, y float64) {
	li := lay.lineOf(d, p)
	if li < 0 {
		return 0, 0
	}
	l := lay.lines[li]
	x = float64(l.x0)
	text := d.Paragraph(p.Line)
	if d.paras[p.Line].object() {
		if p.Col > 0 && l.f1 > l.f0 {
			f := lay.frags[l.f0]
			x = f.x + f.w + 2
		}
		return x, float64(l.y)
	}
	for _, f := range lay.frags[l.f0:l.f1] {
		if p.Col >= f.s && p.Col <= f.e {
			return f.x + c.measure(text[f.s:min(p.Col, len(text))], f.font), float64(l.y)
		}
		x = f.x + f.w
	}
	return x, float64(l.y)
}

// richPosAt is the position nearest to the point of the content
func (c *Ctx) richPosAt(lay *richLayout, d *RichDoc, x, y float64) Pos {
	if len(lay.lines) == 0 {
		return Pos{}
	}
	if y < 0 {
		return Pos{}
	}
	li := sort.Search(len(lay.lines), func(k int) bool { return float64(lay.lines[k].y+lay.lines[k].h) > y })
	if li >= len(lay.lines) {
		return d.End()
	}
	l := lay.lines[li]
	text := d.Paragraph(l.para)
	if d.paras[l.para].object() {
		if l.f1 > l.f0 && x > lay.frags[l.f0].x+lay.frags[l.f0].w/2 {
			return Pos{l.para, len(text)}
		}
		return Pos{l.para, 0}
	}
	if l.f0 == l.f1 || x <= lay.frags[l.f0].x {
		return Pos{l.para, l.s}
	}
	for _, f := range lay.frags[l.f0:l.f1] {
		if x > f.x+f.w {
			continue
		}
		offs, xs := c.runeX(text[f.s:f.e], f.font)
		best, bd := 0, math.Inf(1)
		for k, rx := range xs {
			if dd := math.Abs(f.x + rx - x); dd < bd {
				best, bd = offs[k], dd
			}
		}
		col := f.s + best
		if !l.last && col >= l.e && l.e > l.s {
			col = prevRune(text, l.e)
		}
		return Pos{l.para, clusterStart(text, col)}
	}
	e := l.e
	if !l.last && e > l.s {
		e = prevRune(text, e)
	}
	return Pos{l.para, e}
}

// richLinkAt is the link at the point of the content, "" if none
func (c *Ctx) richLinkAt(lay *richLayout, d *RichDoc, x, y float64) string {
	li := sort.Search(len(lay.lines), func(k int) bool { return float64(lay.lines[k].y+lay.lines[k].h) > y })
	if li >= len(lay.lines) || y < 0 {
		return ""
	}
	l := lay.lines[li]
	for _, f := range lay.frags[l.f0:l.f1] {
		if x >= f.x && x < f.x+f.w && f.st.Link != "" {
			return f.st.Link
		}
	}
	return ""
}

// --- Painting ------------------------------------------------------------------------------------

func (c *Ctx) paintRichEdit(p *painter, n *node, v *richEditView) {
	th := &c.theme
	d, st, o := v.doc, v.st, &v.opts
	r := n.r
	focused := c.focus == n.id
	p.fill(r, th.Radius, th.Field)
	inner, area := c.richArea(n, o)
	lay := &st.lay
	c.layRich(lay, d, o, area.Dx())
	old := p.clip
	p.clip = p.clip.Intersect(inner)
	off := v.st.off
	if o.Fit {
		off = 0
	}
	ox, oy := float64(area.Min.X), float64(area.Min.Y)-off
	text := th.Text
	if n.flags&fDisabled != 0 {
		text = th.DimText
	}
	a, b := order(d.anchor, d.caret)
	selCol := th.Selection
	if !focused {
		selCol.A = selCol.A * 2 / 3
	}
	if d.Empty() && n.hint != "" {
		p.textF(ox, oy+1.5, n.hint, th.DimText, c.richBase(o))
	}
	// the marks of the paragraphs: bullets, numbers, the bars of quotes, the shade of code
	for pi := range d.paras {
		pr := &d.paras[pi]
		l0 := lay.paraLine[pi]
		l1 := len(lay.lines)
		if pi+1 < len(lay.paraLine) {
			l1 = lay.paraLine[pi+1]
		}
		top, bot := float64(lay.lines[l0].y)+oy, float64(lay.lines[l1-1].y+lay.lines[l1-1].h)+oy
		if bot < float64(inner.Min.Y) || top > float64(inner.Max.Y) {
			continue
		}
		first := lay.lines[l0]
		pf := paraFont(pr.block, c.richBase(o))
		switch pr.block {
		case BlockBullet, BlockNumber:
			if pr.br && pi > 0 && d.paras[pi-1].block == pr.block {
				break // a line of the item before
			}
			col := mixed(text, th.Field, 0.75)
			if pr.block == BlockNumber {
				mark := strconv.Itoa(lay.nums[pi]) + "."
				w := c.measure(mark, pf)
				p.textF(ox+float64(first.x0)-6-w, top+float64(first.h-c.lineHf(pf))/2, mark, col, pf)
				break
			}
			// a dot, a ring, a square by the level
			cx, cy, rad := ox+float64(first.x0)-11, top+float64(first.h)/2, math.Max(2.5, pf.size*0.16)
			box := rectF{cx - rad, cy - rad, cx + rad, cy + rad}
			switch pr.level % 3 {
			case 0:
				p.fillF(box, rad, col)
			case 1:
				p.add(item{op: opStroke, r: box, rad: rad, w: 1.2, col: col})
			default:
				p.fillF(box, 0, col)
			}
		case BlockQuote:
			for k := 0; k <= int(pr.level); k++ {
				x := ox + float64(k*14) + 2
				gap := 2.0
				if pi+1 < len(d.paras) && d.paras[pi+1].block == BlockQuote && int(d.paras[pi+1].level) >= k {
					gap = -2
				}
				p.fillF(rectF{x, top, x + 3, bot - gap}, 1.5, mixed(th.Accent, th.Field, 0.45))
			}
		case BlockCode:
			gapT, gapB := 3.0, 3.0
			if pi > 0 && d.paras[pi-1].block == BlockCode {
				gapT = 2
			}
			if pi+1 < len(d.paras) && d.paras[pi+1].block == BlockCode {
				gapB = 0
			}
			p.fillF(rectF{ox, top - gapT, float64(area.Max.X), bot + gapB}, 3, shade(text, th.Field, 0.06))
		case BlockRule:
			y := math.Round(top + float64(first.h)/2)
			p.fillF(rectF{ox, y, float64(area.Max.X), y + 1}, 0, th.Border)
		case BlockImage:
			box := rectF{ox + float64(first.x0), top, ox + float64(first.x0), bot}
			if first.f1 > first.f0 {
				box.x1 = box.x0 + lay.frags[first.f0].w
			}
			if img := lay.imgs[pi]; img != nil {
				p.add(item{op: opImage, r: box, rad: 4, x: &itemMore{img: img}})
			} else {
				p.fillF(box, 4, shade(text, th.Field, 0.05))
				p.add(item{op: opStroke, r: box, rad: 4, w: 1, col: th.Border})
				alt := pr.alt
				if alt == "" {
					alt = pr.src
				}
				p.textF(box.x0+8, box.y0+8, alt, th.DimText, c.richBase(o))
			}
			if a.Line <= pi && b.Line >= pi && (a.Line < pi || a.Col == 0) && (b.Line > pi || b.Col > 0) && a != b {
				p.fillF(box, 4, color.NRGBA{selCol.R, selCol.G, selCol.B, selCol.A / 2})
			}
		}
	}
	// the lines: the selection, the text, its lines
	first := sort.Search(len(lay.lines), func(k int) bool { return float64(lay.lines[k].y+lay.lines[k].h)+oy > float64(inner.Min.Y) })
	for li := first; li < len(lay.lines); li++ {
		l := lay.lines[li]
		y := float64(l.y) + oy
		if y > float64(inner.Max.Y) {
			break
		}
		pr := &d.paras[l.para]
		if pr.object() {
			continue
		}
		ptext := pr.text
		// the selection
		if a != b && a.Line <= l.para && b.Line >= l.para {
			s, e := l.s, l.e
			if a.Line == l.para {
				s = max(s, a.Col)
			}
			if b.Line == l.para {
				e = min(e, b.Col)
			}
			if s < e || s == e && l.last && b.Line > l.para && s >= l.s {
				x0, _ := c.richXY(lay, d, Pos{l.para, s})
				x1, _ := c.richXY(lay, d, Pos{l.para, e})
				if l.last && b.Line > l.para {
					x1 += c.measure(" ", c.richBase(o))
				}
				if s == l.s && s == e && x1 <= x0 {
					x1 = x0 + c.measure(" ", c.richBase(o))
				}
				p.fillF(rectF{ox + x0, y, ox + x1, y + float64(l.h)}, 0, selCol)
			}
		}
		quote := pr.block == BlockQuote
		for _, f := range lay.frags[l.f0:l.f1] {
			s := strings.TrimRight(ptext[f.s:f.e], " ")
			if s == "" {
				continue
			}
			col := text
			if quote {
				col = mixed(text, th.Field, 0.7)
			}
			if f.st.Link != "" {
				col = th.Accent
			}
			if f.st.Color.A > 0 {
				col = f.st.Color
			}
			fh := float64(c.lineHf(f.font))
			ty := y + (float64(l.h)-fh)/2
			w := c.measure(s, f.font)
			if f.st.Format&FormatCode != 0 && pr.block != BlockCode {
				p.fillF(rectF{ox + f.x - 2, ty, ox + f.x + w + 2, ty + fh}, 3, shade(text, th.Field, 0.08))
			}
			p.textF(ox+f.x, ty, s, col, f.font)
			asc, _ := c.lineMetrics(f.font)
			if f.st.Format&FormatUnderline != 0 || f.st.Link != "" {
				uy := math.Round(ty + asc + 2)
				p.fillF(rectF{ox + f.x, uy, ox + f.x + w, uy + 1}, 0, col)
			}
			if f.st.Format&FormatStrike != 0 {
				sy := math.Round(ty + asc*0.66)
				p.fillF(rectF{ox + f.x, sy, ox + f.x + w, sy + 1}, 0, col)
			}
		}
	}
	// the caret, and the text of an input method
	if focused && !o.ReadOnly {
		x, y := c.richXY(lay, d, d.caret)
		h := float64(c.lineH() + 3)
		if li := lay.lineOf(d, d.caret); li >= 0 {
			h = float64(lay.lines[li].h)
		}
		cx, cy := ox+x, oy+y
		if c.compose != "" {
			f := c.richBase(o)
			w := c.measure(c.compose, f)
			p.fillF(rectF{cx, cy, cx + w, cy + h}, 0, th.Field)
			p.textF(cx, cy+(h-float64(c.lineHf(f)))/2, c.compose, text, f)
			p.fillF(rectF{cx, cy + h - 2, cx + w, cy + h - 1}, 0, text)
			cx += c.measure(c.compose[:c.composeAt], f)
		}
		if c.blinkOn {
			cx = math.Round(cx)
			p.fillF(rectF{cx, cy, cx + 1.5, cy + h}, 0, text)
		}
	}
	p.clip = old
	if !o.Fit {
		bar := inner
		bar.Min.X = bar.Max.X - th.ScrollBarSize
		c.paintBar(p, bar, lay.h+2*richPad(o), off)
	}
	bc := th.Border
	if focused && !o.ReadOnly {
		bc = th.Accent
	}
	if bc.A > 0 {
		p.stroke(r, th.Radius, 1, bc)
	}
}

// accessRich tells a screen reader the text of a RichEditor and its caret
func (c *Ctx) accessRich(a *accNode, v *richEditView) {
	d := v.doc
	a.Editable = !v.opts.ReadOnly && !a.Disabled
	a.Value = strings.Join(func() []string {
		out := make([]string, len(d.paras))
		for i, p := range d.paras {
			out[i] = p.text
		}
		return out
	}(), "\n")
	off := func(p Pos) int {
		n := 0
		for i := 0; i < p.Line && i < len(d.paras); i++ {
			n += len(d.paras[i].text) + 1
		}
		return n + p.Col
	}
	a.Anchor, a.Caret = off(d.anchor), off(d.caret)
}
