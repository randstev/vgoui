package ui

import (
	"image"
	"math"
	"strings"
	"unicode/utf8"
)

// The layout runs on the whole tree after view returns: measure gives
// natural sizes bottom-up, place gives boxes top-down. So the sizes are
// right in the pass that recorded them, not one pass later.

const splitHandle = 6

// ints is a slice of n zeros from the layout's arena: the grids' sizes
// cost no allocation once the arena has grown
func (c *Ctx) ints(n int) []int {
	if cap(c.arena)-len(c.arena) < n+64 {
		c.arena = make([]int, 0, max(2*cap(c.arena), n+1024))
	}
	at := len(c.arena)
	c.arena = c.arena[:at+n]
	s := c.arena[at : at+n : at+n+64] // room for a few appended rows
	clear(s)
	c.arena = c.arena[:at+n+64]
	return s
}

func (c *Ctx) layout(t *tree) {
	c.arena = c.arena[:0]
	if c.wrapW == nil {
		c.wrapW = map[uint64]int{}
	}
	// paragraphs are as tall as their width makes them: a paragraph placed
	// at another width than it was measured at lays the tree out again
	for range 3 {
		c.relayout = false
		c.measureNode(t, rootMain)
		c.eachOverlay(t, func(ch int32, h *host) {
			c.atScale(h.scale, func() { c.measureNode(t, ch) })
		})
		c.place(t, rootMain, t.nodes[rootMain].r)
		c.placeOverlay(t)
		if !c.relayout {
			break
		}
	}
	c.rtlLayout(t) // rtl.go
	for id := range c.wrapW {
		if _, ok := t.byID[id]; !ok {
			delete(c.wrapW, id)
		}
	}
}

// wrap cuts text into lines no wider than w
func (c *Ctx) wrap(text string, w int, f fontSpec) []string {
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		line := ""
		for _, word := range strings.Split(para, " ") {
			try := word
			if line != "" {
				try = line + " " + word
			}
			if line == "" || c.measure(try, f) <= float64(w) {
				line = try
			} else {
				lines = append(lines, line)
				line = word
			}
			// a word wider than the line is cut between its characters: the
			// places of the letters measured once, not every piece again
			if c.measure(line, f) > float64(w) && utf8.RuneCountInString(line) > 1 {
				offs, xs := c.runeX(line, f)
				from := 0 // the index in offs where the piece starts
				for i := from + 1; i < len(offs); i++ {
					if xs[i]-xs[from] <= float64(w) {
						continue
					}
					k := i - 1 // the piece ends before the letter that does not fit
					for k > from && clusterStart(line, offs[k]) != offs[k] {
						k-- // not inside an emoji or before an accent
					}
					if k == from { // a character wider than the line: alone
						k = from + 1
						for k < len(offs)-1 && clusterStart(line, offs[k]) != offs[k] {
							k++
						}
					}
					if k >= len(offs)-1 {
						break
					}
					lines = append(lines, line[offs[from]:offs[k]])
					from, i = k, k
				}
				line = line[offs[from]:]
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func (n *node) padding() int { return max(n.pad, 0) }

func (c *Ctx) gapOf(n *node) int {
	if n.gap >= 0 {
		return n.gap
	}
	switch n.kind {
	case kPopup, kList, kMenu, kMenuBar, kTree:
		return 0
	}
	return c.theme.Spacing
}

// weightOf is the share of free space along the parent's axis
func weightOf(n *node, vertical bool) float64 {
	if n.weight >= 0 {
		return n.weight
	}
	if vertical && n.fixH > 0 || !vertical && n.fixW > 0 {
		return 0 // its size was given
	}
	switch n.kind {
	case kSpacer, kScroll, kList, kSplit, kEditor, kTable, kTree, kCanvas, kVirtual:
		return 1
	case kGridView:
		return 1
	case kCustom:
		return customWeight(n)
	}
	return 0
}

// fillsCol tells whether a node takes the whole width of a column by default
func fillsCol(n *node) bool {
	switch n.align {
	case AlignFill:
		return true
	case AlignStart, AlignCenter, AlignEnd:
		return false
	}
	if n.fixW > 0 && !n.kind.container() { // Size gave it its width
		return false
	}
	switch n.kind {
	case kTextBox, kSlider, kTabs, kSeparator, kPopupItem, kMenuItem, kMenuSep, kEditor, kTable, kTreeItem, kCanvas, kText, kRich, kProgress, kTabBar, kFoldout, kTabStrip:
		return true
	case kCustom:
		return customFills(n, false)
	}
	return n.kind.container()
}

// fillsRow tells whether a node takes the whole height of a row by default
func fillsRow(n *node) bool {
	if n.align == AlignFill {
		return true
	}
	if n.align != AlignDefault {
		return false
	}
	return n.kind == kSeparator || n.kind == kEditor || n.kind == kTable || n.kind == kCanvas || n.kind.container() ||
		n.kind == kCustom && customFills(n, true)
}

// textW is the width of s in the theme's font, whole logical pixels
func (c *Ctx) textW(s string) int { return c.textWf(s, c.defaultFont()) }

func (c *Ctx) textWf(s string, f fontSpec) int { return int(math.Ceil(c.measure(s, f) - 0.01)) }

// lineH is the height of a line of the theme's font
func (c *Ctx) lineH() int { return c.lineHf(c.defaultFont()) }

func (c *Ctx) lineHf(f fontSpec) int {
	_, h := c.lineMetrics(f)
	return int(h)
}

const checkSize = 16

// markK is how much larger than at the theme's usual size the marks of
// check boxes, radios and switches are: with the text, and for fingers
func (c *Ctx) markK() float64 {
	th := &c.theme
	return max(1, th.FontSize/13, 0.85*float64(th.ControlHeight)/26)
}

// checkSz is the side of a check box or a radio
func (c *Ctx) checkSz() int { return int(checkSize*c.markK()/2+0.5) * 2 }

func (c *Ctx) measureNode(t *tree, i int32) {
	if n := &t.nodes[i]; n.maxW > 0 && n.kind.container() { // the paragraphs in it are no wider
		saved := c.textCap
		c.textCap = max(n.maxW-2*n.padding(), 20)
		defer func() { c.textCap = saved }()
	}
	if n := &t.nodes[i]; n.look != nil || c.styled {
		c.inLook(n, func() { c.measureNodeIn(t, i) })
		return
	}
	c.measureNodeIn(t, i)
}

func (c *Ctx) measureNodeIn(t *tree, i int32) {
	n := &t.nodes[i]
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		c.measureNode(t, ch)
	}
	th := &c.theme
	ch := th.ControlHeight
	switch n.kind {
	case kLabel:
		n.nw, n.nh = c.textWf(n.text, c.fontOf(n)), c.lineHf(c.fontOf(n))
	case kText:
		f := c.fontOf(n)
		w, ok := c.wrapW[n.id]
		if !ok {
			w = 360
		}
		n.items = c.wrap(n.text, max(w, 20), f)
		nat := 0
		for _, l := range strings.Split(n.text, "\n") {
			nat = max(nat, c.textWf(l, f))
		}
		cap := c.textCapOf(n)
		n.nw, n.nh = min(nat, cap), len(n.items)*c.lineHf(f)
	case kButton:
		n.nw, n.nh = c.textWf(n.text, c.fontOf(n))+2*th.ControlPad+c.iconRoom(n), max(ch, c.lineHf(c.fontOf(n))+c.rowPad())
	case kCheck, kRadio:
		n.nw, n.nh = c.checkSz()+6+c.textWf(n.text, c.fontOf(n)), max(ch, c.lineHf(c.fontOf(n))+c.rowPad()/2, c.checkSz()+4)
	case kSlider:
		n.nw, n.nh = 160, ch
	case kTextBox:
		n.nw, n.nh = 200, max(ch, c.lineHf(c.fontOf(n))+c.rowPad())
	case kCombo:
		w := 0
		for _, s := range n.items {
			w = max(w, c.textW(s))
		}
		n.nw, n.nh = w+2*th.ControlPad+ch*6/10, ch
	case kTabs:
		w := 0
		for _, s := range n.items {
			w += c.textW(s) + 2*th.ControlPad
		}
		n.nw, n.nh = w, ch
	case kPopupItem:
		n.nw, n.nh = c.textW(n.text)+2*th.ControlPad, ch
	case kSeparator:
		n.nw, n.nh = 1, 1
	case kMenuTitle:
		n.nw, n.nh = c.textW(n.text)+2*8, ch
	case kMenuItem:
		w := menuCheckW + c.textW(n.text) + menuArrowW
		if n.short != "" {
			w += 32 + c.textW(n.short)
		}
		n.nw, n.nh = w, c.lineH()+c.rowPad()+2
	case kMenuSep:
		n.nw, n.nh = 1, 9
	case kTooltip:
		n.nw, n.nh = c.textW(n.text)+12, c.lineH()+8
	case kEditor:
		n.nw, n.nh = 240, 8*c.lineH()
	case kMenuBar:
		c.measureStack(t, n, false)
		n.nh = ch
	case kSpacer:
		n.nw, n.nh = 0, 0
	case kRow, kListRow, kTableCell:
		c.measureStack(t, n, false)
	case kTable:
		n.nw, n.nh = 300, 200
	case kCanvas:
		n.nw, n.nh = 100, 100
	case kProgress:
		n.nw, n.nh = 160, 8
	case kIconButton:
		n.nw, n.nh = ch, ch
	case kImage:
		n.nw, n.nh = n.cols, n.rowH
	case kTableRow:
		n.nw, n.nh = 0, 0
	case kTableHead:
		n.nw, n.nh = c.textWf(n.text, fontSpec{Bold, c.theme.FontSize})+40, 0
	case kBackdrop:
		n.nw, n.nh = 0, 0
	case kGrid:
		c.measureGrid(t, n)
	case kSplit:
		c.measureStack(t, n, !n.on)
		if n.on {
			n.nh += splitHandle
		} else {
			n.nw += splitHandle
		}
	case kList, kVirtual:
		n.nw, n.nh = 200, 150
	case kScroll:
		if n.on { // a ScrollX
			c.measureScrollX(t, n)
			break
		}
		c.measureStack(t, n, true)
		n.content = n.nh
		n.cols = n.nw
		n.nw += th.ScrollBarSize
	case kTree:
		c.measureStack(t, n, true)
		n.content = n.nh
		n.nw, n.nh = max(n.nw+th.ScrollBarSize, 150), 150
	case kSwitch, kToggle, kSegments, kLink, kIcon, kSpinner, kFoldout, kGroup, kPopover, kToolbar, kStatusBar, kWrap,
		kToast, kDragLabel, kTabBar, kSwatch, kDay:
		c.measureMore(t, n)
	case kAvatar, kBadge:
		c.measureAvatar(n)
	case kGridView, kGridCell, kGridHead, kRating:
		c.measureGridView(t, n)
	case kSteps:
		c.measureSteps(n)
	case kCustom:
		c.measureCustom(n)
	case kRich:
		c.measureRich(n)
	case kTabStrip:
		c.measureTabStrip(n)
	case kStack:
		for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
			n.nw, n.nh = max(n.nw, t.nodes[ch].nw), max(n.nh, t.nodes[ch].nh)
		}
		n.nw += 2 * n.padding()
		n.nh += 2 * n.padding()
	case kTreeItem:
		n.nw, n.nh = 4+(n.ival+1)*treeIndent+2+c.textW(n.text)+8+treeExtra(c, n), max(c.lineH()+c.rowPad()-2, c.lineH())
	default: // kRoot, kCol, kPane, kPopup
		c.measureStack(t, n, true)
		if n.kind == kPopup && n.rowH > 0 { // a combo's list: rowH is its most
			n.content = n.nh
			n.nh = min(n.nh, n.rowH)
			if n.content > n.nh {
				n.nw += th.ScrollBarSize
			}
		}
	}
	if n.fixW > 0 {
		n.nw = n.fixW
	}
	if n.fixH > 0 {
		n.nh = n.fixH
	}
	if n.maxW > 0 {
		n.nw = min(n.nw, n.maxW)
	}
}

func (c *Ctx) measureStack(t *tree, n *node, vertical bool) {
	gap := c.gapOf(n)
	if n.kind == kSplit {
		gap = 0
	}
	along, across, k := 0, 0, 0
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		a, b := m.nw, m.nh
		if vertical {
			a, b = b, a
		}
		along += a
		across = max(across, b)
		k++
	}
	if k > 1 {
		along += gap * (k - 1)
	}
	p := 2 * n.padding()
	if vertical {
		n.nw, n.nh = across+p, along+p
	} else {
		n.nw, n.nh = along+p, across+p
	}
}

func (c *Ctx) gridSizes(t *tree, n *node) (colW, rowH []int) {
	cols := max(n.cols, 1)
	colW = c.ints(cols)
	j := 0
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		col, row := j%cols, j/cols
		if row >= len(rowH) {
			if rowH == nil {
				rowH = c.ints(0)
			}
			rowH = append(rowH, 0)
		}
		colW[col] = max(colW[col], m.nw)
		rowH[row] = max(rowH[row], m.nh)
		j++
	}
	return colW, rowH
}

func (c *Ctx) measureGrid(t *tree, n *node) {
	colW, rowH := c.gridSizes(t, n)
	gap := c.gapOf(n)
	w, h := 0, 0
	for _, v := range colW {
		w += v
	}
	for _, v := range rowH {
		h += v
	}
	w += gap * max(len(colW)-1, 0)
	h += gap * max(len(rowH)-1, 0)
	p := 2 * n.padding()
	n.nw, n.nh = w+p, h+p
}

// cross places a child across the parent's axis
func crossPlace(pos, size, nat int, fill bool, a Align) (int, int) {
	if fill {
		return pos, size
	}
	nat = min(nat, size)
	switch a {
	case AlignCenter:
		return pos + (size-nat)/2, nat
	case AlignEnd:
		return pos + size - nat, nat
	}
	return pos, nat
}

const (
	menuCheckW = 26 // the column of the check marks
	menuArrowW = 22 // the column of the submenu arrows
)

func (c *Ctx) place(t *tree, i int32, r image.Rectangle) {
	if n := &t.nodes[i]; n.maxW > 0 && r.Dx() > n.maxW {
		switch n.align {
		case AlignCenter:
			r.Min.X += (r.Dx() - n.maxW) / 2
		case AlignEnd:
			r.Min.X = r.Max.X - n.maxW
		}
		r.Max.X = r.Min.X + n.maxW
	}
	if n := &t.nodes[i]; n.look != nil || c.styled {
		c.inLook(n, func() { c.placeIn(t, i, r) })
		return
	}
	c.placeIn(t, i, r)
}

func (c *Ctx) placeIn(t *tree, i int32, r image.Rectangle) {
	n := &t.nodes[i]
	n.r = r
	p := n.padding()
	in := image.Rect(r.Min.X+p, r.Min.Y+p, r.Max.X-p, r.Max.Y-p)
	if i == rootMain {
		c.placeRoot(t, n, r, in)
		return
	}
	switch n.kind {
	case kGroup, kPopover, kToolbar, kStatusBar, kWrap:
		c.placeMore(t, n, r, in)
	case kStack:
		c.placeStackLayers(t, n, in)
	case kGridView, kGridCell, kGridHead:
		c.placeGridView(t, n, in)
	case kText, kRich:
		if w, ok := c.wrapW[n.id]; !ok || w != r.Dx() {
			c.wrapW[n.id] = r.Dx()
			c.relayout = true
		}
	case kGrid:
		c.placeGrid(t, n, in)
	case kSplit:
		c.placeSplit(t, n, in)
	case kList:
		c.placeList(t, n, in)
	case kVirtual:
		c.placeVirtual(t, n, r)
	case kTable:
		c.placeTable(t, n)
	case kScroll, kTree:
		if n.kind == kScroll && n.on {
			c.placeScrollX(t, n, in)
			break
		}
		if n.kind == kTree {
			in = r.Inset(1)
			n.inner = in
		}
		sz := c.theme.ScrollBarSize
		offX := 0
		if n.sub { // it scrolls both ways
			needV := n.content > in.Dy()
			needH := n.cols > in.Dx()-sz*b2i(needV)
			needV = needV || needH && n.content > in.Dy()-sz
			in.Max.X -= sz * b2i(needV)
			in.Max.Y -= sz * b2i(needH)
			n.inner = in
			offX = max(0, min(n.sel0, n.cols-in.Dx()))
			n.sel0 = offX
		} else if n.content > in.Dy() {
			in.Max.X -= sz
		}
		view := in.Dy() + 2*p // the padding scrolls with the content: it is in it
		off := math.Max(0, math.Min(n.val, float64(n.content-view)))
		n.val = off
		if s, ok := c.states[n.id]; ok {
			if st, ok := s.v.(*scrollState); ok {
				st.off, st.offX = off, float64(offX)
			}
		}
		in.Min.Y -= int(off)
		in.Max.Y = in.Min.Y + max(n.content, view) - 2*p
		if n.sub {
			in.Max.X = in.Min.X + max(n.cols, in.Dx())
			in = in.Sub(image.Pt(offX, 0))
		}
		c.placeStack(t, n, in, true, 0)
	case kRow, kListRow, kMenuBar:
		c.placeStack(t, n, in, false, 0)
	case kPopup:
		n.nh = r.Dy() // the window may have made it smaller
		n.val = math.Max(0, math.Min(n.val, float64(n.content-n.nh)))
		if n.content > n.nh { // it scrolls
			n.inner = in
			in.Max.X -= c.theme.ScrollBarSize
			in.Min.Y -= int(n.val)
			in.Max.Y = in.Min.Y + n.content - 2*n.padding()
		}
		c.placeStack(t, n, in, true, 0)
	case kRoot, kCol, kPane, kMenu, kDialog:
		c.placeStack(t, n, in, true, 0)
	}
}

func (c *Ctx) placeStack(t *tree, n *node, in image.Rectangle, vertical bool, gap int) {
	if gap == 0 {
		gap = c.gapOf(n)
	}
	size := in.Dx()
	if vertical {
		size = in.Dy()
	}
	total, sumW, k := 0, 0.0, 0
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		if vertical {
			total += m.nh
		} else {
			total += m.nw
		}
		sumW += weightOf(m, vertical)
		k++
	}
	if k > 1 {
		total += gap * (k - 1)
	}
	free := float64(size - total)
	acc := 0.0
	start := in.Min.Y
	if !vertical {
		start = in.Min.X
	}
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		nat := float64(m.nw)
		if vertical {
			nat = float64(m.nh)
		}
		s := nat
		if sumW > 0 {
			s = math.Max(0, nat+free*weightOf(m, vertical)/sumW)
		}
		a := start + int(math.Round(acc))
		b := start + int(math.Round(acc+s))
		acc += s + float64(gap)
		var box image.Rectangle
		if vertical {
			x, w := crossPlace(in.Min.X, in.Dx(), m.nw, fillsCol(m), m.align)
			box = image.Rect(x, a, x+w, b)
		} else {
			al := m.align
			if al == AlignDefault {
				al = AlignCenter
			}
			y, h := crossPlace(in.Min.Y, in.Dy(), m.nh, fillsRow(m), al)
			box = image.Rect(a, y, b, y+h)
		}
		c.place(t, ch, box)
	}
}

func (c *Ctx) placeGrid(t *tree, n *node, in image.Rectangle) {
	colW, rowH := c.gridSizes(t, n)
	gap := c.gapOf(n)
	natW := gap * max(len(colW)-1, 0)
	for _, v := range colW {
		natW += v
	}
	free := float64(in.Dx() - natW)
	sumW := 0.0
	for j := range colW {
		if j < len(n.weights) {
			sumW += n.weights[j]
		}
	}
	xs, ends := make([]int, len(colW)), make([]int, len(colW))
	acc := 0.0
	for j, v := range colW {
		xs[j] = in.Min.X + int(math.Round(acc))
		s := float64(v)
		if sumW > 0 && j < len(n.weights) {
			s = math.Max(0, s+free*n.weights[j]/sumW)
		}
		acc += s
		ends[j] = in.Min.X + int(math.Round(acc))
		acc += float64(gap)
	}
	cols := len(colW)
	y := in.Min.Y
	j := 0
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		col, row := j%cols, j/cols
		if col == 0 && row > 0 {
			y += rowH[row-1] + gap
		}
		x, w := crossPlace(xs[col], ends[col]-xs[col], m.nw, m.align == AlignFill || fillsCol(m) && m.kind != kButton, m.align)
		yy, h := crossPlace(y, rowH[row], m.nh, m.kind.container(), AlignCenter)
		c.place(t, ch, image.Rect(x, yy, x+w, yy+h))
		j++
	}
}

func (c *Ctx) placeSplit(t *tree, n *node, in image.Rectangle) {
	a := n.first
	if a < 0 {
		return
	}
	b := t.nodes[a].next
	size := in.Dx()
	if n.on {
		size = in.Dy()
	}
	room := max(size-splitHandle, 0)
	first := int(math.Round(math.Max(0, math.Min(1, n.val)) * float64(room)))
	if n.on {
		c.place(t, a, image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+first))
		if b >= 0 {
			c.place(t, b, image.Rect(in.Min.X, in.Min.Y+first+splitHandle, in.Max.X, in.Max.Y))
		}
	} else {
		c.place(t, a, image.Rect(in.Min.X, in.Min.Y, in.Min.X+first, in.Max.Y))
		if b >= 0 {
			c.place(t, b, image.Rect(in.Min.X+first+splitHandle, in.Min.Y, in.Max.X, in.Max.Y))
		}
	}
}

func (c *Ctx) placeList(t *tree, n *node, in image.Rectangle) {
	in = in.Inset(1) // the border
	if n.content > in.Dy() {
		in.Max.X -= c.theme.ScrollBarSize
	}
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		y := in.Min.Y + m.ival*n.rowH - int(n.val)
		c.place(t, ch, image.Rect(in.Min.X, y, in.Max.X, y+n.rowH))
	}
}

// placeOverlay puts the pop-ups next to their widgets, inside the screen
// (see popout.go) or the window
func (c *Ctx) placeOverlay(t *tree) {
	t.nodes[rootOverlay].r = t.nodes[rootMain].r
	toasts := 0
	c.eachOverlay(t, func(ch int32, h *host) {
		c.atScale(h.scale, func() { c.placeOver(t, ch, h, &toasts) })
	})
	c.markPopouts(t)
}

// placeOver puts a node of the overlay
func (c *Ctx) placeOver(t *tree, ch int32, hw *host, toasts *int) {
	win := hw.box
	if c.placeDragPreview(t, ch) {
		return
	}
	{
		m := &t.nodes[ch]
		switch m.kind {
		case kTooltip:
			area := c.popArea(c.tipAt, hw)
			x, y := c.tipAt.X+12, c.tipAt.Y+20
			if y+m.nh > area.Max.Y {
				y = c.tipAt.Y - 8 - m.nh
			}
			x = max(area.Min.X, min(x, area.Max.X-m.nw))
			y = max(area.Min.Y, y)
			c.place(t, ch, image.Rect(x, y, x+m.nw, y+m.nh))
			return
		case kMenu:
			c.placeMenu(t, ch, hw)
			return
		case kToast:
			y := win.Max.Y - 16 - m.nh - *toasts*(m.nh+8)
			*toasts++
			w := min(m.nw, win.Dx()-16)
			x := win.Min.X + (win.Dx()-w)/2
			c.place(t, ch, image.Rect(x, y, x+w, y+m.nh))
			return
		case kDragLabel:
			x, y := c.ptr.X+14, c.ptr.Y+10
			if x+m.nw > win.Max.X { // by the right edge: left of the pointer
				x = max(win.Min.X, c.ptr.X-14-m.nw)
			}
			c.place(t, ch, image.Rect(x, y, x+m.nw, y+m.nh))
			return
		case kBackdrop:
			if m.out {
				c.placeDialog(t, ch, hw)
				return
			}
			m.r = win
			if d := m.first; d >= 0 {
				pn := &t.nodes[d]
				w, h := min(pn.nw, win.Dx()-40), min(pn.nh, win.Dy()-40)
				x, y := (win.Dx()-w)/2, (win.Dy()-h)/2
				c.place(t, d, image.Rect(x, y, x+w, y+h))
			}
			return
		}
		if m.kind == kPopover && m.anchor == 0 { // a QuickPick: at the top, in the middle
			c.placeTop(t, ch, win)
			return
		}
		a := t.find(m.anchor)
		if a == nil {
			return
		}
		area := c.popArea(a.r.Min, hw)
		w, h := max(m.nw, a.r.Dx()), m.nh
		if m.kind == kPopover {
			w = min(m.nw, area.Dx())
		}
		h = min(h, area.Dy()-8)
		x, y := a.r.Min.X, a.r.Max.Y+2
		if m.kind == kPopover && y+h > win.Max.Y && a.r.Min.Y-2-h >= win.Min.Y {
			y = a.r.Min.Y - 2 - h // above, in the window, rather than below it
		}
		if y+h > area.Max.Y && a.r.Min.Y-2-h >= area.Min.Y {
			y = a.r.Min.Y - 2 - h
		}
		y = max(area.Min.Y, min(y, area.Max.Y-h))
		x = c.rtlPopX(a, x, w)
		x = max(area.Min.X, min(x, area.Max.X-w))
		c.place(t, ch, image.Rect(x, y, x+w, y+h))
	}
}

// placeMenu puts an open menu below its title, right of its submenu item,
// or at the pointer (a context menu), inside the screen or the window
func (c *Ctx) placeMenu(t *tree, i int32, hw *host) {
	m := &t.nodes[i]
	at := c.menu.at
	if a := t.find(m.anchor); a != nil {
		at = a.r.Min
	}
	win := c.popArea(at, hw)
	w, h := m.nw, min(m.nh, win.Dy())
	var x, y int
	switch a := t.find(m.anchor); {
	case a != nil && a.kind == kMenuTitle:
		x, y = a.r.Min.X, a.r.Max.Y
	case a != nil:
		x, y = a.r.Max.X-2, a.r.Min.Y-4
		if x+w > win.Max.X { // no room on the right: on the left of its menu
			if p := a.parent; p >= 0 {
				x = t.nodes[p].r.Min.X - w + 2
			}
		}
	default:
		x, y = c.menu.at.X, c.menu.at.Y
	}
	if y+h > win.Max.Y {
		y = win.Max.Y - h
	}
	x = c.rtlMenuX(t, m, x, w, win)
	x = max(win.Min.X, min(x, win.Max.X-w))
	y = max(win.Min.Y, y)
	c.place(t, i, image.Rect(x, y, x+w, y+h))
}
