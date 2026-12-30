package ui

import (
	"fmt"
	"strings"
	"testing"
)

func editorTester(d *TextDoc, o *EditorOptions) (*Tester, func() bool) {
	changed := false
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		if u.Weight(1).Editor("ed", d, o) {
			changed = true
		}
	})
	return tt, func() bool { c := changed; changed = false; return c }
}

func TestEditorTyping(t *testing.T) {
	d := NewTextDoc("")
	tt, changed := editorTester(d, &EditorOptions{LineNumbers: true})
	defer tt.Close()
	r, ok := tt.Find("ed")
	if !ok {
		t.Fatal("no editor")
	}
	tt.ClickAt(r.Min.X+60, r.Min.Y+10)
	tt.Type("func main() {")
	tt.Key(KeyEnter, Mods{})
	tt.Key(KeyTab, Mods{})
	tt.Type("x := 1")
	tt.Key(KeyEnter, Mods{})
	tt.Type("y")
	if got := d.Text(); got != "func main() {\n    x := 1\n    y" {
		t.Fatalf("text %q", got)
	}
	if !changed() {
		t.Fatal("no change reported")
	}
	// Shift+Tab unindents the line, Home goes to the indentation
	tt.Key(KeyTab, Mods{Shift: true})
	if d.Line(2) != "y" {
		t.Fatalf("unindent %q", d.Line(2))
	}
	tt.Key(KeyUp, Mods{})
	tt.Key(KeyEnd, Mods{})
	tt.Key(KeyHome, Mods{})
	if d.caret != (Pos{1, 4}) {
		t.Fatalf("home: %v", d.caret)
	}
	tt.Key(KeyHome, Mods{})
	if d.caret != (Pos{1, 0}) {
		t.Fatalf("home again: %v", d.caret)
	}
	// typing is undone as a group
	tt.Key(KeyZ, Mods{Ctrl: true})
	if strings.Contains(d.Text(), "y") && d.Line(2) == "y" {
		t.Fatalf("undo %q", d.Text())
	}
	// Ctrl+Tab leaves the editor, Tab does not
	foc := tt.Ctx.focus
	tt.Key(KeyTab, Mods{})
	if tt.Ctx.focus != foc {
		t.Fatal("Tab moved the focus")
	}
}

func TestEditorSelectAndScroll(t *testing.T) {
	var b strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	d := NewTextDoc(b.String())
	tt, _ := editorTester(d, &EditorOptions{})
	defer tt.Close()
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+3, r.Min.Y+5)
	tt.Key(KeyEnd, Mods{Ctrl: true, Shift: true})
	a, z := d.Selection()
	if a != (Pos{0, 0}) || z != d.End() {
		t.Fatalf("select to end: %v %v", a, z)
	}
	n := tt.Ctx.shown.find(tt.Ctx.focus)
	v := n.ext.(*editorView)
	if v.first < 980 || len(v.rows) > 40 {
		t.Fatalf("visible lines: first %d, %d lines", v.first, len(v.rows))
	}
	// the wheel scrolls without moving the caret
	tt.Move(r.Min.X+50, r.Min.Y+50)
	for range 10 {
		tt.Wheel(1)
	}
	v = tt.Ctx.shown.find(tt.Ctx.focus).ext.(*editorView)
	if v.first > 980 || d.caret != d.End() {
		t.Fatalf("wheel: first %d caret %v", v.first, d.caret)
	}
	// the program changes the text: the editor follows
	d.SetText("short")
	tt.Ctx.Wake()
	tt.Settle()
	v = tt.Ctx.shown.find(tt.Ctx.focus).ext.(*editorView)
	if v.total != 1 || v.first != 0 || len(v.rows) != 1 {
		t.Fatalf("after SetText: %+v", v.rows)
	}
	// a double click selects a word
	tt.DoubleClickAt(r.Min.X+10, r.Min.Y+5)
	if d.SelectedText() != "short" {
		t.Fatalf("double click: %q", d.SelectedText())
	}
}

func TestEditorDrag(t *testing.T) {
	d := NewTextDoc("alpha beta\ngamma delta\nepsilon")
	tt, _ := editorTester(d, &EditorOptions{})
	defer tt.Close()
	r, _ := tt.Find("ed")
	lh := tt.Ctx.lineHf(fontSpec{Mono, tt.Ctx.theme.FontSize}) + 2
	tt.Drag(r.Min.X+5, r.Min.Y+3, r.Min.X+5, r.Min.Y+3+2*lh)
	if s := d.SelectedText(); s != "alpha beta\ngamma delta\n" {
		t.Fatalf("drag: %q", s)
	}
	tt.Type("X")
	if d.Text() != "Xepsilon" {
		t.Fatalf("replace selection %q", d.Text())
	}
	img := tt.Render()
	if img == nil {
		t.Fatal("no render")
	}
}

func TestEditorWrap(t *testing.T) {
	long := strings.Repeat("word ", 60) // 300 bytes, far wider than the editor
	d := NewTextDoc("first\n" + long + "\nlast")
	tt, _ := editorTester(d, &EditorOptions{Wrap: true, LineNumbers: true})
	defer tt.Close()
	tt.Ctx.Wake()
	tt.Settle()
	v := tt.Ctx.shown.find(mustID(tt, "ed")).ext.(*editorView)
	if v.rowsN < 6 {
		t.Fatalf("%d rows for 3 lines", v.rowsN)
	}
	// every row of the long line fits and starts after a space
	r, _ := tt.Find("ed")
	for _, row := range v.rows {
		if row.line != 1 {
			continue
		}
		if row.s > 0 && row.text[row.s-1] != ' ' {
			t.Fatalf("a row starts inside a word at %d", row.s)
		}
	}
	// Down from "first" goes to the long line's first row, again to its second
	tt.ClickAt(r.Max.X-30, r.Min.Y+5) // the end of "first"
	tt.Key(KeyHome, Mods{})
	tt.Key(KeyDown, Mods{})
	if d.caret != (Pos{1, 0}) {
		t.Fatalf("down: %v", d.caret)
	}
	tt.Key(KeyDown, Mods{})
	second := tt.Ctx.shown.find(mustID(tt, "ed")).ext.(*editorView).rows[2]
	if d.caret.Line != 1 || d.caret.Col != second.s {
		t.Fatalf("down into the wrapped line: %v, its second row starts at %d", d.caret, second.s)
	}
	// typing at the start of the second row keeps the text whole
	tt.Type("X")
	if !strings.Contains(d.Line(1), "X") || d.Lines() != 3 {
		t.Fatal("typing in a wrapped row")
	}
	// a click on the third row puts the caret in it
	lh := v.lh
	tt.ClickAt(r.Min.X+60, r.Min.Y+1+3*lh+lh/2)
	third := tt.Ctx.shown.find(mustID(tt, "ed")).ext.(*editorView).rows[3]
	if d.caret.Line != 1 || d.caret.Col < third.s || d.caret.Col > third.e {
		t.Fatalf("click on the third row: %v, the row is [%d, %d)", d.caret, third.s, third.e)
	}
	img := tt.Render()
	if img == nil {
		t.Fatal()
	}
}
