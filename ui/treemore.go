package ui

import (
	"image"
	"image/color"
)

// Trailing puts a short text at the end of the next TreeItem, dim, or in
// the text's colour after Style(ui.Bold): the unread mails of a folder.
// Before a TreeItem Icon shows an icon before its label (in the colour of
// Color: a label's), and Style its font.
func (c *Ctx) Trailing(s string) *Ctx { c.nx.hint = s; return c }

// paintTreeLabel draws the icon, the label and the trailing text of a tree
// item from x
func (c *Ctx) paintTreeLabel(p *painter, n *node, x float64) {
	th := &c.theme
	r := n.r
	f := c.fontOf(n)
	if n.icon != IconNone {
		col := th.DimText
		if n.col.A > 0 {
			col = n.col
		}
		is := c.iconSz()
		y := r.Min.Y + (r.Dy()-is)/2
		drawIcon(p, n.icon, image.Rect(int(x), y, int(x)+is, y+is), col)
		x += float64(is + 6)
	}
	right := r.Max.X - 8
	if n.hint != "" {
		tf := f
		col := th.DimText
		if f.style&Bold != 0 {
			col = th.Text
		}
		w := c.measure(n.hint, tf)
		p.textF(float64(right)-w, center(r, c.lineHf(tf)), n.hint, col, tf)
		right -= int(w) + 8
	}
	p.textF(x, center(r, c.lineHf(f)), c.elide(n.text, right-int(x), f), th.Text, f)
}

// markDrop marks the widget DropTarget speaks of: it is lit while
// something is dragged over it
func (c *Ctx) markDrop() {
	if i := c.dragTarget(); i >= 0 {
		c.rec.nodes[i].flags |= fDrop
	}
}

// paintDropTarget lights a DropTarget under what is dragged
func (c *Ctx) paintDropTarget(p *painter, n *node) {
	if !c.drag.on || c.drag.landed || c.drag.src == n.id || !c.ptr.In(n.r) {
		return
	}
	a := c.theme.Accent
	p.fill(n.r, c.theme.Radius, color.NRGBA{a.R, a.G, a.B, 40})
	p.stroke(n.r, c.theme.Radius, 2, a)
}

// treeExtra is the room the icon and the trailing text of a tree item take
func treeExtra(c *Ctx, n *node) int {
	w := 0
	if n.icon != IconNone {
		w += 22
	}
	if n.hint != "" {
		w += c.textWf(n.hint, c.fontOf(n)) + 8
	}
	return w
}
