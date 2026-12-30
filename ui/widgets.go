package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"

	"github.com/randstev/vgoui/internal/platform"
)

// --- Settings of the next node ----------------------------------------------

// Weight gives the next node a share k of the free space along its
// parent's axis (spacers, scroll areas, lists and splits have 1)
func (c *Ctx) Weight(k float64) *Ctx { c.nx.weight, c.nx.weightSet = k, true; return c }

// Size fixes the next node's size; 0 keeps that axis natural
func (c *Ctx) Size(w, h int) *Ctx { c.nx.fixW, c.nx.fixH = w, h; return c }

// Align places the next node across its parent's axis
func (c *Ctx) Align(a Align) *Ctx { c.nx.align = a; return c }

// Padding sets the next container's padding
func (c *Ctx) Padding(p int) *Ctx { c.nx.pad = p; return c }

// Enabled(false) shows the next widget dimmed and keeps input from it
func (c *Ctx) Enabled(on bool) *Ctx { c.nx.disabled = !on; return c }

// Style sets the font style of the next widget: Bold, Italic, Mono
func (c *Ctx) Style(s FontStyle) *Ctx { c.nx.fstyle = s; return c }

// FontSize sets the font size of the next widget, in logical pixels
func (c *Ctx) FontSize(px float64) *Ctx {
	if px > 0 && !math.IsInf(px, 0) { // else the theme's
		c.nx.fsize = px
	}
	return c
}

// Color sets the colour of the next label, text, icon or link
func (c *Ctx) Color(col color.NRGBA) *Ctx { c.nx.col = col; return c }

// Icon puts an icon before the text of the next button
func (c *Ctx) Icon(icon Icon) *Ctx { c.nx.icon = icon; return c }

// Primary marks the next button as the main one: in the accent colour
func (c *Ctx) Primary() *Ctx { c.nx.primary = true; return c }

// Placeholder is what the next text box shows while it is empty
func (c *Ctx) Placeholder(text string) *Ctx { c.nx.hint = text; return c }

// Spacing sets the gap between the next container's children
func (c *Ctx) Spacing(s int) *Ctx { c.nx.gap = s; return c }

// --- Ids ---------------------------------------------------------------------

// PushID scopes the ids of what follows, until PopID: in a loop, push the
// index or (better, when rows move) a stable key of the item
func (c *Ctx) PushID(n int) {
	c.idStack = append(c.idStack, mix(c.idStack[len(c.idStack)-1], uint64(n)+1))
}

// PushIDString is PushID with a string key
func (c *Ctx) PushIDString(s string) {
	c.idStack = append(c.idStack, hashString(c.idStack[len(c.idStack)-1], s))
}

// PopID ends the scope of the last PushID
func (c *Ctx) PopID() {
	if len(c.idStack) > 1 {
		c.idStack = c.idStack[:len(c.idStack)-1]
	}
}

// ID runs f with ids scoped by n
func (c *Ctx) ID(n int, f func()) {
	c.PushID(n)
	f()
	c.PopID()
}

// --- Containers --------------------------------------------------------------

func (c *Ctx) container(k kind, f func()) int32 {
	if l := c.nx.look; l != nil && l.FillHover.A > 0 {
		defer func(n int) { c.hoverWatch = append(c.hoverWatch, c.rec.nodes[n].id) }(len(c.rec.nodes))
	}
	i := c.add(k, "", 0)
	old := c.begin(i)
	f()
	c.end(old)
	c.last, c.lastIdx = c.rec.nodes[i].id, i // the widget just added is the container
	return i
}

// Col lays out what f records from top to bottom
func (c *Ctx) Col(f func()) { c.container(kCol, f) }

// Row lays out what f records from left to right
func (c *Ctx) Row(f func()) { c.container(kRow, f) }

// Grid fills cols columns row by row; weights (may be nil) share the free
// width between the columns
func (c *Ctx) Grid(cols int, weights []float64, f func()) {
	i := c.add(kGrid, "", 0)
	c.rec.nodes[i].cols = max(cols, 1)
	c.rec.nodes[i].weights = weights
	old := c.begin(i)
	f()
	c.end(old)
	c.last, c.lastIdx = c.rec.nodes[i].id, i
}

// Spacer takes the free space (weight 1, or Weight before it)
func (c *Ctx) Spacer() { c.add(kSpacer, "", 0) }

// Separator is a line across its parent
func (c *Ctx) Separator() { c.add(kSeparator, "", 0) }

type scrollState struct {
	off, offX   float64
	drag, dragX bool
	grab        int
	off0        float64
}

// scrollThumb is the thumb of a vertical bar in r for content of the height
func scrollThumb(r image.Rectangle, content int, off float64) (y0, y1 int) {
	view := r.Dy()
	if content <= view || view <= 0 {
		return r.Min.Y, r.Max.Y
	}
	h := max(int(float64(view)*float64(view)/float64(content)), 20)
	y0 = r.Min.Y + int(off/float64(content-view)*float64(view-h))
	return y0, y0 + h
}

// scrollInput handles the wheel and the bar of a scrolling node; bar is
// its box in the shown tree
func (c *Ctx) scrollInput(id uint64, st *scrollState, bar image.Rectangle, content int, step float64) {
	view := bar.Dy()
	maxOff := math.Max(0, float64(content-view))
	switch c.ev.kind {
	case evWheel:
		if c.wheelTarget == id && !c.ev.used && maxOff > 0 {
			_, dy := c.wheelBy(3 * step)
			st.off -= dy
			c.ev.used = true
		}
	case evDown:
		if c.active == id && c.ptr.In(bar) && maxOff > 0 {
			y0, y1 := scrollThumb(bar, content, st.off)
			if c.ptr.Y < y0 {
				st.off -= float64(view)
			} else if c.ptr.Y >= y1 {
				st.off += float64(view)
			} else {
				st.drag, st.grab, st.off0 = true, c.ptr.Y, st.off
			}
		}
	case evMove:
		if c.active == id && st.drag {
			y0, y1 := scrollThumb(bar, content, st.off0)
			room := float64(view - (y1 - y0))
			if room > 0 {
				st.off = st.off0 + float64(c.ptr.Y-st.grab)*maxOff/room
			}
		}
	}
	if c.active != id {
		st.drag = false
	}
	st.off = math.Max(0, math.Min(st.off, maxOff))
}

// Scroll is a column that scrolls vertically
func (c *Ctx) Scroll(id string, f func()) {
	i := c.add(kScroll, id, fHover|fWheel|fClip)
	nid := c.rec.nodes[i].id
	st := state[scrollState](c, nid)
	if p := c.prev(nid); p != nil {
		bar := c.barOf(p.r)
		c.scrollInput(nid, st, bar, p.content, float64(c.lineH()))
	}
	c.rec.nodes[i].val = st.off
	old := c.begin(i)
	f()
	c.end(old)
	c.last = nid
}

// SplitH shows left and right side by side with a handle between them;
// frac is the left pane's share. True when the user moved the handle.
func (c *Ctx) SplitH(id string, frac *float64, left, right func()) bool {
	return c.split(id, false, frac, left, right)
}

// SplitV shows top above bottom, as SplitH
func (c *Ctx) SplitV(id string, frac *float64, top, bottom func()) bool {
	return c.split(id, true, frac, top, bottom)
}

var paneKeys = [2]string{"#pane0", "#pane1"}

// splitShown is where the handle of a split at frac is: in 0..1, NaN halfway
func splitShown(frac float64) float64 {
	if math.IsNaN(frac) {
		return 0.5
	}
	return math.Max(0, math.Min(1, frac))
}

func (c *Ctx) split(id string, vertical bool, frac *float64, a, b func()) bool {
	i := c.add(kSplit, id, fHover|fFocus)
	nid := c.rec.nodes[i].id
	changed := false
	if p := c.prev(nid); p != nil && c.active == nid && (c.ev.kind == evMove || c.ev.kind == evDown) {
		pos, size := c.ptrX(p.r)-p.r.Min.X, p.r.Dx()
		if vertical {
			pos, size = c.ptr.Y-p.r.Min.Y, p.r.Dy()
		}
		if room := size - splitHandle; room > 0 {
			f := math.Max(0.05, math.Min(0.95, float64(pos-splitHandle/2)/float64(room)))
			if f != *frac {
				*frac, changed = f, true
			}
		}
	}
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used {
		d := 0.0
		switch c.ev.key {
		case platform.KeyArrowLeft, platform.KeyArrowUp:
			d = -0.05
		case platform.KeyArrowRight, platform.KeyArrowDown:
			d = 0.05
		}
		if d != 0 { // from where the handle is shown
			f := math.Max(0.05, math.Min(0.95, splitShown(*frac)+d))
			if f != *frac {
				*frac, changed = f, true
			}
			c.ev.used = true
		}
	}
	n := &c.rec.nodes[i]
	n.on, n.val = vertical, splitShown(*frac)
	old := c.begin(i)
	for j, f := range [2]func(){a, b} {
		if f == nil {
			continue
		}
		// a pane takes the pointer itself: only the handle is the split's
		k := c.add(kPane, paneKeys[j], fHover|fClip)
		o := c.begin(k)
		f()
		c.end(o)
	}
	c.end(old)
	c.last = nid
	if changed {
		c.changed = true
	}
	return changed
}

// --- Simple widgets ------------------------------------------------------------

// Label shows a line of text
func (c *Ctx) Label(text string) {
	i := c.add(kLabel, text, 0)
	c.rec.nodes[i].text = text
}

// Progress shows how much of a task is done: frac from 0 to 1; a negative
// one when nobody knows: a bar that runs
func (c *Ctx) Progress(frac float64) {
	i := c.add(kProgress, "", 0)
	if frac < 0 {
		c.rec.nodes[i].on = true
		c.rec.nodes[i].val = float64(c.Animate().UnixMilli()%1500) / 1500
		return
	}
	c.rec.nodes[i].val = math.Max(0, math.Min(frac, 1))
}

// Image shows a picture, scaled to its box: Size sets it, else the
// picture's own size in logical pixels. When the pixels of the picture
// change, tell it with ImageChanged.
func (c *Ctx) Image(img image.Image) {
	i := c.add(kImage, "", 0)
	n := &c.rec.nodes[i]
	n.ext = img
	if img != nil {
		b := img.Bounds()
		n.cols, n.rowH = b.Dx(), b.Dy()
	}
}

// Text shows a paragraph that wraps to the width it is given; "\n" breaks
// lines
func (c *Ctx) Text(text string) {
	i := c.add(kText, text, 0)
	c.rec.nodes[i].text = text
}

// Labelf shows a formatted line of text
func (c *Ctx) Labelf(format string, args ...any) { c.Label(fmt.Sprintf(format, args...)) }

// activated tells whether the focused widget got Enter or Space
func (c *Ctx) activated(id uint64) bool {
	if c.focus == id && c.ev.kind == evKey && !c.ev.used && noMods(c.ev.mods) &&
		(c.ev.key == platform.KeyEnter || c.ev.key == platform.KeySpace) {
		c.ev.used = true
		return true
	}
	return false
}

// sameFloat is a == b, also when both are NaN: a value the program left
// NaN has not changed
func sameFloat(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }

func noMods(m Mods) bool { return !m.Ctrl && !m.Alt && !m.Cmd }

// Button is true when it was clicked (or Enter/Space pressed on it)
func (c *Ctx) Button(label string) bool {
	i := c.add(kButton, label, fHover|fFocus)
	c.labelText(i, label) // forms.go: "&Next"
	n := &c.rec.nodes[i]
	hit := c.clicked == n.id || c.activated(n.id)
	if hit {
		c.changed = true
	}
	return hit
}

// Checkbox toggles *v; true when it did
func (c *Ctx) Checkbox(label string, v *bool) bool {
	i := c.add(kCheck, label, fHover|fFocus)
	c.labelText(i, label)
	n := &c.rec.nodes[i]
	hit := c.clicked == n.id || c.activated(n.id)
	if hit {
		*v = !*v || n.mark&mMixed != 0 // Mixed: on
		c.changed = true
	}
	c.rec.nodes[i].on = *v
	return hit
}

// Radio sets *v to value; true when it changed *v
func (c *Ctx) Radio(label string, v *int, value int) bool {
	i := c.add(kRadio, label, fHover|fFocus)
	c.labelText(i, label)
	n := &c.rec.nodes[i]
	hit := (c.clicked == n.id || c.activated(n.id)) && *v != value
	if hit {
		*v = value
		c.changed = true
	}
	c.rec.nodes[i].on = *v == value
	return hit
}

const knob = 16

// Slider edits *v between lo and hi by steps of step (0: any value)
func (c *Ctx) Slider(id string, v *float64, lo, hi, step float64) bool {
	i := c.add(kSlider, id, fHover|fFocus)
	nid := c.rec.nodes[i].id
	old := *v
	if p := c.prev(nid); p != nil && c.active == nid && (c.ev.kind == evDown || c.ev.kind == evMove) {
		room := float64(p.r.Dx() - knob)
		if room > 0 {
			f := math.Max(0, math.Min(1, float64(c.ptrX(p.r)-p.r.Min.X-knob/2)/room))
			*v = lo + f*(hi-lo)
		}
	}
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used {
		s := step
		if s <= 0 {
			s = (hi - lo) / 100
		}
		used := true
		switch c.ev.key {
		case platform.KeyArrowLeft, platform.KeyArrowDown:
			*v -= s
		case platform.KeyArrowRight, platform.KeyArrowUp:
			*v += s
		case platform.KeyPageDown:
			*v -= 10 * s
		case platform.KeyPageUp:
			*v += 10 * s
		case platform.KeyHome:
			*v = lo
		case platform.KeyEnd:
			*v = hi
		default:
			used = false
		}
		c.ev.used = used
	}
	if step > 0 {
		*v = lo + math.Round((*v-lo)/step)*step
	}
	if c.accSet == nid { // a screen reader's user
		*v = c.accSetTo
		if step > 0 {
			*v = lo + math.Round((*v-lo)/step)*step
		}
	}
	*v = math.Max(lo, math.Min(hi, *v))
	c.rec.nodes[i].lo, c.rec.nodes[i].hi = lo, hi
	if hi > lo {
		c.rec.nodes[i].val = (*v - lo) / (hi - lo)
	}
	if !sameFloat(*v, old) {
		c.changed = true
		return true
	}
	return false
}

// tabsPad is the room on each side of a title of Tabs in the width w: the
// theme's, less when they do not fit (then the titles are cut)
func (c *Ctx) tabsPad(w int, names []string) int {
	pad := c.theme.ControlPad
	if len(names) == 0 {
		return pad
	}
	text := 0
	for _, s := range names {
		text += c.textW(s)
	}
	if text+2*pad*len(names) <= w {
		return pad
	}
	return max(4, (w-text)/(2*len(names)))
}

// tabsBox is the box of the tab j of Tabs in r, left to right: as wide as
// its title, or an equal part when even the least room does not fit them
func (c *Ctx) tabsBox(r image.Rectangle, names []string, j int) image.Rectangle {
	pad := c.tabsPad(r.Dx(), names)
	x, total := r.Min.X, 0
	for _, s := range names {
		total += c.textW(s) + 2*pad
	}
	if total > r.Dx() {
		w := r.Dx() / len(names)
		return image.Rect(r.Min.X+j*w, r.Min.Y, r.Min.X+(j+1)*w, r.Max.Y)
	}
	for k := range j {
		x += c.textW(names[k]) + 2*pad
	}
	return image.Rect(x, r.Min.Y, x+c.textW(names[j])+2*pad, r.Max.Y)
}

// Tabs is a row of tabs; *sel is the chosen one
func (c *Ctx) Tabs(id string, sel *int, names []string) bool {
	i := c.add(kTabs, id, fHover|fFocus)
	nid := c.rec.nodes[i].id
	old := *sel
	if p := c.prev(nid); p != nil && c.active == nid && c.ev.kind == evDown {
		px := c.ptrX(p.r)
		for j := range names {
			if b := c.tabsBox(p.r, names, j); px >= b.Min.X && px < b.Max.X {
				*sel = j
			}
		}
	}
	c.arrowKeys(nid, sel, len(names))
	c.pageKeys(sel, len(names))
	n := &c.rec.nodes[i]
	n.items = names
	n.ival = *sel
	if *sel != old {
		c.changed = true
		return true
	}
	return false
}

type comboState struct{ hl int }

// comboRows is the most items a combo's list shows at once
const comboRows = 12

// Combo is a drop-down list of items; *sel is the chosen one
func (c *Ctx) Combo(id string, sel *int, items []string) bool {
	i := c.add(kCombo, id, fHover|fFocus)
	nid := c.rec.nodes[i].id
	st := state[comboState](c, nid)
	old := *sel
	open := c.popup == nid
	if c.clicked == nid {
		open = !open
		st.hl = *sel
	}
	st.hl = max(0, min(st.hl, len(items)-1)) // the items may have changed
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used && noMods(c.ev.mods) && len(items) > 0 {
		used := true
		switch c.ev.key {
		case platform.KeyArrowUp:
			if open {
				st.hl = max(st.hl-1, 0)
			} else {
				*sel = max(*sel-1, 0)
			}
		case platform.KeyArrowDown:
			if open {
				st.hl = min(st.hl+1, len(items)-1)
			} else {
				*sel = min(*sel+1, len(items)-1)
			}
		case platform.KeyPageUp, platform.KeyHome:
			d := comboRows - 1
			if c.ev.key == platform.KeyHome {
				d = len(items)
			}
			if open {
				st.hl = max(st.hl-d, 0)
			} else {
				*sel = max(*sel-d, 0)
			}
		case platform.KeyPageDown, platform.KeyEnd:
			d := comboRows - 1
			if c.ev.key == platform.KeyEnd {
				d = len(items)
			}
			if open {
				st.hl = min(st.hl+d, len(items)-1)
			} else {
				*sel = min(*sel+d, len(items)-1)
			}
		case platform.KeyEnter, platform.KeySpace:
			if open {
				*sel = st.hl
				open = false
			} else {
				open, st.hl = true, *sel
			}
		default:
			used = false
		}
		c.ev.used = used
	}
	n := &c.rec.nodes[i]
	n.items = items
	if *sel >= 0 && *sel < len(items) {
		n.text = items[*sel]
	}
	n.ival = *sel
	n.on = open
	if open {
		c.popup = nid
		old := c.begin(rootOverlay)
		c.idStack = append(c.idStack, nid)
		p := c.add(kPopup, "#popup", fHover|fWheel|fClip)
		pn := &c.rec.nodes[p]
		pn.anchor = nid
		pn.pad = 4
		// at most comboRows items are seen; the rest scroll
		ih := c.theme.ControlHeight
		pn.rowH = min(len(items), comboRows)*ih + 2*pn.pad
		ps := state[scrollState](c, pn.id)
		if prev := c.prev(pn.id); prev != nil {
			bar := c.barOf(prev.r.Inset(1))
			c.scrollInput(pn.id, ps, bar, len(items)*ih+2*pn.pad, float64(ih))
		}
		view := pn.rowH - 2*pn.pad
		if prev := c.prev(pn.id); prev != nil {
			view = prev.r.Dy() - 2*pn.pad
		}
		if hl := st.hl; hl >= 0 && (c.clicked == nid || c.ev.kind == evKey) { // the highlight in view
			ps.off = math.Max(math.Min(ps.off, float64(hl*ih)), float64((hl+1)*ih-view))
		}
		ps.off = math.Max(0, math.Min(ps.off, float64(len(items)*ih-view)))
		pn.val = ps.off
		c.begin(p)
		for j, s := range items {
			c.PushID(j)
			k := c.add(kPopupItem, "item", fHover)
			m := &c.rec.nodes[k]
			m.text = s
			m.on = j == st.hl
			if c.clicked == m.id {
				*sel = j
				c.popup = 0
				c.again = true
			}
			c.PopID()
		}
		c.PopID()
		c.end(old)
	} else if c.popup == nid {
		c.popup = 0
	}
	if *sel != old {
		c.changed = true
		return true
	}
	return false
}

// --- Lists -------------------------------------------------------------------

type listState struct {
	scrollState
	rowH int // as high as the highest row shown so far wants
	base int // the height of a line it was for
	act  bool
}

// List shows count rows of one height and records only the visible
// ones: row(i) records the content of row i (a row container). The rows
// are as high as a line, or as the highest row shown needs: a picture and
// two lines. *sel is the selected row (-1: none). True when the selection
// changed.
func (c *Ctx) List(id string, count int, sel *int, row func(i int)) bool {
	multi := c.nx.multi
	i := c.add(kList, id, fHover|fFocus|fWheel|fClip)
	nid := c.rec.nodes[i].id
	st := state[listState](c, nid)
	c.listMultiPre(nid, st, multi, sel, count)
	if base := c.lineH() + c.rowPad(); st.base != base { // another theme, density, zoom
		st.base, st.rowH = base, 0
	}
	if p, ok := c.shown.byID[nid]; ok {
		h := 0
		for ch := c.shown.nodes[p].first; ch >= 0; ch = c.shown.nodes[ch].next {
			if m := &c.shown.nodes[ch]; m.kind == kListRow {
				h = max(h, m.nh-2*m.padding())
			}
		}
		// it grows only: rows of other heights coming into view do not
		// make the content jump while it scrolls
		if h > 0 && h+c.rowPad() > st.rowH {
			st.rowH = h + c.rowPad()
			c.again = true
		}
	}
	rowH := max(c.lineH()+c.rowPad(), st.rowH)
	content := count * rowH
	old := *sel
	view := 150
	var at image.Point
	if p := c.prev(nid); p != nil {
		at = p.r.Size()
		inner := p.r.Inset(1)
		view = inner.Dy()
		bar := c.barOf(inner)
		c.scrollInput(nid, &st.scrollState, bar, content, float64(rowH))
	}
	c.assumed = append(c.assumed, assumedSize{nid, at})
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used && count > 0 {
		page := max(view/rowH-1, 1)
		used := true
		switch c.ev.key {
		case platform.KeyArrowUp:
			*sel = max(min(*sel-1, count-1), 0)
		case platform.KeyArrowDown:
			*sel = min(*sel+1, count-1)
		case platform.KeyPageUp:
			*sel = max(min(*sel-page, count-1), 0)
		case platform.KeyPageDown:
			*sel = min(*sel+page, count-1)
		case platform.KeyHome:
			*sel = 0
		case platform.KeyEnd:
			*sel = count - 1
		default:
			used = false
		}
		c.ev.used = used
		if used && multi != nil {
			multi.moved(*sel, c.ev.mods)
		}
		if used && *sel >= 0 { // keep the selection in view
			top, bot := float64(*sel*rowH), float64((*sel+1)*rowH)
			if top < st.off {
				st.off = top
			}
			if bot > st.off+float64(view) {
				st.off = bot - float64(view)
			}
		}
	}
	st.off = math.Max(0, math.Min(st.off, float64(content-view)))
	n := &c.rec.nodes[i]
	n.val, n.content, n.rowH = st.off, content, rowH
	first := int(st.off) / rowH
	end := min(count, (int(st.off)+view)/rowH+1)
	old2 := c.begin(i)
	for r := first; r < end; r++ {
		c.PushID(r)
		k := c.add(kListRow, "row", fHover)
		m := &c.rec.nodes[k]
		m.ival = r
		m.pad = 4
		mid := m.id
		if c.ev.kind == evDown && (c.active == mid || c.ev.btn == platform.MouseButtonRight && c.hot == mid ||
			c.hot != mid && c.passiveIn(c.hot, mid)) {
			c.listPress(st, multi, sel, r) // a right press selects the row for its context menu
		}
		c.rec.nodes[k].on = *sel == r && multi == nil || multi.Has(r)
		c.begin(k)
		c.nx.clear()
		row(r)
		c.end(i)
		c.PopID()
	}
	c.end(old2)
	c.last = nid
	if *sel != old {
		c.changed = true
		return true
	}
	return false
}

// --- Questions about the widget just added, and the keys -----------------------

// Dropped returns the files dropped on the window in this pass, if no
// widget took them with DroppedHere
func (c *Ctx) Dropped() ([]string, bool) {
	if c.ev.kind == evDrop && !c.ev.used {
		c.ev.used = true
		c.changed = true
		return c.ev.files, true
	}
	return nil, false
}

// DroppedHere returns the files dropped on the widget just added (or on
// what it contains) in this pass
func (c *Ctx) DroppedHere() ([]string, bool) {
	if c.ev.kind != evDrop || c.ev.used || c.last == 0 {
		return nil, false
	}
	if n := c.prev(c.last); n != nil && c.ptr.In(n.r) {
		c.ev.used = true
		c.changed = true
		return c.ev.files, true
	}
	return nil, false
}

// Hovered tells whether the pointer is on the widget just added; after a
// Col, Row, Wrap or Grid, whether it is in it: on it or on what it holds
func (c *Ctx) Hovered() bool {
	if c.last == 0 {
		return false
	}
	if c.hot == c.last {
		return true
	}
	if n := &c.rec.nodes[c.lastIdx]; n.id == c.last && n.kind.box() {
		c.hoverWatch = append(c.hoverWatch, c.last)
		if c.hot != 0 && c.inOverlay(c.hot) {
			// on a menu or a pop-up, maybe of this box: as it was
			return c.boxWasHovered[c.last]
		}
		on := false
		if i, ok := c.shown.byID[c.last]; ok {
			on = c.boxHovered(i, c.ptr)
		}
		if on {
			c.boxWasHovered[c.last] = true
		} else {
			delete(c.boxWasHovered, c.last)
		}
		return on
	}
	return false
}

// Focused tells whether the widget just added has the keyboard focus
func (c *Ctx) Focused() bool { return c.last != 0 && c.focus == c.last }

// Tooltip shows text near the pointer when it rests on the widget just
// added
func (c *Ctx) Tooltip(text string) {
	if c.last == 0 || text == "" {
		return
	}
	last, idx := c.last, c.lastNode()
	n := &c.rec.nodes[idx]
	n.tip = text
	if n.flags&(fHover|fDisabled) == 0 {
		n.flags |= fHover // a label takes the pointer for its tooltip
	}
	if !c.tipShown || c.hot != c.last {
		return
	}
	old := c.begin(rootOverlay)
	i := c.add(kTooltip, "", 0)
	c.rec.nodes[i].text = text
	c.end(old)
	c.last, c.lastIdx = last, idx
}

// lastNode is the node of the widget just added
func (c *Ctx) lastNode() int32 { return c.rec.byID[c.last] }

// Focus gives the keyboard focus to the widget just added
func (c *Ctx) Focus() {
	if c.last != 0 && c.focus != c.last && c.rec.nodes[c.lastNode()].flags&fDisabled == 0 {
		c.setFocus(c.last)
		c.focusMoved = true
		c.again = true
	}
}

// SelectAll gives the keyboard focus to the text box just added (TextBox,
// Password, Suggest) with all of its text selected, as an address bar on
// Ctrl+L: what is typed next replaces it. It is called once, not on every
// run of view.
func (c *Ctx) SelectAll() {
	if c.last == 0 || c.rec.nodes[c.lastNode()].flags&fDisabled != 0 {
		return
	}
	c.setFocus(c.last)
	c.focusMoved = false
	c.selectAll = c.last
	c.again = true
}

// ClearFocus takes the keyboard focus from the widget that has it
func (c *Ctx) ClearFocus() {
	if c.focus != 0 {
		c.setFocus(0)
		c.again = true
	}
}

// Shortcut is true once when the key was pressed with exactly these
// modifiers and no widget took it before this call. Ctrl stands for Cmd
// on a Mac. While a text box has the focus the keys of typing and editing
// are its own: a shortcut on a bare letter does not get them.
func (c *Ctx) Shortcut(key Key, mods Mods) bool {
	if c.focusText && textOwns(key, mods) || c.capturing() {
		return false
	}
	if c.ev.kind == evKey && !c.ev.used && c.ev.key == key && shortcutMods(c.ev.mods, mods) && c.keysAllowed() {
		c.ev.used = true
		c.changed = true
		return true
	}
	return false
}

// BackButton is true once when the back button of the mouse, a side
// button under the thumb, was released over the window in this pass and
// nothing took it before this call: what goes back in a browser or a file
// viewer, as Alt+Left. A Canvas or Widget under the pointer tells the press
// and the release of its own (BackPress, BackReleased) and leaves them here
// too; the program that lets it have them asks this only off it.
func (c *Ctx) BackButton() bool { return c.sideButton(platform.MouseButtonBack) }

// ForwardButton is BackButton of the forward button
func (c *Ctx) ForwardButton() bool { return c.sideButton(platform.MouseButtonForward) }

func (c *Ctx) sideButton(b platform.MouseButton) bool {
	if c.ev.kind == evUp && !c.ev.used && c.ev.btn == b && c.keysAllowed() {
		c.ev.used = true
		c.changed = true
		return true
	}
	return false
}

// shortcutMods tells whether the keys held are those of a shortcut. Ctrl
// means the primary modifier, which is Cmd on a Mac; Ctrl itself will do
// there too, as the system keeps some for itself (Cmd+Tab, Cmd+H).
func shortcutMods(held, want Mods) bool {
	if held == want {
		return true
	}
	if runtime.GOOS != "darwin" || !want.Ctrl || want.Cmd {
		return false
	}
	want.Ctrl, want.Cmd = false, true
	return held == want
}

// textOwns tells whether a text box uses the key
func textOwns(key Key, m Mods) bool {
	if m.Alt {
		return false
	}
	if isMod(m) {
		switch key {
		case KeyA, KeyC, KeyV, KeyX, KeyZ, KeyY, KeyInsert, KeyLeft, KeyRight, KeyHome, KeyEnd, KeyBackspace, KeyDelete:
			return true
		}
		return false
	}
	switch key {
	case KeyEsc, KeyTab, KeyF1, KeyF2, KeyF3, KeyF4, KeyF5, KeyF6, KeyF7, KeyF8, KeyF9, KeyF10, KeyF11, KeyF12,
		KeyEnter, KeyUp, KeyDown, KeyPageUp, KeyPageDown:
		return false
	}
	return true
}

// Typed returns the text typed in this pass while no text box has the
// focus: for a list that searches as one types, or a command line that
// takes what is typed over a drawing.
func (c *Ctx) Typed() (string, bool) {
	if c.ev.kind != evChar || c.ev.used || c.focusText || c.ev.ch < ' ' || c.ev.ch == 127 ||
		isMod(c.ev.mods) || !c.keysAllowed() {
		return "", false
	}
	c.ev.used = true
	c.changed = true
	return string(c.ev.ch), true
}

// TextInput tells that the program takes the text typed for a text of its
// own, drawn on the canvas (or the widget) just added, with the caret at
// (x, y) of it and h high: the input method is on then (Chinese, Japanese,
// Korean; the accents of a held key on a Mac), with its window by the caret,
// until a pass without the call. Not for a password. What is typed comes from
// Typed, and the keys that edit from Shortcut; an accent that replaces a letter
// comes as Backspace and the new letter. It returns the text being composed, ""
// for none, for the program to draw at the caret, and the caret in it, in bytes.
// While a text box has the focus the input is the box's.
func (c *Ctx) TextInput(x, y, h float64) (composing string, caret int) {
	if c.last == 0 || !c.keysAllowed() {
		return "", 0
	}
	t := &c.rec.typing
	t.id, t.x, t.y, t.h = c.last, x, y, h
	if c.ownText != c.last {
		return "", 0
	}
	return c.compose, c.composeAt
}

// KeyMods are the modifier keys held now
func (c *Ctx) KeyMods() Mods { return c.inputWin().KeyModifiers() }
