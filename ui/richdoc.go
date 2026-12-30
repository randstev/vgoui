package ui

import (
	"fmt"
	"html"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Format is a style of characters of a RichDoc; they add up
type Format uint8

const (
	FormatBold Format = 1 << iota
	FormatItalic
	FormatUnderline
	FormatStrike
	FormatCode // in the monospaced font, on a shade
)

// Block is the kind of a paragraph of a RichDoc
type Block uint8

const (
	BlockText       Block = iota
	BlockHeading          // large and bold
	BlockSubheading       // larger and bold
	BlockBullet           // an item of a list with bullets
	BlockNumber           // an item of a numbered list
	BlockQuote            // quoted: a bar before it
	BlockCode             // a line of code
	BlockImage            // a picture of its own (InsertImage)
	BlockRule             // a line across
)

// RichStyle is the style of a piece of the text of a RichDoc
type RichStyle struct {
	Format Format
	Link   string      // a link: the address
	Color  color.NRGBA // zero: the text's
}

// objChar stands for a picture or a line across in the text of its paragraph
const objChar = "￼"

// richPara is a paragraph; it is never changed in place (the history keeps
// the old ones)
type richPara struct {
	text     string
	style    []uint16 // of each byte: an index in RichDoc.styles
	block    Block
	level    uint8  // of a list or a quote, from 0
	src, alt string // of a picture
	br       bool   // it goes on from the paragraph before after a line break (Shift+Enter, <br>)
}

func (p *richPara) object() bool { return p.block == BlockImage || p.block == BlockRule }

// richState is a state of the document the history goes back to
type richState struct {
	paras         []richPara
	anchor, caret Pos
	id            int
}

// RichDoc is a text with styles that a RichEditor edits and shows: in
// paragraphs (headings, lists, quotes, code, pictures) of characters in
// bold, italic, underlined, struck, code, links and colours. It lives in
// the program's data. Positions are those of TextDoc: Line is the
// paragraph, Col a byte in its text. Edits made through it can be undone.
// It is read and written as HTML (a mail), Markdown and plain text.
type RichDoc struct {
	// ImageFor gives the picture of an image paragraph by its source (the
	// src of an <img>); nil, or a nil picture: a frame with its alt text
	ImageFor func(src string) image.Image

	paras         []richPara
	styles        []RichStyle
	index         map[RichStyle]uint16
	anchor, caret Pos
	typing        RichStyle // what is typed next at typingAt, after Toggle with nothing selected
	typingOn      bool
	typingAt      Pos
	version       int

	undo, redo []richState
	stateID    int
	lastID     int
	saved      int
	merging    bool
	mergeKind  stepKind
}

// NewRichDoc makes a document of plain text, one paragraph a line
func NewRichDoc(text string) *RichDoc {
	d := &RichDoc{}
	d.SetText(text)
	return d
}

func (d *RichDoc) init() {
	if d.index == nil {
		d.styles = []RichStyle{{}}
		d.index = map[RichStyle]uint16{{}: 0}
	}
	if len(d.paras) == 0 {
		d.paras = []richPara{{}}
	}
}

// styleID is the index of the style, added if new
func (d *RichDoc) styleID(s RichStyle) uint16 {
	d.init()
	if k, ok := d.index[s]; ok {
		return k
	}
	if len(d.styles) >= 1<<16-1 {
		return 0
	}
	k := uint16(len(d.styles))
	d.styles = append(d.styles, s)
	d.index[s] = k
	return k
}

func (d *RichDoc) reset(paras []richPara) {
	d.init()
	if len(paras) == 0 {
		paras = []richPara{{}}
	}
	d.paras = paras
	d.anchor, d.caret = Pos{}, Pos{}
	d.undo, d.redo = d.undo[:0], d.redo[:0]
	d.lastID++
	d.stateID, d.saved = d.lastID, d.lastID
	d.merging, d.typingOn = false, false
	d.version++
}

// SetText replaces the whole document by plain text, one paragraph a
// line; the history starts anew and it counts as saved
func (d *RichDoc) SetText(s string) {
	d.init()
	var ps []richPara
	for _, l := range splitLines(s) {
		ps = append(ps, d.plainPara(strings.ReplaceAll(l, objChar, ""), 0, BlockText))
	}
	d.reset(ps)
}

func (d *RichDoc) plainPara(s string, st uint16, b Block) richPara {
	style := make([]uint16, len(s))
	if st != 0 {
		for i := range style {
			style[i] = st
		}
	}
	return richPara{text: s, style: style, block: b}
}

// Text is the plain text: the paragraphs, one a line, without their marks
func (d *RichDoc) Text() string {
	d.init()
	var b strings.Builder
	for i, p := range d.paras {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(strings.ReplaceAll(p.text, objChar, ""))
	}
	return b.String()
}

// Paragraphs is the number of paragraphs (an empty document has one)
func (d *RichDoc) Paragraphs() int { d.init(); return len(d.paras) }

// Paragraph is the text of the paragraph i
func (d *RichDoc) Paragraph(i int) string {
	d.init()
	if i < 0 || i >= len(d.paras) {
		return ""
	}
	return d.paras[i].text
}

// BlockOf is the kind of the paragraph i
func (d *RichDoc) BlockOf(i int) Block {
	d.init()
	if i < 0 || i >= len(d.paras) {
		return BlockText
	}
	return d.paras[i].block
}

// Empty tells whether there is no text and no picture
func (d *RichDoc) Empty() bool {
	d.init()
	return len(d.paras) == 1 && d.paras[0].text == ""
}

// Version changes with every change of the text, of its styles or of the
// selection
func (d *RichDoc) Version() int { return d.version }

// Modified tells whether the document differs from the last MarkSaved
func (d *RichDoc) Modified() bool { return d.stateID != d.saved }

// MarkSaved tells that the document is what was saved
func (d *RichDoc) MarkSaved() { d.saved, d.merging = d.stateID, false }

// Selection returns the anchor and the caret
func (d *RichDoc) Selection() (anchor, caret Pos) { d.init(); return d.anchor, d.caret }

// Select sets the selection (the caret where it ends)
func (d *RichDoc) Select(anchor, caret Pos) {
	d.init()
	a, c := d.clamp(anchor), d.clamp(caret)
	if a != d.anchor || c != d.caret {
		d.version++
	}
	d.anchor, d.caret = a, c
	d.merging = false
	if c != d.typingAt || a != c {
		d.typingOn = false
	}
}

// SelectAll selects the whole document
func (d *RichDoc) SelectAll() { d.Select(Pos{}, d.End()) }

// SelectedText is the plain text of the selection
func (d *RichDoc) SelectedText() string {
	a, b := order(d.anchor, d.caret)
	return d.Range(a, b)
}

// End is the position after the last character
func (d *RichDoc) End() Pos {
	d.init()
	n := len(d.paras) - 1
	return Pos{n, len(d.paras[n].text)}
}

func (d *RichDoc) clamp(p Pos) Pos {
	if p.Line < 0 {
		return Pos{}
	}
	if p.Line >= len(d.paras) {
		return d.End()
	}
	t := d.paras[p.Line].text
	p.Col = max(0, min(p.Col, len(t)))
	p.Col = runeStart(t, p.Col)
	if d.paras[p.Line].object() && p.Col > 0 {
		p.Col = len(t)
	}
	return p
}

// Range is the plain text between a and b, the paragraphs one a line
func (d *RichDoc) Range(a, b Pos) string {
	d.init()
	a, b = order(d.clamp(a), d.clamp(b))
	var sb strings.Builder
	for l := a.Line; l <= b.Line; l++ {
		t := d.paras[l].text
		s, e := 0, len(t)
		if l == a.Line {
			s = a.Col
		}
		if l == b.Line {
			e = b.Col
		}
		if l > a.Line {
			sb.WriteByte('\n')
		}
		sb.WriteString(strings.ReplaceAll(t[s:e], objChar, ""))
	}
	return sb.String()
}

// --- Edits ------------------------------------------------------------------------------

// step records the state before an edit for Undo; a run of typing or of
// deleting is one step
func (d *RichDoc) step(kind stepKind) {
	if d.merging && kind != stepOther && kind == d.mergeKind {
		return
	}
	d.undo = append(d.undo, d.snapshot())
	if len(d.undo) > 400 {
		d.undo = slices.Delete(d.undo, 0, 1)
	}
	d.redo = d.redo[:0]
	d.lastID++
	d.stateID = d.lastID
	d.merging, d.mergeKind = kind != stepOther, kind
}

func (d *RichDoc) snapshot() richState {
	return richState{paras: slices.Clone(d.paras), anchor: d.anchor, caret: d.caret, id: d.stateID}
}

func (d *RichDoc) restore(s richState) {
	d.paras = slices.Clone(s.paras)
	d.anchor, d.caret, d.stateID = d.clamp(s.anchor), d.clamp(s.caret), s.id
	d.merging, d.typingOn = false, false
	d.version++
}

// CanUndo tells whether there is an edit to undo
func (d *RichDoc) CanUndo() bool { return len(d.undo) > 0 }

// CanRedo tells whether there is an undone edit to redo
func (d *RichDoc) CanRedo() bool { return len(d.redo) > 0 }

// Undo undoes the last edit: of the text, of its styles or of its
// paragraphs
func (d *RichDoc) Undo() bool {
	if len(d.undo) == 0 {
		return false
	}
	d.redo = append(d.redo, d.snapshot())
	s := d.undo[len(d.undo)-1]
	d.undo = d.undo[:len(d.undo)-1]
	d.restore(s)
	return true
}

// Redo does the last undone edit again
func (d *RichDoc) Redo() bool {
	if len(d.redo) == 0 {
		return false
	}
	d.undo = append(d.undo, d.snapshot())
	s := d.redo[len(d.redo)-1]
	d.redo = d.redo[:len(d.redo)-1]
	d.restore(s)
	return true
}

func concatStyle(a, b []uint16) []uint16 {
	out := make([]uint16, 0, len(a)+len(b))
	return append(append(out, a...), b...)
}

// splice puts the paragraphs frag in place of [a, b), without the
// history: the first joins the text before a, the last the text after b.
// It returns the end of what was put.
func (d *RichDoc) splice(a, b Pos, frag []richPara) Pos {
	if len(frag) == 0 {
		frag = []richPara{{}}
	}
	if b.Line > a.Line && b.Col == 0 && d.paras[b.Line].object() { // a picture joins nothing
		b = Pos{b.Line - 1, len(d.paras[b.Line-1].text)}
		if b.Less(a) {
			b = a
		}
	}
	pa, pb := d.paras[a.Line], d.paras[b.Line]
	first := pa
	first.text = pa.text[:a.Col] + frag[0].text
	first.style = concatStyle(pa.style[:a.Col], frag[0].style)
	if a.Col == 0 && pa.text == "" && len(frag) > 1 { // into an empty paragraph: it takes the first one's kind
		first.block, first.level = frag[0].block, frag[0].level
	}
	if frag[0].object() && first.text == objChar {
		first.block, first.src, first.alt = frag[0].block, frag[0].src, frag[0].alt
	}
	var out []richPara
	var end Pos
	if len(frag) == 1 {
		end = Pos{a.Line, len(first.text)}
		first.text += pb.text[b.Col:]
		first.style = concatStyle(first.style, pb.style[b.Col:])
		out = []richPara{first}
	} else {
		out = append(out, first)
		out = append(out, frag[1:len(frag)-1]...)
		last := frag[len(frag)-1]
		end = Pos{a.Line + len(frag) - 1, len(last.text)}
		last.text += pb.text[b.Col:]
		last.style = concatStyle(last.style, pb.style[b.Col:])
		if last.object() && last.text != objChar && len(last.text) > len(objChar) && strings.HasPrefix(last.text, objChar) {
			// text after a picture: a paragraph of its own, of the kind of b's
			rest := last
			rest.text, rest.style, rest.block, rest.level, rest.src, rest.alt = last.text[len(objChar):], last.style[len(objChar):], pb.block, pb.level, "", ""
			last.text, last.style = objChar, last.style[:len(objChar)]
			out = append(out, last, rest)
		} else {
			out = append(out, last)
		}
	}
	d.paras = slices.Replace(d.paras, a.Line, b.Line+1, out...)
	for l := a.Line + len(out) - 1; l >= a.Line; l-- {
		d.fixObject(l, &end)
	}
	d.version++
	return d.clamp(end)
}

// fixObject keeps a picture or a line alone in its paragraph: text joined
// to it goes to paragraphs of its own; keep follows
func (d *RichDoc) fixObject(l int, keep *Pos) {
	p := d.paras[l]
	if !p.object() {
		if strings.Contains(p.text, objChar) { // a picture pasted as text: dropped
			k := strings.Index(p.text, objChar)
			p.text = p.text[:k] + p.text[k+len(objChar):]
			p.style = concatStyle(p.style[:k], p.style[k+len(objChar):])
			d.paras[l] = p
			if keep.Line == l && keep.Col > k {
				keep.Col = max(k, keep.Col-len(objChar))
			}
			d.fixObject(l, keep)
		}
		return
	}
	if p.text == objChar {
		return
	}
	k := strings.Index(p.text, objChar)
	if k < 0 {
		p.block, p.src, p.alt, p.level = BlockText, "", "", 0
		d.paras[l] = p
		return
	}
	before, after := p.text[:k], p.text[k+len(objChar):]
	var out []richPara
	at := l
	obj := p
	obj.text, obj.style = objChar, p.style[k:k+len(objChar)]
	if before != "" {
		out = append(out, richPara{text: before, style: p.style[:k]})
		at++
	}
	out = append(out, obj)
	if after != "" {
		out = append(out, richPara{text: after, style: p.style[k+len(objChar):]})
	}
	d.paras = slices.Replace(d.paras, l, l+1, out...)
	switch {
	case keep.Line > l:
		keep.Line += len(out) - 1
	case keep.Line == l:
		switch {
		case keep.Col <= k && before != "":
		case keep.Col <= k:
			keep.Line, keep.Col = at, 0
		case keep.Col < k+len(objChar):
			keep.Line, keep.Col = at, 0
		case after == "" || keep.Col == k+len(objChar):
			keep.Line, keep.Col = at, len(objChar)
		default:
			keep.Line, keep.Col = at+1, keep.Col-k-len(objChar)
		}
	}
}

// fragment is a copy of [a, b) as paragraphs
func (d *RichDoc) fragment(a, b Pos) []richPara {
	a, b = order(d.clamp(a), d.clamp(b))
	var out []richPara
	for l := a.Line; l <= b.Line; l++ {
		p := d.paras[l]
		s, e := 0, len(p.text)
		if l == a.Line {
			s = a.Col
		}
		if l == b.Line {
			e = b.Col
		}
		q := p
		q.text, q.style = p.text[s:e], slices.Clone(p.style[s:e])
		out = append(out, q)
	}
	return out
}

// styleAt is the style of what is typed at p: of the character before it
// (a link only inside it)
func (d *RichDoc) styleAt(p Pos) RichStyle {
	if d.typingOn && p == d.typingAt {
		return d.typing
	}
	para := d.paras[p.Line]
	if para.object() || para.block == BlockCode {
		return RichStyle{}
	}
	var s RichStyle
	switch {
	case p.Col > 0:
		s = d.styles[para.style[p.Col-1]]
		if s.Link != "" && (p.Col >= len(para.text) || d.styles[para.style[p.Col]].Link != s.Link) {
			s.Link = ""
		}
	case len(para.text) > 0:
		s = d.styles[para.style[0]]
		s.Link = ""
	}
	return s
}

// insertAt puts plain text at the selection in the style of what is
// typed there; new paragraphs are of the kind of the one split
func (d *RichDoc) insert(s string, kind stepKind) {
	d.init()
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), objChar, "")
	a, b := order(d.anchor, d.caret)
	if a == b && s == "" {
		return
	}
	st := d.styleID(d.styleAt(a))
	d.step(kind)
	d.typingOn = false
	if p := d.paras[a.Line]; p.object() && a == b { // beside a picture: a paragraph of its own
		at := a.Line
		if a.Col > 0 {
			at++
		}
		d.paras = slices.Insert(d.paras, at, richPara{})
		a = Pos{at, 0}
		b = a
		st = 0
	}
	pa := d.paras[a.Line]
	lines := strings.Split(s, "\n")
	frag := make([]richPara, len(lines))
	for i, l := range lines {
		frag[i] = d.plainPara(l, st, pa.block)
		frag[i].level = pa.level
		if pa.object() {
			frag[i].block = BlockText
		}
	}
	end := d.splice(a, b, frag)
	d.anchor, d.caret = end, end
}

// InsertText puts plain text in place of the selection, in the style of
// the text before it; "\n" starts a paragraph
func (d *RichDoc) InsertText(s string) { d.insert(s, stepOther) }

// InsertLink puts text linked to url in place of the selection
func (d *RichDoc) InsertLink(text, url string) {
	if text == "" {
		text = url
	}
	a, _ := order(d.anchor, d.caret)
	d.InsertText(text)
	d.merging = true
	d.mapStyles(a, d.caret, func(s RichStyle) RichStyle { s.Link = url; return s })
	d.merging = false
}

// InsertImage puts a picture in a paragraph of its own after the caret's;
// src is how ImageFor finds it (and the src of HTML), alt its words
func (d *RichDoc) InsertImage(src, alt string) {
	d.init()
	d.step(stepOther)
	a, b := order(d.anchor, d.caret)
	if a != b {
		d.splice(a, b, nil)
	}
	at := a.Line + 1
	if p := d.paras[a.Line]; p.text == "" && !p.object() {
		at = a.Line
		d.paras = slices.Delete(d.paras, at, at+1)
	}
	img := richPara{text: objChar, style: make([]uint16, len(objChar)), block: BlockImage, src: src, alt: alt}
	d.paras = slices.Insert(d.paras, at, img)
	if at+1 >= len(d.paras) {
		d.paras = append(d.paras, richPara{})
	}
	d.anchor, d.caret = Pos{at + 1, 0}, Pos{at + 1, 0}
	d.version++
}

// Delete deletes the text between a and b, as a step of the history
func (d *RichDoc) Delete(a, b Pos) {
	d.init()
	a, b = order(d.clamp(a), d.clamp(b))
	if a == b {
		return
	}
	d.step(stepOther)
	end := d.splice(a, b, nil)
	d.anchor, d.caret = end, end
}

// --- Styles ------------------------------------------------------------------------------

// mapStyles changes the style of each character of [a, b) by f, as a step
func (d *RichDoc) mapStyles(a, b Pos, f func(RichStyle) RichStyle) {
	a, b = order(d.clamp(a), d.clamp(b))
	if a == b {
		return
	}
	d.step(stepOther)
	for l := a.Line; l <= b.Line; l++ {
		p := d.paras[l]
		s, e := 0, len(p.text)
		if l == a.Line {
			s = a.Col
		}
		if l == b.Line {
			e = b.Col
		}
		if s >= e || p.object() {
			continue
		}
		ns := slices.Clone(p.style)
		for i := s; i < e; i++ {
			ns[i] = d.styleID(f(d.styles[p.style[i]]))
		}
		p.style = ns
		d.paras[l] = p
	}
	d.merging = false
	d.version++
}

// each calls f with the style of each character selected, until it
// returns false; with nothing selected, with the style typed at the caret
func (d *RichDoc) each(f func(RichStyle) bool) {
	d.init()
	a, b := order(d.anchor, d.caret)
	if a == b {
		f(d.styleAt(a))
		return
	}
	for l := a.Line; l <= b.Line; l++ {
		p := d.paras[l]
		s, e := 0, len(p.text)
		if l == a.Line {
			s = a.Col
		}
		if l == b.Line {
			e = b.Col
		}
		if p.object() {
			continue
		}
		for i := s; i < e; i++ {
			if !f(d.styles[p.style[i]]) {
				return
			}
		}
	}
}

// Has tells whether all the selection has the format; with nothing
// selected, whether what is typed at the caret gets it. A toolbar shows it.
func (d *RichDoc) Has(f Format) bool {
	all, any := true, false
	d.each(func(s RichStyle) bool {
		any = true
		all = all && s.Format&f == f
		return all
	})
	return all && any
}

// SetFormat adds the format to the selection or takes it away; with
// nothing selected, to what is typed next at the caret
func (d *RichDoc) SetFormat(f Format, on bool) {
	d.init()
	a, b := order(d.anchor, d.caret)
	set := func(s RichStyle) RichStyle {
		if on {
			s.Format |= f
		} else {
			s.Format &^= f
		}
		return s
	}
	if a == b {
		d.typing, d.typingOn, d.typingAt = set(d.styleAt(a)), true, a
		d.version++
		return
	}
	d.mapStyles(a, b, set)
}

// Toggle adds the format to the selection, or takes it away if all of it
// has it (Ctrl+B, Ctrl+I, Ctrl+U)
func (d *RichDoc) Toggle(f Format) { d.SetFormat(f, !d.Has(f)) }

// SetColor colours the selection (zero: the text's colour)
func (d *RichDoc) SetColor(col color.NRGBA) {
	a, b := order(d.anchor, d.caret)
	if a == b {
		s := d.styleAt(a)
		s.Color = col
		d.typing, d.typingOn, d.typingAt = s, true, a
		return
	}
	d.mapStyles(a, b, func(s RichStyle) RichStyle { s.Color = col; return s })
}

// ClearFormat takes the formats, links and colours off the selection
func (d *RichDoc) ClearFormat() {
	a, b := order(d.anchor, d.caret)
	if a == b {
		d.typing, d.typingOn, d.typingAt = RichStyle{}, true, a
		return
	}
	d.mapStyles(a, b, func(RichStyle) RichStyle { return RichStyle{} })
}

// Link is the address of the link at the caret, "" if none
func (d *RichDoc) Link() string {
	d.init()
	p := d.paras[d.caret.Line]
	c := d.caret.Col
	if c < len(p.text) && d.styles[p.style[c]].Link != "" {
		return d.styles[p.style[c]].Link
	}
	if c > 0 && c <= len(p.text) {
		return d.styles[p.style[c-1]].Link
	}
	return ""
}

// linkRange is the extent of the link at p
func (d *RichDoc) linkRange(p Pos, url string) (Pos, Pos) {
	para := d.paras[p.Line]
	s, e := p.Col, p.Col
	for s > 0 && d.styles[para.style[s-1]].Link == url {
		s--
	}
	for e < len(para.text) && d.styles[para.style[e]].Link == url {
		e++
	}
	return Pos{p.Line, s}, Pos{p.Line, e}
}

// SetLink links the selection to url ("" takes the link away); with
// nothing selected, the whole link at the caret, or else it puts url
// there as a link
func (d *RichDoc) SetLink(url string) {
	d.init()
	a, b := order(d.anchor, d.caret)
	if a == b {
		if old := d.Link(); old != "" {
			a, b = d.linkRange(a, old)
		} else if url != "" {
			d.InsertLink(url, url)
			return
		} else {
			return
		}
	}
	d.mapStyles(a, b, func(s RichStyle) RichStyle { s.Link = url; return s })
}

// --- Paragraphs -----------------------------------------------------------------------------

// Block is the kind of the caret's paragraph
func (d *RichDoc) Block() Block { d.init(); return d.paras[d.caret.Line].block }

// SetBlock makes the paragraphs of the selection of the kind (not the
// pictures)
func (d *RichDoc) SetBlock(b Block) {
	d.init()
	if b == BlockImage || b == BlockRule {
		return
	}
	x, y := order(d.anchor, d.caret)
	d.step(stepOther)
	for l := x.Line; l <= y.Line; l++ {
		if p := d.paras[l]; !p.object() {
			if p.block == BlockCode && b != BlockCode || p.block != BlockCode && b == BlockCode {
				p.style = make([]uint16, len(p.text)) // code has no formats
			}
			p.block = b
			if b != BlockBullet && b != BlockNumber && b != BlockQuote {
				p.level = 0
			}
			d.paras[l] = p
		}
	}
	d.merging = false
	d.version++
}

// ToggleBlock makes the paragraphs of the selection of the kind, or plain
// text if all are of it already: the buttons of lists and quotes
func (d *RichDoc) ToggleBlock(b Block) {
	d.init()
	x, y := order(d.anchor, d.caret)
	all := true
	for l := x.Line; l <= y.Line; l++ {
		all = all && (d.paras[l].block == b || d.paras[l].object())
	}
	if all {
		b = BlockText
	}
	d.SetBlock(b)
}

// Indent moves the items of lists and the quotes of the selection a level
// in (1) or out (-1)
func (d *RichDoc) Indent(by int) {
	d.init()
	x, y := order(d.anchor, d.caret)
	d.step(stepOther)
	for l := x.Line; l <= y.Line; l++ {
		p := d.paras[l]
		if p.block == BlockBullet || p.block == BlockNumber || p.block == BlockQuote {
			p.level = uint8(max(0, min(int(p.level)+by, 6)))
			d.paras[l] = p
		}
	}
	d.merging = false
	d.version++
}

// Level is the level of the caret's paragraph in its list or quote
func (d *RichDoc) Level() int { d.init(); return int(d.paras[d.caret.Line].level) }

// Append adds a paragraph of the kind made of parts (Bold, Italic, Mono as
// code, links and colours)
func (d *RichDoc) Append(b Block, parts ...TextPart) {
	d.init()
	p := richPara{block: b}
	for _, t := range parts {
		s := RichStyle{Link: t.Link, Color: t.Color}
		if t.Style&Bold != 0 {
			s.Format |= FormatBold
		}
		if t.Style&Italic != 0 {
			s.Format |= FormatItalic
		}
		if t.Style&Mono != 0 {
			s.Format |= FormatCode
		}
		txt := strings.ReplaceAll(strings.ReplaceAll(t.Text, "\n", " "), objChar, "")
		id := d.styleID(s)
		p.text += txt
		for range len(txt) {
			p.style = append(p.style, id)
		}
	}
	fresh := len(d.undo) == 0 && len(d.paras) == 1 && d.paras[0].text == "" && d.paras[0].block == BlockText
	d.step(stepOther)
	if fresh { // a new document: its empty paragraph is this one
		d.paras[0] = p
	} else {
		d.paras = append(d.paras, p)
	}
	d.merging = false
	d.version++
}

// AppendDoc adds the paragraphs of another document; quote: as a quote
// (a reply), a level deeper
func (d *RichDoc) AppendDoc(o *RichDoc, quote bool) {
	d.init()
	o.init()
	fresh := len(d.undo) == 0 && len(d.paras) == 1 && d.paras[0].text == ""
	d.step(stepOther)
	if fresh {
		d.paras = d.paras[:0]
	}
	for _, p := range o.paras {
		q := p
		q.style = make([]uint16, len(p.style))
		for i, k := range p.style {
			q.style[i] = d.styleID(o.styles[k])
		}
		if quote && !q.object() {
			if q.block == BlockQuote {
				q.level = min(q.level+1, 6)
			} else {
				prefix := ""
				switch q.block {
				case BlockBullet:
					prefix = "• "
				case BlockNumber:
					prefix = "– "
				}
				if prefix != "" {
					q.text = prefix + q.text
					q.style = concatStyle(make([]uint16, len(prefix)), q.style)
				}
				if q.block == BlockHeading || q.block == BlockSubheading {
					bold := slices.Clone(q.style)
					for i := range bold {
						s := d.styles[bold[i]]
						s.Format |= FormatBold
						bold[i] = d.styleID(s)
					}
					q.style = bold
				}
				q.block, q.level = BlockQuote, 0
			}
		}
		d.paras = append(d.paras, q)
	}
	if len(d.paras) == 0 {
		d.paras = []richPara{{}}
	}
	d.merging = false
	d.version++
}

// Parts are the pieces of the paragraph i in their styles, for a RichText
// (underlines and strikes are not shown there)
func (d *RichDoc) Parts(i int) []TextPart {
	d.init()
	if i < 0 || i >= len(d.paras) {
		return nil
	}
	var out []TextPart
	d.runs(i, func(s, e int, st RichStyle) {
		fs := FontStyle(0)
		if st.Format&FormatBold != 0 {
			fs |= Bold
		}
		if st.Format&FormatItalic != 0 {
			fs |= Italic
		}
		if st.Format&FormatCode != 0 {
			fs |= Mono
		}
		out = append(out, TextPart{Text: strings.ReplaceAll(d.paras[i].text[s:e], objChar, ""), Style: fs, Color: st.Color, Link: st.Link})
	})
	return out
}

// runs calls f with each piece of the paragraph of one style
func (d *RichDoc) runs(i int, f func(s, e int, st RichStyle)) {
	p := d.paras[i]
	for s := 0; s < len(p.text); {
		e := s + 1
		for e < len(p.text) && p.style[e] == p.style[s] {
			e++
		}
		f(s, e, d.styles[p.style[s]])
		s = e
	}
}

// --- Markdown ------------------------------------------------------------------------------

// numbers are the numbers of the items of numbered lists, 0 elsewhere
func (d *RichDoc) numbers() []int {
	out := make([]int, len(d.paras))
	var count [8]int
	for i, p := range d.paras {
		if p.block != BlockNumber {
			if p.block != BlockBullet {
				count = [8]int{}
			}
			continue
		}
		if p.br && i > 0 && d.paras[i-1].block == BlockNumber {
			continue
		}
		l := min(int(p.level), 7)
		count[l]++
		for k := l + 1; k < 8; k++ {
			count[k] = 0
		}
		out[i] = count[l]
	}
	return out
}

var mdEscape = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`, "~", `\~`)

// Markdown writes the document as Markdown, one paragraph a line:
// # headings, - and 1. lists, > quotes, **bold**, *italic*, ~~struck~~,
// `code`, [links](url); underlines and colours are lost
func (d *RichDoc) Markdown() string {
	d.init()
	var b strings.Builder
	nums := d.numbers()
	inCode := false
	for i, p := range d.paras {
		if inCode && p.block != BlockCode {
			b.WriteString("```\n")
			inCode = false
		}
		switch p.block {
		case BlockHeading:
			b.WriteString("# ")
		case BlockSubheading:
			b.WriteString("## ")
		case BlockBullet:
			b.WriteString(strings.Repeat("  ", int(p.level)) + "- ")
		case BlockNumber:
			b.WriteString(strings.Repeat("   ", int(p.level)) + strconv.Itoa(nums[i]) + ". ")
		case BlockQuote:
			b.WriteString(strings.Repeat("> ", int(p.level)+1))
		case BlockCode:
			if !inCode {
				b.WriteString("```\n")
				inCode = true
			}
			b.WriteString(p.text + "\n")
			continue
		case BlockRule:
			b.WriteString("---\n")
			continue
		case BlockImage:
			fmt.Fprintf(&b, "![%s](%s)\n", mdEscape.Replace(p.alt), p.src)
			continue
		}
		d.runs(i, func(s, e int, st RichStyle) {
			t := mdEscape.Replace(p.text[s:e])
			if st.Format&FormatCode != 0 {
				t = "`" + p.text[s:e] + "`"
			}
			lead, trail := len(t)-len(strings.TrimLeft(t, " ")), len(t)-len(strings.TrimRight(t, " "))
			core := strings.TrimSpace(t)
			if core == "" {
				b.WriteString(t)
				return
			}
			mark := ""
			if st.Format&FormatBold != 0 {
				mark += "**"
			}
			if st.Format&FormatItalic != 0 {
				mark += "*"
			}
			if st.Format&FormatStrike != 0 {
				mark += "~~"
			}
			core = mark + core + reverse(mark)
			if st.Link != "" {
				core = "[" + core + "](" + st.Link + ")"
			}
			b.WriteString(t[:lead] + core + t[len(t)-trail:])
		})
		b.WriteByte('\n')
	}
	if inCode {
		b.WriteString("```\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func reverse(s string) string {
	r := []byte(s)
	slices.Reverse(r)
	return string(r)
}

// SetMarkdown replaces the document by Markdown as Markdown writes it, one
// paragraph a line; the history starts anew
func (d *RichDoc) SetMarkdown(s string) {
	d.init()
	var ps []richPara
	code := false
	for _, l := range splitLines(s) {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			code = !code
			continue
		}
		if code {
			ps = append(ps, d.plainPara(l, 0, BlockCode))
			continue
		}
		t := strings.TrimLeft(l, " ")
		ind := len(l) - len(t)
		var p richPara
		switch {
		case t == "---" || t == "***":
			ps = append(ps, richPara{text: objChar, style: make([]uint16, len(objChar)), block: BlockRule})
			continue
		case strings.HasPrefix(t, "!["):
			if alt, src, ok := mdLink(t[1:]); ok && strings.HasSuffix(t, ")") {
				ps = append(ps, richPara{text: objChar, style: make([]uint16, len(objChar)), block: BlockImage, src: src, alt: mdUnescape(alt)})
				continue
			}
		case strings.HasPrefix(t, "## "), strings.HasPrefix(t, "### "):
			p.block, t = BlockSubheading, strings.TrimLeft(t, "# ")
		case strings.HasPrefix(t, "# "):
			p.block, t = BlockHeading, t[2:]
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "+ "):
			p.block, p.level, t = BlockBullet, uint8(min(ind/2, 6)), t[2:]
		case strings.HasPrefix(t, ">"):
			n := 0
			for strings.HasPrefix(t, ">") {
				n++
				t = strings.TrimPrefix(strings.TrimPrefix(t, ">"), " ")
			}
			p.block, p.level = BlockQuote, uint8(min(n-1, 6))
		default:
			if k := strings.Index(t, ". "); k > 0 && k < 4 {
				if _, err := strconv.Atoi(t[:k]); err == nil {
					p.block, p.level, t = BlockNumber, uint8(min(ind/3, 6)), t[k+2:]
				}
			}
		}
		d.mdInline(&p, t)
		ps = append(ps, p)
	}
	d.reset(ps)
}

func mdUnescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// mdLink reads "[text](url)" at the start of s
func mdLink(s string) (text, url string, ok bool) {
	if !strings.HasPrefix(s, "[") {
		return
	}
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				if i+1 < len(s) && s[i+1] == '(' {
					if e := strings.IndexByte(s[i+2:], ')'); e >= 0 {
						return s[1:i], s[i+2 : i+2+e], true
					}
				}
				return
			}
		}
	}
	return
}

// mdInline adds the text with its marks to p
func (d *RichDoc) mdInline(p *richPara, s string) {
	var f Format
	link := ""
	add := func(t string) {
		id := d.styleID(RichStyle{Format: f, Link: link})
		p.text += t
		for range len(t) {
			p.style = append(p.style, id)
		}
	}
	for i := 0; i < len(s); {
		rest := s[i:]
		switch {
		case rest[0] == '\\' && len(rest) > 1:
			add(rest[1:2])
			i += 2
			continue
		case rest[0] == '`':
			if e := strings.IndexByte(rest[1:], '`'); e >= 0 {
				f0 := f
				f |= FormatCode
				add(rest[1 : 1+e])
				f = f0
				i += e + 2
				continue
			}
		case strings.HasPrefix(rest, "**"):
			f ^= FormatBold
			i += 2
			continue
		case strings.HasPrefix(rest, "~~"):
			f ^= FormatStrike
			i += 2
			continue
		case rest[0] == '*' || rest[0] == '_' && (f&FormatItalic != 0 || i == 0 || s[i-1] == ' '):
			f ^= FormatItalic
			i++
			continue
		case rest[0] == '[' && link == "":
			if text, url, ok := mdLink(rest); ok {
				link = url
				d.mdInline(p, text)
				link = ""
				i += len(text) + len(url) + 4
				continue
			}
		}
		_, n := utf8.DecodeRuneInString(rest)
		add(rest[:n])
		i += n
	}
}

// --- HTML --------------------------------------------------------------------------------------

// HTML writes the document as HTML for a mail: <p>, <h1>, <h2>, <ul>,
// <ol>, <blockquote>, <pre>, <hr>, <img>; <b>, <i>, <u>, <s>, <code>,
// <a href>, <span style="color">
func (d *RichDoc) HTML() string {
	d.init()
	var b strings.Builder
	type list struct {
		tag   string
		level int
	}
	var lists []list
	closeLists := func(level int) {
		for len(lists) > 0 && lists[len(lists)-1].level >= level {
			b.WriteString("</li></" + lists[len(lists)-1].tag + ">")
			lists = lists[:len(lists)-1]
		}
	}
	quote := -1
	inCode := false
	for i, p := range d.paras {
		if inCode && p.block != BlockCode {
			b.WriteString("</pre>")
			inCode = false
		}
		if p.block != BlockBullet && p.block != BlockNumber {
			closeLists(0)
		}
		ql := -1
		if p.block == BlockQuote {
			ql = int(p.level)
		}
		for quote > ql {
			b.WriteString("</blockquote>")
			quote--
		}
		for quote < ql {
			b.WriteString(`<blockquote>`)
			quote++
		}
		switch p.block {
		case BlockBullet, BlockNumber:
			tag := "ul"
			if p.block == BlockNumber {
				tag = "ol"
			}
			lv := int(p.level)
			closeLists(lv + 1)
			if k := len(lists); k > 0 && lists[k-1].level == lv && lists[k-1].tag != tag {
				closeLists(lv)
			}
			if k := len(lists); k > 0 && lists[k-1].level == lv && p.br && d.paras[i-1].block == p.block {
				b.WriteString("<br>")
			} else if k := len(lists); k > 0 && lists[k-1].level == lv {
				b.WriteString("</li><li>")
			} else {
				for len(lists) == 0 && lv > 0 || len(lists) > 0 && lists[len(lists)-1].level < lv-1 {
					lists = append(lists, list{tag, len(lists)})
					b.WriteString("<" + tag + "><li>")
				}
				lists = append(lists, list{tag, lv})
				b.WriteString("<" + tag + "><li>")
			}
			d.htmlRuns(&b, i)
			continue
		case BlockCode:
			if !inCode {
				b.WriteString("<pre>")
				inCode = true
			} else {
				b.WriteString("\n")
			}
			b.WriteString(html.EscapeString(p.text))
			continue
		case BlockRule:
			b.WriteString("<hr>")
			continue
		case BlockImage:
			fmt.Fprintf(&b, `<p><img src="%s" alt="%s"></p>`, html.EscapeString(p.src), html.EscapeString(p.alt))
			continue
		}
		tag := "p"
		switch p.block {
		case BlockHeading:
			tag = "h1"
		case BlockSubheading:
			tag = "h2"
		case BlockQuote:
			tag = "div"
		}
		contPrev := p.br && i > 0 && d.paras[i-1].block == p.block
		contNext := i+1 < len(d.paras) && d.paras[i+1].br && d.paras[i+1].block == p.block
		if contPrev {
			b.WriteString("<br>")
		} else {
			b.WriteString("<" + tag + ">")
		}
		if p.text == "" && !contPrev && !contNext {
			b.WriteString("<br>")
		}
		d.htmlRuns(&b, i)
		if !contNext {
			b.WriteString("</" + tag + ">")
		}
	}
	if inCode {
		b.WriteString("</pre>")
	}
	closeLists(0)
	for ; quote >= 0; quote-- {
		b.WriteString("</blockquote>")
	}
	return b.String()
}

func (d *RichDoc) htmlRuns(b *strings.Builder, i int) {
	d.runs(i, func(s, e int, st RichStyle) {
		t := html.EscapeString(d.paras[i].text[s:e])
		var open, close []string
		tag := func(o, c string) {
			open = append(open, o)
			close = append([]string{c}, close...)
		}
		if st.Link != "" {
			tag(`<a href="`+html.EscapeString(st.Link)+`">`, "</a>")
		}
		if st.Color.A > 0 {
			tag(fmt.Sprintf(`<span style="color:#%02x%02x%02x">`, st.Color.R, st.Color.G, st.Color.B), "</span>")
		}
		for _, f := range []struct {
			f    Format
			o, c string
		}{{FormatBold, "<b>", "</b>"}, {FormatItalic, "<i>", "</i>"}, {FormatUnderline, "<u>", "</u>"},
			{FormatStrike, "<s>", "</s>"}, {FormatCode, "<code>", "</code>"}} {
			if st.Format&f.f != 0 {
				tag(f.o, f.c)
			}
		}
		b.WriteString(strings.Join(open, "") + t + strings.Join(close, ""))
	})
}

// SetHTML replaces the document by HTML, as mails have it: the paragraphs
// and the styles RichDoc knows are kept, the rest is read as text; the
// history starts anew
func (d *RichDoc) SetHTML(s string) {
	d.init()
	r := htmlReader{d: d}
	r.read(s)
	d.reset(r.out)
}

type htmlReader struct {
	d      *RichDoc
	out    []richPara
	cur    richPara
	open   bool // cur has been started (by a <br> or text)
	styles []RichStyle
	tags   []string // the inline tags open, with styles
	lists  []string
	quote  int
	pre    int
	skip   int // in <style>, <script>, <head>
	block  Block
}

func (r *htmlReader) style() RichStyle {
	if len(r.styles) == 0 {
		return RichStyle{}
	}
	return r.styles[len(r.styles)-1]
}

// flush ends the paragraph; force: even an empty one
func (r *htmlReader) flush(force bool) {
	if r.open || force {
		p := r.cur
		p.text = strings.TrimRight(p.text, " ")
		p.style = p.style[:len(p.text)]
		r.out = append(r.out, p)
	}
	r.cur, r.open = richPara{}, false
	r.cur.block, r.cur.level = r.kind()
}

// kind is the kind of a paragraph started here
func (r *htmlReader) kind() (Block, uint8) {
	switch {
	case r.pre > 0:
		return BlockCode, 0
	case r.quote > 0:
		return BlockQuote, uint8(min(r.quote-1, 6))
	case r.block != BlockText:
		return r.block, 0
	case len(r.lists) > 0:
		b := BlockBullet
		if r.lists[len(r.lists)-1] == "ol" {
			b = BlockNumber
		}
		return b, uint8(min(len(r.lists)-1, 6))
	}
	return BlockText, 0
}

func (r *htmlReader) text(t string) {
	if r.skip > 0 {
		return
	}
	t = strings.ReplaceAll(html.UnescapeString(t), objChar, "")
	if r.pre > 0 {
		for k, l := range strings.Split(t, "\n") {
			if k > 0 {
				r.flush(true)
			}
			r.add(l)
		}
		return
	}
	isSpace := func(r rune) bool { return r == ' ' || r == '\n' || r == '\t' || r == '\r' || r == '\f' }
	words := strings.FieldsFunc(t, isSpace)
	if t == "" {
		return
	}
	first, _ := utf8.DecodeRuneInString(t)
	last, _ := utf8.DecodeLastRuneInString(t)
	space := func() {
		if r.cur.text != "" && !strings.HasSuffix(r.cur.text, " ") {
			r.add(" ")
		}
	}
	if isSpace(first) {
		space()
	}
	for k, w := range words {
		if k > 0 {
			space()
		}
		r.add(strings.ReplaceAll(w, "\u00a0", " "))
	}
	if isSpace(last) && len(words) > 0 {
		space()
	}
}

func (r *htmlReader) add(t string) {
	if t == "" {
		return
	}
	if !r.open {
		r.cur.block, r.cur.level = r.kind()
		r.open = true
	}
	id := r.d.styleID(r.style())
	r.cur.text += t
	for range len(t) {
		r.cur.style = append(r.cur.style, id)
	}
}

func (r *htmlReader) read(s string) {
	r.cur.block, r.cur.level = r.kind()
	for len(s) > 0 {
		lt := strings.IndexByte(s, '<')
		if lt < 0 {
			r.text(s)
			break
		}
		if lt > 0 {
			r.text(s[:lt])
			s = s[lt:]
		}
		if strings.HasPrefix(s, "<!--") {
			e := strings.Index(s, "-->")
			if e < 0 {
				break
			}
			s = s[e+3:]
			continue
		}
		gt := strings.IndexByte(s, '>')
		if gt < 0 {
			r.text(s)
			break
		}
		r.tag(s[1:gt])
		s = s[gt+1:]
	}
	r.flush(false)
	// no empty paragraphs at the ends
	for len(r.out) > 1 && r.out[len(r.out)-1].text == "" {
		r.out = r.out[:len(r.out)-1]
	}
}

// attr is the value of an attribute of a tag
func attr(tag, name string) string {
	low := strings.ToLower(tag)
	for at := 0; ; {
		k := strings.Index(low[at:], name+"=")
		if k < 0 {
			return ""
		}
		k += at
		if k > 0 && low[k-1] != ' ' && low[k-1] != '\t' && low[k-1] != '\n' {
			at = k + 1
			continue
		}
		v := tag[k+len(name)+1:]
		if v == "" {
			return ""
		}
		switch v[0] {
		case '"', '\'':
			if e := strings.IndexByte(v[1:], v[0]); e >= 0 {
				return html.UnescapeString(v[1 : 1+e])
			}
			return html.UnescapeString(v[1:])
		}
		if e := strings.IndexAny(v, " \t\n/"); e >= 0 {
			v = v[:e]
		}
		return html.UnescapeString(v)
	}
}

// cssColor reads "color: #rgb", "#rrggbb" or "rgb(r, g, b)" of a style
func cssColor(style string) (color.NRGBA, bool) {
	for _, decl := range strings.Split(style, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok || strings.TrimSpace(strings.ToLower(k)) != "color" {
			continue
		}
		return parseColor(strings.TrimSpace(v))
	}
	return color.NRGBA{}, false
}

func parseColor(v string) (color.NRGBA, bool) {
	v = strings.ToLower(v)
	if strings.HasPrefix(v, "#") {
		h := v[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if n, err := strconv.ParseUint(h, 16, 32); err == nil && len(h) == 6 {
			return color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, true
		}
	}
	if strings.HasPrefix(v, "rgb(") && strings.HasSuffix(v, ")") {
		f := strings.Split(v[4:len(v)-1], ",")
		if len(f) == 3 {
			var c [3]uint8
			for i := range f {
				n, err := strconv.Atoi(strings.TrimSpace(f[i]))
				if err != nil {
					return color.NRGBA{}, false
				}
				c[i] = uint8(max(0, min(n, 255)))
			}
			return color.NRGBA{c[0], c[1], c[2], 255}, true
		}
	}
	return color.NRGBA{}, false
}

func (r *htmlReader) tag(t string) {
	t = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(t), "/"))
	closing := strings.HasPrefix(t, "/")
	t = strings.TrimPrefix(t, "/")
	name := t
	if k := strings.IndexAny(t, " \t\n"); k >= 0 {
		name = t[:k]
	}
	name = strings.ToLower(name)
	switch name {
	case "style", "script", "head", "title":
		if closing {
			r.skip = max(0, r.skip-1)
		} else {
			r.skip++
		}
		return
	}
	if r.skip > 0 {
		return
	}
	inline := func(s RichStyle) {
		if closing {
			for k := len(r.tags) - 1; k >= 0; k-- {
				if r.tags[k] == name {
					r.tags, r.styles = r.tags[:k], r.styles[:k]
					break
				}
			}
			return
		}
		r.tags, r.styles = append(r.tags, name), append(r.styles, s)
	}
	cur := r.style()
	switch name {
	case "b", "strong":
		cur.Format |= FormatBold
		inline(cur)
	case "i", "em", "cite":
		cur.Format |= FormatItalic
		inline(cur)
	case "u", "ins":
		cur.Format |= FormatUnderline
		inline(cur)
	case "s", "strike", "del":
		cur.Format |= FormatStrike
		inline(cur)
	case "code", "tt", "kbd":
		cur.Format |= FormatCode
		inline(cur)
	case "a":
		if href := attr(t, "href"); href != "" {
			cur.Link = href
		}
		inline(cur)
	case "span", "font":
		if col, ok := cssColor(attr(t, "style")); ok {
			cur.Color = col
		} else if col, ok := parseColor(attr(t, "color")); ok {
			cur.Color = col
		}
		inline(cur)
	case "br":
		r.flush(true)
		r.cur.br = true
	case "hr":
		r.flush(false)
		r.out = append(r.out, richPara{text: objChar, style: make([]uint16, len(objChar)), block: BlockRule})
	case "img":
		r.flush(false)
		r.out = append(r.out, richPara{text: objChar, style: make([]uint16, len(objChar)), block: BlockImage,
			src: attr(t, "src"), alt: attr(t, "alt")})
	case "p", "div", "tr", "table", "section", "article", "header", "footer", "center", "dd", "dt":
		r.flush(false)
	case "h1", "h2", "h3", "h4", "h5", "h6":
		r.flush(false)
		r.block = BlockText
		if !closing {
			r.block = BlockSubheading
			if name == "h1" {
				r.block = BlockHeading
			}
		}
		r.cur.block, r.cur.level = r.kind()
	case "li":
		r.flush(false)
		if !closing && r.quote > 0 {
			r.add("• ")
		}
	case "ul", "ol":
		r.flush(false)
		if closing {
			if len(r.lists) > 0 {
				r.lists = r.lists[:len(r.lists)-1]
			}
		} else {
			r.lists = append(r.lists, name)
		}
		r.cur.block, r.cur.level = r.kind()
	case "blockquote":
		r.flush(false)
		if closing {
			r.quote = max(0, r.quote-1)
		} else {
			r.quote++
		}
		r.cur.block, r.cur.level = r.kind()
	case "pre":
		r.flush(false)
		if closing {
			r.pre = max(0, r.pre-1)
		} else {
			r.pre++
		}
		r.cur.block, r.cur.level = r.kind()
	case "td", "th":
		if closing && r.cur.text != "" && !strings.HasSuffix(r.cur.text, " ") {
			r.add(" ")
		}
	}
}
