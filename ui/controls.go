package ui

import (
	"image"
	"math"
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

// --- Buttons that stay pressed, links --------------------------------------------

// Switch is a Checkbox that looks like a switch: for what works at once
func (c *Ctx) Switch(label string, v *bool) bool {
	i := c.add(kSwitch, label, fHover|fFocus)
	c.labelText(i, label)
	n := &c.rec.nodes[i]
	hit := c.clicked == n.id || c.activated(n.id)
	if hit {
		*v = !*v
		c.changed = true
	}
	c.rec.nodes[i].on = *v
	return hit
}

// ToggleButton is a Button shown pressed while on; true when it was clicked:
//
//	if u.ToggleButton("Bold", app.bold) {
//		app.bold = !app.bold
//	}
func (c *Ctx) ToggleButton(label string, on bool) bool {
	i := c.add(kToggle, label, fHover|fFocus)
	c.labelText(i, label)
	n := &c.rec.nodes[i]
	n.on = on
	hit := c.clicked == n.id || c.activated(n.id)
	if hit {
		c.changed = true
	}
	return hit
}

// IconToggle is an IconButton shown pressed while on: the tools of a
// palette. True when it was clicked.
func (c *Ctx) IconToggle(icon Icon, tip string, on bool) bool {
	hit := c.IconButton(icon, tip)
	c.rec.nodes[c.lastNode()].on = on
	c.rec.nodes[c.lastNode()].mark |= mToggle
	if hit {
		c.changed = true
	}
	return hit
}

// Segments is a row of joined buttons, one of them chosen: *sel
func (c *Ctx) Segments(id string, sel *int, names []string) bool {
	i := c.add(kSegments, id, fHover|fFocus)
	nid := c.rec.nodes[i].id
	old := *sel
	if p := c.prev(nid); p != nil && c.active == nid && c.ev.kind == evDown && len(names) > 0 {
		*sel = segmentAt(p.r, len(names), c.ptrX(p.r))
	}
	c.arrowKeys(nid, sel, len(names))
	n := &c.rec.nodes[i]
	n.items, n.ival = names, *sel
	if *sel != old {
		c.changed = true
		return true
	}
	return false
}

func segmentAt(r image.Rectangle, n, x int) int {
	return max(0, min(n-1, (x-r.Min.X)*n/max(r.Dx(), 1)))
}

// arrowKeys moves the choice with the keys of the focused widget
func (c *Ctx) arrowKeys(id uint64, sel *int, n int) {
	if c.focus != id || c.ev.kind != evKey || c.ev.used || n == 0 {
		return
	}
	switch c.ev.key {
	case platform.KeyArrowLeft:
		*sel = max(*sel-1, 0)
	case platform.KeyArrowRight:
		*sel = min(*sel+1, n-1)
	case platform.KeyHome:
		*sel = 0
	case platform.KeyEnd:
		*sel = n - 1
	default:
		return
	}
	c.ev.used = true
}

// Link is a text that is clicked like a button; see OpenURL
func (c *Ctx) Link(text string) bool {
	i := c.add(kLink, text, fHover|fFocus)
	n := &c.rec.nodes[i]
	n.text = splitLabel(text)
	hit := c.clicked == n.id || c.activated(n.id)
	if hit {
		c.changed = true
	}
	return hit
}

// IconLabel shows an icon as high as a line of text (or of the Size before it)
func (c *Ctx) IconLabel(icon Icon) {
	i := c.add(kIcon, "", 0)
	c.rec.nodes[i].ival = int(icon)
}

// Spinner turns while it is shown: something is being done
func (c *Ctx) Spinner() {
	i := c.add(kSpinner, "", 0)
	c.rec.nodes[i].ival = int(c.Animate().UnixMilli() / 100 % 8)
}

// --- Containers -------------------------------------------------------------------

// Space is an empty place of px logical pixels along its parent's axis
func (c *Ctx) Space(px int) {
	c.Weight(0).Size(px, px).Spacer()
}

// Group is a column in a frame with a title ("": none)
func (c *Ctx) Group(title string, f func()) {
	i := c.container(kGroup, f)
	n := &c.rec.nodes[i]
	n.text = title
	if n.pad < 0 {
		n.pad = c.theme.Padding
	}
}

// Foldout is a title that shows and hides a column under it: *open. True
// when the user clicked it.
func (c *Ctx) Foldout(label string, open *bool, f func()) bool {
	i := c.add(kFoldout, label, fHover|fFocus)
	n := &c.rec.nodes[i]
	n.text = splitLabel(label)
	nid := n.id
	hit := c.clicked == nid || c.activated(nid)
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used && noMods(c.ev.mods) {
		if k := c.ev.key; k == platform.KeyArrowLeft && *open || k == platform.KeyArrowRight && !*open {
			hit, c.ev.used = true, true
		}
	}
	if hit {
		*open = !*open
		c.changed = true
	}
	c.rec.nodes[i].on = *open
	if *open {
		c.PushIDString(label)
		c.Row(func() {
			c.Space(16)
			c.Weight(1).Align(AlignFill).Col(f)
		})
		c.PopID()
	}
	c.last, c.lastIdx = nid, i
	return hit
}

// Toolbar is a bar across the window under the menus: call it in view
// after MenuBar, before the rest. Inside other containers it is a row on
// a bar.
func (c *Ctx) Toolbar(f func()) { c.bar(kToolbar, 2, f) }

// StatusBar is a bar across the window's bottom: call it last in view
func (c *Ctx) StatusBar(f func()) { c.bar(kStatusBar, 16, f) }

func (c *Ctx) bar(k kind, gap int, f func()) {
	i := c.container(k, f)
	n := &c.rec.nodes[i]
	if n.pad < 0 {
		n.pad = 4
	}
	if n.gap < 0 {
		n.gap = gap
	}
}

// Wrap is a row that goes on below when it reaches the right side
func (c *Ctx) Wrap(f func()) { c.container(kWrap, f) }

// WindowPadding sets the space around the window's content: 0 for one
// that fills the window
func (c *Ctx) WindowPadding(px int) { c.rec.nodes[rootMain].pad = px }

// ScrollXY is a column that scrolls both ways: its content is as wide as
// it needs
func (c *Ctx) ScrollXY(id string, f func()) {
	i := c.add(kScroll, id, fHover|fWheel|fClip)
	nid := c.rec.nodes[i].id
	st := state[scrollState](c, nid)
	if p := c.prev(nid); p != nil && !p.inner.Empty() {
		sz := c.theme.ScrollBarSize
		view := p.inner
		hbar := image.Rect(view.Min.X, p.r.Max.Y-sz, view.Max.X, p.r.Max.Y)
		maxX := math.Max(0, float64(p.cols-view.Dx()))
		switch c.ev.kind {
		case evWheel:
			if c.wheelTarget == nid && !c.ev.used && maxX > 0 && (c.ev.wx != 0 && (c.ev.wy == 0 || c.ev.pixels) || c.ev.mods.Shift) {
				dx, dy := c.wheelBy(3 * float64(c.lineH()))
				if c.ev.pixels { // a finger moves it both ways
					st.offX -= dx
				} else {
					st.offX -= dx + dy
					c.ev.used = true
				}
			}
		case evDown:
			if c.active == nid && c.ptr.In(hbar) && maxX > 0 {
				st.dragX, st.grab, st.off0 = true, c.ptr.X, st.offX
			}
		case evMove:
			if c.active == nid && st.dragX {
				st.offX = st.off0 + float64(c.ptr.X-st.grab)*float64(p.cols)/float64(max(view.Dx(), 1))
			}
		}
		if c.active != nid {
			st.dragX = false
		}
		st.offX = math.Max(0, math.Min(st.offX, maxX))
		if !st.dragX {
			bar := c.barOf(image.Rect(p.r.Min.X, view.Min.Y, p.r.Max.X, view.Max.Y))
			c.scrollInput(nid, st, bar, p.content, float64(c.lineH()))
		}
	}
	n := &c.rec.nodes[i]
	n.val, n.sub, n.sel0 = st.off, true, int(st.offX)
	old := c.begin(i)
	f()
	c.end(old)
	c.last, c.lastIdx = nid, i
}

// --- A text of many lines ------------------------------------------------------------

type areaState struct {
	doc  *TextDoc
	last string
}

// TextArea edits a text of many lines that wraps at its width; true when
// it changed. It is an Editor without a TextDoc: for long texts use that.
// Tab moves the focus.
func (c *Ctx) TextArea(id string, s *string) bool {
	st := state[areaState](c, c.idOf(id+"#area"))
	if st.doc == nil || *s != st.last {
		st.doc = NewTextDoc(*s) // the program's text: what is typed next goes after it
		st.doc.Select(st.doc.End(), st.doc.End())
		st.last = *s
	}
	if c.Editor(id, st.doc, &EditorOptions{Wrap: true, Proportional: true, noTab: true}) {
		*s = st.doc.Text()
		st.last = *s
		return true
	}
	return false
}

// --- A text box with suggestions -----------------------------------------------------

type suggestState struct {
	open bool
	hl   int
}

// Suggest is a TextBox that offers the items containing what is typed
func (c *Ctx) Suggest(id string, s *string, items []string) bool {
	changed := c.TextBox(id, s)
	tid, tidx := c.last, c.lastIdx
	st := state[suggestState](c, mix(tid, 7))
	if changed {
		st.open, st.hl = true, -1
	}
	focused := c.focus == tid
	if focused && !st.open && c.ev.kind == evKey && !c.ev.used && c.ev.key == platform.KeyArrowDown {
		st.open, st.hl, c.ev.used = true, -1, true
	}
	if !focused {
		st.open = false
	}
	if !st.open {
		return changed
	}
	var found []string
	low := strings.ToLower(*s)
	for _, it := range items {
		if it != *s && strings.Contains(strings.ToLower(it), low) {
			found = append(found, it)
			if len(found) == 8 {
				break
			}
		}
	}
	if len(found) == 0 {
		return changed
	}
	st.hl = min(st.hl, len(found)-1)
	pick := -1
	if c.ev.kind == evKey && !c.ev.used {
		used := true
		switch c.ev.key {
		case platform.KeyArrowDown:
			st.hl = (st.hl + 1) % len(found)
		case platform.KeyArrowUp:
			st.hl = (max(st.hl, 0) - 1 + len(found)) % len(found)
		case platform.KeyEsc:
			st.open = false
		case platform.KeyEnter:
			used = st.hl >= 0
			pick = st.hl
		default:
			used = false
		}
		c.ev.used = used
	}
	old := c.begin(rootOverlay)
	c.idStack = append(c.idStack, tid)
	p := c.add(kPopup, "#suggest", fHover|fClip)
	c.rec.nodes[p].anchor, c.rec.nodes[p].pad = tid, 4
	c.begin(p)
	for j, it := range found {
		c.PushID(j)
		k := c.add(kPopupItem, "item", fHover)
		m := &c.rec.nodes[k]
		m.text, m.on = it, j == st.hl
		if c.clicked == m.id {
			pick = j
		}
		c.PopID()
	}
	c.PopID()
	c.end(old)
	c.last, c.lastIdx = tid, tidx
	if pick >= 0 {
		*s = found[pick]
		ts := state[textState](c, tid)
		ts.caret, ts.anchor = len(*s), len(*s)
		st.open = false
		changed, c.changed = true, true
	}
	return changed
}

// --- Tabs of documents -------------------------------------------------------------------

type tabBarState struct{ press int }

// TabBar is a row of tabs that can be closed, as of open documents: *sel
// is the chosen one. closed is the tab whose cross was clicked (or that was
// clicked with the middle button), -1 if none: the program removes it.
func (c *Ctx) TabBar(id string, sel *int, names []string) (changed bool, closed int) {
	i := c.add(kTabBar, id, fHover|fFocus|fTrack)
	nid := c.rec.nodes[i].id
	st := state[tabBarState](c, nid)
	old := *sel
	closed = -1
	if p := c.prev(nid); p != nil {
		at, cross := c.tabAt(p.r, names, c.ptrIn(p.r))
		switch c.ev.kind {
		case evDown:
			switch {
			case at < 0:
			case c.active == nid && c.ev.btn == platform.MouseButtonLeft && cross:
				st.press = at + 1
			case c.active == nid && c.ev.btn == platform.MouseButtonLeft:
				*sel = at
			case c.hot == nid && c.ev.btn == platform.MouseButtonMiddle:
				closed = at
			}
		case evUp:
			if c.clicked == nid && cross && st.press == at+1 {
				closed = at
			}
		}
	}
	if c.active != nid {
		st.press = 0
	}
	c.arrowKeys(nid, sel, len(names))
	c.pageKeys(sel, len(names))
	n := &c.rec.nodes[i]
	n.items, n.ival = names, *sel
	if *sel != old || closed >= 0 {
		c.changed = true
	}
	return *sel != old, closed
}

// pageKeys: Ctrl+PageUp and Ctrl+PageDown turn the tabs from anywhere in
// the window
func (c *Ctx) pageKeys(sel *int, n int) {
	if c.ev.kind != evKey || c.ev.used || !isMod(c.ev.mods) || c.ev.mods.Shift || !c.keysAllowed() || n == 0 {
		return
	}
	at := *sel
	switch c.ev.key {
	case platform.KeyPageUp:
		if at < 0 || at >= n { // none chosen (or one gone): from the ends
			at = n
		}
		*sel, c.ev.used = (at-1+n)%n, true
	case platform.KeyPageDown:
		if at < 0 || at >= n {
			at = -1
		}
		*sel, c.ev.used = (at+1)%n, true
	}
}

const tabCross = 18

func (c *Ctx) tabWidth(s string) int {
	return max(70, min(220, c.textW(s)+2*c.theme.ControlPad+tabCross))
}

// tabBox is the box of the tab j of a TabBar in r
func (c *Ctx) tabBox(r image.Rectangle, names []string, j int) image.Rectangle {
	total := 0
	for _, s := range names {
		total += c.tabWidth(s)
	}
	if total > r.Dx() { // too many: all the same
		w := r.Dx() / len(names)
		return image.Rect(r.Min.X+j*w, r.Min.Y, r.Min.X+(j+1)*w, r.Max.Y)
	}
	x := r.Min.X
	for k := range j {
		x += c.tabWidth(names[k])
	}
	return image.Rect(x, r.Min.Y, x+c.tabWidth(names[j]), r.Max.Y)
}

func tabCrossBox(tb image.Rectangle) image.Rectangle {
	m := tb.Min.Y + tb.Dy()/2
	return image.Rect(tb.Max.X-tabCross-2, m-8, tb.Max.X-4, m+8)
}

func (c *Ctx) tabAt(r image.Rectangle, names []string, p image.Point) (at int, cross bool) {
	for j := range names {
		if tb := c.tabBox(r, names, j); p.In(tb) {
			return j, p.In(tabCrossBox(tb)) && tb.Dx() > 40
		}
	}
	return -1, false
}
