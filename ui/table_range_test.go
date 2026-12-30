package ui

import "testing"

// A range is of rows there are: where nothing was selected before, and
// where the rows have gone
func TestTableRange(t *testing.T) {
	table := Table{Columns: []Column{{Title: "A", Width: 100}}, Multi: true}
	rows := 5
	check := func(name string) {
		t.Helper()
		for _, r := range table.SelectedRows() {
			if r < 0 || r >= rows {
				t.Fatalf("%s: the row %d of %d is selected", name, r, rows)
			}
		}
	}
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Table("t", &table, rows, func(row, col int) { u.Labelf("row %d", row) })
		check("in the view")
	})
	defer tt.Close()
	tt.Key(KeyTab, Mods{})
	table.SelectOnly(-1)
	tt.Key(KeyDown, Mods{Shift: true})
	check("none before")
	if len(table.SelectedRows()) == 0 {
		t.Fatal("nothing is selected")
	}
	table.SelectOnly(-1)
	tt.Key(KeyEnd, Mods{Shift: true})
	check("to the end")
	rows = 2
	tt.Ctx.Wake()
	tt.Settle()
	tt.Key(KeyUp, Mods{Shift: true})
	check("the rows went")
	rows = 0
	tt.Ctx.Wake()
	tt.Settle()
	tt.Key(KeyDown, Mods{Shift: true})
	tt.Key(KeyA, Mods{Ctrl: true})
	rows = 3
	tt.Ctx.Wake()
	tt.Settle()
	tt.Key(KeyDown, Mods{Shift: true})
	check("and came again")
}
