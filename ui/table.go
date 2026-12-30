package ui

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// Column is a column of a Table. What the user changes (the width, the
// order, a pin, a filter) is kept in it; Table.Layout saves it.
type Column struct {
	ID       string // names the column in Layout; "": its Title
	Title    string
	Tip      string // shown when the pointer rests on the title
	Band     string // a title over this column and the next ones of the same Band
	Width    int    // in logical pixels; the user's resizing changes it; 0: 120
	MinWidth int    // 0: 24
	MaxWidth int    // 0: any
	Grow     float64
	Align    Align // of the title and the cells: AlignEnd for numbers
	Hidden   bool
	Pin      Pin // kept at the left or the right while the rest scrolls

	NoSort, NoResize, NoMove, NoHide, NoFilter, NoGroup bool

	// Value is the value of the column's cell in a row: a number, a text,
	// a time, a bool. With it the table shows the cell (when cell records
	// nothing), sorts, filters, groups, sums and copies by itself.
	Value func(row int) any
	// Format is how a value is shown; nil: as it is
	Format func(v any) string
	// Compare orders two rows by the column; nil: by their values
	Compare func(a, b int) int
	// Set takes the user's edit of a cell; an error keeps the editor open
	// and tells why. With it the cells of the column can be edited.
	Set     func(row int, v any) error
	Edit    Editor   // how: EditText if Set is given
	Choices []string // of EditChoice
	Sum     Sum      // under the column and in the rows of the groups
	// Style is the look of a cell of the column; nil: the plain one
	Style func(row int) CellStyle

	// Filter is the user's filter of the column; see FilterRow.
	// "abc" has it, "=abc" is it, "!abc" has it not, "^abc" begins with it,
	// "> 5", "<= 5", "1..5" of numbers and times, "a | b" either.
	Filter string
	Out    []string // the values the user left out (the filter's list)
}

// Pin keeps a column in place while the others scroll
type Pin uint8

const (
	PinNone Pin = iota
	PinLeft
	PinRight
)

// Sum is what a column sums up under it
type Sum uint8

const (
	SumNone Sum = iota
	SumTotal
	SumAverage
	SumMin
	SumMax
	SumCount
)

// Editor is how a cell is edited
type Editor uint8

const (
	EditNone   Editor = iota // EditText when Set is given
	EditText                 // a line of text: Set gets a string
	EditNumber               // Set gets a float64
	EditChoice               // one of Choices: Set gets a string
	EditCheck                // a check box: Set gets a bool
	EditDate                 // a date: Set gets a time.Time
)

// GridLines are the lines between the cells
type GridLines uint8

const (
	LinesNone GridLines = iota
	LinesRows
	LinesColumns
	LinesBoth
)

// DropWhere is where rows were dropped by the one in TableResult.MoveTo
type DropWhere uint8

const (
	DropBefore DropWhere = iota
	DropAfter
	DropInto // under it, of a tree
)

// CellStyle is the look of a cell
type CellStyle struct {
	Fill     color.NRGBA // the background
	Text     color.NRGBA
	Font     FontStyle
	Bar      float64     // a bar under the value: 0..1 of the cell's width
	BarColor color.NRGBA // zero: the accent
}

// SortKey is a column the rows are sorted by
type SortKey struct {
	Col  int
	Desc bool
}

// Table is what the user changes in a table and how it is set up: the
// columns, the order, the selection. The program keeps it with its data;
// the zero value with Columns set is ready.
//
// Without Column.Value the program sorts its rows when the result says
// Sorted, by SortCol and Desc. With it the table shows the rows sorted,
// filtered and grouped by itself: the rows given to cell are still the
// program's, wherever they are shown. It asks the values again when the
// number of rows changes, when the user sorts or filters, and after Refresh.
type Table struct {
	Columns []Column
	Sorted  bool // the rows are sorted by SortCol (Sort[0])
	SortCol int
	Desc    bool      // descending
	Sort    []SortKey // all the keys, the first first: Shift and a click adds one
	Multi   bool      // several rows may be selected (Ctrl, Shift)
	Cursor  int       // the row of the keyboard; the last one clicked; -1 on a group

	// Cells: the cursor and the selection are of cells, as in a
	// spreadsheet; CursorCol is the column of the cursor
	Cells     bool
	CursorCol int

	RowHeight   int               // 0: the theme's
	RowHeightOf func(row int) int // the height of a row of its own; 0: RowHeight
	Lines       GridLines
	Stripes     bool   // every second row a little darker
	FilterRow   bool   // a row of fields under the titles that filter the columns
	Search      string // shows only the rows that have each word in a cell
	GroupBy     []int  // the columns the rows are grouped by
	GroupPanel  bool   // a bar above the titles: drag a title to it to group by it
	Checks      bool   // a column of check boxes before the rest
	RowDrag     bool   // the user drags rows: TableResult.Moved
	// Detail records more of a row under it, when the user opens it by the
	// arrow before the row
	Detail       func(row int)
	DetailHeight int // 0: 120
	// HasChildren tells whether a row of a TableTree has children, without
	// asking them; nil: it asks them
	HasChildren func(row int) bool
	Empty       string // shown when there is no row
	RowStyle    func(row int) CellStyle
	NoMenu      bool // no menu on the titles (sort, filter, group, pin, hide)
	NoFooter    bool // no sums under the columns

	selected     map[int]bool
	anchor       int
	checked      map[int]bool
	checkSeen    map[int]bool // checkState's, kept: it runs on every pass
	open         map[int]bool // of a tree
	details      map[int]bool
	closedGroups map[string]bool
	order        []int // of the columns, shown
	version      int
	openVer      int
	model        tableModel
	cur          int // the display row of the cursor
	sortOut      SortKey
	sortOutOn    bool
	kids         func(row int) []int
	scrollTo     int // a row to scroll to + 1
}

// TableResult is what happened to a table in this pass
type TableResult struct {
	Sorted    bool // the user changed the order (Table.Sort)
	Selected  bool // the selection changed
	Activated bool // a double click or Enter on the row Table.Cursor
	Edited    bool // the user edited the cell EditRow, EditCol (through Column.Set)
	EditRow   int
	EditCol   int
	Checked   bool // a check box of a row changed
	Expanded  bool // a branch or a group opened or closed
	Filtered  bool // the user changed a filter
	Changed   bool // the columns: their widths, order, pins (for Layout)
	// Moved: the user dragged MoveRows to the row MoveTo, before it,
	// after it or into it; the program moves them
	Moved     bool
	MoveRows  []int
	MoveTo    int
	MoveWhere DropWhere
}

// IsSelected tells whether the row is selected
func (t *Table) IsSelected(row int) bool { return t.selected[row] }

// SelectedRows are the selected rows, in order
func (t *Table) SelectedRows() []int {
	rows := make([]int, 0, len(t.selected))
	for r, on := range t.selected {
		if on {
			rows = append(rows, r)
		}
	}
	slices.Sort(rows)
	return rows
}

// Select adds a row to the selection or removes it
func (t *Table) Select(row int, on bool) {
	if t.selected == nil {
		t.selected = map[int]bool{}
	}
	if on {
		t.selected[row] = true
	} else {
		delete(t.selected, row)
	}
}

// SelectOnly selects the row alone and puts the cursor on it (-1: none)
func (t *Table) SelectOnly(row int) {
	clear(t.selected)
	if row >= 0 {
		t.Select(row, true)
	}
	t.Cursor, t.anchor = row, row
	if p := t.model.place(row); p >= 0 {
		t.cur = p
	}
}

// ClearSelection selects no row
func (t *Table) ClearSelection() { clear(t.selected) }

// Refresh tells that the values of the rows changed: the table sorts,
// filters, groups and sums them again
func (t *Table) Refresh() { t.version++ }

// IsChecked tells whether the check box of the row is on
func (t *Table) IsChecked(row int) bool { return t.checked[row] }

// CheckedRows are the rows whose check box is on, in order
func (t *Table) CheckedRows() []int {
	var rows []int
	for r, on := range t.checked {
		if on {
			rows = append(rows, r)
		}
	}
	slices.Sort(rows)
	return rows
}

// Check sets the check box of the row; of a tree's branch, of all under it
func (t *Table) Check(row int, on bool) {
	if t.checked == nil {
		t.checked = map[int]bool{}
	}
	seen := map[int]bool{} // a loop: not again
	var set func(r, depth int)
	set = func(r, depth int) {
		if seen[r] {
			return
		}
		seen[r] = true
		if on {
			t.checked[r] = true
		} else {
			delete(t.checked, r)
		}
		if t.kids != nil && depth < 64 {
			for _, k := range t.kids(r) {
				if k != r {
					set(k, depth+1)
				}
			}
		}
	}
	set(row, 0)
}

// Expand opens or closes a branch of a TableTree
func (t *Table) Expand(row int, open bool) {
	if t.open == nil {
		t.open = map[int]bool{}
	}
	if t.open[row] != open {
		if open {
			t.open[row] = true
		} else {
			delete(t.open, row)
		}
		t.openVer++
	}
}

// IsExpanded tells whether a branch of a TableTree is open
func (t *Table) IsExpanded(row int) bool { return t.open[row] }

// ExpandAll opens (or closes) every branch of a TableTree, and every group
func (t *Table) ExpandAll(open bool) {
	if !open {
		clear(t.open)
		if t.closedGroups == nil {
			t.closedGroups = map[string]bool{}
		}
		for _, g := range t.model.groups {
			t.closedGroups[g.key] = true
		}
	} else {
		clear(t.closedGroups)
		if t.kids != nil {
			seen := map[int]bool{}
			var walk func(r, depth int)
			walk = func(r, depth int) {
				for _, k := range t.kids(r) {
					if !seen[k] && depth < 64 {
						seen[k] = true
						if len(t.kids(k)) > 0 {
							t.Expand(k, true)
						}
						walk(k, depth+1)
					}
				}
			}
			walk(-1, 0)
		}
	}
	t.openVer++
}

// ShowDetail opens or closes the Detail of a row
func (t *Table) ShowDetail(row int, on bool) {
	if t.details == nil {
		t.details = map[int]bool{}
	}
	if on {
		t.details[row] = true
	} else {
		delete(t.details, row)
	}
	t.openVer++
}

// Shown is the number of the rows of data shown: those that pass the
// filters (of a tree, those of its open branches)
func (t *Table) Shown() int { return t.model.matched }

// ShownRows are the rows shown, in their order
func (t *Table) ShownRows() []int {
	var rows []int
	for i := range t.model.count() {
		if d := t.model.at(i); d.kind == rowData {
			rows = append(rows, int(d.row))
		}
	}
	return rows
}

// ScrollTo scrolls the table to the row in the next pass
func (t *Table) ScrollTo(row int) { t.scrollTo = row + 1 }

// ClearFilters takes the user's filters away
func (t *Table) ClearFilters() {
	for k := range t.Columns {
		t.Columns[k].Filter, t.Columns[k].Out = "", nil
	}
	t.Search = ""
}

// syncSortIn takes the program's Sorted, SortCol and Desc into Sort
func (t *Table) syncSortIn() {
	k := SortKey{t.SortCol, t.Desc}
	switch {
	case t.Sorted && (len(t.Sort) == 0 || t.Sort[0] != k):
		if !t.sortOutOn || t.sortOut != k {
			t.Sort = []SortKey{k}
		}
	case !t.Sorted && t.sortOutOn && len(t.Sort) > 0:
		t.Sort = t.Sort[:0] // the program cleared it
	}
	t.syncSortOut()
}

func (t *Table) syncSortOut() {
	t.Sort = slices.DeleteFunc(t.Sort, func(k SortKey) bool { return k.Col < 0 || k.Col >= len(t.Columns) })
	if len(t.Sort) > 0 {
		t.Sorted, t.SortCol, t.Desc = true, t.Sort[0].Col, t.Sort[0].Desc
		t.sortOut, t.sortOutOn = t.Sort[0], true
	} else {
		t.Sorted, t.sortOutOn = false, false
	}
}

func (col *Column) width() int {
	w := col.Width
	if w <= 0 {
		w = 120
	}
	w = max(w, col.minWidth())
	if col.MaxWidth > 0 {
		w = min(w, col.MaxWidth)
	}
	return w
}

func (col *Column) minWidth() int {
	if col.MinWidth > 0 {
		return col.MinWidth
	}
	return 24
}

func (col *Column) editor() Editor {
	if col.Set == nil {
		return EditNone
	}
	if col.Edit == EditNone {
		return EditText
	}
	return col.Edit
}

// --- The widget ---------------------------------------------------------------------

type editState struct {
	on     bool
	row    int
	col    int
	text   string
	choice int
	first  bool // the editor gets the focus in this run
	err    string
	id     uint64
}

type tableState struct {
	offY, offX float64
	// 1 vertical bar, 2 horizontal bar, 3 a column's edge, 6 a title
	// pressed, 7 a title moved, 8 rows dragged, 9 cells selected
	drag     int
	col      int // the column resized or pressed, -1
	grab     int
	grabY    int
	off0     float64
	w0       int
	moveTo   int // a title moved: before the column shown at this place
	pressRow int // the row (display) pressed
	dropAt   int // rows dragged: before (or into) this display row, -1 none
	dropInto bool
	cellRow  int // the other corner of the selected cells: display row and column
	cellCol  int
	edit     editState
	typed    string
	typedAt  time.Time
	filter   bool // the list of a column's filter is open
	filterC  int
	filterQ  string
	edgeW    int
	// what the rows and the titles show, of the tree being recorded and of
	// the one shown, in turn
	turn  int
	views [2]tableView
	rows  [2][]rowView
	heads [2][]headView
}

// tableHeights are the parts of a table's height
type tableHeights struct {
	row, head, band, filter, panel, foot int
}

// Table shows rows in columns with titles; only the visible rows (and
// columns) are recorded: cell(row, col) records the content of a cell (a
// Label, a Checkbox...); with Column.Value it may record nothing, and the
// table shows the value. cell may be nil then. The user resizes and moves
// the columns by their titles, sorts by a click on a title (Shift for one
// more key), selects rows with the mouse and the keys; the menu of the
// titles filters, groups, pins and hides.
func (c *Ctx) Table(id string, t *Table, rows int, cell func(row, col int)) TableResult {
	return c.table(id, t, rows, nil, cell)
}

// TableTree is a Table whose rows are a tree: children(-1) are the rows at
// the top, children(row) those under a row (nil: none), asked for the open
// rows only (and for the closed ones to know whether they have any, unless
// Table.HasChildren tells). The first column shows the tree: a click on
// the arrow, or Left and Right, open and close a row.
func (c *Ctx) TableTree(id string, t *Table, children func(row int) []int, cell func(row, col int)) TableResult {
	if children == nil {
		children = func(int) []int { return nil }
	}
	return c.table(id, t, -1, children, cell)
}

const (
	treeArrowW = 16
	checkColW  = 26
	detailColW = 20
)

func (c *Ctx) tableHeights(t *Table) tableHeights {
	lh := c.lineH()
	h := tableHeights{row: max(lh+c.rowPad(), c.theme.ControlHeight), head: lh + c.rowPad() + 2}
	if t.RowHeight > 0 {
		h.row = t.RowHeight
	}
	for k := range t.Columns {
		if t.Columns[k].Band != "" && !t.Columns[k].Hidden {
			h.band = lh + 6
			break
		}
	}
	if t.FilterRow {
		h.filter = c.theme.ControlHeight + 6
	}
	if t.GroupPanel {
		h.panel = c.theme.ControlHeight + 10
	}
	if t.anySums() && !t.NoFooter {
		h.foot = h.row
	}
	return h
}

func (c *Ctx) table(id string, t *Table, rows int, children func(row int) []int, cell func(row, col int)) TableResult {
	var res TableResult
	i := c.add(kTable, id, fHover|fFocus|fWheel|fClip)
	nid := c.rec.nodes[i].id
	st := state[tableState](c, nid)
	if t.selected == nil {
		t.selected = map[int]bool{}
	}
	tree := children != nil
	t.kids = children
	st.turn = 1 - st.turn
	if !tree {
		for r := range t.selected { // rows that went
			if r < 0 || r >= rows {
				delete(t.selected, r)
			}
		}
		t.Cursor = min(t.Cursor, rows-1)
		t.anchor = min(t.anchor, rows-1)
	}
	t.fixOrder()
	t.syncSortIn()
	hs := c.tableHeights(t)
	t.rebuild(c, max(rows, 0), children, hs.row)
	m := &t.model
	n := m.count()
	// the cursor's display row follows its row
	if p := m.place(t.Cursor); p >= 0 {
		t.cur = p
	} else if t.Cursor >= 0 || t.cur >= n {
		t.cur = min(max(t.cur, 0), n-1)
		if t.cur >= 0 && m.at(t.cur).kind == rowData {
			t.Cursor = int(m.at(t.cur).row)
		}
	}

	p := c.prev(nid)
	var at image.Point
	if p != nil {
		at = p.r.Size()
	}
	c.assumed = append(c.assumed, assumedSize{nid, at})
	v := c.tableLayout(t, st, hs, p)
	g := c.tableGeomFor(p, v)
	page := max(g.body.Dy()/max(hs.row, 1)-1, 1)
	cursorMoved := false
	before := t.signature(max(rows, 0), tree)

	// rowOf is the row of the program at a display row, -1 of a group
	rowOf := func(i int) int {
		if i < 0 || i >= n {
			return -1
		}
		if d := m.at(i); d.kind == rowData {
			return int(d.row)
		}
		return -1
	}
	// selectRange selects the rows of data between two display rows
	selectRange := func(a, b int) {
		clear(t.selected)
		for k := min(a, b); k <= max(a, b) && k < n; k++ {
			if r := rowOf(k); r >= 0 {
				t.selected[r] = true
			}
		}
	}
	setCursor := func(to int, mods Mods) {
		to = max(0, min(to, n-1))
		if to < n && m.at(to).kind == rowDetail { // over the detail, to a row
			if to > t.cur && to+1 < n {
				to++
			} else {
				to--
			}
		}
		r := rowOf(to)
		switch {
		case t.Multi && mods.Shift:
			a := m.place(t.anchor)
			if a < 0 {
				a = t.cur
			}
			selectRange(a, to)
			res.Selected = true
		case t.Multi && isMod(mods):
		default:
			if r >= 0 && (r != t.Cursor || !t.selected[r] || len(t.selected) != 1) {
				clear(t.selected)
				t.selected[r] = true
				t.anchor = r
				res.Selected = true
			}
		}
		t.cur, t.Cursor = to, r
		cursorMoved = true
	}
	clickRow := func(to int, mods Mods) {
		r := rowOf(to)
		switch {
		case r < 0:
			t.cur, t.Cursor = to, -1
		case t.Multi && isMod(mods):
			t.Select(r, !t.selected[r])
			t.Cursor, t.anchor, t.cur = r, r, to
			res.Selected = true
		case t.Multi && mods.Shift:
			a := m.place(t.anchor)
			if a < 0 {
				a = to
			}
			selectRange(a, to)
			t.Cursor, t.cur = r, to
			res.Selected = true
		default:
			if !t.selected[r] || len(t.selected) != 1 {
				res.Selected = true
			}
			t.SelectOnly(r)
			t.cur = to
		}
	}
	toggle := func(i int) {
		if i < 0 || i >= n {
			return
		}
		d := m.at(i)
		switch {
		case d.kind == rowGroup:
			if t.closedGroups == nil {
				t.closedGroups = map[string]bool{}
			}
			k := m.groups[d.row].key
			t.closedGroups[k] = !t.closedGroups[k]
			t.openVer++
		case d.flags&dBranch != 0:
			t.Expand(int(d.row), d.flags&dOpen == 0)
		default:
			return
		}
		res.Expanded = true
	}
	edit := &st.edit
	visCols := v.cols
	colAt := func(k int) int { // the column shown at a place of the cells' cursor
		if len(visCols) == 0 {
			return -1
		}
		return visCols[max(0, min(k, len(visCols)-1))].col
	}
	dispCol := func(col int) int {
		for k, cl := range visCols {
			if cl.col == col {
				return k
			}
		}
		return -1
	}
	canEdit := func(row, col int) bool {
		return row >= 0 && col >= 0 && col < len(t.Columns) && t.Columns[col].editor() != EditNone && t.Columns[col].editor() != EditCheck
	}
	beginEdit := func(row, col int, typed string) {
		cl := &t.Columns[col]
		*edit = editState{on: true, row: row, col: col, first: true, text: t.CellText(row, col)}
		if cl.editor() == EditDate {
			if tm, ok := t.cellValue(col, row).(time.Time); ok {
				edit.text = tm.Format("2006-01-02")
			}
		}
		if cl.editor() == EditChoice {
			edit.choice = slices.Index(cl.Choices, edit.text)
		}
		if typed != "" {
			edit.text = typed
		}
	}
	commit := func() bool {
		cl := &t.Columns[edit.col]
		var val any = edit.text
		switch cl.editor() {
		case EditNumber:
			x, ok := parseNumText(edit.text)
			if !ok && strings.TrimSpace(edit.text) != "" {
				edit.err = texts.NotNumber
				c.Toast(edit.err)
				return false
			}
			val = x
		case EditDate:
			tm, ok := parseTimeText(strings.TrimSpace(edit.text))
			if !ok && strings.TrimSpace(edit.text) != "" {
				edit.err = texts.NotDate
				c.Toast(edit.err)
				return false
			}
			val = tm
		case EditChoice:
			if edit.choice < 0 || edit.choice >= len(cl.Choices) {
				edit.on = false
				return true
			}
			val = cl.Choices[edit.choice]
		}
		if err := cl.Set(edit.row, val); err != nil {
			edit.err = err.Error()
			c.Toast(edit.err)
			return false
		}
		res.Edited, res.EditRow, res.EditCol = true, edit.row, edit.col
		edit.on = false
		t.resum()
		return true
	}

	// --- the editor of a cell ---------------------------------------------------------------
	if edit.on {
		inEdit := edit.id != 0 && c.focus == edit.id
		switch {
		case edit.row < 0 || edit.col >= len(t.Columns) || m.place(edit.row) < 0 && !tree:
			edit.on = false
		case inEdit && c.ev.kind == evKey && !c.ev.used && noMods(c.ev.mods) && c.ev.key == platform.KeyEnter:
			if commit() {
				c.setFocus(nid)
				if t.Cells {
					setCursor(t.cur+1, Mods{})
				}
			}
			c.ev.used = true
		case inEdit && c.ev.kind == evKey && !c.ev.used && c.ev.key == platform.KeyEsc:
			edit.on = false
			c.setFocus(nid)
			c.ev.used = true
		case !edit.first && edit.id != 0 && !inEdit && c.popup != edit.id:
			if !commit() { // the focus went elsewhere: what is right is taken
				edit.on = false
			}
		}
		edit.first = false
	}

	// --- the keys ---------------------------------------------------------------------
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used && n > 0 {
		k, mods := c.ev.key, c.ev.mods
		used := true
		cur := t.cur
		d := m.at(max(0, min(cur, n-1)))
		switch k {
		case platform.KeyArrowUp:
			setCursor(cur-1, mods)
		case platform.KeyArrowDown:
			setCursor(cur+1, mods)
		case platform.KeyPageUp:
			setCursor(cur-page, mods)
		case platform.KeyPageDown:
			setCursor(cur+page, mods)
		case platform.KeyHome:
			if t.Cells && !isMod(mods) {
				t.CursorCol = colAt(0)
				cursorMoved = true
				break
			}
			setCursor(0, mods)
		case platform.KeyEnd:
			if t.Cells && !isMod(mods) {
				t.CursorCol = colAt(len(visCols) - 1)
				cursorMoved = true
				break
			}
			setCursor(n-1, mods)
		case platform.KeyArrowLeft, platform.KeyArrowRight:
			right := k == platform.KeyArrowRight
			switch {
			case t.Cells && !(d.flags&dBranch != 0 && dispCol(t.CursorCol) == 0):
				dc := dispCol(t.CursorCol) - 1
				if right {
					dc += 2
				}
				if !mods.Shift {
					st.cellRow, st.cellCol = -1, -1
				} else if st.cellRow < 0 {
					st.cellRow, st.cellCol = cur, dispCol(t.CursorCol)
				}
				t.CursorCol = colAt(dc)
				cursorMoved = true
			case d.kind == rowGroup || d.flags&dBranch != 0:
				open := d.flags&dOpen != 0
				switch {
				case right && !open, !right && open:
					toggle(cur)
				case right && cur+1 < n:
					setCursor(cur+1, Mods{})
				case !right && d.depth > 0:
					for j := cur - 1; j >= 0; j-- {
						if m.at(j).depth < d.depth {
							setCursor(j, Mods{})
							break
						}
					}
				}
			case !right && d.depth > 0 && (tree || len(m.groups) > 0):
				for j := cur - 1; j >= 0; j-- {
					if m.at(j).depth < d.depth {
						setCursor(j, Mods{})
						break
					}
				}
			default:
				if right {
					st.offX += 40
				} else {
					st.offX -= 40
				}
			}
		case platform.KeyNumpadAsterisk:
			if r := rowOf(cur); tree && r >= 0 {
				seen := map[int]bool{} // a loop: not again
				var walk func(r, depth int)
				walk = func(r, depth int) {
					if depth > 64 || seen[r] {
						return
					}
					seen[r] = true
					if ks := children(r); len(ks) > 0 {
						t.Expand(r, true)
						for _, k := range ks {
							walk(k, depth+1)
						}
					}
				}
				walk(r, 0)
				res.Expanded = true
			}
		case platform.KeySpace:
			r := rowOf(cur)
			switch {
			case t.Checks && r >= 0 && noMods(mods):
				on := !t.checked[r]
				for _, s := range t.selectedOr(r) {
					t.Check(s, on)
				}
				res.Checked = true
			case t.Multi && isMod(mods) && r >= 0:
				t.Select(r, !t.selected[r])
				res.Selected = true
			case r >= 0 && !t.selected[r]:
				clickRow(cur, Mods{})
			case r < 0:
				toggle(cur)
			}
		case platform.KeyA:
			if !(t.Multi && isMod(mods)) {
				used = false
				break
			}
			selectRange(0, n-1)
			res.Selected = true
		case platform.KeyC, platform.KeyInsert:
			if !isMod(mods) || mods.Shift {
				used = false
				break
			}
			platform.ClipboardSetText(t.copyText(st, visCols))
		case platform.KeyV:
			if !isMod(mods) || !t.Cells {
				used = false
				break
			}
			if s, err := platform.ClipboardGetText(); err == nil {
				t.paste(&res, s, cur, dispCol(t.CursorCol), visCols)
			}
		case platform.KeyF2:
			col := t.CursorCol
			if !t.Cells {
				col = -1
				for _, cl := range visCols {
					if canEdit(rowOf(cur), cl.col) {
						col = cl.col
						break
					}
				}
			}
			if canEdit(rowOf(cur), col) {
				beginEdit(rowOf(cur), col, "")
			}
		case platform.KeyEnter:
			r := rowOf(cur)
			switch {
			case !noMods(mods):
			case r < 0:
				toggle(cur)
			case t.Cells && canEdit(r, t.CursorCol):
				beginEdit(r, t.CursorCol, "")
			default:
				res.Activated = true
			}
		default:
			used = false
		}
		c.ev.used = used
	}
	// typing: in a spreadsheet the cell is edited, else the row found
	if c.focus == nid && c.ev.kind == evChar && !c.ev.used && !isMod(c.ev.mods) && n > 0 {
		s := string(c.ev.ch)
		if r := rowOf(t.cur); t.Cells && canEdit(r, t.CursorCol) {
			beginEdit(r, t.CursorCol, s)
		} else if len(visCols) > 0 {
			if time.Since(st.typedAt) > time.Second {
				st.typed = ""
			}
			st.typed += strings.ToLower(s)
			st.typedAt = time.Now()
			from := t.cur
			if len(st.typed) == 1 {
				from++
			}
			col := visCols[0].col
			for j := range min(n, 200000) {
				k := (from + j) % n
				if r := rowOf(k); r >= 0 && strings.HasPrefix(strings.ToLower(t.CellText(r, col)), st.typed) {
					setCursor(k, Mods{})
					break
				}
			}
		}
		c.ev.used = true
	}

	// --- the mouse ----------------------------------------------------------------------
	if p != nil {
		head := c.headAt(nid, c.active)
		switch c.ev.kind {
		case evWheel:
			if c.wheelTarget == nid && !c.ev.used {
				dx, _ := c.wheelBy(40)
				_, dy := c.wheelBy(3 * float64(hs.row))
				if c.ev.mods.Shift {
					_, d := c.wheelBy(40)
					st.offX -= dx + d
				} else {
					st.offX -= dx
					st.offY -= dy
				}
				c.ev.used = true
			}
		case evDown:
			pt := c.ptr
			left := c.ev.btn == platform.MouseButtonLeft
			switch {
			case !left:
			case c.active == nid && pt.In(g.vbar):
				y0, y1 := scrollThumb(g.vbar, g.contentH, st.offY)
				switch {
				case pt.Y < y0:
					st.offY -= float64(g.body.Dy())
				case pt.Y >= y1:
					st.offY += float64(g.body.Dy())
				default:
					st.drag, st.grab, st.off0 = 1, pt.Y, st.offY
				}
			case c.active == nid && pt.In(g.hbar):
				st.drag, st.grab, st.off0 = 2, pt.X, st.offX
			case c.active == nid && pt.In(g.panel):
				for _, ch := range v.chips {
					if pt.In(ch.cross) {
						t.GroupBy = slices.DeleteFunc(t.GroupBy, func(k int) bool { return k == ch.col })
						res.Expanded = true
					}
				}
			case (c.active == nid || head >= 0) && pt.In(g.head):
				if e := v.colEdge(g, pt.X); e >= 0 && !t.Columns[e].NoResize {
					if c.ev.dbl {
						c.autoSize(t, e, v)
						res.Changed = true
					} else {
						st.drag, st.col, st.grab, st.w0 = 3, e, pt.X, v.widthOf(e)
					}
				} else if head >= 0 {
					st.drag, st.col, st.grab = 6, head, pt.X
					if v.funnel(g, head).Overlaps(image.Rectangle{pt, pt.Add(image.Pt(1, 1))}) {
						st.filter, st.filterC, st.filterQ = !st.filter || st.filterC != head, head, ""
						st.drag = 0
					}
				} else if t.Checks && pt.X < g.body.Min.X+checkColW {
					on := v.checkAll != 2
					for r := range rowsOrN(m) {
						if rr := rowOf(r); rr >= 0 {
							t.Check(rr, on)
						}
					}
					res.Checked = true
				}
			}
			// a press on a row (not on a widget in it)
			if rn := c.shown.find(c.active); left && rn != nil && rn.kind == kTableRow && rn.parent >= 0 && c.shown.nodes[rn.parent].id == nid {
				di := rn.ival
				rv, _ := rn.ext.(*rowView)
				r := rowOf(di)
				switch {
				case rv != nil && rv.arrow.Dx() > 0 && pt.In(rv.arrow.Inset(-2)):
					toggle(di)
					t.cur, t.Cursor = di, r
				case rv != nil && rv.check.Dx() > 0 && pt.In(rv.check.Inset(-3)) && r >= 0:
					on := !t.checked[r]
					for _, s := range t.selectedOr(r) {
						t.Check(s, on)
					}
					res.Checked = true
				case rv != nil && rv.detail.Dx() > 0 && pt.In(rv.detail.Inset(-2)) && r >= 0:
					t.ShowDetail(r, !t.details[r])
					res.Expanded = true
				default:
					col := v.colAtX(g, pt.X)
					if t.Cells && col >= 0 {
						if c.ev.mods.Shift {
							if st.cellRow < 0 {
								st.cellRow, st.cellCol = t.cur, dispCol(t.CursorCol)
							}
						} else {
							st.cellRow, st.cellCol = di, dispCol(col)
						}
						t.CursorCol = col
						st.drag = 9
					}
					if !(t.selected[r] && t.RowDrag && noMods(c.ev.mods) && !c.ev.mods.Shift) || c.ev.dbl {
						clickRow(di, c.ev.mods)
					} else {
						t.cur, t.Cursor = di, r
					}
					if t.RowDrag && r >= 0 && !t.Cells {
						st.drag, st.pressRow, st.grabY, st.dropAt = 8, di, pt.Y, -1
					}
					if c.ev.dbl {
						switch {
						case r < 0:
							toggle(di)
						case canEdit(r, col) && (t.Cells || !res.Activated && t.dataMode()):
							beginEdit(r, col, "")
						case rv != nil && rv.branch && !t.Cells:
							toggle(di)
							res.Activated = true
						default:
							res.Activated = true
						}
					}
				}
			}
			if c.ev.btn == platform.MouseButtonRight {
				if rn := c.shown.find(c.hot); rn != nil && rn.kind == kTableRow && rn.parent >= 0 &&
					c.shown.nodes[rn.parent].id == nid {
					if r := rowOf(rn.ival); r >= 0 && !t.selected[r] {
						clickRow(rn.ival, Mods{}) // a right press selects the row for its context menu
					}
				}
			}
		case evMove:
			if c.active == nid || head >= 0 || st.drag >= 8 {
				switch st.drag {
				case 1:
					y0, y1 := scrollThumb(g.vbar, g.contentH, st.off0)
					if room := float64(g.vbar.Dy() - (y1 - y0)); room > 0 {
						st.offY = st.off0 + float64(c.ptr.Y-st.grab)*float64(g.contentH-g.body.Dy())/room
					}
				case 2:
					if w := float64(g.hbar.Dx()); w > 0 {
						st.offX = st.off0 + float64(c.ptr.X-st.grab)*float64(g.contentW)/w
					}
				case 3:
					if st.col >= 0 && st.col < len(t.Columns) {
						col := &t.Columns[st.col]
						col.Width = max(col.minWidth(), st.w0+c.ptr.X-st.grab)
						if col.MaxWidth > 0 {
							col.Width = min(col.Width, col.MaxWidth)
						}
						col.Grow = 0
						res.Changed = true
						c.changed = true
					}
				case 6, 7:
					if st.drag == 6 && abs(c.ptr.X-st.grab) > 5 && st.col >= 0 && !t.Columns[st.col].NoMove {
						st.drag = 7
					}
					if st.drag == 7 {
						st.moveTo = v.moveTarget(g, st.col, c.ptr.X)
					}
				case 8:
					if abs(c.ptr.Y-st.grabY) > 5 || st.dropAt >= 0 {
						st.dropAt, st.dropInto = v.dropTarget(g, m, c.ptr.Y, tree)
					}
				case 9:
					if rn := c.shown.find(c.hot); rn != nil && rn.kind == kTableRow && rn.ival >= 0 {
						t.cur, t.Cursor = rn.ival, rowOf(rn.ival)
					}
					if col := v.colAtX(g, c.ptr.X); col >= 0 {
						t.CursorCol = col
					}
				}
			}
		case evUp:
			switch st.drag {
			case 6:
				if st.col >= 0 && st.col < len(t.Columns) && !t.Columns[st.col].NoSort && c.headAt(nid, c.hot) == st.col {
					t.sortBy(st.col, c.ev.mods.Shift)
					res.Sorted = true
				}
			case 7:
				if c.ptr.In(g.panel) && !t.Columns[st.col].NoGroup && t.Columns[st.col].Value != nil {
					if !slices.Contains(t.GroupBy, st.col) {
						t.GroupBy = append(t.GroupBy, st.col)
						res.Expanded = true
					}
				} else if t.moveColumn(st.col, st.moveTo, v) {
					res.Changed = true
				}
			case 8:
				if st.dropAt >= 0 {
					rows := t.selectedOr(rowOf(st.pressRow))
					to, where := st.dropAt, DropBefore
					if st.dropInto {
						where = DropInto
					} else if to >= n {
						to, where = n-1, DropAfter
					}
					for to >= 0 && rowOf(to) < 0 && where != DropAfter {
						to++
						if to >= n {
							to, where = n-1, DropAfter
							break
						}
					}
					if r := rowOf(to); r >= 0 && !(slices.Contains(rows, r) && where == DropInto) {
						res.Moved, res.MoveRows, res.MoveTo, res.MoveWhere = true, rows, r, where
					}
				}
			}
			st.drag, st.col, st.dropAt = 0, -1, -1
		}
		if c.active != nid && head < 0 && st.drag != 8 && st.drag != 9 {
			if st.drag != 0 && c.ev.kind != evUp {
				st.drag, st.col = 0, -1
			}
		}
		if c.active == 0 && st.drag != 0 {
			st.drag, st.col, st.dropAt = 0, -1, -1
		}
	}

	// the menu of the titles and the filter's list
	if after := t.signature(max(rows, 0), tree); after != before {
		if !res.Sorted && !res.Expanded {
			res.Filtered = true
		}
		t.rebuild(c, max(rows, 0), children, hs.row)
		n = m.count()
		if p := m.place(t.Cursor); p >= 0 {
			t.cur = p
		}
	}
	t.cur = max(0, min(t.cur, n-1))
	hs = c.tableHeights(t)
	v = c.tableLayout(t, st, hs, p)
	g = c.tableGeomFor(p, v)
	if t.scrollTo > 0 {
		if k := m.place(t.scrollTo - 1); k >= 0 {
			t.cur, cursorMoved = k, true
		}
		t.scrollTo = 0
	}
	if cursorMoved && t.cur >= 0 && n > 0 {
		top, bot := float64(v.rowY(t.cur)), float64(v.rowY(t.cur+1))
		if top < st.offY {
			st.offY = top
		}
		if bot > st.offY+float64(g.body.Dy()) {
			st.offY = bot - float64(g.body.Dy())
		}
		if t.Cells {
			if k := dispCol(t.CursorCol); k >= 0 && visCols[k].sec == 1 {
				x0, x1 := float64(visCols[k].x), float64(visCols[k].x+visCols[k].w)
				vw := float64(g.center.Dx())
				if x0 < st.offX {
					st.offX = x0
				} else if x1 > st.offX+vw {
					st.offX = x1 - vw
				}
			}
		}
		if !isMod(c.ev.mods) && !c.ev.mods.Shift && c.ev.kind == evKey && t.Cells {
			st.cellRow, st.cellCol = -1, -1
		}
	}
	st.offY = math.Max(0, math.Min(st.offY, float64(g.contentH-g.body.Dy())))
	st.offX = math.Max(0, math.Min(st.offX, float64(g.contentW-g.center.Dx())))
	v.offX, v.offY = st.offX, st.offY
	v.cursor = t.cur
	v.focusCol = dispCol(t.CursorCol)
	if t.Cells {
		r0, c0 := st.cellRow, st.cellCol
		if r0 < 0 || c0 < 0 {
			r0, c0 = t.cur, v.focusCol
		}
		v.cellSel = image.Rect(min(r0, t.cur), min(c0, v.focusCol), max(r0, t.cur)+1, max(c0, v.focusCol)+1)
	}
	if st.drag == 7 {
		v.moving, v.moveTo = st.col, st.moveTo
	}
	if st.drag == 8 {
		v.dropAt, v.dropInto = st.dropAt, st.dropInto
	} else {
		v.dropAt = -1
	}
	v.resizing = st.drag == 3

	nd := &c.rec.nodes[i]
	nd.ext = v
	nd.on = c.focus == nid

	// --- the visible rows -----------------------------------------------------------
	first, end := v.visibleRows(g.body.Dy())
	rowBuf := st.rows[st.turn][:0]
	if cap(rowBuf) < end-first {
		rowBuf = make([]rowView, 0, end-first+8)
	}
	headBuf := st.heads[st.turn][:0]
	if cap(headBuf) < len(v.cols) {
		headBuf = make([]headView, 0, len(v.cols)+4)
	}
	old := c.begin(i)
	leftX := g.left.Min.X
	for di := first; di < end; di++ {
		d := m.at(di)
		switch d.kind {
		case rowGroup:
			c.PushIDString(m.groups[d.row].key)
		case rowDetail:
			c.PushID(-2 - int(d.row))
		default:
			c.PushID(int(d.row))
		}
		k := c.add(kTableRow, "row", fHover)
		rn := &c.rec.nodes[k]
		rn.ival = di
		rowBuf = append(rowBuf, rowView{row: int(d.row), kind: d.kind, depth: int(d.depth), open: d.flags&dOpen != 0, branch: d.flags&dBranch != 0, stripe: t.Stripes && di%2 == 1})
		rv := &rowBuf[len(rowBuf)-1]
		rn.ext = rv
		row := int(d.row)
		if d.kind == rowData {
			rn.on = t.selected[row] && !t.Cells
			if t.Checks {
				rv.checked = t.checkState(row, d.flags&dBranch != 0)
			}
			if t.RowStyle != nil {
				rv.style = t.RowStyle(row)
			}
			rv.hasDetail = t.Detail != nil
			rv.detailOn = t.details[row]
		}
		if d.kind == rowGroup {
			grp := &m.groups[d.row]
			rv.label = grp.label
			rv.count = grp.count
		}
		rn.sub = di == t.cur
		c.begin(k)
		switch d.kind {
		case rowDetail:
			ci := c.add(kTableCell, "", fClip)
			c.rec.nodes[ci].ival = -1
			c.rec.nodes[ci].pad = 4
			c.begin(ci)
			c.nx.clear()
			if t.Detail != nil {
				t.Detail(row)
			}
			c.end(k)
		default:
			for _, cl := range v.cols {
				if !v.colSeen(cl, g) {
					continue
				}
				c.nx.clear()
				ci := c.add(kTableCell, "", fClip)
				cn := &c.rec.nodes[ci]
				cn.ival = cl.col
				col := &t.Columns[cl.col]
				if d.kind == rowData {
					if col.Style != nil {
						s := col.Style(row)
						cn.ext = &s
					}
					if t.Cells {
						dc := dispCol(cl.col)
						cn.on = image.Pt(di, dc).In(v.cellSel)
						cn.sub = di == t.cur && dc == v.focusCol
					}
				}
				c.begin(ci)
				c.nx.clear()
				switch {
				case d.kind == rowGroup:
					if s := m.groups[d.row].sums[cl.col]; s != "" {
						c.Style(Bold).Label(s)
					}
				case edit.on && edit.row == row && edit.col == cl.col:
					c.tableEditor(t, edit)
				default:
					if cell != nil {
						cell(row, cl.col)
					}
					if c.rec.nodes[ci].first < 0 {
						c.defaultCell(t, row, cl.col, &res)
					}
				}
				c.end(k)
			}
		}
		c.end(i)
		c.PopID()
	}
	// the titles, over the rows
	for _, cl := range v.cols {
		if !v.colSeen(cl, g) {
			continue
		}
		col := &t.Columns[cl.col]
		c.nx.clear()
		k := c.add(kTableHead, "#head:"+col.id(), fHover)
		hn := &c.rec.nodes[k]
		hn.text, hn.ival, hn.tip = col.Title, cl.col, col.Tip
		headBuf = append(headBuf, headView{align: col.Align, filtered: strings.TrimSpace(col.Filter) != "" || len(col.Out) > 0,
			funnel: col.Value != nil && !col.NoFilter && t.dataMode()})
		hv := &headBuf[len(headBuf)-1]
		for si, sk := range t.Sort {
			if sk.Col == cl.col {
				hv.sort, hv.desc = si+1, sk.Desc
			}
		}
		hv.many = len(t.Sort) > 1
		hv.pressed = st.drag == 6 && st.col == cl.col
		hn.ext = hv
		if !t.NoMenu {
			c.columnMenu(t, cl.col, st, &res)
		}
		if st.filter && st.filterC == cl.col {
			c.filterList(t, cl.col, st, &res)
		}
	}
	if t.FilterRow {
		for _, cl := range v.cols {
			col := &t.Columns[cl.col]
			if !v.colSeen(cl, g) {
				continue
			}
			c.nx.clear()
			k := c.add(kTableCell, "", fClip)
			c.rec.nodes[k].ival, c.rec.nodes[k].sub, c.rec.nodes[k].pad = cl.col, true, 3
			c.begin(k)
			if col.Value != nil && !col.NoFilter {
				c.nx.clear()
				if c.Placeholder("⌕").TextBox("##filter:"+col.id(), &col.Filter) {
					res.Filtered = true
				}
			}
			c.end(i)
		}
	}
	c.end(old)
	_ = leftX
	st.rows[st.turn], st.heads[st.turn] = rowBuf, headBuf
	if st.filter && (st.filterC < 0 || st.filterC >= len(t.Columns)) {
		st.filter = false
	}
	c.last = nid
	if res.Sorted || res.Selected || res.Activated || res.Edited || res.Checked || res.Expanded || res.Filtered || res.Changed || res.Moved {
		c.changed = true
	}
	t.syncSortOut()
	return res
}

func abs(x int) int { return max(x, -x) }

func rowsOrN(m *tableModel) int { return m.count() }

// selectedOr is the selection if the row is in it, else the row
func (t *Table) selectedOr(row int) []int {
	if t.selected[row] {
		return t.SelectedRows()
	}
	return []int{row}
}

// headAt is the column of the title the node is, of the table; -1
func (c *Ctx) headAt(table, id uint64) int {
	if n := c.shown.find(id); n != nil && n.kind == kTableHead && n.parent >= 0 && c.shown.nodes[n.parent].id == table {
		return n.ival
	}
	return -1
}

// sortBy sorts by the column: again it turns the order, a third time it
// stops; with more, one more key
func (t *Table) sortBy(col int, more bool) {
	at := slices.IndexFunc(t.Sort, func(k SortKey) bool { return k.Col == col })
	switch {
	case more && at >= 0:
		t.Sort[at].Desc = !t.Sort[at].Desc
	case more:
		t.Sort = append(t.Sort, SortKey{Col: col})
	case at == 0 && len(t.Sort) == 1 && t.Sort[0].Desc && t.dataMode():
		t.Sort = t.Sort[:0]
	case at == 0 && len(t.Sort) == 1:
		t.Sort[0].Desc = !t.Sort[0].Desc
	default:
		t.Sort = []SortKey{{Col: col}}
	}
	t.syncSortOut()
}

// moveColumn puts the column before the one shown at the place
func (t *Table) moveColumn(col, to int, v *tableView) bool {
	if to < 0 || to > len(v.cols) {
		return false
	}
	from := slices.Index(t.order, col)
	if from < 0 {
		return false
	}
	target := -1
	if to < len(v.cols) {
		target = v.cols[to].col
	}
	if target == col {
		return false
	}
	t.order = slices.Delete(t.order, from, from+1)
	at := len(t.order)
	if target >= 0 {
		at = slices.Index(t.order, target)
	} else if len(v.cols) > 0 { // after the last one shown of its part
		last := v.cols[len(v.cols)-1].col
		at = slices.Index(t.order, last) + 1
	}
	t.order = slices.Insert(t.order, at, col)
	return true
}

// checkState is the check box of a row: of a branch, from those under it
func (t *Table) checkState(row int, branch bool) int {
	if !branch || t.kids == nil {
		return 2 * b2i(t.checked[row])
	}
	on, off := 0, 0
	if t.checkSeen == nil {
		t.checkSeen = map[int]bool{}
	}
	seen := t.checkSeen // a loop: not again
	clear(seen)
	var walk func(r, depth int)
	walk = func(r, depth int) {
		if seen[r] {
			return
		}
		seen[r] = true
		ks := t.kids(r)
		if len(ks) == 0 || depth > 32 {
			if t.checked[r] {
				on++
			} else {
				off++
			}
			return
		}
		for _, k := range ks {
			if k != r {
				walk(k, depth+1)
			}
		}
	}
	walk(row, 0)
	switch {
	case on > 0 && off == 0:
		return 2
	case on > 0:
		return 1
	}
	return 0
}

// resum makes the sums under the columns again, after an edit
func (t *Table) resum() {
	m := &t.model
	if m.foot == nil {
		return
	}
	var rows []int32
	for i := range m.count() {
		if d := m.at(i); d.kind == rowData {
			rows = append(rows, d.row)
		}
	}
	m.foot = t.sums(rows)
}

// defaultCell shows the value of a cell
func (c *Ctx) defaultCell(t *Table, row, col int, res *TableResult) {
	cl := &t.Columns[col]
	if cl.Value == nil {
		return
	}
	if cl.editor() == EditCheck {
		b, _ := cl.Value(row).(bool)
		if c.Checkbox("##check", &b) {
			if err := cl.Set(row, b); err == nil {
				res.Edited, res.EditRow, res.EditCol = true, row, col
				t.resum()
			}
		}
		return
	}
	if b, ok := cl.Value(row).(bool); ok && cl.Format == nil { // a mark, not a letter fonts may lack
		if b {
			c.IconLabel(IconCheck)
		}
		return
	}
	s := t.CellText(row, col)
	if s == "" {
		return
	}
	var st CellStyle
	if cl.Style != nil {
		st = cl.Style(row)
	}
	if t.RowStyle != nil && st.Text.A == 0 {
		rs := t.RowStyle(row)
		st.Text, st.Font = rs.Text, st.Font|rs.Font
	}
	if st.Text.A != 0 {
		c.Color(st.Text)
	}
	if st.Font != 0 {
		c.Style(st.Font)
	}
	c.Label(s)
}

// copyText is the selection as text for the clipboard: cells between tabs
func (t *Table) copyText(st *tableState, cols []colLay) string {
	m := &t.model
	var b strings.Builder
	line := func(row int, from, to int) {
		from = max(from, 0) // the cursor's column is hidden
		for k := from; k < to && k < len(cols); k++ {
			if k > from {
				b.WriteByte('\t')
			}
			b.WriteString(quoteCell(t.CellText(row, cols[k].col), '\t'))
		}
		b.WriteByte('\n')
	}
	if t.Cells {
		r0, c0 := st.cellRow, st.cellCol
		cc := slices.IndexFunc(cols, func(cl colLay) bool { return cl.col == t.CursorCol })
		if r0 < 0 || c0 < 0 {
			r0, c0 = t.cur, cc
		}
		for i := min(r0, t.cur); i <= max(r0, t.cur) && i < m.count(); i++ {
			if d := m.at(i); d.kind == rowData {
				line(int(d.row), min(c0, cc), max(c0, cc)+1)
			}
		}
		return b.String()
	}
	rows := t.SelectedRows()
	if len(rows) == 0 && t.Cursor >= 0 {
		rows = []int{t.Cursor}
	}
	slices.SortFunc(rows, func(a, b int) int { return m.place(a) - m.place(b) })
	for _, r := range rows {
		line(r, 0, len(cols))
	}
	return b.String()
}

// paste puts cells from the clipboard from the cursor on
func (t *Table) paste(res *TableResult, s string, cur, dc int, cols []colLay) {
	m := &t.model
	for i, cells := range parseTSV(s) {
		di := cur + i
		if di >= m.count() {
			break
		}
		d := m.at(di)
		if d.kind != rowData {
			continue
		}
		for j, text := range cells {
			if dc+j >= len(cols) || dc < 0 {
				break
			}
			col := &t.Columns[cols[dc+j].col]
			if col.Set == nil {
				continue
			}
			var val any = text
			switch col.editor() {
			case EditNumber:
				x, ok := parseNumText(text)
				if !ok {
					continue
				}
				val = x
			case EditDate:
				tm, ok := parseTimeText(text)
				if !ok {
					continue
				}
				val = tm
			case EditCheck:
				val = text != "" && text != "0" && !strings.EqualFold(text, "false")
			}
			if col.Set(int(d.row), val) == nil {
				res.Edited, res.EditRow, res.EditCol = true, int(d.row), cols[dc+j].col
			}
		}
	}
	t.resum()
}
