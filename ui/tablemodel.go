package ui

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The data of a table: the rows as they are shown, by the columns'
// values: filtered, sorted, grouped, or a tree; the sums. Made again only
// when what it depends on changes (see Table.Refresh).

// dispRow is a row as it is shown
type dispRow struct {
	row   int32 // of the program; of a group: its index in groups
	kind  uint8 // rowData, rowGroup, rowDetail
	depth uint8
	flags uint8 // dOpen, dBranch
}

const (
	rowData uint8 = iota
	rowGroup
	rowDetail
)

const (
	dOpen   uint8 = 1 << iota // a branch or a group shown open
	dBranch                   // a row of a tree with children
)

// tableGroup is a group of rows with the same value in a column
type tableGroup struct {
	key   string // the values of the groups it is in and its own
	col   int
	label string
	count int
	sums  map[int]string
}

type tableModel struct {
	sig     uint64
	vis     []dispRow // nil: the rows as they are, all of them
	n       int       // the rows of the program (of a tree: the most seen + 1)
	pos     []int32   // a row's place in vis, -1 not shown; nil with vis
	ys      []int     // the top of each row shown and the bottom of the last; nil: all of rowH
	groups  []tableGroup
	foot    map[int]string // the sums under the columns
	agg     map[[2]int]any // of a tree: (row, col) the sum of a branch
	matched int            // the rows of data shown
	hasKids map[int32]bool // of a tree
	parent  map[int32]int32
}

func (m *tableModel) count() int {
	if m.vis == nil {
		return m.n
	}
	return len(m.vis)
}

func (m *tableModel) at(i int) dispRow {
	if m.vis == nil {
		return dispRow{row: int32(i)}
	}
	return m.vis[i]
}

// place is where a row of the program is shown, -1 nowhere
func (m *tableModel) place(row int) int {
	if m.vis == nil {
		if row >= 0 && row < m.n {
			return row
		}
		return -1
	}
	if row < 0 || row >= len(m.pos) {
		return -1
	}
	return int(m.pos[row])
}

// --- Values -------------------------------------------------------------------------

// numOf is a value as a number
func numOf(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, !math.IsNaN(x)
	case time.Duration:
		return float64(x), true
	}
	return 0, false
}

// rank orders values of different kinds: numbers, texts, times, the rest;
// nothing last
func rank(v any) int {
	if v == nil {
		return 9
	}
	if _, ok := numOf(v); ok {
		return 0
	}
	switch v.(type) {
	case string:
		return 1
	case time.Time:
		return 2
	case bool:
		return 3
	}
	return 4
}

func compareValues(a, b any) int {
	ra, rb := rank(a), rank(b)
	if ra != rb {
		return ra - rb
	}
	switch ra {
	case 0:
		x, _ := numOf(a)
		y, _ := numOf(b)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	case 1:
		return naturalCompare(a.(string), b.(string))
	case 2:
		return a.(time.Time).Compare(b.(time.Time))
	case 3:
		return b2i(a.(bool)) - b2i(b.(bool))
	case 9:
		return 0
	}
	return naturalCompare(fmt.Sprint(a), fmt.Sprint(b))
}

// naturalCompare orders texts as people do: case aside, "file9" before
// "file10"
func naturalCompare(a, b string) int {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		ca, cb := a[i], b[j]
		if isDigit(ca) && isDigit(cb) {
			si, sj := i, j
			for i < len(a) && isDigit(a[i]) {
				i++
			}
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			x, y := strings.TrimLeft(a[si:i], "0"), strings.TrimLeft(b[sj:j], "0")
			if len(x) != len(y) {
				return len(x) - len(y)
			}
			if x != y {
				return strings.Compare(x, y)
			}
			continue
		}
		ra, na := utf8.DecodeRuneInString(a[i:])
		rb, nb := utf8.DecodeRuneInString(b[j:])
		if fa, fb := unicode.ToLower(ra), unicode.ToLower(rb); fa != fb {
			return int(fa) - int(fb)
		}
		i, j = i+na, j+nb
	}
	if d := (len(a) - i) - (len(b) - j); d != 0 {
		return d
	}
	return strings.Compare(a, b)
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// formatValue is a value as a table shows it
func formatValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "✓"
		}
		return ""
	case float64:
		return formatFloat(x)
	case float32:
		return formatFloat(float64(x))
	case time.Time:
		if x.IsZero() {
			return ""
		}
		if x.Hour() == 0 && x.Minute() == 0 && x.Second() == 0 {
			return x.Format("2006-01-02")
		}
		return x.Format("2006-01-02 15:04")
	case fmt.Stringer:
		return x.String()
	}
	return fmt.Sprint(v)
}

func formatFloat(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return strconv.FormatFloat(x, 'g', -1, 64)
	}
	if a := math.Abs(x); a != 0 && (a >= 1e15 || a < 1e-6) {
		return strconv.FormatFloat(x, 'g', 6, 64)
	}
	s := strconv.FormatFloat(x, 'f', 6, 64)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// cellValue is the value of a cell: its own, or of a branch the sum of
// its rows
func (t *Table) cellValue(col, row int) any {
	cl := &t.Columns[col]
	if cl.Value == nil {
		return nil
	}
	v := cl.Value(row)
	if v == nil && t.model.agg != nil {
		if a, ok := t.model.agg[[2]int{row, col}]; ok {
			return a
		}
	}
	return v
}

// CellText is the text of a cell as the table shows and copies it, by the
// column's Value and Format
func (t *Table) CellText(row, col int) string {
	if col < 0 || col >= len(t.Columns) {
		return ""
	}
	v := t.cellValue(col, row)
	if f := t.Columns[col].Format; f != nil {
		if v == nil {
			return ""
		}
		return f(v)
	}
	return formatValue(v)
}

// --- Filters ------------------------------------------------------------------------

// A filter of a column is a text: "abc" has it, "=abc" is it, "!abc" has
// it not, "^abc" begins with it, "$abc" ends with it; of numbers and times
// "> 5", ">= 5", "< 5", "<= 5", "!= 5", "1..5"; "=" alone: empty; "a | b":
// either. Letters of any case.

type filterTerm struct {
	op       string // "~", "=", "!", "^", "$", "<", "<=", ">", ">=", "!=", ".."
	text     string // lower case
	num, hi  float64
	isNum    bool
	tm, tmHi time.Time
	isTime   bool
}

type compiledFilter struct {
	src   string
	terms []filterTerm
	out   map[string]bool
}

var timeLayouts = []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02", "2006-01", "2006"}

func parseTimeText(s string) (time.Time, bool) {
	for _, l := range timeLayouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// timeAfter is the first instant after the period that s names: the
// next second, minute, day, month or year, so that a range ending in
// "2022" holds all of 2022
func timeAfter(s string) (time.Time, bool) {
	steps := [][3]int{{0, 0, 0}, {0, 0, 0}, {0, 0, 1}, {0, 1, 0}, {1, 0, 0}}
	for i, l := range timeLayouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			switch i {
			case 0:
				return t.Add(time.Second), true
			case 1:
				return t.Add(time.Minute), true
			}
			return t.AddDate(steps[i][0], steps[i][1], steps[i][2]), true
		}
	}
	return time.Time{}, false
}

func parseNumText(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if s == "" {
		return 0, false
	}
	if strings.Count(s, ",") == 1 && !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

func compileFilter(src string) []filterTerm {
	var terms []filterTerm
	for _, part := range strings.Split(src, "|") {
		p := strings.TrimSpace(part)
		if p == "" && len(src) > 0 && !strings.Contains(src, "=") {
			continue
		}
		tm := filterTerm{op: "~"}
		for _, op := range []string{">=", "<=", "!=", ">", "<", "=", "!", "^", "$"} {
			if strings.HasPrefix(p, op) {
				tm.op, p = op, strings.TrimSpace(p[len(op):])
				break
			}
		}
		if a, b, ok := strings.Cut(p, ".."); ok && tm.op == "~" {
			x, okx := parseNumText(a)
			y, oky := parseNumText(b)
			if okx && oky {
				tm.op, tm.num, tm.hi, tm.isNum = "..", x, y, true
			}
			if ta, ok1 := parseTimeText(strings.TrimSpace(a)); ok1 { // "2020..2022": years too
				if tb, ok2 := timeAfter(strings.TrimSpace(b)); ok2 { // tmHi: just after the range
					tm.op, tm.tm, tm.tmHi, tm.isTime = "..", ta, tb, true
				}
			}
		}
		if tm.op != ".." {
			tm.text = strings.ToLower(p)
			tm.num, tm.isNum = parseNumText(p)
			tm.tm, tm.isTime = parseTimeText(p)
		}
		if p == "" && tm.op != "=" && tm.op != "!=" {
			continue
		}
		terms = append(terms, tm)
	}
	return terms
}

func (tm *filterTerm) match(v any, text string) bool {
	lt := strings.ToLower(text)
	num, isNum := numOf(v)
	if !isNum && v != nil {
		if _, isStr := v.(string); isStr {
			num, isNum = parseNumText(text)
		}
	}
	tv, isTime := v.(time.Time)
	cmpNum := func() (int, bool) {
		switch {
		case isNum && tm.isNum:
			return cmpF(num, tm.num), true
		case isTime && tm.isTime:
			return tv.Compare(tm.tm), true
		}
		return 0, false
	}
	switch tm.op {
	case "~":
		return strings.Contains(lt, tm.text)
	case "^":
		return strings.HasPrefix(lt, tm.text)
	case "$":
		return strings.HasSuffix(lt, tm.text)
	case "!":
		return !strings.Contains(lt, tm.text)
	case "=", "!=":
		eq := lt == tm.text
		if d, ok := cmpNum(); ok && tm.text != "" {
			eq = d == 0
		}
		return eq == (tm.op == "=")
	case "<", "<=", ">", ">=":
		d, ok := cmpNum()
		if !ok {
			d = naturalCompare(lt, tm.text)
		}
		switch tm.op {
		case "<":
			return d < 0
		case "<=":
			return d <= 0
		case ">":
			return d > 0
		}
		return d >= 0
	case "..":
		switch {
		case isNum && tm.isNum:
			return num >= tm.num && num <= tm.hi
		case isTime && tm.isTime:
			return !tv.Before(tm.tm) && tv.Before(tm.tmHi)
		}
	}
	return false
}

func cmpF(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// filtering tells whether a filter of the user's is on
func (t *Table) filtering() bool {
	if strings.TrimSpace(t.Search) != "" {
		return true
	}
	for k := range t.Columns {
		if col := &t.Columns[k]; col.Value != nil && (strings.TrimSpace(col.Filter) != "" || len(col.Out) > 0) {
			return true
		}
	}
	return false
}

// matcher is what tells whether a row passes the filters
func (t *Table) matcher() func(row int) bool {
	type cf struct {
		col   int
		terms []filterTerm
		out   map[string]bool
	}
	var fs []cf
	var searched []int
	for k := range t.Columns {
		col := &t.Columns[k]
		if col.Value == nil {
			continue
		}
		searched = append(searched, k)
		if strings.TrimSpace(col.Filter) == "" && len(col.Out) == 0 {
			continue
		}
		f := cf{col: k, terms: compileFilter(col.Filter)}
		if len(col.Out) > 0 {
			f.out = map[string]bool{}
			for _, s := range col.Out {
				f.out[s] = true
			}
		}
		fs = append(fs, f)
	}
	search := strings.ToLower(strings.TrimSpace(t.Search))
	words := strings.Fields(search)
	return func(row int) bool {
		for _, f := range fs {
			text := t.CellText(row, f.col)
			if f.out[text] {
				return false
			}
			if len(f.terms) == 0 {
				continue
			}
			v := t.cellValue(f.col, row)
			ok := false
			for k := range f.terms {
				if f.terms[k].match(v, text) {
					ok = true
					break
				}
			}
			if !ok {
				return false
			}
		}
		for _, w := range words {
			found := false
			for _, k := range searched {
				if t.Columns[k].Hidden {
					continue
				}
				if strings.Contains(strings.ToLower(t.CellText(row, k)), w) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
}

// --- Sorting ------------------------------------------------------------------------

// sortable tells whether the table orders the rows by the column itself
func (col *Column) sortable() bool { return col.Value != nil || col.Compare != nil }

// dataMode: the table sorts and filters by itself
func (t *Table) dataMode() bool {
	for k := range t.Columns {
		if t.Columns[k].sortable() {
			return true
		}
	}
	return false
}

// sortRows sorts the rows by the keys, stable
func (t *Table) sortRows(rows []int32) {
	var keys []SortKey
	for _, k := range t.Sort {
		if k.Col >= 0 && k.Col < len(t.Columns) && t.Columns[k.Col].sortable() {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 || len(rows) < 2 {
		return
	}
	// the values of the first key, asked once
	first := &t.Columns[keys[0].Col]
	var nums []float64
	var strs []string
	var vals []any
	idx := map[int32]int{}
	_ = idx
	if first.Compare == nil {
		vals = make([]any, len(rows))
		allNum, allStr := true, true
		for i, r := range rows {
			v := t.cellValue(keys[0].Col, int(r))
			vals[i] = v
			if _, ok := numOf(v); !ok {
				allNum = false
			}
			if _, ok := v.(string); !ok {
				allStr = false
			}
		}
		switch {
		case allNum:
			nums = make([]float64, len(rows))
			for i, v := range vals {
				nums[i], _ = numOf(v)
			}
		case allStr:
			strs = make([]string, len(rows))
			for i, v := range vals {
				strs[i] = v.(string)
			}
		}
	}
	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		for ki, k := range keys {
			var d int
			col := &t.Columns[k.Col]
			switch {
			case ki == 0 && nums != nil:
				d = cmpF(nums[a], nums[b])
			case ki == 0 && strs != nil:
				d = naturalCompare(strs[a], strs[b])
			case ki == 0 && vals != nil:
				d = compareValues(vals[a], vals[b])
			case col.Compare != nil:
				d = col.Compare(int(rows[a]), int(rows[b]))
			default:
				d = compareValues(t.cellValue(k.Col, int(rows[a])), t.cellValue(k.Col, int(rows[b])))
			}
			if d != 0 {
				if k.Desc {
					return -d
				}
				return d
			}
		}
		return 0
	})
	sorted := make([]int32, len(rows))
	for i, o := range order {
		sorted[i] = rows[o]
	}
	copy(rows, sorted)
}

// --- Sums ---------------------------------------------------------------------------

// sumOf is the sum of the column over the rows, as text
func (t *Table) sumOf(col int, rows []int32) (any, bool) {
	cl := &t.Columns[col]
	if cl.Sum == SumNone || cl.Value == nil {
		return nil, false
	}
	if cl.Sum == SumCount {
		return len(rows), true
	}
	var s, lo, hi float64
	n := 0
	for _, r := range rows {
		v, ok := numOf(t.cellValue(col, int(r)))
		if !ok {
			continue
		}
		if n == 0 || v < lo {
			lo = v
		}
		if n == 0 || v > hi {
			hi = v
		}
		s += v
		n++
	}
	if n == 0 {
		return nil, false
	}
	switch cl.Sum {
	case SumAverage:
		return math.Round(s/float64(n)*100) / 100, true
	case SumMin:
		return lo, true
	case SumMax:
		return hi, true
	}
	return s, true
}

func (t *Table) sumText(col int, rows []int32) string {
	v, ok := t.sumOf(col, rows)
	if !ok {
		return ""
	}
	if f := t.Columns[col].Format; f != nil {
		return f(v)
	}
	return formatValue(v)
}

func (t *Table) anySums() bool {
	for k := range t.Columns {
		if t.Columns[k].Sum != SumNone && !t.Columns[k].Hidden {
			return true
		}
	}
	return false
}

// --- Making the rows shown ----------------------------------------------------------

func (t *Table) signature(rows int, tree bool) uint64 {
	h := hasher(fnvOffset)
	h.put(uint64(rows))
	h.put(uint64(b2i(tree)))
	h.put(uint64(t.version))
	h.put(uint64(t.openVer))
	h.put(uint64(len(t.Columns)))
	for _, k := range t.Sort {
		h.put(uint64(k.Col)<<1 | uint64(b2i(k.Desc)))
	}
	h.put(0xFFFF)
	for _, g := range t.GroupBy {
		h.put(uint64(g))
	}
	h.str(t.Search)
	for k := range t.Columns {
		col := &t.Columns[k]
		h.str(col.Filter)
		h.put(uint64(len(col.Out)) | uint64(col.Sum)<<32 | uint64(b2i(col.Hidden))<<40)
		for _, o := range col.Out {
			h.str(o)
		}
	}
	h.put(uint64(b2i(t.RowHeightOf != nil)))
	h.put(uint64(t.RowHeight))
	return uint64(h)
}

// rebuild makes the rows shown, if what they depend on changed
func (t *Table) rebuild(c *Ctx, rows int, children func(row int) []int, rowH int) {
	tree := children != nil
	sig := t.signature(rows, tree) ^ uint64(rowH)<<48
	if t.model.sig == sig && sig != 0 {
		return
	}
	m := tableModel{sig: sig, n: rows}
	data := t.dataMode()
	filter := data && t.filtering()
	var match func(int) bool
	if filter {
		match = t.matcher()
	}
	switch {
	case tree:
		t.buildTree(&m, children, match)
	case !filter && len(t.Sort) == 0 && len(t.GroupBy) == 0 && len(t.details) == 0:
		m.matched = rows
		if t.anySums() {
			all := make([]int32, rows)
			for i := range all {
				all[i] = int32(i)
			}
			m.foot = t.sums(all)
		}
	default:
		var list []int32
		for r := range rows {
			if match == nil || match(r) {
				list = append(list, int32(r))
			}
		}
		if data {
			t.sortRows(list)
		}
		m.matched = len(list)
		if t.anySums() {
			m.foot = t.sums(list)
		}
		var groupBy []int
		for _, g := range t.GroupBy {
			if g >= 0 && g < len(t.Columns) && t.Columns[g].Value != nil {
				groupBy = append(groupBy, g)
			}
		}
		if len(groupBy) > 0 {
			t.buildGroups(&m, list, groupBy, 0, "")
		} else {
			m.vis = make([]dispRow, 0, len(list))
			for _, r := range list {
				m.vis = append(m.vis, dispRow{row: r})
				if t.details[int(r)] {
					m.vis = append(m.vis, dispRow{row: r, kind: rowDetail})
				}
			}
		}
	}
	if m.vis != nil && !tree {
		m.pos = make([]int32, rows)
		for i := range m.pos {
			m.pos[i] = -1
		}
		for i, d := range m.vis {
			if d.kind == rowData && int(d.row) < rows {
				m.pos[d.row] = int32(i)
			}
		}
	}
	// the heights, when they are not all one
	varied := t.RowHeightOf != nil
	for _, d := range m.vis {
		if d.kind == rowDetail {
			varied = true
			break
		}
	}
	if varied {
		n := m.count()
		m.ys = make([]int, n+1)
		for i := range n {
			d := m.at(i)
			h := rowH
			switch {
			case d.kind == rowDetail:
				h = t.detailHeight()
			case d.kind == rowData && t.RowHeightOf != nil:
				if v := t.RowHeightOf(int(d.row)); v > 0 {
					h = v
				}
			}
			m.ys[i+1] = m.ys[i] + h
		}
	}
	t.model = m
}

func (t *Table) detailHeight() int {
	if t.DetailHeight > 0 {
		return t.DetailHeight
	}
	return 120
}

func (t *Table) sums(rows []int32) map[int]string {
	out := map[int]string{}
	for k := range t.Columns {
		if s := t.sumText(k, rows); s != "" {
			out[k] = s
		}
	}
	return out
}

func (t *Table) buildGroups(m *tableModel, rows []int32, by []int, depth int, path string) {
	col := by[0]
	// the groups in the order of their first rows, then by their values
	type grp struct {
		v    any
		text string
		rows []int32
	}
	var gs []*grp
	byText := map[string]*grp{}
	for _, r := range rows {
		v := t.cellValue(col, int(r))
		s := t.CellText(int(r), col)
		g := byText[s]
		if g == nil {
			g = &grp{v: v, text: s}
			byText[s] = g
			gs = append(gs, g)
		}
		g.rows = append(g.rows, r)
	}
	desc := false
	sorted := false
	for _, k := range t.Sort {
		if k.Col == col {
			desc, sorted = k.Desc, true
		}
	}
	if sorted || true {
		slices.SortStableFunc(gs, func(a, b *grp) int {
			d := compareValues(a.v, b.v)
			if desc {
				return -d
			}
			return d
		})
	}
	for _, g := range gs {
		key := path + "\x00" + g.text
		label := g.text
		if label == "" {
			label = "—"
		}
		tg := tableGroup{key: key, col: col, label: t.Columns[col].Title + ": " + label, count: len(g.rows)}
		if t.anySums() {
			tg.sums = t.sums(g.rows)
		}
		m.groups = append(m.groups, tg)
		open := !t.closedGroups[key]
		d := dispRow{row: int32(len(m.groups) - 1), kind: rowGroup, depth: uint8(min(depth, 255))}
		if open {
			d.flags |= dOpen
		}
		m.vis = append(m.vis, d)
		if !open {
			continue
		}
		if len(by) > 1 {
			t.buildGroups(m, g.rows, by[1:], depth+1, key)
			continue
		}
		for _, r := range g.rows {
			m.vis = append(m.vis, dispRow{row: r, depth: uint8(min(depth+1, 255))})
			if t.details[int(r)] {
				m.vis = append(m.vis, dispRow{row: r, kind: rowDetail, depth: uint8(min(depth+1, 255))})
			}
		}
	}
}

func (t *Table) buildTree(m *tableModel, children func(row int) []int, match func(int) bool) {
	m.vis = []dispRow{}
	m.hasKids = map[int32]bool{}
	m.parent = map[int32]int32{}
	kidsOf := map[int][]int{}
	kids := func(r int) []int {
		if k, ok := kidsOf[r]; ok {
			return k
		}
		k := children(r)
		kidsOf[r] = k
		return k
	}
	seen := map[int]bool{} // a row twice, a loop: not again
	// with a filter, what has matching rows under it is kept, and open
	var keep map[int]bool
	if match != nil {
		keep = map[int]bool{}
		done := map[int]bool{} // a row twice, a loop: asked once
		var walk func(r int, depth int) bool
		walk = func(r int, depth int) bool {
			if done[r] {
				return keep[r]
			}
			done[r] = true
			ok := match(r)
			if depth < 64 {
				for _, k := range kids(r) {
					if k != r && walk(k, depth+1) {
						ok = true
					}
				}
			}
			if ok {
				keep[r] = true
			}
			return ok
		}
		for _, r := range kids(-1) {
			walk(r, 0)
		}
	}
	sums := t.anySums()
	if sums {
		m.agg = map[[2]int]any{}
	}
	var leaves []int32
	var emit func(parent, depth int)
	emit = func(parent, depth int) {
		list := kids(parent)
		rows := make([]int32, 0, len(list))
		for _, r := range list {
			if r < 0 || seen[r] || keep != nil && !keep[r] {
				continue
			}
			rows = append(rows, int32(r))
		}
		t.sortRows(rows)
		for _, r := range rows {
			seen[int(r)] = true
			m.n = max(m.n, int(r)+1)
			m.parent[r] = int32(parent)
			branch := false
			if t.HasChildren != nil {
				branch = t.HasChildren(int(r))
			} else {
				branch = len(kids(int(r))) > 0
			}
			d := dispRow{row: r, depth: uint8(min(depth, 255))}
			open := branch && (t.open[int(r)] || keep != nil)
			if branch {
				d.flags |= dBranch
				m.hasKids[r] = true
			}
			if open {
				d.flags |= dOpen
			}
			if match == nil || match(int(r)) {
				m.matched++
			}
			m.vis = append(m.vis, d)
			if t.details[int(r)] {
				m.vis = append(m.vis, dispRow{row: r, kind: rowDetail, depth: d.depth})
			}
			if open && depth < 255 {
				emit(int(r), depth+1)
			} else if !branch {
				leaves = append(leaves, r)
			}
		}
	}
	emit(-1, 0)
	if sums {
		// a branch whose Value is nil shows the sum of the rows under it
		path := map[int]bool{} // the rows above: a loop is not followed
		var under func(r int, depth int) []int32
		under = func(r int, depth int) []int32 {
			ks := kids(r)
			if len(ks) == 0 || depth > 64 {
				return []int32{int32(r)}
			}
			var all []int32
			path[r] = true
			for _, k := range ks {
				if !path[k] && (keep == nil || keep[k]) {
					all = append(all, under(k, depth+1)...)
				}
			}
			delete(path, r)
			for col := range t.Columns {
				cl := &t.Columns[col]
				if cl.Sum == SumNone || cl.Value == nil || cl.Value(r) != nil {
					continue
				}
				if v, ok := t.sumOf(col, all); ok {
					m.agg[[2]int{r, col}] = v
				}
			}
			return all
		}
		var roots []int32
		for _, r := range kids(-1) {
			if keep == nil || keep[r] {
				roots = append(roots, under(r, 0)...)
			}
		}
		m.foot = t.sums(roots)
	}
	_ = leaves
	m.pos = make([]int32, m.n) // the cursor and the selection follow their rows
	for i := range m.pos {
		m.pos[i] = -1
	}
	for i, d := range m.vis {
		if d.kind == rowData {
			m.pos[d.row] = int32(i)
		}
	}
}

// --- The layout the user made, kept ----------------------------------------------------

type savedColumn struct {
	ID     string
	Width  int      `json:",omitempty"`
	Hidden bool     `json:",omitempty"`
	Pin    Pin      `json:",omitempty"`
	Filter string   `json:",omitempty"`
	Out    []string `json:",omitempty"`
}

type savedLayout struct {
	Columns []savedColumn // in the order shown
	Sort    []struct {
		ID   string
		Desc bool `json:",omitempty"`
	} `json:",omitempty"`
	GroupBy []string `json:",omitempty"`
}

func (col *Column) id() string {
	if col.ID != "" {
		return col.ID
	}
	return col.Title
}

// Layout is what the user made of the columns: their order, widths, pins,
// which are hidden, the sort, the grouping, the filters; for SetLayout in
// the next run of the program
func (t *Table) Layout() string {
	t.fixOrder()
	var s savedLayout
	for _, k := range t.order {
		col := &t.Columns[k]
		s.Columns = append(s.Columns, savedColumn{ID: col.id(), Width: col.Width, Hidden: col.Hidden, Pin: col.Pin, Filter: col.Filter, Out: col.Out})
	}
	for _, k := range t.Sort {
		if k.Col >= 0 && k.Col < len(t.Columns) {
			s.Sort = append(s.Sort, struct {
				ID   string
				Desc bool `json:",omitempty"`
			}{t.Columns[k.Col].id(), k.Desc})
		}
	}
	for _, g := range t.GroupBy {
		if g >= 0 && g < len(t.Columns) {
			s.GroupBy = append(s.GroupBy, t.Columns[g].id())
		}
	}
	b, _ := json.Marshal(s)
	return string(b)
}

// SetLayout brings back what Layout gave; columns it does not know keep
// theirs
func (t *Table) SetLayout(layout string) error {
	var s savedLayout
	if err := json.Unmarshal([]byte(layout), &s); err != nil {
		return err
	}
	byID := map[string]int{}
	for k := range t.Columns {
		byID[t.Columns[k].id()] = k
	}
	var order []int
	used := map[int]bool{}
	for _, sc := range s.Columns {
		k, ok := byID[sc.ID]
		if !ok || used[k] {
			continue
		}
		used[k] = true
		order = append(order, k)
		col := &t.Columns[k]
		if sc.Width > 0 {
			col.Width = sc.Width
		}
		col.Hidden = sc.Hidden && !col.NoHide
		col.Pin, col.Filter, col.Out = sc.Pin, sc.Filter, sc.Out
	}
	for k := range t.Columns {
		if !used[k] {
			order = append(order, k)
		}
	}
	t.order = order
	t.Sort = t.Sort[:0]
	for _, k := range s.Sort {
		if col, ok := byID[k.ID]; ok {
			t.Sort = append(t.Sort, SortKey{col, k.Desc})
		}
	}
	t.GroupBy = t.GroupBy[:0]
	for _, id := range s.GroupBy {
		if col, ok := byID[id]; ok {
			t.GroupBy = append(t.GroupBy, col)
		}
	}
	t.syncSortOut()
	t.Refresh()
	return nil
}

// fixOrder makes the order of the columns whole
func (t *Table) fixOrder() {
	ok := len(t.order) == len(t.Columns)
	if ok {
		seen := make([]bool, len(t.Columns))
		for _, k := range t.order {
			if k < 0 || k >= len(t.Columns) || seen[k] {
				ok = false
				break
			}
			seen[k] = true
		}
	}
	if !ok {
		t.order = make([]int, len(t.Columns))
		for i := range t.order {
			t.order[i] = i
		}
	}
}

// --- Export --------------------------------------------------------------------------

// Export is the rows shown, in the columns shown, as text: a line of the
// titles, then a line a row, the cells between sep (',' makes CSV, '\t'
// what spreadsheets paste)
func (t *Table) Export(sep rune) string {
	t.fixOrder()
	var cols []int
	for _, k := range t.order {
		if !t.Columns[k].Hidden {
			cols = append(cols, k)
		}
	}
	var b strings.Builder
	line := func(cells []string) {
		for i, s := range cells {
			if i > 0 {
				b.WriteRune(sep)
			}
			b.WriteString(quoteCell(s, sep))
		}
		b.WriteString("\n")
	}
	titles := make([]string, len(cols))
	for i, k := range cols {
		titles[i] = t.Columns[k].Title
	}
	line(titles)
	m := &t.model
	for i := range m.count() {
		d := m.at(i)
		if d.kind != rowData {
			continue
		}
		cells := make([]string, len(cols))
		for j, k := range cols {
			cells[j] = t.CellText(int(d.row), k)
		}
		line(cells)
	}
	return b.String()
}

func quoteCell(s string, sep rune) string {
	if !strings.ContainsAny(s, "\"\n\r") && !strings.ContainsRune(s, sep) {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// parseTSV is text pasted from a spreadsheet: rows of cells
func parseTSV(s string) [][]string {
	s = strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	var rows [][]string
	var row []string
	for {
		var cell string
		if strings.HasPrefix(s, `"`) { // quoted as copyText and spreadsheets do: tabs, lines and "" in it
			var b strings.Builder
			i := 1
			for i < len(s) {
				if s[i] == '"' {
					if i+1 < len(s) && s[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					break
				}
				b.WriteByte(s[i])
				i++
			}
			cell, s = b.String(), s[min(i+1, len(s)):]
			if k := strings.IndexAny(s, "\t\n"); k > 0 { // text after the quotes
				cell, s = cell+s[:k], s[k:]
			} else if k < 0 {
				cell, s = cell+s, ""
			}
		} else if k := strings.IndexAny(s, "\t\n"); k >= 0 {
			cell, s = s[:k], s[k:]
		} else {
			cell, s = s, ""
		}
		row = append(row, cell)
		if s == "" || s[0] == '\n' {
			rows = append(rows, row)
			row = nil
			if s == "" {
				return rows
			}
		}
		s = s[1:]
	}
}
