package ui

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/randstev/vgoui/internal/platform"
)

// Span colours a part of a line: bytes [From, To) of it
type Span struct {
	From, To int
	Color    color.NRGBA // zero: the theme's text
	Style    FontStyle   // added to the editor's font (Bold, Italic)
}

// EditorOptions set up an Editor
type EditorOptions struct {
	LineNumbers bool
	ReadOnly    bool
	TabSize     int  // the columns of a tab stop; 0: 4
	TabChars    bool // Tab inserts "\t" (else spaces up to the next stop)
	CurrentLine bool // a band under the caret's line
	// Highlight colours a line; it is called for the visible lines only
	Highlight func(line int, text string) []Span
	Font      FontStyle // added to Mono, the editor's family
	FontSize  float64
	// Wrap breaks long lines at the editor's width, after spaces; there is
	// no horizontal scrolling then
	Wrap bool
	// NoContextMenu leaves the right press to the program's ContextMenu
	NoContextMenu bool
	// Proportional shows the text in the interface's font, not in Mono
	Proportional bool
	// Language colours the code (when Highlight is nil); see LanguageFor
	Language *Language
	// Folding shows the arrows that fold the indented parts, by the line numbers
	Folding bool
	// AutoClose types the closing bracket or quote with the opening one
	AutoClose bool
	// MatchBrackets marks the bracket that pairs with the one at the caret
	MatchBrackets bool
	// Occurrences marks the other places of the word selected
	Occurrences bool
	// Ligatures joins signs as the font has them: -> != <= ===
	Ligatures bool

	noTab bool // Tab moves the focus
}

type editorState struct {
	scrollX, scrollY float64
	wantX            float64 // the x Up and Down keep; < 0 none
	drag             int     // 1 text, 2 words, 3 lines, 4 vertical bar, 5 horizontal bar
	dragFrom         Pos     // a word or line drag: the start of the first one
	dragTo           Pos
	grab             int
	off0             float64
	maxW             float64 // the widest line seen so far
	lastVer          int
	lastCaret        Pos
	rows             edRows
	view             editorView
}

// edRow is a row the editor shows: the bytes [s, e) of a line
type edRow struct {
	line  int
	s, e  int
	text  string // the whole line
	spans []Span // of the whole line
	last  bool   // the line's last row
	fold  uint8  // 1: a part folds under it, 2: folded
}

// editorView is what the editor recorded for painting: the visible lines
type editorView struct {
	first    int // the first row shown
	rows     []edRow
	total    int // lines
	rowsN    int // rows
	numbersW int
	lh       int
	scrollX  float64
	scrollY  float64
	content  image.Point
	anchor   Pos
	caret    Pos
	opts     EditorOptions
	font     fontSpec
	readOnly bool
	doc      *TextDoc
	sels     []Sel // of the other carets
	brA, brB Pos   // the brackets that pair
	brOK     bool
	occ      string // the word whose places are marked
}

// foldColW is the width of the arrows that fold
const foldColW = 14

// edGeom is the geometry of an editor in its box
type edGeom struct {
	r                  image.Rectangle
	text               image.Rectangle // where the text is drawn
	numbers            image.Rectangle
	vbar, hbar         image.Rectangle
	lh                 int
	contentW, contentH int
}

func (c *Ctx) editorGeom(r image.Rectangle, lines, rows int, o *EditorOptions, f fontSpec, maxW float64) edGeom {
	g := edGeom{r: r, lh: c.lineHf(f) + 2}
	in := r.Inset(1)
	if o.LineNumbers || o.Folding {
		w := 0
		if o.LineNumbers {
			digits := max(3, len(strconv.Itoa(lines)))
			w = c.textWf(strings.Repeat("0", digits), f) + 16
		}
		if o.Folding {
			w += foldColW
		}
		g.numbers = image.Rect(in.Min.X, in.Min.Y, in.Min.X+w, in.Max.Y)
		in.Min.X += w
	}
	in.Min.X += 4
	bar := c.theme.ScrollBarSize
	g.contentH = rows * g.lh
	g.contentW = int(maxW) + 24
	needV := g.contentH > in.Dy() || o.Wrap // the width to wrap at does not change with the rows
	needH := g.contentW > in.Dx()-bar*b2i(needV) && !o.Wrap
	needV = needV || needH && g.contentH > in.Dy()-bar
	if needV {
		g.vbar = image.Rect(in.Max.X-bar, in.Min.Y, in.Max.X, in.Max.Y)
		in.Max.X -= bar
	}
	if needH {
		g.hbar = image.Rect(in.Min.X-4, in.Max.Y-bar, in.Max.X, in.Max.Y)
		in.Max.Y -= bar
		g.vbar.Max.Y -= bar * b2i(needV)
		g.numbers.Max.Y -= bar
	}
	g.text = in
	return g
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// expandTabs turns tabs into spaces up to the stops; m maps each byte
// offset of s to the offset in the result (nil when s has no tab)
func expandTabs(s string, ts int) (string, []int) {
	if strings.IndexByte(s, '\t') < 0 {
		return s, nil
	}
	var b strings.Builder
	m := make([]int, len(s)+1)
	col := 0
	for i := 0; i < len(s); {
		m[i] = b.Len()
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == '\t' {
			k := ts - col%ts
			b.WriteString(strings.Repeat(" ", k))
			col += k
		} else {
			b.WriteString(s[i : i+n])
			col++
		}
		for j := 1; j < n; j++ {
			m[i+j] = b.Len()
		}
		i += n
	}
	m[len(s)] = b.Len()
	return b.String(), m
}

// lineXs are the rune boundaries of a line (bytes of the line) and their
// x; the last few lines asked are kept
func (c *Ctx) lineXs(line string, ts int, f fontSpec) ([]int, []float64) {
	k := lineXsKey{line, ts, f, c.scale}
	for i := range c.xsCache {
		if e := &c.xsCache[i]; e.key == k && e.offs != nil {
			return e.offs, e.xs
		}
	}
	offs, xs := c.lineXsNew(line, ts, f, false)
	c.xsCache[c.xsNext] = lineXsEntry{k, offs, xs}
	c.xsNext = (c.xsNext + 1) % len(c.xsCache)
	return offs, xs
}

type lineXsKey struct {
	line  string
	ts    int
	f     fontSpec
	scale float64
}

type lineXsEntry struct {
	key  lineXsKey
	offs []int
	xs   []float64
}

func (c *Ctx) lineXsNew(line string, ts int, f fontSpec, logical bool) ([]int, []float64) {
	disp, m := expandTabs(line, ts)
	runeX := c.runeX
	if logical && hasRTL(disp) {
		runeX = c.logicalX
	}
	dOffs, dXs := runeX(disp, f)
	if m == nil {
		return dOffs, dXs
	}
	xOf := make([]float64, len(disp)+1)
	for k, o := range dOffs {
		xOf[o] = dXs[k]
	}
	offs := make([]int, 0, len(line)+1)
	xs := make([]float64, 0, len(line)+1)
	for i := range line {
		offs = append(offs, i)
		xs = append(xs, xOf[m[i]])
	}
	offs = append(offs, len(line))
	xs = append(xs, xOf[m[len(line)]])
	return offs, xs
}

func (c *Ctx) colX(line string, col, ts int, f fontSpec) float64 {
	offs, xs := c.lineXs(line, ts, f)
	for k, o := range offs {
		if o >= col {
			return xs[k]
		}
	}
	return xs[len(xs)-1]
}

// Editor shows and edits a multi-line text; true when the text changed.
// The document belongs to the program, which may change it between
// passes (load a file, find, replace): the editor follows.
func (c *Ctx) Editor(id string, d *TextDoc, o *EditorOptions) bool {
	if o == nil {
		o = &EditorOptions{}
	}
	ts := o.TabSize
	if ts <= 0 {
		ts = 4
	}
	lines, submit := c.nx.lines, c.nx.submit
	i := c.add(kEditor, id, fHover|fFocus|fWheel|fText|fClip)
	nid := c.rec.nodes[i].id
	st := state[editorState](c, nid)
	f := fontSpec{Mono | o.Font, c.theme.FontSize}
	if o.Proportional {
		f.style = o.Font &^ Mono
	}
	if o.FontSize > 0 {
		f.size = o.FontSize
	}
	if n := &c.rec.nodes[i]; n.fsize > 0 {
		f.size = n.fsize
	}
	focused := c.focus == nid
	ver0 := d.Version()
	moved := false           // the caret moved by the user: it is kept in view
	unfoldCarets := func() { // no caret in a folded part
		if len(d.folds) > 0 {
			if h := d.hidden(); h != nil {
				for _, sl := range d.Selections() {
					if l := sl.Caret.Line; l < len(h) && h[l] {
						d.unfoldAt(l)
					}
				}
			}
		}
	}
	unfoldCarets()

	p := c.prev(nid)
	var g edGeom
	rows := &st.rows
	geom := func() {
		if p == nil {
			c.updateRows(rows, d, false, 0, ts, f)
			return
		}
		g = c.editorGeom(p.r, d.Lines(), d.Lines(), o, f, st.maxW)
		c.updateRows(rows, d, o.Wrap, g.text.Dx()-2, ts, f)
		g = c.editorGeom(p.r, d.Lines(), rows.total(), o, f, st.maxW)
	}
	geom()
	if p == nil && o.Wrap {
		c.again = true // the width to wrap at comes with the layout
	}
	page := max(1, g.text.Dy()/max(g.lh, 1)-1)
	// rowX is the x of a position from the start of its row
	rowX := func(at Pos) float64 {
		line := d.Line(at.Line)
		st := rows.rowsOf(at.Line)
		k := rows.rowOf(at) - rows.lineRow(at.Line)
		s, e := st[k], len(line)
		if k+1 < len(st) {
			e = st[k+1]
		}
		return c.rowColX(line, s, e, at.Col, ts, f)
	}
	// rowPos is the position of a row nearest to the x from its start
	rowPos := func(row int, x float64) Pos {
		l, k := rows.at(row)
		line := d.Line(l)
		s, e := rows.span(line, l, k)
		col := c.colAtIn(line, x, s, e, ts, f)
		if k+1 < len(rows.rowsOf(l)) && e > s {
			col = min(col, prevRune(line, e)) // the end of a wrapped row is the next row's start
		}
		return Pos{l, col}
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
	lineOf := func(l int) string { return d.Line(l) }
	editable := !o.ReadOnly

	// --- keys -------------------------------------------------------------
	if focused && c.ev.kind == evChar && editable && !c.ev.mods.Ctrl && !c.ev.mods.Cmd {
		ch := c.ev.ch
		switch {
		case len(d.extra) > 0:
			d.editAll(stepType, func(_ int, sl Sel) (Pos, Pos, string) {
				a, b := order(sl.Anchor, sl.Caret)
				return a, b, string(ch)
			})
		case o.AutoClose && c.autoClose(d, ch):
		default:
			a, b := order(d.anchor, d.caret)
			d.edit(a, b, string(ch), stepType)
		}
		c.ev.used, moved = true, true
	}
	if focused && c.ev.kind == evKey && !c.ev.used && c.ev.key == platform.KeyEnter && (o.noTab || submit) {
		m := c.ev.mods
		if submit && !m.Shift && noMods(m) || o.noTab && (m.Ctrl || m.Cmd) && !m.Shift && !m.Alt {
			c.submitted, c.ev.used = nid, true
		}
	}
	if focused && c.ev.kind == evKey && !c.ev.used {
		if c.editorKeys(d, o, ts, editable, rowX, rowPos, rows) {
			c.ev.used, moved = true, true
			c.showCaret()
		}
	}
	if focused && c.ev.kind == evKey && !c.ev.used {
		k, m := c.ev.key, c.ev.mods
		sh, mod := m.Shift, isMod(m)
		car := d.caret
		a, b := order(d.anchor, d.caret)
		used := true
		keepX := false
		k = arrowKey(k, lineOf(car.Line), car.Col)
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
			if mod && (k == platform.KeyArrowUp || k == platform.KeyArrowDown) { // scroll without moving
				st.scrollY += float64(g.lh) * float64(map[bool]int{true: -1, false: 1}[k == platform.KeyArrowUp])
				break
			}
			if st.wantX < 0 {
				st.wantX = rowX(car)
			}
			dl := 1
			switch k {
			case platform.KeyArrowUp:
				dl = -1
			case platform.KeyPageUp:
				dl = -page
				st.scrollY -= float64(page * g.lh)
			case platform.KeyPageDown:
				dl = page
				st.scrollY += float64(page * g.lh)
			}
			cur := rows.rowOf(car)
			nr := max(0, min(rows.total()-1, cur+dl))
			to := rowPos(nr, st.wantX)
			if nr == cur && dl < 0 {
				to = Pos{}
			} else if nr == cur && dl > 0 {
				to = d.End()
			}
			if to == car && d.anchor == d.caret && !sh && len(d.extra) == 0 && dl*dl == 1 {
				used = false // nowhere to go (an empty field): the program may use the key
				break
			}
			move(to, sh)
			keepX = true
		case k == platform.KeyHome:
			if mod {
				move(Pos{}, sh)
			} else { // the indentation first, then the line's start
				ind := len(leadingSpace(lineOf(car.Line)))
				col := ind
				if car.Col == ind {
					col = 0
				}
				move(Pos{car.Line, col}, sh)
			}
		case k == platform.KeyEnd:
			if mod {
				move(d.End(), sh)
			} else {
				move(Pos{car.Line, len(lineOf(car.Line))}, sh)
			}
		case k == platform.KeyA && mod:
			d.Select(Pos{}, d.End())
		case (k == platform.KeyC || k == platform.KeyInsert) && mod:
			if a != b {
				platform.ClipboardSetText(d.Range(a, b))
			}
		case k == platform.KeyX && mod:
			if a != b {
				platform.ClipboardSetText(d.Range(a, b))
				if editable {
					d.edit(a, b, "", stepOther)
					moved = true
				}
			}
		case (k == platform.KeyV && mod || k == platform.KeyInsert && sh) && editable:
			if s, err := platform.ClipboardGetText(); err == nil && s != "" {
				d.edit(a, b, s, stepOther)
				moved = true
			}
		case k == platform.KeyZ && mod && !sh && editable:
			d.Undo()
			moved = true
		case (k == platform.KeyY && mod || k == platform.KeyZ && mod && sh) && editable:
			d.Redo()
			moved = true
		case k == platform.KeyBackspace && editable:
			if a == b {
				if macLine(m) && car.Col > 0 {
					a = Pos{car.Line, 0}
				} else if mod || m.Alt {
					a = d.wordLeft(car)
				} else {
					a = d.runeLeft(car)
				}
			}
			d.edit(a, b, "", stepDelete)
			moved = true
		case k == platform.KeyDelete && editable:
			if a == b {
				if mod || m.Alt {
					b = d.wordRight(car)
				} else {
					b = d.runeRight(car)
				}
			}
			d.edit(a, b, "", stepDelete)
			moved = true
		case k == platform.KeyEnter && editable && !mod:
			ind := leadingSpace(lineOf(a.Line))
			ind = ind[:min(len(ind), a.Col)]
			d.edit(a, b, "\n"+ind, stepOther)
			moved = true
		case k == platform.KeyTab && editable && !mod && !o.noTab:
			if a.Line != b.Line || sh {
				c.indentLines(d, a, b, ts, sh, o.TabChars)
			} else if o.TabChars {
				d.edit(a, b, "\t", stepType)
			} else {
				disp, _ := expandTabs(lineOf(a.Line)[:a.Col], ts)
				n := ts - utf8.RuneCountInString(disp)%ts
				d.edit(a, b, strings.Repeat(" ", n), stepType)
			}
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
			if k != platform.KeyBackspace && k != platform.KeyDelete && k != platform.KeyTab {
				d.BreakGroup()
			}
		}
	}

	// --- the mouse ----------------------------------------------------------
	if p != nil {
		posAt := func(pt image.Point) Pos {
			row := int(math.Floor((float64(pt.Y-g.text.Min.Y) + st.scrollY) / float64(g.lh)))
			row = max(0, min(rows.total()-1, row))
			return rowPos(row, float64(pt.X-g.text.Min.X)+st.scrollX)
		}
		switch c.ev.kind {
		case evWheel:
			if c.wheelTarget == nid && !c.ev.used {
				if c.ev.mods.Shift {
					dx, dy := c.wheelBy(3 * float64(c.textWf("0", f)))
					st.scrollX -= dx + dy
				} else {
					dx, _ := c.wheelBy(3 * float64(c.textWf("0", f)))
					_, dy := c.wheelBy(3 * float64(g.lh))
					st.scrollX -= dx
					st.scrollY -= dy
				}
				c.ev.used = true
			}
		case evDown:
			if c.active == nid && c.ev.btn == platform.MouseButtonLeft {
				pt := c.ptr
				switch {
				case pt.In(g.vbar):
					y0, y1 := scrollThumb(g.vbar, g.contentH, st.scrollY)
					switch {
					case pt.Y < y0:
						st.scrollY -= float64(g.text.Dy())
					case pt.Y >= y1:
						st.scrollY += float64(g.text.Dy())
					default:
						st.drag, st.grab, st.off0 = 4, pt.Y, st.scrollY
					}
				case pt.In(g.hbar):
					st.drag, st.grab, st.off0 = 5, pt.X, st.scrollX
				case pt.In(g.numbers) && o.Folding && pt.X >= g.numbers.Max.X-foldColW:
					if l := posAt(pt).Line; d.FoldEnd(l) > l {
						d.Fold(l, !d.Folded(l))
						d.caretsOutOfFold(l)
					}
				case pt.In(g.numbers):
					l := posAt(pt).Line
					st.dragFrom, st.dragTo = Pos{l, 0}, d.clamp(Pos{l + 1, 0})
					if st.dragTo.Line == l {
						st.dragTo = Pos{l, len(lineOf(l))}
					}
					d.Select(st.dragFrom, st.dragTo)
					st.drag = 3
				case c.ev.mods.Alt && !c.ev.dbl && !c.ev.mods.Shift:
					d.AddCaret(posAt(pt)) // one more caret
					c.showCaret()
				default:
					at := posAt(pt)
					if c.ev.dbl {
						wa, wb := wordBounds(lineOf(at.Line), at.Col)
						st.dragFrom, st.dragTo = Pos{at.Line, wa}, Pos{at.Line, wb}
						d.Select(st.dragFrom, st.dragTo)
						st.drag = 2
					} else {
						d.Select(map[bool]Pos{true: d.anchor, false: at}[c.ev.mods.Shift], at)
						st.drag = 1
					}
					st.wantX = -1
					c.showCaret()
				}
				d.BreakGroup()
			}
		case evMove:
			if c.active == nid {
				pt := c.ptr
				switch st.drag {
				case 1:
					d.Select(d.anchor, posAt(pt))
					moved = true
				case 2, 3:
					at := posAt(pt)
					var wa, wb Pos
					if st.drag == 2 {
						x, y := wordBounds(lineOf(at.Line), at.Col)
						wa, wb = Pos{at.Line, x}, Pos{at.Line, y}
					} else {
						wa, wb = Pos{at.Line, 0}, d.clamp(Pos{at.Line + 1, 0})
					}
					if wa.Less(st.dragFrom) {
						d.Select(st.dragTo, wa)
					} else {
						d.Select(st.dragFrom, wb)
					}
					moved = true
				case 4:
					room := float64(g.vbar.Dy())
					if y0, y1 := scrollThumb(g.vbar, g.contentH, 0); room-float64(y1-y0) > 0 {
						st.scrollY = st.off0 + float64(c.ptr.Y-st.grab)*float64(g.contentH-g.text.Dy())/(room-float64(y1-y0))
					}
				case 5:
					if w := float64(g.hbar.Dx()); w > 0 {
						st.scrollX = st.off0 + float64(c.ptr.X-st.grab)*float64(g.contentW)/w
					}
				}
			}
		}
		if c.active != nid {
			st.drag = 0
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
			platform.ClipboardSetText(d.Range(a, b))
			d.edit(a, b, "", stepOther)
		case editCopy:
			platform.ClipboardSetText(d.Range(a, b))
		case editPaste:
			if s, err := platform.ClipboardGetText(); err == nil && s != "" {
				d.edit(a, b, s, stepOther)
			}
		case editDelete:
			d.edit(a, b, "", stepOther)
		case editSelectAll:
			d.Select(Pos{}, d.End())
		}
	}

	// the program moved the caret or changed the text: show the caret
	if d.Version() != st.lastVer || d.caret != st.lastCaret {
		moved = true
	}
	changed := d.Version() != ver0
	if changed {
		c.changed = true
		c.showCaret()
	}
	unfoldCarets() // a key or a click may have taken a caret into a fold
	geom()
	if p != nil {
		if moved {
			car := d.caret
			cy := float64(rows.rowOf(car) * g.lh)
			if cy < st.scrollY {
				st.scrollY = cy
			}
			if cy+float64(g.lh) > st.scrollY+float64(g.text.Dy()) {
				st.scrollY = cy + float64(g.lh) - float64(g.text.Dy())
			}
			cx := c.colX(lineOf(car.Line), car.Col, ts, f)
			margin := float64(c.textWf("0000", f))
			if o.Wrap {
				// no horizontal scrolling
			} else if cx < st.scrollX+margin/2 {
				st.scrollX = cx - margin
			}
			if cx > st.scrollX+float64(g.text.Dx())-margin/2 {
				st.scrollX = cx - float64(g.text.Dx()) + margin
			}
			st.maxW = math.Max(st.maxW, cx)
		}
		st.scrollY = math.Max(0, math.Min(st.scrollY, float64(g.contentH-g.text.Dy())))
		st.scrollX = math.Max(0, math.Min(st.scrollX, math.Max(0, st.maxW+24-float64(g.text.Dx()))))
		if o.Wrap {
			st.scrollX = 0
		}
	}
	st.lastVer, st.lastCaret = d.Version(), d.caret

	// --- what is painted -------------------------------------------------------
	v := &st.view
	v.opts, v.font, v.readOnly, v.doc = *o, f, o.ReadOnly, d
	v.total, v.rowsN, v.lh = d.Lines(), rows.total(), g.lh
	v.anchor, v.caret = d.anchor, d.caret
	v.sels = append(v.sels[:0], d.extra...)
	v.brOK = false
	if o.MatchBrackets && focused && d.anchor == d.caret {
		v.brA, v.brB, v.brOK = d.matchBracket(d.caret)
	}
	v.occ = ""
	if o.Occurrences {
		if a, b := order(d.anchor, d.caret); a.Line == b.Line && b.Col > a.Col && b.Col-a.Col < 100 {
			if w := d.Range(a, b); strings.TrimSpace(w) == w && isWordAt(d.Line(a.Line), a.Col, b.Col) {
				v.occ = w
			}
		}
	}
	v.scrollX, v.scrollY = st.scrollX, st.scrollY
	v.rows = v.rows[:0]
	viewH := 400
	if p != nil {
		viewH = g.text.Dy()
	}
	if lh := max(g.lh, c.lineHf(f)+2); rows.total() > 0 {
		v.first = int(st.scrollY) / lh
		last := min(rows.total(), (int(st.scrollY)+viewH)/lh+1)
		l, k := rows.at(v.first)
		curLine, var0 := -1, []Span(nil)
		for r := v.first; r < last; r++ {
			for l < d.Lines()-1 && len(rows.rowsOf(l)) == 0 { // folded away
				l, k = l+1, 0
			}
			line := d.Line(l)
			if l != curLine {
				curLine, var0 = l, nil
				if o.Highlight != nil {
					var0 = o.Highlight(l, line)
				} else if o.Language != nil {
					var0 = c.langSpans(d, o.Language, l)
				}
				if !o.Wrap {
					st.maxW = math.Max(st.maxW, c.lineW(line, ts, f))
				}
			}
			starts := rows.rowsOf(l)
			s, e := rows.span(line, l, k)
			row := edRow{line: l, s: s, e: e, text: line, spans: var0, last: k == len(starts)-1}
			if o.Folding && k == 0 {
				if end := d.FoldEnd(l); end > l {
					row.fold = 1 + uint8(b2i(d.Folded(l)))
				}
			}
			v.rows = append(v.rows, row)
			if k++; k >= len(starts) {
				l, k = l+1, 0
			}
		}
	}
	n := &c.rec.nodes[i]
	n.ext = v
	if lines[1] > 0 {
		n.fixH = linesHeight(rows.total(), lines, c.lineHf(f)+2)
	}
	n.on = !o.ReadOnly && !o.noTab
	n.val = st.maxW
	n.flags |= fText
	if focused && p != nil {
		x := g.text.Min.X + int(rowX(d.caret)-st.scrollX)
		y := g.text.Min.Y + rows.rowOf(d.caret)*g.lh - int(st.scrollY)
		c.textRect = image.Rect(x, y, x+1, y+g.lh)
	}
	return changed
}

// indentLines adds (or removes) a level of indentation to the lines of
// [a, b], as one step
func (c *Ctx) indentLines(d *TextDoc, a, b Pos, ts int, out, tabs bool) {
	last := b.Line
	if b.Col == 0 && b.Line > a.Line {
		last--
	}
	unit := strings.Repeat(" ", ts)
	if tabs {
		unit = "\t"
	}
	lines := make([]string, 0, last-a.Line+1)
	for l := a.Line; l <= last; l++ {
		s := d.Line(l)
		if out {
			switch {
			case strings.HasPrefix(s, "\t"):
				s = s[1:]
			default:
				k := 0
				for k < ts && k < len(s) && s[k] == ' ' {
					k++
				}
				s = s[k:]
			}
		} else if s != "" {
			s = unit + s
		}
		lines = append(lines, s)
	}
	from, to := Pos{a.Line, 0}, Pos{last, len(d.Line(last))}
	if a.Line == b.Line { // in one line: the caret (or what is selected) moves with its text
		dc := len(lines[0]) - len(d.Line(a.Line))
		anchor, caret := d.anchor, d.caret
		d.edit(from, to, lines[0], stepOther)
		d.Select(Pos{a.Line, max(0, anchor.Col+dc)}, Pos{a.Line, max(0, caret.Col+dc)})
		return
	}
	d.edit(from, to, strings.Join(lines, "\n"), stepOther)
	d.Select(Pos{a.Line, 0}, Pos{last, len(d.Line(last))})
}

// --- moves by runes and words across lines ---------------------------------------

func (d *TextDoc) runeLeft(p Pos) Pos {
	if p.Col > 0 {
		return Pos{p.Line, prevRune(d.lines[p.Line], p.Col)}
	}
	if p.Line > 0 {
		return Pos{p.Line - 1, len(d.lines[p.Line-1])}
	}
	return p
}

func (d *TextDoc) runeRight(p Pos) Pos {
	if p.Col < len(d.lines[p.Line]) {
		return Pos{p.Line, nextRune(d.lines[p.Line], p.Col)}
	}
	if p.Line < len(d.lines)-1 {
		return Pos{p.Line + 1, 0}
	}
	return p
}

func (d *TextDoc) wordLeft(p Pos) Pos {
	if p.Col == 0 {
		return d.runeLeft(p)
	}
	return Pos{p.Line, prevWord(d.lines[p.Line], p.Col)}
}

func (d *TextDoc) wordRight(p Pos) Pos {
	if p.Col >= len(d.lines[p.Line]) {
		return d.runeRight(p)
	}
	return Pos{p.Line, nextWord(d.lines[p.Line], p.Col)}
}

// --- painting -----------------------------------------------------------------------

func (c *Ctx) paintEditor(p *painter, n *node) {
	v, ok := n.ext.(*editorView)
	if !ok {
		if rv, ok := n.ext.(*richEditView); ok {
			c.paintRichEdit(p, n, rv)
		}
		return
	}
	th := &c.theme
	r := n.r
	focused := c.focus == n.id
	ts := v.opts.TabSize
	if ts <= 0 {
		ts = 4
	}
	// the document is not at hand here: the geometry from what was recorded
	g := c.editorGeomOf(r, v, n.val)
	p.fill(r, th.Radius, th.Field)
	old := p.clip
	rowY := func(k int) float64 { return float64(g.text.Min.Y + (v.first+k)*g.lh - int(v.scrollY)) }
	if g.numbers.Dx() > 0 {
		p.clip = old.Intersect(g.numbers)
		p.fill(g.numbers, 0, th.Control)
		for k, row := range v.rows {
			if row.s != 0 {
				continue // a wrapped line is numbered on its first row
			}
			nx := float64(g.numbers.Max.X - 8)
			if v.opts.Folding {
				nx -= foldColW
				if row.fold > 0 {
					ax, cy := float64(g.numbers.Max.X-foldColW/2-2), rowY(k)+float64(g.lh)/2
					if row.fold == 2 {
						p.line(ax-2, cy-4, ax+2, cy, 1.5, th.DimText)
						p.line(ax+2, cy, ax-2, cy+4, 1.5, th.DimText)
					} else {
						p.line(ax-4, cy-2, ax, cy+2, 1.5, th.DimText)
						p.line(ax, cy+2, ax+4, cy-2, 1.5, th.DimText)
					}
				}
			}
			if !v.opts.LineNumbers {
				continue
			}
			s := strconv.Itoa(row.line + 1)
			col := th.DimText
			if row.line == v.caret.Line {
				col = th.Text
			}
			w := c.measure(s, v.font)
			p.textF(nx-w, rowY(k)+1, s, col, v.font)
		}
		p.clip = old
		p.fill(image.Rect(g.numbers.Max.X-1, g.numbers.Min.Y, g.numbers.Max.X, g.numbers.Max.Y), 0, th.Border)
	}
	area := old.Intersect(image.Rect(g.text.Min.X-4, g.text.Min.Y, g.text.Max.X, g.text.Max.Y))
	p.clip = area
	a, b := order(v.anchor, v.caret)
	spaceW := c.measure(" ", v.font)
	selCol := th.Selection
	if !focused {
		selCol.A /= 2
	}
	if n.hint != "" && v.total == 1 && len(v.rows) == 1 && v.rows[0].text == "" { // Placeholder
		p.textF(float64(g.text.Min.X), rowY(0)+1, c.elide(n.hint, g.text.Dx(), v.font), th.DimText, v.font)
	}
	for k, row := range v.rows {
		line, l := row.text, row.line
		y := rowY(k)
		text, spans, from := line, row.spans, 0
		if rowAlone(line, row.s, row.e) {
			text, from, spans = line[row.s:row.e], row.s, nil
			for _, s := range row.spans {
				if s.To <= row.s || s.From >= row.e {
					continue // on another row
				}
				s.From, s.To = max(s.From-row.s, 0), min(s.To, row.e)-row.s
				spans = append(spans, s)
			}
		}
		sx0 := 0.0 // the row's start in the line
		if !hasRTL(line) {
			sx0 = c.colX(line, row.s, ts, v.font)
		}
		x0 := float64(g.text.Min.X) - v.scrollX - sx0
		if v.opts.CurrentLine && l == v.caret.Line && a == b {
			p.fillF(rectF{float64(g.text.Min.X - 4), y, float64(g.text.Max.X), y + float64(g.lh)}, 0, th.ControlHover)
		}
		// the selection [a, b) on this row; the row's end takes the newline
		rs, re := Pos{l, row.s}, Pos{l, row.e}
		if row.last {
			re = Pos{l + 1, 0}
		}
		if v.occ != "" { // the other places of the word selected
			for at := 0; ; {
				k := strings.Index(text[at:], v.occ)
				if k < 0 {
					break
				}
				k += at
				if isWordAt(text, k, k+len(v.occ)) {
					for _, s := range c.lineSpans(text, k, k+len(v.occ), ts, v.font) {
						p.fillF(rectF{x0 + s[0], y, x0 + s[1], y + float64(g.lh)}, 2, mixed(th.Accent, th.Field, 0.16))
					}
				}
				at = k + len(v.occ)
			}
		}
		for _, sl := range v.sels {
			ea, eb := order(sl.Anchor, sl.Caret)
			if ea != eb && ea.Less(re) && rs.Less(eb) {
				from0, to := row.s, row.e
				if ea.Line == l {
					from0 = max(from0, ea.Col)
				}
				if eb.Line == l {
					to = min(to, eb.Col)
				}
				for _, s := range c.lineSpans(text, from0-from, to-from, ts, v.font) {
					p.fillF(rectF{x0 + s[0], y, x0 + s[1], y + float64(g.lh)}, 0, selCol)
				}
			}
		}
		if v.brOK {
			for _, bp := range []Pos{v.brA, v.brB} {
				if bp.Line == l && bp.Col >= row.s && (bp.Col < row.e || row.last && bp.Col <= row.e) {
					for _, s := range c.lineSpans(text, bp.Col-from, bp.Col-from+1, ts, v.font) {
						br := rectF{x0 + s[0], y + 1, x0 + s[1], y + float64(g.lh) - 1}
						p.fillF(br, 2, mixed(th.Accent, th.Field, 0.18))
						p.add(item{op: opStroke, r: br, rad: 2, w: 1, col: mixed(th.Accent, th.Field, 0.6)})
					}
				}
			}
		}
		if a != b && a.Less(re) && rs.Less(b) {
			from0, to := row.s, row.e
			if a.Line == l {
				from0 = max(from0, a.Col)
			}
			newline := row.last && b.Line > l
			if b.Line == l {
				to = min(to, b.Col)
			}
			ss := c.lineSpans(text, from0-from, to-from, ts, v.font)
			if newline {
				w := c.lineW(text, ts, v.font)
				if k := len(ss) - 1; k >= 0 && ss[k][1] >= w-0.5 {
					ss[k][1] += spaceW // one box, without a seam
				} else {
					ss = append(ss, [2]float64{w, w + spaceW})
				}
			}
			for _, s := range ss {
				p.fillF(rectF{x0 + s[0], y, x0 + s[1], y + float64(g.lh)}, 0, selCol)
			}
		}
		if from == 0 && len(text) == len(line) && (row.s > 0 || !row.last) && !hasRTL(line) {
			// a wrapped row: only its part of the line
			p.clip = area.Intersect(image.Rect(g.text.Min.X-4, int(y), int(math.Floor(x0+c.colX(line, row.e, ts, v.font))), int(y)+g.lh))
		}
		onRow := focused && !v.readOnly && l == v.caret.Line && v.caret.Col >= row.s && (v.caret.Col < row.e || row.last)
		caret := x0
		if onRow {
			caret += c.colX(text, v.caret.Col-from, ts, v.font)
		}
		caret = c.paintComposed(p, onRow, caret, y, y+float64(g.lh), v.font, func(dx float64) {
			c.paintEditorLine(p, text, spans, x0+dx, y+1, ts, v.font, v.opts.Ligatures)
		})
		p.clip = area
		if onRow && c.blinkOn {
			cx := math.Round(caret)
			p.fillF(rectF{cx, y, cx + 1.5, y + float64(g.lh)}, 0, th.Text)
		}
		if focused && !v.readOnly && c.blinkOn {
			for _, sl := range v.sels {
				if cp := sl.Caret; cp.Line == l && cp.Col >= row.s && (cp.Col < row.e || row.last) {
					cx := math.Round(x0 + c.colX(text, cp.Col-from, ts, v.font))
					p.fillF(rectF{cx, y, cx + 1.5, y + float64(g.lh)}, 0, th.Text)
				}
			}
		}
		if row.fold == 2 && row.last { // what is folded: a mark after the line
			fx := x0 + c.lineW(text, ts, v.font) + 8
			fw := c.measure("⋯", v.font) + 10
			p.fillF(rectF{fx, y + 2, fx + fw, y + float64(g.lh) - 2}, 4, mixed(th.Text, th.Field, 0.1))
			p.textF(fx+5, y+1, "⋯", th.DimText, v.font)
		}
	}
	p.clip = old
	if g.vbar.Dx() > 0 {
		c.paintBar(p, g.vbar, g.contentH, v.scrollY)
	}
	if g.hbar.Dx() > 0 {
		c.paintHBar(p, g.hbar, g.contentW, v.scrollX, g.text.Dx())
	}
	bc := th.Border
	if focused {
		bc = th.Accent
	}
	p.stroke(r, th.Radius, 1, bc)
}

// editorGeomOf is editorGeom from what the editor recorded
func (c *Ctx) editorGeomOf(r image.Rectangle, v *editorView, maxW float64) edGeom {
	return c.editorGeom(r, v.total, v.rowsN, &v.opts, v.font, maxW)
}

// paintEditorLine draws a line with its colours
func (c *Ctx) paintEditorLine(p *painter, line string, spans []Span, x0, y float64, ts int, f fontSpec, lig bool) {
	th := &c.theme
	disp, m := expandTabs(line, ts)
	if lig && f.style&Mono != 0 && !hasRTL(disp) {
		if ligs := ligaturesOf(disp, f.style); ligs != nil {
			// the signs replaced are left out, their glyphs drawn over them
			b := []byte(disp)
			for _, l := range ligs {
				b[l.at] = ' '
			}
			offs, xs := c.runeX(disp, f)
			colAt := func(at int) color.NRGBA {
				for _, s := range spans {
					a, e := s.From, s.To
					if m != nil {
						a, e = m[max(0, min(a, len(line)))], m[max(0, min(e, len(line)))]
					}
					if at >= a && at < e && s.Color.A != 0 {
						return s.Color
					}
				}
				return th.Text
			}
			defer func() {
				for _, l := range ligs {
					x := x0
					for k, o := range offs {
						if o == l.at {
							x += xs[k]
							break
						}
					}
					sc := p.scale
					p.add(item{op: opGlyph, r: rectF{math.Round(x*sc) / sc, math.Round(y*sc) / sc, 0, 0}, w: f.size, font: f.style, rad: float64(l.gid), col: colAt(l.at)})
				}
			}()
			disp = string(b)
			if m == nil && len(disp) == len(line) {
				line = disp
			}
		}
	}
	mapCol := func(i int) int {
		if m == nil {
			return i
		}
		return m[min(i, len(line))]
	}
	if len(spans) == 0 {
		p.textF(x0, y, disp, th.Text, f)
		return
	}
	offs, xs := c.runeX(disp, f)
	xAt := func(o int) float64 {
		for k, v := range offs {
			if v >= o {
				return xs[k]
			}
		}
		return xs[len(xs)-1]
	}
	draw := func(from, to int, col color.NRGBA, style FontStyle) {
		a, b := mapCol(from), mapCol(to)
		if a >= b {
			return
		}
		if col.A == 0 {
			col = th.Text
		}
		if hasRTL(disp) { // the whole line, shown where the part is
			old := p.clip
			for _, s := range c.selSpans(disp, a, b, f) {
				p.clip = old
				p.clip.Min.X = max(p.clip.Min.X, int(math.Round(x0+s[0])))
				p.clip.Max.X = min(p.clip.Max.X, int(math.Round(x0+s[1])))
				if !p.clip.Empty() {
					p.textF(x0, y, disp, col, f)
				}
			}
			p.clip = old
			return
		}
		p.textF(x0+xAt(a), y, disp[a:b], col, fontSpec{f.style | style, f.size})
	}
	at := 0
	for _, s := range spans {
		from, to := min(max(s.From, at), len(line)), min(s.To, len(line))
		if from > at {
			draw(at, from, color.NRGBA{}, 0)
		}
		if to > from {
			draw(from, to, s.Color, s.Style)
			at = to
		}
	}
	if at < len(line) {
		draw(at, len(line), color.NRGBA{}, 0)
	}
}

func (c *Ctx) paintHBar(p *painter, bar image.Rectangle, content int, off float64, view int) {
	if content <= view || bar.Dx() <= 0 {
		return
	}
	w := max(int(float64(bar.Dx())*float64(view)/float64(content)), 20)
	x0 := bar.Min.X + int(off/float64(content-view)*float64(bar.Dx()-w))
	p.fill(image.Rect(x0+2, bar.Min.Y+2, x0+w-2, bar.Max.Y-2), float64(bar.Dy()-4)/2, c.theme.ScrollBar)
}

var _ = utf8.RuneLen
