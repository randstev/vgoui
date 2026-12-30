package ui

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

type product struct {
	name  string
	cat   string
	price float64
	qty   int
	date  time.Time
	ok    bool
}

func products(n int) []product {
	cats := []string{"Fruit", "Bread", "Milk", "Tea"}
	var ps []product
	for i := range n {
		ps = append(ps, product{name: fmt.Sprintf("item %d", (i*37)%n), cat: cats[i%4], price: float64((i*13)%100) + 0.5,
			qty: i % 7, date: time.Date(2024, 1, 1+i%28, 0, 0, 0, 0, time.Local), ok: i%3 == 0})
	}
	return ps
}

func productTable(ps *[]product) *Table {
	return &Table{Multi: true, Columns: []Column{
		{Title: "Name", Width: 120, Value: func(r int) any { return (*ps)[r].name },
			Set: func(r int, v any) error {
				s := v.(string)
				if s == "" {
					return errors.New("a name is needed")
				}
				(*ps)[r].name = s
				return nil
			}},
		{Title: "Category", Width: 90, Value: func(r int) any { return (*ps)[r].cat }},
		{Title: "Price", Width: 80, Align: AlignEnd, Sum: SumTotal, Value: func(r int) any { return (*ps)[r].price },
			Edit: EditNumber, Set: func(r int, v any) error { (*ps)[r].price = v.(float64); return nil }},
		{Title: "Qty", Width: 60, Align: AlignEnd, Sum: SumAverage, Value: func(r int) any { return (*ps)[r].qty }},
		{Title: "Date", Width: 100, Value: func(r int) any { return (*ps)[r].date }},
		{Title: "OK", Width: 50, Edit: EditCheck, Value: func(r int) any { return (*ps)[r].ok },
			Set: func(r int, v any) error { (*ps)[r].ok = v.(bool); return nil }},
	}}
}

type gridApp struct {
	ps   []product
	t    *Table
	last TableResult
	all  TableResult
}

func gridTester(t *testing.T, n int, set func(*Table)) (*Tester, *gridApp) {
	a := &gridApp{ps: products(n)}
	a.t = productTable(&a.ps)
	if set != nil {
		set(a.t)
	}
	tt := NewTester(Options{Width: 760, Height: 420}, func(u *Ctx) {
		a.last = u.Table("grid", a.t, len(a.ps), nil)
		r := &a.all
		r.Sorted = r.Sorted || a.last.Sorted
		r.Selected = r.Selected || a.last.Selected
		r.Activated = r.Activated || a.last.Activated
		r.Edited = r.Edited || a.last.Edited
		r.Checked = r.Checked || a.last.Checked
		r.Expanded = r.Expanded || a.last.Expanded
		r.Filtered = r.Filtered || a.last.Filtered
		r.Changed = r.Changed || a.last.Changed
		if a.last.Moved {
			r.Moved, r.MoveRows, r.MoveTo, r.MoveWhere = true, a.last.MoveRows, a.last.MoveTo, a.last.MoveWhere
		}
	})
	t.Cleanup(tt.Close)
	return tt, a
}

func (a *gridApp) names(k int) []string {
	var s []string
	for _, r := range a.t.ShownRows()[:k] {
		s = append(s, a.ps[r].name)
	}
	return s
}

// gridView is the view and the geometry of the table as shown
func gridView(tt *Tester) (*tableView, tableGeom) {
	n := tt.Ctx.shown.find(mustID(tt, "grid"))
	v := n.ext.(*tableView)
	return v, tt.Ctx.tableGeom(n.r, v)
}

func rowCenter(tt *Tester, di int, col string) image.Point {
	v, g := gridView(tt)
	y := g.body.Min.Y + v.rowY(di) - int(v.offY) + v.h.row/2
	r, _ := tt.Find(col)
	return image.Pt(r.Min.X+r.Dx()/2, y)
}

func noDamageMiss(t *testing.T, tt *Tester) {
	t.Helper()
	if !sameImage(tt.Render(), tt.Redraw()) {
		t.Fatal("what was drawn differs from a whole new picture")
	}
}

func TestGridSortAndMultiSort(t *testing.T) {
	tt, a := gridTester(t, 40, nil)
	tt.Click("Price")
	if !a.all.Sorted || a.t.SortCol != 2 || a.t.Desc {
		t.Fatalf("%+v", a.t.Sort)
	}
	rows := a.t.ShownRows()
	for k := 1; k < len(rows); k++ {
		if a.ps[rows[k-1]].price > a.ps[rows[k]].price {
			t.Fatal("not sorted by price")
		}
	}
	tt.Click("Price")
	if r := a.t.ShownRows(); !a.t.Desc || a.ps[r[0]].price < a.ps[r[len(r)-1]].price {
		t.Fatal("not descending")
	}
	tt.Click("Price") // the third time: as they are
	if a.t.Sorted || a.t.ShownRows()[0] != 0 {
		t.Fatal("still sorted", a.t.Sort)
	}
	// two keys: by the category, then by the price downwards
	tt.Click("Category")
	tt.Hold(Mods{Shift: true})
	tt.Click("Price")
	tt.Click("Price")
	tt.Hold(Mods{})
	if !slices.Equal(a.t.Sort, []SortKey{{1, false}, {2, true}}) {
		t.Fatal(a.t.Sort)
	}
	rows = a.t.ShownRows()
	for k := 1; k < len(rows); k++ {
		p, q := a.ps[rows[k-1]], a.ps[rows[k]]
		if p.cat > q.cat || p.cat == q.cat && p.price < q.price {
			t.Fatalf("%v then %v", p, q)
		}
	}
	noDamageMiss(t, tt)
}

func TestGridFilters(t *testing.T) {
	tt, a := gridTester(t, 200, func(t *Table) { t.FilterRow = true })
	// a field in the row of filters
	v, g := gridView(tt)
	k := v.colOf[2]
	x := v.colX(g, v.cols[k]) + 20
	tt.ClickAt(x, g.filter.Min.Y+g.filter.Dy()/2)
	tt.Type("> 90")
	if a.t.Columns[2].Filter != "> 90" || !a.all.Filtered {
		t.Fatal("filter", a.t.Columns[2].Filter)
	}
	for _, r := range a.t.ShownRows() {
		if a.ps[r].price <= 90 {
			t.Fatal("shown", a.ps[r])
		}
	}
	if a.t.Shown() == 0 || a.t.Shown() > 30 {
		t.Fatal("shown", a.t.Shown())
	}
	tt.ClearFocus() // the field would keep its own text
	a.t.Columns[2].Filter = "10..20 | 95.5"
	a.t.Columns[1].Filter = "=tea"
	tt.Ctx.Wake()
	tt.Settle()
	t.Logf("%q %q %d", a.t.Columns[2].Filter, a.t.Columns[1].Filter, a.t.Shown())
	for _, r := range a.t.ShownRows() {
		if p := a.ps[r]; p.cat != "Tea" || !(p.price >= 10 && p.price <= 20 || p.price == 95.5) {
			t.Fatal("shown", p)
		}
	}
	a.t.ClearFilters()
	a.t.Search = "tea 9" // each word in a cell
	a.t.Columns[4].Filter = ">= 2024-01-20"
	tt.Ctx.Wake()
	tt.Settle()
	for _, r := range a.t.ShownRows() {
		if p := a.ps[r]; p.cat != "Tea" || !strings.Contains(p.name+formatFloat(p.price)+p.date.Format("2006-01-02"), "9") || p.date.Day() < 20 {
			t.Fatal("shown", p)
		}
	}
	a.t.ClearFilters()
	tt.Ctx.Wake()
	tt.Settle()
	if a.t.Shown() != 200 {
		t.Fatal(a.t.Shown())
	}
	// the list of the filter, by the funnel of the title
	r, _ := tt.Find("Category")
	tt.Move(r.Max.X-10, r.Min.Y+r.Dy()/2)
	tt.ClickAt(r.Max.X-12, r.Min.Y+r.Dy()/2)
	if !tt.Has("Bread") || !tt.Has("(All)") {
		t.Fatal("no list of values\n", tt.Dump())
	}
	tt.Click("Bread")
	if !slices.Equal(a.t.Columns[1].Out, []string{"Bread"}) || a.t.Shown() != 150 {
		t.Fatal(a.t.Columns[1].Out, a.t.Shown())
	}
	noDamageMiss(t, tt)
	tt.Click("Close")
	if tt.Has("(All)") {
		t.Fatal("the list stays")
	}
}

func headMenu(tt *Tester, title, item string) bool {
	r, ok := tt.Find(title)
	if !ok {
		return false
	}
	tt.RightClickAt(r.Min.X+8, r.Min.Y+r.Dy()/2)
	return tt.Click(item)
}

func TestGridGroups(t *testing.T) {
	tt, a := gridTester(t, 40, func(t *Table) { t.GroupPanel = true })
	if !headMenu(tt, "Category", "Group by this column") {
		t.Fatal("no menu\n", tt.Dump())
	}
	m := &a.t.model
	if len(m.groups) != 4 || m.count() != 44 {
		t.Fatalf("%d groups, %d rows", len(m.groups), m.count())
	}
	if g := m.groups[0]; g.label != "Category: Bread" || g.count != 10 || g.sums[2] == "" {
		t.Fatalf("%+v", g)
	}
	if m.foot[2] == "" || m.foot[3] == "" {
		t.Fatal("no sums", m.foot)
	}
	var total float64
	for _, p := range a.ps {
		total += p.price
	}
	if m.foot[2] != formatFloat(total) {
		t.Fatal(m.foot[2], total)
	}
	// the first group closes by its arrow
	_, g := gridView(tt)
	tt.ClickAt(g.left.Min.X+12, rowCenter(tt, 0, "Name").Y)
	if m.count() != 34 || !a.all.Expanded {
		t.Fatal("not closed", m.count())
	}
	tt.Key(KeyRight, Mods{})
	if m.count() != 44 {
		t.Fatal("not opened by the key", m.count())
	}
	// grouping goes by the cross of its chip
	v, _ := gridView(tt)
	if len(v.chips) != 1 {
		t.Fatal("chips", v.chips)
	}
	_, g = gridView(tt)
	v, _ = gridView(tt)
	c := v.chips[0].cross
	tt.ClickAt(c.Min.X+c.Dx()/2, c.Min.Y+c.Dy()/2)
	if len(a.t.GroupBy) != 0 || m.count() != 40 {
		t.Fatal("still grouped", a.t.GroupBy)
	}
	// a title dragged to the panel groups by it
	r, _ := tt.Find("Qty")
	tt.Drag(r.Min.X+10, r.Min.Y+5, g.panel.Min.X+50, g.panel.Min.Y+10)
	if !slices.Equal(a.t.GroupBy, []int{3}) {
		t.Fatal("not grouped by the drag", a.t.GroupBy)
	}
	noDamageMiss(t, tt)
}

func TestGridColumns(t *testing.T) {
	tt, a := gridTester(t, 40, nil)
	// pinned to the left: it comes first and does not scroll
	if !headMenu(tt, "Date", "Pin") || !tt.Click("To the left") {
		// the submenu opens first
		t.Fatal("no pin\n", tt.Dump())
	}
	v, g := gridView(tt)
	if a.t.Columns[4].Pin != PinLeft || v.cols[0].col != 4 || v.colX(g, v.cols[0]) != g.left.Min.X {
		t.Fatalf("pin: %+v", v.cols[0])
	}
	// hidden, and back by the list of the columns
	headMenu(tt, "Qty", "Hide the column")
	if !a.t.Columns[3].Hidden || tt.Has("Qty") {
		t.Fatal("not hidden")
	}
	headMenu(tt, "Name", "Columns")
	tt.Click("Qty")
	if a.t.Columns[3].Hidden {
		t.Fatal("not shown again")
	}
	// moved by its title before Name
	r1, _ := tt.Find("Price")
	r0, _ := tt.Find("Name")
	tt.Drag(r1.Min.X+20, r1.Min.Y+5, r0.Min.X+5, r0.Min.Y+5)
	v, _ = gridView(tt)
	if v.cols[1].col != 2 || v.cols[2].col != 0 {
		t.Fatalf("order %v", a.t.order)
	}
	if a.t.SortCol == 2 && a.t.Sorted {
		t.Fatal("a move sorted")
	}
	// fitted to what it shows by a double click on its edge
	a.t.Columns[0].Width = 30
	tt.Ctx.Wake()
	tt.Settle()
	r0, _ = tt.Find("Name")
	tt.DoubleClickAt(r0.Max.X, r0.Min.Y+5)
	if w := a.t.Columns[0].Width; w < tt.Ctx.textW("item 39")+12 || w > 120 {
		t.Fatal("width", w)
	}
	// the layout is kept and comes back
	saved := a.t.Layout()
	b := productTable(&a.ps)
	if err := b.SetLayout(saved); err != nil {
		t.Fatal(err)
	}
	b.fixOrder()
	if !slices.Equal(b.order, a.t.order) || b.Columns[4].Pin != PinLeft || b.Columns[0].Width != a.t.Columns[0].Width {
		t.Fatal(saved)
	}
	noDamageMiss(t, tt)
}

func TestGridEdit(t *testing.T) {
	tt, a := gridTester(t, 20, nil)
	p := rowCenter(tt, 2, "Name")
	tt.DoubleClickAt(p.X, p.Y)
	if !tt.Ctx.focusText {
		t.Fatal("no editor\n", tt.Dump())
	}
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Type("pear")
	tt.Key(KeyEnter, Mods{})
	if a.ps[2].name != "pear" || !a.all.Edited || a.last.EditCol != 0 && a.all.Edited == false {
		t.Fatal("not edited", a.ps[2].name)
	}
	if tt.Ctx.focusText {
		t.Fatal("the editor stays")
	}
	// an error keeps it open
	tt.DoubleClickAt(p.X, p.Y)
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Key(KeyBackspace, Mods{})
	tt.Key(KeyEnter, Mods{})
	if !tt.Ctx.focusText || a.ps[2].name != "pear" {
		t.Fatal("an empty name was taken")
	}
	tt.Key(KeyEsc, Mods{})
	if tt.Ctx.focusText {
		t.Fatal("Escape did not close it")
	}
	// a number; F2 edits the first column that can be
	p = rowCenter(tt, 3, "Price")
	tt.DoubleClickAt(p.X, p.Y)
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Type("12,5")
	tt.Key(KeyEnter, Mods{})
	if a.ps[3].price != 12.5 {
		t.Fatal("price", a.ps[3].price)
	}
	if a.t.model.foot[2] == "" {
		t.Fatal("no sum")
	}
	// the check box of a cell
	p = rowCenter(tt, 1, "OK")
	r, _ := tt.Find("OK")
	was := a.ps[1].ok
	tt.ClickAt(r.Min.X+15, p.Y)
	if a.ps[1].ok == was {
		t.Fatal("not checked\n", tt.Dump())
	}
	noDamageMiss(t, tt)
}

func TestGridCells(t *testing.T) {
	tt, a := gridTester(t, 20, func(t *Table) { t.Cells = true })
	p := rowCenter(tt, 1, "Category")
	tt.ClickAt(p.X, p.Y)
	if a.t.CursorCol != 1 || a.t.Cursor != 1 {
		t.Fatal(a.t.CursorCol, a.t.Cursor)
	}
	tt.Key(KeyRight, Mods{Shift: true})
	tt.Key(KeyDown, Mods{Shift: true})
	tt.Key(KeyC, Mods{Ctrl: true})
	got, _ := Clipboard()
	want := fmt.Sprintf("%s\t%s\n%s\t%s\n", a.ps[1].cat, formatFloat(a.ps[1].price), a.ps[2].cat, formatFloat(a.ps[2].price))
	if got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
	// typing on a cell that can be edited edits it
	tt.Key(KeyLeft, Mods{})
	tt.Key(KeyLeft, Mods{})
	if a.t.CursorCol != 0 {
		t.Fatal(a.t.CursorCol)
	}
	tt.Type("Z")
	tt.Key(KeyEnter, Mods{})
	if a.ps[2].name != "Z" || a.t.Cursor != 3 {
		t.Fatal(a.ps[2].name, a.t.Cursor)
	}
	// pasted from a spreadsheet: the cells that take it
	SetClipboard("A\tx\t7\nB\ty\t8\n")
	tt.Key(KeyV, Mods{Ctrl: true})
	if a.ps[3].name != "A" || a.ps[4].name != "B" || a.ps[3].price != 7 || a.ps[4].price != 8 || a.ps[3].cat == "x" {
		t.Fatalf("%+v %+v", a.ps[3], a.ps[4])
	}
	noDamageMiss(t, tt)
}

func TestGridChecksDragDetail(t *testing.T) {
	tt, a := gridTester(t, 20, func(t *Table) {
		t.Checks, t.RowDrag = true, true
		t.Detail = func(row int) {}
	})
	_, g := gridView(tt)
	y := rowCenter(tt, 1, "Name").Y
	tt.ClickAt(g.lead.Min.X+12, y)
	if !a.t.IsChecked(1) || !a.all.Checked {
		t.Fatal("not checked")
	}
	tt.ClickAt(g.lead.Min.X+12, g.head.Min.Y+g.head.Dy()/2)
	if len(a.t.CheckedRows()) != 20 {
		t.Fatal("not all", len(a.t.CheckedRows()))
	}
	tt.ClickAt(g.lead.Min.X+12, g.head.Min.Y+g.head.Dy()/2)
	if len(a.t.CheckedRows()) != 0 {
		t.Fatal("not none")
	}
	// rows dragged
	p := rowCenter(tt, 2, "Name")
	tt.ClickAt(p.X, p.Y)
	q := rowCenter(tt, 6, "Name")
	tt.Drag(p.X, p.Y, q.X, q.Y-4)
	if !a.all.Moved || !slices.Equal(a.all.MoveRows, []int{2}) || a.all.MoveTo != 6 || a.all.MoveWhere != DropBefore {
		t.Fatalf("moved %+v", a.all)
	}
	// the detail of a row opens under it
	tt.ClickAt(g.lead.Min.X+checkColW+10, rowCenter(tt, 0, "Name").Y)
	if a.t.model.count() != 21 || a.t.model.at(1).kind != rowDetail {
		t.Fatal("no detail", a.t.model.count())
	}
	if v, _ := gridView(tt); v.rowY(2)-v.rowY(1) != 120 {
		t.Fatal("height", v.rowY(2)-v.rowY(1))
	}
	noDamageMiss(t, tt)
}

func TestGridKeysAndExport(t *testing.T) {
	tt, a := gridTester(t, 50, nil)
	p := rowCenter(tt, 0, "Name")
	tt.ClickAt(p.X, p.Y)
	tt.Type("item 4")
	if r := a.t.Cursor; !strings.HasPrefix(a.ps[r].name, "item 4") {
		t.Fatal("found", a.ps[r].name)
	}
	csv := a.t.Export(',')
	lines := strings.Split(strings.TrimSpace(csv), "\n")
	if len(lines) != 51 || lines[0] != "Name,Category,Price,Qty,Date,OK" || !strings.HasPrefix(lines[1], "item 0,Fruit,0.5,0,2024-01-01,✓") {
		t.Fatal(lines[:2])
	}
	if s := quoteCell(`a,"b"`, ','); s != `"a,""b"""` {
		t.Fatal(s)
	}
}

// a tree: folders of files with sizes
type fsNode struct {
	name string
	size int
	kids []int
}

func TestTableTree(t *testing.T) {
	var ns []fsNode
	add := func(name string, size int, parent int) int {
		ns = append(ns, fsNode{name: name, size: size})
		i := len(ns) - 1
		if parent >= 0 {
			ns[parent].kids = append(ns[parent].kids, i)
		}
		return i
	}
	roots := []int{add("src", 0, -1), add("docs", 0, -1), add("README", 5, -1)}
	ui := add("ui", 0, roots[0])
	add("table.go", 30, ui)
	add("tree.go", 20, ui)
	add("main.go", 7, roots[0])
	add("guide.md", 11, roots[1])
	tb := &Table{Checks: true, Columns: []Column{
		{Title: "Name", Width: 200, Value: func(r int) any { return ns[r].name }},
		{Title: "Size", Width: 80, Align: AlignEnd, Sum: SumTotal, Value: func(r int) any {
			if len(ns[r].kids) > 0 {
				return nil // the sum of what is under it
			}
			return ns[r].size
		}},
	}}
	children := func(r int) []int {
		if r < 0 {
			return roots
		}
		return ns[r].kids
	}
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) {
		u.TableTree("files", tb, children, nil)
	})
	defer tt.Close()
	m := &tb.model
	if m.count() != 3 || m.foot[1] != "73" {
		t.Fatal(m.count(), m.foot)
	}
	if tb.CellText(0, 1) != "57" || tb.CellText(ui, 1) != "50" {
		t.Fatal("sums of branches", tb.CellText(0, 1), tb.CellText(ui, 1))
	}
	// open "src" by its arrow
	rn := findRow(tt, 0)
	tt.ClickAt(rn.arrow.Min.X+8, rn.arrow.Min.Y+8)
	if m.count() != 5 || !tb.IsExpanded(0) {
		t.Fatal("not open", m.count())
	}
	// by the keys: down to ui, Right opens it, Right goes in, Left goes back
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyRight, Mods{})
	if !tb.IsExpanded(ui) || m.count() != 7 {
		t.Fatal("ui not open")
	}
	tt.Key(KeyRight, Mods{})
	if tb.Cursor != ui+1 {
		t.Fatal("cursor", tb.Cursor)
	}
	tt.Key(KeyLeft, Mods{})
	if tb.Cursor != ui {
		t.Fatal("not back to the parent", tb.Cursor)
	}
	// sorted by the name, within each branch
	tt.Click("Name")
	if got := tb.ShownRows(); ns[got[0]].name != "docs" || ns[got[1]].name != "README" { // as people sort: letters of any case
		var s []string
		for _, r := range got {
			s = append(s, ns[r].name)
		}
		t.Fatal(s)
	}
	// a filter keeps the branches of what it finds, open
	tb.Columns[0].Filter = "guide"
	tt.Ctx.Wake()
	tt.Settle()
	if got := tb.ShownRows(); len(got) != 2 || ns[got[0]].name != "docs" || ns[got[1]].name != "guide.md" {
		t.Fatal(got)
	}
	tb.Columns[0].Filter = ""
	tt.Ctx.Wake()
	tt.Settle()
	// a branch checked checks what is under it; one under it unchecked: some
	tb.Check(0, true)
	if !tb.IsChecked(ui+1) || tb.checkState(0, true) != 2 {
		t.Fatal("not all under")
	}
	tb.Check(ui+1, false)
	if tb.checkState(0, true) != 1 || tb.checkState(ui, true) != 1 {
		t.Fatal("not some")
	}
	// told to screen readers as levels
	tt.Ctx.acc = accWin{}
	tr := tt.Ctx.accTreeOf(nil)
	levels := 0
	for _, a := range tr.nodes {
		if a.Role == platform.RoleRow && a.Level == 2 {
			levels++
		}
	}
	if levels == 0 {
		t.Fatal("no levels")
	}
	noDamageMiss(t, tt)
}

func findRow(tt *Tester, row int) *rowView {
	for i := range tt.Ctx.shown.nodes {
		if n := &tt.Ctx.shown.nodes[i]; n.kind == kTableRow {
			if rv, ok := n.ext.(*rowView); ok && rv.kind == rowData && rv.row == row {
				return rv
			}
		}
	}
	return &rowView{}
}

func TestGridMillion(t *testing.T) {
	if testing.Short() {
		t.Skip("a million rows")
	}
	vals := make([]int, 1_000_000)
	for i := range vals {
		vals[i] = (i * 7919) % 1_000_003
	}
	tb := &Table{Columns: []Column{{Title: "N", Value: func(r int) any { return vals[r] }, Sum: SumTotal}}}
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) { u.Table("big", tb, len(vals), nil) })
	defer tt.Close()
	t0 := time.Now()
	tt.Click("N")
	if d := time.Since(t0); d > 3*time.Second && !raceOn {
		t.Fatal("sorting took", d)
	}
	rows := tb.ShownRows()
	if vals[rows[0]] > vals[rows[1]] || len(rows) != 1_000_000 {
		t.Fatal("not sorted")
	}
	if n := countKind(tt, kTableRow); n > 20 {
		t.Fatal(n, "rows recorded")
	}
	t0 = time.Now()
	for range 20 {
		tt.Key(KeyDown, Mods{})
	}
	if d := time.Since(t0) / 20; d > 20*time.Millisecond && !raceOn {
		t.Fatal("a key took", d)
	}
}
