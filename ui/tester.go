package ui

import (
	"image"

	"github.com/randstev/vgoui/internal/platform"
)

// Tester runs a window without a display, for tests: scripted input, the
// tree the user would see, the picture.
type Tester struct {
	Ctx *Ctx
	w   *platform.HeadlessWindow
}

// NewTester opens a headless window running view. Every window of the
// program is headless after it.
func NewTester(opts Options, view func(u *Ctx)) *Tester {
	platform.SetHeadless()
	c := Open(opts, view)
	return &Tester{Ctx: c, w: rawWin(c.win).(*platform.HeadlessWindow)}
}

// Find returns the box of the first node of the shown tree (the overlay
// first) whose text, or the label or id it was made from, is s; also a
// tab, a segment, or the title of a table's column
func (t *Tester) Find(s string) (image.Rectangle, bool) {
	tr := t.Ctx.shown
	var found image.Rectangle
	ok := false
	var walk func(i int32)
	walk = func(i int32) {
		if ok {
			return
		}
		n := &tr.nodes[i]
		if i > rootOverlay && (n.text == s || n.key == s) {
			found, ok = n.r, true
			return
		}
		if r, in := t.part(n, s); in {
			found, ok = t.Ctx.rtlBox(n.r, r), true
			return
		}
		if n.kind == kTabs { // a tab by its name
			for j, name := range n.items {
				if name == s {
					found, ok = t.Ctx.rtlBox(n.r, t.Ctx.tabsBox(n.r, n.items, j)), true
					return
				}
			}
		}
		tr.children(i, walk)
	}
	if len(tr.nodes) > rootOverlay {
		walk(rootOverlay)
		walk(rootMain)
	}
	return found, ok
}

// part is a part of a widget that is no node of its own: a segment, a tab
// of a TabBar, the title of a table's column
func (t *Tester) part(n *node, s string) (image.Rectangle, bool) {
	c := t.Ctx
	switch n.kind {
	case kSegments:
		for k, name := range n.items {
			if name == s {
				w := n.r.Dx()
				return image.Rect(n.r.Min.X+w*k/len(n.items), n.r.Min.Y, n.r.Min.X+w*(k+1)/len(n.items), n.r.Max.Y), true
			}
		}
	case kTabBar:
		for k, name := range n.items {
			if name == s {
				return c.tabBox(n.r, n.items, k), true
			}
		}
	case kToast:
		if n.short == s && s != "" { // the button of a ToastAction
			return c.toastActBox(n), true
		}
	case kTabStrip:
		for k, name := range n.items {
			if b := c.stripPart(n, k); name == s && !b.Empty() {
				return b, true
			}
		}
	case kCustom:
		return c.customPart(n, s)
	case kSteps:
		for k, name := range n.items {
			if name == s {
				return stepBox(n.r, len(n.items), k), true
			}
		}
	}
	return image.Rectangle{}, false
}

// Click moves the pointer to the centre of the node found by s and clicks
func (t *Tester) Click(s string) bool {
	r, ok := t.Find(s)
	if !ok {
		return false
	}
	p := r.Min.Add(r.Size().Div(2))
	t.ClickAt(p.X, p.Y)
	return true
}

// ClickAt moves the pointer to (x, y) and clicks the left button
func (t *Tester) ClickAt(x, y int) {
	t.mouseMove(x, y)
	t.mouseDown(platform.MouseButtonLeft, x, y)
	t.mouseUp(platform.MouseButtonLeft, x, y)
}

// DoubleClickAt double-clicks at (x, y), as the system sends it
func (t *Tester) DoubleClickAt(x, y int) {
	t.ClickAt(x, y)
	t.mouseDblClick(platform.MouseButtonLeft, x, y)
	t.mouseUp(platform.MouseButtonLeft, x, y)
}

// RightClickAt moves the pointer to (x, y) and clicks the right button
func (t *Tester) RightClickAt(x, y int) {
	t.mouseMove(x, y)
	t.mouseDown(platform.MouseButtonRight, x, y)
	t.mouseUp(platform.MouseButtonRight, x, y)
}

// BackClickAt moves the pointer to (x, y) and clicks the back button of the
// mouse (a side button)
func (t *Tester) BackClickAt(x, y int) {
	t.mouseMove(x, y)
	t.mouseDown(platform.MouseButtonBack, x, y)
	t.mouseUp(platform.MouseButtonBack, x, y)
}

// ForwardClickAt clicks the forward button of the mouse at (x, y)
func (t *Tester) ForwardClickAt(x, y int) {
	t.mouseMove(x, y)
	t.mouseDown(platform.MouseButtonForward, x, y)
	t.mouseUp(platform.MouseButtonForward, x, y)
}

// Drag presses at (x0, y0), moves to (x1, y1) and releases there
func (t *Tester) Drag(x0, y0, x1, y1 int) {
	t.mouseMove(x0, y0)
	t.mouseDown(platform.MouseButtonLeft, x0, y0)
	t.mouseMove((x0+x1)/2, (y0+y1)/2)
	t.mouseMove(x1, y1)
	t.mouseUp(platform.MouseButtonLeft, x1, y1)
}

// Drop drops files on the window at (x, y), as from a file manager
func (t *Tester) Drop(files []string, x, y int) { w, x, y := t.at(x, y); w.DropFiles(files, x, y) }

// Hold sets the modifier keys held for the clicks that follow
func (t *Tester) Hold(m Mods) { t.top().SetModifiers(m) }

// Move moves the pointer
func (t *Tester) Move(x, y int) { t.mouseMove(x, y) }

// Wheel turns the wheel by notches (positive: up) where the pointer is
func (t *Tester) Wheel(dy int) { t.top().MouseWheel(0, dy) }

// WheelFine turns the wheel by parts of a notch, as a touchpad does
func (t *Tester) WheelFine(dx, dy float64) { t.top().MouseWheelFine(dx, dy) }

// Scroll scrolls by logical pixels, as a touchpad of a Mac does
func (t *Tester) Scroll(dx, dy float64) { t.top().Scroll(dx, dy) }

// TextInput is where the input method is told the caret is, in logical
// pixels of the window; false while nothing takes text
func (t *Tester) TextInput() (image.Rectangle, bool) {
	x, y, w, h := t.top().TextInputRect()
	return image.Rect(x, y, x+w, y+h), t.top().TextInputActive()
}

// Touch is a finger on a touch screen: it touches at the first point,
// moves through the rest and leaves
func (t *Tester) Touch(points ...image.Point) {
	ev := platform.TouchEvent{ID: 1, Contact: true}
	for i, p := range points {
		_, x, y := t.at(p.X, p.Y)
		ev.X, ev.Y = float64(x), float64(y)
		ev.Kind = platform.TouchMove
		if i == 0 {
			ev.Kind = platform.TouchDown
		}
		t.top().Touch(ev)
	}
	ev.Kind = platform.TouchUp
	t.top().Touch(ev)
}

// Compose is the input method composing a text; Type "" then types it
func (t *Tester) Compose(text string) { t.top().Compose(text, len(text)) }

// EndSession is the user shutting the computer down; false: the program
// holds it (HoldShutdown)
func (t *Tester) EndSession() bool { return t.w.EndSession() }

// Type types the text as characters
func (t *Tester) Type(s string) {
	for _, r := range s {
		t.top().Char(r)
	}
}

// Key presses and releases a key
func (t *Tester) Key(k Key, mods Mods) {
	t.top().SetModifiers(mods)
	t.top().KeyDown(k, mods)
	t.top().KeyUp(k, mods)
	t.top().SetModifiers(Mods{})
}

// Resize changes the window's size as the user would
func (t *Tester) Resize(w, h int) { t.w.UserResize(w, h) }

// Tick runs the timers once (the caret, the tooltip)
func (t *Tester) Tick() { platform.TickHeadlessTimers() }

// Settle runs what other goroutines posted (Wake)
func (t *Tester) Settle() { platform.RunHeadlessPosted() }

// Answer is what the next file dialog (OpenFile, SaveFile, SelectFolder)
// gives; without it a dialog is cancelled. The dialog comes with Settle.
func (t *Tester) Answer(paths ...string) {
	platform.Headless.Files = append(platform.Headless.Files, paths)
}

// Notification is the last notification shown; click tells to click it
func (t *Tester) Notification(click bool) (title, text string) {
	h := &platform.Headless
	if n := len(h.Notifications); n > 0 {
		title, text = h.Notifications[n-1][0], h.Notifications[n-1][1]
	}
	if click {
		h.ClickNotification()
	}
	return title, text
}

// Hotkey presses a key as if in another program; whether Hotkey has it
func (t *Tester) Hotkey(k Key, m Mods) bool { return platform.Headless.PressHotkey(m, k) }

// TrayClick clicks the program's icon in the tray; whether there is one
func (t *Tester) TrayClick() bool { return platform.Headless.TrayClick() }

// TrayPick picks an item of the menu of the icon in the tray
func (t *Tester) TrayPick(text string) bool { return platform.Headless.TrayPick(text) }

// SystemDark makes the theme of the desktop dark or light
func (t *Tester) SystemDark(on bool) { platform.Headless.SetDark(on) }

// Opened are the addresses and files OpenURL was given
func (t *Tester) Opened() []string { return platform.Headless.Opened }

// RequestClose presses the window's close button; whether it closed
func (t *Tester) RequestClose() bool { return t.w.RequestClose() }

// RequestMinimize presses the window's minimize button; whether it minimized
func (t *Tester) RequestMinimize() bool { return t.w.RequestMinimize() }

// Title is the window's title
func (t *Tester) Title() string { return t.w.Title() }

// Badge is the text of the program's icon (SetBadge)
func (t *Tester) Badge() string { return t.w.Badge() }

// Render paints the window and returns the picture
func (t *Tester) Render() *image.RGBA { return t.w.Render() }

// Redraw draws the whole window anew and returns the picture: it must be
// what Render, which draws only what changed, gave
func (t *Tester) Redraw() *image.RGBA {
	t.Ctx.themeChange = true
	return t.w.Render()
}

// Paint draws what changed, as the system would, without a copy of the
// picture: for benchmarks
func (t *Tester) Paint() { t.w.Paint() }

// Close closes the window
func (t *Tester) Close() { t.Ctx.Close() }

// top is the window that has the input: of the top dialog with a window of
// its own, or the main one
func (t *Tester) top() *platform.HeadlessWindow {
	return rawWin(t.Ctx.inputWin()).(*platform.HeadlessWindow)
}

// at is the window of the point and the point in it
func (t *Tester) at(x, y int) (*platform.HeadlessWindow, int, int) {
	z := zoomWin{c: t.Ctx}
	for _, d := range t.Ctx.dialogWins {
		if x >= d.org.X-dialogSpan/2 && x < d.org.X+dialogSpan/2 {
			return rawWin(d.win).(*platform.HeadlessWindow), z.out(x - d.org.X), z.out(y - d.org.Y)
		}
	}
	return t.w, z.out(x), z.out(y)
}

func (t *Tester) mouseMove(x, y int) {
	w, x, y := t.at(x, y)
	w.MouseMove(x, y)
}

func (t *Tester) mouseDown(b platform.MouseButton, x, y int) {
	w, x, y := t.at(x, y)
	w.MouseDown(b, x, y)
}

func (t *Tester) mouseUp(b platform.MouseButton, x, y int) {
	w, x, y := t.at(x, y)
	w.MouseUp(b, x, y)
}

func (t *Tester) mouseDblClick(b platform.MouseButton, x, y int) {
	w, x, y := t.at(x, y)
	w.MouseDblClick(b, x, y)
}

// RenderDialog is the picture of the top dialog that has a window of its
// own (Options.Dialogs), nil if there is none
func (t *Tester) RenderDialog() *image.RGBA {
	if t.top() == t.w {
		return nil
	}
	return t.top().Render()
}

// CloseDialog presses the close button of that dialog's window
func (t *Tester) CloseDialog() {
	if w := t.top(); w != t.w {
		w.RequestClose()
	}
}
