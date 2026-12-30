package ui

import (
	"image"
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

// Tab is a tab of a TabStrip or of a Dock
type Tab struct {
	Title  string
	Tip    string // shown when the pointer rests on it: a file's path
	Icon   Icon
	Dirty  bool // changed and not saved: a dot where the cross is
	Pinned bool // narrow, without a cross, never scrolled away; pinned tabs come first
	Italic bool // a preview, which the next one opened replaces
}

// TabStripResult is what the user did to a TabStrip
type TabStripResult struct {
	Changed bool // a tab was chosen: *sel
	// Closed is the tab whose cross was clicked, or that was clicked with
	// the middle button; -1: none. The program removes it.
	Closed int
	// From, To: the tab From was dragged to the place To (its index once
	// moved); From is -1 when none was. The program moves it.
	From, To int
	// Menu is the tab clicked with the right button, -1: none; for a
	// ContextMenu after the strip
	Menu int
}

// TabDrag is the payload of a tab dragged out of its TabStrip, for a
// DropTarget (a Dock takes it itself)
type TabDrag struct {
	Strip string // the id of the TabStrip
	Index int
	Title string
	src   uint64
}

type stripState struct {
	scroll   int
	lastSel  int
	lastW    int
	press    int // the tab pressed, +1
	cross    bool
	from     image.Point
	dragging bool
}

// stripView is what a TabStrip records for painting, and its layout
type stripView struct {
	tabs   []Tab
	sel    int
	scroll int
	drop   int // a mark before this tab: where what is dragged goes; -1 none
	drag   int // the tab dragged, -1 none
	more   bool

	r       image.Rectangle // what the boxes are of
	full    []image.Rectangle
	view    image.Rectangle // where the tabs that scroll are seen
	button  image.Rectangle // of the list of all the tabs; empty while they fit
	content int             // how wide the tabs that scroll are
	pinned  int             // how many come first pinned
}

// stripOpts are what a Dock tells its strips
type stripOpts struct {
	drop int  // a tab of another strip dragged over it: the mark
	keys bool // Ctrl+PageUp and Ctrl+PageDown turn its tabs
}

const stripMore = 26 // the width of the button of all the tabs

// TabStrip is a row of tabs of documents: *sel is the chosen one. Tabs too
// many for the width scroll (the wheel, the tab chosen comes into view) and
// a button at the end lists them all. The user closes a tab by its cross or
// the middle button, drags it to another place, and turns the tabs with
// Ctrl+PageUp and Ctrl+PageDown; the program does what the result says.
func (c *Ctx) TabStrip(id string, sel *int, tabs []Tab) TabStripResult {
	res, _ := c.tabStrip(id, sel, tabs, stripOpts{drop: -1, keys: true})
	return res
}

func (c *Ctx) tabStrip(id string, sel *int, tabs []Tab, o stripOpts) (TabStripResult, uint64) {
	i := c.add(kTabStrip, id, fHover|fFocus|fTrack|fWheel)
	nid := c.rec.nodes[i].id
	st := state[stripState](c, nid)
	res := TabStripResult{Closed: -1, From: -1, Menu: -1}
	old := *sel
	n := len(tabs)
	v := &stripView{tabs: tabs, drop: o.drop, drag: -1}
	moreID := hashString(nid, "#alltabs")
	if p := c.prev(nid); p != nil && n > 0 {
		pv := &stripView{tabs: tabs, scroll: st.scroll}
		c.stripLayout(pv, p.r)
		ptr := c.rtlPt(p.r, c.ptr) // the tabs are laid out left to right, and mirrored when shown
		at, onCross := pv.at(c, ptr)
		switch c.ev.kind {
		case evDown:
			switch {
			case !c.ptr.In(p.r):
			case c.ev.btn == platform.MouseButtonLeft && c.active == nid && ptr.In(pv.button):
				c.openRootMenu(moreID, false, false)
				b := c.rtlBox(p.r, pv.button)
				c.menu.at = image.Pt(b.Max.X, b.Max.Y)
			case at < 0:
			case c.ev.btn == platform.MouseButtonLeft && c.active == nid:
				st.press, st.cross, st.from, st.dragging = at+1, onCross, c.ptr, false
				if !onCross {
					*sel = at
				}
			case c.ev.btn == platform.MouseButtonMiddle && !tabs[at].Pinned:
				res.Closed = at
			case c.ev.btn == platform.MouseButtonRight:
				res.Menu = at
			}
		case evMove:
			if c.active == nid && st.press > 0 && !st.cross && st.press <= n {
				if d := c.ptr.Sub(st.from); !st.dragging && d.X*d.X+d.Y*d.Y > 25 {
					st.dragging = true
				}
				if st.dragging {
					k := st.press - 1
					c.drag = dragging{src: nid, on: true, from: st.from, label: tabs[k].Title,
						payload: TabDrag{Strip: id, Index: k, Title: tabs[k].Title, src: nid}}
					if pv.content > pv.view.Dx() && c.ptr.In(p.r) { // to the edge: it scrolls
						switch {
						case ptr.X < pv.view.Min.X+20 && ptr.X >= pv.view.Min.X:
							st.scroll -= 12
						case ptr.X > pv.view.Max.X-20 && ptr.X < pv.view.Max.X:
							st.scroll += 12
						}
					}
				}
			}
		case evUp:
			if c.ev.btn != platform.MouseButtonLeft {
				break
			}
			k := st.press - 1
			switch {
			case st.dragging && k >= 0 && k < n:
				if !c.ptr.In(p.r.Inset(-4)) {
					break // elsewhere: a DropTarget's, a Dock's
				}
				c.drag = dragging{} // taken here
				to := pv.dropAt(ptr)
				if tabs[k].Pinned {
					to = min(to, pv.pinned)
				} else {
					to = max(to, pv.pinned)
				}
				if to > k {
					to--
				}
				if to != k {
					res.From, res.To = k, to
					if *sel == k {
						*sel = to
					} else if *sel > k && *sel <= to {
						*sel--
					} else if *sel < k && *sel >= to {
						*sel++
					}
				}
			case c.clicked == nid && st.cross && at == k && onCross:
				res.Closed = k
			}
			st.press, st.dragging = 0, false
		case evWheel:
			if c.wheelTarget == nid && !c.ev.used && pv.content > pv.view.Dx() {
				dx, dy := c.wheelBy(40)
				st.scroll -= int(dx + dy)
				c.ev.used = true
			}
		}
		if c.hot == nid && at >= 0 {
			c.rec.nodes[i].tip = tabs[at].Tip
		}
		if st.dragging && c.active == nid {
			v.drag = st.press - 1
			if c.ptr.In(p.r.Inset(-4)) {
				v.drop = pv.dropAt(ptr)
			}
		}
		// the chosen tab comes into view when it changes, or the width does
		if *sel >= 0 && *sel < n && (*sel != st.lastSel || p.r.Dx() != st.lastW) && pv.view.Dx() > 0 {
			if b := pv.full[*sel]; *sel >= pv.pinned {
				switch {
				case b.Min.X < pv.view.Min.X:
					st.scroll -= pv.view.Min.X - b.Min.X
				case b.Max.X > pv.view.Max.X:
					st.scroll += min(b.Max.X-pv.view.Max.X, b.Min.X-pv.view.Min.X)
				}
			}
		}
		pv.scroll = st.scroll
		c.stripLayout(pv, p.r)
		st.scroll = pv.scroll // within its bounds
		st.lastW = p.r.Dx()
	}
	if c.active != nid && c.ev.kind != evUp {
		st.press, st.dragging = 0, false
	}
	if len(c.menu.chain) > 0 && c.menu.chain[0] == moreID {
		c.menuList(moreID, 0, func() {
			for k, t := range tabs {
				on := k == *sel
				label := strings.ReplaceAll(t.Title, "&", "&&")
				if t.Dirty {
					label += " •"
				}
				c.PushID(k)
				if c.MenuCheck(label, "", &on) {
					*sel = k
				}
				c.PopID()
			}
		})
	}
	c.arrowKeys(nid, sel, n)
	if o.keys && !c.capturing() {
		c.pageKeys(sel, n)
	}
	st.lastSel = *sel
	v.sel, v.scroll = *sel, st.scroll
	nd := &c.rec.nodes[i]
	nd.ext = v
	nd.ival = *sel
	nd.items = nd.items[:0]
	for _, t := range tabs {
		nd.items = append(nd.items, t.Title)
	}
	c.last, c.lastIdx = nid, i
	res.Changed = *sel != old
	if res.Changed || res.Closed >= 0 || res.From >= 0 {
		c.changed = true
	}
	return res, nid
}

// stripTabW is how wide a tab is
func (c *Ctx) stripTabW(t Tab) int {
	th := &c.theme
	w := 2*th.ControlPad + min(c.textWf(t.Title, c.stripFont(t)), 180)
	if t.Icon != IconNone {
		w += c.iconSz() + 4
	}
	if t.Pinned {
		return w + 16
	}
	return max(w+tabCross, 72)
}

func (c *Ctx) stripFont(t Tab) fontSpec {
	f := c.defaultFont()
	if t.Italic {
		f.style |= Italic
	}
	return f
}

// stripLayout places the tabs of v in r
func (c *Ctx) stripLayout(v *stripView, r image.Rectangle) {
	v.r = r
	v.full = v.full[:0]
	v.pinned = 0
	for v.pinned < len(v.tabs) && v.tabs[v.pinned].Pinned {
		v.pinned++
	}
	ws := make([]int, len(v.tabs))
	pw, rest := 0, 0
	for k, t := range v.tabs {
		ws[k] = c.stripTabW(t)
		if k < v.pinned {
			pw += ws[k]
		} else {
			rest += ws[k]
		}
	}
	v.content = rest
	v.view = image.Rect(r.Min.X+pw, r.Min.Y, r.Max.X, r.Max.Y)
	v.button = image.Rectangle{}
	if pw+rest > r.Dx() {
		v.button = image.Rect(r.Max.X-stripMore, r.Min.Y, r.Max.X, r.Max.Y-1)
		v.view.Max.X = v.button.Min.X
	}
	v.scroll = max(0, min(v.scroll, rest-v.view.Dx()))
	if v.button.Empty() {
		v.scroll = 0
	}
	x := r.Min.X
	for k := range v.tabs {
		if k == v.pinned {
			x = v.view.Min.X - v.scroll
		}
		v.full = append(v.full, image.Rect(x, r.Min.Y, x+ws[k], r.Max.Y))
		x += ws[k]
	}
}

// shown is the part of the tab k that is seen
func (v *stripView) shown(k int) image.Rectangle {
	if k < v.pinned {
		return v.full[k]
	}
	return v.full[k].Intersect(v.view)
}

// at is the tab at the point, and whether the point is on its cross
func (v *stripView) at(c *Ctx, pt image.Point) (int, bool) {
	if pt.In(v.button) {
		return -1, false
	}
	for k := range v.tabs {
		if b := v.shown(k); pt.In(b) {
			return k, !v.tabs[k].Pinned && pt.In(tabCrossBox(v.full[k])) && b.Dx() > 40
		}
	}
	return -1, false
}

// dropAt is where a tab dropped at the point goes: before the tab of the
// index returned (len: at the end)
func (v *stripView) dropAt(pt image.Point) int {
	for k := range v.tabs {
		b := v.full[k]
		if pt.X < (b.Min.X+b.Max.X)/2 && (k < v.pinned || pt.X >= v.view.Min.X || k == v.pinned) {
			return k
		}
	}
	return len(v.tabs)
}

// stripPart is the box of the tab named s in a shown strip, for the tests
// and screen readers
func (c *Ctx) stripPart(n *node, k int) image.Rectangle {
	v, ok := n.ext.(*stripView)
	if !ok || k < 0 || k >= len(v.tabs) {
		return image.Rectangle{}
	}
	if v.r != n.r || len(v.full) != len(v.tabs) {
		c.stripLayout(v, n.r)
	}
	return v.shown(k) // left to right: the callers mirror it
}

func (c *Ctx) measureTabStrip(n *node) {
	n.nw, n.nh = 120, c.theme.ControlHeight+4
}

func (c *Ctx) paintTabStrip(p *painter, n *node, hot, focused bool) {
	v, ok := n.ext.(*stripView)
	if !ok {
		return
	}
	th := &c.theme
	r := n.r
	c.stripLayout(v, r)
	ptr := c.rtlPt(r, c.ptr) // as the tabs are laid out: the painter mirrors them
	p.fill(r, 0, mixed(th.Control, th.Background, 0.5))
	p.fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), 0, th.Border)
	old := p.clip
	for k, t := range v.tabs {
		tb := v.full[k]
		vis := v.shown(k)
		if vis.Empty() {
			continue
		}
		p.clip = old.Intersect(vis)
		over := hot && ptr.In(vis) && !ptr.In(v.button)
		col := th.DimText
		switch {
		case k == v.sel:
			p.fill(tb, 0, th.Field)
			p.fill(image.Rect(tb.Min.X, tb.Min.Y, tb.Max.X, tb.Min.Y+2), 0, th.Accent)
			col = th.Text
		case over:
			p.fill(image.Rect(tb.Min.X, tb.Min.Y, tb.Max.X, tb.Max.Y-1), 0, th.ControlHover)
			col = th.Text
		}
		if k == v.drag {
			col = mixed(col, th.Background, 0.5)
		}
		p.fill(image.Rect(tb.Max.X-1, tb.Min.Y+5, tb.Max.X, tb.Max.Y-5), 0, th.Border)
		x := tb.Min.X + th.ControlPad
		if t.Icon != IconNone {
			is := c.iconSz()
			y := tb.Min.Y + (tb.Dy()-is)/2
			drawIcon(p, t.Icon, image.Rect(x, y, x+is, y+is), col)
			x += is + 4
		}
		end := tb.Max.X - th.ControlPad
		if !t.Pinned {
			end = tabCrossBox(tb).Min.X - 2
		} else {
			end -= 14
		}
		tr := image.Rect(x, tb.Min.Y, end, tb.Max.Y)
		f := c.stripFont(t)
		p.clip = old.Intersect(vis).Intersect(tr)
		p.textF(float64(tr.Min.X), center(tr, c.lineHf(f)), c.elide(t.Title, tr.Dx(), f), col, f)
		p.clip = old.Intersect(vis)
		cb := tabCrossBox(tb)
		switch {
		case t.Pinned:
			pr := image.Rect(tb.Max.X-th.ControlPad-12, tb.Min.Y+tb.Dy()/2-6, tb.Max.X-th.ControlPad, tb.Min.Y+tb.Dy()/2+6)
			drawIcon(p, IconPin, pr, th.DimText)
		case over:
			if ptr.In(cb) {
				p.fill(cb, th.Radius, th.ControlPressed)
			}
			drawIcon(p, IconClose, cb.Inset(2), col)
		case t.Dirty:
			m := image.Pt((cb.Min.X+cb.Max.X)/2, (cb.Min.Y+cb.Max.Y)/2)
			p.fill(image.Rect(m.X-4, m.Y-4, m.X+4, m.Y+4), 4, col)
		case k == v.sel:
			drawIcon(p, IconClose, cb.Inset(2), col)
		}
	}
	p.clip = old
	if v.drop >= 0 && v.drop <= len(v.tabs) {
		x := v.view.Max.X
		if v.drop < len(v.tabs) {
			x = v.full[v.drop].Min.X
		} else if len(v.full) > 0 {
			x = min(v.full[len(v.full)-1].Max.X, x)
		}
		x = max(r.Min.X+1, x)
		p.fill(image.Rect(x-1, r.Min.Y+2, x+2, r.Max.Y-2), 1, th.Accent)
	}
	if !v.button.Empty() {
		b := v.button
		p.fill(b, 0, mixed(th.Control, th.Background, 0.5))
		p.fill(image.Rect(b.Min.X, b.Min.Y+5, b.Min.X+1, b.Max.Y-5), 0, th.Border)
		if hot && ptr.In(b) {
			p.fill(b.Inset(3), th.Radius, th.ControlHover)
		}
		m := image.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
		drawIcon(p, IconDown, image.Rect(m.X-7, m.Y-7, m.X+7, m.Y+7), th.Text)
		// how far it is scrolled: a thin bar under the tabs
		if vw := v.view.Dx(); v.content > 0 && vw > 0 {
			x0 := v.view.Min.X + v.scroll*vw/v.content
			x1 := v.view.Min.X + (v.scroll+vw)*vw/v.content
			p.fill(image.Rect(x0, r.Max.Y-3, x1, r.Max.Y-1), 1, mixed(th.DimText, th.Background, 0.4))
		}
	}
	if focused && v.sel >= 0 && v.sel < len(v.tabs) {
		p.stroke(v.shown(v.sel).Inset(1), 0, 1, th.Accent)
	}
}
