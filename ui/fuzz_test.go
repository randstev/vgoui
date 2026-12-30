package ui

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

// offset converts a position to a byte offset in the text
func offsetOf(text string, p Pos) int {
	lines := strings.Split(text, "\n")
	off := 0
	for i := 0; i < p.Line; i++ {
		off += len(lines[i]) + 1
	}
	return off + p.Col
}

func randPos(r *rand.Rand, d *TextDoc) Pos {
	l := r.Intn(d.Lines())
	line := d.Line(l)
	c := 0
	if len(line) > 0 {
		c = r.Intn(len(line) + 1)
		for c < len(line) && !utf8.RuneStart(line[c]) {
			c++
		}
	}
	return Pos{l, c}
}

var pieces = []string{"a", "bc", "\n", "x\ny", "é", "世界", "", " ", "\n\n", "tab\t"}

// TestTextDocModel edits a document at random and checks it against a
// plain string, then undoes everything and redoes it
func TestTextDocModel(t *testing.T) {
	for seed := int64(1); seed <= 200; seed++ {
		r := rand.New(rand.NewSource(seed))
		start := "hello\nworld"
		d := NewTextDoc(start)
		model := start
		history := []string{model}
		for step := 0; step < 60; step++ {
			a, b := randPos(r, d), randPos(r, d)
			if b.Less(a) {
				a, b = b, a
			}
			s := pieces[r.Intn(len(pieces))]
			oa, ob := offsetOf(model, a), offsetOf(model, b)
			kind := stepKind(r.Intn(3))
			d.edit(a, b, s, kind)
			if r.Intn(4) == 0 {
				d.BreakGroup()
			}
			model = model[:oa] + s + model[ob:]
			if got := d.Text(); got != model {
				t.Fatalf("seed %d step %d: %q, want %q", seed, step, got, model)
			}
			history = append(history, model)
		}
		// undo all the way: the start comes back
		for d.CanUndo() {
			d.Undo()
		}
		if d.Text() != start {
			t.Fatalf("seed %d: undo all gives %q", seed, d.Text())
		}
		for d.CanRedo() {
			d.Redo()
		}
		if d.Text() != model {
			t.Fatalf("seed %d: redo all gives %q, want %q", seed, d.Text(), model)
		}
		_ = history
	}
}

// TestWrapLineInvariants: rows start in order on rune boundaries, and each
// row but one of a single character fits the width
func TestWrapLineInvariants(t *testing.T) {
	tt := NewTester(Options{Width: 100, Height: 100}, func(u *Ctx) {})
	defer tt.Close()
	c := tt.Ctx
	f := fontSpec{Mono, 13}
	r := rand.New(rand.NewSource(7))
	words := []string{"a", "word", "longerword", "x", "мир", "世界", "\t", "  ", "supercalifragilistic"}
	for n := 0; n < 300; n++ {
		var b strings.Builder
		for k := r.Intn(30); k >= 0; k-- {
			b.WriteString(words[r.Intn(len(words))])
			if r.Intn(3) > 0 {
				b.WriteByte(' ')
			}
		}
		line := b.String()
		width := float64(20 + r.Intn(200))
		starts := c.wrapLine(line, width, 4, f)
		if starts[0] != 0 {
			t.Fatal("the first row does not start at 0")
		}
		for k := 1; k < len(starts); k++ {
			if starts[k] <= starts[k-1] || !utf8.RuneStart(line[starts[k]]) {
				t.Fatalf("%q at %v: bad starts %v", line, width, starts)
			}
		}
		for k := range starts {
			e := len(line)
			if k+1 < len(starts) {
				e = starts[k+1]
			}
			seg := strings.TrimRight(line[starts[k]:e], " ")
			w := c.colX(line, starts[k]+len(seg), 4, f) - c.colX(line, starts[k], 4, f)
			if w > width+0.01 && utf8.RuneCountInString(seg) > 1 {
				t.Fatalf("%q at %v: row %q is %v wide", line, width, seg, w)
			}
		}
	}
}
