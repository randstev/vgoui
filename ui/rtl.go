package ui

import (
	"image"
	"math"
	"os"
	"strings"
	"unicode"

	"github.com/randstev/vgoui/internal/platform"
)

// A window laid out right to left, for Hebrew, Arabic and the like: the
// layout is made as ever, then mirrored (rtlMirror); each widget paints
// itself as ever into a painter that mirrors what it draws (rtlPaint), but
// texts keep their order and icons without a direction their look; the
// pointer is mirrored for the widgets that look where in them it is
// (ptrX), and Left and Right swap for those that move along a row
// (rtlKey). Fields, editors, tables and canvases are not mirrored inside:
// a text field puts its text on the right (rtlScroll).

// SetRTL lays the window out right to left (on) or left to right, whatever
// the Texts are; by default it is as the Texts are (see Texts.RightToLeft):
// rows go from the right, a Grid's first column is on the right, the side
// of a SplitH that comes first is on the right, scroll bars are on the
// left, check boxes have their box on the right, sliders and progress go
// from the right, menus open to the left, arrows point the other way, and
// Left and Right swap in tabs, segments, sliders, trees and menus.
func (c *Ctx) SetRTL(on bool) {
	d := int8(1)
	if on {
		d = 2
	}
	if c.forms.dir != d {
		c.forms.dir = d
		c.themeChange = true // all of it is painted again
		c.again = true
	}
}

// RTL tells whether the window is laid out right to left: by SetRTL, or
// by Texts.RightToLeft
func (c *Ctx) RTL() bool {
	return c.forms.dir == 2 || c.forms.dir == 0 && texts.RightToLeft
}

// mirrored tells whether the tree the user sees was laid out right to
// left: what paints it and takes its input goes by it
func (c *Ctx) mirrored() bool { return c.shown != nil && c.shown.rtl }

// rtlMirror mirrors the boxes in the node i, around its middle; the node
// itself stays
func (c *Ctx) rtlMirror(t *tree, i int32) {
	n := &t.nodes[i]
	if rtlKeeps(n.kind) {
		return
	}
	a := n.r.Min.X + n.r.Max.X
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		rtlFlipNode(t, ch, a)
	}
}

// rtlLayout mirrors the main tree laid out, then places the panels over
// it by their mirrored widgets and mirrors them
func (c *Ctx) rtlLayout(t *tree) {
	t.rtl = c.RTL()
	if !t.rtl || len(t.nodes) <= rootOverlay {
		return
	}
	c.rtlMirror(t, rootMain)
	c.placeOverlay(t)
	for ch := t.nodes[rootOverlay].first; ch >= 0; ch = t.nodes[ch].next {
		c.rtlMirror(t, ch)
	}
}

func rtlFlipNode(t *tree, i int32, a int) {
	n := &t.nodes[i]
	was := n.r.Min.X
	n.r = flipX(n.r, a)
	if rtlKeeps(n.kind) { // as it is inside, its inner box (the bar's room on the right) too: moved with its box
		dx := n.r.Min.X - was
		if !n.inner.Empty() {
			n.inner = n.inner.Add(image.Pt(dx, 0))
		}
		shiftKids(t, i, dx)
		return
	}
	if !n.inner.Empty() {
		n.inner = flipX(n.inner, a)
	}
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		rtlFlipNode(t, ch, a)
	}
}

func shiftKids(t *tree, i int32, dx int) {
	for ch := t.nodes[i].first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		m.r = m.r.Add(image.Pt(dx, 0))
		if !m.inner.Empty() {
			m.inner = m.inner.Add(image.Pt(dx, 0))
		}
		shiftKids(t, ch, dx)
	}
}

func flipX(r image.Rectangle, a int) image.Rectangle {
	return image.Rect(a-r.Max.X, r.Min.Y, a-r.Min.X, r.Max.Y)
}

// rtlKeeps: what is laid out inside the node stays left to right
func rtlKeeps(k kind) bool {
	switch k {
	case kTable, kCanvas, kEditor, kTextBox:
		return true
	}
	return false
}

// rtlBox is the part of the node's box r where a part laid out left to
// right (a tab, a segment, a step) is shown
func (c *Ctx) rtlBox(r, part image.Rectangle) image.Rectangle {
	if !c.mirrored() {
		return part
	}
	return flipX(part, r.Min.X+r.Max.X)
}

// rtlPt is the point pt of the screen as a widget of the box r laid out
// left to right inside sees it: mirrored when the window is
func (c *Ctx) rtlPt(r image.Rectangle, pt image.Point) image.Point {
	if c.mirrored() {
		pt.X = r.Min.X + r.Max.X - pt.X
	}
	return pt
}

// ptrX is the pointer's x for a widget of the box r that looks where in
// it the pointer is: mirrored when the window is
func (c *Ctx) ptrX(r image.Rectangle) int {
	if c.mirrored() {
		return r.Min.X + r.Max.X - c.ptr.X
	}
	return c.ptr.X
}

// ptrIn is the pointer for such a widget
func (c *Ctx) ptrIn(r image.Rectangle) image.Point { return image.Pt(c.ptrX(r), c.ptr.Y) }

// barOf is where the vertical scroll bar of the box r is: on its right,
// or on its left right to left
func (c *Ctx) barOf(r image.Rectangle) image.Rectangle {
	sz := c.theme.ScrollBarSize
	if c.mirrored() {
		r.Max.X = r.Min.X + sz
	} else {
		r.Min.X = r.Max.X - sz
	}
	return r
}

// rtlKey swaps Left and Right for the widgets that go along a row, and in
// menus: right to left, Left goes on
func (c *Ctx) rtlKey(k platform.Key) platform.Key {
	if !c.mirrored() || k != platform.KeyArrowLeft && k != platform.KeyArrowRight {
		return k
	}
	swap := c.menuOpen()
	if n := c.shown.find(c.focus); n != nil && !swap {
		switch n.kind {
		case kSlider, kTabs, kSegments, kTabBar, kTree, kTreeItem, kFoldout, kSteps:
			swap = true
		case kSplit:
			swap = !n.on
		}
	}
	if !swap {
		return k
	}
	if k == platform.KeyArrowLeft {
		return platform.KeyArrowRight
	}
	return platform.KeyArrowLeft
}

// rtlScroll is where the text of a text box of the width w starts:
// right to left a text shorter than the box is on its right (a scroll
// below 0)
func (c *Ctx) rtlScroll(scroll, tw, w float64) float64 {
	if c.RTL() && tw < w-1 {
		return tw - w + 1
	}
	return scroll
}

// hintX is where the hint of an empty text box starts
func (c *Ctx) hintX(x0 float64, in image.Rectangle, hint string, f fontSpec) float64 {
	if c.mirrored() {
		return math.Max(float64(in.Min.X), float64(in.Max.X)-c.measure(hint, f)-1)
	}
	return x0
}

// rtlPopX is where a pop-up of the width w opens under its widget a:
// right to left at its right end
func (c *Ctx) rtlPopX(a *node, x, w int) int {
	if c.RTL() {
		return a.r.Max.X - w
	}
	return x
}

// rtlMenuX is where a menu of the width w opens right to left: under its
// title at its right end, left of the item of a submenu, left of the
// pointer
func (c *Ctx) rtlMenuX(t *tree, m *node, x, w int, win image.Rectangle) int {
	if !c.RTL() {
		return x
	}
	switch a := t.find(m.anchor); {
	case a != nil && a.kind == kMenuTitle:
		return a.r.Max.X - w
	case a != nil:
		x = a.r.Min.X + 2 - w
		if x < win.Min.X { // no room on the left: on the right of its menu
			if p := a.parent; p >= 0 {
				x = t.nodes[p].r.Max.X - 2
			}
		}
		return x
	}
	return c.menu.at.X - w
}

// --- painting mirrored ----------------------------------------------------

// rtlFlip mirrors what a widget paints around the middle of its box
type rtlFlip struct {
	a    float64         // twice the middle
	base image.Rectangle // the clip as the widget began
	keep image.Rectangle // drawn as it is, moved: an icon without a direction
}

// rtlPaint makes p mirror what the node i paints of itself (not its
// children); the function returned ends it
func (c *Ctx) rtlPaint(p *painter, i int32) func() {
	if !c.mirrored() || p.flip != nil {
		return func() {}
	}
	t := c.shown
	n := &t.nodes[i]
	switch n.kind {
	case kRoot, kTextBox, kEditor, kCanvas, kTable, kTableRow, kTableCell, kTableHead, kImage, kRich, kSplit, kColorArea,
		kGridView:
		return func() {}
	}
	for a := n.parent; a >= 0; a = t.nodes[a].parent {
		if rtlKeeps(t.nodes[a].kind) {
			return func() {}
		}
	}
	p.flip = &rtlFlip{a: float64(n.r.Min.X + n.r.Max.X), base: p.clip}
	return func() { p.flip = nil }
}

// rtlIcon keeps an icon drawn in r as it is (moved), unless it points
// somewhere: an arrow is mirrored
func (p *painter) rtlIcon(icon Icon, r image.Rectangle) func() {
	if p.flip == nil {
		return func() {}
	}
	switch icon {
	case IconLeft, IconRight, IconUndo, IconRedo, IconReply, IconForward, IconSend, IconList, IconText:
		return func() {}
	}
	return p.rtlKeep(r)
}

// rtlKeep keeps what is drawn in r as it is, moved where r is mirrored:
// a check mark
func (p *painter) rtlKeep(r image.Rectangle) func() {
	if p.flip == nil {
		return func() {}
	}
	was := p.flip.keep
	p.flip.keep = r
	return func() {
		if p.flip != nil {
			p.flip.keep = was
		}
	}
}

// flipItem mirrors the item, keeping texts readable
func (p *painter) flipItem(it *item) {
	f := p.flip
	a := f.a
	if !f.keep.Empty() { // moved, not mirrored
		dx := a - float64(f.keep.Max.X) - float64(f.keep.Min.X)
		it.r.x0 += dx
		it.r.x1 += dx
		if (it.op == opPath || it.op == opPathLine) && it.x != nil && it.x.path != nil {
			x := *it.x
			x.path = flipPath(it.x.path, func(v float64) float64 { return v + dx })
			it.x = &x
		}
	} else {
		switch it.op {
		case opText:
			w := p.c.measure(it.text, fontSpec{it.font, it.w})
			x := a - it.r.x0 - w
			x = math.Round(x*p.scale) / p.scale
			it.r.x0, it.r.x1 = x, x
			if hasRTL(it.text) && strongLevel(it.text, 1) == 0 {
				it.text = "\u200f" + it.text // a line of a right-to-left window: so is its direction
			}
		case opLine:
			it.r.x0, it.r.x1 = a-it.r.x0, a-it.r.x1
		case opGlyph:
			it.r.x0, it.r.x1 = a-it.r.x0-it.w, a-it.r.x0-it.w
		default:
			it.r.x0, it.r.x1 = a-it.r.x1, a-it.r.x0
			if it.x != nil {
				x := *it.x
				if x.path != nil {
					x.path = flipPath(x.path, func(v float64) float64 { return a - v })
				}
				if it.op == opGradient && x.across {
					it.col, x.col2 = x.col2, it.col
				}
				it.x = &x
			}
		}
	}
	if it.clip != f.base {
		ai := int(a)
		it.clip = flipX(it.clip, ai).Intersect(f.base)
	}
}

// flipPath is the path with its xs moved by f
func flipPath(q *Path, f func(float64) float64) *Path {
	r := &Path{ops: q.ops, pts: make([]float64, len(q.pts)), off: q.off}
	for k := 0; k+1 < len(q.pts); k += 2 {
		r.pts[k], r.pts[k+1] = f(q.pts[k]), q.pts[k+1] // where the canvas moved it already: off is only told
	}
	return r
}

// fallbackInTests lets the pictures of tests have the system's fonts for
// what the built-in ones lack (Hebrew, Arabic, Chinese): VGOUI_FALLBACK=1, to
// look at a window in those languages. The pictures then differ from
// machine to machine.
var fallbackInTests = os.Getenv("VGOUI_FALLBACK") == "1"

// rtlRich orders the pieces of each line of a RichText for the eye, when
// the line has a right-to-left word or the window is mirrored: the words
// of Hebrew go from the right, and the lines of a mirrored window are on
// its right. Each piece shows its own letters in their order already.
func (c *Ctx) rtlRich(n *node, v *richView, w int, rtl bool) {
	for from := 0; from < len(v.frags); {
		to := from
		for to < len(v.frags) && v.frags[to].y == v.frags[from].y {
			to++
		}
		line := v.frags[from:to]
		from = to
		some := rtl
		for _, f := range line {
			some = some || hasRTL(f.s)
		}
		if !some {
			continue
		}
		base := int8(0)
		if rtl {
			base = 1
		} else {
			base = strongLevel(line[0].s, 0)
			for _, f := range line {
				if lv := strongLevel(f.s, -1); lv >= 0 {
					base = lv
					break
				}
			}
		}
		levels := make([]int8, len(line))
		prev := base
		for k, f := range line {
			lv := strongLevel(f.s, prev)
			if lv == 0 && base == 1 {
				lv = 2 // a Latin word in a right-to-left line
			}
			levels[k], prev = lv, lv
		}
		x := line[0].x
		total := 0
		for _, f := range line {
			total += f.w
		}
		if rtl && w < 1<<19 {
			x = max(0, w-total)
		}
		order := visualOrder(levels)
		for _, k := range order {
			f := &line[k]
			f.x = x
			x += f.w
		}
		// a run of Latin words in a right-to-left line: the space after its
		// last word goes to its left, the run moves right by it
		if base == 1 {
			for j := 0; j < len(order); {
				e := j
				for e < len(order) && levels[order[e]]%2 == 0 {
					e++
				}
				if e > j {
					lastK := order[e-1] // the run keeps its order: the last word is at its right
					f := &line[lastK]
					if strings.HasSuffix(f.s, " ") {
						d := f.w - c.textWf(strings.TrimRight(f.s, " "), c.richFont(n, v.parts[f.part]))
						for q := j; q < e; q++ {
							line[order[q]].x += d
						}
					}
					j = e
				} else {
					j++
				}
			}
		}
	}
}

// strongLevel is 1 if the first letter of s with a direction is of a
// right-to-left script, 0 if it is of another, else none
func strongLevel(s string, none int8) int8 {
	for _, r := range s {
		switch {
		case rtlRune(r):
			return 1
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			return 0
		}
	}
	return none
}

// bidiMark tells whether r is an invisible mark of direction (LRM, RLM,
// the embeddings, the isolates): it is not drawn, and has no width
func bidiMark(r rune) bool {
	return r == 0x200e || r == 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0x061c
}
