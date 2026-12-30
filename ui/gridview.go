package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"

	"github.com/randstev/vgoui/internal/platform"
)

// Grid is a grid of cells of one size that scrolls: the pictures of a
// photo library, the icons of a folder. Thousands of cells cost what the
// visible ones cost: only they are recorded. It lives in the program's
// data, with the selection and the cursor, and is given to GridView or
// GridSections.
//
// The cells are numbered from 0, as the program gives them; when the
// program changes what the numbers stand for (another album, a filter),
// it clears the selection.
type Grid struct {
	// CellW, CellH: the least size of a cell, logical pixels (0: 120 x
	// 120). The cells widen to fill the row, keeping their proportions.
	CellW, CellH int
	Gap          int // between the cells; 0: 4, below 0: none
	HeadH        int // the height of a header of GridSections; 0: two lines
	Multi        bool
	// Lasso: with Multi, dragging selects the cells in a rectangle; but
	// from a cell selected before, when a DragSource follows the grid, it
	// drags the selection
	Lasso bool
	// ZoomMin, ZoomMax: Ctrl and the wheel, or a pinch, change CellW (and
	// CellH in proportion) between them; both 0: they do not
	ZoomMin, ZoomMax int
	Cursor           int // the cell of the keyboard; the last one clicked

	sel      []bool
	nsel     int
	anchor   int
	count    int
	scrollTo int // +1
	first    int
	last     int
	pending  bool // a change for the next run to report
}

// GridResult is what happened to a GridView in this pass
type GridResult struct {
	Selected  bool // the selection or the cursor changed
	Activated bool // a double click or Enter on Grid.Cursor
	Zoomed    bool // the user changed the size of the cells
	Hover     int  // the cell under the pointer, -1: none
	// First and Last are the cells shown, Last excluded: what to load
	// first; what is not among them scrolled away
	First, Last int
}

// IsSelected tells whether the cell is selected
func (g *Grid) IsSelected(i int) bool { return i >= 0 && i < len(g.sel) && g.sel[i] }

// Selection is the selected cells, in order
func (g *Grid) Selection() []int {
	out := make([]int, 0, g.nsel)
	for i, on := range g.sel {
		if on {
			out = append(out, i)
		}
	}
	return out
}

// SelectedCount is how many cells are selected
func (g *Grid) SelectedCount() int { return g.nsel }

// Select selects or deselects a cell
func (g *Grid) Select(i int, on bool) {
	if i < 0 {
		return
	}
	if i >= len(g.sel) {
		if !on {
			return
		}
		g.sel = append(g.sel, make([]bool, i+1-len(g.sel))...)
	}
	if g.sel[i] != on {
		g.sel[i] = on
		if on {
			g.nsel++
		} else {
			g.nsel--
		}
	}
}

// SelectOnly selects the cell alone and puts the cursor on it
func (g *Grid) SelectOnly(i int) {
	g.ClearSelection()
	g.Select(i, true)
	g.Cursor, g.anchor = i, i
}

// SelectAll selects the cells of the last run
func (g *Grid) SelectAll() {
	for i := range g.count {
		g.Select(i, true)
	}
}

// ClearSelection deselects all
func (g *Grid) ClearSelection() {
	clear(g.sel)
	g.nsel = 0
}

// ScrollTo scrolls to show the cell at the next run
func (g *Grid) ScrollTo(i int) { g.scrollTo = i + 1 }

// Shown is the cells shown by the last run, last excluded
func (g *Grid) Shown() (first, last int) { return g.first, g.last }

// fit keeps the selection and the cursor within count cells
func (g *Grid) fit(count int) {
	g.count = count
	if len(g.sel) > count {
		for i := count; i < len(g.sel); i++ {
			if g.sel[i] {
				g.nsel--
			}
		}
		g.sel = g.sel[:count]
	}
	if len(g.sel) < count {
		g.sel = append(g.sel, make([]bool, count-len(g.sel))...)
	}
	g.Cursor = max(min(g.Cursor, count-1), -1)
	g.anchor = max(min(g.anchor, count-1), 0)
}

func (g *Grid) cellSize() (w, h int) {
	w, h = g.CellW, g.CellH
	if w <= 0 {
		w = 120
	}
	if h <= 0 {
		h = w
	}
	return w, h
}

func (g *Grid) gap() int {
	switch {
	case g.Gap < 0:
		return 0
	case g.Gap == 0:
		return 4
	}
	return g.Gap
}

// --- The geometry ------------------------------------------------------------------

// gridGeom places the cells of a grid in its content, from the top-left
// corner of the space for the cells
type gridGeom struct {
	cols, w, gap, cw, ch, headH int
	counts                      []int // of the sections; nil: one without a header
	starts                      []int // the first cell of each
	ys                          []int // the top of each, its header included
	content                     int
}

func (m *gridGeom) step() int { return m.ch + m.gap }

func (m *gridGeom) rows(s int) int {
	if m.cols <= 0 {
		return 0
	}
	return (m.counts[s] + m.cols - 1) / m.cols
}

// build lays out count cells (in sections, if counts is given) in the width
func (m *gridGeom) build(width, count int, counts []int, cellW, cellH, gap, headH int) {
	m.w, m.gap, m.headH = max(width, 1), gap, headH
	m.cols = max(1, (m.w+gap)/(cellW+gap))
	m.cw = max((m.w+gap)/m.cols-gap, 1)
	m.ch = max(int(math.Round(float64(m.cw)*float64(cellH)/float64(cellW))), 1)
	m.starts, m.ys = m.starts[:0], m.ys[:0]
	if counts == nil {
		m.counts = append(m.counts[:0], count)
		m.headH = 0
	} else {
		m.counts = m.counts[:0]
		for _, k := range counts {
			m.counts = append(m.counts, max(k, 0))
		}
	}
	y, start := 0, 0
	for s, k := range m.counts {
		m.starts, m.ys = append(m.starts, start), append(m.ys, y)
		y += m.headH + m.rows(s)*m.step()
		start += k
	}
	m.content = max(y-gap, 0)
}

// section is the section of the cell
func (m *gridGeom) section(i int) int {
	s := sort.Search(len(m.starts), func(s int) bool { return m.starts[s] > i }) - 1
	return max(s, 0)
}

// sectionAt is the section at the height y of the content
func (m *gridGeom) sectionAt(y int) int {
	s := sort.Search(len(m.ys), func(s int) bool { return m.ys[s] > y }) - 1
	return max(s, 0)
}

func (m *gridGeom) colX(col int) (x0, x1 int) {
	return col * (m.w + m.gap) / m.cols, (col+1)*(m.w+m.gap)/m.cols - m.gap
}

// cell is the box of the cell i in the content
func (m *gridGeom) cell(i int) image.Rectangle {
	s := m.section(i)
	k := i - m.starts[s]
	row, col := k/m.cols, k%m.cols
	x0, x1 := m.colX(col)
	y := m.ys[s] + m.headH + row*m.step()
	return image.Rect(x0, y, x1, y+m.ch)
}

// at is the cell at the point of the content, -1 in a gap or a header
func (m *gridGeom) at(x, y int) int {
	if len(m.ys) == 0 || y < 0 || x < 0 || x >= m.w {
		return -1
	}
	s := m.sectionAt(y)
	y -= m.ys[s] + m.headH
	if y < 0 || y%m.step() >= m.ch {
		return -1
	}
	row := y / m.step()
	col := min(x*m.cols/(m.w+m.gap), m.cols-1)
	if x0, x1 := m.colX(col); x < x0 || x >= x1 {
		return -1
	}
	k := row*m.cols + col
	if row >= m.rows(s) || k >= m.counts[s] {
		return -1
	}
	return m.starts[s] + k
}

// visit calls f with each cell crossing the rows from y0 to y1 and the
// columns from x0 to x1 of the content
func (m *gridGeom) visit(r image.Rectangle, f func(i int)) {
	if len(m.ys) == 0 {
		return
	}
	c0, c1 := m.cols, -1
	for col := range m.cols {
		if x0, x1 := m.colX(col); x1 > r.Min.X && x0 < r.Max.X {
			c0, c1 = min(c0, col), max(c1, col)
		}
	}
	if c1 < 0 {
		return
	}
	for s := m.sectionAt(r.Min.Y); s < len(m.ys) && m.ys[s] < r.Max.Y; s++ {
		top := m.ys[s] + m.headH
		r0 := max(0, (r.Min.Y-top)/m.step())
		for row := r0; row < m.rows(s); row++ {
			y := top + row*m.step()
			if y >= r.Max.Y {
				break
			}
			if y+m.ch <= r.Min.Y {
				continue
			}
			for col := c0; col <= c1; col++ {
				if k := row*m.cols + col; k < m.counts[s] {
					f(m.starts[s] + k)
				}
			}
		}
	}
}

// head is where the header of the section s is in the content, with the
// view's top at off: the one of the section at the top stays there until
// the next one pushes it up
func (m *gridGeom) head(s, off int) int {
	y := m.ys[s]
	if s == m.sectionAt(off) {
		y = max(y, off)
		if s+1 < len(m.ys) {
			y = min(y, m.ys[s+1]-m.headH)
		}
	}
	return y
}

// moveV is the cell above (d < 0) or below the cell i, in the same column
// as far as there is one; i itself at the edge
func (m *gridGeom) moveV(i, d int) int {
	s := m.section(i)
	k := i - m.starts[s]
	row, col := k/m.cols, k%m.cols
	row += d
	for row < 0 || row >= m.rows(s) {
		if row < 0 {
			if s == 0 {
				return i
			}
			s--
			row += m.rows(s)
		} else {
			row -= m.rows(s)
			if s == len(m.counts)-1 {
				return i
			}
			s++
		}
		if m.rows(s) == 0 { // an empty section
			if (d < 0 && s == 0) || (d > 0 && s == len(m.counts)-1) {
				return i
			}
			continue
		}
	}
	return m.starts[s] + min(row*m.cols+col, m.counts[s]-1)
}

// --- The widget ---------------------------------------------------------------------

type gridState struct {
	scrollState
	geom     gridGeom
	views    [2]gridShown
	turn     int
	press    int  // the cell pressed, -1 none
	pending  bool // a press on a selected cell: selected alone at the release, if it was no drag
	pressSel bool // the cell pressed was selected before
	from     image.Point
	lasso    bool
	lassoTo  image.Point
	base     []bool // the selection the lasso adds to
	before   []bool // the selection before the press
	hover    int
}

// gridShown is what the layout and the painting need of a grid
type gridShown struct {
	geom    *gridGeom
	off     int
	lasso   image.Rectangle // in the content
	cursor  int
	bar     bool
	content int
}

// GridView shows count cells in a grid that scrolls, recording only the
// visible ones: cell(i) records the content of cell i, laid on top of each
// other as in a Stack (a picture fills the cell; a mark with an Align of
// its own sits at its corner). The user selects with a click, Ctrl and
// Shift, the arrows (Shift: a range), Ctrl+A, and with Lasso a rectangle;
// Enter or a double click activates.
//
//	res := u.GridView("photos", &a.grid, len(a.photos), func(i int) {
//		u.Image(a.thumb(i))
//	})
//	if res.Activated {
//		a.open(a.grid.Cursor)
//	}
func (c *Ctx) GridView(id string, g *Grid, count int, cell func(i int)) GridResult {
	return c.gridView(id, g, count, nil, nil, cell)
}

// GridSections is a GridView of cells in sections, each under a header
// that stays at the top while its cells scroll under it: photos by day.
// sections[s] is the number of cells of section s, numbered on from those
// before; head(s) records its header, laid out as a Row.
func (c *Ctx) GridSections(id string, g *Grid, sections []int, head func(s int), cell func(i int)) GridResult {
	n := 0
	for _, k := range sections {
		n += max(k, 0)
	}
	return c.gridView(id, g, n, sections, head, cell)
}

func (c *Ctx) gridView(id string, g *Grid, count int, sections []int, head func(s int), cell func(i int)) GridResult {
	i := c.add(kGridView, id, fHover|fFocus|fWheel|fClip|fTrack)
	nid := c.rec.nodes[i].id
	st := state[gridState](c, nid)
	g.fit(count)
	res := GridResult{Hover: -1, Selected: g.pending}
	g.pending = false
	gap := g.gap()
	headH := g.HeadH
	if headH <= 0 {
		headH = 2*c.lineH() + 4
	}

	// the box of the last layout: where the input happened
	var at image.Point
	view, width := 300, 400
	pad := 0
	var box, bar image.Rectangle
	p := c.prev(nid)
	if p != nil {
		at = p.r.Size()
		pad = p.padding()
		box = p.r.Inset(pad)
		view, width = box.Dy(), box.Dx()
	}
	c.assumed = append(c.assumed, assumedSize{nid, at})
	geom := &st.geom
	build := func() {
		cw, ch := g.cellSize()
		geom.build(width, count, sections, cw, ch, gap, headH)
		if geom.content > view && width > c.theme.ScrollBarSize { // room for the bar
			geom.build(width-c.theme.ScrollBarSize, count, sections, cw, ch, gap, headH)
		}
	}
	build()
	hasBar := geom.content > view
	if p != nil {
		b := c.barOf(p.r) // on the left right to left
		bar = image.Rect(b.Min.X, box.Min.Y, b.Max.X, box.Max.Y)
	}
	old := g.Cursor
	oldSel := g.nsel
	changed := false
	// the point of the content under the pointer
	toContent := func(pt image.Point) image.Point {
		return image.Pt(pt.X-box.Min.X, pt.Y-box.Min.Y+int(st.off))
	}
	inHead := func(pt image.Point) bool { // on the header pinned at the top
		if sections == nil || p == nil || !pt.In(box) {
			return false
		}
		q := toContent(pt)
		s := geom.sectionAt(q.Y)
		y := geom.head(s, int(st.off))
		return q.Y >= y && q.Y < y+headH
	}
	cellAt := func(pt image.Point) int {
		if p == nil || !pt.In(box) || hasBar && pt.In(bar) || inHead(pt) {
			return -1
		}
		q := toContent(pt)
		return geom.at(q.X, q.Y)
	}
	zoomBy := func(f float64) {
		if g.ZoomMax <= 0 || f == 1 {
			return
		}
		cw, ch := g.cellSize()
		w := int(math.Round(float64(cw) * f))
		if f > 1 && w == cw {
			w++
		} else if f < 1 && w == cw {
			w--
		}
		w = max(min(w, g.ZoomMax), g.ZoomMin, 8)
		if w == cw {
			return
		}
		// the cell under the pointer (or at the top) stays where it is
		keep := cellAt(c.ptr)
		if keep < 0 {
			keep = geom.at(0, int(st.off)+headH)
		}
		var y0 int
		if keep >= 0 {
			y0 = geom.cell(keep).Min.Y - int(st.off)
		}
		g.CellW, g.CellH = w, max(1, int(math.Round(float64(ch)*float64(w)/float64(cw))))
		build()
		if keep >= 0 {
			st.off = float64(geom.cell(keep).Min.Y - y0)
		}
		res.Zoomed = true
		c.changed = true
	}

	if p != nil {
		switch {
		case c.ev.kind == evWheel && c.wheelTarget == nid && !c.ev.used && isMod(c.ev.mods) && g.ZoomMax > 0:
			_, dy := c.wheelBy(1)
			if c.ev.pixels {
				dy /= scrollNotch
			}
			zoomBy(math.Pow(1.15, dy))
			c.ev.used = true
		case c.ev.kind == evPinch && c.wheelTarget == nid && g.ZoomMax > 0:
			zoomBy(c.ev.zoom)
		}
		c.scrollInput(nid, &st.scrollState, bar, geom.content, float64(geom.step()))
	}

	// the pointer
	if p != nil {
		pt := c.ptr
		if c.hot == nid || c.hot != 0 && c.within(c.hot, nid) { // on the grid, or on a widget in a cell
			st.hover = cellAt(pt)
		} else {
			st.hover = -1
		}
		res.Hover = st.hover
		left := c.ev.btn == platform.MouseButtonLeft
		mods := c.ev.mods
		switch {
		case c.ev.kind == evDown && left && c.active == nid && !(hasBar && pt.In(bar)):
			k := cellAt(pt)
			st.press, st.pending, st.from, st.lasso = k, false, toContent(pt), false
			st.before = append(st.before[:0], g.sel...) // for a lasso from here
			st.pressSel = k >= 0 && g.IsSelected(k)
			switch {
			case k < 0:
				if !isMod(mods) && !mods.Shift && g.nsel > 0 {
					g.ClearSelection()
					changed = true
				}
				if g.Lasso && g.Multi && !inHead(pt) {
					c.startLasso(st, g, mods)
				}
			case c.ev.dbl:
				g.SelectOnly(k)
				res.Activated = true
			case g.Multi && mods.Shift:
				g.selectRange(g.anchor, k, isMod(mods))
				g.Cursor = k
			case g.Multi && isMod(mods):
				g.Select(k, !g.IsSelected(k))
				g.Cursor, g.anchor = k, k
				changed = true
			case g.IsSelected(k) && g.nsel > 1:
				st.pending = true // a drag of them all, or a click that selects it alone
				g.Cursor = k
			default:
				g.SelectOnly(k)
				changed = true
			}
		case c.ev.kind == evDown && c.ev.btn == platform.MouseButtonRight && c.hot == nid:
			// the context menu is of the selection, with the cell in it
			if k := cellAt(pt); k >= 0 && !g.IsSelected(k) {
				g.SelectOnly(k)
				changed = true
			}
		case c.ev.kind == evMove && c.active == nid && st.press >= 0 && !st.lasso:
			if d := toContent(pt).Sub(st.from); d.X*d.X+d.Y*d.Y > 25 {
				// a drag of the selection, by a DragSource; else a lasso
				if (c.drag.src != nid || !st.pressSel) && g.Lasso && g.Multi {
					st.pending = false
					c.startLasso(st, g, c.KeyMods())
				}
			}
		case c.ev.kind == evUp && left:
			if st.pending && c.upClick && st.press >= 0 {
				g.SelectOnly(st.press)
				changed = true
			}
			st.pending, st.press = false, -1
		}
		if c.active != nid {
			st.lasso, st.press = false, -1
		}
		if st.lasso {
			c.drag = dragging{} // the press is the lasso's, not a DragSource's
			// beyond the edges it scrolls
			if pt.Y < box.Min.Y || pt.Y >= box.Max.Y {
				d := pt.Y - box.Min.Y
				if pt.Y >= box.Max.Y {
					d = pt.Y - box.Max.Y + 1
				}
				st.off += math.Max(-40, math.Min(40, float64(d)/2))
				st.off = math.Max(0, math.Min(st.off, float64(geom.content-view)))
				c.Animate()
			}
			q := toContent(pt)
			q.X = max(min(q.X, geom.w), 0)
			st.lassoTo = q
			r := image.Rectangle{st.from, q}.Canon()
			copy(g.sel, st.base)
			g.nsel = 0
			for _, on := range g.sel {
				if on {
					g.nsel++
				}
			}
			geom.visit(r, func(k int) {
				if k < len(g.sel) && k < len(st.base) {
					g.Select(k, !st.base[k])
				}
			})
			changed = true // it is counted below
		}
	}

	// the keys
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used && count > 0 {
		cur := max(g.Cursor, 0)
		next := cur
		used := true
		page := max(view/geom.step()-1, 1)
		mods := c.ev.mods
		switch c.ev.key {
		case platform.KeyArrowLeft:
			next = max(cur-1, 0)
		case platform.KeyArrowRight:
			next = min(cur+1, count-1)
		case platform.KeyArrowUp:
			next = geom.moveV(cur, -1)
		case platform.KeyArrowDown:
			next = geom.moveV(cur, 1)
		case platform.KeyPageUp:
			next = geom.moveV(cur, -page)
		case platform.KeyPageDown:
			next = geom.moveV(cur, page)
		case platform.KeyHome:
			next = 0
		case platform.KeyEnd:
			next = count - 1
		case platform.KeyEnter:
			if g.Cursor >= 0 {
				res.Activated = true
			}
			next = -1
		case platform.KeySpace:
			if g.Multi && isMod(mods) {
				g.Select(cur, !g.IsSelected(cur))
			} else {
				g.SelectOnly(cur)
			}
			changed = true
			next = -1
		case platform.KeyA:
			if !g.Multi || !isMod(mods) || mods.Shift || mods.Alt {
				used = false
				break
			}
			g.SelectAll()
			changed = true
			next = -1
		case platform.KeyEsc:
			used = g.nsel > 0
			g.ClearSelection()
			changed = used
			next = -1
		default:
			used = false
			next = -1
		}
		if used && next >= 0 {
			switch {
			case g.Multi && mods.Shift:
				g.selectRange(g.anchor, next, isMod(mods))
			case g.Multi && isMod(mods): // the cursor alone
			default:
				g.SelectOnly(next)
			}
			g.Cursor = next
			g.ScrollTo(next)
			changed = true
		}
		c.ev.used = used
	}

	// to show a cell
	if g.scrollTo > 0 && p != nil {
		k := min(g.scrollTo-1, count-1)
		g.scrollTo = 0
		if k >= 0 {
			r := geom.cell(k)
			top := float64(r.Min.Y - headH*b2i(sections != nil))
			if r.Min.Y < geom.ys[geom.section(k)]+headH+geom.step() { // the first row: with its header
				top = float64(geom.ys[geom.section(k)])
			}
			if top < st.off {
				st.off = top
			}
			if bot := float64(r.Max.Y + geom.gap); bot > st.off+float64(view) {
				st.off = bot - float64(view)
			}
		}
	}
	st.off = math.Max(0, math.Min(st.off, float64(geom.content-view)))
	off := int(st.off)

	if changed || g.Cursor != old || g.nsel != oldSel {
		res.Selected = true
		c.changed = true
	}

	// what is seen
	st.turn = 1 - st.turn
	v := &st.views[st.turn]
	*v = gridShown{geom: geom, off: off, cursor: g.Cursor, bar: hasBar, content: geom.content}
	if st.lasso {
		v.lasso = image.Rectangle{st.from, st.lassoTo}.Canon()
	}
	n := &c.rec.nodes[i]
	n.val, n.content, n.ext = st.off, geom.content, v
	vis := image.Rect(0, off, geom.w, off+view)
	res.First, res.Last = -1, -1
	old2 := c.begin(i)
	geom.visit(vis, func(k int) {
		if res.First < 0 {
			res.First = k
		}
		res.Last = k + 1
		c.PushID(k)
		ci := c.add(kGridCell, "#cell", 0)
		m := &c.rec.nodes[ci]
		m.ival, m.on = k, g.IsSelected(k)
		c.begin(ci)
		c.nx.clear()
		cell(k)
		c.end(i)
		c.PopID()
	})
	if res.First < 0 {
		res.First, res.Last = 0, 0
	}
	if sections != nil && head != nil && len(geom.ys) > 0 {
		for s := geom.sectionAt(off); s < len(geom.ys) && geom.ys[s] < off+view; s++ {
			if sections[s] == 0 {
				continue
			}
			c.PushID(-1 - s) // not the ids of the cells
			hi := c.add(kGridHead, "#head", 0)
			m := &c.rec.nodes[hi]
			m.ival = s
			m.pad = 0
			c.begin(hi)
			c.nx.clear()
			head(s)
			c.end(i)
			c.PopID()
		}
	}
	c.end(old2)
	c.last, c.lastIdx = nid, i
	g.first, g.last = res.First, res.Last
	return res
}

// startLasso begins a rectangle of selection at the press
func (c *Ctx) startLasso(st *gridState, g *Grid, mods Mods) {
	st.lasso, st.lassoTo = true, st.from
	st.base = append(st.base[:0], st.before...)
	st.base = append(st.base, make([]bool, max(len(g.sel)-len(st.base), 0))...)[:len(g.sel)]
	if !isMod(mods) && !mods.Shift {
		clear(st.base)
	}
}

// selectRange selects the cells from a to b; adding: to those selected
func (g *Grid) selectRange(a, b int, adding bool) {
	if !adding {
		g.ClearSelection()
	}
	for k := min(a, b); k <= max(a, b); k++ {
		g.Select(k, true)
	}
}

// --- Layout and painting ---------------------------------------------------------------

func (c *Ctx) measureGridView(t *tree, n *node) {
	switch n.kind {
	case kGridView:
		n.nw, n.nh = 200, 150
	case kGridCell:
		for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
			n.nw, n.nh = max(n.nw, t.nodes[ch].nw), max(n.nh, t.nodes[ch].nh)
		}
	case kGridHead:
		c.measureStack(t, n, false)
	case kRating:
		c.measureRating(n)
	}
}

func (c *Ctx) placeGridView(t *tree, n *node, in image.Rectangle) {
	switch n.kind {
	case kGridCell:
		c.placeStackLayers(t, n, in)
		return
	case kGridHead:
		p := c.theme.Padding / 2
		c.placeStack(t, n, image.Rect(in.Min.X+p, in.Min.Y, in.Max.X-p, in.Max.Y), false, 0)
		return
	}
	v, ok := n.ext.(*gridShown)
	if !ok {
		return
	}
	m := v.geom
	off := v.off
	if maxOff := max(m.content-in.Dy(), 0); off > maxOff { // a smaller window than recorded for
		off = maxOff
	}
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		k := &t.nodes[ch]
		var r image.Rectangle
		switch k.kind {
		case kGridCell:
			r = m.cell(k.ival)
		case kGridHead:
			y := m.head(k.ival, off)
			r = image.Rect(0, y, m.w, y+m.headH)
		}
		c.place(t, ch, r.Add(image.Pt(in.Min.X, in.Min.Y-off)))
	}
}

// paintGridView paints a grid, a cell or a header under its children
func (c *Ctx) paintGridView(p *painter, n *node) {
	switch n.kind {
	case kGridHead:
		p.fill(n.r, 0, c.theme.Background)
	case kRating:
		c.paintRating(p, n)
	}
}

// paintGridOver paints over the children: the marks of the selection and
// the cursor, the lasso, the bar
func (c *Ctx) paintGridOver(p *painter, n *node) {
	th := &c.theme
	switch n.kind {
	case kGridCell:
		if n.parent < 0 {
			return
		}
		grid := &c.shown.nodes[n.parent]
		v, _ := grid.ext.(*gridShown)
		r := n.r
		if n.on {
			p.fill(r, 0, color.NRGBA{th.Selection.R, th.Selection.G, th.Selection.B, 60})
			p.stroke(r, 0, 3, th.Accent)
			d := 18
			ck := image.Rect(r.Max.X-d-5, r.Max.Y-d-5, r.Max.X-5, r.Max.Y-5)
			if r.Dx() >= 3*d && r.Dy() >= 3*d {
				p.fill(ck.Inset(-1), float64(d+2)/2, th.AccentText)
				p.fill(ck, float64(d)/2, th.Accent)
				drawIcon(p, IconCheck, ck.Inset(3), th.AccentText)
			}
		}
		if v != nil && v.cursor == n.ival && c.focus == grid.id && c.focusRing { // the cursor, for the keyboard
			p.stroke(r.Inset(-2), 2, 2, th.Accent)
		}
	case kGridView:
		v, _ := n.ext.(*gridShown)
		if v == nil {
			return
		}
		saved := p.clip
		p.clip = p.clip.Intersect(n.r)
		defer func() { p.clip = saved }()
		in := n.r.Inset(n.padding())
		if !v.lasso.Empty() {
			r := v.lasso.Add(image.Pt(in.Min.X, in.Min.Y-v.off))
			p.fill(r, 0, color.NRGBA{th.Accent.R, th.Accent.G, th.Accent.B, 40})
			p.stroke(r, 0, 1, th.Accent)
		}
		if v.bar {
			b := c.barOf(n.r) // not mirrored by rtlPaint: the lasso is where the pointer is
			c.paintBar(p, image.Rect(b.Min.X, in.Min.Y, b.Max.X, in.Max.Y), v.content, n.val)
		}
	}
}

// GridCell is the box of the cell i of the GridView (or GridSections) of
// the id, if it is shown
func (t *Tester) GridCell(id string, i int) (image.Rectangle, bool) {
	tr := t.Ctx.shown
	for k := range tr.nodes {
		if n := &tr.nodes[k]; n.kind == kGridView && n.key == id {
			for ch := n.first; ch >= 0; ch = tr.nodes[ch].next {
				if m := &tr.nodes[ch]; m.kind == kGridCell && m.ival == i {
					return m.r, true
				}
			}
		}
	}
	return image.Rectangle{}, false
}

// accGrid tells a screen reader of a grid, a cell of it, a rating
func (c *Ctx) accGrid(a *accNode, i int32) {
	n := &c.shown.nodes[i]
	switch n.kind {
	case kGridView:
		a.Role, a.Name = platform.RoleList, c.accLabel(i)
	case kGridCell:
		a.Role, a.Name, a.Invoke = platform.RoleListItem, c.accText(i), true
		a.Selected, a.Index = tri(n.on), n.ival+1
		if v, ok := c.shown.nodes[n.parent].ext.(*gridShown); ok {
			for _, k := range v.geom.counts {
				a.Count += k
			}
		}
	case kRating:
		a.Role, a.Name = platform.RoleSlider, c.accLabel(i)
		a.Range, a.Min, a.Max, a.Num = true, 0, float64(n.cols), float64(n.ival)
		a.Value = fmt.Sprintf("%d of %d", n.ival, n.cols)
		a.HasValue = true
	}
}

func init() {
	kindNames[kGridView] = "gridview"
	kindNames[kGridCell] = "grid-cell"
	kindNames[kGridHead] = "grid-head"
}
