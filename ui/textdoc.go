package ui

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Pos is a place in a TextDoc: the line and the byte in it, from 0
type Pos struct{ Line, Col int }

// Less tells whether p comes before q
func (p Pos) Less(q Pos) bool { return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col }

func order(a, b Pos) (Pos, Pos) {
	if b.Less(a) {
		return b, a
	}
	return a, b
}

// TextDoc is a text the program owns and an editor shows: lines, the
// selection, the history of the edits. Lines are separated by "\n"; "\r\n"
// is read as "\n". Edits made through it can be undone.
type TextDoc struct {
	lines   []string
	anchor  Pos
	caret   Pos
	version int

	hist    []step
	top     int // hist[:top] can be undone, hist[top:] redone
	saved   int // top at the last save, -1 when that point is lost
	merging bool

	extra   []Sel // the selections of the other carets
	groups  int   // the steps made together, by several carets
	folds   map[int]bool
	foldVer int
	ends    []int32 // where the part that folds at each line ends, -1 none
	endsVer int
	lang    *langCache
}

// Sel is a selection: from the anchor to the caret
type Sel struct{ Anchor, Caret Pos }

type stepKind uint8

const (
	stepOther stepKind = iota
	stepType
	stepDelete
)

type step struct {
	at                Pos
	removed, inserted string
	selBefore         [2]Pos
	selAfter          [2]Pos
	kind              stepKind
	group             int   // of the steps made together; 0 alone
	sels, selsAfter   []Sel // of a group: all the selections before and after
}

// NewTextDoc makes a document of the text
func NewTextDoc(text string) *TextDoc {
	d := &TextDoc{}
	d.SetText(text)
	return d
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(s, "\n")
}

// SetText replaces the whole text; the history starts anew and the text
// counts as saved
func (d *TextDoc) SetText(s string) {
	d.lines = splitLines(s)
	d.anchor, d.caret = Pos{}, Pos{}
	d.hist, d.top, d.saved, d.merging = d.hist[:0], 0, 0, false
	d.extra, d.folds, d.lang = nil, nil, nil
	d.foldVer++
	d.version++
}

// Text returns the whole text
func (d *TextDoc) Text() string { return strings.Join(d.lines, "\n") }

// Lines is the number of lines (an empty text has one)
func (d *TextDoc) Lines() int { return len(d.lines) }

// Line returns the line i without its "\n"
func (d *TextDoc) Line(i int) string {
	if i < 0 || i >= len(d.lines) {
		return ""
	}
	return d.lines[i]
}

// Version changes with every edit
func (d *TextDoc) Version() int { return d.version }

// Modified tells whether the text differs from the last save (as far as
// the history knows)
func (d *TextDoc) Modified() bool { return d.top != d.saved }

// MarkSaved tells that the text is what was saved
func (d *TextDoc) MarkSaved() {
	d.saved = d.top
	d.merging = false
}

// Selection returns the anchor and the caret
func (d *TextDoc) Selection() (anchor, caret Pos) { return d.anchor, d.caret }

// Select sets the selection (the caret where it ends)
func (d *TextDoc) Select(anchor, caret Pos) {
	d.anchor, d.caret = d.clamp(anchor), d.clamp(caret)
	d.extra = nil
	d.merging = false
}

// SelectedText returns the text of the selection
func (d *TextDoc) SelectedText() string {
	a, b := order(d.anchor, d.caret)
	return d.Range(a, b)
}

// End is the position after the last character
func (d *TextDoc) End() Pos {
	n := len(d.lines) - 1
	return Pos{n, len(d.lines[n])}
}

// clamp brings p inside the text, on a rune boundary
func (d *TextDoc) clamp(p Pos) Pos {
	if p.Line < 0 {
		return Pos{}
	}
	if p.Line >= len(d.lines) {
		return d.End()
	}
	l := d.lines[p.Line]
	p.Col = runeStart(l, max(0, min(p.Col, len(l))))
	return p
}

// Range returns the text between a and b
func (d *TextDoc) Range(a, b Pos) string {
	a, b = order(d.clamp(a), d.clamp(b))
	if a.Line == b.Line {
		return d.lines[a.Line][a.Col:b.Col]
	}
	var sb strings.Builder
	sb.WriteString(d.lines[a.Line][a.Col:])
	for i := a.Line + 1; i < b.Line; i++ {
		sb.WriteByte('\n')
		sb.WriteString(d.lines[i])
	}
	sb.WriteByte('\n')
	sb.WriteString(d.lines[b.Line][:b.Col])
	return sb.String()
}

// after is the position after s inserted at p
func after(p Pos, s string) Pos {
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return Pos{p.Line + strings.Count(s, "\n"), len(s) - i - 1}
	}
	return Pos{p.Line, p.Col + len(s)}
}

// replace puts s in place of [a, b) without the history; the end of s
func (d *TextDoc) replace(a, b Pos, s string) Pos {
	head := d.lines[a.Line][:a.Col]
	tail := d.lines[b.Line][b.Col:]
	ins := splitLines(s)
	ins[0] = head + ins[0]
	end := Pos{a.Line + len(ins) - 1, len(ins[len(ins)-1])}
	ins[len(ins)-1] += tail
	// lines [a.Line, b.Line] become ins
	n := b.Line - a.Line + 1
	switch {
	case len(ins) == n:
		copy(d.lines[a.Line:], ins)
	case len(ins) < n:
		copy(d.lines[a.Line:], ins)
		d.lines = append(d.lines[:a.Line+len(ins)], d.lines[b.Line+1:]...)
	default:
		grow := len(ins) - n
		d.lines = append(d.lines, make([]string, grow)...)
		copy(d.lines[b.Line+1+grow:], d.lines[b.Line+1:len(d.lines)-grow])
		copy(d.lines[a.Line:], ins)
	}
	d.version++
	if d.lang != nil {
		d.lang.valid = min(d.lang.valid, a.Line+1)
	}
	if len(d.folds) > 0 { // the folds after it move with their lines
		delta := len(ins) - n
		moved := map[int]bool{}
		for k := range d.folds {
			switch {
			case k > b.Line || k == b.Line && a == b && a.Col == 0: // pushed down with its line
				moved[k+delta] = true
			case k <= a.Line:
				moved[k] = true
			}
		}
		d.folds = moved
		d.foldVer++
	}
	return end
}

// Replace puts s in place of the text between a and b, as one step of the
// history; the caret goes after s. It returns the end of s.
func (d *TextDoc) Replace(a, b Pos, s string) Pos {
	return d.edit(a, b, s, stepOther)
}

// Insert inserts s at p
func (d *TextDoc) Insert(p Pos, s string) Pos { return d.Replace(p, p, s) }

// Delete deletes the text between a and b
func (d *TextDoc) Delete(a, b Pos) { d.Replace(a, b, "") }

// ReplaceSelection puts s in place of the selection
func (d *TextDoc) ReplaceSelection(s string) Pos {
	a, b := order(d.anchor, d.caret)
	return d.Replace(a, b, s)
}

func (d *TextDoc) edit(a, b Pos, s string, kind stepKind) Pos {
	d.extra = nil
	return d.editIn(a, b, s, kind, 0)
}

func (d *TextDoc) editIn(a, b Pos, s string, kind stepKind, group int) Pos {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	a, b = order(d.clamp(a), d.clamp(b))
	removed := d.Range(a, b)
	if removed == "" && s == "" {
		return a
	}
	before := [2]Pos{d.anchor, d.caret}
	end := d.replace(a, b, s)
	d.anchor, d.caret = end, end
	if kind == stepDelete {
		d.anchor, d.caret = a, a
	}
	afterSel := [2]Pos{d.anchor, d.caret}

	// a run of typing (or of deleting) is one step
	if group == 0 && d.merging && d.top > 0 && d.top == len(d.hist) && kind != stepOther {
		last := &d.hist[d.top-1]
		switch {
		case kind == stepType && last.kind == stepType && removed == "" && !strings.Contains(s, "\n") &&
			after(last.at, last.inserted) == a:
			last.inserted += s
			last.selAfter = afterSel
			return end
		case kind == stepDelete && last.kind == stepDelete && s == "" && last.inserted == "" && !strings.Contains(removed, "\n"):
			if b == last.at { // Backspace
				last.at = a
				last.removed = removed + last.removed
				last.selAfter = afterSel
				return end
			}
			if a == last.at { // Delete
				last.removed += removed
				last.selAfter = afterSel
				return end
			}
		}
	}
	if d.saved > d.top {
		d.saved = -1 // the saved state was on the redo side: it is gone
	}
	d.hist = append(d.hist[:d.top], step{at: a, removed: removed, inserted: s, selBefore: before, selAfter: afterSel, kind: kind, group: group})
	d.top++
	d.merging = group == 0 && kind != stepOther && !strings.Contains(s, "\n")
	return end
}

// BreakGroup ends the run of typing: the next edit is a step of its own
func (d *TextDoc) BreakGroup() { d.merging = false }

// CanUndo tells whether there is an edit to undo
func (d *TextDoc) CanUndo() bool { return d.top > 0 }

// CanRedo tells whether there is an undone edit to redo
func (d *TextDoc) CanRedo() bool { return d.top < len(d.hist) }

// Undo undoes the last step; the selection goes back to what it was
func (d *TextDoc) Undo() bool {
	if d.top == 0 {
		return false
	}
	g := d.hist[d.top-1].group
	for {
		d.top--
		st := d.hist[d.top]
		d.replace(st.at, after(st.at, st.inserted), st.removed)
		d.anchor, d.caret = d.clamp(st.selBefore[0]), d.clamp(st.selBefore[1])
		d.extra = nil
		if st.sels != nil {
			d.SetSelections(st.sels)
		}
		if g == 0 || d.top == 0 || d.hist[d.top-1].group != g {
			break
		}
	}
	d.merging = false
	return true
}

// Redo does the last undone step again
func (d *TextDoc) Redo() bool {
	if d.top >= len(d.hist) {
		return false
	}
	g := d.hist[d.top].group
	for {
		st := d.hist[d.top]
		d.top++
		d.replace(st.at, after(st.at, st.removed), st.inserted)
		d.anchor, d.caret = d.clamp(st.selAfter[0]), d.clamp(st.selAfter[1])
		d.extra = nil
		if st.selsAfter != nil {
			d.SetSelections(st.selsAfter)
		}
		if g == 0 || d.top >= len(d.hist) || d.hist[d.top].group != g {
			break
		}
	}
	d.merging = false
	return true
}

// FindFlags change how Find matches
type FindFlags uint8

const (
	FindCase      FindFlags = 1 << iota // letters must have the same case
	FindBackwards                       // the last match before from
	FindWord                            // whole words only
)

func foldEq(a, b string, cs bool) bool {
	if cs {
		return a == b
	}
	return strings.EqualFold(a, b)
}

// matchAt tells whether needle (in one line) matches line at byte i
func matchAt(line string, i int, needle string, f FindFlags) int {
	if f&FindCase != 0 || isASCII(needle) {
		if i+len(needle) > len(line) || !foldEq(line[i:i+len(needle)], needle, f&FindCase != 0) {
			return -1
		}
		return len(needle)
	}
	// case folding may change the byte length: compare rune by rune
	j, k := i, 0
	for k < len(needle) {
		if j >= len(line) {
			return -1
		}
		r1, n1 := utf8.DecodeRuneInString(line[j:])
		r2, n2 := utf8.DecodeRuneInString(needle[k:])
		if !strings.EqualFold(string(r1), string(r2)) {
			return -1
		}
		j, k = j+n1, k+n2
	}
	return j - i
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func isWordAt(line string, a, b int) bool {
	if a > 0 {
		r, _ := utf8.DecodeLastRuneInString(line[:a])
		if isWordRune(r) {
			return false
		}
	}
	if b < len(line) {
		r, _ := utf8.DecodeRuneInString(line[b:])
		if isWordRune(r) {
			return false
		}
	}
	return true
}

// Find looks for needle (within a line) from the position, wrapping
// around the text; the match's start and end
func (d *TextDoc) Find(needle string, from Pos, f FindFlags) (a, b Pos, ok bool) {
	if needle == "" || strings.Contains(needle, "\n") {
		return Pos{}, Pos{}, false
	}
	from = d.clamp(from)
	n := len(d.lines)
	try := func(li int, lo, hi int, last bool) (int, int, bool) {
		line := d.lines[li]
		best, bestLen := -1, 0
		for i := lo; i <= hi && i < len(line); i++ {
			if i > 0 && !utf8.RuneStart(line[i]) {
				continue
			}
			if l := matchAt(line, i, needle, f); l >= 0 && (f&FindWord == 0 || isWordAt(line, i, i+l)) {
				best, bestLen = i, l
				if !last {
					break
				}
			}
		}
		return best, bestLen, best >= 0
	}
	if f&FindBackwards == 0 {
		for k := 0; k <= n; k++ {
			li := (from.Line + k) % n
			lo := 0
			if k == 0 {
				lo = from.Col
			}
			hi := len(d.lines[li])
			if k == n { // back on the first line: up to where it started
				hi = from.Col - 1
			}
			if i, l, ok := try(li, lo, hi, false); ok {
				return Pos{li, i}, Pos{li, i + l}, true
			}
		}
		return Pos{}, Pos{}, false
	}
	for k := 0; k <= n; k++ {
		li := ((from.Line-k)%n + n) % n
		lo, hi := 0, len(d.lines[li])
		if k == 0 {
			hi = from.Col - len(needle)
		}
		if k == n { // back on the first line: what was not looked at, a match across from too
			lo = max(0, from.Col-len(needle)+1)
		}
		if i, l, ok := try(li, lo, hi, true); ok {
			return Pos{li, i}, Pos{li, i + l}, true
		}
	}
	return Pos{}, Pos{}, false
}

// ReplaceAll replaces every match of needle as one step of the history;
// the number of replacements
func (d *TextDoc) ReplaceAll(needle, with string, f FindFlags) int {
	if needle == "" || strings.Contains(needle, "\n") {
		return 0
	}
	count := 0
	first, last := -1, -1
	out := make([]string, len(d.lines))
	for li, line := range d.lines {
		var sb strings.Builder
		i, changed := 0, false
		for i < len(line) {
			if l := matchAt(line, i, needle, f); l >= 0 && (f&FindWord == 0 || isWordAt(line, i, i+l)) {
				sb.WriteString(with)
				i += l
				count++
				changed = true
				continue
			}
			_, n := utf8.DecodeRuneInString(line[i:])
			sb.WriteString(line[i : i+n])
			i += n
		}
		out[li] = line
		if changed {
			out[li] = sb.String()
			if first < 0 {
				first = li
			}
			last = li
		}
	}
	if count == 0 {
		return 0
	}
	a := Pos{first, 0}
	b := Pos{last, len(d.lines[last])}
	d.edit(a, b, strings.Join(out[first:last+1], "\n"), stepOther)
	return count
}

// wordBounds is the word around the column of the line (for a double click)
func wordBounds(line string, col int) (int, int) {
	a, b := col, col
	for a > 0 {
		r, n := utf8.DecodeLastRuneInString(line[:a])
		if !isWordRune(r) {
			break
		}
		a -= n
	}
	for b < len(line) {
		r, n := utf8.DecodeRuneInString(line[b:])
		if !isWordRune(r) {
			break
		}
		b += n
	}
	if a == b && b < len(line) { // not on a word: the character
		_, n := utf8.DecodeRuneInString(line[b:])
		b += n
	}
	return a, b
}

// leadingSpace is the indentation of a line
func leadingSpace(line string) string {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[:i]
}

// --- Several carets ----------------------------------------------------------------------

// Selections are the selections of all the carets, the main one first
func (d *TextDoc) Selections() []Sel {
	return append([]Sel{{d.anchor, d.caret}}, d.extra...)
}

// SetSelections sets the selections of the carets, the main one first;
// those that overlap become one
func (d *TextDoc) SetSelections(sels []Sel) {
	if len(sels) == 0 {
		return
	}
	main := Sel{d.clamp(sels[0].Anchor), d.clamp(sels[0].Caret)}
	all := []Sel{main}
	for _, s := range sels[1:] {
		all = append(all, Sel{d.clamp(s.Anchor), d.clamp(s.Caret)})
	}
	type item struct {
		s    Sel
		main bool
	}
	items := make([]item, len(all))
	for i, s := range all {
		items[i] = item{s, i == 0}
	}
	// by their starts; one that reaches into the next takes it in
	for i := 1; i < len(items); i++ {
		for j := i; j > 0; j-- {
			a, _ := order(items[j-1].s.Anchor, items[j-1].s.Caret)
			b, _ := order(items[j].s.Anchor, items[j].s.Caret)
			if !b.Less(a) {
				break
			}
			items[j-1], items[j] = items[j], items[j-1]
		}
	}
	var out []item
	for _, it := range items {
		if k := len(out) - 1; k >= 0 {
			pa, pb := order(out[k].s.Anchor, out[k].s.Caret)
			a, b := order(it.s.Anchor, it.s.Caret)
			if a.Less(pb) || a == pb && (a == b || pa == pb) {
				if pb.Less(b) {
					pb = b
				}
				m := out[k].main || it.main
				if out[k].s.Caret.Less(out[k].s.Anchor) {
					out[k].s = Sel{pb, pa}
				} else {
					out[k].s = Sel{pa, pb}
				}
				out[k].main = m
				continue
			}
		}
		out = append(out, it)
	}
	d.extra = d.extra[:0]
	for _, it := range out {
		if it.main {
			d.anchor, d.caret = it.s.Anchor, it.s.Caret
		}
	}
	found := false
	for _, it := range out {
		if it.main && !found {
			found = true
			continue
		}
		d.extra = append(d.extra, it.s)
	}
	if len(d.extra) == 0 {
		d.extra = nil
	}
	d.merging = false
}

// AddCaret adds a caret at the place
func (d *TextDoc) AddCaret(p Pos) {
	p = d.clamp(p)
	d.SetSelections(append(d.Selections(), Sel{p, p}))
}

// ClearCarets leaves the main caret alone
func (d *TextDoc) ClearCarets() { d.extra = nil }

// shiftPos is where p, after an edit of [a, b) that now ends at end, is
func shiftPos(p, a, b, end Pos) Pos {
	if p.Less(b) {
		return p
	}
	if p.Line == b.Line {
		return Pos{end.Line, end.Col + p.Col - b.Col}
	}
	return Pos{p.Line + end.Line - b.Line, p.Col}
}

// editAll makes an edit at each selection as one step: f gives what of the
// text goes and what comes in its place; the carets go after it (before it
// of a delete)
func (d *TextDoc) editAll(kind stepKind, f func(i int, s Sel) (a, b Pos, text string)) {
	sels := d.Selections()
	type ed struct {
		a, b Pos
		s    string
		i    int
	}
	var eds []ed
	for i, s := range sels {
		a, b, text := f(i, s)
		a, b = order(d.clamp(a), d.clamp(b))
		eds = append(eds, ed{a, b, text, i})
	}
	// from the last to the first: what comes before is not moved (of two
	// that start together, the longer first: the empty one stays whole)
	slices.SortStableFunc(eds, func(x, y ed) int {
		switch {
		case y.a.Less(x.a) || x.a == y.a && y.b.Less(x.b):
			return -1
		case x.a.Less(y.a) || x.a == y.a && x.b.Less(y.b):
			return 1
		}
		return 0
	})
	d.groups++
	g := d.groups
	first := d.top
	// the carets made so far lie after the edit: those on the line where it
	// ends move along it, the others only by the lines it adds (shift, for
	// all at once: an edit at each of thousands of carets stays quick)
	carets := make([]Pos, len(sels))
	shiftAt := make([]int, len(sels)) // shift when carets[i] was right
	var done []int                    // in the order made: from the last in the text
	shift := 0
	lastStart := Pos{1 << 30, 0}
	for _, e := range eds {
		if lastStart.Less(e.b) { // overlaps the one after it
			e.b = lastStart
			if lastStart.Less(e.a) {
				e.a = lastStart
			}
		}
		end := d.editIn(e.a, e.b, e.s, kind, g)
		car := end
		if kind == stepDelete {
			car = e.a
		}
		for k := len(done) - 1; k >= 0; k-- {
			j := done[k]
			p := carets[j]
			p.Line += shift - shiftAt[j]
			if p.Line != e.b.Line {
				break // and so are all made before it
			}
			carets[j], shiftAt[j] = shiftPos(p, e.a, e.b, end), shift+end.Line-e.b.Line
		}
		shift += end.Line - e.b.Line
		carets[e.i], shiftAt[e.i] = car, shift
		done = append(done, e.i)
		lastStart = e.a
	}
	var after []Sel
	for j, p := range carets {
		p.Line += shift - shiftAt[j]
		after = append(after, Sel{p, p})
	}
	if d.top > first {
		d.hist[first].sels = sels
		d.hist[d.top-1].selsAfter = after
	}
	d.SetSelections(after)
}

// --- Folding ------------------------------------------------------------------------------

func indentOf(line string, ts int) (int, bool) {
	col := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case ' ':
			col++
		case '\t':
			col += ts - col%ts
		default:
			return col, true
		}
	}
	return col, false // blank
}

// FoldEnd is the last line of the part that folds under the line, by the
// indentation of the lines after it; -1 if none does
func (d *TextDoc) FoldEnd(line int) int {
	if d.endsVer != d.version || len(d.ends) != len(d.lines) {
		d.makeEnds()
	}
	if line < 0 || line >= len(d.ends) {
		return -1
	}
	return int(d.ends[line])
}

func (d *TextDoc) makeEnds() {
	n := len(d.lines)
	d.ends = make([]int32, n)
	ind := make([]int, n)
	blank := make([]bool, n)
	for i, l := range d.lines {
		k, ok := indentOf(l, 4)
		ind[i], blank[i] = k, !ok
		d.ends[i] = -1
	}
	// a stack of the open parts: line and indentation
	type open struct{ line, ind int }
	var stack []open
	lastSolid := -1
	for i := range n {
		if blank[i] {
			continue
		}
		for len(stack) > 0 && ind[i] <= stack[len(stack)-1].ind {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if lastSolid > top.line {
				d.ends[top.line] = int32(lastSolid)
			}
		}
		stack = append(stack, open{i, ind[i]})
		lastSolid = i
	}
	for _, top := range stack {
		if lastSolid > top.line {
			d.ends[top.line] = int32(lastSolid)
		}
	}
	d.endsVer = d.version
}

// Fold folds (or unfolds) the part under the line
func (d *TextDoc) Fold(line int, on bool) {
	if on && d.FoldEnd(line) <= line {
		return
	}
	if d.folds == nil {
		d.folds = map[int]bool{}
	}
	if on {
		d.folds[line] = true
	} else {
		delete(d.folds, line)
	}
	d.foldVer++
}

// Folded tells whether the part under the line is folded
func (d *TextDoc) Folded(line int) bool { return d.folds[line] }

// FoldAll folds every part (on), or unfolds them all
func (d *TextDoc) FoldAll(on bool) {
	d.folds = nil
	if on {
		for l := range d.lines {
			if d.FoldEnd(l) > l {
				d.Fold(l, true)
			}
		}
	}
	d.foldVer++
}

// hidden tells which lines are hidden by folds: nil if none is
func (d *TextDoc) hidden() []bool {
	if len(d.folds) == 0 {
		return nil
	}
	h := make([]bool, len(d.lines))
	any := false
	for l := range d.folds {
		end := d.FoldEnd(l)
		if l < 0 || l >= len(d.lines) || end <= l || h[l] {
			continue
		}
		for k := l + 1; k <= end && k < len(h); k++ {
			h[k] = true
			any = true
		}
	}
	if !any {
		return nil
	}
	return h
}

// unfoldAt unfolds what hides the line
func (d *TextDoc) unfoldAt(line int) {
	for l := range d.folds {
		if l < line && d.FoldEnd(l) >= line {
			d.Fold(l, false)
		}
	}
}
