package ui

import (
	"os"
	"strings"
	"testing"
)

const goSample = `package main

import "fmt"

/* a comment
   on two lines */
func main() {
	s := ` + "`raw\nstring`" + `
	if x := 42; x > 0 {
		fmt.Println("hi\"", s, true, nil)
	}
}
`

func spanAt(spans []Span, col int) (Span, bool) {
	for _, s := range spans {
		if col >= s.From && col < s.To {
			return s, true
		}
	}
	return Span{}, false
}

func TestLanguages(t *testing.T) {
	if LanguageFor("main.go").Name != "Go" || LanguageFor("x/Dockerfile").Name != "Dockerfile" || LanguageFor("a.PY").Name != "Python" || LanguageFor("a.zzz") != nil {
		t.Fatal("by the name")
	}
	if LanguageNamed("typescript") == nil {
		t.Fatal("by its name")
	}
	c := &Ctx{theme: LightTheme()}
	sy := c.syntax()
	d := NewTextDoc(goSample)
	lang := LanguageNamed("Go")
	at := func(line int, word string) Span {
		col := strings.Index(d.Line(line), word)
		s, _ := spanAt(c.langSpans(d, lang, line), col)
		return s
	}
	if at(0, "package").Color != sy.Keyword || at(2, `"fmt"`).Color != sy.String {
		t.Fatal("keyword, string")
	}
	if s := at(5, "on two"); s.Color != sy.Comment { // inside the comment of two lines
		t.Fatal("comment", s)
	}
	if s := at(8, "string"); s.Color != sy.String { // the raw string's second line
		t.Fatal("raw string", s)
	}
	if at(9, "42").Color != sy.Number || at(10, "Println").Color != sy.Func || at(10, "true").Color != sy.Constant {
		t.Fatal("number, call, constant")
	}
	if s := at(10, `s, true`); s.Color == sy.String { // after a string with an escaped quote
		t.Fatal("the escape ended the string")
	}
	// an edit above moves what the lines start in
	d.Replace(Pos{4, 0}, Pos{4, 0}, "// ")
	if s := at(5, "on two"); s.Color == sy.Comment {
		t.Fatal("still a comment")
	}
	// every language colours a line of its own without a panic
	for _, l := range Languages() {
		for _, line := range []string{`x = "a" + 'b' # c // d -- e /* f */ <g h="i"> {"k": 1.5e-3} $v @dec`, "", "\t```", "**b** _i_ [l](u)"} {
			l.highlight(line, 0, sy)
			for st := uint16(0); st < 70; st += 7 {
				l.highlight(line, st, sy)
			}
		}
	}
	md := LanguageNamed("Markdown")
	if sp, _ := md.highlight("# Title", 0, sy); len(sp) == 0 || sp[0].Style != Bold {
		t.Fatal("heading")
	}
	html := LanguageNamed("HTML")
	if sp, st := html.highlight(`<a href="x" class=`, 0, sy); st != lsTag || len(sp) < 3 {
		t.Fatal("tag", st)
	}
}

func TestCarets(t *testing.T) {
	d := NewTextDoc("one\ntwo\nthree")
	d.Select(Pos{0, 3}, Pos{0, 3})
	d.AddCaret(Pos{1, 3})
	d.AddCaret(Pos{2, 5})
	d.AddCaret(Pos{2, 5}) // the same: one
	if n := len(d.Selections()); n != 3 {
		t.Fatal(n)
	}
	d.editAll(stepType, func(_ int, s Sel) (Pos, Pos, string) { return s.Anchor, s.Caret, "!" })
	d.editAll(stepType, func(_ int, s Sel) (Pos, Pos, string) { return s.Anchor, s.Caret, "\n" })
	if d.Text() != "one!\n\ntwo!\n\nthree!\n" {
		t.Fatalf("%q", d.Text())
	}
	if s := d.Selections(); len(s) != 3 || s[0].Caret != (Pos{1, 0}) || s[2].Caret != (Pos{5, 0}) {
		t.Fatal(s)
	}
	d.Undo()
	if d.Text() != "one!\ntwo!\nthree!" {
		t.Fatalf("%q", d.Text())
	}
	d.Undo()
	if d.Text() != "one\ntwo\nthree" || len(d.Selections()) != 3 {
		t.Fatalf("%q %v", d.Text(), d.Selections())
	}
	d.Redo()
	if d.Text() != "one!\ntwo!\nthree!" {
		t.Fatalf("%q", d.Text())
	}
	// selections that meet become one
	d.SetSelections([]Sel{{Pos{0, 0}, Pos{0, 3}}, {Pos{0, 2}, Pos{1, 1}}})
	if s := d.Selections(); len(s) != 1 || s[0].Anchor != (Pos{0, 0}) || s[0].Caret != (Pos{1, 1}) {
		t.Fatal(s)
	}
}

func TestEditorCode(t *testing.T) {
	d := NewTextDoc("let a = 1;\nlet b = a + a;\nlet c = a;")
	o := &EditorOptions{AutoClose: true, MatchBrackets: true, Occurrences: true, Folding: true, LineNumbers: true,
		Language: LanguageNamed("JavaScript")}
	tt, _ := editorTester(d, o)
	defer tt.Close()
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	// Ctrl+D: the word, then its next places; typing changes them all
	d.Select(Pos{0, 4}, Pos{0, 4})
	tt.Key(KeyD, Mods{Ctrl: true})
	tt.Key(KeyD, Mods{Ctrl: true})
	tt.Key(KeyD, Mods{Ctrl: true})
	if n := len(d.Selections()); n != 3 {
		t.Fatal("selections", n, d.Selections())
	}
	tt.Type("x")
	if got := d.Text(); got != "let x = 1;\nlet b = x + x;\nlet c = a;" {
		t.Fatalf("%q", got)
	}
	tt.Key(KeyZ, Mods{Ctrl: true})
	if !strings.HasPrefix(d.Text(), "let a = 1;\nlet b = a + a") {
		t.Fatalf("%q", d.Text())
	}
	tt.Key(KeyEsc, Mods{})
	tt.Key(KeyL, Mods{Ctrl: true, Shift: true}) // all its places
	if n := len(d.Selections()); n != 4 {       // the word, not the a of "let"
		t.Fatal("all", n)
	}
	tt.Key(KeyEsc, Mods{})
	// a caret more by Alt and a click; End and typing at both
	d.Select(Pos{0, 0}, Pos{0, 0})
	n := tt.Ctx.shown.find(mustID(tt, "ed"))
	g := tt.Ctx.editorGeomOf(n.r, n.ext.(*editorView), n.val)
	tt.Hold(Mods{Alt: true})
	tt.ClickAt(g.text.Min.X+300, g.text.Min.Y+5) // the end of the first line
	tt.Hold(Mods{})
	d.AddCaret(Pos{2, 0})
	tt.Key(KeyEnd, Mods{})
	tt.Type(" //")
	if got := d.Text(); !strings.HasSuffix(got, "let c = a; //") || !strings.HasPrefix(got, "let a = 1; //") {
		t.Fatalf("%q", got)
	}
	tt.Key(KeyEsc, Mods{})
	// the brackets close themselves, step over, go with Backspace
	d.SetText("")
	tt.Type("f(")
	if d.Text() != "f()" || d.caret.Col != 2 {
		t.Fatalf("%q %v", d.Text(), d.caret)
	}
	tt.Type("x)")
	if d.Text() != "f(x)" {
		t.Fatalf("%q", d.Text())
	}
	tt.Type(" {")
	tt.Key(KeyEnter, Mods{})
	if d.Text() != "f(x) {\n    \n}" || d.caret != (Pos{1, 4}) {
		t.Fatalf("%q %v", d.Text(), d.caret)
	}
	d.SetText("a[]")
	d.Select(Pos{0, 2}, Pos{0, 2})
	tt.Key(KeyBackspace, Mods{})
	if d.Text() != "a" {
		t.Fatalf("%q", d.Text())
	}
	if a, b, ok := NewTextDoc("x = (a[1] + {b})").matchBracket(Pos{0, 4}); !ok || a.Col != 4 || b.Col != 15 {
		t.Fatal(a, b, ok)
	}
	// lines: moved, copied, commented, deleted
	d.SetText("a\nb\nc")
	d.Select(Pos{1, 0}, Pos{1, 0})
	tt.Key(KeyUp, Mods{Alt: true})
	if d.Text() != "b\na\nc" || d.caret.Line != 0 {
		t.Fatalf("%q", d.Text())
	}
	tt.Key(KeyDown, Mods{Alt: true, Shift: true})
	if d.Text() != "b\nb\na\nc" || d.caret.Line != 1 {
		t.Fatalf("%q %v", d.Text(), d.caret)
	}
	tt.Key(KeySlash, Mods{Ctrl: true})
	if d.Text() != "b\n// b\na\nc" {
		t.Fatalf("%q", d.Text())
	}
	tt.Key(KeySlash, Mods{Ctrl: true})
	if d.Text() != "b\nb\na\nc" {
		t.Fatalf("%q", d.Text())
	}
	tt.Key(KeyK, Mods{Ctrl: true, Shift: true})
	if d.Text() != "b\na\nc" {
		t.Fatalf("%q", d.Text())
	}
	tt.Key(KeyZ, Mods{Ctrl: true})
	tt.Key(KeyZ, Mods{Ctrl: true})
	tt.Key(KeyZ, Mods{Ctrl: true})
	if d.Text() != "b\nb\na\nc" {
		t.Fatalf("undo of the comment: %q", d.Text())
	}
	noDamageMiss(t, tt)
}

func TestFolding(t *testing.T) {
	src := "func a() {\n\tx := 1\n\tif x {\n\t\ty()\n\t}\n}\n\nfunc b() {\n\treturn\n}"
	d := NewTextDoc(src)
	if d.FoldEnd(0) != 4 || d.FoldEnd(2) != 3 || d.FoldEnd(1) != -1 || d.FoldEnd(7) != 8 {
		t.Fatal(d.FoldEnd(0), d.FoldEnd(2), d.FoldEnd(1), d.FoldEnd(7))
	}
	o := &EditorOptions{Folding: true, LineNumbers: true}
	tt, _ := editorTester(d, o)
	defer tt.Close()
	r, _ := tt.Find("ed")
	// the arrow of the first line folds it
	n := tt.Ctx.shown.find(mustID(tt, "ed"))
	v := n.ext.(*editorView)
	g := tt.Ctx.editorGeomOf(n.r, v, n.val)
	tt.ClickAt(g.numbers.Max.X-6, g.text.Min.Y+g.lh/2)
	if !d.Folded(0) {
		t.Fatal("not folded")
	}
	v = tt.Ctx.shown.find(n.id).ext.(*editorView)
	if v.rowsN != 6 || v.rows[1].line != 5 {
		t.Fatalf("rows %d, second %d", v.rowsN, v.rows[1].line)
	}
	// a line added above moves the fold with it
	d.Replace(Pos{0, 0}, Pos{0, 0}, "// top\n")
	if !d.Folded(1) || d.Folded(0) {
		t.Fatal("the fold did not move", d.folds)
	}
	// the caret going into it unfolds it
	d.Select(Pos{3, 1}, Pos{3, 1})
	tt.Ctx.Wake()
	tt.Settle()
	if d.Folded(1) {
		t.Fatal("still folded")
	}
	tt.Key(KeyLeftBracket, Mods{Ctrl: true, Shift: true})
	if !d.Folded(3) {
		t.Fatal("not folded by the key", d.folds)
	}
	_ = r
	if dir := os.Getenv("SHOTS"); dir != "" {
		code := NewTextDoc(goSample + "\nfunc f(a, b int) int {\n\treturn a + b // -> != <= ==\n}\n")
		code.Fold(13, true)
		code.Select(Pos{11, 0}, Pos{11, 0})
		code.AddCaret(Pos{10, 2})
		tt2 := NewTester(Options{Width: 520, Height: 360}, func(u *Ctx) {
			u.Editor("code", code, &EditorOptions{LineNumbers: true, Folding: true, MatchBrackets: true, CurrentLine: true,
				Language: LanguageNamed("Go"), Ligatures: true})
		})
		defer tt2.Close()
		r, _ := tt2.Find("code")
		tt2.ClickAt(r.Max.X-40, r.Min.Y+8)
		code.Select(Pos{11, 1}, Pos{11, 1})
		code.AddCaret(Pos{9, 21})
		tt2.Ctx.Wake()
		tt2.Settle()
		tt2.SavePNG(dir + "/editor.png")
		th := DarkTheme()
		tt2.Ctx.SetTheme(th)
		tt2.Ctx.Wake()
		tt2.Settle()
		tt2.SavePNG(dir + "/editor-dark.png")
	}
}

func TestLigatures(t *testing.T) {
	for _, s := range []string{"a -> b", "x != y", "if a <= b", "a === b", "x => y", "a := 1"} {
		ls := ligaturesOf(s, Mono)
		if len(ls) < 2 {
			t.Errorf("%q: %v", s, ls)
		}
	}
	if ls := ligaturesOf("plain text, a - b", Mono); ls != nil {
		t.Fatal(ls)
	}
	if ls := ligaturesOf("a -> b", 0); ls != nil {
		t.Fatal("not of the interface's font")
	}
	// the glyph of the ligature has ink; the text is as wide as before
	gf := glyphFaceOf(Mono, 26)
	ink := false
	for _, l := range ligaturesOf("->", Mono) {
		if m := gf.mask(l.gid, 0); len(m.pix) > 0 {
			ink = true
		}
	}
	if !ink {
		t.Fatal("no glyph drawn")
	}
}
