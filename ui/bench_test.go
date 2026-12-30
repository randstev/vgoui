package ui

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkEditorPass(b *testing.B) {
	var sb strings.Builder
	for i := range 200000 {
		fmt.Fprintf(&sb, "\tline %d of a long file with some words in it\n", i)
	}
	d := NewTextDoc(sb.String())
	tt := NewTester(Options{Width: 800, Height: 600}, func(u *Ctx) {
		u.Editor("ed", d, &EditorOptions{LineNumbers: true, CurrentLine: true})
	})
	defer tt.Close()
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+100, r.Min.Y+100)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Type("x")
		tt.w.Paint()
	}
}

func BenchmarkTablePass(b *testing.B) {
	tb := &Table{Columns: []Column{{Title: "A"}, {Title: "B"}, {Title: "C"}}}
	tt := NewTester(Options{Width: 800, Height: 600}, func(u *Ctx) {
		u.Table("t", tb, 1000000, func(r, c int) { u.Label(fmt.Sprint(r*3 + c)) })
	})
	defer tt.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Key(KeyDown, Mods{})
		tt.w.Paint()
	}
}
