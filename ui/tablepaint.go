package ui

import (
	"image"
	"math"
	"sort"
	"strconv"
)

// The layout of a table's parts and their pictures

// colLay is a column as it is shown: in a part (0 pinned left, 1 the part
// that scrolls, 2 pinned right), at x of the part
type colLay struct {
	col   int
	x, w  int
	sec   uint8
	align Align
}

type bandLay struct {
	sec   uint8
	x, w  int
	title string
}

// tableView is what a table recorded for its layout and painting
type tableView struct {
	h        tableHeights
	cols     []colLay
	colOf    map[int]int // a column's place in cols
	secW     [3]int
	lead     int // the width of the check boxes and the details' arrows
	checks   bool
	details  bool
	treeCol  int // the column of the tree (or of the groups' depth), -1
	indented bool
	tree     bool
	bands    []bandLay
	chips    []chip
	foot     map[int]string
	checkAll int // the box above the checks: 0 none, 1 some, 2 all
	rows     int
	ys       []int
	offX     float64
	offY     float64
	rowH     int // of the tests: the height of a row
	cursor   int
	focusCol int
	cellSel  image.Rectangle // of a spreadsheet: display rows (x) by columns (y)
	resizing bool
	moving   int // the column moved by its title, its place moveTo
	moveTo   int
	dropAt   int
	dropInto bool
	lines    GridLines
	empty    string
	grow     bool
	cellsOn  bool
}

type chip struct {
	col   int
	title string
	r     image.Rectangle
	cross image.Rectangle
}

// headView is what the title of a column shows
type headView struct {
	align    Align
	sort     int // its place among the keys, 0 none
	desc     bool
	many     bool
	filtered bool
	funnel   bool
	pressed  bool
}

// rowView is what a row shows besides its cells
type rowView struct {
	row       int // of the program
	kind      uint8
	depth     int
	open      bool
	branch    bool
	stripe    bool
	checked   int // 0 off, 1 some under it, 2 on
	hasDetail bool
	detailOn  bool
	label     string
	count     int
	style     CellStyle
	arrow     image.Rectangle
	check     image.Rectangle
	detail    image.Rectangle
}

const tableIndent = 16

// tableLayout puts the columns
func (c *Ctx) tableLayout(t *Table, st *tableState, hs tableHeights, p *node) *tableView {
	m := &t.model
	v := &st.views[st.turn]
	cols, colOf, bands, chips := v.cols[:0], v.colOf, v.bands[:0], v.chips[:0]
	if colOf == nil {
		colOf = map[int]int{}
	}
	clear(colOf)
	*v = tableView{h: hs, rows: m.count(), ys: m.ys, rowH: hs.row, lines: t.Lines, empty: t.Empty, treeCol: -1,
		checks: t.Checks, details: t.Detail != nil, moving: -1, dropAt: -1, cellsOn: t.Cells,
		cols: cols, colOf: colOf, bands: bands, chips: chips}
	v.offX, v.offY = st.offX, st.offY
	if t.Checks {
		v.lead += checkColW
	}
	if t.Detail != nil {
		v.lead += detailColW
	}
	var parts [3][]int
	for _, k := range t.order {
		col := &t.Columns[k]
		if col.Hidden {
			continue
		}
		sec := 1
		switch col.Pin {
		case PinLeft:
			sec = 0
		case PinRight:
			sec = 2
		}
		parts[sec] = append(parts[sec], k)
	}
	bodyW := 400
	if p != nil {
		bodyW = p.r.Dx() - 2 - v.lead
		bodyH := p.r.Dy() - 2 - hs.head - hs.band - hs.filter - hs.panel - hs.foot
		if v.totalH() > bodyH {
			bodyW -= c.theme.ScrollBarSize
		}
	}
	total, grow := 0, 0.0
	for _, part := range parts {
		for _, k := range part {
			total += t.Columns[k].width()
			grow += t.Columns[k].Grow
		}
	}
	free := float64(bodyW - total)
	v.grow = grow > 0
	acc := 0.0
	for sec, part := range parts {
		x := 0
		for _, k := range part {
			col := &t.Columns[k]
			w := col.width()
			if grow > 0 && free > 0 && col.Grow > 0 {
				acc += free * col.Grow / grow
				add := int(math.Round(acc))
				acc -= float64(add)
				w += add
				if col.MaxWidth > 0 {
					w = min(w, col.MaxWidth)
				}
			}
			v.colOf[k] = len(v.cols)
			v.cols = append(v.cols, colLay{col: k, x: x, w: w, sec: uint8(sec), align: col.Align})
			if col.Band != "" {
				if b := len(v.bands) - 1; b >= 0 && v.bands[b].title == col.Band && v.bands[b].sec == uint8(sec) && v.bands[b].x+v.bands[b].w == x {
					v.bands[b].w += w
				} else {
					v.bands = append(v.bands, bandLay{uint8(sec), x, w, col.Band})
				}
			}
			x += w
		}
		v.secW[sec] = x
	}
	if len(v.cols) > 0 && (t.kids != nil || len(m.groups) > 0) {
		v.treeCol, v.indented, v.tree = v.cols[0].col, true, t.kids != nil
	}
	if !t.NoFooter {
		v.foot = m.foot
	}
	if t.GroupPanel {
		for _, k := range t.GroupBy {
			if k >= 0 && k < len(t.Columns) {
				v.chips = append(v.chips, chip{col: k, title: t.Columns[k].Title})
			}
		}
	}
	if t.Checks {
		switch on := len(t.checked); {
		case on == 0:
		case on >= m.matched && m.matched > 0:
			v.checkAll = 2
		default:
			v.checkAll = 1
		}
	}
	return v
}

func (v *tableView) rowY(i int) int {
	if v.ys == nil {
		return i * v.h.row
	}
	return v.ys[max(0, min(i, len(v.ys)-1))]
}

func (v *tableView) totalH() int { return v.rowY(v.rows) }

// visibleRows are the display rows [first, end) seen in a body of height h
func (v *tableView) visibleRows(h int) (int, int) {
	top := int(v.offY)
	if v.ys == nil {
		rh := max(v.h.row, 1)
		return min(top/rh, v.rows), min(v.rows, (top+h)/rh+1)
	}
	first := max(sort.Search(v.rows, func(i int) bool { return v.ys[i+1] > top }), 0)
	end := sort.Search(v.rows, func(i int) bool { return v.ys[i] >= top+h })
	return first, max(first, end)
}

func (v *tableView) widthOf(col int) int {
	if k, ok := v.colOf[col]; ok {
		return v.cols[k].w
	}
	return 0
}

// tableGeom is the parts of a table in its box r
type tableGeom struct {
	panel, band, head, filter, body, foot, vbar, hbar image.Rectangle
	lead, left, center, right                         image.Rectangle // the parts across
	contentW, contentH                                int
}

func (c *Ctx) tableGeomFor(p *node, v *tableView) tableGeom {
	if p == nil {
		return tableGeom{body: image.Rect(0, 0, 400, 200), center: image.Rect(0, 0, 400, 200)}
	}
	return c.tableGeom(p.r, v)
}

func (c *Ctx) tableGeom(r image.Rectangle, v *tableView) tableGeom {
	in := r.Inset(1)
	g := tableGeom{contentW: v.secW[1], contentH: v.totalH()}
	y := in.Min.Y
	take := func(h int) image.Rectangle {
		rr := image.Rect(in.Min.X, y, in.Max.X, y+h)
		y += h
		return rr
	}
	g.panel = take(v.h.panel)
	g.band = take(v.h.band)
	g.head = take(v.h.head)
	g.filter = take(v.h.filter)
	bottom := in.Max.Y - v.h.foot
	bar := c.theme.ScrollBarSize
	fixed := v.lead + v.secW[0] + v.secW[2]
	needV := g.contentH > bottom-y
	needH := g.contentW > in.Dx()-fixed-bar*b2i(needV)
	needV = needV || needH && g.contentH > bottom-y-bar
	right := in.Max.X
	if needV {
		g.vbar = image.Rect(in.Max.X-bar, y, in.Max.X, bottom)
		right -= bar
	}
	if needH {
		bottom -= bar
		g.hbar = image.Rect(in.Min.X+fixed, bottom, right, bottom+bar)
		if needV {
			g.vbar.Max.Y = bottom
		}
	}
	g.body = image.Rect(in.Min.X, y, right, bottom)
	g.foot = image.Rect(in.Min.X, in.Max.Y-v.h.foot, right, in.Max.Y)
	if needH {
		g.foot = g.foot.Add(image.Pt(0, 0))
	}
	g.head.Max.X, g.band.Max.X, g.filter.Max.X = right, right, right
	x := in.Min.X
	g.lead = image.Rect(x, 0, x+v.lead, 0)
	g.left = image.Rect(g.lead.Max.X, 0, g.lead.Max.X+v.secW[0], 0)
	g.right = image.Rect(max(right-v.secW[2], g.left.Max.X), 0, right, 0)
	g.center = image.Rect(g.left.Max.X, 0, max(g.left.Max.X, g.right.Min.X), 0)
	for _, s := range []*image.Rectangle{&g.lead, &g.left, &g.center, &g.right} {
		s.Min.Y, s.Max.Y = g.head.Min.Y, g.body.Max.Y
	}
	if len(v.chips) > 0 {
		x := g.panel.Min.X + 8
		for k := range v.chips {
			ch := &v.chips[k]
			w := c.textW(ch.title) + 34
			ch.r = image.Rect(x, g.panel.Min.Y+5, x+w, g.panel.Max.Y-5)
			ch.cross = image.Rect(ch.r.Max.X-20, ch.r.Min.Y+2, ch.r.Max.X-4, ch.r.Max.Y-2)
			x += w + 6
		}
	}
	return g
}

func (g *tableGeom) sec(s uint8) image.Rectangle {
	switch s {
	case 0:
		return g.left
	case 2:
		return g.right
	}
	return g.center
}

// colX is the left of a column on the window
func (v *tableView) colX(g tableGeom, cl colLay) int {
	switch cl.sec {
	case 0:
		return g.left.Min.X + cl.x
	case 2:
		return g.right.Min.X + cl.x
	}
	return g.center.Min.X + cl.x - int(v.offX)
}

// colW is the width a column is drawn: the last that scrolls takes the rest
func (v *tableView) colW(g tableGeom, k int) int {
	cl := v.cols[k]
	if cl.sec == 1 && !v.grow && (k+1 == len(v.cols) || v.cols[k+1].sec != 1) {
		if rest := g.center.Max.X - (v.colX(g, cl) + cl.w); rest > 0 {
			return cl.w + rest
		}
	}
	return cl.w
}

func (v *tableView) colSeen(cl colLay, g tableGeom) bool {
	if cl.sec != 1 {
		return true
	}
	x := v.colX(g, cl)
	return x < g.center.Max.X && x+cl.w > g.center.Min.X || x+cl.w >= g.center.Max.X && x < g.center.Max.X
}

// colEdge is the column whose right edge is near x (in the titles), -1
func (v *tableView) colEdge(g tableGeom, x int) int {
	for k := len(v.cols) - 1; k >= 0; k-- {
		cl := v.cols[k]
		ex := v.colX(g, cl) + cl.w
		if s := g.sec(cl.sec); ex < s.Min.X-1 || ex > s.Max.X+1 {
			continue
		}
		if x >= ex-4 && x <= ex+4 {
			return cl.col
		}
	}
	return -1
}

// colAtX is the column under x, -1
func (v *tableView) colAtX(g tableGeom, x int) int {
	for k := len(v.cols) - 1; k >= 0; k-- {
		cl := v.cols[k]
		x0 := v.colX(g, cl)
		if s := g.sec(cl.sec); x >= x0 && x < x0+v.colW(g, k) && x >= s.Min.X && x < s.Max.X {
			return cl.col
		}
	}
	return -1
}

// headRect is the box of a column's title
func (v *tableView) headRect(g tableGeom, k int) image.Rectangle {
	x := v.colX(g, v.cols[k])
	return image.Rect(x, g.head.Min.Y, x+v.colW(g, k), g.head.Max.Y)
}

// funnel is where the title of the column has the button of its filter
func (v *tableView) funnel(g tableGeom, col int) image.Rectangle {
	k, ok := v.colOf[col]
	if !ok {
		return image.Rectangle{}
	}
	r := v.headRect(g, k)
	s := 16
	return image.Rect(r.Max.X-s-4, r.Min.Y+(r.Dy()-s)/2, r.Max.X-4, r.Min.Y+(r.Dy()-s)/2+s)
}

// moveTarget is the place among cols where the column dragged by its title goes
func (v *tableView) moveTarget(g tableGeom, col, x int) int {
	k, ok := v.colOf[col]
	if !ok {
		return -1
	}
	sec := v.cols[k].sec
	last := -1
	for j, cl := range v.cols {
		if cl.sec != sec {
			continue
		}
		last = j
		if x < v.colX(g, cl)+cl.w/2 {
			return j
		}
	}
	return last + 1
}

// dropTarget is the display row rows dragged to y go before (or into)
func (v *tableView) dropTarget(g tableGeom, m *tableModel, y int, tree bool) (int, bool) {
	ry := y - g.body.Min.Y + int(v.offY)
	if ry < 0 {
		return 0, false
	}
	var i int
	if v.ys == nil {
		i = ry / max(v.h.row, 1)
	} else {
		i = sort.Search(v.rows, func(k int) bool { return v.ys[k+1] > ry })
	}
	if i >= v.rows {
		return v.rows, false
	}
	top, bot := v.rowY(i), v.rowY(i+1)
	h := max(bot-top, 1)
	f := float64(ry-top) / float64(h)
	if tree && f > 0.3 && f < 0.7 {
		return i, true
	}
	if f >= 0.5 {
		return i + 1, false
	}
	return i, false
}

// autoSize gives a column the width of what it shows
func (c *Ctx) autoSize(t *Table, col int, v *tableView) {
	cl := &t.Columns[col]
	f := fontSpec{Bold, c.theme.FontSize}
	w := int(c.measure(cl.Title, f)) + 32
	extra := 12
	if col == v.treeCol {
		extra += treeArrowW
	}
	// what the cells shown recorded
	if tn := c.shown; tn != nil {
		for i := range tn.nodes {
			n := &tn.nodes[i]
			if n.kind == kTableCell && n.ival == col && !n.sub && n.parent >= 0 {
				d := 0
				if rv, ok := tn.nodes[n.parent].ext.(*rowView); ok && col == v.treeCol {
					d = rv.depth * tableIndent
				}
				w = max(w, n.nw+extra+d)
			}
		}
	}
	if cl.Value != nil {
		m := &t.model
		for i := range min(m.count(), 3000) {
			if d := m.at(i); d.kind == rowData {
				dw := 0
				if col == v.treeCol {
					dw = int(d.depth) * tableIndent
				}
				w = max(w, c.textW(t.CellText(int(d.row), col))+extra+dw)
			}
		}
	}
	if cl.MaxWidth > 0 {
		w = min(w, cl.MaxWidth)
	}
	cl.Width, cl.Grow = max(w, cl.minWidth()), 0
}

// placeTable puts the visible rows and their cells by the columns, the
// titles and the fields of the filters
func (c *Ctx) placeTable(t *tree, n *node) {
	v, ok := n.ext.(*tableView)
	if !ok {
		return
	}
	g := c.tableGeom(n.r, v)
	n.inner = image.Rect(n.r.Min.X+1, g.head.Min.Y, g.body.Max.X, g.body.Max.Y)
	pad := 6
	cellBox := func(cell *node, x0, x1, y0, y1 int, sec uint8, indent int) {
		cell.r = image.Rect(x0, y0, x1, y1)
		s := g.sec(sec)
		cell.inner = image.Rect(max(x0, s.Min.X), y0, min(x1, s.Max.X), y1)
		if cell.inner.Empty() {
			cell.inner = image.Rect(x0, y0, x0, y0).Add(image.Pt(-1<<20, 0)) // nothing of it seen
			cell.inner.Max.X++
		}
		in := cell.r
		in.Min.X += pad + indent
		in.Max.X -= pad
		if cell.first >= 0 && cell.first == cell.last { // a field alone is as wide as its cell
			m := &t.nodes[cell.first]
			switch m.kind {
			case kTextBox, kCombo, kSlider, kProgress:
				if m.weight < 0 && m.fixW == 0 {
					m.weight = 1
					if cell.sub || m.kind == kTextBox || m.kind == kCombo { // an editor, a filter: the whole cell
						in = cell.r.Inset(2)
						in.Min.X += indent
					}
					c.placeStack(t, cell, in, false, 0)
					return
				}
			}
		}
		w := cell.nw
		if k, ok := v.colOf[cell.ival]; ok {
			switch v.cols[k].align {
			case AlignEnd:
				in.Min.X = max(in.Min.X, in.Max.X-w)
			case AlignCenter:
				in.Min.X = max(in.Min.X, in.Min.X+(in.Dx()-w)/2)
			}
		}
		c.placeStack(t, cell, in, false, 0)
	}
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		switch m.kind {
		case kTableHead:
			k, ok := v.colOf[m.ival]
			if !ok {
				continue
			}
			x := v.colX(g, v.cols[k])
			m.r = image.Rect(x, g.head.Min.Y, x+v.colW(g, k), g.head.Max.Y)
			s := g.sec(v.cols[k].sec)
			m.inner = image.Rect(max(m.r.Min.X, s.Min.X), m.r.Min.Y, min(m.r.Max.X, s.Max.X), m.r.Max.Y)
			if m.inner.Empty() {
				m.r = image.Rectangle{}
			}
		case kTableCell: // of the filters
			k, ok := v.colOf[m.ival]
			if !ok {
				continue
			}
			x := v.colX(g, v.cols[k])
			cellBox(m, x, x+v.colW(g, k), g.filter.Min.Y, g.filter.Max.Y, v.cols[k].sec, 0)
			m.r = m.r.Inset(0)
		case kTableRow:
			di := m.ival
			y := g.body.Min.Y + v.rowY(di) - int(v.offY)
			h := v.rowY(di+1) - v.rowY(di)
			m.r = image.Rect(g.body.Min.X, y, g.body.Max.X, y+h)
			rv, _ := m.ext.(*rowView)
			ind := 0
			if rv != nil {
				x := g.lead.Min.X
				rh := min(h, v.h.row)
				if v.checks && rv.kind == rowData {
					rv.check = image.Rect(x+5, y+(rh-checkSize)/2, x+5+checkSize, y+(rh-checkSize)/2+checkSize)
					x += checkColW
				}
				if v.details && rv.kind == rowData && rv.hasDetail {
					rv.detail = image.Rect(x+2, y+(rh-16)/2, x+18, y+(rh-16)/2+16)
				}
				if v.indented {
					ind = rv.depth * tableIndent
					if k, ok := v.colOf[v.treeCol]; ok && (rv.branch || rv.kind == rowGroup) {
						ax := v.colX(g, v.cols[k]) + 4 + ind
						rv.arrow = image.Rect(ax, y+(rh-treeArrowW)/2, ax+treeArrowW, y+(rh-treeArrowW)/2+treeArrowW)
					}
					if v.tree {
						ind += treeArrowW
					}
				}
			}
			for cc := m.first; cc >= 0; cc = t.nodes[cc].next {
				cell := &t.nodes[cc]
				if cell.ival < 0 { // the detail, across
					cell.r = image.Rect(g.body.Min.X+v.lead, y, g.body.Max.X, y+h)
					cell.inner = cell.r
					c.placeStack(t, cell, cell.r.Inset(cell.padding()), true, 0)
					continue
				}
				k, ok := v.colOf[cell.ival]
				if !ok {
					continue
				}
				x := v.colX(g, v.cols[k])
				d := 0
				if cell.ival == v.treeCol {
					d = ind
				}
				cellBox(cell, x, x+v.colW(g, k), y, y+h, v.cols[k].sec, d)
			}
		}
	}
}

// paintTable draws the box, the bars above the rows, under them
func (c *Ctx) paintTable(p *painter, n *node) {
	v, ok := n.ext.(*tableView)
	if !ok {
		return
	}
	th := &c.theme
	r := n.r
	g := c.tableGeom(r, v)
	p.fill(r, th.Radius, th.Field)
	headBG := th.Control
	old := p.clip
	if g.panel.Dy() > 0 {
		p.clip = old.Intersect(g.panel)
		p.fill(g.panel, 0, mixed(th.Control, th.Background, 0.5))
		if len(v.chips) == 0 {
			p.text(float64(g.panel.Min.X+10), center(g.panel, c.lineH()), texts.GroupHere, th.DimText)
		}
		for _, ch := range v.chips {
			p.fill(ch.r, float64(ch.r.Dy())/2, th.Field)
			p.stroke(ch.r, float64(ch.r.Dy())/2, 1, th.Border)
			p.text(float64(ch.r.Min.X+10), center(ch.r, c.lineH()), ch.title, th.Text)
			drawIcon(p, IconClose, ch.cross.Inset(2), th.DimText)
		}
		p.fill(image.Rect(g.panel.Min.X, g.panel.Max.Y-1, g.panel.Max.X, g.panel.Max.Y), 0, th.Border)
	}
	if g.band.Dy() > 0 {
		p.clip = old.Intersect(g.band)
		p.fill(g.band, 0, headBG)
		f := fontSpec{Bold, th.FontSize}
		for _, b := range v.bands {
			s := g.sec(b.sec)
			x := s.Min.X + b.x
			if b.sec == 1 {
				x -= int(v.offX)
			}
			br := image.Rect(x, g.band.Min.Y, x+b.w, g.band.Max.Y)
			p.clip = old.Intersect(g.band).Intersect(image.Rect(s.Min.X, br.Min.Y, s.Max.X, br.Max.Y)).Intersect(br)
			tw := c.measure(b.title, f)
			p.textF(math.Max(float64(br.Min.X+6), float64(br.Min.X)+(float64(br.Dx())-tw)/2), center(br, c.lineH()), b.title, th.Text, f)
			p.fill(image.Rect(br.Max.X-1, br.Min.Y+3, br.Max.X, br.Max.Y), 0, th.Border)
			p.fill(image.Rect(br.Min.X, br.Max.Y-1, br.Max.X, br.Max.Y), 0, th.Border)
		}
	}
	p.clip = old
	p.fill(g.head, 0, headBG)
	if g.filter.Dy() > 0 {
		p.fill(g.filter, 0, mixed(th.Control, th.Field, 0.5))
		p.fill(image.Rect(g.filter.Min.X, g.filter.Max.Y-1, g.filter.Max.X, g.filter.Max.Y), 0, th.Border)
	}
	if v.checks {
		b := image.Rect(g.lead.Min.X+5, g.head.Min.Y+(g.head.Dy()-checkSize)/2, g.lead.Min.X+5+checkSize, g.head.Min.Y+(g.head.Dy()+checkSize)/2)
		c.paintCheckBox(p, b, v.checkAll)
	}
	if v.rows == 0 && v.empty != "" {
		p.clip = old.Intersect(g.body)
		w := c.measure(v.empty, c.defaultFont())
		p.text(float64(g.body.Min.X)+(float64(g.body.Dx())-w)/2, float64(g.body.Min.Y+16), v.empty, th.DimText)
	}
	p.clip = old
}

// paintCheckBox draws a check box: 0 off, 1 some, 2 on
func (c *Ctx) paintCheckBox(p *painter, b image.Rectangle, state int) {
	th := &c.theme
	switch state {
	case 2:
		p.fill(b, 3, th.Accent)
		x, y := float64(b.Min.X), float64(b.Min.Y)
		p.line(x+4, y+8.5, x+7, y+11.5, 2, th.AccentText)
		p.line(x+7, y+11.5, x+12.5, y+5, 2, th.AccentText)
	case 1:
		p.fill(b, 3, th.Accent)
		cy := float64(b.Min.Y) + float64(b.Dy())/2
		p.line(float64(b.Min.X)+4, cy, float64(b.Max.X)-4, cy, 2, th.AccentText)
	default:
		p.fill(b, 3, th.Field)
		p.stroke(b, 3, 1, th.Border)
	}
}

// paintTableHead draws the title of a column
func (c *Ctx) paintTableHead(p *painter, n *node, hot bool) {
	hv, _ := n.ext.(*headView)
	if hv == nil {
		return
	}
	th := &c.theme
	r := n.r
	bg := th.Control
	switch {
	case hv.pressed:
		bg = th.ControlPressed
	case hot:
		bg = th.ControlHover
	}
	p.fill(r, 0, bg)
	arrow := 0
	if hv.sort > 0 {
		arrow = 14
		if hv.many {
			arrow = 24
		}
	}
	room := 0
	if hv.funnel && (hot || hv.filtered) {
		room = 18
	}
	in := r
	in.Min.X += 6
	in.Max.X -= 6 + arrow + room
	f := fontSpec{Bold, th.FontSize}
	s := c.elide(n.text, in.Dx(), f)
	tw := c.measure(s, f)
	tx := float64(in.Min.X)
	switch hv.align {
	case AlignEnd:
		tx = math.Max(tx, float64(in.Max.X)-tw)
	case AlignCenter:
		tx = math.Max(tx, float64(in.Min.X)+(float64(in.Dx())-tw)/2)
	}
	p.textF(tx, center(r, c.lineH()), s, th.Text, f)
	if hv.sort > 0 {
		ax, ay := float64(r.Max.X-6-room-arrow+7), float64(r.Min.Y+r.Dy()/2)
		if hv.desc {
			p.line(ax-4, ay-2, ax, ay+2, 1.5, th.DimText)
			p.line(ax, ay+2, ax+4, ay-2, 1.5, th.DimText)
		} else {
			p.line(ax-4, ay+2, ax, ay-2, 1.5, th.DimText)
			p.line(ax, ay-2, ax+4, ay+2, 1.5, th.DimText)
		}
		if hv.many {
			ns := strconv.Itoa(hv.sort)
			sf := fontSpec{0, th.FontSize * 0.75}
			p.textF(ax+6, center(r, c.lineHf(sf)), ns, th.DimText, sf)
		}
	}
	if room > 0 {
		fr := image.Rect(r.Max.X-20, r.Min.Y+(r.Dy()-16)/2, r.Max.X-4, r.Min.Y+(r.Dy()-16)/2+16)
		col := th.DimText
		if hv.filtered {
			col = th.Accent
		}
		x, y := float64(fr.Min.X), float64(fr.Min.Y)
		p.add(item{op: opPath, r: rectF{x + 2, y + 3, x + 14, y + 14}, col: col, x: &itemMore{path: funnelPath(x, y)}})
	}
	p.fill(image.Rect(r.Max.X-1, r.Min.Y+4, r.Max.X, r.Max.Y-4), 0, th.Border)
}

func funnelPath(x, y float64) *Path {
	var t Path
	t.MoveTo(x+2, y+3)
	t.LineTo(x+14, y+3)
	t.LineTo(x+9.5, y+8.5)
	t.LineTo(x+9.5, y+13)
	t.LineTo(x+6.5, y+14)
	t.LineTo(x+6.5, y+8.5)
	t.Close()
	return &t
}

// paintTableRow draws a row under its cells
func (c *Ctx) paintTableRow(p *painter, n *node, hot, focused bool, v *tableView) {
	th := &c.theme
	r := n.r
	rv, _ := n.ext.(*rowView)
	if rv == nil {
		rv = &rowView{}
	}
	switch {
	case rv.kind == rowGroup:
		p.fill(r, 0, mixed(th.Text, th.Field, 0.05))
	case rv.style.Fill.A != 0:
		p.fill(r, 0, rv.style.Fill)
	case rv.stripe:
		p.fill(r, 0, mixed(th.Text, th.Field, 0.035))
	}
	if rv.kind == rowDetail {
		p.fill(r, 0, mixed(th.Text, th.Field, 0.02))
	}
	if n.on {
		col := th.Selection
		if !focused { // the table has no focus: dimmer
			col.A = col.A * 2 / 3
		}
		p.fill(r, 0, col)
	} else if hot && rv.kind != rowDetail {
		p.fill(r, 0, th.ControlHover)
	}
	if v != nil && (v.lines == LinesRows || v.lines == LinesBoth || rv.kind == rowGroup) {
		p.fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), 0, mixed(th.Border, th.Field, 0.6))
	}
	if n.sub && focused && c.focusRing && v != nil && !v.cellsOn { // the cursor, for the keyboard
		p.stroke(r, 0, 1, th.Accent)
	}
	if rv.arrow.Dx() > 0 {
		ax, cy := float64(rv.arrow.Min.X)+float64(treeArrowW)/2-1, float64(rv.arrow.Min.Y)+float64(rv.arrow.Dy())/2
		if rv.open {
			p.line(ax-4, cy-2, ax, cy+2, 1.5, th.DimText)
			p.line(ax, cy+2, ax+4, cy-2, 1.5, th.DimText)
		} else {
			p.line(ax-2, cy-4, ax+2, cy, 1.5, th.DimText)
			p.line(ax+2, cy, ax-2, cy+4, 1.5, th.DimText)
		}
	}
	if rv.kind == rowGroup {
		f := fontSpec{Bold, th.FontSize}
		x := float64(rv.arrow.Max.X + 4)
		if rv.arrow.Dx() == 0 {
			x = float64(r.Min.X + 8)
		}
		p.textF(x, center(r, c.lineH()), rv.label, th.Text, f)
		x += c.measure(rv.label, f) + 6
		p.text(x, center(r, c.lineH()), "("+strconv.Itoa(rv.count)+")", th.DimText)
	}
	if rv.check.Dx() > 0 {
		c.paintCheckBox(p, rv.check, rv.checked)
	}
	if rv.detail.Dx() > 0 {
		ax, cy := float64(rv.detail.Min.X)+8, float64(rv.detail.Min.Y)+8
		if rv.detailOn {
			p.line(ax-4, cy-2, ax, cy+2, 1.5, th.DimText)
			p.line(ax, cy+2, ax+4, cy-2, 1.5, th.DimText)
		} else {
			p.line(ax-2, cy-4, ax+2, cy, 1.5, th.DimText)
			p.line(ax+2, cy, ax-2, cy+4, 1.5, th.DimText)
		}
	}
}

// paintTableCell draws what a cell has under its content
func (c *Ctx) paintTableCell(p *painter, n *node, v *tableView) {
	th := &c.theme
	r := n.r
	if st, ok := n.ext.(*CellStyle); ok && st != nil {
		if st.Fill.A != 0 {
			p.fill(r, 0, st.Fill)
		}
		if st.Bar > 0 {
			col := st.BarColor
			if col.A == 0 {
				col = th.Accent
				col.A = 70
			}
			w := float64(r.Dx()-8) * math.Min(st.Bar, 1)
			p.fillF(rectF{float64(r.Min.X + 4), float64(r.Min.Y + 5), float64(r.Min.X+4) + w, float64(r.Max.Y - 5)}, 2, col)
		}
	}
	if n.on && !n.sub {
		p.fill(r, 0, th.Selection)
	}
	if v != nil && (v.lines == LinesColumns || v.lines == LinesBoth) && !n.sub {
		p.fill(image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), 0, mixed(th.Border, th.Field, 0.6))
	}
	if n.sub && v != nil && v.cellsOn {
		p.stroke(r.Inset(1), 0, 2, th.Accent)
	}
}

// paintTableOver draws the sums, the bars and the border, over the rows
func (c *Ctx) paintTableOver(p *painter, n *node) {
	v, ok := n.ext.(*tableView)
	if !ok {
		return
	}
	th := &c.theme
	g := c.tableGeom(n.r, v)
	old := p.clip
	p.fill(image.Rect(g.head.Min.X, g.head.Max.Y-1, g.head.Max.X, g.head.Max.Y), 0, th.Border)
	if g.foot.Dy() > 0 {
		p.clip = old.Intersect(g.foot)
		p.fill(g.foot, 0, th.Control)
		p.fill(image.Rect(g.foot.Min.X, g.foot.Min.Y, g.foot.Max.X, g.foot.Min.Y+1), 0, th.Border)
		f := fontSpec{Bold, th.FontSize}
		for k, cl := range v.cols {
			s, ok := v.foot[cl.col]
			if !ok {
				continue
			}
			x := v.colX(g, cl)
			cr := image.Rect(x+6, g.foot.Min.Y, x+v.colW(g, k)-6, g.foot.Max.Y)
			sr := g.sec(cl.sec)
			p.clip = old.Intersect(g.foot).Intersect(image.Rect(sr.Min.X, g.foot.Min.Y, sr.Max.X, g.foot.Max.Y)).Intersect(cr)
			tw := c.measure(s, f)
			tx := float64(cr.Min.X)
			if cl.align == AlignEnd {
				tx = float64(cr.Max.X) - tw
			}
			p.textF(tx, center(cr, c.lineH()), s, th.Text, f)
		}
		p.clip = old
	}
	if v.dropAt >= 0 {
		p.clip = old.Intersect(g.body)
		y := g.body.Min.Y + v.rowY(v.dropAt) - int(v.offY)
		if v.dropInto {
			p.stroke(image.Rect(g.body.Min.X+1, y, g.body.Max.X-1, g.body.Min.Y+v.rowY(v.dropAt+1)-int(v.offY)), 2, 2, th.Accent)
		} else {
			p.fill(image.Rect(g.body.Min.X, y-1, g.body.Max.X, y+1), 0, th.Accent)
		}
		p.clip = old
	}
	if v.moving >= 0 && v.moveTo >= 0 {
		x := g.center.Max.X
		if v.moveTo < len(v.cols) {
			x = v.colX(g, v.cols[v.moveTo])
		} else if len(v.cols) > 0 {
			k := v.colOf[v.moving]
			for j, cl := range v.cols {
				if cl.sec == v.cols[k].sec {
					x = v.colX(g, cl) + v.colW(g, j)
				}
			}
		}
		p.fill(image.Rect(x-1, g.head.Min.Y, x+1, g.body.Max.Y), 0, th.Accent)
	}
	if g.vbar.Dx() > 0 {
		c.paintBar(p, g.vbar, g.contentH, v.offY)
	}
	if g.hbar.Dx() > 0 {
		c.paintHBar(p, g.hbar, g.contentW, v.offX, g.center.Dx())
	}
	if v.lead+v.secW[0] > 0 && v.offX > 0 {
		x := g.center.Min.X
		p.fill(image.Rect(x, g.head.Min.Y, x+1, g.body.Max.Y), 0, th.Border)
	}
	if v.secW[2] > 0 {
		x := g.right.Min.X
		p.fill(image.Rect(x-1, g.head.Min.Y, x, g.body.Max.Y), 0, th.Border)
	}
	bc := th.Border
	if n.on {
		bc = th.Accent
	}
	p.stroke(n.r, th.Radius, 1, bc)
}

// tableCursor is the pointer's shape over a table: on the edge of a title
func (c *Ctx) tableCursor(n *node) bool {
	v, ok := n.ext.(*tableView)
	if !ok {
		return false
	}
	if v.resizing {
		return true
	}
	g := c.tableGeom(n.r, v)
	return c.ptr.In(g.head) && v.colEdge(g, c.ptr.X) >= 0
}
