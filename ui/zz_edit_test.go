package ui

import (
	"github.com/randstev/vgoui/internal/platform"
	"image/color"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// folding the part the caret is in, by the key, leaves the caret visible
// (no panic on the hidden line)
func TestZZFoldHidesCaret(t *testing.T) {
	d := NewTextDoc("func a() {\n\tx := 1\n\ty := 2\n}\n")
	tt, _ := editorTester(d, &EditorOptions{Folding: true, LineNumbers: true})
	defer tt.Close()
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+60, r.Min.Y+5)
	d.Select(Pos{2, 2}, Pos{2, 2})
	tt.Ctx.Wake()
	tt.Settle()
	tt.Key(KeyLeftBracket, Mods{Ctrl: true, Shift: true})
	if !d.Folded(0) {
		t.Fatal("not folded", d.folds)
	}
	if d.caret != (Pos{0, 10}) { // to the line that hides it
		t.Fatal(d.caret)
	}
	tt.Key(KeyRight, Mods{}) // into the fold: it opens
	if d.caret != (Pos{1, 0}) || d.Folded(0) {
		t.Fatal(d.caret, d.folds)
	}
	tt.Key(KeyEnd, Mods{})
	tt.Type("z")
	if d.Line(1) != "\tx := 1z" {
		t.Fatalf("%q", d.Line(1))
	}
	// the arrow folds it with the caret inside too
	d.Select(Pos{2, 3}, Pos{2, 3})
	d.AddCaret(Pos{1, 1})
	tt.Ctx.Wake()
	tt.Settle()
	n := tt.Ctx.shown.find(mustID(tt, "ed"))
	g := tt.Ctx.editorGeomOf(n.r, n.ext.(*editorView), n.val)
	tt.ClickAt(g.numbers.Max.X-6, g.text.Min.Y+g.lh/2)
	if !d.Folded(0) || len(d.Selections()) != 1 || d.caret != (Pos{0, 10}) {
		t.Fatal(d.folds, d.Selections())
	}
	tt.Redraw()
}

// every language gives spans in order, inside the line and on rune
// boundaries, whatever the line and the state it starts in
func TestZZLanguageSpans(t *testing.T) {
	sy := (&Ctx{theme: LightTheme()}).syntax()
	bits := []string{"\"", "'", "`", "\"\"\"", "'''", "/*", "*/", "//", "#", "--", "<!--", "-->", "<", ">", "</", "<имя", " атр=\"з\"", "&amp;",
		"${", "}", "$x", "@d", "1e+", "0x1F", ".5", "\\", "\t", " ", "мир", "世界", "👩‍👩‍👧", "é", "\xff", "a", "if", "(", "[[", "]]", "**", "_", "```", "~~~", "- ", "[l](u)", ":", "="}
	r := newRand(3)
	for _, l := range Languages() {
		for n := 0; n < 300; n++ {
			var b []byte
			for k := r.Intn(8); k >= 0; k-- {
				b = append(b, bits[r.Intn(len(bits))]...)
			}
			line := string(b)
			for _, st := range []uint16{lsNone, lsComment, lsTag, lsFence, lsRaw, lsRaw + 1, lsLong, lsLong + 1, 200} {
				spans, _ := l.highlight(line, st, sy)
				at := 0
				for _, s := range spans {
					if s.From < at || s.To <= s.From || s.To > len(line) {
						t.Fatalf("%s %q state %d: bad span %v in %v", l.Name, line, st, s, spans)
					}
					if !runeEdge(line, s.From) || !runeEdge(line, s.To) {
						t.Fatalf("%s %q state %d: span %v cuts a character", l.Name, line, st, s)
					}
					at = s.To
				}
			}
		}
	}
}

func runeEdge(s string, i int) bool { return i <= 0 || i >= len(s) || utf8.RuneStart(s[i]) }

func newRand(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }

// spans of a program's Highlight past the line's end (a stale cache) do not
// break the painting
func TestZZHighlightPastEnd(t *testing.T) {
	d := NewTextDoc("abc\n\tx\nlonger line here")
	o := &EditorOptions{Highlight: func(l int, s string) []Span {
		return []Span{{From: 1, To: 2, Color: color.NRGBA{255, 0, 0, 255}}, {From: 10, To: 20, Color: color.NRGBA{0, 0, 255, 255}}, {From: 30, To: 25}}
	}}
	tt, _ := editorTester(d, o)
	defer tt.Close()
	tt.Redraw()
	o.Ligatures = true
	tt.Ctx.Wake()
	tt.Settle()
	tt.Redraw()
}

func posOf(text string, off int) Pos {
	l := strings.Count(text[:off], "\n")
	return Pos{l, off - (strings.LastIndexByte(text[:off], '\n') + 1)}
}

// TestZZMultiCaretModel types, deletes and pastes at several carets and
// selections at random and checks the text and the carets against a
// plain string; undo gives back the text and the selections, redo the edit
func TestZZMultiCaretModel(t *testing.T) {
	texts := []string{"", "a", "hello world\nfoo bar\n\nbaz", "é世界\n👩‍👩‍👧 x\r\ny\tz", "aaaa\naaaa"}
	ins := []string{"x", "", "\n", "é", "ab\ncd", "\t"}
	for seed := int64(1); seed <= 300; seed++ {
		r := newRand(seed)
		d := NewTextDoc(texts[r.Intn(len(texts))])
		for step := 0; step < 12; step++ {
			var sels []Sel
			for k := 1 + r.Intn(4); k > 0; k-- {
				a := randPos(r, d)
				b := a
				if r.Intn(3) == 0 {
					b = randPos(r, d)
				}
				sels = append(sels, Sel{a, b})
			}
			d.SetSelections(sels)
			sels = d.Selections()
			// no two overlap, and the main one is first
			text := d.Text()
			type rng struct{ a, b, i int }
			var rs []rng
			for i, s := range sels {
				a, b := order(s.Anchor, s.Caret)
				rs = append(rs, rng{offsetOf(text, a), offsetOf(text, b), i})
			}
			slices.SortFunc(rs, func(x, y rng) int { return x.a - y.a })
			for k := 1; k < len(rs); k++ {
				if rs[k].a < rs[k-1].b || rs[k].a == rs[k-1].b && (rs[k].a == rs[k].b || rs[k-1].a == rs[k-1].b) {
					t.Fatalf("seed %d: selections overlap: %v", seed, sels)
				}
			}
			kind := stepType
			s := ins[r.Intn(len(ins))]
			del := r.Intn(3) == 0
			if del {
				kind, s = stepDelete, ""
				for k := range rs {
					if rs[k].a == rs[k].b {
						p := d.runeLeft(posOf(text, rs[k].a))
						rs[k].a = offsetOf(text, p)
					}
				}
				bad := false
				for k := 1; k < len(rs); k++ {
					if rs[k].a < rs[k-1].b {
						bad = true // a character cut by a caret: not in the model
					}
				}
				if bad {
					continue
				}
			}
			want, shift := "", 0
			carets := make([]int, len(sels))
			at := 0
			for _, x := range rs {
				want += text[at:x.a] + s
				at = x.b
				if del {
					carets[x.i] = x.a + shift
				} else {
					carets[x.i] = x.a + shift + len(s)
				}
				shift += len(s) - (x.b - x.a)
			}
			want += text[at:]
			before := d.Selections()
			d.editAll(kind, func(i int, sl Sel) (Pos, Pos, string) {
				if del {
					a, b := order(sl.Anchor, sl.Caret)
					if a == b {
						a = d.runeLeft(a)
					}
					return a, b, ""
				}
				return sl.Anchor, sl.Caret, s
			})
			if got := d.Text(); got != want {
				t.Fatalf("seed %d step %d: %q, want %q (sels %v, %q del %v)", seed, step, got, want, before, s, del)
			}
			gotC := map[Pos]bool{}
			for _, sl := range d.Selections() {
				gotC[sl.Caret] = true
			}
			for _, o := range carets {
				if !gotC[posOf(want, o)] {
					t.Fatalf("seed %d step %d: no caret at %v: %v (text %q)", seed, step, posOf(want, o), d.Selections(), want)
				}
			}
			if text != want {
				d.Undo()
				if d.Text() != text {
					t.Fatalf("seed %d: undo gives %q, want %q", seed, d.Text(), text)
				}
				if got := d.Selections(); !slices.Equal(got, before) {
					t.Fatalf("seed %d: undo gives the selections %v, want %v", seed, got, before)
				}
				d.Redo()
				if d.Text() != want {
					t.Fatalf("seed %d: redo gives %q", seed, d.Text())
				}
			}
		}
	}
}

// the comment toggled on lines of different indentation keeps each caret
// by its character
func TestZZToggleCommentCarets(t *testing.T) {
	d := NewTextDoc("// a\n    //b\n\t// c")
	d.Select(Pos{0, 4}, Pos{0, 4})
	d.AddCaret(Pos{1, 2}) // in the indentation
	d.AddCaret(Pos{1, 7}) // after b
	d.AddCaret(Pos{2, 4}) // before c
	d.toggleComment("//")
	if d.Text() != "a\n    b\n\tc" {
		t.Fatalf("%q", d.Text())
	}
	want := []Pos{{0, 1}, {1, 2}, {1, 5}, {2, 1}}
	got := d.Selections()
	for i, w := range want {
		if got[i].Caret != w || got[i].Anchor != w {
			t.Fatalf("caret %d: %v, want %v (%v)", i, got[i], w, got)
		}
	}
	d.Undo()
	if d.Text() != "// a\n    //b\n\t// c" || len(d.Selections()) != 4 {
		t.Fatalf("%q %v", d.Text(), d.Selections())
	}
	// in: at the least indentation, the carets after it move on
	d.SetText("  x\n\n    y")
	d.Select(Pos{0, 3}, Pos{0, 3})
	d.AddCaret(Pos{2, 1})
	d.toggleComment("#")
	if d.Text() != "  # x\n\n  #   y" {
		t.Fatalf("%q", d.Text())
	}
	if s := d.Selections(); s[0].Caret != (Pos{0, 5}) || s[1].Caret != (Pos{2, 1}) {
		t.Fatal(s)
	}
}

// the lines moved, copied and deleted at the edges of the text
func TestZZLineOpsEdges(t *testing.T) {
	d := NewTextDoc("")
	d.moveLines(true)
	d.moveLines(false)
	d.deleteLines()
	d.duplicateLines(true)
	if d.Text() != "\n" || d.caret != (Pos{1, 0}) {
		t.Fatalf("%q %v", d.Text(), d.caret)
	}
	d.SetText("a\nb\nc")
	d.Select(Pos{0, 1}, Pos{0, 1})
	d.moveLines(true) // at the top: nothing
	d.Select(Pos{2, 1}, Pos{2, 1})
	d.moveLines(false) // at the bottom: nothing
	if d.Text() != "a\nb\nc" || d.CanUndo() {
		t.Fatalf("%q", d.Text())
	}
	d.Select(Pos{2, 1}, Pos{2, 1})
	d.moveLines(true)
	if d.Text() != "a\nc\nb" || d.caret != (Pos{1, 1}) {
		t.Fatalf("%q %v", d.Text(), d.caret)
	}
	d.Undo()
	if d.Text() != "a\nb\nc" || d.caret != (Pos{2, 1}) {
		t.Fatalf("undo %q %v", d.Text(), d.caret)
	}
	// a selection of whole lines (to the next one's start) moves those only
	d.Select(Pos{0, 0}, Pos{1, 0})
	d.moveLines(false)
	if d.Text() != "b\na\nc" || d.anchor != (Pos{1, 0}) || d.caret != (Pos{2, 0}) {
		t.Fatalf("%q %v %v", d.Text(), d.anchor, d.caret)
	}
	// the last line deleted takes the newline before it
	d.Select(Pos{2, 1}, Pos{2, 1})
	d.deleteLines()
	if d.Text() != "b\na" || d.caret.Line != 1 {
		t.Fatalf("%q %v", d.Text(), d.caret)
	}
	d.Select(Pos{0, 0}, d.End())
	d.deleteLines()
	if d.Text() != "" || d.caret != (Pos{}) {
		t.Fatalf("%q %v", d.Text(), d.caret)
	}
	d.Undo()
	if d.Text() != "b\na" {
		t.Fatalf("%q", d.Text())
	}
	// copied down from the last line, the carets go with the copy
	d.Select(Pos{1, 1}, Pos{1, 1})
	d.duplicateLines(true)
	if d.Text() != "b\na\na" || d.caret != (Pos{2, 1}) {
		t.Fatalf("%q %v", d.Text(), d.caret)
	}
	// with CRLF in what comes in
	d.SetText("x\r\ny\r\n")
	if d.Lines() != 3 || d.Line(0) != "x" {
		t.Fatal(d.Lines(), d.Line(0))
	}
	d.Select(Pos{0, 0}, Pos{0, 0})
	d.moveLines(false)
	if d.Text() != "y\nx\n" {
		t.Fatalf("%q", d.Text())
	}
}

// a text box selects, copies, cuts and pastes by the keys; a password
// box shows dots and gives nothing to copy
func TestZZTextBoxClipboard(t *testing.T) {
	s, pw, other := "héllo wörld", "s3cr3t👩‍👩‍👧", ""
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		u.TextBox("t", &s)
		u.Password("pw", &pw)
		u.TextBox("o", &other)
	})
	defer tt.Close()
	platform.ClipboardSetText("")
	tt.Click("t")
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Key(KeyC, Mods{Ctrl: true})
	if c, _ := platform.ClipboardGetText(); c != s {
		t.Fatalf("copy %q", c)
	}
	tt.Key(KeyEnd, Mods{})
	tt.Key(KeyLeft, Mods{Ctrl: true, Shift: true}) // the last word
	tt.Key(KeyX, Mods{Ctrl: true})
	if c, _ := platform.ClipboardGetText(); c != "wörld" || s != "héllo " {
		t.Fatalf("cut %q, left %q", c, s)
	}
	tt.Key(KeyHome, Mods{})
	platform.ClipboardSetText("a\r\nb\tc\x01")
	tt.Key(KeyV, Mods{Ctrl: true})
	if s != "a b chéllo " {
		t.Fatalf("paste %q", s)
	}
	tt.Key(KeyZ, Mods{Ctrl: true})
	if s != "héllo " {
		t.Fatalf("undo %q", s)
	}
	tt.Key(KeyY, Mods{Ctrl: true})
	if s != "a b chéllo " {
		t.Fatalf("redo %q", s)
	}
	// the password
	platform.ClipboardSetText("before")
	tt.Click("pw")
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Key(KeyC, Mods{Ctrl: true})
	tt.Key(KeyInsert, Mods{Ctrl: true})
	tt.Key(KeyX, Mods{Ctrl: true})
	if c, _ := platform.ClipboardGetText(); c != "before" || pw != "s3cr3t👩‍👩‍👧" {
		t.Fatalf("the password went to the clipboard: %q, %q", c, pw)
	}
	if dump := tt.Dump(); strings.Contains(dump, "s3cr3t") || strings.Contains(dump, "👩") {
		t.Fatal("the password is in the dump:\n" + dump)
	}
	if n := tt.Ctx.shown.find(mustID(tt, "pw")); strings.Trim(n.text, "•") != "" {
		t.Fatalf("dots %q", n.text)
	}
	// Backspace takes the whole emoji, one dot
	tt.Key(KeyEnd, Mods{})
	tt.Key(KeyBackspace, Mods{})
	if pw != "s3cr3t" {
		t.Fatalf("%q", pw)
	}
	// keys with nothing to do, then undo
	tt.Click("o")
	tt.Type("x")
	tt.Key(KeyBackspace, Mods{})
	tt.Key(KeyBackspace, Mods{}) // nothing to take: no error
	tt.Key(KeyDelete, Mods{})
	tt.Key(KeyZ, Mods{Ctrl: true})
	if other != "x" {
		t.Fatalf("%q", other)
	}
}

// the keys of Suggest: down opens and goes along, up wraps, Enter picks
func TestZZSuggestKeys(t *testing.T) {
	s := ""
	items := []string{"apple", "apricot", "banana", "grape"}
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Suggest("fruit", &s, items)
	})
	defer tt.Close()
	tt.Click("fruit")
	tt.Type("ap")
	if !tt.Has("apple") || !tt.Has("grape") || tt.Has("banana") {
		t.Fatal(tt.Dump())
	}
	tt.Key(KeyUp, Mods{}) // from none: the last
	tt.Key(KeyEnter, Mods{})
	if s != "grape" {
		t.Fatalf("%q", s)
	}
	if tt.Has("apple") {
		t.Fatal("still open\n" + tt.Dump())
	}
	tt.Key(KeyDown, Mods{}) // opens: all but what is there
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyEnter, Mods{})
	if s != "grape" && s != "apricot" {
		t.Fatalf("%q", s)
	}
	tt.Key(KeyBackspace, Mods{Ctrl: true})
	tt.Type("zz")
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyEnter, Mods{}) // nothing offered
	if s != "zz" {
		t.Fatalf("%q", s)
	}
	tt.Key(KeyEsc, Mods{})
}

// several carets copy their selections a line each and paste them back
// each to its own, whichever caret is the main one
func TestZZMultiCaretCopyPaste(t *testing.T) {
	d := NewTextDoc("one\ntwo\nthree")
	tt, _ := editorTester(d, &EditorOptions{})
	defer tt.Close()
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+40, r.Min.Y+5)
	d.Select(Pos{2, 0}, Pos{2, 5}) // the main one last
	d.SetSelections([]Sel{{Pos{2, 0}, Pos{2, 5}}, {Pos{0, 0}, Pos{0, 3}}, {Pos{1, 0}, Pos{1, 3}}})
	tt.Key(KeyC, Mods{Ctrl: true})
	if c, _ := platform.ClipboardGetText(); c != "one\ntwo\nthree" {
		t.Fatalf("%q", c)
	}
	tt.Key(KeyV, Mods{Ctrl: true})
	if d.Text() != "one\ntwo\nthree" {
		t.Fatalf("pasted back: %q", d.Text())
	}
	d.SetSelections([]Sel{{Pos{2, 0}, Pos{2, 5}}, {Pos{0, 0}, Pos{0, 3}}, {Pos{1, 0}, Pos{1, 3}}})
	tt.Key(KeyX, Mods{Ctrl: true})
	if d.Text() != "\n\n" || len(d.Selections()) != 3 {
		t.Fatalf("%q %v", d.Text(), d.Selections())
	}
	tt.Key(KeyZ, Mods{Ctrl: true})
	if d.Text() != "one\ntwo\nthree" || len(d.Selections()) != 3 {
		t.Fatalf("%q %v", d.Text(), d.Selections())
	}
}

// in wrapped long lines Down goes on row by row to the end and Up back to
// the start; the caret stops at the starts of characters only
func TestZZWrapCaretWalk(t *testing.T) {
	long := strings.Repeat("word ", 40) + strings.Repeat("x", 150) + strings.Repeat("👩‍👩‍👧é", 30) + " שלום עולם " + strings.Repeat("\tab", 20)
	d := NewTextDoc("short\n" + long + "\n\n" + long + "\nend")
	o := &EditorOptions{Wrap: true, LineNumbers: true}
	tt, _ := editorTester(d, o)
	defer tt.Close()
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+60, r.Min.Y+5)
	d.Select(Pos{}, Pos{})
	tt.Ctx.Wake()
	tt.Settle()
	check := func() {
		t.Helper()
		line := d.Line(d.caret.Line)
		if clusterStart(line, d.caret.Col) != d.caret.Col {
			t.Fatalf("caret %v inside a character of %q", d.caret, line)
		}
	}
	prev := d.caret
	for n := 0; d.caret != d.End(); n++ {
		if n > 500 {
			t.Fatal("Down does not reach the end", d.caret)
		}
		tt.Key(KeyDown, Mods{})
		check()
		if !prev.Less(d.caret) {
			t.Fatalf("Down went from %v to %v", prev, d.caret)
		}
		prev = d.caret
	}
	for n := 0; d.caret != (Pos{}); n++ {
		if n > 500 {
			t.Fatal("Up does not reach the start", d.caret)
		}
		tt.Key(KeyUp, Mods{})
		check()
		if !d.caret.Less(prev) {
			t.Fatalf("Up went from %v to %v", prev, d.caret)
		}
		prev = d.caret
	}
	// Right across the whole text (left to right) stops at every character once
	d.SetText(strings.ReplaceAll(d.Text(), " שלום עולם ", ""))
	steps := 0
	for d.caret != d.End() {
		tt.Key(KeyRight, Mods{})
		check()
		if steps++; steps > 5000 {
			t.Fatal("Right does not reach the end")
		}
	}
	// typing at the end of a wrapped row, and undo
	d.Select(Pos{1, 200}, Pos{1, 200})
	was := d.Line(1)
	tt.Type("Z")
	tt.Key(KeyZ, Mods{Ctrl: true})
	if d.Line(1) != was {
		t.Fatal("undo")
	}
	tt.Redraw()
}

// wrapped rows start between characters, not inside an emoji or before an accent
func TestZZWrapClusters(t *testing.T) {
	tt := NewTester(Options{Width: 100, Height: 100}, func(u *Ctx) {})
	defer tt.Close()
	c := tt.Ctx
	f := fontSpec{Mono, 13}
	for _, line := range []string{strings.Repeat("👩‍👩‍👧", 20), strings.Repeat("é̂", 60), strings.Repeat("🇫🇷x", 30), "a ́" + strings.Repeat("b", 80), "👩‍👩‍👧"} {
		for _, width := range []float64{5, 20, 50, 130} {
			starts := c.wrapLine(line, width, 4, f)
			for k, s := range starts {
				if clusterStart(line, s) != s || k > 0 && (s <= starts[k-1] || s >= len(line)) {
					t.Fatalf("%q at %v: rows %v", line, width, starts)
				}
			}
		}
	}
}

// stray bytes of invalid UTF-8 are characters of their own: the caret goes
// over them, and stays inside a valid one never
func TestZZInvalidUTF8Caret(t *testing.T) {
	bad := "a\x80\x80b\xffé\xe4\xb8c"
	d := NewTextDoc(bad)
	p := Pos{}
	for n := 0; p != d.End(); n++ {
		q := d.clamp(d.runeRight(p))
		if !p.Less(q) || n > 20 {
			t.Fatalf("stuck at %v (%v)", p, q)
		}
		p = q
	}
	for n := 0; p != (Pos{}); n++ {
		q := d.clamp(d.runeLeft(p))
		if !q.Less(p) || n > 20 {
			t.Fatalf("stuck at %v (%v)", p, q)
		}
		p = q
	}
	if c := d.clamp(Pos{0, 6}); c.Col != 5 { // inside é
		t.Fatal(c)
	}
	d.Select(Pos{0, 2}, Pos{0, 2})
	d.ReplaceSelection("Z")
	if d.Text() != "a\x80Z\x80b\xffé\xe4\xb8c" {
		t.Fatalf("%q", d.Text())
	}
	// in a text box
	s := bad
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) { u.TextBox("t", &s) })
	defer tt.Close()
	tt.Click("t")
	tt.Key(KeyHome, Mods{})
	for range 3 {
		tt.Key(KeyRight, Mods{})
	}
	tt.Type("Z")
	if s != "a\x80\x80Zb\xffé\xe4\xb8c" {
		t.Fatalf("%q", s)
	}
}

// TestZZEditorMonkey presses keys at random in editors of every option over
// odd texts: no panic, the carets stay inside the text on rune starts, and
// undoing everything gives the text back
func TestZZEditorMonkey(t *testing.T) {
	texts := []string{"", "x", "func a() {\n\tif b {\n\t\tc(\"s\")\n\t}\n}\n", "שלום עולם abc\n👩‍👩‍👧é 🇫🇷\r\n\t\ttab", "a\x80\x80b\xff\n/* open\n`raw", strings.Repeat("long line ", 60)}
	type key struct {
		k Key
		m Mods
	}
	ctrl, sh, alt := Mods{Ctrl: true}, Mods{Shift: true}, Mods{Alt: true}
	keys := []key{{KeyLeft, Mods{}}, {KeyRight, Mods{}}, {KeyUp, Mods{}}, {KeyDown, Mods{}}, {KeyLeft, sh}, {KeyRight, Mods{Shift: true, Ctrl: true}},
		{KeyDown, sh}, {KeyHome, Mods{}}, {KeyEnd, Mods{}}, {KeyEnd, ctrl}, {KeyPageDown, Mods{}}, {KeyPageUp, sh},
		{KeyBackspace, Mods{}}, {KeyDelete, Mods{}}, {KeyBackspace, ctrl}, {KeyDelete, ctrl}, {KeyEnter, Mods{}}, {KeyTab, Mods{}}, {KeyTab, sh},
		{KeyD, ctrl}, {KeyL, Mods{Ctrl: true, Shift: true}}, {KeyEsc, Mods{}}, {KeyUp, Mods{Ctrl: true, Alt: true}}, {KeyDown, Mods{Ctrl: true, Alt: true}},
		{KeyUp, alt}, {KeyDown, alt}, {KeyDown, Mods{Alt: true, Shift: true}}, {KeyUp, Mods{Alt: true, Shift: true}}, {KeyK, Mods{Ctrl: true, Shift: true}},
		{KeySlash, ctrl}, {KeyLeftBracket, Mods{Ctrl: true, Shift: true}}, {KeyRightBracket, Mods{Ctrl: true, Shift: true}},
		{KeyA, ctrl}, {KeyC, ctrl}, {KeyX, ctrl}, {KeyV, ctrl}, {KeyZ, ctrl}, {KeyY, ctrl}}
	chars := []string{"a", " ", "(", ")", "\"", "{", "}", "é", "ש", "👍", "[", "'", "\u0301", "\u200d", "🇫"}
	for seed := int64(1); seed <= 40; seed++ {
		r := newRand(seed)
		start := texts[int(seed)%len(texts)]
		d := NewTextDoc(start)
		o := &EditorOptions{LineNumbers: true, Folding: true, AutoClose: true, MatchBrackets: true, Occurrences: true,
			CurrentLine: true, Ligatures: true, Wrap: seed%2 == 0, TabChars: seed%3 == 0, Language: Languages()[int(seed)%len(Languages())]}
		tt, _ := editorTester(d, o)
		rc, _ := tt.Find("ed")
		tt.ClickAt(rc.Min.X+50, rc.Min.Y+5)
		if seed%4 == 1 {
			d.FoldAll(true)
		}
		for step := 0; step < 150; step++ {
			switch n := r.Intn(10); {
			case n < 6:
				k := keys[r.Intn(len(keys))]
				tt.Key(k.k, k.m)
			case n < 9:
				tt.Type(chars[r.Intn(len(chars))])
			default:
				tt.Hold(Mods{Alt: r.Intn(2) == 0})
				tt.ClickAt(rc.Min.X+r.Intn(rc.Dx()), rc.Min.Y+r.Intn(rc.Dy()))
				tt.Hold(Mods{})
			}
			for _, s := range d.Selections() {
				for _, p := range []Pos{s.Anchor, s.Caret} {
					if p != d.clamp(p) {
						t.Fatalf("seed %d step %d: %v outside the text or inside a rune", seed, step, p)
					}
				}
			}
			if step%30 == 0 {
				tt.Redraw()
			}
		}
		tt.Redraw()
		for d.CanUndo() {
			d.Undo()
		}
		if d.Text() != strings.ReplaceAll(start, "\r\n", "\n") {
			t.Fatalf("seed %d: undo all gives %q", seed, d.Text())
		}
		tt.Close()
	}
}

// a wrapped line that goes right to left, coloured and with ligatures
func TestZZWrapRTLLigatures(t *testing.T) {
	d := NewTextDoc("x := \"שלום\" + 1 " + strings.Repeat("y\t-> z ", 40))
	tt, _ := editorTester(d, &EditorOptions{Wrap: true, Ligatures: true, Language: LanguageNamed("Go")})
	defer tt.Close()
	tt.Redraw()
}

// TestZZTextBoxMonkey: keys at random in a text box and a password box;
// the text stays what the model says for the plain ones
func TestZZTextBoxMonkey(t *testing.T) {
	type key struct {
		k Key
		m Mods
	}
	ctrl, sh := Mods{Ctrl: true}, Mods{Shift: true}
	keys := []key{{KeyLeft, Mods{}}, {KeyRight, Mods{}}, {KeyLeft, sh}, {KeyRight, Mods{Shift: true, Ctrl: true}}, {KeyLeft, ctrl},
		{KeyHome, Mods{}}, {KeyEnd, sh}, {KeyBackspace, Mods{}}, {KeyDelete, Mods{}}, {KeyBackspace, ctrl}, {KeyDelete, ctrl},
		{KeyA, ctrl}, {KeyC, ctrl}, {KeyX, ctrl}, {KeyV, ctrl}, {KeyZ, ctrl}, {KeyY, ctrl}, {KeyZ, Mods{Ctrl: true, Shift: true}}, {KeyInsert, sh}}
	chars := []string{"a", " ", "é", "ש", "👍", "́", "‍", "🇫", "x"}
	for seed := int64(1); seed <= 20; seed++ {
		r := newRand(seed)
		s, pw := "héllo שלום 👩‍👩‍👧", "a\x80b"
		tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
			u.TextBox("t", &s)
			u.Password("p", &pw)
		})
		for step := 0; step < 150; step++ {
			if step%50 == 0 {
				tt.Click([]string{"t", "p"}[r.Intn(2)])
			}
			if r.Intn(3) == 0 {
				tt.Type(chars[r.Intn(len(chars))])
			} else {
				k := keys[r.Intn(len(keys))]
				tt.Key(k.k, k.m)
			}
			for _, id := range []string{"t", "p"} {
				n := tt.Ctx.shown.find(mustID(tt, id))
				st := state[textState](tt.Ctx, n.id)
				text := map[string]string{"t": s, "p": pw}[id]
				if st.caret < 0 || st.caret > len(text) || runeStart(text, st.caret) != st.caret {
					t.Fatalf("seed %d step %d: caret %d in %q", seed, step, st.caret, text)
				}
			}
		}
		tt.Redraw()
		tt.Close()
	}
}

// the brackets that close themselves at the edges, around a selection, and
// undone with what was selected
func TestZZAutoCloseEdges(t *testing.T) {
	d := NewTextDoc("")
	o := &EditorOptions{AutoClose: true, MatchBrackets: true, Language: LanguageNamed("Go")}
	tt, _ := editorTester(d, o)
	defer tt.Close()
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+40, r.Min.Y+5)
	tt.Key(KeyBackspace, Mods{}) // at the start of an empty text
	tt.Key(KeyEnter, Mods{})
	tt.Type("(")
	if d.Text() != "\n()" {
		t.Fatalf("%q", d.Text())
	}
	tt.Key(KeyBackspace, Mods{})
	tt.Key(KeyBackspace, Mods{}) // and the line
	if d.Text() != "" {
		t.Fatalf("%q", d.Text())
	}
	tt.Type("ab")
	tt.Key(KeyHome, Mods{})
	tt.Type("(\"") // before a word: as they are
	if d.Text() != "(\"ab" {
		t.Fatalf("%q", d.Text())
	}
	tt.Key(KeyEnd, Mods{})
	tt.Type("\"") // after a word: one quote
	if d.Text() != "(\"ab\"" {
		t.Fatalf("%q", d.Text())
	}
	// around the selection, and undo gives the selection back
	d.SetText("x wörd y")
	d.Select(Pos{0, 2}, Pos{0, 7})
	tt.Type("[")
	if d.Text() != "x [wörd] y" || d.anchor != (Pos{0, 3}) || d.caret != (Pos{0, 8}) {
		t.Fatalf("%q %v %v", d.Text(), d.anchor, d.caret)
	}
	tt.Key(KeyZ, Mods{Ctrl: true})
	if a, c := d.Selection(); d.Text() != "x wörd y" || a != (Pos{0, 2}) || c != (Pos{0, 7}) {
		t.Fatalf("%q %v %v", d.Text(), a, c)
	}
	// typed over a selection, undone: the selection is back
	tt.Type("Q")
	tt.Type("R")
	tt.Key(KeyZ, Mods{Ctrl: true})
	if a, c := d.Selection(); d.Text() != "x wörd y" || a != (Pos{0, 2}) || c != (Pos{0, 7}) {
		t.Fatalf("%q %v %v", d.Text(), a, c)
	}
	// brackets that do not pair, at the ends of the text
	for _, s := range []string{"(", ")", "((]", "}", "x)"} {
		d.SetText(s)
		for col := 0; col <= len(s); col++ {
			if _, _, ok := d.matchBracket(Pos{0, col}); ok {
				t.Fatalf("%q at %d pairs", s, col)
			}
		}
	}
	d.SetText("{\n\n}")
	if a, b, ok := d.matchBracket(Pos{2, 1}); !ok || a != (Pos{2, 0}) || b != (Pos{0, 0}) {
		t.Fatal(a, b, ok)
	}
	tt.Redraw()
}

// Ctrl+D goes around the end of the text and stops when all are selected;
// Ctrl+Shift+L on the last word of the text
func TestZZOccurrences(t *testing.T) {
	d := NewTextDoc("ab x ab\nabc ab")
	d.Select(Pos{0, 5}, Pos{0, 5})
	for range 6 {
		d.addNextOccurrence()
	}
	if s := d.Selections(); len(s) != 3 || s[0].Anchor != (Pos{0, 5}) {
		t.Fatal(s)
	}
	d.Select(Pos{1, 6}, Pos{1, 6}) // at the very end
	d.selectAllOccurrences()
	if s := d.Selections(); len(s) != 3 {
		t.Fatal(s)
	}
	d.editAll(stepType, func(_ int, s Sel) (Pos, Pos, string) { return s.Anchor, s.Caret, "Z" })
	if d.Text() != "Z x Z\nabc Z" {
		t.Fatalf("%q", d.Text())
	}
	d.Undo()
	if s := d.Selections(); d.Text() != "ab x ab\nabc ab" || len(s) != 3 || s[0] != (Sel{Pos{1, 4}, Pos{1, 6}}) {
		t.Fatalf("%q %v", d.Text(), s)
	}
	// not a word: every place, also inside words
	d.SetText("a.b a.bc")
	d.Select(Pos{0, 1}, Pos{0, 2})
	d.selectAllOccurrences()
	if n := len(d.Selections()); n != 2 {
		t.Fatal(n)
	}
	// nothing at the caret on an empty line
	d.SetText("\n")
	d.Select(Pos{1, 0}, Pos{1, 0})
	d.selectAllOccurrences()
	d.addNextOccurrence()
	if n := len(d.Selections()); n != 1 {
		t.Fatal(n)
	}
}

// a very long line: keys and painting stay quick enough
func TestZZVeryLongLine(t *testing.T) {
	d := NewTextDoc(strings.Repeat("abc def ", 25000))
	o := &EditorOptions{Language: LanguageNamed("Go"), MatchBrackets: true, Occurrences: true, Wrap: true}
	tt, _ := editorTester(d, o)
	defer tt.Close()
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+40, r.Min.Y+5)
	tt.Key(KeyEnd, Mods{})
	tt.Type("x")
	tt.Key(KeyLeft, Mods{Ctrl: true, Shift: true})
	tt.Key(KeyHome, Mods{})
	tt.Redraw()
	if d.caret != (Pos{}) {
		t.Fatal(d.caret)
	}
}

// Shift+Tab with a caret unindents its line and leaves a caret, not the line
// selected (what is typed next would replace it)
func TestZZUnindentCaret(t *testing.T) {
	d := NewTextDoc("x\n        foo(1)\n\tbar")
	tt, _ := editorTester(d, &EditorOptions{})
	defer tt.Close()
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+40, r.Min.Y+5)
	d.Select(Pos{1, 11}, Pos{1, 11})
	tt.Key(KeyTab, Mods{Shift: true})
	if d.Line(1) != "    foo(1)" {
		t.Fatalf("%q", d.Line(1))
	}
	tt.Type("Z")
	if d.Line(1) != "    fooZ(1)" {
		t.Fatalf("%q", d.Line(1))
	}
	d.Select(Pos{2, 0}, Pos{2, 0}) // before the tab
	tt.Key(KeyTab, Mods{Shift: true})
	tt.Type("Q")
	if d.Line(2) != "Qbar" {
		t.Fatalf("%q", d.Line(2))
	}
}

// the bidi levels, the visual order and the ligatures of odd texts: no
// panic, the order a permutation, the ligatures on ASCII signs inside the text
func TestZZBidiLigaturesOdd(t *testing.T) {
	bits := []string{"->", "!=", "<=", "===", "=>", "::", "a", " ", "ש", "م", "1", "(", ")", "‮", "⁧", "⁩", "‍", "\xff", "é", "\t", "|>", "<!--", "www", "//"}
	r := newRand(11)
	for n := 0; n < 400; n++ {
		var b strings.Builder
		for k := r.Intn(10); k >= 0; k-- {
			b.WriteString(bits[r.Intn(len(bits))])
		}
		s := b.String()
		rs := []rune(s)
		lv := bidiLevels(rs)
		if len(lv) != len(rs) {
			t.Fatalf("%q: %d levels", s, len(lv))
		}
		ord := visualOrder(lv)
		seen := make([]bool, len(ord))
		for _, o := range ord {
			if o < 0 || o >= len(ord) || seen[o] {
				t.Fatalf("%q: order %v", s, ord)
			}
			seen[o] = true
		}
		for i := range s {
			rtlAt(s, i)
		}
		rtlAt(s, len(s))
		for _, l := range ligaturesOf(s, Mono) {
			if l.at < 0 || l.at >= len(s) || s[l.at] >= 0x80 {
				t.Fatalf("%q: %v", s, l)
			}
		}
	}
}

// Find against a plain search of the text: forward the first match at or
// after the place, backward the last one that ends at or before it, around
func TestZZFindModel(t *testing.T) {
	r := newRand(5)
	for n := 0; n < 400; n++ {
		var b strings.Builder
		for k := r.Intn(12); k >= 0; k-- {
			b.WriteString([]string{"a", "b", "ab", "\n", "é", " "}[r.Intn(6)])
		}
		text := b.String()
		d := NewTextDoc(text)
		needle := []string{"a", "ab", "ba", "é", "b b"}[r.Intn(5)]
		from := randPos(r, d)
		fo := offsetOf(text, from)
		var all []int
		for i := 0; i+len(needle) <= len(text); i++ {
			if text[i:i+len(needle)] == needle {
				all = append(all, i)
			}
		}
		want := -1
		for _, i := range all {
			if i >= fo {
				want = i
				break
			}
		}
		if want < 0 && len(all) > 0 {
			want = all[0]
		}
		a, _, ok := d.Find(needle, from, FindCase)
		if ok != (want >= 0) || ok && offsetOf(text, a) != want {
			t.Fatalf("%q in %q from %v: %v %v, want %d", needle, text, from, a, ok, want)
		}
		want = -1
		for _, i := range all {
			if i+len(needle) <= fo {
				want = i
			}
		}
		if want < 0 && len(all) > 0 {
			want = all[len(all)-1]
		}
		a, _, ok = d.Find(needle, from, FindCase|FindBackwards)
		if ok != (want >= 0) || ok && offsetOf(text, a) != want {
			t.Fatalf("back: %q in %q from %v: %v %v, want %d", needle, text, from, a, ok, want)
		}
	}
}
