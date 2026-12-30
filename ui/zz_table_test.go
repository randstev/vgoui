package ui

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// zzRow is a row of the data of these tests
type zzRow struct {
	name  string
	n     float64
	group string
	day   time.Time
}

func zzData(k int) []zzRow {
	var rs []zzRow
	for i := range k {
		rs = append(rs, zzRow{fmt.Sprintf("r%02d", i), float64(i), []string{"a", "b", "c"}[i%3],
			time.Date(2020+i%5, 1, 1, 0, 0, 0, 0, time.Local)})
	}
	return rs
}

func zzTable(rs *[]zzRow) *Table {
	return &Table{Multi: true, Columns: []Column{
		{Title: "Name", Value: func(r int) any { return (*rs)[r].name },
			Set: func(r int, v any) error { (*rs)[r].name = v.(string); return nil }},
		{Title: "N", Sum: SumTotal, Edit: EditNumber, Value: func(r int) any { return (*rs)[r].n },
			Set: func(r int, v any) error { (*rs)[r].n = v.(float64); return nil }},
		{Title: "Group", Value: func(r int) any { return (*rs)[r].group }},
		{Title: "Day", Value: func(r int) any { return (*rs)[r].day }},
	}}
}

// A filter "2020..2022" of a column of times is of years, not of numbers
func TestZZFilterTimeRange(t *testing.T) {
	rs := zzData(10)
	tb := zzTable(&rs)
	tb.Columns[3].Filter = "2020..2021"
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) { u.Table("t", tb, len(rs), nil) })
	defer tt.Close()
	if got := tb.Shown(); got != 4 {
		t.Fatalf("a range of years: %d rows shown, want 4 (%v)", got, tb.ShownRows())
	}
	tb.Columns[3].Filter = "> 2023"
	tt.Ctx.Wake()
	tt.Settle()
	if got := tb.Shown(); got != 2 {
		t.Fatalf("> 2023: %d rows shown", got)
	}
}

// Filters of all kinds, malformed ones too, do not panic and do what they say
func TestZZFilters(t *testing.T) {
	cases := []struct {
		f    string
		v    any
		want bool
	}{
		{"> 5", 6.0, true}, {"> 5", 5.0, false}, {">=5", 5, true}, {"< 5", "4", true},
		{"=abc", "ABC", true}, {"=abc", "abcd", false}, {"!abc", "xabc", false},
		{"1..9", 9, true}, {"1..9", 10, false}, {"^ab", "abc", true}, {"$bc", "abc", true},
		{"=", "", true}, {"=", "x", false}, {"!=", "x", true}, {"a | b", "b", true},
		{"!= 5", 5, false}, {"!= 5", 4, true},
	}
	for _, c := range cases {
		terms := compileFilter(c.f)
		got := false
		for k := range terms {
			if terms[k].match(c.v, formatValue(c.v)) {
				got = true
			}
		}
		if got != c.want {
			t.Errorf("%q on %v: %v", c.f, c.v, got)
		}
	}
	for _, f := range []string{"", "|", "||", ">", "<=", "..", "1..", "..1", "a..b", "=|", "!", "^", "$", "> |", "1..2..3", "\x00", "é..ü", "|=|"} {
		terms := compileFilter(f)
		for k := range terms {
			terms[k].match(3.0, "3")
			terms[k].match("x", "x")
			terms[k].match(nil, "")
			terms[k].match(time.Now(), "t")
		}
	}
}

// The text copied and pasted back is the same, whatever is in the cells
func TestZZCopyPasteRoundTrip(t *testing.T) {
	for _, s := range []string{"plain", `a "quoted" word`, "tab\there", "two\nlines", "", `"`} {
		got := parseTSV(quoteCell(s, '\t') + "\tx\n")
		if len(got) != 1 || len(got[0]) != 2 || got[0][0] != s || got[0][1] != "x" {
			t.Errorf("%q came back as %q", s, got)
		}
	}
	if got := parseTSV("a\tb\n\tc\n"); len(got) != 2 || len(got[1]) != 2 || got[1][0] != "" {
		t.Errorf("an empty cell: %q", got)
	}
	if got := parseTSV("\n\n"); got != nil {
		t.Errorf("nothing: %q", got)
	}
}

func zzCellsTester(rs *[]zzRow, tb *Table, res *TableResult) *Tester {
	return NewTester(Options{Width: 600, Height: 400}, func(u *Ctx) {
		r := u.Table("t", tb, len(*rs), nil)
		if r.Edited {
			*res = r
		}
	})
}

// Cells: copy and paste with odd text, more than the table, and with the
// cursor's column hidden
func TestZZCellsCopyPaste(t *testing.T) {
	rs := zzData(4)
	tb := zzTable(&rs)
	tb.Cells = true
	var res TableResult
	tt := zzCellsTester(&rs, tb, &res)
	defer tt.Close()
	tt.Key(KeyTab, Mods{})
	paste := func(s string) {
		platform.ClipboardSetText(s)
		tt.Key(KeyV, Mods{Ctrl: true})
	}
	paste("")
	paste("\t\t\t\t\t\t\n\n\n")
	paste("x\ny\tz\tq\tw\te\tr\nu\nv\nw\nx\ny\n") // ragged, larger than the table
	if rs[0].name != "x" || rs[1].name != "y" || rs[1].n != 1 || rs[3].name != "v" {
		t.Fatalf("pasted: %+v", rs)
	}
	if !res.Edited {
		t.Fatal("not edited")
	}
	rs[2].name = "a\tb \"c\""
	tb.Refresh()
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyC, Mods{Ctrl: true})
	got, _ := platform.ClipboardGetText()
	tt.Key(KeyUp, Mods{})
	paste(got)
	if rs[1].name != rs[2].name {
		t.Fatalf("copied %q, pasted %q", got, rs[1].name)
	}
	// the column of the cursor hidden
	tb.CursorCol = 0
	tb.Columns[0].Hidden = true
	tt.Ctx.Wake()
	tt.Settle()
	tt.Key(KeyC, Mods{Ctrl: true})
	paste("1")
	tt.Key(KeyRight, Mods{})
	tt.Key(KeyLeft, Mods{Shift: true})
	tt.Key(KeyC, Mods{Ctrl: true})
	// all hidden
	for k := range tb.Columns {
		tb.Columns[k].Hidden = true
	}
	tt.Ctx.Wake()
	tt.Settle()
	for _, k := range []Key{KeyC, KeyV, KeyA} {
		tt.Key(k, Mods{Ctrl: true})
	}
	for _, k := range []Key{KeyLeft, KeyRight, KeyHome, KeyEnd, KeyF2, KeyEnter, KeyDown, KeySpace} {
		tt.Key(k, Mods{})
	}
	tt.Type("q")
}

// CSV: quotes, separators, new lines
func TestZZExport(t *testing.T) {
	rs := []zzRow{{name: `a,b`}, {name: `say "hi"`}, {name: "x\ny"}, {name: "plain"}}
	tb := zzTable(&rs)
	tb.Columns[2].Hidden, tb.Columns[3].Hidden = true, true
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) { u.Table("t", tb, len(rs), nil) })
	defer tt.Close()
	want := "Name,N\n\"a,b\",0\n\"say \"\"hi\"\"\",0\n\"x\ny\",0\nplain,0\n"
	if got := tb.Export(','); got != want {
		t.Fatalf("CSV:\n%q\nwant\n%q", got, want)
	}
	for k := range tb.Columns {
		tb.Columns[k].Hidden = true
	}
	tb.Export(';')
}

// Layout and SetLayout, with columns that came and went
func TestZZLayout(t *testing.T) {
	rs := zzData(5)
	tb := zzTable(&rs)
	tb.Columns[1].Width, tb.Columns[2].Hidden, tb.Columns[3].Pin = 77, true, PinLeft
	tb.Columns[0].Filter = "r0"
	tb.Sort = []SortKey{{Col: 1, Desc: true}}
	tb.GroupBy = []int{2}
	tb.order = []int{3, 1, 0, 2}
	l := tb.Layout()

	tb2 := zzTable(&rs)
	tb2.Columns = append([]Column{{Title: "New"}}, tb2.Columns[:3]...) // Day went, New came
	if err := tb2.SetLayout(l); err != nil {
		t.Fatal(err)
	}
	if tb2.Columns[2].Width != 77 || !tb2.Columns[3].Hidden || tb2.Columns[1].Filter != "r0" {
		t.Fatalf("columns: %+v", tb2.Columns)
	}
	if !slices.Equal(tb2.Sort, []SortKey{{Col: 2, Desc: true}}) || !slices.Equal(tb2.GroupBy, []int{3}) {
		t.Fatalf("sort %v group %v", tb2.Sort, tb2.GroupBy)
	}
	if !slices.Equal(tb2.order, []int{2, 1, 3, 0}) {
		t.Fatalf("order %v", tb2.order)
	}
	for _, bad := range []string{"", "{", "null", `{"Columns":[{"ID":"Name"},{"ID":"Name"}]}`, `{"Sort":[{"ID":"zz"}]}`} {
		tb2.SetLayout(bad)
	}
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) { u.Table("t", tb2, len(rs), nil) })
	tt.Close()
}

// zzTree is a tree of rows with a loop: 0 -> 1, 2; 1 -> 0, 3; 2 -> 0, 1
func zzTreeKids(r int) []int {
	switch r {
	case -1:
		return []int{0, 5}
	case 0:
		return []int{1, 2, 0}
	case 1:
		return []int{0, 3, 2}
	case 2:
		return []int{0, 1, 4}
	}
	return nil
}

// A tree with loops in it: checks, sums, filters, keys stop
func TestZZTreeCycles(t *testing.T) {
	vals := []any{nil, nil, nil, 3.0, 4.0, 5.0}
	tb := &Table{Checks: true, Columns: []Column{
		{Title: "Name", Value: func(r int) any { return fmt.Sprintf("n%d", r) }},
		{Title: "V", Sum: SumTotal, Value: func(r int) any { return vals[r] }},
	}}
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) { u.TableTree("t", tb, zzTreeKids, nil) })
	defer tt.Close()
	done := make(chan bool)
	go func() {
		defer close(done)
		tb.ExpandAll(true)
		tb.Check(0, true)
		tb.checkState(0, true)
	}()
	select {
	case <-done:
	case <-time.After(slowness(2 * time.Second)):
		t.Fatal("Check or checkState of a loop does not end")
	}
	tt.Ctx.Wake()
	tt.Settle()
	tb.Columns[0].Filter = "n3"
	tt.Ctx.Wake()
	tt.Settle()
	if tb.Shown() != 1 {
		t.Fatalf("filtered: %d shown %v", tb.Shown(), tb.ShownRows())
	}
	tb.Columns[0].Filter = ""
	tt.Key(KeyTab, Mods{})
	tt.Key(platform.KeyNumpadAsterisk, Mods{})
	tt.Key(KeySpace, Mods{})
}

// The cursor of a tree stays on its row when a branch above it opens
func TestZZTreeCursorFollows(t *testing.T) {
	kids := map[int][]int{-1: {0, 1, 2}, 0: {10, 11, 12}}
	tb := &Table{Columns: []Column{{Title: "Name", Value: func(r int) any { return fmt.Sprintf("n%d", r) }}}}
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) { u.TableTree("t", tb, func(r int) []int { return kids[r] }, nil) })
	defer tt.Close()
	tb.SelectOnly(2)
	tt.Ctx.Wake()
	tt.Settle()
	tb.Expand(0, true)
	tt.Ctx.Wake()
	tt.Settle()
	if tb.Cursor != 2 {
		t.Fatalf("the cursor went to %d", tb.Cursor)
	}
	tt.Key(KeyTab, Mods{})
	tt.Key(KeyUp, Mods{})
	if tb.Cursor != 1 {
		t.Fatalf("up from 2: %d", tb.Cursor)
	}
	tb.ScrollTo(12)
	tt.Ctx.Wake()
	tt.Settle()
	tt.Key(KeyDown, Mods{})
	if tb.Cursor != 1 && tb.Cursor != 2 {
		t.Fatalf("after ScrollTo and down: %d", tb.Cursor)
	}
}

// A list whose rows went: the keys keep the selection among the rows
func TestZZListShrinks(t *testing.T) {
	count, sel := 20, 15
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.List("l", count, &sel, func(i int) { u.Labelf("row %d", i) })
	})
	defer tt.Close()
	tt.Key(KeyTab, Mods{})
	count = 3
	tt.Ctx.Wake()
	tt.Settle()
	for _, k := range []Key{KeyUp, KeyPageUp} {
		sel = 15
		tt.Key(k, Mods{})
		if sel < 0 || sel >= count {
			t.Fatalf("%v: sel %d of %d", k, sel, count)
		}
	}
}

// Empty tables, all rows filtered out, one row: the keys and the mouse
func TestZZEdges(t *testing.T) {
	for _, k := range []int{0, 1} {
		for _, cells := range []bool{false, true} {
			rs := zzData(k)
			tb := zzTable(&rs)
			tb.Cells, tb.Checks, tb.Detail = cells, true, func(int) {}
			tb.Columns[0].Pin = PinRight
			tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) { u.Table("t", tb, len(rs), nil) })
			tt.Key(KeyTab, Mods{})
			for _, f := range []string{"", "zzz"} {
				tb.Search = f
				tt.Ctx.Wake()
				tt.Settle()
				for _, key := range []Key{KeyDown, KeyUp, KeyEnd, KeyHome, KeyPageDown, KeyPageUp, KeyLeft, KeyRight, KeyEnter, KeySpace, KeyF2, platform.KeyNumpadAsterisk} {
					tt.Key(key, Mods{})
					tt.Key(key, Mods{Shift: true})
				}
				tt.Key(KeyEsc, Mods{})
				tt.Key(KeyA, Mods{Ctrl: true})
				tt.Key(KeyC, Mods{Ctrl: true})
				tt.Type("r")
				tt.ClickAt(250, 100)
				tt.DoubleClickAt(250, 60)
				tt.Key(KeyEsc, Mods{})
			}
			tt.Close()
		}
	}
}

// Sums of empty groups and of no rows
func TestZZSums(t *testing.T) {
	rs := zzData(6)
	tb := zzTable(&rs)
	for _, s := range []Sum{SumTotal, SumAverage, SumMin, SumMax, SumCount} {
		tb.Columns[1].Sum = s
		if txt := tb.sumText(1, nil); s != SumCount && txt != "" {
			t.Errorf("sum %d of no rows: %q", s, txt)
		}
	}
	tb.Columns[1].Sum = SumTotal
	tb.GroupBy = []int{2}
	tb.Search = "zzz"
	tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) { u.Table("t", tb, len(rs), nil) })
	defer tt.Close()
	if tb.Shown() != 0 || len(tb.model.groups) != 0 {
		t.Fatalf("shown %d groups %d", tb.Shown(), len(tb.model.groups))
	}
	tb.Search = ""
	tt.Ctx.Wake()
	tt.Settle()
	if tb.model.foot[1] != "15" || tb.model.groups[0].sums[1] != "3" {
		t.Fatalf("sums %v %v", tb.model.foot, tb.model.groups[0].sums)
	}
}

// Search with letters beyond ASCII, case aside
func TestZZSearchUnicode(t *testing.T) {
	rs := []zzRow{{name: "Ärger"}, {name: "ПРИВЕТ мир"}, {name: "straße"}, {name: "日本語"}}
	tb := zzTable(&rs)
	tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) { u.Table("t", tb, len(rs), nil) })
	defer tt.Close()
	for s, want := range map[string]int{"ärg": 1, "привет": 1, "МИР привет": 1, "日本": 1, "STRASSE": 0, "e": 2} {
		tb.Search = s
		tt.Ctx.Wake()
		tt.Settle()
		if tb.Shown() != want {
			t.Errorf("%q: %d shown", s, tb.Shown())
		}
	}
}

// Rows that change in number and in value, sorted, filtered, grouped, with
// the selection and the cursor kept among the rows there are
func TestZZRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	rs := zzData(30)
	tb := zzTable(&rs)
	tb.Checks, tb.FilterRow, tb.GroupPanel = true, true, true
	tb.Detail = func(int) {}
	tt := NewTester(Options{Width: 600, Height: 400}, func(u *Ctx) {
		u.Table("t", tb, len(rs), nil)
		for _, r := range tb.SelectedRows() {
			if r < 0 || r >= len(rs) {
				panic(fmt.Sprintf("row %d of %d selected", r, len(rs)))
			}
		}
		if tb.Cursor >= len(rs) {
			panic(fmt.Sprintf("cursor %d of %d", tb.Cursor, len(rs)))
		}
	})
	defer tt.Close()
	tt.Key(KeyTab, Mods{})
	keys := []Key{KeyDown, KeyUp, KeyEnd, KeyHome, KeyPageDown, KeyPageUp, KeyLeft, KeyRight, KeySpace, KeyEnter}
	for i := range 400 {
		switch rng.Intn(12) {
		case 0:
			rs = zzData(rng.Intn(40))
		case 1:
			tb.Sort = []SortKey{{Col: rng.Intn(5) - 1, Desc: rng.Intn(2) == 0}}
		case 2:
			tb.GroupBy = []int{rng.Intn(4)}
			if rng.Intn(3) == 0 {
				tb.GroupBy = nil
			}
		case 3:
			tb.Search = []string{"", "r1", "a", "zz", "2"}[rng.Intn(5)]
		case 4:
			tb.Columns[rng.Intn(4)].Hidden = rng.Intn(2) == 0
		case 5:
			tb.Columns[rng.Intn(4)].Pin = Pin(rng.Intn(3))
		case 6:
			tb.ShowDetail(rng.Intn(40), true)
		case 7:
			tb.Cells = !tb.Cells
		case 8:
			tb.Columns[1].Filter = []string{"", "> 5", "1..9", "=3", "!", "..", "<"}[rng.Intn(7)]
		case 9:
			tt.ClickAt(rng.Intn(600), rng.Intn(400))
		case 10:
			tb.Refresh()
		default:
			k := keys[rng.Intn(len(keys))]
			tt.Key(k, Mods{Shift: rng.Intn(3) == 0})
			continue
		}
		tt.Ctx.Wake()
		tt.Settle()
		_ = i
	}
	_ = strings.Contains
}

// The keys go over the details of rows, not onto them
func TestZZDetailKeys(t *testing.T) {
	rs := zzData(5)
	tb := zzTable(&rs)
	tt := NewTester(Options{Width: 500, Height: 600}, func(u *Ctx) {
		tb.Detail = func(r int) { u.Labelf("detail %d", r) }
		u.Table("t", tb, len(rs), nil)
	})
	defer tt.Close()
	tb.ShowDetail(1, true)
	tb.SelectOnly(1)
	tt.Ctx.Wake()
	tt.Settle()
	if !tt.Has("detail 1") {
		t.Fatal(tt.Dump())
	}
	tt.Key(KeyTab, Mods{})
	tt.Key(KeyDown, Mods{})
	if tb.Cursor != 2 || !slices.Equal(tb.SelectedRows(), []int{2}) {
		t.Fatalf("down over a detail: cursor %d, selected %v", tb.Cursor, tb.SelectedRows())
	}
	tt.Key(KeyUp, Mods{})
	if tb.Cursor != 1 {
		t.Fatalf("up over a detail: cursor %d", tb.Cursor)
	}
	tb.ShowDetail(4, true)
	tt.Key(KeyEnd, Mods{})
	if tb.Cursor != 4 {
		t.Fatalf("end: cursor %d", tb.Cursor)
	}
}

// Rows dragged: what the result says
func TestZZRowDrag(t *testing.T) {
	rs := zzData(6)
	tb := zzTable(&rs)
	tb.RowDrag = true
	var got TableResult
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) {
		if r := u.Table("t", tb, len(rs), nil); r.Moved {
			got = r
		}
	})
	defer tt.Close()
	n := tt.Ctx.shown.find(mustID(tt, "t"))
	v := n.ext.(*tableView)
	g := tt.Ctx.tableGeom(n.r, v)
	y := func(row int) int { return g.body.Min.Y + row*v.rowH + v.rowH/2 }
	x := g.body.Min.X + 30
	tt.Drag(x, y(0), x, y(3)+v.rowH/2-1)
	if !got.Moved || !slices.Equal(got.MoveRows, []int{0}) || got.MoveTo != 4 || got.MoveWhere != DropBefore {
		t.Fatalf("drag: %+v", got)
	}
	got = TableResult{}
	tt.Drag(x, y(1), x, g.body.Max.Y-2) // below the last
	if !got.Moved || got.MoveTo != 5 || got.MoveWhere != DropAfter {
		t.Fatalf("drag to the end: %+v", got)
	}
}

// Space checks all the selected rows alike
func TestZZSpaceChecksSelection(t *testing.T) {
	rs := zzData(5)
	tb := zzTable(&rs)
	tb.Checks = true
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) { u.Table("t", tb, len(rs), nil) })
	defer tt.Close()
	tt.Key(KeyTab, Mods{})
	tb.SelectOnly(3)
	tt.Key(KeyUp, Mods{Shift: true})
	tt.Key(KeyUp, Mods{Shift: true}) // the cursor on the first
	if !slices.Equal(tb.SelectedRows(), []int{1, 2, 3}) {
		t.Fatalf("selected %v", tb.SelectedRows())
	}
	tt.Key(KeySpace, Mods{})
	if got := tb.CheckedRows(); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("checked %v", got)
	}
	tt.Key(KeySpace, Mods{})
	if got := tb.CheckedRows(); len(got) != 0 {
		t.Fatalf("unchecked: %v", got)
	}
}

// A TableTree with no rows, with branches whose children are empty, with
// rows of large numbers; the keys at its edges
func TestZZTreeEdges(t *testing.T) {
	kids := map[int][]int{}
	tb := &Table{Multi: true, Checks: true, HasChildren: func(r int) bool { return r == 1 || r == 100000 },
		Columns: []Column{{Title: "Name", Value: func(r int) any { return fmt.Sprintf("n%d", r) }}, {Title: "V", Sum: SumCount, Value: func(r int) any { return nil }}}}
	tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) { u.TableTree("t", tb, func(r int) []int { return kids[r] }, nil) })
	defer tt.Close()
	tt.Key(KeyTab, Mods{})
	press := func() {
		for _, k := range []Key{KeyDown, KeyRight, KeyRight, KeyLeft, KeyLeft, KeyUp, KeyEnd, KeyHome, KeySpace, KeyEnter, platform.KeyNumpadAsterisk} {
			tt.Key(k, Mods{})
		}
		tt.Key(KeyA, Mods{Ctrl: true})
		tt.Key(KeyC, Mods{Ctrl: true})
	}
	press()
	kids[-1] = []int{1, 100000, -5}
	kids[100000] = []int{7}
	tt.Ctx.Wake()
	tt.Settle()
	press()
	tb.ExpandAll(true)
	tt.Ctx.Wake()
	tt.Settle()
	if got := tb.ShownRows(); !slices.Equal(got, []int{1, 100000, 7}) {
		t.Fatalf("shown %v open %v", got, tb.open)
	}
	// the cursor on a row whose branch closes goes to a row shown
	tb.SelectOnly(7)
	tt.Ctx.Wake()
	tt.Settle()
	tb.Expand(100000, false)
	tt.Ctx.Wake()
	tt.Settle()
	if tb.Cursor != 1 && tb.Cursor != 100000 {
		t.Fatalf("cursor %d", tb.Cursor)
	}
	press()
}

// A range of times holds all of its last year, month or day
func TestTableTimeRangeEnd(t *testing.T) {
	at := func(s string) time.Time { v, _ := time.ParseInLocation("2006-01-02 15:04", s, time.Local); return v }
	for _, c := range []struct {
		filter, at string
		in         bool
	}{
		{"2020..2022", "2022-12-31 23:59", true},
		{"2020..2022", "2023-01-01 00:00", false},
		{"2020..2022", "2019-12-31 23:59", false},
		{"2024-01..2024-03", "2024-03-31 12:00", true},
		{"2024-01..2024-03", "2024-04-01 00:00", false},
		{"2024-01-05..2024-01-06", "2024-01-06 18:00", true},
		{"2024-01-05 10:00..2024-01-05 10:30", "2024-01-05 10:30", true},
		{"2024-01-05 10:00..2024-01-05 10:30", "2024-01-05 10:31", false},
	} {
		terms := compileFilter(c.filter)
		if len(terms) != 1 || !terms[0].isTime {
			t.Fatalf("%q: %+v", c.filter, terms)
		}
		v := at(c.at)
		if got := terms[0].match(v, c.at); got != c.in {
			t.Errorf("%q at %s: %v", c.filter, c.at, got)
		}
	}
}
