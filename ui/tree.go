package ui

import (
	"image"
	"image/color"
	"strings"
)

type kind uint8

const (
	kRoot kind = iota
	kCol
	kRow
	kGrid
	kScroll
	kSplit
	kPane // one side of a split
	kLabel
	kButton
	kCheck
	kRadio
	kSlider
	kTextBox
	kCombo
	kTabs
	kSeparator
	kSpacer
	kList
	kListRow
	kPopup
	kPopupItem
	kMenuBar
	kMenuTitle
	kMenu // an open menu, in the overlay
	kMenuItem
	kMenuSep
	kBackdrop // a modal dialog's shade over the window, in the overlay
	kDialog   // the dialog's panel
	kTooltip
	kEditor
	kTable
	kTableRow
	kTableCell
	kTree
	kTreeItem
	kCanvas
	kText // a paragraph wrapped to its width
	kProgress
	kImage
	kIconButton
	kSwitch
	kToggle   // a button that stays pressed
	kSegments // buttons joined in a row, one chosen
	kLink
	kIcon
	kGroup     // a box with a title
	kFoldout   // the title of a part that folds
	kToolbar   // a bar across the window
	kStatusBar // the one at its bottom
	kWrap      // a row that goes on below
	kSpinner
	kPopover
	kToast
	kDragLabel
	kTabBar
	kSwatch // a colour's button
	kColorArea
	kDay // of a calendar
	kTableHead
	kAvatar
	kBadge
	kRich  // a paragraph of parts
	kStack // children on top of each other
	// a VirtualView: only its rows in sight
	kVirtual
	kTabStrip
	kGridView
	kGridCell
	kGridHead
	kRating
	kSteps // the steps of a wizard (forms.go)
	// a widget of one's own (custom.go)
	kCustom
)

// box tells whether a Look of the container is a panel under its children:
// a fill, a border, rounded corners
func (k kind) box() bool { return k == kCol || k == kRow || k == kWrap || k == kGrid }

// containers lay out their children
func (k kind) container() bool {
	switch k {
	case kRoot, kCol, kRow, kGrid, kScroll, kSplit, kPane, kList, kListRow, kPopup, kTree,
		kMenuBar, kMenu, kBackdrop, kDialog, kGroup, kToolbar, kStatusBar, kWrap, kPopover, kStack, kVirtual:
		return true
	case kGridView, kGridCell, kGridHead:
		return true
	}
	return false
}

type flags uint16

const (
	fHover    flags = 1 << iota // takes the pointer: hover, press, click
	fFocus                      // takes the keyboard focus
	fWheel                      // takes the wheel
	fClip                       // its children are drawn and hit inside its box only
	fText                       // takes text input (the caret, the input method)
	fDisabled                   // shown dimmed, takes no input
	fTrack                      // follows the pointer: every move over it runs a pass
	fDrag                       // has a DragSource: an item of a DropIndex
	fDrop                       // a DropTarget: lit while something is dragged over it
)

// Align places a node across its parent's axis
type Align uint8

const (
	AlignDefault Align = iota // the widget's own choice
	AlignStart
	AlignCenter
	AlignEnd
	AlignFill
)

// node is one entry of a recorded tree. Nodes live in one slice per tree,
// linked by indices, and the slice is reused from run to run: after the
// first runs recording a view allocates nothing but the strings it formats.
type node struct {
	kind  kind
	flags flags
	id    uint64
	scope uint64 // the seed of the children's ids: the id of an interactive node, the parent's scope for a passive one

	parent, first, last, next int32

	key   string // what the id was made from (tests find nodes by it)
	text  string
	items []string // tabs, combo

	// Settings from the Next... calls
	weight     float64
	fixW, fixH int
	align      Align
	pad, gap   int

	// What the widget recorded for painting
	on      bool
	val     float64 // slider: 0..1; scroll, list: the offset
	ival    int     // tabs, combo: the selected index; list row: its index
	sel0    int     // text box: the selection's anchor and caret, bytes
	sel1    int
	content int // scroll, list: the height of the content
	cols    int
	weights []float64
	anchor  uint64  // popup: the widget it belongs to
	rowH    int     // list
	mnem    int     // menus: the byte of the mnemonic in text, -1 if none
	mkey    Key     // menus: the key of the mnemonic, 0 if none
	short   string  // menu item: the shortcut shown
	sub     bool    // menu item: opens a submenu; text box: a password
	check   bool    // menu item: has a check mark
	lo, hi  float64 // slider: its range
	fstyle  FontStyle
	fsize   float64 // 0: the theme's
	tip     string  // the tooltip of the widget
	icon    Icon
	col     color.NRGBA // zero: the theme's
	primary bool
	hint    string // text box: shown while it is empty
	cursor  Cursor // the pointer's look over it, 0: the widget's own
	depth   uint8  // of the id stack: rows of data are deeper than what is around them
	maxW    int    // MaxWidth: at most so wide
	look    *look
	ext     any // what a widget keeps for painting (editor, table)

	// Of forms (forms.go): the error shown of Invalid; Required, Mixed,
	// OnEnter...; AccessName, AccessDescription
	err  string
	mark marks
	acc  *accNames

	// Layout
	nw, nh int
	r      image.Rectangle
	out    bool            // overlay: shown in a window of its own (popout.go)
	inner  image.Rectangle // if set, the children are clipped to it (and hit in it)
}

// tree is a recorded view
type tree struct {
	nodes []node
	byID  map[uint64]int32
	rtl   bool // laid out right to left (rtl.go)
	// typing is what TextInput was told, the id 0 without it
	typing struct {
		id      uint64
		x, y, h float64 // the caret, from the corner of the node
	}
}

func (t *tree) reset() {
	t.nodes = t.nodes[:0]
	t.typing.id = 0
	if t.byID == nil {
		t.byID = map[uint64]int32{}
	}
	clear(t.byID)
}

func (t *tree) find(id uint64) *node {
	if i, ok := t.byID[id]; ok {
		return &t.nodes[i]
	}
	return nil
}

func (t *tree) children(i int32, f func(c int32)) {
	for c := t.nodes[i].first; c >= 0; c = t.nodes[c].next {
		f(c)
	}
}

const (
	rootMain    = 0
	rootOverlay = 1
)

// The ids: FNV-1a over the label, seeded by the id scope and the parent
const (
	fnvOffset = 14695981039346656037
	fnvPrime  = 1099511628211
)

func hashString(seed uint64, s string) uint64 {
	h := seed ^ fnvOffset
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= fnvPrime
	}
	return h
}

func mix(a, b uint64) uint64 {
	x := a ^ (b + 0x9E3779B97F4A7C15 + (a << 6) + (a >> 2))
	x ^= x >> 30
	x *= 0xBF58476D1CE4E5B9
	x ^= x >> 27
	x *= 0x94D049BB133111EB
	return x ^ x>>31
}

// splitLabel cuts "Text##key" into the shown text; the id hashes it all,
// so equal texts can have different ids
func splitLabel(label string) string {
	if i := strings.Index(label, "##"); i >= 0 {
		return label[:i]
	}
	return label
}

// next holds the settings of the next node
type next struct {
	weight     float64
	weightSet  bool
	fixW, fixH int
	align      Align
	pad, gap   int
	disabled   bool
	fstyle     FontStyle
	fsize      float64
	icon       Icon
	col        color.NRGBA
	primary    bool
	hint       string
	look       *WidgetStyle
	expand     int8 // TreeItem: 1 open, 2 closed at first
	maxW       int
	lines      [2]int // TextArea, Editor: the fewest and the most lines it grows between
	submit     bool   // TextArea: Enter submits
	check      bool   // Invalid was called: the field is validated (forms.go)
	err        string // Invalid: what is wrong
	mark       marks
	acc        *accNames // AccessName, AccessDescription (forms.go)
	multi      *ListSelection
}

func (n *next) clear() { *n = next{pad: -1, gap: -1} }

// passiveCount counts the passive nodes recorded in the scope of one
// PushID
type passiveCount struct{ top, n uint64 }

// passiveID is the id of a passive node: its kind and key, the id stack and
// how many passive nodes came before it in the scope of the last PushID.
// So a row of u.ID(key, ...) keeps the ids of its rows and columns when
// rows are added before it, as a scroll that keeps its place needs.
func (c *Ctx) passiveID(k kind, seed uint64, key string) uint64 {
	d := len(c.idStack) - 1
	for len(c.passive) <= d {
		c.passive = append(c.passive, passiveCount{})
	}
	pc := &c.passive[d]
	if top := c.idStack[d]; pc.top != top {
		*pc = passiveCount{top: top}
	}
	pc.n++
	id := mix(hashString(seed^uint64(k)<<56, key), pc.n)
	if _, dup := c.rec.byID[id]; dup || id == 0 { // a scope pushed twice: unique all the same
		c.passiveAll++
		id = mix(id, c.passiveAll|1<<63)
	}
	return id
}

// add records a node under the current parent and returns its index.
// Interactive nodes get their id from key, the id stack and the scope of
// the nearest interactive ancestor: rows and columns around a widget do
// not change its id. Passive nodes get an id that never collides with
// widgets and keeps no state; in the scope of a PushID it stays from run
// to run (see passiveID).
func (c *Ctx) add(k kind, key string, fl flags) int32 {
	if c.nx.check {
		return c.addChecked(k, key, fl) // forms.go
	}
	t := c.rec
	parent := c.cur
	pscope := t.nodes[parent].scope
	seed := mix(c.idStack[len(c.idStack)-1], pscope)
	var id uint64
	if fl&(fHover|fFocus|fWheel) != 0 {
		id = hashString(seed, key)
		if _, dup := t.byID[id]; dup {
			c.stats.DupIDs++
			if c.dupWarn != nil {
				c.dupWarn(key)
			}
			for n := uint64(1); ; n++ {
				if _, dup := t.byID[mix(id, n)]; !dup {
					id = mix(id, n)
					break
				}
			}
		}
	} else {
		id = c.passiveID(k, seed, key)
	}
	interactive := fl&(fHover|fFocus|fWheel) != 0
	if c.nx.disabled || t.nodes[parent].flags&fDisabled != 0 { // a disabled container disables its content
		fl = fl&^(fHover|fFocus|fWheel|fText|fTrack) | fDisabled
	}
	i := int32(len(t.nodes))
	t.nodes = append(t.nodes, node{
		kind: k, flags: fl, id: id, scope: pscope, key: key, parent: parent, first: -1, last: -1, next: -1,
		weight: c.nx.weight, fixW: c.nx.fixW, fixH: c.nx.fixH, align: c.nx.align, pad: c.nx.pad, gap: c.nx.gap,
		fstyle: c.nx.fstyle, fsize: c.nx.fsize, icon: c.nx.icon, col: c.nx.col, primary: c.nx.primary, hint: c.nx.hint, maxW: c.nx.maxW,
		depth: uint8(min(len(c.idStack), 255)), mark: c.nx.mark, acc: c.nx.acc,
	})
	if !c.nx.weightSet {
		t.nodes[i].weight = -1
	}
	if c.nx.look != nil {
		t.nodes[i].look = &look{style: c.nx.look}
	} else if parent == rootOverlay && c.themed != nil {
		t.nodes[i].look = c.themed // a pop-up of a part with a theme of its own
	}
	c.nx.clear()
	if interactive {
		t.nodes[i].scope = id
	}
	t.nodes[i].mnem = -1
	t.byID[id] = i
	p := &t.nodes[parent]
	if p.last >= 0 {
		t.nodes[p.last].next = i
	} else {
		p.first = i
	}
	p.last = i
	c.last = id
	c.lastIdx = i
	return i
}

// begin makes the node the parent of what follows; end goes back up
func (c *Ctx) begin(i int32) int32 {
	old := c.cur
	c.cur = i
	return old
}

func (c *Ctx) end(old int32) { c.cur = old }

// idOf is the id an interactive node of the key would get here; for the
// state of a widget made of others
func (c *Ctx) idOf(key string) uint64 {
	return hashString(mix(c.idStack[len(c.idStack)-1], c.rec.nodes[c.cur].scope), key)
}

// prev is the node of this id in the tree the user saw: its box is where
// the input of this pass happened
func (c *Ctx) prev(id uint64) *node { return c.shown.find(id) }

// stateEntry is the state of a widget kept between runs
type stateEntry struct {
	seen uint32
	v    any
}

// state returns the record of type T kept for the id, made on its first
// run; it is dropped after a run that does not ask for it
func state[T any](c *Ctx, id uint64) *T {
	if e, ok := c.states[id]; ok {
		e.seen = c.runs
		if v, ok := e.v.(*T); ok {
			return v
		}
		v := new(T)
		e.v = v
		return v
	}
	v := new(T)
	c.states[id] = &stateEntry{seen: c.runs, v: v}
	return v
}

func (c *Ctx) sweepStates() {
	for id, e := range c.states {
		if e.seen != c.runs {
			delete(c.states, id)
		}
	}
}
