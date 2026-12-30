package ui

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/randstev/vgoui/internal/platform"
)

// What an editor of code does beyond typing: several carets, the brackets,
// the lines moved and commented, the folds

// editorKeys handles the keys of several carets and of code; true when it
// took the key
func (c *Ctx) editorKeys(d *TextDoc, o *EditorOptions, ts int, editable bool,
	rowX func(Pos) float64, rowPos func(int, float64) Pos, rows *edRows) bool {
	k, m := c.ev.key, c.ev.mods
	mod := isMod(m)
	multi := len(d.extra) > 0
	switch {
	case k == platform.KeyEsc && multi:
		d.ClearCarets()
		return true
	case k == platform.KeyD && mod && !m.Shift && !m.Alt:
		d.addNextOccurrence()
		return true
	case k == platform.KeyL && mod && m.Shift && !m.Alt:
		d.selectAllOccurrences()
		return true
	case (k == platform.KeyArrowUp || k == platform.KeyArrowDown) && mod && m.Alt && !m.Shift:
		sels := d.Selections()
		edge := sels[0].Caret
		for _, s := range sels {
			if k == platform.KeyArrowUp && s.Caret.Less(edge) || k == platform.KeyArrowDown && edge.Less(s.Caret) {
				edge = s.Caret
			}
		}
		x := rowX(edge)
		r := rows.rowOf(edge) + 1
		if k == platform.KeyArrowUp {
			r -= 2
		}
		if r >= 0 && r < rows.total() {
			d.AddCaret(rowPos(r, x))
		}
		return true
	case (k == platform.KeyArrowUp || k == platform.KeyArrowDown) && m.Alt && !mod && editable:
		if m.Shift {
			d.duplicateLines(k == platform.KeyArrowDown)
		} else {
			d.moveLines(k == platform.KeyArrowUp)
		}
		return true
	case k == platform.KeyK && mod && m.Shift && editable:
		d.deleteLines()
		return true
	case k == platform.KeySlash && mod && !m.Alt && editable && o.Language != nil && len(o.Language.LineComment) > 0:
		d.toggleComment(o.Language.LineComment[0])
		return true
	case (k == platform.KeyLeftBracket || k == platform.KeyRightBracket) && mod && m.Shift:
		l := d.caret.Line
		for l >= 0 && d.FoldEnd(l) < d.caret.Line {
			l--
		}
		if l >= 0 {
			d.Fold(l, k == platform.KeyLeftBracket)
			d.caretsOutOfFold(l)
		}
		return true
	}
	if multi {
		return c.multiKey(d, o, ts, editable, rowX, rowPos, rows)
	}
	a, b := order(d.anchor, d.caret)
	switch {
	case k == platform.KeyBackspace && editable && o.AutoClose && a == b && noMods(m) && !m.Shift:
		line := d.Line(a.Line)
		if a.Col > 0 && a.Col < len(line) {
			if cl, ok := closer(rune(line[a.Col-1])); ok && rune(line[a.Col]) == cl {
				d.edit(Pos{a.Line, a.Col - 1}, Pos{a.Line, a.Col + 1}, "", stepDelete)
				return true
			}
		}
	case k == platform.KeyEnter && editable && !mod && a == b && (o.AutoClose || o.Language != nil):
		line := d.Line(a.Line)
		if a.Col > 0 && a.Col < len(line) {
			if cl, ok := closer(rune(line[a.Col-1])); ok && rune(line[a.Col]) == cl && cl != '"' && cl != '\'' && cl != '`' {
				ind := leadingSpace(line)
				unit := strings.Repeat(" ", ts)
				if o.TabChars {
					unit = "\t"
				}
				end := d.edit(a, a, "\n"+ind+unit+"\n"+ind, stepOther)
				p := Pos{end.Line - 1, len(ind) + len(unit)}
				d.Select(p, p)
				return true
			}
		}
	}
	return false
}

// multiKey is a key with several carets: each caret moves or edits
func (c *Ctx) multiKey(d *TextDoc, o *EditorOptions, ts int, editable bool,
	rowX func(Pos) float64, rowPos func(int, float64) Pos, rows *edRows) bool {
	k, m := c.ev.key, c.ev.mods
	mod, sh := isMod(m), m.Shift
	k = arrowKey(k, d.Line(d.caret.Line), d.caret.Col)
	moveAll := func(f func(p Pos) Pos) {
		var out []Sel
		for _, s := range d.Selections() {
			p := d.clamp(f(s.Caret))
			if sh {
				out = append(out, Sel{s.Anchor, p})
			} else {
				out = append(out, Sel{p, p})
			}
		}
		d.SetSelections(out)
	}
	switch {
	case k == platform.KeyArrowLeft:
		moveAll(func(p Pos) Pos {
			if mod || m.Alt {
				return d.wordLeft(p)
			}
			return d.runeLeft(p)
		})
	case k == platform.KeyArrowRight:
		moveAll(func(p Pos) Pos {
			if mod || m.Alt {
				return d.wordRight(p)
			}
			return d.runeRight(p)
		})
	case k == platform.KeyArrowUp || k == platform.KeyArrowDown:
		moveAll(func(p Pos) Pos {
			r := rows.rowOf(p) + 1
			if k == platform.KeyArrowUp {
				r -= 2
			}
			if r < 0 || r >= rows.total() {
				return p
			}
			return rowPos(r, rowX(p))
		})
	case k == platform.KeyHome:
		moveAll(func(p Pos) Pos {
			ind := len(leadingSpace(d.Line(p.Line)))
			if p.Col == ind {
				return Pos{p.Line, 0}
			}
			return Pos{p.Line, ind}
		})
	case k == platform.KeyEnd:
		moveAll(func(p Pos) Pos { return Pos{p.Line, len(d.Line(p.Line))} })
	case k == platform.KeyA && mod:
		d.Select(Pos{}, d.End())
	case (k == platform.KeyC || k == platform.KeyX) && mod:
		platform.ClipboardSetText(d.selectionsText())
		if k == platform.KeyX && editable {
			d.editAll(stepOther, func(_ int, s Sel) (Pos, Pos, string) { return s.Anchor, s.Caret, "" })
		}
	case k == platform.KeyV && mod && editable:
		text, err := platform.ClipboardGetText()
		if err != nil {
			return true
		}
		parts := strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
		sels := d.Selections()
		n := len(sels)
		// the lines go to the selections in their order in the text, as copied
		byText := make([]int, n)
		for i := range byText {
			byText[i] = i
		}
		start := func(i int) Pos { a, _ := order(sels[i].Anchor, sels[i].Caret); return a }
		slices.SortStableFunc(byText, func(x, y int) int {
			switch a, b := start(x), start(y); {
			case a.Less(b):
				return -1
			case b.Less(a):
				return 1
			}
			return 0
		})
		rank := make([]int, n)
		for r, i := range byText {
			rank[i] = r
		}
		d.editAll(stepOther, func(i int, s Sel) (Pos, Pos, string) {
			if len(parts) == n {
				return s.Anchor, s.Caret, parts[rank[i]]
			}
			return s.Anchor, s.Caret, text
		})
	case (k == platform.KeyBackspace || k == platform.KeyDelete) && editable:
		d.editAll(stepDelete, func(_ int, s Sel) (Pos, Pos, string) {
			a, b := order(s.Anchor, s.Caret)
			if a == b {
				switch {
				case k == platform.KeyBackspace && (mod || m.Alt):
					a = d.wordLeft(a)
				case k == platform.KeyBackspace:
					a = d.runeLeft(a)
				case mod || m.Alt:
					b = d.wordRight(b)
				default:
					b = d.runeRight(b)
				}
			}
			return a, b, ""
		})
	case k == platform.KeyEnter && editable && !mod:
		d.editAll(stepOther, func(_ int, s Sel) (Pos, Pos, string) {
			a, b := order(s.Anchor, s.Caret)
			ind := leadingSpace(d.Line(a.Line))
			return a, b, "\n" + ind[:min(len(ind), a.Col)]
		})
	case k == platform.KeyTab && editable && !mod && !sh:
		d.editAll(stepType, func(_ int, s Sel) (Pos, Pos, string) {
			a, b := order(s.Anchor, s.Caret)
			if o.TabChars {
				return a, b, "\t"
			}
			disp, _ := expandTabs(d.Line(a.Line)[:a.Col], ts)
			return a, b, strings.Repeat(" ", ts-utf8.RuneCountInString(disp)%ts)
		})
	case (k == platform.KeyZ || k == platform.KeyY) && mod && editable:
		if k == platform.KeyZ && !sh {
			d.Undo()
		} else {
			d.Redo()
		}
	default:
		return false
	}
	return true
}

// selectionsText is the text of all the selections, a line each
func (d *TextDoc) selectionsText() string {
	sels := d.Selections()
	slices.SortFunc(sels, func(x, y Sel) int {
		a, _ := order(x.Anchor, x.Caret)
		b, _ := order(y.Anchor, y.Caret)
		if a.Less(b) {
			return -1
		}
		return 1
	})
	var parts []string
	for _, s := range sels {
		a, b := order(s.Anchor, s.Caret)
		parts = append(parts, d.Range(a, b))
	}
	return strings.Join(parts, "\n")
}

// addNextOccurrence selects the word at the caret, or adds the next place
// of what is selected
func (d *TextDoc) addNextOccurrence() {
	a, b := order(d.anchor, d.caret)
	if a == b {
		wa, wb := wordBounds(d.Line(a.Line), a.Col)
		d.SetSelections(append([]Sel{{Pos{a.Line, wa}, Pos{a.Line, wb}}}, d.extra...))
		return
	}
	needle := d.Range(a, b)
	flags := FindCase
	if a.Line == b.Line && isWordAt(d.Line(a.Line), a.Col, b.Col) {
		flags |= FindWord
	}
	from := b
	for _, s := range d.extra {
		_, e := order(s.Anchor, s.Caret)
		if from.Less(e) {
			from = e
		}
	}
	fa, fb, ok := d.Find(needle, from, flags)
	if !ok {
		return
	}
	for _, s := range d.Selections() {
		if x, _ := order(s.Anchor, s.Caret); x == fa {
			return // all are selected
		}
	}
	d.SetSelections(append(d.Selections(), Sel{fa, fb}))
}

// selectAllOccurrences selects every place of what is selected (or of the
// word at the caret)
func (d *TextDoc) selectAllOccurrences() {
	a, b := order(d.anchor, d.caret)
	if a == b {
		wa, wb := wordBounds(d.Line(a.Line), a.Col)
		a, b = Pos{a.Line, wa}, Pos{a.Line, wb}
	}
	needle := d.Range(a, b)
	if needle == "" {
		return
	}
	sels := []Sel{{a, b}}
	flags := FindCase
	if a.Line == b.Line && isWordAt(d.Line(a.Line), a.Col, b.Col) {
		flags |= FindWord
	}
	from := b
	for range 10000 {
		fa, fb, ok := d.Find(needle, from, flags)
		if !ok || fa == a {
			break
		}
		sels = append(sels, Sel{fa, fb})
		from = fb
	}
	d.SetSelections(sels)
}

// selLines are the lines of the selections
func (d *TextDoc) selLines() (first, last int) {
	first, last = 1<<30, -1
	for _, s := range d.Selections() {
		a, b := order(s.Anchor, s.Caret)
		e := b.Line
		if b.Col == 0 && b.Line > a.Line {
			e--
		}
		first, last = min(first, a.Line), max(last, e)
	}
	return
}

// moveLines moves the lines of the selection up or down
func (d *TextDoc) moveLines(up bool) {
	first, last := d.selLines()
	if up && first == 0 || !up && last >= len(d.lines)-1 {
		return
	}
	sels := d.Selections()
	block := d.Range(Pos{first, 0}, Pos{last, len(d.lines[last])})
	dl := 1
	if up {
		other := d.lines[first-1]
		d.editGroup([]groupEdit{{Pos{first - 1, 0}, Pos{last, len(d.lines[last])}, block + "\n" + other}})
		dl = -1
	} else {
		other := d.lines[last+1]
		d.editGroup([]groupEdit{{Pos{first, 0}, Pos{last + 1, len(d.lines[last+1])}, other + "\n" + block}})
	}
	for i := range sels {
		sels[i].Anchor.Line += dl
		sels[i].Caret.Line += dl
	}
	d.SetSelections(sels)
}

// duplicateLines copies the lines of the selection above or below them
func (d *TextDoc) duplicateLines(down bool) {
	first, last := d.selLines()
	block := d.Range(Pos{first, 0}, Pos{last, len(d.lines[last])})
	sels := d.Selections()
	end := Pos{last, len(d.lines[last])}
	d.editGroup([]groupEdit{{end, end, "\n" + block}})
	if down {
		n := last - first + 1
		for i := range sels {
			sels[i].Anchor.Line += n
			sels[i].Caret.Line += n
		}
	}
	d.SetSelections(sels)
}

// deleteLines deletes the lines of the selection
func (d *TextDoc) deleteLines() {
	first, last := d.selLines()
	a, b := Pos{first, 0}, Pos{last + 1, 0}
	if last+1 >= len(d.lines) {
		b = d.End()
		if first > 0 {
			a = Pos{first - 1, len(d.lines[first-1])}
		}
	}
	d.edit(a, b, "", stepOther)
	p := d.clamp(Pos{first, 0})
	d.Select(p, p)
}

// toggleComment comments the lines of the selection out, or back in
func (d *TextDoc) toggleComment(prefix string) {
	first, last := d.selLines()
	all := true
	ind := 1 << 30
	for l := first; l <= last; l++ {
		t := strings.TrimLeft(d.lines[l], " \t")
		if t == "" {
			continue
		}
		ind = min(ind, len(d.lines[l])-len(t))
		if !strings.HasPrefix(t, prefix) {
			all = false
		}
	}
	if ind == 1<<30 {
		return
	}
	sels := d.Selections()
	var eds []groupEdit
	for l := first; l <= last; l++ {
		line := d.lines[l]
		t := strings.TrimLeft(line, " \t")
		if t == "" {
			continue
		}
		at := len(line) - len(t)
		if all {
			n := len(prefix)
			if strings.HasPrefix(t[n:], " ") {
				n++
			}
			eds = append(eds, groupEdit{Pos{l, at}, Pos{l, at + n}, ""})
		} else {
			eds = append(eds, groupEdit{Pos{l, ind}, Pos{l, ind}, prefix + " "})
		}
	}
	byLine := map[int]groupEdit{}
	for _, e := range eds {
		byLine[e.a.Line] = e
	}
	d.editGroup(eds)
	for i := range sels {
		for _, p := range []*Pos{&sels[i].Anchor, &sels[i].Caret} {
			e, ok := byLine[p.Line]
			switch {
			case !ok || p.Col <= e.a.Col:
			case all && p.Col < e.b.Col: // inside the prefix taken away
				p.Col = e.a.Col
			default:
				p.Col += len(e.s) - (e.b.Col - e.a.Col)
			}
		}
	}
	d.SetSelections(sels)
}

// caretsOutOfFold brings the carets the folded part under the line hides
// to the end of the line
func (d *TextDoc) caretsOutOfFold(l int) {
	end := d.FoldEnd(l)
	if !d.Folded(l) || end <= l {
		return
	}
	sels, moved := d.Selections(), false
	for i, s := range sels {
		if s.Caret.Line > l && s.Caret.Line <= end || s.Anchor.Line > l && s.Anchor.Line <= end {
			p := Pos{l, len(d.lines[l])}
			sels[i], moved = Sel{p, p}, true
		}
	}
	if moved {
		d.SetSelections(sels)
	}
}

type groupEdit struct {
	a, b Pos
	s    string
}

// editGroup makes the edits, from the last to the first, as one step
func (d *TextDoc) editGroup(eds []groupEdit) {
	slices.SortFunc(eds, func(x, y groupEdit) int {
		if y.a.Less(x.a) {
			return -1
		}
		return 1
	})
	d.groups++
	sels := d.Selections()
	first := d.top
	for _, e := range eds {
		d.editIn(e.a, e.b, e.s, stepOther, d.groups)
	}
	if d.top > first {
		d.hist[first].sels = sels
		d.hist[d.top-1].selsAfter = nil
	}
}

// closer is the sign that closes the one that opens
func closer(r rune) (rune, bool) {
	switch r {
	case '(':
		return ')', true
	case '[':
		return ']', true
	case '{':
		return '}', true
	case '"', '\'', '`':
		return r, true
	}
	return 0, false
}

func opener(r rune) (rune, bool) {
	switch r {
	case ')':
		return '(', true
	case ']':
		return '[', true
	case '}':
		return '{', true
	}
	return 0, false
}

// autoClose types a bracket with its pair, or steps over the closing one;
// false: the character is typed as it is
func (c *Ctx) autoClose(d *TextDoc, ch rune) bool {
	a, b := order(d.anchor, d.caret)
	line := d.Line(b.Line)
	next := rune(0)
	if b.Col < len(line) {
		next, _ = utf8.DecodeRuneInString(line[b.Col:])
	}
	prev := rune(0)
	if a.Col > 0 {
		prev, _ = utf8.DecodeLastRuneInString(d.Line(a.Line)[:a.Col])
	}
	if a == b && next == ch {
		if _, isClose := opener(ch); isClose || ch == '"' || ch == '\'' || ch == '`' {
			d.Select(Pos{b.Line, b.Col + 1}, Pos{b.Line, b.Col + 1})
			return true
		}
	}
	cl, ok := closer(ch)
	if !ok {
		return false
	}
	if a != b { // around what is selected
		text := d.Range(a, b)
		d.edit(a, b, string(ch)+text+string(cl), stepOther)
		start := Pos{a.Line, a.Col + utf8.RuneLen(ch)}
		d.Select(start, after(start, text))
		return true
	}
	quote := cl == ch
	if quote && (isWordRune(prev) || isWordRune(next)) {
		return false
	}
	if next != 0 && !strings.ContainsRune(" \t)]};,", next) {
		return false
	}
	d.edit(a, b, string(ch)+string(cl), stepType)
	p := Pos{a.Line, a.Col + utf8.RuneLen(ch)}
	d.Select(p, p)
	return true
}

// matchBracket is the bracket that pairs with the one before or at the
// caret: both places, false if none
func (d *TextDoc) matchBracket(p Pos) (Pos, Pos, bool) {
	line := d.Line(p.Line)
	try := func(col int) (Pos, Pos, bool) {
		if col < 0 || col >= len(line) {
			return Pos{}, Pos{}, false
		}
		r := rune(line[col])
		if cl, ok := closer(r); ok && r != cl {
			if q, ok := d.scanBracket(Pos{p.Line, col}, r, cl, 1); ok {
				return Pos{p.Line, col}, q, true
			}
		}
		if op, ok := opener(r); ok {
			if q, ok := d.scanBracket(Pos{p.Line, col}, r, op, -1); ok {
				return Pos{p.Line, col}, q, true
			}
		}
		return Pos{}, Pos{}, false
	}
	if a, b, ok := try(p.Col - 1); ok {
		return a, b, true
	}
	return try(p.Col)
}

// scanBracket finds the pair of the bracket at p going forward (dir 1) or back
func (d *TextDoc) scanBracket(p Pos, self, pair rune, dir int) (Pos, bool) {
	depth := 0
	l, col := p.Line, p.Col
	for steps := 0; l >= 0 && l < len(d.lines) && steps < 200000; steps++ {
		line := d.lines[l]
		for col >= 0 && col < len(line) {
			switch rune(line[col]) {
			case self:
				depth++
			case pair:
				depth--
				if depth == 0 {
					return Pos{l, col}, true
				}
			}
			col += dir
		}
		l += dir
		if l < 0 || l >= len(d.lines) || abs(l-p.Line) > 5000 {
			break
		}
		col = 0
		if dir < 0 {
			col = len(d.lines[l]) - 1
		}
	}
	return Pos{}, false
}
