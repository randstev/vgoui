package ui

import (
	"fmt"
	"testing"
)

// A table that keeps left to right in a mirrored window keeps the room of
// its bar on the right: its first column is not cut
func TestRTLTableInner(t *testing.T) {
	tb := &Table{Columns: []Column{{Title: "Name", Width: 150}, {Title: "Size", Width: 80}}}
	frac := 0.3
	tt := NewTester(Options{Width: 600, Height: 300}, func(u *Ctx) {
		u.SetRTL(true)
		u.SplitH("s", &frac, func() { u.Label("tree") }, func() {
			u.Table("t", tb, 50, func(r, c int) { u.Label(fmt.Sprint("Applications", c)) })
		})
	})
	defer tt.Close()
	for i := range tt.Ctx.shown.nodes {
		n := &tt.Ctx.shown.nodes[i]
		if n.kind == kTable {
			if n.inner.Min.X != n.r.Min.X+1 || n.inner.Max.X >= n.r.Max.X-1 {
				t.Fatalf("table %v inner %v: the bar's room is not on the right", n.r, n.inner)
			}
			return
		}
	}
	t.Fatal("no table")
}

// A TabStrip in a mirrored window: the first tab on the right, clicks and
// drags as seen
func TestRTLTabStrip(t *testing.T) {
	sel := 0
	tabs := []Tab{{Title: "one"}, {Title: "two"}, {Title: "three"}}
	var res TabStripResult
	tt := NewTester(Options{Width: 500, Height: 200}, func(u *Ctx) {
		u.SetRTL(true)
		res = u.TabStrip("tabs", &sel, tabs)
		if res.From >= 0 {
			tb := tabs[res.From]
			tabs = append(tabs[:res.From], tabs[res.From+1:]...)
			tabs = append(tabs[:res.To], append([]Tab{tb}, tabs[res.To:]...)...)
		}
	})
	defer tt.Close()
	one, _ := tt.Find("one")
	two, _ := tt.Find("two")
	if !(one.Min.X > two.Max.X-1) || one.Max.X < 450 {
		t.Fatalf("one %v two %v: not from the right", one, two)
	}
	tt.Click("two")
	if sel != 1 {
		t.Fatalf("sel %d after a click on two", sel)
	}
	// "one" dragged to the left of "three": the end
	three, _ := tt.Find("three")
	tt.Drag(one.Min.X+one.Dx()/2, one.Min.Y+one.Dy()/2, three.Min.X+3, three.Min.Y+three.Dy()/2)
	if tabs[2].Title != "one" {
		t.Fatalf("tabs %v after a drag of one to the end", tabs)
	}
	if b, _ := tt.Find("one"); b.Max.X > three.Max.X {
		t.Fatalf("one at %v, three was at %v", b, three)
	}
}
