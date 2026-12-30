package ui

import "testing"

func TestTextDocEdits(t *testing.T) {
	d := NewTextDoc("one\ntwo\r\nthree")
	if d.Lines() != 3 || d.Line(1) != "two" {
		t.Fatalf("lines %q", d.lines)
	}
	end := d.Replace(Pos{0, 1}, Pos{2, 2}, "X\nY")
	if d.Text() != "oX\nYree" || end != (Pos{1, 1}) {
		t.Fatalf("replace across lines: %q %v", d.Text(), end)
	}
	d.Undo()
	if d.Text() != "one\ntwo\nthree" {
		t.Fatalf("undo: %q", d.Text())
	}
	d.Redo()
	if d.Text() != "oX\nYree" {
		t.Fatalf("redo: %q", d.Text())
	}
	d.Insert(d.End(), "\n\nend")
	if d.Lines() != 4 || d.Line(3) != "end" {
		t.Fatalf("insert lines: %q", d.lines)
	}
}

func TestTextDocMerge(t *testing.T) {
	d := NewTextDoc("")
	for _, ch := range "hello" {
		d.edit(d.caret, d.caret, string(ch), stepType)
	}
	d.edit(d.caret, d.caret, "\n", stepType)
	for _, ch := range "world" {
		d.edit(d.caret, d.caret, string(ch), stepType)
	}
	if d.Text() != "hello\nworld" {
		t.Fatal(d.Text())
	}
	if !d.Modified() {
		t.Fatal("not modified")
	}
	d.Undo()
	if d.Text() != "hello\n" {
		t.Fatalf("one undo should take the typed word: %q", d.Text())
	}
	d.Undo()
	d.Undo()
	if d.Text() != "" || d.Modified() {
		t.Fatalf("all undone: %q modified %v", d.Text(), d.Modified())
	}
	// Backspace runs merge too
	d.SetText("abcdef")
	for i := 6; i > 3; i-- {
		d.edit(Pos{0, i - 1}, Pos{0, i}, "", stepDelete)
	}
	if d.Text() != "abc" || d.caret != (Pos{0, 3}) {
		t.Fatalf("backspace %q %v", d.Text(), d.caret)
	}
	d.Undo()
	if d.Text() != "abcdef" {
		t.Fatalf("one undo of the deletes: %q", d.Text())
	}
}

func TestTextDocFind(t *testing.T) {
	d := NewTextDoc("Go is fun\nGOLANG go\nno")
	a, b, ok := d.Find("go", Pos{0, 1}, 0)
	if !ok || a != (Pos{1, 0}) || b != (Pos{1, 2}) {
		t.Fatalf("find: %v %v %v", a, b, ok)
	}
	a, _, _ = d.Find("go", Pos{1, 3}, FindCase)
	if a != (Pos{1, 7}) {
		t.Fatalf("case: %v", a)
	}
	a, _, _ = d.Find("go", Pos{2, 0}, 0) // wraps
	if a != (Pos{0, 0}) {
		t.Fatalf("wrap: %v", a)
	}
	a, _, _ = d.Find("go", Pos{1, 7}, FindBackwards)
	if a != (Pos{1, 0}) {
		t.Fatalf("back: %v", a)
	}
	a, _, _ = d.Find("go", Pos{1, 0}, FindWord)
	if a != (Pos{1, 7}) {
		t.Fatalf("word: %v", a)
	}
	n := d.ReplaceAll("go", "Rust", 0)
	if n != 3 || d.Text() != "Rust is fun\nRustLANG Rust\nno" {
		t.Fatalf("replace all %d %q", n, d.Text())
	}
	d.Undo()
	if d.Text() != "Go is fun\nGOLANG go\nno" {
		t.Fatalf("undo replace all: %q", d.Text())
	}
}
