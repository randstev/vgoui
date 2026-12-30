package ui

import (
	"image/color"
	"slices"
	"strconv"
)

// Docking: panels in groups of tabs, the groups in splits, which the user
// drags by their tabs to other groups and to the sides of them.

// DockZone is where a panel goes: into a group as a tab, or beside it
type DockZone uint8

// The zones
const (
	DockCenter DockZone = iota // into the group, as a tab
	DockLeft
	DockRight
	DockTop
	DockBottom
)

// DockNode is a node of a Dock's tree: a split of two (A and B) or a
// group of tabs. It is saved as JSON with the Dock.
type DockNode struct {
	ID int `json:"id"`

	// of a split
	Vertical bool      `json:"vertical,omitempty"` // A above B; else A left of B
	Frac     float64   `json:"frac,omitempty"`     // A's share
	A        *DockNode `json:"a,omitempty"`
	B        *DockNode `json:"b,omitempty"`

	// of a group
	Tabs []string `json:"tabs,omitempty"` // the names of its panels, in order
	Sel  string   `json:"sel,omitempty"`  // the one shown
	// Area is the kind of the group, which a group split from it by a drag
	// keeps: "editors". The last group of an area stays when its tabs are
	// gone (a Dock shows it with the panel "").
	Area string `json:"area,omitempty"`
}

// IsSplit tells whether the node is a split, not a group
func (n *DockNode) IsSplit() bool { return n.A != nil && n.B != nil }

// DockPlace is where a closed panel was, to open it there again
type DockPlace struct {
	Near  []string `json:"near,omitempty"`  // the other tabs of its group
	Area  string   `json:"area,omitempty"`  // of its group
	Next  string   `json:"next,omitempty"`  // a tab of what was beside it, when it was alone
	Zone  DockZone `json:"zone,omitempty"`  // on which side of that
	Whole bool     `json:"whole,omitempty"` // beside the whole dock
	Frac  float64  `json:"frac,omitempty"`  // its share then
}

// Dock is a layout of panels for Ctx.Dock: groups of tabs in splits. The
// user chooses tabs, drags them to another place in a group, into another
// group, to a side of a group (a new split) or of the whole dock, and
// moves the handles between groups. It lives in the program's data and is
// saved as JSON: json.Marshal(&dock), and json.Unmarshal of it at the next
// start (then Clean, if panels may have gone from the program).
type Dock struct {
	Root   *DockNode            `json:"root"`
	Active string               `json:"active,omitempty"` // the panel used last
	Recent []string             `json:"recent,omitempty"` // the panels used, the last first
	Gone   map[string]DockPlace `json:"gone,omitempty"`   // where the closed panels were

	// Tab tells how a panel's tab looks: its title, its icon, whether it is
	// changed or pinned; nil: the name is the title
	Tab func(name string) Tab `json:"-"`
	// Accept tells whether the panel may go into (or beside) a group of the
	// area ("" for beside the whole dock); nil: anywhere
	Accept func(name, area string) bool `json:"-"`
	// Menu records the items of the context menu of a panel's tab (as in
	// ContextMenu); nil: none
	Menu func(u *Ctx, name string) `json:"-"`
}

// DockResult is what the user did to a Dock
type DockResult struct {
	// Closed is the panel whose tab's cross was clicked, "" if none: the
	// program closes it by Remove, or asks first
	Closed string
	// Changed: a panel was moved, chosen or resized; the layout is worth
	// saving
	Changed bool
}

// --- The tree ---------------------------------------------------------------

// walk calls f for every node, a parent before its children; f's false
// stops it
func (n *DockNode) walk(parent *DockNode, f func(n, parent *DockNode) bool) bool {
	if n == nil {
		return true
	}
	if !f(n, parent) {
		return false
	}
	if n.IsSplit() {
		return n.A.walk(n, f) && n.B.walk(n, f)
	}
	return true
}

// groups are the groups of the dock, from the left and the top
func (d *Dock) groups() []*DockNode {
	var gs []*DockNode
	d.Root.walk(nil, func(n, _ *DockNode) bool {
		if !n.IsSplit() {
			gs = append(gs, n)
		}
		return true
	})
	return gs
}

// Group is the group that has the panel, nil if none
func (d *Dock) Group(name string) *DockNode {
	for _, g := range d.groups() {
		if slices.Contains(g.Tabs, name) {
			return g
		}
	}
	return nil
}

// Has tells whether the panel is in the dock
func (d *Dock) Has(name string) bool { return d.Group(name) != nil }

// Names are the panels in the dock
func (d *Dock) Names() []string {
	var all []string
	for _, g := range d.groups() {
		all = append(all, g.Tabs...)
	}
	return all
}

// Area is the area of the group that has the panel
func (d *Dock) Area(name string) string {
	if g := d.Group(name); g != nil {
		return g.Area
	}
	return ""
}

// Current is the panel shown in the group of the area used last: the
// editor the user works in. "" if the area has none.
func (d *Dock) Current(area string) string {
	for _, name := range d.Recent {
		if g := d.Group(name); g != nil && g.Area == area && g.Sel != "" {
			return g.Sel
		}
	}
	for _, g := range d.groups() {
		if g.Area == area && g.Sel != "" {
			return g.Sel
		}
	}
	return ""
}

func (d *Dock) nextID() int {
	id := 0
	d.Root.walk(nil, func(n, _ *DockNode) bool { id = max(id, n.ID); return true })
	return id + 1
}

func (d *Dock) byID(id int) (node, parent *DockNode) {
	d.Root.walk(nil, func(n, p *DockNode) bool {
		if n.ID == id {
			node, parent = n, p
			return false
		}
		return true
	})
	return
}

// use makes the panel the active one
func (d *Dock) use(name string) {
	if name == "" {
		return
	}
	d.Active = name
	if len(d.Recent) > 0 && d.Recent[0] == name {
		return
	}
	d.Recent = slices.DeleteFunc(d.Recent, func(s string) bool { return s == name })
	d.Recent = append([]string{name}, d.Recent[:min(len(d.Recent), 49)]...)
}

// Show chooses the panel in its group and makes it the active one; a
// panel not in the dock is added where it was before (see Add)
func (d *Dock) Show(name string) {
	d.fix()
	g := d.Group(name)
	if g == nil {
		d.Add(name, "")
		return
	}
	g.Sel = name
	d.use(name)
}

// Add puts the panel in the group that has the panel near, or else in a
// group of the area near, and shows it. With near "" (or neither found) it
// goes where it was when it was removed, else into the group of the
// active panel. A panel in the dock already is shown.
func (d *Dock) Add(name, near string) {
	d.fix()
	if d.Has(name) {
		d.Show(name)
		return
	}
	g := d.Group(near)
	if g == nil && near != "" {
		for _, x := range d.groups() {
			if x.Area == near {
				g = x
				break
			}
		}
	}
	if g == nil {
		if pl, ok := d.Gone[name]; ok && d.restore(name, pl) {
			return
		}
		g = d.Group(d.Active)
	}
	if g == nil {
		g = d.groups()[0]
	}
	d.insert(name, g, DockCenter, -1, 0)
}

// restore puts the panel back at its place
func (d *Dock) restore(name string, pl DockPlace) bool {
	for _, n := range pl.Near {
		if g := d.Group(n); g != nil {
			d.insert(name, g, DockCenter, slices.Index(g.Tabs, n)+1, 0)
			return true
		}
	}
	if pl.Area != "" {
		for _, g := range d.groups() {
			if g.Area == pl.Area && len(g.Tabs) == 0 {
				d.insert(name, g, DockCenter, -1, 0)
				return true
			}
		}
	}
	if pl.Whole {
		ng := &DockNode{ID: d.nextID(), Tabs: []string{name}, Sel: name, Area: pl.Area}
		d.wrap(d.Root, ng, pl.Zone, pl.Frac, true)
		d.use(name)
		return true
	}
	g := d.Group(pl.Next)
	if pl.Next == "" || g == nil {
		return false
	}
	d.insert(name, g, pl.Zone, -1, pl.Frac).Area = pl.Area
	return true
}

// Remove takes the panel out of the dock, remembering where it was for
// Add and Show; a group left empty goes, unless it is the last of its area
func (d *Dock) Remove(name string) bool {
	d.fix()
	g := d.Group(name)
	if g == nil {
		return false
	}
	pl := DockPlace{Area: g.Area}
	for _, t := range g.Tabs {
		if t != name {
			pl.Near = append(pl.Near, t)
		}
	}
	if len(g.Tabs) == 1 && !d.kept(g) {
		if _, p := d.byID(g.ID); p != nil {
			other, first := p.B, true
			if p.B.ID == g.ID {
				other, first = p.A, false
			}
			pl.Next = firstTab(other)
			pl.Whole = p == d.Root
			pl.Frac = p.Frac
			if !first {
				pl.Frac = 1 - p.Frac
			}
			switch {
			case p.Vertical && first:
				pl.Zone = DockTop
			case p.Vertical:
				pl.Zone = DockBottom
			case first:
				pl.Zone = DockLeft
			default:
				pl.Zone = DockRight
			}
		}
	}
	if d.Gone == nil {
		d.Gone = map[string]DockPlace{}
	}
	d.Gone[name] = pl
	d.take(name)
	return true
}

// firstTab is a tab of the node, the first found
func firstTab(n *DockNode) string {
	s := ""
	n.walk(nil, func(m, _ *DockNode) bool {
		if len(m.Tabs) > 0 {
			s = m.Tabs[0]
			return false
		}
		return true
	})
	return s
}

// kept tells whether the group stays when it is empty: the last of its area
func (d *Dock) kept(g *DockNode) bool {
	if g.ID == d.Root.ID {
		return true
	}
	if g.Area == "" {
		return false
	}
	for _, x := range d.groups() {
		if x.ID != g.ID && x.Area == g.Area {
			return false
		}
	}
	return true
}

// take removes the panel from its group, and the group if it is left
// empty and not kept
func (d *Dock) take(name string) {
	g := d.Group(name)
	if g == nil {
		return
	}
	k := slices.Index(g.Tabs, name)
	g.Tabs = slices.Delete(g.Tabs, k, k+1)
	if g.Sel == name {
		g.Sel = ""
		if len(g.Tabs) > 0 {
			g.Sel = g.Tabs[min(k, len(g.Tabs)-1)]
		}
	}
	if d.Active == name {
		d.Active = g.Sel
	}
	d.Recent = slices.DeleteFunc(d.Recent, func(s string) bool { return s == name })
	if len(g.Tabs) == 0 && !d.kept(g) {
		d.Root = d.detach(g)
	}
}

// detach takes the node out of the tree: its split gives way to the other
// side, which keeps its id. It returns the root.
func (d *Dock) detach(n *DockNode) *DockNode {
	_, p := d.byID(n.ID)
	if p == nil {
		return d.Root
	}
	other := p.A
	if p.A.ID == n.ID {
		other = p.B
	}
	*p = *other
	return d.Root
}

// wrap puts the new group g beside the node at, in at's place: a split of
// an id of its own, at's content keeping at's id
func (d *Dock) wrap(at, g *DockNode, z DockZone, frac float64, whole bool) {
	if frac <= 0 || frac >= 1 {
		frac = 0.5
		if whole {
			frac = 0.25
		}
	}
	moved := new(DockNode)
	*moved = *at
	*at = DockNode{ID: max(d.nextID(), g.ID+1), Vertical: z == DockTop || z == DockBottom}
	if z == DockLeft || z == DockTop {
		at.A, at.B, at.Frac = g, moved, frac
	} else {
		at.A, at.B, at.Frac = moved, g, 1-frac
	}
}

// insert puts the panel into the group g (at the tab index, -1 at the
// end) or beside it, in a new group which it returns
func (d *Dock) insert(name string, g *DockNode, z DockZone, index int, frac float64) *DockNode {
	if z == DockCenter {
		if index < 0 || index > len(g.Tabs) {
			index = len(g.Tabs)
		}
		g.Tabs = slices.Insert(g.Tabs, index, name)
		g.Sel = name
		d.use(name)
		return g
	}
	ng := &DockNode{ID: d.nextID(), Tabs: []string{name}, Sel: name, Area: g.Area}
	d.wrap(g, ng, z, frac, false)
	d.use(name)
	return ng
}

// Move puts the panel into the group that has the panel to (DockCenter)
// or beside that group, or beside the whole dock for to "": what a drag of
// its tab does
func (d *Dock) Move(name, to string, z DockZone) {
	d.fix()
	if to == name && z == DockCenter {
		return
	}
	src := d.Group(name)
	if src == nil {
		d.Add(name, to)
		if to == "" {
			return
		}
	}
	area := ""
	if src != nil {
		area = src.Area
	}
	if to == "" {
		d.take(name)
		ng := &DockNode{ID: d.nextID(), Tabs: []string{name}, Sel: name, Area: area}
		d.wrap(d.Root, ng, z, 0, true)
		d.use(name)
		return
	}
	g := d.Group(to)
	if g == nil || g == src && (z == DockCenter || len(g.Tabs) == 1) {
		return
	}
	gid := g.ID
	d.take(name)
	if g, _ = d.byID(gid); g == nil || g.IsSplit() {
		g = d.Group(to)
	}
	if g == nil {
		return
	}
	ng := d.insert(name, g, z, -1, 0)
	if z != DockCenter {
		ng.Area = area
	}
}

// moveTo is Move into the group of the id, at the tab index
func (d *Dock) moveTo(name string, gid int, z DockZone, index int, whole bool) {
	src := d.Group(name)
	if src == nil {
		return
	}
	area := src.Area
	if whole {
		d.take(name)
		ng := &DockNode{ID: d.nextID(), Tabs: []string{name}, Sel: name, Area: area}
		d.wrap(d.Root, ng, z, 0, true)
		d.use(name)
		return
	}
	g, _ := d.byID(gid)
	if g == nil || g.IsSplit() || g == src && (z != DockCenter && len(g.Tabs) == 1) {
		return
	}
	if g == src && z == DockCenter { // a place in its own group
		k := slices.Index(g.Tabs, name)
		g.Tabs = slices.Delete(g.Tabs, k, k+1)
		if index > k {
			index--
		}
		index = max(0, min(index, len(g.Tabs)))
		g.Tabs = slices.Insert(g.Tabs, index, name)
		g.Sel = name
		d.use(name)
		return
	}
	d.take(name)
	if g, _ = d.byID(gid); g == nil || g.IsSplit() {
		return // its group was the one that went
	}
	ng := d.insert(name, g, z, index, 0)
	if z != DockCenter {
		ng.Area = area
	}
}

// Clean takes out the panels the program no longer has: after a layout
// is read from a file
func (d *Dock) Clean(known func(name string) bool) {
	d.fix()
	for _, n := range d.Names() {
		if !known(n) {
			d.take(n)
		}
	}
	for n := range d.Gone {
		if !known(n) {
			delete(d.Gone, n)
		}
	}
}

// fix makes the tree whole: a root, ids of their own, no panel twice, a
// tab chosen in every group, pinned tabs first
func (d *Dock) fix() {
	if d.Root == nil {
		d.Root = &DockNode{ID: 1}
	}
	seen := map[int]bool{}
	names := map[string]bool{}
	next := d.nextID()
	d.Root.walk(nil, func(n, _ *DockNode) bool {
		if n.ID <= 0 || seen[n.ID] {
			n.ID = next
			next++
		}
		seen[n.ID] = true
		if n.A != nil && n.B == nil || n.A == nil && n.B != nil { // half a split
			one := n.A
			if one == nil {
				one = n.B
			}
			*n = *one
		}
		if n.IsSplit() {
			n.Tabs, n.Sel = nil, ""
			if !(n.Frac > 0 && n.Frac < 1) { // none given, or NaN
				n.Frac = 0.5
			}
			return true
		}
		n.Tabs = slices.DeleteFunc(n.Tabs, func(s string) bool {
			if names[s] || s == "" {
				return true
			}
			names[s] = true
			return false
		})
		if !slices.Contains(n.Tabs, n.Sel) {
			n.Sel = ""
			if len(n.Tabs) > 0 {
				n.Sel = n.Tabs[0]
			}
		}
		if d.Tab != nil {
			slices.SortStableFunc(n.Tabs, func(a, b string) int {
				pa, pb := d.Tab(a).Pinned, d.Tab(b).Pinned
				switch {
				case pa && !pb:
					return -1
				case pb && !pa:
					return 1
				}
				return 0
			})
		}
		return true
	})
	// a group left empty by a file of another version goes
	for again := true; again; {
		again = false
		for _, g := range d.groups() {
			if len(g.Tabs) == 0 && !d.kept(g) {
				d.Root = d.detach(g)
				again = true
				break
			}
		}
	}
}

// --- The widget ---------------------------------------------------------------

// dockDrop is where a tab dragged now would go
type dockDrop struct {
	name  string
	group int // the group's id; 0: none
	zone  DockZone
	index int  // in the group's strip; -1: in its body
	whole bool // beside the whole dock
}

type dockSeen struct {
	strip, body uint64
	area        string
}

type dockState struct {
	groups map[int]dockSeen // the groups shown last time, by their ids
	strips map[uint64]int   // their strips' ids: the group's id
	menu   string           // the tab of the open context menu
}

// dockEdge is how near the side of the whole dock a tab dropped goes beside it
const dockEdge = 14

// Dock shows the panels of d: each group of tabs a TabStrip over the
// panel chosen in it, which panel records (the panel "" is an empty group
// of an area: a welcome). The widgets of a panel keep their ids wherever
// it is docked. While a tab is dragged a shade shows where it would go.
func (c *Ctx) Dock(id string, d *Dock, panel func(name string)) DockResult {
	d.fix()
	var res DockResult
	if !c.nx.weightSet { // it takes the free space
		c.nx.weight, c.nx.weightSet = 1, true
	}
	if c.nx.align == AlignDefault {
		c.nx.align = AlignFill
	}
	nid := hashString(c.idOf(id), "#dock")
	outer := c.add(kStack, id, 0)
	c.rekey(outer, nid) // passive, of an id that stays: where it is is asked
	c.rec.nodes[outer].scope = nid
	st := state[dockState](c, nid)
	drop := c.dockDropAt(d, st, nid)
	if drop.name != "" && c.drag.landed {
		c.drag = dragging{}
		d.moveTo(drop.name, drop.group, drop.zone, drop.index, drop.whole)
		drop = dockDrop{}
		res.Changed = true
	}
	if c.ev.kind == evDown { // the group pressed is the active one
		for gid, s := range st.groups {
			if p := c.prev(s.strip); p != nil {
				if b := c.prev(s.body); b != nil && (c.ptr.In(p.r) || c.ptr.In(b.r)) {
					if g, _ := d.byID(gid); g != nil && g.Sel != "" && g.Sel != d.Active {
						d.use(g.Sel)
					}
				}
			}
		}
	}
	old := c.begin(outer)
	seen := map[int]dockSeen{}
	strips := map[uint64]int{}
	c.idStack = append(c.idStack, nid)
	c.dockNode(d, d.Root, st, &res, panel, drop, seen, strips, nid)
	if drop.whole {
		c.dockShade(drop.zone, 0.25)
	}
	c.PopID()
	c.end(old)
	st.groups, st.strips = seen, strips
	c.last, c.lastIdx = c.rec.nodes[outer].id, outer
	if res.Changed || res.Closed != "" {
		c.changed = true
	}
	return res
}

// dockNode records a node of the tree
func (c *Ctx) dockNode(d *Dock, n *DockNode, st *dockState, res *DockResult, panel func(string), drop dockDrop,
	seen map[int]dockSeen, strips map[uint64]int, nid uint64) {
	if n.IsSplit() {
		a, b := n.A, n.B
		key := "#split" + strconv.Itoa(n.ID)
		f := func(m *DockNode) func() {
			return func() { c.dockNode(d, m, st, res, panel, drop, seen, strips, nid) }
		}
		var moved bool
		if n.Vertical {
			moved = c.SplitV(key, &n.Frac, f(a), f(b))
		} else {
			moved = c.SplitH(key, &n.Frac, f(a), f(b))
		}
		res.Changed = res.Changed || moved
		return
	}
	g := n
	var s dockSeen
	s.area = g.Area
	c.Weight(1).Spacing(0).Col(func() {
		tabs := make([]Tab, len(g.Tabs))
		for k, name := range g.Tabs {
			tabs[k] = Tab{Title: name}
			if d.Tab != nil {
				tabs[k] = d.Tab(name)
			}
		}
		sel := slices.Index(g.Tabs, g.Sel)
		o := stripOpts{drop: -1, keys: len(g.Tabs) > 0 && g.Sel == d.Active}
		if drop.group == g.ID && drop.index >= 0 {
			o.drop = drop.index
		}
		c.PushID(g.ID)
		r, sid := c.tabStrip("#tabs", &sel, tabs, o)
		s.strip = sid
		strips[sid] = g.ID
		if r.Menu >= 0 {
			st.menu = g.Tabs[r.Menu]
		}
		if d.Menu != nil && slices.Contains(g.Tabs, st.menu) {
			c.ContextMenu("#tab", func() { d.Menu(c, st.menu) })
		}
		c.PopID()
		if r.Changed && sel >= 0 && sel < len(g.Tabs) {
			g.Sel = g.Tabs[sel]
			d.use(g.Sel)
			res.Changed = true
		}
		if r.From >= 0 {
			name := g.Tabs[r.From]
			g.Tabs = slices.Delete(g.Tabs, r.From, r.From+1)
			g.Tabs = slices.Insert(g.Tabs, r.To, name)
			res.Changed = true
		}
		if r.Closed >= 0 {
			res.Closed = g.Tabs[r.Closed]
		}
		c.Weight(1).Stack(func() {
			body := c.add(kCol, "#body", 0)
			c.rekey(body, hashString(nid, "body"+strconv.Itoa(g.ID)))
			bn := &c.rec.nodes[body]
			name := g.Sel
			bn.scope = hashString(nid, "panel:"+name) // the panel's ids are its own wherever it is
			s.body = bn.id
			o := c.begin(body)
			if name != "" || g.Area != "" {
				panel(name)
			}
			c.end(o)
			if drop.group == g.ID && drop.index < 0 {
				c.dockShade(drop.zone, 0.5)
			}
		})
	})
	seen[g.ID] = s
}

// dockShade shows where a dragged tab would go, over what is there
func (c *Ctx) dockShade(z DockZone, share float64) {
	th := &c.theme
	a := th.Accent
	look := WidgetStyle{Fill: color.NRGBA{a.R, a.G, a.B, 56}, Border: a, Radius: 4}
	shade := func() { c.Look(look).Col(func() {}) }
	switch z {
	case DockCenter:
		shade()
	case DockLeft, DockRight:
		c.Spacing(0).Row(func() {
			if z == DockRight {
				c.Weight(1 - share).Spacer()
			}
			c.Weight(share).Look(look).Col(func() {})
			if z == DockLeft {
				c.Weight(1 - share).Spacer()
			}
		})
	default:
		c.Spacing(0).Col(func() {
			if z == DockBottom {
				c.Weight(1 - share).Spacer()
			}
			c.Weight(share).Look(look).Row(func() {})
			if z == DockTop {
				c.Weight(1 - share).Spacer()
			}
		})
	}
}

// dockDropAt is where the tab being dragged would go, by what the user saw
func (c *Ctx) dockDropAt(d *Dock, st *dockState, nid uint64) dockDrop {
	if !c.drag.on {
		return dockDrop{}
	}
	td, ok := c.drag.payload.(TabDrag)
	if !ok {
		return dockDrop{}
	}
	srcID, ok := st.strips[td.src]
	if !ok {
		return dockDrop{}
	}
	src, _ := d.byID(srcID)
	if src == nil || td.Index < 0 || td.Index >= len(src.Tabs) {
		return dockDrop{}
	}
	name := src.Tabs[td.Index]
	accept := func(area string) bool { return d.Accept == nil || d.Accept(name, area) }
	pt := c.ptr
	// beside the whole dock: by its sides
	if whole := c.prev(nid); whole != nil && pt.In(whole.r) && len(d.groups()) > 1 && accept("") {
		r := whole.r
		z, near := DockLeft, pt.X-r.Min.X
		for _, e := range []struct {
			z DockZone
			d int
		}{{DockRight, r.Max.X - 1 - pt.X}, {DockTop, pt.Y - r.Min.Y}, {DockBottom, r.Max.Y - 1 - pt.Y}} {
			if e.d < near {
				z, near = e.z, e.d
			}
		}
		if near < dockEdge {
			return dockDrop{name: name, zone: z, index: -1, whole: true}
		}
	}
	for gid, s := range st.groups {
		g, _ := d.byID(gid)
		if g == nil || g.IsSplit() {
			continue
		}
		if sp := c.prev(s.strip); sp != nil && pt.In(sp.r) {
			if g == src || !accept(g.Area) {
				return dockDrop{} // its own strip moves it itself
			}
			v, _ := sp.ext.(*stripView)
			at := len(g.Tabs)
			if v != nil {
				if v.r != sp.r || len(v.full) != len(v.tabs) {
					c.stripLayout(v, sp.r)
				}
				at = v.dropAt(c.rtlPt(sp.r, pt))
			}
			return dockDrop{name: name, group: gid, zone: DockCenter, index: at}
		}
		b := c.prev(s.body)
		if b == nil || !pt.In(b.r) || !accept(g.Area) {
			continue
		}
		r := b.r
		fx := float64(pt.X-r.Min.X) / float64(max(r.Dx(), 1))
		fy := float64(pt.Y-r.Min.Y) / float64(max(r.Dy(), 1))
		z, near := DockCenter, 0.25
		for _, e := range []struct {
			z DockZone
			f float64
		}{{DockLeft, fx}, {DockRight, 1 - fx}, {DockTop, fy}, {DockBottom, 1 - fy}} {
			if e.f < near {
				z, near = e.z, e.f
			}
		}
		if g == src && (z == DockCenter || len(g.Tabs) == 1) {
			return dockDrop{}
		}
		return dockDrop{name: name, group: gid, zone: z, index: -1}
	}
	return dockDrop{}
}

// rekey gives the passive node i an id that stays from run to run
func (c *Ctx) rekey(i int32, id uint64) {
	n := &c.rec.nodes[i]
	if c.rec.byID[n.id] == i {
		delete(c.rec.byID, n.id)
	}
	n.id = id
	c.rec.byID[id] = i
	c.last = id
}
