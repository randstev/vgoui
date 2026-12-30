package ui

import (
	"image"
	"math"
	"runtime"
	"strconv"
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

// What a screen reader is told about the window: a tree of the widgets,
// without the rows and columns that only place them, made of the shown
// tree when somebody asks.

// accNode is a thing of the window
type accNode struct {
	platform.AccessNode
	parent uint64
	kids   []uint64
	ni     int32 // the node it was made of
	part   int   // of it: a tab; -1 the whole
}

type accTree struct {
	nodes map[uint64]*accNode
	order []uint64
	run   int64
	focus uint64
	says  int
}

// accWin is what the readers of one window know
type accWin struct {
	tree, old *accTree
	focused   uint64
}

func (c *Ctx) accWinOf(d *dialogWin) (*accWin, platform.Window) {
	if d != nil {
		return &d.acc, d.win
	}
	return &c.acc, c.win
}

// accTreeOf is the tree of the dialog's window; nil: of the main one
func (c *Ctx) accTreeOf(d *dialogWin) *accTree {
	aw, win := c.accWinOf(d)
	if t := aw.tree; t != nil && t.run == c.runNo.Load() && t.focus == c.focus {
		return t
	}
	t := &accTree{nodes: map[uint64]*accNode{}, run: c.runNo.Load(), focus: c.focus}
	root := &accNode{part: -1}
	root.Role, root.Name = platform.RoleWindow, c.title
	if d != nil {
		root.Name = d.title
	}
	w, h := win.Size()
	root.Bounds = image.Rect(0, 0, w, h)
	t.nodes[0] = root
	if len(c.shown.nodes) > rootOverlay {
		if d == nil {
			c.accKids(t, root, rootMain)
		}
		c.eachOverlay(c.shown, func(ch int32, h *host) {
			switch {
			case h.dlg != d:
			case d != nil && c.shown.nodes[ch].id == d.id:
				if f := c.shown.nodes[ch].first; f >= 0 {
					c.accKids(t, root, f)
				}
			default:
				c.accKid(t, root, ch)
			}
		})
		if d != nil {
			for id, n := range t.nodes {
				if id != 0 {
					n.Bounds = n.Bounds.Sub(d.org)
				}
			}
		}
	}
	if f := t.nodes[c.accFocus(t)]; f != nil {
		f.Focused, f.Focusable = true, true
	}
	aw.tree = t
	return t
}

func (t *accTree) add(parent *accNode, n *accNode) {
	if _, dup := t.nodes[n.ID]; dup || n.ID == 0 {
		return
	}
	n.parent = parent.ID
	parent.kids = append(parent.kids, n.ID)
	t.nodes[n.ID] = n
	t.order = append(t.order, n.ID)
}

func tri(on bool) platform.AccessTri {
	if on {
		return platform.AccessYes
	}
	return platform.AccessNo
}

func partID(id uint64, part int) uint64 { return mix(id, 0xACCE55<<8+uint64(part)) }

// accKids puts what is in the node i into parent
func (c *Ctx) accKids(t *accTree, parent *accNode, i int32) {
	c.shown.children(i, func(ch int32) { c.accKid(t, parent, ch) })
}

func (c *Ctx) accKid(t *accTree, parent *accNode, ch int32) {
	{
		a, ok := c.accOf(ch)
		if !ok {
			c.accKids(t, parent, ch)
			return
		}
		if a.Role == platform.RoleText && (parent.Role == platform.RoleListItem || parent.Role == platform.RoleCell) {
			return // it is the name of the row
		}
		t.add(parent, a)
		n := &c.shown.nodes[ch]
		switch n.kind {
		case kSteps:
			c.accSteps(t, a, ch) // steps.go
		case kCustom:
			c.accCustomParts(t, a, ch) // custom.go
		case kTabs, kTabBar, kSegments, kTabStrip:
			for j, s := range n.items {
				p := &accNode{ni: ch, part: j}
				p.ID, p.Role, p.Name, p.Invoke = partID(n.id, j), platform.RoleTabItem, s, true
				if n.kind == kSegments {
					p.Role = platform.RoleRadio
				}
				p.Selected = tri(j == n.ival)
				p.Disabled = a.Disabled
				p.Index, p.Count = j+1, len(n.items)
				p.Bounds = c.partBox(n, j)
				t.add(a, p)
			}
		}
		c.accKids(t, a, ch)
	}
}

// partBox is the box of a tab, a segment or a step, where it is shown
func (c *Ctx) partBox(n *node, j int) image.Rectangle { return c.rtlBox(n.r, c.partBoxLTR(n, j)) }

// partBoxLTR is the box as it is laid out, left to right
func (c *Ctx) partBoxLTR(n *node, j int) image.Rectangle {
	r := n.r
	switch n.kind {
	case kSteps:
		return stepBox(r, len(n.items), j)
	case kTabs:
		return c.tabsBox(r, n.items, j)
	case kTabBar:
		return c.tabBox(r, n.items, j)
	case kTabStrip:
		return c.stripPart(n, j)
	}
	k := len(n.items)
	return image.Rect(r.Min.X+r.Dx()*j/k, r.Min.Y, r.Min.X+r.Dx()*(j+1)/k, r.Max.Y)
}

// accOf is what the node is; false: it only places others
func (c *Ctx) accOf(i int32) (*accNode, bool) {
	n := &c.shown.nodes[i]
	a := &accNode{ni: i, part: -1}
	a.ID, a.Name, a.Bounds, a.Help = n.id, n.text, n.r, n.tip
	a.Disabled = n.flags&fDisabled != 0
	a.Focusable = n.flags&fFocus != 0
	button := func(r platform.AccessRole) {
		a.Role, a.Invoke = r, true
	}
	field := func(r platform.AccessRole) {
		a.Role, a.Value, a.HasValue = r, n.text, true
		a.Name = c.accLabel(i)
	}
	switch n.kind {
	case kLabel, kText, kToast, kRich, kBadge, kAvatar:
		if n.text == "" {
			return nil, false
		}
		a.Role = platform.RoleText
	case kButton:
		button(platform.RoleButton)
	case kIconButton:
		button(platform.RoleButton)
		if a.Name == "" {
			a.Name = n.tip
		}
		if a.Name == "" {
			a.Name = splitLabel(n.key)
		}
		if n.on {
			a.Checked = platform.AccessYes
		}
		if n.mark&mToggle != 0 { // an IconToggle that is off
			a.Checked = tri(n.on)
		}
	case kToggle:
		button(platform.RoleButton)
		a.Checked = tri(n.on)
	case kCheck, kSwitch:
		button(platform.RoleCheckBox)
		a.Checked = tri(n.on)
		if n.mark&mMixed != 0 {
			a.Checked = platform.AccessMixed
		}
	case kRadio:
		button(platform.RoleRadio)
		a.Selected = tri(n.on)
	case kLink:
		button(platform.RoleLink)
	case kFoldout:
		button(platform.RoleButton)
		a.Expanded = tri(n.on)
	case kSwatch:
		button(platform.RoleButton)
		a.Name = c.accLabel(i)
		a.Value, a.HasValue = hexOf(n.col), true
	case kDay:
		button(platform.RoleButton)
		a.Name = n.key
		a.Selected = tri(n.on)
	case kSlider:
		field(platform.RoleSlider)
		a.Range, a.Min, a.Max = true, n.lo, n.hi
		a.Num = n.lo + n.val*(n.hi-n.lo)
		a.Value = strconv.FormatFloat(a.Num, 'g', 6, 64)
		a.Editable = !a.Disabled
	case kTextBox:
		field(platform.RoleEdit)
		a.Editable = !a.Disabled
		a.Anchor, a.Caret = n.sel0, n.sel1
		if n.sub {
			a.Password = true
			if runtime.GOOS != "linux" { // there it is dots, as GTK has it: they are heard as they come
				a.Value, a.Anchor, a.Caret = "", 0, 0
			}
		}
	case kEditor:
		field(platform.RoleDocument)
		if v, ok := n.ext.(*editorView); ok {
			a.Editable = !v.readOnly && !a.Disabled
			if v.doc != nil {
				a.Value = v.doc.Text()
				a.Anchor, a.Caret = docOffset(a.Value, v.anchor), docOffset(a.Value, v.caret)
			}
		} else if v, ok := n.ext.(*richEditView); ok {
			c.accessRich(a, v)
		}
	case kCombo:
		field(platform.RoleComboBox)
		a.Expanded = tri(n.on)
	case kTabs, kTabBar, kTabStrip, kSteps:
		a.Role, a.Name = platform.RoleTab, splitLabel(n.key)
	case kSegments:
		a.Role, a.Name = platform.RoleGroup, c.accLabel(i)
	case kList:
		a.Role, a.Name = platform.RoleList, c.accLabel(i)
	case kListRow:
		a.Role, a.Name, a.Invoke = platform.RoleListItem, c.accText(i), true
		a.Selected = tri(n.on)
		a.Index = n.ival + 1
		if l := c.shown.nodes[n.parent]; l.rowH > 0 {
			a.Count = l.content / l.rowH
		}
	case kPopup:
		a.Role, a.Name = platform.RoleList, ""
	case kPopupItem:
		button(platform.RoleListItem)
		a.Selected = tri(n.on)
	case kMenuBar:
		a.Role = platform.RoleMenuBar
	case kMenuTitle:
		button(platform.RoleMenuItem)
		a.Expanded = tri(n.on)
	case kMenu:
		a.Role = platform.RoleMenu
	case kMenuItem:
		button(platform.RoleMenuItem)
		a.Shortcut = n.short
		if n.sub {
			a.Expanded = tri(len(c.menu.chain) > 0 && c.inChain(n.id))
		}
		if n.check {
			a.Checked = tri(n.val == 1)
		}
	case kDialog:
		a.Role = platform.RoleDialog
	case kPopover:
		a.Role, a.Name = platform.RoleGroup, splitLabel(n.key)
	case kTable:
		a.Role, a.Name = platform.RoleTable, c.accLabel(i)
	case kTableHead:
		button(platform.RoleHeader)
	case kTableRow:
		a.Role, a.Name, a.Invoke = platform.RoleRow, c.accText(i), true
		a.Selected = tri(n.on)
		a.Index = n.ival + 1
		if v, ok := c.shown.nodes[n.parent].ext.(*tableView); ok {
			a.Count = v.rows
		}
		if rv, ok := n.ext.(*rowView); ok {
			if rv.kind == rowGroup {
				a.Name = rv.label + " " + a.Name
			}
			if rv.branch || rv.kind == rowGroup {
				a.Expanded = tri(rv.open)
			}
			if v, ok := c.shown.nodes[n.parent].ext.(*tableView); ok && v.indented {
				a.Level = rv.depth + 1
			}
			if rv.check.Dx() > 0 {
				a.Checked = tri(rv.checked == 2)
			}
		}
	case kTableCell:
		a.Role, a.Name = platform.RoleCell, c.accText(i)
		if row := &c.shown.nodes[n.parent]; row.parent >= 0 {
			for ch := c.shown.nodes[row.parent].first; ch >= 0; ch = c.shown.nodes[ch].next {
				if h := &c.shown.nodes[ch]; h.kind == kTableHead && h.ival == n.ival {
					a.Help = h.text
				}
			}
		}
	case kGridView, kGridCell, kRating:
		c.accGrid(a, i)
	case kCustom:
		c.accCustom(a, i)
	case kTree:
		a.Role, a.Name = platform.RoleTree, c.accLabel(i)
	case kTreeItem:
		button(platform.RoleTreeItem)
		a.Selected, a.Level = tri(n.val == 1), n.ival+1
		if n.sub {
			a.Expanded = tri(n.on)
		}
	case kProgress:
		a.Role, a.Range, a.Max, a.Num = platform.RoleProgress, true, 100, math.Round(n.val*100)
		a.Name = c.accLabel(i)
		if n.on {
			a.Range = false
		}
	case kSpinner:
		a.Role = platform.RoleProgress
	case kImage:
		a.Role = platform.RoleImage
	case kCanvas:
		a.Role, a.Name = platform.RoleImage, splitLabel(n.key)
		if n.text != "" { // a chart's title, and what it shows
			a.Name = n.text
		}
		if n.hint != "" {
			a.Help = n.hint
		}
	case kGroup:
		a.Role = platform.RoleGroup
	case kToolbar:
		a.Role = platform.RoleToolBar
	case kStatusBar:
		a.Role = platform.RoleStatusBar
	default:
		return nil, false
	}
	if acc := c.accNamesOf(i); acc != nil { // AccessName, AccessDescription (forms.go)
		if acc.name != "" {
			a.Name = acc.name
		}
		if acc.desc != "" {
			a.Help = acc.desc
		}
	}
	if n.err != "" { // Invalid: the error is its description
		a.Invalid, a.Help = true, joinHelp(n.err, a.Help)
	}
	a.Required = n.mark&mRequired != 0
	return a, true
}

// docOffset is the byte of the place in the text of a document
func docOffset(text string, p Pos) int {
	at := 0
	for range p.Line {
		k := strings.IndexByte(text[at:], '\n')
		if k < 0 {
			return len(text)
		}
		at += k + 1
	}
	return min(at+p.Col, len(text))
}

func (c *Ctx) inChain(id uint64) bool {
	for _, m := range c.menu.chain {
		if m == id {
			return true
		}
	}
	return false
}

// accLabel is the name of a field: the label before it, its hint, its id
func (c *Ctx) accLabel(i int32) string {
	t := c.shown
	n := &t.nodes[i]
	for k := i; k > rootOverlay; k = t.nodes[k].parent {
		m := &t.nodes[k]
		prev := int32(-1)
		for ch := t.nodes[m.parent].first; ch >= 0 && ch != k; ch = t.nodes[ch].next {
			prev = ch
		}
		if prev >= 0 {
			if p := &t.nodes[prev]; p.kind == kLabel && p.text != "" {
				// "Name:" and "Name *" are read "Name": Required tells the star
				return strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(p.text), "*")), ":")
			}
			break
		}
		if p := t.nodes[m.parent].kind; p != kRow && p != kCol {
			break
		}
	}
	if n.hint != "" { // without a label the placeholder names it
		return n.hint
	}
	if p := &t.nodes[n.parent]; n.kind == kTextBox && n.key == "value" && p.kind == kRow && p.key != "" {
		return splitLabel(p.key) // of a Number
	}
	return splitLabel(n.key)
}

// accText is the text in a node
func (c *Ctx) accText(i int32) string {
	var parts []string
	var walk func(i int32)
	walk = func(i int32) {
		if s := c.shown.nodes[i].text; s != "" {
			parts = append(parts, s)
		}
		c.shown.children(i, walk)
	}
	walk(i)
	return strings.Join(parts, " ")
}

// accFocus is what a reader takes as having the focus: the row of a list,
// the item of an open menu
func (c *Ctx) accFocus(t *accTree) uint64 {
	if m := &c.menu; len(m.chain) > 0 {
		for lvl := min(len(m.chain), len(m.hl)) - 1; lvl >= 0; lvl-- {
			if id := m.hl[lvl]; id != 0 && t.nodes[id] != nil {
				return id
			}
		}
		if t.nodes[m.chain[0]] != nil {
			return m.chain[0]
		}
	}
	i, ok := c.shown.byID[c.focus]
	if !ok {
		return 0
	}
	n := &c.shown.nodes[i]
	res := n.id
	child := func(parent int32, want func(m *node) bool) {
		c.shown.children(parent, func(ch int32) {
			if m := &c.shown.nodes[ch]; want(m) {
				res = m.id
			}
		})
	}
	switch n.kind {
	case kList:
		child(i, func(m *node) bool { return m.kind == kListRow && m.on })
	case kGridView:
		if v, ok := n.ext.(*gridShown); ok {
			child(i, func(m *node) bool { return m.kind == kGridCell && m.ival == v.cursor })
		}
	case kTable:
		child(i, func(m *node) bool { return m.kind == kTableRow && m.sub })
	case kTree:
		child(i, func(m *node) bool { return m.kind == kTreeItem && m.val == 1 })
	case kTabs, kTabBar, kSegments, kTabStrip, kSteps:
		if n.ival >= 0 && n.ival < len(n.items) {
			res = partID(n.id, n.ival)
		}
	case kCustom:
		if id, ok := c.customFocus(n); ok {
			res = id
		}
	case kCombo, kTextBox:
		c.shown.children(rootOverlay, func(ch int32) {
			if p := &c.shown.nodes[ch]; p.kind == kPopup && p.anchor == n.id {
				child(ch, func(m *node) bool { return m.on })
			}
		})
	}
	if t.nodes[res] == nil {
		return 0
	}
	return res
}

// accessProvider answers the system's questions
type accessProvider struct {
	c *Ctx
	d *dialogWin // of its window; nil: the main
}

func (p accessProvider) tree() *accTree { return p.c.accTreeOf(p.d) }

func (p accessProvider) AccessNode(id uint64) (platform.AccessNode, bool) {
	n := p.tree().nodes[id]
	if n == nil || p.c.closed {
		return platform.AccessNode{}, false
	}
	a := n.AccessNode
	if z := p.c.zoom; z != 1 { // in the window's own pixels
		b := a.Bounds
		a.Bounds = rectF{float64(b.Min.X) * z, float64(b.Min.Y) * z, float64(b.Max.X) * z, float64(b.Max.Y) * z}.bounds()
	}
	return a, true
}

func (p accessProvider) AccessChildren(id uint64) []uint64 {
	if n := p.tree().nodes[id]; n != nil {
		return n.kids
	}
	return nil
}

func (p accessProvider) AccessParent(id uint64) uint64 {
	if n := p.tree().nodes[id]; n != nil {
		return n.parent
	}
	return 0
}

func (p accessProvider) AccessAt(x, y int) uint64 {
	t := p.tree()
	z := zoomWin{c: p.c}
	pt := image.Pt(z.in(x), z.in(y))
	var walk func(n *accNode) uint64
	walk = func(n *accNode) uint64 {
		for k := len(n.kids) - 1; k >= 0; k-- {
			if m := t.nodes[n.kids[k]]; pt.In(m.Bounds) {
				return walk(m)
			}
		}
		return n.ID
	}
	return walk(t.nodes[0])
}

func (p accessProvider) AccessFocus() uint64 {
	c := p.c
	return c.accFocus(p.tree())
}

func (p accessProvider) AccessDo(id uint64, a platform.AccessAction, text string) bool {
	c := p.c
	t := p.tree()
	n := t.nodes[id]
	if n == nil || c.closed || id == 0 {
		return false
	}
	nd := c.shown.nodes[n.ni]
	if a == platform.AccessScrollTo {
		c.scrollIntoView(nd.id)
		c.pass()
		return true
	}
	if n.Disabled || c.modal != 0 && !c.inOverlay(nd.id) {
		return false
	}
	switch a {
	case platform.AccessInvoke:
		c.accClick(n, nd.kind == kListRow || nd.kind == kTableRow || nd.kind == kTreeItem)
	case platform.AccessSelect:
		c.accClick(n, false)
	case platform.AccessSetFocus:
		switch nd.kind {
		case kListRow, kTableRow, kTreeItem:
			if n.Selected != platform.AccessYes {
				c.accClick(n, false)
			}
		default:
			f := c.focusableAt(nd.id)
			if f == 0 {
				return false
			}
			c.finishCompose()
			c.setFocus(f)
			c.scrollIntoView(f)
			c.pass()
		}
	case platform.AccessExpand, platform.AccessCollapse:
		if n.Expanded == platform.AccessNone {
			return false
		}
		want := a == platform.AccessExpand
		if want == (n.Expanded == platform.AccessYes) {
			return true
		}
		switch nd.kind {
		case kTreeItem:
			if e, ok := c.states[nd.id]; ok {
				if st, ok := e.v.(*treeItemState); ok {
					st.open = want
					c.pass()
				}
			}
		case kMenuTitle, kMenuItem:
			if want {
				c.accClick(n, false)
			} else {
				c.closeMenus()
				c.pass()
			}
		default:
			c.accClick(n, false)
		}
	case platform.AccessSetCaret:
		at, err := strconv.Atoi(text)
		if err != nil || !n.HasValue || at < 0 || at > len(n.Value) {
			return false
		}
		switch nd.kind {
		case kTextBox:
			e, ok := c.states[nd.id]
			if !ok || n.Password {
				return false
			}
			st, ok := e.v.(*textState)
			if !ok {
				return false
			}
			st.caret, st.anchor = at, at
		case kEditor:
			v, ok := nd.ext.(*editorView)
			if rv, rich := nd.ext.(*richEditView); rich {
				line := strings.Count(n.Value[:at], "\n")
				pos := Pos{line, at - 1 - strings.LastIndexByte(n.Value[:at], '\n')}
				rv.doc.Select(pos, pos)
				break
			}
			if !ok || v.doc == nil {
				return false
			}
			line := strings.Count(n.Value[:at], "\n")
			pos := Pos{line, at - 1 - strings.LastIndexByte(n.Value[:at], '\n')}
			v.doc.Select(pos, pos)
		default:
			return false
		}
		c.pass()
	case platform.AccessSetValue:
		if !n.Editable {
			return false
		}
		if nd.kind == kSlider || nd.kind == kCustom && n.Range {
			v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
			if err != nil || math.IsNaN(v) {
				return false
			}
			c.accSet, c.accSetTo = nd.id, v
			c.pass()
			c.accSet = 0
			return true
		}
		c.finishCompose()
		c.setFocus(nd.id)
		c.keyDown(platform.KeyA, Mods{Ctrl: runtime.GOOS != "darwin", Cmd: runtime.GOOS == "darwin"})
		if text == "" {
			c.keyDown(platform.KeyDelete, Mods{})
		}
		for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
			if r == '\n' {
				c.keyDown(platform.KeyEnter, Mods{})
			} else {
				c.char(r)
			}
		}
	default:
		return false
	}
	return true
}

// accClick is a click on the thing
func (c *Ctx) accClick(n *accNode, double bool) {
	id, part := c.shown.nodes[n.ni].id, n.part
	c.scrollIntoView(id)
	c.pass()
	nd := c.shown.find(id)
	if nd == nil {
		return
	}
	box := nd.r
	if part >= 0 && part < len(nd.items) {
		box = c.partBox(nd, part)
	} else if part >= 0 && nd.kind == kCustom {
		box = c.customPartBox(nd, part)
	}
	x, y := box.Min.X+box.Dx()/2, box.Min.Y+box.Dy()/2
	if nd.kind == kTreeItem { // beside the arrow
		x = box.Max.X - 2
	}
	if c.hit(x, y) != id {
		if nd.kind == kTableRow || nd.kind == kListRow || part >= 0 {
			return // a widget in the row is there
		}
		c.clicked = id // what covers it does not matter
		c.ev = event{}
		c.pass()
		return
	}
	at := c.ptr
	c.mouseMove(x, y)
	c.mouseDown(platform.MouseButtonLeft, x, y, false)
	if double {
		c.mouseDown(platform.MouseButtonLeft, x, y, true)
	}
	c.mouseUp(platform.MouseButtonLeft, x, y)
	if !c.closed {
		c.mouseMove(at.X, at.Y)
	}
}

// tellAccess tells the readers what changed since the last pass
func (c *Ctx) tellAccess() {
	if c.closed {
		return
	}
	c.tellAccessOf(nil)
	c.sayAll() // forms.go: Announce
	for _, d := range c.dialogWins {
		c.tellAccessOf(d)
	}
}

func (c *Ctx) tellAccessOf(d *dialogWin) {
	aw, win := c.accWinOf(d)
	if !win.AccessWanted() {
		aw.old = nil
		return
	}
	old, t := aw.old, c.accTreeOf(d)
	aw.old = t
	if old == t {
		return
	}
	if old == nil {
		// the first time: what had the focus may have lost it already
		aw.focused = c.accFocus(t)
		win.AccessChanged(platform.AccessTreeChanged, 0, "")
		win.AccessChanged(platform.AccessFocusChanged, aw.focused, "")
		return
	}
	same := len(old.order) == len(t.order)
	if same {
		for i, id := range t.order {
			if old.order[i] != id {
				same = false
				break
			}
		}
	}
	if !same {
		win.AccessChanged(platform.AccessTreeChanged, 0, "")
	}
	for _, id := range t.order {
		a, b := old.nodes[id], t.nodes[id]
		if a == nil {
			continue
		}
		if a.Name != b.Name {
			win.AccessChanged(platform.AccessNameChanged, id, b.Name)
		}
		if a.Value != b.Value || a.Num != b.Num {
			win.AccessChanged(platform.AccessValueChanged, id, b.Value)
		}
		if a.Checked != b.Checked {
			win.AccessChanged(platform.AccessCheckedChanged, id, "")
		}
		if a.Selected != b.Selected {
			switch b.Selected {
			case platform.AccessYes:
				win.AccessChanged(platform.AccessSelectedChanged, id, "")
			case platform.AccessNo:
				win.AccessChanged(platform.AccessUnselected, id, "")
			}
		}
		if a.Disabled != b.Disabled {
			win.AccessChanged(platform.AccessEnabledChanged, id, "")
		}
		if a.Expanded != b.Expanded {
			win.AccessChanged(platform.AccessExpandedChanged, id, "")
		}
		if a.Caret != b.Caret || a.Anchor != b.Anchor {
			win.AccessChanged(platform.AccessCaretChanged, id, "")
		}
	}
	if f := c.accFocus(t); f != aw.focused {
		aw.focused = f
		win.AccessChanged(platform.AccessFocusChanged, f, "")
	}
	if d != nil {
		return
	}
	for i := min(c.accSaid, len(c.toasts)); i < len(c.toasts); i++ {
		win.AccessChanged(platform.AccessSaid, 0, c.toasts[i].text)
	}
	c.accSaid = len(c.toasts)
}
