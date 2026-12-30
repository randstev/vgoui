package ui

import "image"

// Stack lays what f records on top of each other, the later above: a
// button over a feed, a mark over a picture. A child fills the stack, or
// with an Align of its own sits at its own size: AlignStart at the top
// left, AlignCenter in the middle, AlignEnd at the bottom right. What is
// above takes the pointer where it is; elsewhere what is below does.
func (c *Ctx) Stack(f func()) { c.container(kStack, f) }

func (c *Ctx) placeStackLayers(t *tree, n *node, in image.Rectangle) {
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		m := &t.nodes[ch]
		box := in
		switch m.align {
		case AlignStart, AlignCenter, AlignEnd:
			w, h := min(m.nw, in.Dx()), min(m.nh, in.Dy())
			x, y := in.Min.X, in.Min.Y
			switch m.align {
			case AlignCenter:
				x, y = x+(in.Dx()-w)/2, y+(in.Dy()-h)/2
			case AlignEnd:
				x, y = in.Max.X-w, in.Max.Y-h
			}
			box = image.Rect(x, y, x+w, y+h)
		}
		c.place(t, ch, box)
	}
}
