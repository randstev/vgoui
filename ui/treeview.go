package ui

import (
	"image"

	"github.com/randstev/vgoui/internal/platform"
)

// A tree view: Tree is a scrolling box of TreeItems; an item's children are
// recorded by its function, which runs only while the item is open, so a
// big tree (a file system) is read as the user opens it. The library keeps
// which items are open; the program keeps the selection, the key of an
// item.

type treeItemState struct {
	open bool
	set  bool // the program's Expanded was applied
}

type treeCtx struct {
	id     uint64
	depth  int
	sel    *string
	act    string // the key of the item activated in this pass
	toggle string // the key of the item to open or close in this pass
	setTo  int    // 1 open, 2 close, 0 toggle
}

const treeIndent = 16

// Expanded sets whether the next TreeItem starts open, when it first appears
func (c *Ctx) Expanded(open bool) *Ctx {
	c.nx.expand = 2
	if open {
		c.nx.expand = 1
	}
	return c
}

// Tree shows the items f records in a box that scrolls; *sel is the key of
// the selected item. True when the selection changed.
func (c *Ctx) Tree(id string, sel *string, f func()) bool {
	i := c.add(kTree, id, fHover|fFocus|fWheel|fClip)
	nid := c.rec.nodes[i].id
	st := state[scrollState](c, nid)
	old := *sel
	saved := c.tree
	c.tree = &treeCtx{id: nid, sel: sel}
	p := c.prev(nid)
	var view image.Rectangle
	if p != nil {
		view = p.r.Inset(1)
		bar := c.barOf(view)
		c.scrollInput(nid, st, bar, p.content, float64(c.lineH()+c.rowPad()-2))
	}

	// the keys move in the items as they were shown
	if p != nil && c.focus == nid && c.ev.kind == evKey && !c.ev.used {
		var items []*node
		cur := -1
		for ch := p.first; ch >= 0; ch = c.shown.nodes[ch].next {
			m := &c.shown.nodes[ch]
			if m.kind == kTreeItem {
				if m.key == *sel {
					cur = len(items)
				}
				items = append(items, m)
			}
		}
		if len(items) > 0 {
			to := cur
			used := true
			page := max(view.Dy()/max(items[0].r.Dy(), 1)-1, 1)
			switch c.ev.key {
			case platform.KeyArrowUp:
				to = max(cur-1, 0)
			case platform.KeyArrowDown:
				to = min(cur+1, len(items)-1)
			case platform.KeyPageUp:
				to = max(cur-page, 0)
			case platform.KeyPageDown:
				to = min(cur+page, len(items)-1)
				if cur < 0 {
					to = 0
				}
			case platform.KeyHome:
				to = 0
			case platform.KeyEnd:
				to = len(items) - 1
			case platform.KeyArrowRight:
				if cur >= 0 && items[cur].sub {
					if !items[cur].on {
						c.tree.toggle, c.tree.setTo = items[cur].key, 1
					} else if cur+1 < len(items) && items[cur+1].ival > items[cur].ival {
						to = cur + 1
					}
				}
			case platform.KeyArrowLeft:
				if cur >= 0 {
					if items[cur].sub && items[cur].on {
						c.tree.toggle, c.tree.setTo = items[cur].key, 2
					} else {
						for k := cur - 1; k >= 0; k-- {
							if items[k].ival < items[cur].ival {
								to = k
								break
							}
						}
					}
				}
			case platform.KeyEnter:
				if cur >= 0 && noMods(c.ev.mods) {
					c.tree.act = items[cur].key
				}
			case platform.KeySpace:
				if cur >= 0 && items[cur].sub {
					c.tree.toggle = items[cur].key
				}
			default:
				used = false
			}
			if to < 0 {
				to = 0
			}
			if used && to != cur {
				*sel = items[to].key
				// into view
				r := items[to].r
				if r.Min.Y < view.Min.Y {
					st.off -= float64(view.Min.Y - r.Min.Y)
				} else if r.Max.Y > view.Max.Y {
					st.off += float64(r.Max.Y - view.Max.Y)
				}
				st.off = max(st.off, 0)
			}
			c.ev.used = used
		}
	}

	c.rec.nodes[i].val = st.off
	o := c.begin(i)
	f()
	c.end(o)
	c.tree = saved
	c.last = nid
	if *sel != old {
		c.changed = true
		return true
	}
	return false
}

// TreeItem records an item of the tree: children records its children
// (nil: a leaf), and runs only while the item is open. key identifies the
// item among its siblings (its open state follows it) and is what Tree's
// sel holds: for the selection, keys must differ in the whole tree (a
// path). True when the item
// is activated: a double click, or Enter.
func (c *Ctx) TreeItem(key, label string, children func()) bool {
	tc := c.tree
	if tc == nil {
		panic("ui: TreeItem outside a Tree")
	}
	expand := c.nx.expand
	i := c.add(kTreeItem, key, fHover)
	nid := c.rec.nodes[i].id
	st := state[treeItemState](c, nid)
	if !st.set {
		st.set = true
		st.open = expand == 1
	}
	activated := tc.act == key
	if tc.toggle == key && children != nil {
		switch tc.setTo {
		case 1:
			st.open = true
		case 2:
			st.open = false
		default:
			st.open = !st.open
		}
		c.changed = true
	}
	if p := c.prev(nid); p != nil && c.active == nid && c.ev.kind == evDown {
		arrowX := p.r.Min.X + 4 + tc.depth*treeIndent
		onArrow := c.ptrX(p.r) >= arrowX-2 && c.ptrX(p.r) < arrowX+treeIndent
		switch {
		case c.ev.dbl && onArrow: // the first press toggled already
		case c.ev.dbl:
			if children != nil {
				st.open = !st.open
			}
			activated = true
		case onArrow && children != nil:
			st.open = !st.open
		}
		if *tc.sel != key {
			*tc.sel = key
		}
		c.changed = true
	}
	if c.ev.kind == evDown && c.ev.btn == platform.MouseButtonRight && c.hot == nid {
		*tc.sel = key // a right press selects the item for its context menu
	}
	n := &c.rec.nodes[i]
	n.text = label
	n.ival = tc.depth
	n.sub = children != nil
	n.on = st.open && children != nil
	n.val = 0
	if *tc.sel == key {
		n.val = 1
	}
	if st.open && children != nil {
		tc.depth++
		c.idStack = append(c.idStack, nid) // the children's keys are their own under this item
		children()
		c.idStack = c.idStack[:len(c.idStack)-1]
		tc.depth--
	}
	c.last = nid
	if activated {
		c.changed = true
	}
	return activated
}

// paintTreeItem draws an item: the selection, the arrow, the label
func (c *Ctx) paintTreeItem(p *painter, n *node, hot bool, treeFocused bool) {
	th := &c.theme
	r := n.r
	if n.val == 1 {
		col := th.Selection
		if !treeFocused {
			col.A = col.A * 2 / 3
		}
		p.fill(r, 0, col)
	} else if hot {
		p.fill(r, 0, th.ControlHover)
	}
	x := float64(r.Min.X + 4 + n.ival*treeIndent)
	cy := float64(r.Min.Y) + float64(r.Dy())/2
	if n.sub {
		ax := x + treeIndent/2 - 1
		k := float64(c.iconSz()) / 16 // larger with the text
		if n.on {
			p.line(ax-4*k, cy-2*k, ax, cy+2*k, 1.5*k, th.DimText)
			p.line(ax, cy+2*k, ax+4*k, cy-2*k, 1.5*k, th.DimText)
		} else {
			p.line(ax-2*k, cy-4*k, ax+2*k, cy, 1.5*k, th.DimText)
			p.line(ax+2*k, cy, ax-2*k, cy+4*k, 1.5*k, th.DimText)
		}
	}
	c.paintTreeLabel(p, n, x+treeIndent+2)
}
