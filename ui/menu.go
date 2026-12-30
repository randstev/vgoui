package ui

import (
	"image"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/randstev/vgoui/internal/platform"
)

// Menus are recorded like everything else: a bar with titles in the main
// tree, and each open menu as a list in the overlay, anchored to its title,
// to its submenu item, or to the pointer for a context menu.
//
// The open menus are a chain: [0] is a title of the bar or a context
// menu, each next one a submenu item of the menu before it. While a menu
// is open, the keys go to the deepest one only, matched against the menu
// the user saw (the shown tree).

// menus is the state of the open menus
type menus struct {
	chain   []uint64 // the open menus
	fromBar bool     // chain[0] is a title of the bar
	hl      [8]uint64
	hlFirst int         // the level whose first item gets the highlight in the next run, -1 none
	pick    uint64      // the item chosen by a key, taken by the item in this pass
	kbd     bool        // operated from the keyboard: the mnemonics are underlined
	at      image.Point // where the context menu opens
	level   int         // while recording: the level of the menu being recorded, -1 outside
	inBar   bool
	native  bool // recording the system's bar (nativemenu.go)
}

// parseMnemonic takes the & marks out of a label: "&File" is "File" with
// the mnemonic F; "&&" is a literal "&"
func parseMnemonic(label string) (text string, at int, key Key) {
	label = splitLabel(label)
	if !strings.Contains(label, "&") {
		return label, -1, 0
	}
	var b strings.Builder
	at = -1
	for i := 0; i < len(label); i++ {
		if label[i] == '&' && i+1 < len(label) {
			i++
			if label[i] != '&' && at < 0 {
				at = b.Len()
				r, _ := utf8.DecodeRuneInString(label[i:])
				switch {
				case r >= 'a' && r <= 'z':
					key = Key(r - 'a' + 'A')
				case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
					key = Key(r)
				}
			}
		}
		b.WriteByte(label[i])
	}
	return b.String(), at, key
}

func (c *Ctx) setMenuText(i int32, label string) {
	n := &c.rec.nodes[i]
	n.text, n.mnem, n.mkey = parseMnemonic(label)
}

// keysAllowed is false while recording behind a modal dialog
func (c *Ctx) keysAllowed() bool { return c.recLevel >= c.modalLevel }

func (c *Ctx) menuOpen() bool { return len(c.menu.chain) > 0 }

// openRootMenu opens a title of the bar or a context menu
func (c *Ctx) openRootMenu(id uint64, fromBar, kbd bool) {
	c.menu.chain = append(c.menu.chain[:0], id)
	c.menu.fromBar = fromBar
	c.menu.hl = [8]uint64{}
	c.menu.kbd = kbd
	c.menu.hlFirst = -1
	if kbd {
		c.menu.hlFirst = 0
	}
	c.popup = 0
	c.again = true // another menu may have been recorded as open before it
}

// closeMenus closes every open menu
func (c *Ctx) closeMenus() {
	if c.menuOpen() {
		c.menu.chain = c.menu.chain[:0]
		c.menu.kbd = false
		c.again = true
	}
}

// MenuBar records the bar of menus; put it first in view: it lies across
// the top of the window, the rest below it
func (c *Ctx) MenuBar(f func()) {
	if c.useNativeBar() {
		c.nativeBar(f)
		return
	}
	i := c.add(kMenuBar, "", 0)
	old := c.begin(i)
	lvl, bar := c.menu.level, c.menu.inBar
	c.menu.level, c.menu.inBar = -1, true
	f()
	c.menu.level, c.menu.inBar = lvl, bar
	c.end(old)
	// F10 opens the first menu
	if c.ev.kind == evKey && !c.ev.used && c.ev.key == platform.KeyF10 && noMods(c.ev.mods) && !c.ev.mods.Shift &&
		c.keysAllowed() && !c.menuOpen() {
		for ch := c.rec.nodes[i].first; ch >= 0; ch = c.rec.nodes[ch].next {
			if m := &c.rec.nodes[ch]; m.kind == kMenuTitle && m.flags&fDisabled == 0 {
				c.openRootMenu(m.id, true, true)
				c.ev.used = true
				c.again = true
				break
			}
		}
	}
}

// Menu is a title of the menu bar, or (inside a menu) an item that opens
// a submenu; f records the items while it is open. True while it is open.
// An & in the label marks the mnemonic: Alt with it opens a title, the
// letter alone chooses an item of an open menu.
func (c *Ctx) Menu(label string, f func()) bool {
	if c.menu.level < 0 {
		return c.menuTitle(label, f)
	}
	lvl := c.menu.level
	i := c.add(kMenuItem, label, fHover)
	c.setMenuText(i, label)
	n := &c.rec.nodes[i]
	n.sub = true
	id := n.id
	if c.menu.native {
		c.menuListIn(i, id, lvl+1, f)
		return false
	}
	if lvl+1 >= len(c.menu.hl) { // too deep: no room for a menu more
		n.flags = n.flags&^fHover | fDisabled
	}
	c.firstHighlight(lvl, n)
	ch := &c.menu.chain
	if c.hoverMoved && c.hot == id && n.flags&fDisabled == 0 {
		if c.menu.hl[lvl] != id || len(*ch) <= lvl+1 || (*ch)[lvl+1] != id {
			c.again = true // the item and the submenu before it are recorded already
		}
		*ch = append((*ch)[:lvl+1], id)
		c.menu.hl[lvl] = id
		c.menu.hl[min(lvl+1, len(c.menu.hl)-1)] = 0
	}
	if c.clicked == id && n.flags&fDisabled == 0 && !(len(*ch) > lvl+1 && (*ch)[lvl+1] == id) {
		c.again = true
		*ch = append((*ch)[:lvl+1], id)
	}
	c.rec.nodes[i].on = c.menu.hl[lvl] == id
	open := len(*ch) > lvl+1 && (*ch)[lvl+1] == id
	if open {
		c.menuList(id, lvl+1, f)
	}
	return open
}

func (c *Ctx) menuTitle(label string, f func()) bool {
	i := c.add(kMenuTitle, label, fHover)
	c.setMenuText(i, label)
	n := &c.rec.nodes[i]
	id, mkey, disabled := n.id, n.mkey, n.flags&fDisabled != 0
	if c.menu.native {
		c.menuListIn(i, id, 0, f)
		return false
	}
	ch := c.menu.chain
	open := len(ch) > 0 && ch[0] == id
	switch {
	case disabled:
	case c.active == id && c.ev.kind == evDown && c.ev.btn == platform.MouseButtonLeft:
		if open {
			c.closeMenus()
		} else {
			c.openRootMenu(id, true, false)
		}
		open = !open
	case !open && c.hoverMoved && c.hot == id && len(ch) > 0 && c.menu.fromBar:
		c.openRootMenu(id, true, c.menu.kbd) // moving along the bar switches menus
		open = true
	case mkey != 0 && c.ev.kind == evKey && !c.ev.used && c.ev.mods.Alt && !c.ev.mods.Ctrl && !c.ev.mods.Cmd &&
		c.ev.key == mkey && c.keysAllowed() && !c.optionTypes():
		c.openRootMenu(id, true, true)
		c.ev.used = true
		open = true
	}
	c.rec.nodes[i].on = open
	if open {
		c.menuList(id, 0, f)
	}
	return open
}

// menuList records an open menu into the overlay
func (c *Ctx) menuList(anchor uint64, level int, f func()) {
	c.menuListIn(rootOverlay, anchor, level, f)
}

// menuListIn records a menu under the node: the overlay, or of the
// system's bar its title
func (c *Ctx) menuListIn(parent int32, anchor uint64, level int, f func()) {
	old := c.begin(parent)
	c.idStack = append(c.idStack, anchor)
	p := c.add(kMenu, "#menu", fHover|fClip)
	n := &c.rec.nodes[p]
	n.anchor, n.ival, n.pad = anchor, level, 4
	c.begin(p)
	lvl, bar := c.menu.level, c.menu.inBar
	c.menu.level, c.menu.inBar = level, false
	f()
	c.menu.level, c.menu.inBar = lvl, bar
	c.PopID()
	c.end(old)
}

func (c *Ctx) firstHighlight(lvl int, n *node) {
	if c.menu.hlFirst == lvl && lvl < len(c.menu.hl) && c.menu.hl[lvl] == 0 && n.flags&fDisabled == 0 {
		c.menu.hl[lvl] = n.id
	}
}

// optionTypes: on a Mac Alt (Option) with a letter types a character, which
// is what it is for while a text has the focus
func (c *Ctx) optionTypes() bool { return runtime.GOOS == "darwin" && (c.focusText || c.ownText != 0) }

// shownShortcut is a shortcut as it is shown: on a Mac "Ctrl+" is Cmd, but
// where the system has Cmd with that key for itself
func shownShortcut(s string) string {
	if runtime.GOOS != "darwin" {
		return s
	}
	switch s {
	case "Alt+F4":
		return "Cmd+Q"
	case "Ctrl+Tab", "Ctrl+Shift+Tab", "Ctrl+Space", "Ctrl+H":
		return s
	}
	return strings.ReplaceAll(s, "Ctrl+", "Cmd+")
}

// menuItem records an item of an open menu; true when it was chosen
func (c *Ctx) menuItem(label, shortcut string) (int32, bool) {
	shortcut = shownShortcut(shortcut)
	lvl := c.menu.level
	if lvl < 0 { // outside a menu: a button would be odd; record nothing
		return -1, false
	}
	i := c.add(kMenuItem, label, fHover)
	c.setMenuText(i, label)
	n := &c.rec.nodes[i]
	n.short = shortcut
	id := n.id
	if c.menu.native && lvl >= len(c.menu.hl) { // the system's bar shows menus of any depth
		picked := n.flags&fDisabled == 0 && c.menu.pick == id
		if picked {
			c.menu.pick = 0
			c.changed = true
		}
		return i, picked
	}
	c.firstHighlight(lvl, n)
	if c.hoverMoved && c.hot == id && n.flags&fDisabled == 0 {
		if c.menu.hl[lvl] != id {
			c.menu.hl[lvl] = id
			c.again = true // the item before it is recorded as highlighted
		}
		if len(c.menu.chain) > lvl+1 { // a deeper menu of another item closes
			c.menu.chain = c.menu.chain[:lvl+1]
			c.again = true
		}
	}
	n.on = c.menu.hl[lvl] == id
	picked := n.flags&fDisabled == 0 && (c.clicked == id || c.menu.pick == id)
	if picked && c.menu.native {
		c.menu.pick = 0
		c.changed = true
	} else if picked {
		c.closeMenus()
		c.changed = true
	}
	return i, picked
}

// MenuItem is an item of an open menu; true when it was chosen. The
// shortcut is only shown ("Ctrl+" as Cmd on a Mac): handle the key with
// Shortcut.
func (c *Ctx) MenuItem(label, shortcut string) bool {
	_, picked := c.menuItem(label, shortcut)
	return picked
}

// MenuCheck is an item with a check mark that toggles *v
func (c *Ctx) MenuCheck(label, shortcut string, v *bool) bool {
	i, picked := c.menuItem(label, shortcut)
	if picked {
		*v = !*v
	}
	if i >= 0 {
		c.rec.nodes[i].val, c.rec.nodes[i].check = 0, true
		if *v {
			c.rec.nodes[i].val = 1
		}
	}
	return picked
}

// MenuSeparator is a line between the items of a menu
func (c *Ctx) MenuSeparator() { c.add(kMenuSep, "", 0) }

type editAction int

const (
	editNone editAction = iota
	editUndo
	editRedo
	editCut
	editCopy
	editPaste
	editDelete
	editSelectAll
)

// editMenu is the context menu of the text widget just added: what the
// user picked from it
func (c *Ctx) editMenu(canUndo, canRedo, sel, editable, secret bool) editAction {
	act := editNone
	c.ContextMenu("#edit", func() {
		if editable {
			if c.Enabled(canUndo).MenuItem(texts.Undo, "Ctrl+Z") {
				act = editUndo
			}
			if c.Enabled(canRedo).MenuItem(texts.Redo, "Ctrl+Y") {
				act = editRedo
			}
			c.MenuSeparator()
			if c.Enabled(sel && !secret).MenuItem(texts.Cut, "Ctrl+X") {
				act = editCut
			}
		}
		if c.Enabled(sel && !secret).MenuItem(texts.Copy, "Ctrl+C") {
			act = editCopy
		}
		if editable {
			if c.MenuItem(texts.Paste, "Ctrl+V") {
				act = editPaste
			}
			if c.Enabled(sel).MenuItem(texts.Delete, "Del") {
				act = editDelete
			}
		}
		c.MenuSeparator()
		if c.MenuItem(texts.SelectAll, "Ctrl+A") {
			act = editSelectAll
		}
	})
	return act
}

// ContextMenu opens a menu at the pointer on a right press on the widget
// just added (or with the Menu key or Shift+F10 while it has the focus);
// f records the items. True while it is open.
func (c *Ctx) ContextMenu(id string, f func()) bool {
	target := c.last
	if target == 0 {
		return false
	}
	cid := hashString(target, "#context:"+id)
	if n := &c.rec.nodes[c.lastIdx]; n.id == target && n.flags&(fHover|fFocus|fWheel) == 0 {
		// a row or a bubble: its id is its place, which what comes before
		// it in its scope may change while the menu is open; the menu is
		// the scope's
		cid = hashString(mix(c.idStack[len(c.idStack)-1], n.scope), "#context:"+id)
	}
	ch := c.menu.chain
	open := len(ch) > 0 && ch[0] == cid
	if !open && c.keysAllowed() {
		p := c.prev(target)
		switch {
		case p != nil && c.ev.kind == evDown && c.ev.btn == platform.MouseButtonRight && !c.ev.used && c.ptr.In(p.r):
			c.openRootMenu(cid, false, false)
			c.menu.at = c.ptr
			c.ev.used, open = true, true
		case p != nil && c.focus == target && c.ev.kind == evKey && !c.ev.used &&
			(c.ev.key == platform.KeyContextMenu || c.ev.key == platform.KeyF10 && c.ev.mods.Shift):
			c.openRootMenu(cid, false, true)
			c.menu.at = image.Pt(p.r.Min.X+4, p.r.Max.Y)
			c.ev.used, open = true, true
		}
	}
	if open {
		c.menuList(cid, 0, f)
	}
	return open
}

// --- Keys while a menu is open -------------------------------------------------

// menuKey handles a key while a menu is open, against the menus the user
// sees; the widgets get no keys meanwhile
func (c *Ctx) menuKey(k Key, mods Mods) {
	t := c.shown
	m := &c.menu
	m.kbd = true
	lvl := len(m.chain) - 1
	var list *node
	for ch := t.nodes[rootOverlay].first; ch >= 0; ch = t.nodes[ch].next {
		if n := &t.nodes[ch]; n.kind == kMenu && n.ival == lvl {
			list = n
		}
	}
	var items []*node
	if list != nil {
		for ch := list.first; ch >= 0; ch = t.nodes[ch].next {
			if n := &t.nodes[ch]; n.kind == kMenuItem && n.flags&fDisabled == 0 {
				items = append(items, n)
			}
		}
	}
	at := -1
	for i, n := range items {
		if n.id == m.hl[lvl] {
			at = i
		}
	}
	enter := func(n *node) {
		m.hl[lvl] = n.id
		if n.sub {
			m.chain = append(m.chain, n.id)
			m.hl[min(lvl+1, len(m.hl)-1)] = 0
			m.hlFirst = lvl + 1
		} else {
			m.pick = n.id
		}
	}
	switch {
	case k == platform.KeyEsc:
		if lvl > 0 {
			m.chain = m.chain[:lvl]
		} else {
			c.closeMenus()
		}
	case k == platform.KeyAlt || k == platform.KeyF10:
		c.closeMenus()
	case k == platform.KeyArrowDown || k == platform.KeyArrowUp:
		if len(items) > 0 {
			d := 1
			if k == platform.KeyArrowUp {
				d = -1
			}
			if at < 0 && d < 0 {
				at = 0
			}
			m.hl[lvl] = items[(at+d+len(items))%len(items)].id
		}
	case k == platform.KeyHome && len(items) > 0:
		m.hl[lvl] = items[0].id
	case k == platform.KeyEnd && len(items) > 0:
		m.hl[lvl] = items[len(items)-1].id
	case k == platform.KeyEnter || k == platform.KeySpace:
		if at >= 0 {
			enter(items[at])
		}
	case k == platform.KeyArrowRight:
		if at >= 0 && items[at].sub {
			enter(items[at])
		} else if m.fromBar {
			c.barStep(1)
		}
	case k == platform.KeyArrowLeft:
		if lvl > 0 {
			m.chain = m.chain[:lvl]
		} else if m.fromBar {
			c.barStep(-1)
		}
	case !mods.Ctrl && !mods.Cmd:
		// a mnemonic: one item chooses it, several move the highlight
		var same []int
		for i, n := range items {
			if n.mkey != 0 && n.mkey == k {
				same = append(same, i)
			}
		}
		switch len(same) {
		case 0:
		case 1:
			enter(items[same[0]])
		default:
			next := same[0]
			for _, i := range same {
				if i > at {
					next = i
					break
				}
			}
			m.hl[lvl] = items[next].id
		}
	}
}

// barStep opens the next (or previous) title of the bar
func (c *Ctx) barStep(d int) {
	t := c.shown
	var titles []uint64
	for i := range t.nodes {
		if n := &t.nodes[i]; n.kind == kMenuTitle && n.flags&fDisabled == 0 {
			titles = append(titles, n.id)
		}
	}
	for i, id := range titles {
		if id == c.menu.chain[0] {
			c.openRootMenu(titles[(i+d+len(titles))%len(titles)], true, true)
			return
		}
	}
}
