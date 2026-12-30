package ui

import (
	"fmt"
	"slices"
	"testing"
)

type person struct {
	name string
	age  int
}

func tableTester(people []person, tb *Table) (*Tester, *TableResult) {
	var last TableResult
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) {
		res := u.Table("people", tb, len(people), func(r, col int) {
			switch col {
			case 0:
				u.Label(people[r].name)
			case 1:
				u.Label(fmt.Sprint(people[r].age))
			}
		})
		if res.Sorted {
			slices.SortStableFunc(people, func(a, b person) int {
				d := 0
				if tb.SortCol == 0 {
					d = cmpStr(a.name, b.name)
				} else {
					d = a.age - b.age
				}
				if tb.Desc {
					d = -d
				}
				return d
			})
			tb.ClearSelection()
		}
		if res.Sorted || res.Selected || res.Activated {
			last = res
		}
	})
	return tt, &last
}

func cmpStr(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func TestTable(t *testing.T) {
	var people []person
	for i := range 1000 {
		people = append(people, person{fmt.Sprintf("p%04d", (i*7919)%1000), i % 90})
	}
	tb := &Table{Columns: []Column{{Title: "Name", Width: 150}, {Title: "Age", Width: 80, Align: AlignEnd}}, Multi: true}
	tt, last := tableTester(people, tb)
	defer tt.Close()
	r, ok := tt.Find("people")
	if !ok {
		t.Fatal("no table")
	}
	n := tt.Ctx.shown.find(mustID(tt, "people"))
	v := n.ext.(*tableView)
	g := tt.Ctx.tableGeom(n.r, v)
	if rows := countKind(tt, kTableRow); rows > 20 || rows < 5 {
		t.Fatalf("%d rows recorded", rows)
	}
	// sort by the name
	tt.ClickAt(g.head.Min.X+20, g.head.Min.Y+5)
	if !last.Sorted || people[0].name != "p0000" || people[1].name != "p0001" {
		t.Fatalf("sort: %+v %v", *last, people[:2])
	}
	tt.ClickAt(g.head.Min.X+20, g.head.Min.Y+5)
	if !tb.Desc || people[0].name != "p0999" {
		t.Fatalf("sort descending: %v", people[:2])
	}
	// select rows
	y := func(row int) int { return g.body.Min.Y + row*v.rowH + v.rowH/2 }
	tt.ClickAt(g.body.Min.X+30, y(1))
	if !tb.IsSelected(1) || tb.Cursor != 1 || !last.Selected {
		t.Fatalf("click: %v", tb.SelectedRows())
	}
	tt.Hold(Mods{Shift: true})
	tt.ClickAt(g.body.Min.X+30, y(4))
	tt.Hold(Mods{})
	if got := tb.SelectedRows(); !slices.Equal(got, []int{1, 2, 3, 4}) {
		t.Fatalf("shift click: %v", got)
	}
	tt.Key(KeyDown, Mods{Shift: true})
	if got := tb.SelectedRows(); !slices.Equal(got, []int{1, 2, 3, 4, 5}) {
		t.Fatalf("shift down: %v", got)
	}
	tt.Key(KeyEnd, Mods{})
	if got := tb.SelectedRows(); !slices.Equal(got, []int{999}) || tb.Cursor != 999 {
		t.Fatalf("end: %v", got)
	}
	v = tt.Ctx.shown.find(n.id).ext.(*tableView)
	if v.offY < float64(990*v.rowH-g.body.Dy()) {
		t.Fatalf("not scrolled to the end: %v", v.offY)
	}
	tt.Key(KeyEnter, Mods{})
	if !last.Activated {
		t.Fatal("Enter did not activate")
	}
	// resize the first column by its edge
	ex := g.head.Min.X + 150
	tt.Drag(ex, g.head.Min.Y+5, ex+50, g.head.Min.Y+5)
	if tb.Columns[0].Width != 200 {
		t.Fatalf("resize: %d", tb.Columns[0].Width)
	}
	if tb.Desc != true || tb.SortCol != 0 {
		t.Fatal("a resize sorted")
	}
	_ = r
}

func mustID(tt *Tester, key string) uint64 {
	for _, n := range tt.Ctx.shown.nodes {
		if n.key == key {
			return n.id
		}
	}
	return 0
}

func countKind(tt *Tester, k kind) int {
	n := 0
	for _, m := range tt.Ctx.shown.nodes {
		if m.kind == k {
			n++
		}
	}
	return n
}
