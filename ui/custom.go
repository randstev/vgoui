package ui

import (
	"fmt"
	"image"
	"math"
	"strconv"

	"github.com/randstev/vgoui/internal/platform"
)

// Widgets of one's own: a package outside ui makes a widget as the
// library makes its own. Ctx.Widget records a node that takes the pointer,
// the keyboard focus (Tab, a click, a ring), the keys and the wheel as
// the built-in widgets do, is laid out by its natural size, painted with
// the theme and its Look, mirrored right to left, told to screen readers
// and found by Tester; the settings before it and the questions after it
// are those of any widget. StateOf keeps what it needs between runs by
// its id. A widget made of others is a function that records them in a
// PushID scope.

// WidgetSpec is what a widget of one's own is, for Ctx.Widget: its size and
// how it grows, the input it takes. Size, Weight, Align, Enabled, Look before
// the call are its own as of any widget.
type WidgetSpec struct {
	// Width, Height: its natural size, logical pixels; 0: ControlHeight
	// high and as wide as high. See Ctx.MeasureText for one by its text.
	Width, Height int
	// FillX: as wide as the column it is in (as a slider); FillY: as high
	// as the row it is in
	FillX, FillY bool
	// Grow is its share of the free space along its row or column (as
	// Weight before it); 0: none
	Grow float64

	Focusable bool   // a click and Tab give it the keyboard focus, a ring shows it
	Wheel     bool   // it takes the wheel over it (else what scrolls around it does)
	Drags     bool   // a finger moved on it drags it, rather than scrolls what is around
	Cursor    Cursor // of the pointer over it; 0: the arrow
	// KeepLTR keeps it left to right in a window laid out right to left
	// (a picture, a chart): its drawing is not mirrored, nor are the
	// pointer and Left and Right
	KeepLTR bool
}

// WidgetInput is what the user did to a widget of one's own in this pass.
// X, PressX are mirrored right to left (unless KeepLTR): the widget draws
// and thinks left to right.
type WidgetInput struct {
	CanvasInput
	Clicked        bool    // the left button was pressed and released on it, without a drag
	Dragging       bool    // held, and moved more than a few pixels since the press
	PressX, PressY float64 // where the left button went down, while Down
}

// Widget is a widget of one's own in this run of view, as Ctx.Widget
// returns it: the painter of its box (Size, Theme, Rect, Text...), the input
// of this pass, and what it asks and tells. It is valid until the next run.
type Widget struct {
	*Painter
	In WidgetInput

	c   *Ctx
	id  uint64
	idx int32
	v   *customView
}

// customState is kept for a Widget by its id
type customState struct {
	cs                   canvasState // its painters, in turn, and their layers
	views                [2]customView
	turn                 int
	down, right          bool
	back, forward        bool
	dragged              bool
	x, y, pressX, pressY float64
	w                    Widget
}

// customView is what a node of a Widget holds for the layout, the
// painting and the screen readers
type customView struct {
	spec    WidgetSpec
	p       *Painter
	th      Theme
	acc     Access
	accSet  bool // Access was called
	ownRing bool // FocusRing was asked: the widget rings itself
	parts   []customPart
	keeps   []customKeep
}

// customKeep is a run of the painter's items drawn unmirrored in a box
type customKeep struct {
	from, to int
	box      image.Rectangle
}

type customPart struct {
	a   Access
	box image.Rectangle // in the widget, left to right
}

// Role is what a thing is to a screen reader
type Role = platform.AccessRole

// The roles of Access
const (
	RoleNone       Role = platform.RoleNone
	RoleGroup      Role = platform.RoleGroup
	RoleText       Role = platform.RoleText
	RoleButton     Role = platform.RoleButton
	RoleCheckBox   Role = platform.RoleCheckBox // with a Checked: a switch, a toggle
	RoleRadio      Role = platform.RoleRadio
	RoleSlider     Role = platform.RoleSlider // with Min, Max, Num: a knob, a dial
	RoleSpinButton Role = platform.RoleSpinner
	RoleProgress   Role = platform.RoleProgress
	RoleEdit       Role = platform.RoleEdit
	RoleComboBox   Role = platform.RoleComboBox
	RoleList       Role = platform.RoleList // with parts of RoleListItem
	RoleListItem   Role = platform.RoleListItem
	RoleTabList    Role = platform.RoleTab // with parts of RoleTab
	RoleTab        Role = platform.RoleTabItem
	RoleLink       Role = platform.RoleLink
	RoleImage      Role = platform.RoleImage
	RoleCustom     Role = platform.RoleCustom
)

// Tri is a state a thing may have: unset (it has none), no, yes or mixed
type Tri = platform.AccessTri

// The values of Tri
const (
	TriUnset Tri = platform.AccessNone
	TriNo    Tri = platform.AccessNo
	TriYes   Tri = platform.AccessYes
	TriMixed Tri = platform.AccessMixed
)

// Access is what a screen reader is told of a widget of one's own, or of a
// part of it
type Access struct {
	Role  Role
	Name  string // what it is called; "": the Label before it, else its id
	Value string // what it holds, as it is read: "40 %", "Red"
	Help  string // more; "": its tooltip
	// A range (Max > Min): Num in it; a screen reader may set Num, see
	// Widget.AccessSet
	Min, Max, Num               float64
	Checked, Selected, Expanded Tri
	// Current: of a part, the one the keyboard is on: the reader follows it
	Current bool
}

// TriOf is TriYes when on, else TriNo
func TriOf(on bool) Tri { return tri(on) }

// Widget records a widget of one's own: its node takes the pointer (and
// the keyboard focus, the wheel, as spec says); the result has the input
// of this pass and the painter of its box. The id is as of any widget
// ("Volume##2" is named Volume). Draw with the painter after the input is
// handled; tell screen readers with Access:
//
//	w := u.Widget(id, ui.WidgetSpec{Width: 48, Height: 48, Focusable: true})
//	if w.Key(ui.KeyUp) || w.In.Wheel > 0 {
//		*v++
//	}
//	sz, _ := w.Size()
//	w.Circle(sz/2, sz/2, sz/2, w.Theme().Accent)
//	w.Access(ui.Access{Role: ui.RoleSlider, Min: 0, Max: 10, Num: *v})
//
// Before it: Size, Weight, Align, Enabled, Look, Placeholder... After it:
// Focused, Hovered, Clicked, Tooltip, ContextMenu, Popover, DragSource.
// It is drawn again on the next run when its box changes size.
func (c *Ctx) Widget(id string, spec WidgetSpec) *Widget {
	fl := fHover | fTrack
	if spec.Focusable {
		fl |= fFocus
	}
	if spec.Wheel {
		fl |= fWheel
	}
	i := c.add(kCustom, id, fl)
	n := &c.rec.nodes[i]
	nid := n.id
	if spec.Cursor != 0 && n.cursor == 0 && n.flags&fDisabled == 0 {
		n.cursor = spec.Cursor
	}
	st := state[customState](c, nid)
	st.turn = 1 - st.turn
	v := &st.views[st.turn]
	p := &st.cs.ps[st.turn]
	p.reset(c)
	p.state = &st.cs
	parts, keeps := v.parts[:0], v.keeps[:0]
	clear(v.parts)
	*v = customView{spec: spec, p: p, parts: parts, keeps: keeps}
	v.th = c.widgetTheme(n)
	p.th = &v.th
	n.ext = v
	st.w = Widget{Painter: p, c: c, id: nid, idx: i, v: v}
	w := &st.w
	size := image.Point{}
	if pn := c.prev(nid); pn != nil {
		size = pn.r.Size()
		p.w, p.h = float64(size.X), float64(size.Y)
		p.clip = image.Rect(0, 0, size.X, size.Y)
		w.In = c.customInput(st, nid, pn.r, c.mirrored() && !spec.KeepLTR)
	} else {
		w.In.Pinch, w.In.Pressure = 1, 1
	}
	c.assumed = append(c.assumed, assumedSize{nid, size}) // a new size: another run
	c.last, c.lastIdx = nid, i
	return w
}

// widgetTheme is the theme a Widget paints with: with the Look before it,
// and dimmed when it is disabled
func (c *Ctx) widgetTheme(n *node) Theme {
	th := c.theme
	if n.look != nil {
		c.inLook(n, func() { th = c.theme })
	}
	if n.flags&fDisabled != 0 {
		th.Text, th.Accent = th.DimText, mixed(th.DimText, th.Background, 0.4)
		th.AccentText = th.Background
	}
	return th
}

// customInput is what the pointer did to the widget of the box r
func (c *Ctx) customInput(st *customState, nid uint64, r image.Rectangle, mirror bool) WidgetInput {
	var in WidgetInput
	in.Pinch, in.Pressure = 1, 1
	if t := &c.touch; t.pen {
		in.Pen, in.Eraser = true, t.eraser
		if t.pressure > 0 {
			in.Pressure = t.pressure
		}
	} else {
		in.Touch = t.finger
	}
	in.X, in.Y = float64(c.ptr.X-r.Min.X), float64(c.ptr.Y-r.Min.Y)
	if mirror {
		in.X = float64(r.Max.X - c.ptr.X)
	}
	in.Hovered = c.hot == nid
	in.Mods = c.ev.mods
	if c.ev.kind == evMove || c.ev.kind == evUp {
		in.DX, in.DY = in.X-st.x, in.Y-st.y
	}
	st.x, st.y = in.X, in.Y
	switch c.ev.kind {
	case evDown:
		switch c.ev.btn {
		case platform.MouseButtonLeft:
			if c.active == nid {
				st.down, in.Pressed, in.DoubleClick = true, true, c.ev.dbl
				st.pressX, st.pressY, st.dragged = in.X, in.Y, false
			}
		case platform.MouseButtonRight:
			if c.hot == nid {
				st.right, in.RightPress = true, true
			}
		case platform.MouseButtonMiddle:
			in.MiddlePress = c.hot == nid
		case platform.MouseButtonBack, platform.MouseButtonForward:
			sideDown(c, nid, &st.back, &st.forward, &in.CanvasInput)
		}
	case evUp:
		switch c.ev.btn {
		case platform.MouseButtonLeft:
			in.Released = st.down
			st.down = false
		case platform.MouseButtonRight:
			in.RightReleased = st.right
			st.right = false
		case platform.MouseButtonBack, platform.MouseButtonForward:
			sideUp(c, &st.back, &st.forward, &in.CanvasInput)
		}
	case evMove:
		if st.down && math.Hypot(in.X-st.pressX, in.Y-st.pressY) > 4 {
			st.dragged = true
		}
	case evWheel:
		if c.wheelTarget == nid && !c.ev.used {
			in.Wheel, in.WheelX = c.ev.dy, c.ev.dx
			in.fineWheel(&c.ev)
			if mirror {
				in.WheelX, in.WheelFineX, in.ScrollX = -in.WheelX, -in.WheelFineX, -in.ScrollX
			}
			c.ev.used = true
		}
	case evPinch:
		if c.wheelTarget == nid {
			in.Pinch, in.PanX, in.PanY = c.ev.zoom, c.ev.wx, c.ev.wy
		}
	}
	if c.active != nid {
		st.down = false
	}
	in.Down, in.RightDown = st.down, st.right
	in.BackDown, in.ForwardDown = st.back, st.forward
	if st.down {
		in.PressX, in.PressY = st.pressX, st.pressY
		in.Dragging = st.dragged
	}
	in.Clicked = c.clicked == nid && !st.dragged
	if in.Pressed || in.Released || in.Clicked || in.RightPress || in.Wheel != 0 || in.WheelFine != 0 ||
		in.Down && (in.DX != 0 || in.DY != 0) || in.Pinch != 1 {
		c.changed = true // what it changed is shown at once
	}
	return in
}

// Focused tells whether the widget has the keyboard focus
func (w *Widget) Focused() bool { return w.c.focus == w.id }

// Disabled tells whether the widget is shown dimmed and takes no input:
// Enabled(false) before it, or in a part that is
func (w *Widget) Disabled() bool { return w.c.rec.nodes[w.idx].flags&fDisabled != 0 }

// FocusRing tells whether the widget should show that it has the focus of
// the keyboard; asking means it draws that itself, else the library rings
// its box
func (w *Widget) FocusRing() bool {
	w.v.ownRing = true
	return w.c.focus == w.id && w.c.focusRing
}

// key is the key pressed while the widget has the focus, not taken yet;
// Left and Right swapped right to left
func (w *Widget) key() (Key, bool) {
	c := w.c
	if c.focus != w.id || c.ev.kind != evKey || c.ev.used || !c.keysAllowed() {
		return 0, false
	}
	k := c.ev.key
	if c.mirrored() && !w.v.spec.KeepLTR {
		switch k {
		case platform.KeyArrowLeft:
			k = platform.KeyArrowRight
		case platform.KeyArrowRight:
			k = platform.KeyArrowLeft
		}
	}
	return k, true
}

// Key tells whether k was pressed while the widget has the focus, with
// Shift or without (see In.Mods) and no Ctrl, Alt or Cmd, and takes it.
// Right to left Left and Right are swapped (unless KeepLTR): KeyRight is
// toward the end. With Ctrl: Focused and Shortcut after the widget.
func (w *Widget) Key(k Key) bool {
	got, ok := w.key()
	if !ok || got != k || !noMods(w.c.ev.mods) {
		return false
	}
	w.In.Mods = w.c.ev.mods
	w.c.ev.used, w.c.changed = true, true
	return true
}

// Typed is the text typed while the widget has the focus, and takes it
func (w *Widget) Typed() (string, bool) {
	c := w.c
	if c.focus != w.id || c.ev.kind != evChar || c.ev.used || isMod(c.ev.mods) || !c.keysAllowed() {
		return "", false
	}
	c.ev.used, c.changed = true, true
	return string(c.ev.ch), true
}

// Activated tells whether the widget was clicked, or Space or Enter was
// pressed while it has the focus: what presses a button
func (w *Widget) Activated() bool {
	if w.In.Clicked {
		return true
	}
	return w.Key(KeySpace) || w.Key(KeyEnter)
}

// AccessSet is the number a screen reader's user set the range of Access
// to (a slider's value), to take in this run
func (w *Widget) AccessSet() (float64, bool) {
	if w.c.accSet == w.id {
		return w.c.accSetTo, true
	}
	return 0, false
}

// Access tells screen readers what the widget is now: after its input is
// handled, with its value. Without it a widget is a thing of RoleCustom
// (RoleImage if it takes no focus) named by the Label before it.
func (w *Widget) Access(a Access) {
	w.v.acc, w.v.accSet = a, true
	if a.Name != "" {
		w.c.rec.nodes[w.idx].text = a.Name // and Tester finds it by it
	}
}

// AccessPart tells screen readers of a part of the widget: a swatch, a
// chip, a segment, in the box (x, y, w, h) of the widget's painter. It is
// found by its Name with Tester too.
func (w *Widget) AccessPart(a Access, x, y, wd, h float64) {
	b := image.Rect(int(math.Floor(x)), int(math.Floor(y)), int(math.Ceil(x+wd)), int(math.Ceil(y+h)))
	w.v.parts = append(w.v.parts, customPart{a: a, box: b})
}

// Unmirrored draws what f draws in the box (x, y, w, h) as it is in a
// window laid out right to left, only moved to where the box is mirrored:
// a check mark, a digit drawn by lines, an icon that points nowhere. Texts
// are kept readable without it.
func (w *Widget) Unmirrored(x, y, wd, h float64, f func()) {
	from := len(w.ops)
	f()
	b := image.Rect(int(math.Floor(x)), int(math.Floor(y)), int(math.Ceil(x+wd)), int(math.Ceil(y+h)))
	w.v.keeps = append(w.v.keeps, customKeep{from, len(w.ops), b})
}

// MeasureText is the width and the line height of s in a style and a size
// (0: the theme's): for the natural size of a widget of one's own
func (c *Ctx) MeasureText(s string, style FontStyle, size float64) (w, h float64) {
	if size <= 0 {
		size = c.theme.FontSize
	}
	f := fontSpec{style, size}
	_, lh := c.lineMetrics(f)
	return c.measure(s, f), lh
}

// StateOf is the record of type T kept for the key in the current id
// scope: made zero on its first run, kept while some run of view asks for
// it, dropped after a run that does not. The state of a widget of one's
// own, by its id, which the program need not keep:
//
//	st := ui.StateOf[knobState](u, id)
func StateOf[T any](u *Ctx, key string) *T {
	return state[T](u, mix(u.idOf(key), 0x57A7E0F))
}

// FocusInside tells whether the keyboard focus is on the widget just added
// or, after a Col, Row, Wrap or Grid, on a widget in it: a field made of
// others lights its frame
func (c *Ctx) FocusInside() bool {
	if c.last == 0 || c.focus == 0 {
		return false
	}
	if c.focus == c.last {
		return true
	}
	t := c.rec
	i, ok := t.byID[c.focus]
	if !ok {
		return false
	}
	for a := t.nodes[i].parent; a >= 0; a = t.nodes[a].parent {
		if a == c.lastIdx {
			return true
		}
	}
	return false
}

// --- The layout, the painting, the readers --------------------------------------

func customOf(n *node) *customView {
	v, _ := n.ext.(*customView)
	if v == nil {
		return &customView{}
	}
	return v
}

func (c *Ctx) measureCustom(n *node) {
	s := customOf(n).spec
	h := s.Height
	if h <= 0 {
		h = c.theme.ControlHeight
	}
	w := s.Width
	if w <= 0 {
		w = h
	}
	n.nw, n.nh = w, h
}

// customWeight is the share of free space of a Widget
func customWeight(n *node) float64 { return customOf(n).spec.Grow }

// customFills tells whether a Widget fills its column across (FillX), or
// its row (FillY)
func customFills(n *node, row bool) bool {
	if row {
		return customOf(n).spec.FillY
	}
	return customOf(n).spec.FillX
}

// customDrags tells whether a finger drags the widget
func customDrags(n *node) bool { return customOf(n).spec.Drags }

func (c *Ctx) paintCustom(p *painter, n *node) {
	v, ok := n.ext.(*customView)
	if !ok || v.p == nil {
		return
	}
	if f := p.flip; f != nil && v.spec.KeepLTR {
		p.flip = nil
		defer func() { p.flip = f }()
	}
	old := p.clip
	clip := old.Intersect(n.r)
	ops := v.p.ops
	keep := 0
	for k := range ops {
		if f := p.flip; f != nil { // what is kept from mirroring: moved
			for keep < len(v.keeps) && v.keeps[keep].to <= k {
				keep++
			}
			f.keep = image.Rectangle{}
			if keep < len(v.keeps) && v.keeps[keep].from <= k {
				f.keep = v.keeps[keep].box.Add(n.r.Min)
			}
		}
		if ops[k].op == opLayer && p.flip != nil { // mirrored: by its items
			c.paintOps(p, ops[k].x.layer.p.ops, n.r.Min, clip)
			continue
		}
		c.paintOps(p, ops[k:k+1], n.r.Min, clip)
	}
	if p.flip != nil {
		p.flip.keep = image.Rectangle{}
	}
	p.clip = old
	if c.focus == n.id && c.focusRing && !v.ownRing && n.flags&fFocus != 0 {
		p.stroke(n.r.Inset(-2), c.theme.Radius+1, 1.5, c.theme.Accent)
	}
}

// partBox is the box of a part of a Widget in the window
func (c *Ctx) customPartBox(n *node, k int) image.Rectangle {
	v := customOf(n)
	if k < 0 || k >= len(v.parts) {
		return n.r
	}
	b := v.parts[k].box.Add(n.r.Min)
	if c.mirrored() && !v.spec.KeepLTR {
		b = flipX(b, n.r.Min.X+n.r.Max.X)
	}
	return b
}

// accCustom tells a reader of a Widget
func (c *Ctx) accCustom(a *accNode, i int32) {
	n := &c.shown.nodes[i]
	v := customOf(n)
	acc := v.acc
	c.accFill(a, &acc)
	if a.Role == platform.RoleNone {
		a.Role = platform.RoleCustom
		if n.flags&(fFocus|fDisabled) == 0 {
			a.Role = platform.RoleImage
		}
	}
	if acc.Name == "" {
		a.Name = c.accLabel(i)
	}
	if a.Range && n.flags&fFocus != 0 {
		a.Editable = true
	}
}

// accFill puts what Access says into the node
func (c *Ctx) accFill(a *accNode, acc *Access) {
	a.Role, a.Name = acc.Role, acc.Name
	if acc.Help != "" {
		a.Help = acc.Help
	}
	if acc.Value != "" {
		a.Value, a.HasValue = acc.Value, true
	}
	if acc.Max > acc.Min {
		a.Range, a.Min, a.Max, a.Num = true, acc.Min, acc.Max, acc.Num
		if acc.Value == "" {
			a.Value, a.HasValue = strconv.FormatFloat(acc.Num, 'g', 6, 64), true
		}
	}
	a.Checked, a.Selected, a.Expanded = acc.Checked, acc.Selected, acc.Expanded
	switch acc.Role {
	case RoleButton, RoleCheckBox, RoleRadio, RoleLink, RoleTab, RoleListItem:
		a.Invoke = true
	}
}

// accCustomParts tells a reader of the parts of a Widget
func (c *Ctx) accCustomParts(t *accTree, a *accNode, i int32) {
	n := &c.shown.nodes[i]
	v := customOf(n)
	for k := range v.parts {
		pa := &v.parts[k].a
		p := &accNode{ni: i, part: k}
		c.accFill(p, pa)
		p.ID = partID(n.id, k)
		p.Disabled = a.Disabled
		p.Index, p.Count = k+1, len(v.parts)
		p.Bounds = c.customPartBox(n, k)
		p.Invoke = true
		t.add(a, p)
	}
}

// customFocus is the part a reader takes as having the focus: the current
func (c *Ctx) customFocus(n *node) (uint64, bool) {
	for k, p := range customOf(n).parts {
		if p.a.Current {
			return partID(n.id, k), true
		}
	}
	return 0, false
}

// customPart is the box of the part of a Widget named s, for Tester.Find
func (c *Ctx) customPart(n *node, s string) (image.Rectangle, bool) {
	for k, p := range customOf(n).parts {
		if p.a.Name == s {
			return c.customPartBox(n, k), true
		}
	}
	return image.Rectangle{}, false
}

// dumpCustom is what Dump says of a Widget
func dumpCustom(n *node) string {
	v := customOf(n)
	s := ""
	if v.accSet {
		if r := roleNames[v.acc.Role]; r != "" {
			s += " role=" + r
		}
		if v.acc.Value != "" {
			s += fmt.Sprintf(" value=%q", v.acc.Value)
		} else if v.acc.Max > v.acc.Min {
			s += " value=" + strconv.FormatFloat(v.acc.Num, 'g', 6, 64)
		}
	}
	for _, p := range v.parts {
		if p.a.Selected == platform.AccessYes || p.a.Checked == platform.AccessYes {
			s += fmt.Sprintf(" on=%q", p.a.Name)
		}
	}
	return s
}

func init() {
	kindNames[kCustom] = "widget"
	roleNames[platform.RoleCustom] = "custom"
}
