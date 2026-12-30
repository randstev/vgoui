package platform

import (
	"image"
	"image/color"
	"image/draw"
	"strconv"
	"time"

	"github.com/ebitengine/purego/objc"
)

// Darwin/Cocoa implementation; window chrome and bridges live in cocoa_darwin.go.

type windowId int
type nativeWindowPlatform struct {
	// textInputRect is the caret, for the input method (SetTextInputRect)
	textInputRect [4]int

	lastCapsLockState bool
	lastNumLockState  bool

	keyModifiers KeyModifiers

	// bgColor clears the frame before onPaint
	bgColor color.RGBA

	// paintBuffer is the frame painted in drawRect:, kept from frame to
	// frame. CGImage gets a copy of it (see newCGImageRGBA), so it is free
	// again once drawRect: returns.
	paintBuffer []byte
	underlays   []Underlay // of the frame being painted

	// maximizing is set while zoom: animates the window to the maximized
	// frame: AppKit reports isZoomed only at the end, and the frames on the
	// way must not count as the normal size (Form.State, RememberState)
	maximizing bool
	// zooms counts the zoom: calls: the time limit of an older one leaves a
	// newer one alone
	zooms int

	// ownMinimize: MinimizeWindow minimizes it, not the user; hidden: Hide
	// was called (see go_on_minimize_request)
	ownMinimize, hidden bool

	// modalParent is the window this dialog was shown over (ShowModal);
	// modalChildren are the dialogs open over this window: it takes no
	// input meanwhile (see inputWindow). Main thread only.
	modalParent   *nativeWindow
	modalChildren []*nativeWindow
	// dialog: SetDialogFrame was called
	dialog bool

	// holdReason: what would be lost if the session ended now
	holdReason string

	// closed is set when the window closes; done is closed then too, for
	// Exec calls from other goroutines
	closed bool
	done   chan struct{}
}

var hwnds map[windowId]*nativeWindow

func init() {
	hwnds = make(map[windowId]*nativeWindow)
}

/////////////////////////////////////////////////////
// Window creation and management

// width, height: client/content size (setContentSize), same units as OnResize on this platform.
func createWindow(title string, posX int, posY int, width int, height int, center bool, maximized bool) *nativeWindow {
	var c nativeWindow

	c.showMaximized = maximized

	c.platform.bgColor = color.RGBA{0, 50, 0, 255}
	c.platform.done = make(chan struct{})

	c.hwnd = initWindow()
	// Register before Resize so ObjC-triggered go_on_resize reaches Go with a populated hwnds map.
	hwnds[c.hwnd] = &c

	// The first layout is for the screen's pixels already
	c.scale = backingScale(cocoaWindows[int(c.hwnd)])

	c.Resize(width, height)
	c.windowWidth = int(width)
	c.windowHeight = int(height)
	// Re-read in case AppKit adjusted the content rect by a pixel.
	if w, h := c.requestWindowSize(); w >= 0 && h >= 0 {
		c.windowWidth, c.windowHeight = w, h
	}

	c.SetTitle(title)

	// Maximized by the first Show, as on Windows: the form puts the window
	// in its place first, and zoom: keeps the frame it starts from as the
	// one Restore goes back to
	if center {
		c.MoveToCenterOfScreen()
	} else {
		c.Move(posX, posY)
	}

	c.windowPosX, c.windowPosY = c.requestWindowPosition()
	return &c
}

// SetTimer has OnTimer called once, after d; a negative d: never
func (c *nativeWindow) SetTimer(d time.Duration) {
	if d < 0 {
		stopTimer(c.hwnd)
		return
	}
	startTimer(c.hwnd, max(float64(d.Milliseconds()), 1))
}

// SetFullscreen moves the window to a space of its own, or back
func (c *nativeWindow) SetFullscreen(on bool) {
	if on == c.IsFullscreen() {
		return
	}
	runOnMainSync(func() {
		if win, ok := cocoaWindows[int(c.hwnd)]; ok {
			const primary = 1 << 7 // NSWindowCollectionBehaviorFullScreenPrimary
			win.Send(objc.RegisterName("setCollectionBehavior:"), uint(primary))
			win.Send(objc.RegisterName("toggleFullScreen:"), objc.ID(0))
		}
	})
}

func (c *nativeWindow) IsFullscreen() bool {
	on := false
	runOnMainSync(func() {
		if win, ok := cocoaWindows[int(c.hwnd)]; ok {
			const styleFullScreen = 1 << 14
			on = objc.Send[uint](win, objc.RegisterName("styleMask"))&styleFullScreen != 0
		}
	})
	return on
}

func (c *nativeWindow) SetOpacity(opacity float64) {
	runOnMainSync(func() {
		if win, ok := cocoaWindows[int(c.hwnd)]; ok {
			win.Send(objc.RegisterName("setAlphaValue:"), max(0, min(opacity, 1)))
		}
	})
}

// SetProgress shows the progress on the icon in the dock, which has only
// a badge for it
func (c *nativeWindow) SetProgress(frac float64) {
	label := ""
	if frac >= 0 {
		label = strconv.Itoa(int(min(frac, 1)*100)) + "%"
	}
	runOnMainSync(func() {
		withAutoreleasePool(func() {
			tile := objc.ID(clsNSApplication).Send(selSharedApplication).Send(objc.RegisterName("dockTile"))
			tile.Send(objc.RegisterName("setBadgeLabel:"), goStringToNS(label))
		})
	})
}

// SetBadge shows the text on the icon in the dock
func (c *nativeWindow) SetBadge(text string, icon *image.RGBA) {
	runOnMainSync(func() {
		withAutoreleasePool(func() {
			tile := objc.ID(clsNSApplication).Send(selSharedApplication).Send(objc.RegisterName("dockTile"))
			tile.Send(objc.RegisterName("setBadgeLabel:"), goStringToNS(text))
		})
	})
}

func (c *nativeWindow) Show() {
	c.platform.ownMinimize, c.platform.hidden = false, false
	showWindow(c.hwnd)
	if c.showMaximized {
		c.showMaximized = false
		runOnMainSync(c.MaximizeWindow)
	}
}

// Hide orders the window out until the next Show. It stays open meanwhile.
func (c *nativeWindow) Hide() {
	c.platform.hidden = true
	hideWindow(c.hwnd)
}

// Update and Close may be called from any goroutine (see Window): AppKit
// and the window maps belong to the main thread, so from another one they
// run there, without waiting (a wait could deadlock with a main thread
// waiting for the caller).
func (c *nativeWindow) Update() {
	onMainThread(func() { updateWindow(c.hwnd) })
}

// Exec waits until the window is closed. On the main thread it runs the
// event loop meanwhile, serving all the windows; on another goroutine it
// just waits. The same as on Linux and Windows: the application doesn't
// quit when a window closes, the code after Exec runs.
func (c *nativeWindow) Exec() {
	if !isMainThread() {
		<-c.platform.done
		return
	}
	runLoopUntil(func() bool { return c.platform.closed })
}

func (c *nativeWindow) Close() bool {
	onMainThread(func() {
		p := c.platform.modalParent
		key := p != nil && isKeyWindow(c.hwnd)
		closeWindowById(c.hwnd)
		if key && !p.platform.closed { // back to what it was over
			if t := p.topDialog(); t != nil {
				p = t
			}
			makeWindowKey(p.hwnd, false)
		}
	})
	return true
}

// onMainThread runs f at once on the main thread, later from another one
func onMainThread(f func()) {
	if isMainThread() {
		f()
		return
	}
	dispatchAsyncMain(f)
}

// ShowModal shows the window as a modal dialog over parent and returns at
// once, as on Linux and Windows: no modal session of AppKit, whose loop
// would keep the caller. The callbacks of parent get no input while the
// dialog is open, and the keyboard comes back to the dialog when parent
// takes it (see inputWindow, go_on_window_activate).
func (c *nativeWindow) ShowModal(parent Window) {
	runOnMainSync(func() {
		if c.platform.closed {
			return
		}
		if p, ok := parent.(*nativeWindow); ok && p != nil && !p.platform.closed && c.platform.modalParent == nil {
			c.platform.modalParent = p
			p.platform.modalChildren = append(p.platform.modalChildren, c)
		}
		showDialogWindow(c.hwnd)
	})
}

// topDialog is the deepest dialog open over the window, nil if there is none
func (c *nativeWindow) topDialog() *nativeWindow {
	var top *nativeWindow
	for n := len(c.platform.modalChildren); n > 0; n = len(top.platform.modalChildren) {
		if top == nil {
			top = c.platform.modalChildren[n-1]
		} else {
			top = top.platform.modalChildren[n-1]
		}
	}
	return top
}

// SetDialogFrame gives the window the frame of a dialog, of a fixed size
func (c *nativeWindow) SetDialogFrame() {
	c.platform.dialog = true
	setDialogFrame(c.hwnd)
}

///////////////////////////////////////////////////
// Window appearance

func (c *nativeWindow) SetTitle(title string) {
	setWindowTitle(c.hwnd, title)
}

func (c *nativeWindow) SetAppIcon(icon *image.RGBA) {
	bounds := icon.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	rgba := image.NewRGBA(bounds)
	draw.Draw(rgba, bounds, icon, bounds.Min, draw.Src)

	setAppIconFromRGBA(rgba.Pix, width, height)
}

func (c *nativeWindow) SetBackgroundColor(color color.RGBA) {
	c.platform.bgColor = color
	c.Update()
}

func (c *nativeWindow) SetMouseCursor(cursor MouseCursor) {
	c.currentCursor = cursor
	c.macSetMouseCursor(c.currentCursor)
}

// Maps MouseCursor kinds to IDs consumed by cocoa_darwin.go's setMacCursor.
func (c *nativeWindow) macSetMouseCursor(cursor MouseCursor) {
	if c.lastSetCursor == cursor {
		return
	}
	c.lastSetCursor = cursor
	setMacCursor(macCursorType(c.currentCursor))
}

// macCursorType maps the cursor kind to setMacCursor's cursor type.
func macCursorType(cursor MouseCursor) int {
	switch cursor {
	case MouseCursorArrow:
		return 1
	case MouseCursorPointer:
		return 2
	case MouseCursorResizeHor:
		return 3
	case MouseCursorResizeVer:
		return 4
	case MouseCursorIBeam:
		return 5
	case MouseCursorCross:
		return 6
	case MouseCursorMove:
		return 7
	}
	return 0
}

/////////////////////////////////////////////////////
// Window position and size

func (c *nativeWindow) Move(x, y int) {
	setWindowPosition(c.hwnd, x, y)
}

// MoveClient puts the corner of the client area at a point of ClientToScreen
func (c *nativeWindow) MoveClient(x, y int) {
	moveClientArea(c.hwnd, x, y)
}

func (c *nativeWindow) MoveToCenterOfScreen() { centerWindow(c.hwnd) }

func (c *nativeWindow) Resize(width, height int) {
	if c.platform.dialog { // its title bar stays where it is
		x, y := c.ClientToScreen(0, 0)
		defer c.MoveClient(x, y)
	}
	setWindowSize(c.hwnd, width, height) // NSWindow setContentSize
}

// SetMinSize keeps the user from making the content of the window smaller
// than width x height (NSWindow setContentMinSize)
func (c *nativeWindow) SetMinSize(width, height int) {
	setWindowMinSize(c.hwnd, width, height)
}

func (c *nativeWindow) MinimizeWindow() {
	c.platform.ownMinimize = true
	minimizeWindow(c.hwnd)
}

func (c *nativeWindow) MaximizeWindow() {
	maximizeWindow(c.hwnd)
}

func (c *nativeWindow) RestoreWindow() {
	restoreWindow(c.hwnd)
}

func (c *nativeWindow) SetDarkMode(dark bool) {
	setWindowDarkMode(c.hwnd, dark)
}

func (c *nativeWindow) SetAlwaysOnTop(onTop bool) {
	setWindowAlwaysOnTop(c.hwnd, onTop)
}

func (c *nativeWindow) RequestAttention() {
	requestUserAttention()
}

func (c *nativeWindow) Beep() {
	systemBeep()
}

// SetAllowMinimize shows or hides the titlebar's miniaturize button, e.g. for
// dialog-style windows that shouldn't offer it.
func (c *nativeWindow) SetAllowMinimize(allow bool) {
	setWindowAllowMinimize(c.hwnd, allow)
}

// SetAllowMaximize shows or hides the titlebar's zoom button, e.g. for
// dialog-style windows that shouldn't offer it.
func (c *nativeWindow) SetAllowMaximize(allow bool) {
	setWindowAllowMaximize(c.hwnd, allow)
}

//////////////////////////////////////////////////
// Window information

// Client-area size; updated from go_on_resize (contentLayoutRect).
func (c *nativeWindow) Size() (width, height int) {
	return c.windowWidth, c.windowHeight
}

func (c *nativeWindow) Pos() (x, y int) {
	return c.windowPosX, c.windowPosY
}

func (c *nativeWindow) PosX() int {
	return c.windowPosX
}

func (c *nativeWindow) PosY() int {
	return c.windowPosY
}

func (c *nativeWindow) Width() int {
	return c.windowWidth
}

func (c *nativeWindow) Height() int {
	return c.windowHeight
}

func (c *nativeWindow) IsMaximized() bool {
	return c.platform.maximizing || isWindowZoomed(c.hwnd)
}

// KeyModifiers is the state of the keys right now: [NSEvent modifierFlags]
func (c *nativeWindow) KeyModifiers() KeyModifiers {
	// modifierFlags reports the keys held in any application
	if !isKeyWindow(c.hwnd) {
		return KeyModifiers{}
	}
	flags := objc.Send[uint64](objc.ID(objc.GetClass("NSEvent")), objc.RegisterName("modifierFlags"))
	return KeyModifiers{
		Shift: flags&nsEventModifierFlagShift != 0,
		Ctrl:  flags&nsEventModifierFlagControl != 0,
		Alt:   flags&nsEventModifierFlagOption != 0,
		Cmd:   flags&nsEventModifierFlagCommand != 0,
	}
}

func (c *nativeWindow) DrawTimeUs() int64 {
	drawTimeAvg := int64(0)
	count := 0
	for _, t := range c.drawTimes {
		if t == 0 {
			continue
		}
		drawTimeAvg += t
		count++
	}
	if count == 0 {
		return 0
	}
	drawTimeAvg = drawTimeAvg / int64(count)
	return drawTimeAvg
}

func (c *nativeWindow) SystemHandle() any {
	return nil
}

func (c *nativeWindow) ClientToScreen(x, y int) (int, int) {
	var originX, originY int
	runOnMainSync(func() {
		originX, originY = getClientOrigin(c.hwnd)
	})
	return originX + x, originY + y
}

func (c *nativeWindow) ScreenWorkArea(x, y int) (areaX, areaY, areaW, areaH int) {
	runOnMainSync(func() {
		areaX, areaY, areaW, areaH = getScreenWorkArea(x, y)
	})
	return
}

// SetTextInputRect keeps the caret for the input method
func (c *nativeWindow) SetTextInputRect(x, y, width, height int) {
	c.platform.textInputRect = [4]int{x, y, width, height}
	c.moveTextInput()
}

// SetShutdownReason: while there is a reason, the user's logging out stops
// at this window
func (c *nativeWindow) SetShutdownReason(reason string) { c.platform.holdReason = reason }
