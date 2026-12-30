//go:build linux
// +build linux

package platform

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/image/draw"
)

type windowId uintptr

type nativeWindowPlatform struct {
	display uintptr
	window  uintptr
	screen  int32

	closed bool
	// Set by Close(), possibly from another goroutine; the event loop closes
	// the window once the current callback returns (see idle)
	closeRequested int32

	lastMouseDownX      int
	lastMouseDownY      int
	lastMouseDownButton MouseButton
	lastMouseDownTime   time.Time

	// The window is painted once all the pending events are handled, so a
	// burst of Expose events or Update calls results in one paint. Atomic:
	// Update may be called from any goroutine.
	needPaint atomic.Bool

	// The size of the last ConfigureNotify, applied (laid out) once all the
	// pending events are handled: a window being resized gets many of them
	pendingResize               bool
	pendingWidth, pendingHeight int

	wmProtocols    uintptr
	wmDeleteWindow uintptr

	prevSetPosX int
	prevSetPosY int

	netWMState              uintptr
	netWMStateMaximizedHorz uintptr
	netWMStateMaximizedVert uintptr
	netWMStateHidden        uintptr

	// minimized is what _NET_WM_STATE said last; ownMinimize: MinimizeWindow
	// asked for it, not the user
	minimized, ownMinimize bool

	// initialStates are the _NET_WM_STATE atoms asked for before the first
	// map (modal, fullscreen, above...): Show writes them all at once
	initialStates []uintptr

	// Per-window paint surface, sized to the window's current dimensions.
	canvasBuffer []byte
	// exposed: the screen lost the window's picture, the next frame is shown whole
	exposed bool
	// fullscreen is what SetFullscreen asked last
	fullscreen bool
	// Gets the painted frames to the X server
	presenter presenter
	bgColor   color.RGBA

	// setWindowDecorations() sets the minimize/maximize _MOTIF_WM_HINTS bits
	// together as one property, so SetAllowMinimize/SetAllowMaximize each
	// need the other's last-set value on hand to avoid clobbering it.
	allowMinimize bool
	allowMaximize bool

	// focused: the window has the keyboard focus (FocusIn/FocusOut); the
	// modifiers held while another window is active are not ours
	focused bool

	// shown is set by Show(): the event loop runs the timer and paints only
	// the shown windows. done is closed once the window is closed, for Exec
	// calls from other goroutines.
	shown      bool
	mappedOnce bool // the window was shown at least once: the initial state is set

	// A window shown maximized is not painted until the window manager gives it
	// the full size (a resize or the first Expose): otherwise the first frame is
	// laid out for the normal size in a corner of the big window.
	// awaitDeadline ends the wait without a WM
	awaitMaximize bool
	awaitDeadline time.Time
	done          chan struct{}

	// modalChildCount counts this window's currently-open ShowModal children.
	// While > 0, the event loop drops keyboard/mouse callbacks for this window:
	// kwin_x11 (and apparently other Linux WMs) accepts _NET_WM_STATE_MODAL
	// and withholds keyboard focus from the parent, but still happily
	// delivers pointer button/motion events straight to it, so the library has to
	// enforce the block itself.
	modalChildCount int32

	// dnd is a drag from another application over the window, see dnd_linux.go
	dnd dndState

	// ic is the window's input context, see ime_linux.go
	ic uintptr

	// modalParent is the window this dialog was shown modally over (set by
	// ShowModal), kept so doClose can decrement its modalChildCount and
	// un-block it again once this dialog closes.
	modalParent *nativeWindow

	// modalChildren are the dialogs open modally over this window: showing
	// it again (e.g. to bring it to the front) raises them over it, else a
	// dialog would be hidden under the window it blocks. UI thread only.
	modalChildren []*nativeWindow

	// focusWhileBlocked: it got the keyboard focus while a dialog is open over it
	focusWhileBlocked bool

	// dialog: SetDialogFrame was called; its size is fixed
	dialog bool

	// For the input method: a text has the focus, its keys are not for the
	// method, where the caret is (logical)
	textActive, imeBypass bool
	textRect              [4]int

	// wl is the window of Wayland, nil with X11
	wl *wlWindow

	// timerAt is when OnTimer is due, zero if it isn't (SetTimer)
	timerAt time.Time
}

type rect struct {
	left, top, right, bottom int32
}

func loadPngFromBytes(bs []byte) (*image.RGBA, error) {
	img, err := png.Decode(bytes.NewReader(bs))
	if err != nil {
		return nil, err
	}

	rgba := image.NewRGBA(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			rgba.Set(x, y, img.At(x, y))
		}
	}

	return rgba, nil
}

var hwnds map[windowId]*nativeWindow
var hwndsMu sync.Mutex

// All the windows and popups live on one X connection, opened by the first
// createWindow, and one event loop on the UI thread serves them all (see
// runLoopUntil): every callback runs on the UI thread, never concurrently.
var (
	xDisplay uintptr
	xScreen  int32
)

// The event loop waits on the X connection and on this pipe: writing to it
// wakes the loop to run the functions posted from other goroutines (see Post).
// wakePending skips the write while a wake-up is already on its way.
var (
	wakeFds     [2]int
	wakePending atomic.Bool
)

// uiThreadId is the id of the main OS thread, the UI thread
var uiThreadId int

func initUIThread() {
	uiThreadId = syscall.Gettid()
	if err := syscall.Pipe2(wakeFds[:], syscall.O_NONBLOCK|syscall.O_CLOEXEC); err != nil {
		panic("platform: unable to create the event loop pipe: " + err.Error())
	}
}

func isUIThread() bool {
	return syscall.Gettid() == uiThreadId
}

func wakeUIThread() {
	if wakePending.Swap(true) {
		return
	}
	syscall.Write(wakeFds[1], []byte{0})
}

// drainWakePipe empties the pipe, so it doesn't stay readable
func drainWakePipe() {
	var buf [64]byte
	for {
		if n, err := syscall.Read(wakeFds[0], buf[:]); n <= 0 || err != nil {
			return
		}
	}
}

// openDisplay returns the shared X connection, opening it on the first call
func openDisplay() uintptr {
	if xDisplay == 0 {
		if err := loadX11(); err != nil {
			panic(err.Error())
		}
		xDisplay = xOpenDisplay(0)
		if xDisplay == 0 {
			panic("no X server at DISPLAY=" + strconv.Quote(os.Getenv("DISPLAY")))
		}
		xScreen = xDefaultScreen(xDisplay)
		initXdndAtoms(xDisplay)
		openInputMethod(xDisplay)
	}
	return xDisplay
}

// openWindows returns the windows that are open now
func openWindows() []*nativeWindow {
	hwndsMu.Lock()
	defer hwndsMu.Unlock()
	windows := make([]*nativeWindow, 0, len(hwnds))
	for _, w := range hwnds {
		windows = append(windows, w)
	}
	return windows
}

func init() {
	hwnds = make(map[windowId]*nativeWindow)
}

func GetNativeWindowByHandle(hwnd uintptr) *nativeWindow {
	hwndsMu.Lock()
	defer hwndsMu.Unlock()
	if w, ok := hwnds[windowId(hwnd)]; ok {
		return w
	}
	return nil
}

func getHDCSize(hdc uintptr) (width int32, height int32) {
	var r rect
	return r.right - r.left, r.bottom - r.top
}

// Sanity caps on a single window's paintable area, not a shared buffer size.
const maxCanvasWidth = 10000
const maxCanvasHeight = 5000

// ensureCanvasBuffer grows this window's own paint buffer to fit size bytes, if needed.
func (c *nativeWindow) ensureCanvasBuffer(size int) []byte {
	if cap(c.platform.canvasBuffer) < size {
		c.platform.canvasBuffer = make([]byte, size)
	} else {
		c.platform.canvasBuffer = c.platform.canvasBuffer[:size]
	}
	return c.platform.canvasBuffer
}

// fillCanvasBuffer paints buf with this window's solid background color.
func fillCanvasBuffer(buf []byte, col color.RGBA) {
	if len(buf) < 4 {
		return
	}
	buf[0], buf[1], buf[2], buf[3] = col.B, col.G, col.R, col.A
	// Doubling the filled part: a few large copies instead of a loop over the pixels
	for filled := 4; filled < len(buf); filled *= 2 {
		copy(buf[filled:], buf[:filled])
	}
}

///////////////////////////////////////////////////////////////////

// canOpen tells why there can be no windows; UI thread only
func canOpen() error {
	if onWayland() {
		return nil
	}
	return tryOpenDisplay()
}

func createWindow(title string, posX int, posY int, width int, height int, center bool, maximized bool) *nativeWindow {
	if onWayland() {
		return wlCreateWindow(title, width, height, maximized)
	}
	if err := tryOpenDisplay(); err != nil {
		// As other programs do: a trace of the stack tells the user nothing
		fmt.Fprintln(os.Stderr, "vgoui: cannot open a window:", err)
		os.Exit(1)
	}
	var c nativeWindow
	c.showMaximized = maximized
	c.platform.bgColor = color.RGBA{0, 50, 0, 255}
	c.platform.allowMinimize = true
	c.platform.allowMaximize = true
	c.platform.prevSetPosX = -1
	c.platform.prevSetPosY = -1

	c.platform.display = openDisplay()
	c.platform.screen = xScreen
	c.platform.done = make(chan struct{})
	// The size is logical, see dpi_linux.go; the window, its events and
	// paint buffer are in physical pixels
	c.scale = desktopScale(c.platform.display)
	width, height = clampWindowSize(c.toPhysical(width), c.toPhysical(height))

	// While resizing, the X server keeps the old content in the top-left
	// corner and fills only the new area with the background color until
	// the window is painted again, instead of discarding it all
	attrs := xSetWindowAttributes{}
	attrs.BackgroundPixel = backgroundPixel(c.platform.display, c.platform.bgColor)
	attrs.BitGravity = xNorthWestGravity

	c.platform.window = xCreateWindow(
		c.platform.display,
		xRootWindow(c.platform.display, c.platform.screen),
		100, 100, // x, y
		uint32(width), uint32(height), // width, height
		1,                          // border width
		xCopyFromParent,            // depth
		xInputOutput,               // class
		0,                          // visual
		xCWBackPixel|xCWBitGravity, // valuemask
		unsafe.Pointer(&attrs),
	)

	xSelectInput(c.platform.display, c.platform.window, xExposureMask|xPropertyChangeMask|xStructureNotifyMask|xKeyPressMask|xKeyReleaseMask|xEnterWindowMask|xLeaveWindowMask|xButtonPressMask|xButtonReleaseMask|xPointerMotionMask|xFocusChangeMask)

	var getAttr xWindowAttributes
	xGetWindowAttributes(c.platform.display, c.platform.window, unsafe.Pointer(&getAttr))
	c.windowWidth, c.windowHeight = int(getAttr.Width), int(getAttr.Height)

	// Store the window handle
	hwndsMu.Lock()
	hwnds[windowId(c.platform.window)] = &c
	hwndsMu.Unlock()

	// Set default icon
	icon := image.NewRGBA(image.Rect(0, 0, 32, 32))
	c.SetAppIcon(icon)

	c.SetTitle(title)
	c.setProgram()

	c.initCloseProtocol()
	c.initWindowStateAtoms()
	c.enableFileDrop()
	c.createInputContext()
	atspiStart()

	return &c
}

// setProgram tells whose the window is: by it the desktop finds the .desktop
// file of the program, groups its windows and knows its process
func (c *nativeWindow) setProgram() {
	display, window := c.platform.display, c.platform.window
	class := wmClass(os.Args[0])
	const wmClassAtom, stringAtom = 67, 31 // XA_WM_CLASS, XA_STRING
	xChangeProperty(display, window, wmClassAtom, stringAtom, 8, xPropModeReplace, unsafe.Pointer(&class[0]), int32(len(class)))
	if host, err := os.Hostname(); err == nil && host != "" {
		const machineAtom = 36 // XA_WM_CLIENT_MACHINE; the process is of that machine
		name := []byte(host)
		xChangeProperty(display, window, machineAtom, stringAtom, 8, xPropModeReplace, unsafe.Pointer(&name[0]), int32(len(name)))
		pid := uintptr(os.Getpid())
		xChangeProperty(display, window, xInternAtom(display, "_NET_WM_PID", xFalse), xXACardinal, 32, xPropModeReplace, unsafe.Pointer(&pid), 1)
	}
}

// wmClass is WM_CLASS of the program: its name twice, each with a zero
func wmClass(program string) []byte {
	name := filepath.Base(program)
	return []byte(name + "\x00" + name + "\x00")
}

func (c *nativeWindow) initCloseProtocol() {
	display := c.platform.display
	window := c.platform.window

	c.platform.wmProtocols = xInternAtom(display, "WM_PROTOCOLS", xFalse)
	c.platform.wmDeleteWindow = xInternAtom(display, "WM_DELETE_WINDOW", xFalse)

	xSetWMProtocols(display, window, unsafe.Pointer(&c.platform.wmDeleteWindow), 1)
}

func (c *nativeWindow) initWindowStateAtoms() {
	display := c.platform.display

	c.platform.netWMState = xInternAtom(display, "_NET_WM_STATE", xFalse)
	c.platform.netWMStateMaximizedHorz = xInternAtom(display, "_NET_WM_STATE_MAXIMIZED_HORZ", xFalse)
	c.platform.netWMStateMaximizedVert = xInternAtom(display, "_NET_WM_STATE_MAXIMIZED_VERT", xFalse)
	c.platform.netWMStateHidden = xInternAtom(display, "_NET_WM_STATE_HIDDEN", xFalse)
}

// Show maps the window, on top of the others; the event loop serves it from
// then on. Showing a shown window does nothing.
func (c *nativeWindow) Show() {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		c.platform.shown, c.platform.mappedOnce = true, true
		w.show()
		return
	}
	if c.platform.shown { // perhaps minimized, or under other windows
		c.platform.ownMinimize = false
		xMapRaised(c.platform.display, c.platform.window)
		activateWindowX(c.platform.display, c.platform.window, true)
		return
	}
	c.platform.shown = true
	c.platform.ownMinimize, c.platform.minimized = false, false

	// The states asked for before are put into _NET_WM_STATE before the
	// first map, all in one write: the window manager reads them when the
	// window is mapped. A window created maximized so opens at the full size
	// at once instead of showing it at its own size first.
	if !c.platform.mappedOnce {
		states := initialWMStates(c.platform.initialStates, c.showMaximized,
			c.platform.netWMStateMaximizedHorz, c.platform.netWMStateMaximizedVert)
		if len(states) > 0 {
			xChangeProperty(c.platform.display, c.platform.window, c.platform.netWMState, xXAAtom, 32,
				xPropModeReplace, unsafe.Pointer(&states[0]), int32(len(states)))
		}
		if c.showMaximized {
			c.platform.awaitMaximize = true
			c.platform.awaitDeadline = time.Now().Add(maximizeWaitLimit)
		}
	}
	again := c.platform.mappedOnce
	c.platform.mappedOnce = true

	xMapRaised(c.platform.display, c.platform.window)
	if again { // out of the tray: the user wants it
		activateWindowX(c.platform.display, c.platform.window, true)
	}
	for _, d := range c.platform.modalChildren {
		if d.platform.shown && !d.platform.closed {
			xMapRaised(c.platform.display, d.platform.window)
		}
	}
	xFlush(c.platform.display)
}

// Hide unmaps the window: it disappears, taskbar button and all, until the
// next Show. It stays open meanwhile.
func (c *nativeWindow) Hide() {
	if !c.platform.shown || c.platform.closed {
		return
	}
	c.platform.shown = false
	if w := c.platform.wl; w != nil {
		w.hide()
		return
	}
	// A minimized window is unmapped already: unmapping alone would leave it
	// in the taskbar
	xWithdrawWindow(c.platform.display, c.platform.window, c.platform.screen)
	xFlush(c.platform.display)
}

// Update asks to paint the window: the event loop paints it once the pending
// events are handled, within a timer tick. Safe to call from any goroutine.
func (c *nativeWindow) Update() {
	c.platform.needPaint.Store(true)
	if !isUIThread() {
		wakeUIThread()
	}
}

// SetTimer has OnTimer called once, after d; a negative d: never
func (c *nativeWindow) SetTimer(d time.Duration) {
	c.platform.timerAt = time.Time{}
	if d >= 0 {
		c.platform.timerAt = time.Now().Add(d)
	}
}

// SetFullscreen covers the screen with the window
func (c *nativeWindow) SetFullscreen(on bool) {
	if on == c.platform.fullscreen {
		return
	}
	c.platform.fullscreen = on
	if w := c.platform.wl; w != nil {
		if w.toplevel == 0 {
		} else if on {
			w.d.req(w.toplevel, 11, 0)
		} else {
			w.d.req(w.toplevel, 12)
		}
		return
	}
	c.setWMState("_NET_WM_STATE_FULLSCREEN", on)
}

// setWMState adds or removes a _NET_WM_STATE state of an X11 window. Before
// the first map it is kept for Show: the window manager reads the property
// when the window is mapped and drops the requests about a window it does
// not manage yet.
func (c *nativeWindow) setWMState(name string, on bool) {
	if !c.platform.mappedOnce {
		atom := xInternAtom(c.platform.display, name, xFalse)
		c.platform.initialStates = withWMState(c.platform.initialStates, atom, on)
		return
	}
	setNetWMState(c.platform.display, c.platform.window, on, name)
}

// withWMState is the list of states with the atom in it (on) or out of it
func withWMState(states []uintptr, atom uintptr, on bool) []uintptr {
	states = slices.DeleteFunc(states, func(a uintptr) bool { return a == atom })
	if on {
		states = append(states, atom)
	}
	return states
}

// initialWMStates are the states written before the first map: those kept,
// and the two of a maximized window
func initialWMStates(kept []uintptr, maximized bool, maxHorz, maxVert uintptr) []uintptr {
	states := slices.Clone(kept)
	if maximized {
		states = withWMState(withWMState(states, maxHorz, true), maxVert, true)
	}
	return states
}

func (c *nativeWindow) IsFullscreen() bool { return c.platform.fullscreen }

// SetOpacity: the compositing window managers follow _NET_WM_WINDOW_OPACITY
func (c *nativeWindow) SetOpacity(opacity float64) {
	if w := c.platform.wl; w != nil {
		w.setOpacity(opacity)
		return
	}
	v := uintptr(max(0, min(opacity, 1)) * 0xFFFFFFFF)
	prop := xInternAtom(c.platform.display, "_NET_WM_WINDOW_OPACITY", xFalse)
	xChangeProperty(c.platform.display, c.platform.window, prop, xInternAtom(c.platform.display, "CARDINAL", xFalse), 32,
		xPropModeReplace, unsafe.Pointer(&v), 1)
	xFlush(c.platform.display)
}

// SetProgress: the desktops have no common way to show it
func (c *nativeWindow) SetProgress(frac float64) {}

// SetBadge: the desktops have no common way to show it
func (c *nativeWindow) SetBadge(text string, icon *image.RGBA) {}

// Exec waits until the window is closed. On the UI thread it
// runs the event loop meanwhile, serving all the windows; on another
// goroutine it just waits.
func (c *nativeWindow) Exec() {
	if !isUIThread() {
		<-c.platform.done
		return
	}
	runLoopUntil(func() bool { return c.platform.closed })
	// The last window is gone: the application quits, the copied text stays
	if len(openWindows()) == 0 {
		clipboardHandOver()
	}
}

// runLoopUntil is the event loop of all the windows: it runs the posted
// functions, handles the X events, then runs the timers and paints, until
// done returns true. UI thread only. Loops may nest: Exec called from a
// callback runs one until its window is closed.
func runLoopUntil(done func() bool) {
	for !done() {
		// drained first: a byte written meanwhile is eaten, but the flag is
		// still set then, so its function runs in runPosted below; a post
		// after the flag is cleared writes again
		if wakePending.Load() {
			drainWakePipe()
			wakePending.Store(false)
		}
		runPosted()
		processXEvents()
		if wl != nil {
			wl.step()
		}

		for _, w := range openWindows() {
			w.idle()
		}

		if done() {
			break
		}

		// Sleep until an event comes, a function is posted or a timer.
		// XPending also flushes the requests the callbacks made.
		fds := []int{wakeFds[0]}
		if xDisplay != 0 {
			if xPending(xDisplay) > 0 {
				continue
			}
			fds = append(fds, int(xConnectionNumber(xDisplay)))
		}
		wait := untilNextTimer()
		if wl != nil {
			wl.flush()
			fds = append(fds, wl.fd)
			wait = wl.nextTimer(wait)
		}
		waitForFds(fds, wait)
	}
}

// untilNextTimer is how long the event loop may sleep: to the first timer
// of the windows, or not at all when one waits to be painted or closed
func untilNextTimer() time.Duration {
	d := time.Minute
	for _, w := range openWindows() {
		p := &w.platform
		if atomic.LoadInt32(&p.closeRequested) != 0 && !w.inputBlocked() {
			return 0
		}
		if !p.timerAt.IsZero() {
			d = min(d, time.Until(p.timerAt))
		}
		if !p.shown {
			continue
		}
		switch {
		case p.awaitMaximize:
			d = min(d, 10*time.Millisecond)
		case p.needPaint.Load() && (p.wl == nil || p.wl.canPaint()):
			return 0
		}
	}
	return max(d, 0)
}

// processXEvents hands the queued X events to their windows and popups
func processXEvents() {
	for xDisplay != 0 && xPending(xDisplay) > 0 {
		var event xEvent
		xNextEvent(xDisplay, unsafe.Pointer(&event))
		// The input method takes the keys of a composition: a server of them
		// first, then that of Xlib
		if imeKey(&event) {
			continue
		}
		if filterEvent(&event) {
			continue
		}
		// The keyboard layout changed (e.g. setxkbmap): Xlib must reload the
		// key mapping to turn the keys into the new characters
		if event.eventType() == xMappingNotify {
			xRefreshKeyboardMapping(unsafe.Pointer(&event))
			continue
		}

		if processHotkey(&event) {
			continue
		}
		if processClipboardEvent(&event) {
			continue
		}

		w := event.window()
		if c := GetNativeWindowByHandle(w); c != nil {
			if !c.platform.closed {
				c.processEvent(&event)
			}
			continue
		}
		if p := getPopupByWindow(w); p != nil {
			p.processEvent(&event)
		}
	}
}

// idle does what waits for the queued events to be handled: closing, laying
// out for the latest size, the timer and painting
func (c *nativeWindow) idle() {
	if c.platform.closed {
		return
	}

	// A close requested while a modal dialog of this window is open waits
	// until the dialog is gone (see Close). Checked before shown: a hidden
	// window (e.g. in the tray) must close too, or Exec never returns.
	if atomic.LoadInt32(&c.platform.closeRequested) != 0 && !c.inputBlocked() {
		c.doClose()
		return
	}

	if c.platform.shown {
		c.applyResize()
	}

	// A hidden window too: its dialogs live by it
	if at := c.platform.timerAt; !at.IsZero() && !time.Now().Before(at) && !c.platform.closed {
		c.platform.timerAt = time.Time{}
		if c.onTimer != nil {
			c.onTimer()
		}
		// The timer may have closed the window (a dialog whose work is done):
		// it is not painted any more
		if atomic.LoadInt32(&c.platform.closeRequested) != 0 && !c.inputBlocked() {
			c.doClose()
			return
		}
	}

	if !c.platform.shown {
		return
	}

	if c.platform.awaitMaximize {
		if time.Now().Before(c.platform.awaitDeadline) {
			return // painted once the size is known (needPaint stays set)
		}
		c.platform.awaitMaximize = false
	}

	if w := c.platform.wl; w != nil && !w.canPaint() {
		return // once the compositor has shown the last picture
	}
	if !c.platform.closed && c.platform.needPaint.Swap(false) {
		c.paint()
	}
}

// applyResize lays the window out for the size of the last ConfigureNotify
func (c *nativeWindow) applyResize() {
	if c.platform.pendingResize {
		c.platform.pendingResize = false
		if c.windowWidth != c.platform.pendingWidth || c.windowHeight != c.platform.pendingHeight {
			c.windowWidth = c.platform.pendingWidth
			c.windowHeight = c.platform.pendingHeight
			c.platform.awaitMaximize = false // the full size is here
			if c.onResize != nil {
				c.onResize(c.Size())
			}
		}
	}
}

// looksMaximized: the window fills its monitor (without the frame; panels of
// the desktop may take up to maximizedPanelsHeight of the height)
func (c *nativeWindow) looksMaximized() bool {
	c.updateWindowPos()
	_, _, monWidth, monHeight := monitorRectForWindow(c.platform.display, c.platform.screen,
		c.windowPosX, c.windowPosY, c.windowWidth, c.windowHeight)
	left, right, top, bottom, ok := c.getFrameExtents()
	if !ok {
		return false
	}
	width := c.windowWidth + left + right
	height := c.windowHeight + top + bottom
	const tolerance = 2
	return width >= monWidth-tolerance && width <= monWidth+tolerance &&
		height <= monHeight+tolerance && height >= monHeight-maximizedPanelsHeight
}

// maximizedPanelsHeight: the most the panels of the desktop take of a monitor
const maximizedPanelsHeight = 120

// maximizeWaitLimit: how long a window shown maximized waits for its size
const maximizeWaitLimit = 500 * time.Millisecond

// processEvent handles one X event of this window
func (c *nativeWindow) processEvent(event *xEvent) {
	// A Move made before the WM framed the window is repeated once
	// the frame is known. Checked only while one is pending: it asks
	// the X server and waits for the answer.
	if c.platform.prevSetPosX >= 0 && c.platform.prevSetPosY >= 0 {
		if _, _, _, _, ok := c.getFrameExtents(); ok {
			c.Move(c.platform.prevSetPosX, c.platform.prevSetPosY)
			c.platform.prevSetPosX = -1
			c.platform.prevSetPosY = -1
		}
	}

	// A modal dialog owned by this window is open: kwin_x11 (and
	// apparently other Linux WMs) withholds keyboard focus from us
	// but still delivers pointer/keyboard events straight to this
	// window, so drop them here ourselves instead of dispatching to
	// app callbacks. Once the dialog closes, doClose() drops
	// modalChildCount back to 0 and these events flow again.
	if c.inputBlocked() {
		switch event.eventType() {
		case xButtonPress:
			// Not the wheel: it would take the focus from another program
			if (*xButtonEvent)(unsafe.Pointer(event)).Button <= 3 {
				if d := c.topDialog(); d != nil && d.onDeactivate != nil && d.onActivate != nil {
					d.onDeactivate() // its menus close, also where it keeps the focus
					d.onActivate()
				}
				c.activateDialog() // where it is
			}
			return
		case xFocusIn, xFocusOut:
			if c.topDialog() != nil {
				c.platform.focused = false
				c.setInputFocus(false)
				focusEvent := (*xFocusChangeEvent)(unsafe.Pointer(event))
				// 5 and more: the focus of the pointer's window or of none
				if (focusEvent.Mode == xNotifyNormal || focusEvent.Mode == xNotifyWhileGrabbed) &&
					focusEvent.Detail != xNotifyInferior && focusEvent.Detail < 5 {
					c.platform.focusWhileBlocked = event.eventType() == xFocusIn
					if c.platform.focusWhileBlocked {
						c.activateDialog()
					}
				}
				return
			}
		case xKeyPress, xKeyRelease, xButtonRelease, xMotionNotify, xEnterNotify, xLeaveNotify:
			return
		}
	}

	switch event.eventType() {

	case xExpose:
		// The whole window is painted anyway: once, after the queue
		c.platform.needPaint.Store(true)
		c.platform.exposed = true
		// Visible: when the size is already the maximized one (a window saved
		// maximized is created with that size), there is no resize to wait for
		if c.platform.awaitMaximize && c.looksMaximized() {
			c.platform.awaitMaximize = false
		}
	case xMapNotify:

	case xUnmapNotify:

		// The WM just iconified us (titlebar button, window menu,
		// keyboard shortcut - ICCCM has the client unmap itself to go
		// Iconic regardless of which one triggered it), but
		// SetAllowMinimize(false) says this window shouldn't be
		// minimizable. Since kwin's decoration doesn't reliably honor
		// the _MOTIF_WM_HINTS decorations bits for button visibility
		// on every theme, undo the effect directly: re-map right
		// away instead of trying to prevent the click itself.
		// (Not a dialog: it goes out of sight with the window it belongs to.)
		if !c.platform.allowMinimize && !c.platform.dialog && c.platform.shown && !c.platform.closed && atomic.LoadInt32(&c.platform.closeRequested) == 0 {
			xMapWindow(c.platform.display, c.platform.window)
			xFlush(c.platform.display)
		}

	case xDestroyNotify:

	case xReparentNotify:

	case xResizeRequest:
		resizeEvent := (*xResizeRequestEvent)(unsafe.Pointer(event))

		c.windowWidth = int(resizeEvent.Width)
		c.windowHeight = int(resizeEvent.Height)

	case xConfigureNotify:
		configureEvent := (*xConfigureEvent)(unsafe.Pointer(event))

		prevWindowPosX := c.windowPosX
		prevWindowPosY := c.windowPosY

		c.updateWindowPos()

		if configureEvent.SendEvent == 1 && (c.windowPosX != prevWindowPosX || c.windowPosY != prevWindowPosY) {
			if c.onMove != nil {
				c.onMove(c.Pos())
			}
		}

		if configureEvent.SendEvent == 0 {
			c.platform.pendingResize = true
			c.platform.pendingWidth = int(configureEvent.Width)
			c.platform.pendingHeight = int(configureEvent.Height)
		}

		c.Update()

	case xKeyPress:
		keyEvent := (*xKeyEvent)(unsafe.Pointer(event))
		key := ConvertLinuxKeyToXgKey(int(keyEvent.Keycode))
		processed := false
		// An input method sends the text it composed as a key press with
		// no key (keycode 0): only the text is there
		if c.onKeyDown != nil && keyEvent.Keycode != 0 {
			// The modifiers held when the key was pressed: by the time the
			// event is handled they may be released already (a quick
			// Ctrl+F, a busy application)
			processed = c.onKeyDown(key, keyModifiersOf(key, keyEvent.State, true))
		}

		if processed {
			break
		}

		if c.platform.closed {
			break
		}

		// An input method may commit several characters at once
		for _, r := range c.keyText(event) {
			if r > 0 && r != 127 && c.onChar != nil && !c.platform.closed {
				c.onChar(r)
			}
		}

	case xKeyRelease:
		keyEvent := (*xKeyEvent)(unsafe.Pointer(event))
		key := ConvertLinuxKeyToXgKey(int(keyEvent.Keycode))
		if c.onKeyUp != nil {
			c.onKeyUp(key, keyModifiersOf(key, keyEvent.State, false))
		}

	case xFocusIn:
		c.setInputFocus(true)
		c.platform.focused = true
		c.platform.focusWhileBlocked = false
		focusEvent := (*xFocusChangeEvent)(unsafe.Pointer(event))
		// The same filter as for FocusOut below
		if (focusEvent.Mode == xNotifyNormal || focusEvent.Mode == xNotifyWhileGrabbed) &&
			focusEvent.Detail != xNotifyInferior && c.onActivate != nil {
			c.onActivate()
		}

	case xFocusOut:
		c.setInputFocus(false)
		focusEvent := (*xFocusChangeEvent)(unsafe.Pointer(event))
		// Skip the temporary focus changes of keyboard grabs (e.g. the
		// WM's own shortcuts) and focus moving into our own subwindows
		if (focusEvent.Mode == xNotifyNormal || focusEvent.Mode == xNotifyWhileGrabbed) &&
			focusEvent.Detail != xNotifyInferior {
			c.platform.focused = false
			c.platform.focusWhileBlocked = false
			if c.onDeactivate != nil {
				c.onDeactivate()
			}
		}

	case xEnterNotify:
		if c.onMouseEnter != nil {
			c.onMouseEnter()
		}

	case xLeaveNotify:
		if c.onMouseLeave != nil {
			c.onMouseLeave()
		}

	case xMotionNotify:
		motionEvent := (*xMotionEvent)(unsafe.Pointer(event))
		if c.onMouseMove != nil {
			c.onMouseMove(c.toLogical(int(motionEvent.X)), c.toLogical(int(motionEvent.Y)))
		}

	case xButtonPress:
		buttonEvent := (*xButtonEvent)(unsafe.Pointer(event))

		x := c.toLogical(int(buttonEvent.X))
		y := c.toLogical(int(buttonEvent.Y))

		switch buttonEvent.Button {
		case 1:
			if c.onMouseButtonDown != nil {
				c.onMouseButtonDown(MouseButtonLeft, x, y)
			}
		case 2:
			if c.onMouseButtonDown != nil {
				c.onMouseButtonDown(MouseButtonMiddle, x, y)
			}
		case 3:
			if c.onMouseButtonDown != nil {
				c.onMouseButtonDown(MouseButtonRight, x, y)
			}
		case 8, 9: // the side buttons (4-7 are the wheel)
			if c.onMouseButtonDown != nil {
				c.onMouseButtonDown(xSideButton(buttonEvent.Button), x, y)
			}
		case 4, 5, 6, 7:
			if c.onMouseMove != nil {
				c.onMouseMove(x, y) // another window may have had the pointer since
			}
		}
		switch buttonEvent.Button {
		case 4:
			if c.onMouseWheel != nil {
				c.onMouseWheel(0, 1)
			}
		case 5:
			if c.onMouseWheel != nil {
				c.onMouseWheel(0, -1)
			}
		case 6:
			if c.onMouseWheel != nil {
				c.onMouseWheel(1, 0)
			}
		case 7:
			if c.onMouseWheel != nil {
				c.onMouseWheel(-1, 0)
			}
		}

		dblClickDetected := false
		// Double click detection
		if buttonEvent.Button == 1 || buttonEvent.Button == 2 || buttonEvent.Button == 3 {
			if c.lastMouseButton == MouseButton(buttonEvent.Button) {
				timeSinceLastClick := time.Since(c.lastMouseDownTime)
				distanceX := int(buttonEvent.X) - c.lastMouseDownX
				distanceY := int(buttonEvent.Y) - c.lastMouseDownY
				distanceSquared := distanceX*distanceX + distanceY*distanceY
				if timeSinceLastClick < 500*time.Millisecond && distanceSquared < 25 {
					// Detected double click
					// (the press may have opened a dialog)
					if c.onMouseButtonDblClick != nil && !c.inputBlocked() {
						var btn MouseButton
						switch buttonEvent.Button {
						case 1:
							btn = MouseButtonLeft
						case 2:
							btn = MouseButtonMiddle
						case 3:
							btn = MouseButtonRight
						}
						c.onMouseButtonDblClick(btn, x, y)
					}
					dblClickDetected = true
				}
			}
		}

		if !dblClickDetected {
			// Update last mouse down info
			c.lastMouseDownX = int(buttonEvent.X)
			c.lastMouseDownY = int(buttonEvent.Y)
			c.lastMouseButton = MouseButton(buttonEvent.Button)
			c.lastMouseDownTime = time.Now()
		} else {
			// Reset last mouse down info to avoid triple click detection
			c.lastMouseDownX = 0
			c.lastMouseDownY = 0
			c.lastMouseButton = MouseButton(0)
			c.lastMouseDownTime = time.Time{}
		}

	case xButtonRelease:
		buttonEvent := (*xButtonEvent)(unsafe.Pointer(event))

		x := c.toLogical(int(buttonEvent.X))
		y := c.toLogical(int(buttonEvent.Y))

		switch buttonEvent.Button {
		case 1:
			if c.onMouseButtonUp != nil {
				c.onMouseButtonUp(MouseButtonLeft, x, y)
			}
		case 2:
			if c.onMouseButtonUp != nil {
				c.onMouseButtonUp(MouseButtonMiddle, x, y)
			}
		case 3:
			if c.onMouseButtonUp != nil {
				c.onMouseButtonUp(MouseButtonRight, x, y)
			}
		case 8, 9:
			if c.onMouseButtonUp != nil {
				c.onMouseButtonUp(xSideButton(buttonEvent.Button), x, y)
			}
		}

	case xClientMessage:
		xclient := (*xClientMessageEvent)(unsafe.Pointer(event))
		if c.processXdnd(xclient) {
			break
		}
		data0 := xclient.dataLong(0)

		if xclient.MessageType == c.platform.wmProtocols &&
			uintptr(data0) == c.platform.wmDeleteWindow {

			if c.inputBlocked() {
				// A modal dialog owned by this window is open - refuse
				// the close request outright, same as native modal
				// dialogs do, without even asking onCloseRequest.
				break
			}

			allowClose := true
			if c.onCloseRequest != nil {
				allowClose = c.onCloseRequest()
			}

			if allowClose {
				// Close (not a bare XDestroyWindow) so the request is
				// actually flushed before this event loop stops pumping.
				c.Close()
			}
		}

	case xSelectionNotify:
		c.processXdndSelection((*xSelectionEvent)(unsafe.Pointer(event)))

	case xPropertyNotify:
		propEvent := (*xPropertyEvent)(unsafe.Pointer(event))
		if propEvent.Atom == c.platform.netWMState && !c.platform.allowMaximize && c.IsMaximized() {
			// Same idea as the UnmapNotify case above: the WM just
			// maximized us (button, window menu, double-click on the
			// titlebar, drag-to-edge, ...) despite
			// SetAllowMaximize(false), so ask it to un-maximize
			// again right away rather than relying on it to have
			// refused the click in the first place.
			restoreWindowX(c.platform.display, c.platform.window)
		}
		if propEvent.Atom == c.platform.netWMState {
			c.minimizedChanged()
		}
	}
}

// minimizedChanged looks whether the user minimized the window. The window
// manager asks nobody: it is done, and is undone if the program is against.
// (The unmapping tells nothing: some unmap the windows of another desktop.)
func (c *nativeWindow) minimizedChanged() {
	p := &c.platform
	now := slices.Contains(c.netWMStates(), p.netWMStateHidden)
	if now == p.minimized {
		return
	}
	p.minimized = now
	if !now {
		p.ownMinimize = false
		return
	}
	if p.ownMinimize || !p.shown || c.onMinimizeRequest == nil || c.onMinimizeRequest() {
		return
	}
	if p.shown && !p.ownMinimize { // the handler neither hid nor minimized it
		c.Show()
	}
}

// paint draws the whole window
func (c *nativeWindow) paint() {
	dtBeginPaint := time.Now()
	hdcWidth, hdcHeight := c.windowWidth, c.windowHeight
	if hdcWidth > maxCanvasWidth {
		hdcWidth = maxCanvasWidth
	}
	if hdcHeight > maxCanvasHeight {
		hdcHeight = maxCanvasHeight
	}
	if hdcWidth <= 0 || hdcHeight <= 0 {
		return
	}

	// The buffer keeps the last frame: the form paints over it what
	// changed, its background too
	buf := c.ensureCanvasBuffer(hdcWidth * hdcHeight * 4)
	if c.onPaint == nil {
		fillCanvasBuffer(buf, c.platform.bgColor)
	}

	img := &image.RGBA{
		Pix:    buf,
		Stride: hdcWidth * 4,
		Rect:   image.Rect(0, 0, hdcWidth, hdcHeight),
	}

	damage := c.runPaint(img)
	if w := c.platform.wl; w != nil {
		w.present(img, damage, c.platform.exposed)
	} else {
		c.platform.presenter.present(c.platform.display, c.platform.window, img, damage, c.platform.exposed)
	}
	c.platform.exposed = false

	c.drawTimes[c.drawTimesIndex] = time.Since(dtBeginPaint).Microseconds()
	c.drawTimesIndex++
	if c.drawTimesIndex >= len(c.drawTimes) {
		c.drawTimesIndex = 0
	}
}

// waitForFds waits until one of fds has data to read or the timeout passes
func waitForFds(fds []int, timeout time.Duration) {
	if timeout <= 0 {
		return
	}
	if len(fds) == 0 {
		return
	}
	// ppoll, not select: select's fd_set holds only descriptors below 1024,
	// and a process with many open files gets an X connection above that
	pfds := make([]pollFd, len(fds))
	for i, fd := range fds {
		pfds[i] = pollFd{fd: int32(fd), events: pollIn}
	}
	ts := syscall.NsecToTimespec(timeout.Nanoseconds())
	// EINTR (e.g. the Go runtime's preemption signals) only ends the wait early
	_, _, _ = syscall.Syscall6(syscall.SYS_PPOLL, uintptr(unsafe.Pointer(&pfds[0])), uintptr(len(pfds)),
		uintptr(unsafe.Pointer(&ts)), 0, 0, 0)
}

// pollFd is struct pollfd of poll.h
type pollFd struct {
	fd      int32
	events  int16
	revents int16
}

const pollIn = 0x1

// Close requests the window to close and is safe to call from any goroutine
// (e.g. a parent window closing a dialog it owns). The event loop closes the
// window once the current callback returns (see idle and doClose), so a
// callback never runs on a window destroyed under it.
//
// A window that still has a modal dialog open on top of it (inputBlocked)
// is closed as soon as that dialog closes: tearing it down earlier would
// leave the dialog's modalParent dangling. This is the usual case of a dialog
// result handler closing the parent while the dialog itself is still closing.
// (The titlebar close button is refused outright in that state, see the
// WM_DELETE_WINDOW handler in processEvent.)
func (c *nativeWindow) Close() bool {
	atomic.StoreInt32(&c.platform.closeRequested, 1)
	wakeUIThread()
	return true
}

// doClose destroys the X window. UI thread only, from the event loop.
func (c *nativeWindow) doClose() {
	// A nested event loop (a Form.Exec from a handler) may have closed the
	// window already
	if c.platform.closed {
		return
	}
	focused := c.platform.focused
	if w := c.platform.wl; w != nil {
		wlClosePopups(c)
		c.platform.closed = true
		w.hide()
		if w.iconBuf != nil {
			w.iconBuf.free(w.d)
		}
	} else {
		c.destroyInputContext()
		closePopupsOf(c)
		c.platform.presenter.release(c.platform.display)
		xDestroyWindow(c.platform.display, c.platform.window)
		xFlush(c.platform.display)
	}
	c.platform.closed = true
	imeSyncSoon()
	atspiSyncSoon()

	if p := c.platform.modalParent; p != nil {
		atomic.AddInt32(&p.platform.modalChildCount, -1)
		for i, d := range p.platform.modalChildren {
			if d == c {
				p.platform.modalChildren = append(p.platform.modalChildren[:i], p.platform.modalChildren[i+1:]...)
				break
			}
		}
		c.platform.modalParent = nil
		pp := &p.platform
		switch {
		case pp.closed:
		case atomic.LoadInt32(&pp.closeRequested) != 0:
			pp.focused = pp.focused || focused // it hands the focus on
		case p.inputBlocked():
		case pp.focusWhileBlocked: // it has it already, and was not told
			pp.focusWhileBlocked = false
			pp.focused = true
			p.setInputFocus(true)
			if p.onActivate != nil {
				p.onActivate()
			}
		case pp.wl != nil: // the compositor does it
		case focused && pp.shown && !pp.minimized:
			activateWindowX(pp.display, pp.window, false) // most window managers do it themselves
		}
	}

	hwndsMu.Lock()
	delete(hwnds, windowId(c.platform.window))
	hwndsMu.Unlock()

	close(c.platform.done)
}

func (c *nativeWindow) SetTitle(title string) {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		w.setTitle(title)
		return
	}
	xStoreName(c.platform.display, c.platform.window, title)

	// XStoreName sets WM_NAME as a Latin-1 STRING property, which garbles any
	// non-ASCII title. Also set _NET_WM_NAME as UTF8_STRING so EWMH-compliant
	// window managers and desktop environments display Unicode titles correctly.
	utf8StringAtom := xInternAtom(c.platform.display, "UTF8_STRING", xFalse)
	netWmNameAtom := xInternAtom(c.platform.display, "_NET_WM_NAME", xFalse)

	titleBytes := []byte(title)
	var dataPtr unsafe.Pointer
	if len(titleBytes) > 0 {
		dataPtr = unsafe.Pointer(&titleBytes[0])
	}

	xChangeProperty(
		c.platform.display,
		c.platform.window,
		netWmNameAtom,
		utf8StringAtom,
		8,
		xPropModeReplace,
		dataPtr,
		int32(len(titleBytes)),
	)
}

// MoveClient: Move allows for the frame
func (c *nativeWindow) MoveClient(x, y int) { c.Move(x, y) }

func (c *nativeWindow) Move(x, y int) {
	if c.platform.closed {
		return
	}
	if c.platform.wl != nil {
		return // the compositor alone chooses the place
	}
	c.platform.prevSetPosX = x
	c.platform.prevSetPosY = y
	x, y = c.toPhysical(x), c.toPhysical(y)
	left, _, top, _, ok := c.getFrameExtents()
	if ok {
		x -= left
		y -= top
	}

	xMoveWindow(c.platform.display, c.platform.window, int32(x), int32(y))
}

// MoveToCenterOfScreen centers the window on whichever monitor currently
// holds the largest portion of it, not on the combined virtual desktop
// spanning every monitor (nor always the primary one) - so on a multi-
// monitor setup it lands in the middle of the screen it's actually on.
func (c *nativeWindow) MoveToCenterOfScreen() {
	if c.platform.wl != nil {
		return
	}
	monX, monY, monWidth, monHeight := monitorRectForWindow(c.platform.display, c.platform.screen, c.windowPosX, c.windowPosY, c.windowWidth, c.windowHeight)
	x := monX + (monWidth-c.windowWidth)/2
	y := monY + (monHeight-c.windowHeight)/2
	c.Move(c.toLogicalScreen(x), c.toLogicalScreen(y))
}

// clampWindowSize keeps the size within what X accepts: a zero size is a
// BadValue error, a negative one wraps around to a huge window.
func clampWindowSize(width, height int) (int, int) {
	return min(max(width, 1), 65535), min(max(height, 1), 65535)
}

func (c *nativeWindow) Resize(width, height int) {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		if !w.maximized && !w.fullscreen {
			w.resize(max(width, 1), max(height, 1))
			w.normW, w.normH = w.w, w.h
			w.limits()
		}
		return
	}
	width, height = clampWindowSize(c.toPhysical(width), c.toPhysical(height))
	if c.platform.dialog { // else the window manager keeps the old size
		setWindowFixedSizeX(c.platform.display, c.platform.window, width, height)
	}
	xResizeWindow(c.platform.display, c.platform.window, uint32(width), uint32(height))
}

// SetDialogFrame gives the window the frame of a dialog, of a fixed size.
// Call it before Show.
func (c *nativeWindow) SetDialogFrame() {
	if c.platform.closed {
		return
	}
	c.platform.dialog = true
	c.platform.allowMinimize, c.platform.allowMaximize = false, false
	if w := c.platform.wl; w != nil {
		w.modal = true
		w.limits()
		return
	}
	c.applyWindowDecorations()
	setWindowTypeDialogX(c.platform.display, c.platform.window)
	setWindowFixedSizeX(c.platform.display, c.platform.window, c.windowWidth, c.windowHeight)
}

// topDialog is the deepest dialog shown modally over the window, nil if
// there is none
func (c *nativeWindow) topDialog() *nativeWindow {
	for _, d := range slices.Backward(c.platform.modalChildren) {
		if d.platform.closed || !d.platform.shown || atomic.LoadInt32(&d.platform.closeRequested) != 0 {
			continue
		}
		if t := d.topDialog(); t != nil {
			return t
		}
		return d
	}
	return nil
}

// activateDialog brings the dialog the window waits for to the front
func (c *nativeWindow) activateDialog() {
	if d := c.topDialog(); d != nil {
		if w := d.platform.wl; w != nil {
			w.d.activate(w.surf.id)
			return
		}
		xMapRaised(d.platform.display, d.platform.window)
		activateWindowX(d.platform.display, d.platform.window, false)
	}
}

// SetMinSize keeps the user from making the window smaller than
// width x height
func (c *nativeWindow) SetMinSize(width, height int) {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		w.minW, w.minH = width, height
		w.limits()
		return
	}
	width, height = clampWindowSize(c.toPhysical(width), c.toPhysical(height))
	setWindowMinSizeX(c.platform.display, c.platform.window, width, height)
}

// The position and the size are logical; the fields keep the physical ones

func (c *nativeWindow) PosX() int {
	return c.toLogicalScreen(c.windowPosX)
}

func (c *nativeWindow) PosY() int {
	return c.toLogicalScreen(c.windowPosY)
}

func (c *nativeWindow) Pos() (x, y int) {
	return c.PosX(), c.PosY()
}

func (c *nativeWindow) Size() (width, height int) {
	return c.Width(), c.Height()
}

func (c *nativeWindow) Width() int {
	if w := c.platform.wl; w != nil {
		return w.w
	}
	return c.toLogicalSize(c.windowWidth)
}

func (c *nativeWindow) Height() int {
	if w := c.platform.wl; w != nil {
		return w.h
	}
	return c.toLogicalSize(c.windowHeight)
}

func (c *nativeWindow) IsMaximized() bool {
	if w := c.platform.wl; w != nil {
		return w.maximized
	}
	states := c.netWMStates()
	return slices.Contains(states, c.platform.netWMStateMaximizedHorz) &&
		slices.Contains(states, c.platform.netWMStateMaximizedVert)
}

// netWMStates are the atoms of _NET_WM_STATE
func (c *nativeWindow) netWMStates() []uintptr {
	if c.platform.wl != nil {
		return nil
	}
	if c.platform.closed {
		return nil
	}
	var actualType, nitems, bytesAfter uintptr
	var actualFormat int32
	var prop unsafe.Pointer
	status := xGetWindowProperty(c.platform.display, c.platform.window, c.platform.netWMState,
		0, 1024, xFalse, xXAAtom,
		unsafe.Pointer(&actualType), unsafe.Pointer(&actualFormat), unsafe.Pointer(&nitems),
		unsafe.Pointer(&bytesAfter), unsafe.Pointer(&prop))
	if status != xSuccess || prop == nil {
		return nil
	}
	defer xFree(prop)
	if actualType != xXAAtom || actualFormat != 32 || nitems == 0 {
		return nil
	}
	return slices.Clone(unsafe.Slice((*uintptr)(prop), int(nitems)))
}

func (c *nativeWindow) KeyModifiers() KeyModifiers {
	// XQueryPointer reports the keys held in any window
	if !c.platform.focused {
		return KeyModifiers{}
	}
	return c.getModifierState()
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

func (c *nativeWindow) SetBackgroundColor(color color.RGBA) {
	if c.platform.closed {
		return
	}
	c.platform.bgColor = color
	if c.platform.wl != nil {
		c.Update()
		return
	}
	xSetWindowBackground(c.platform.display, c.platform.window, backgroundPixel(c.platform.display, color))
	c.Update()
}

// backgroundPixel is the color as a pixel of the screen
func backgroundPixel(display uintptr, col color.RGBA) uintptr {
	return xPixelsOf(display).color(col)
}

func (c *nativeWindow) SetMouseCursor(cursor MouseCursor) {
	if c.currentCursor == cursor {
		return
	}
	c.currentCursor = cursor
	c.changeMouseCursor(cursor)
}

func (c *nativeWindow) changeMouseCursor(mouseCursor MouseCursor) bool {
	if c.platform.closed {
		return false
	}
	if c.platform.wl != nil {
		if t := wl.seat.over; t.win == c && !t.frame {
			wl.seat.setCursor()
		}
		return true
	}
	cursor := fontCursor(c.platform.display, xCursorShape(mouseCursor))
	xDefineCursor(c.platform.display, c.platform.window, cursor)
	xFlush(c.platform.display)
	return true
}

var (
	fontCursorsMu sync.Mutex
	fontCursors   = map[uint32]uintptr{}
)

// fontCursor returns the cursor of the X cursor font shape, made once: the
// cursors live as long as the shared X connection. (One used to be made on
// every cursor change and never freed - a hover over the widgets changes it.)
func fontCursor(display uintptr, shape uint32) uintptr {
	fontCursorsMu.Lock()
	defer fontCursorsMu.Unlock()
	if cursor, ok := fontCursors[shape]; ok {
		return cursor
	}
	cursor := xCreateFontCursor(display, shape)
	fontCursors[shape] = cursor
	return cursor
}

// xCursorShape returns the X cursor font shape for the cursor kind.
func xCursorShape(mouseCursor MouseCursor) uint32 {
	var cursorShape uint32

	const (
		CursorArrow = 132
		CursorCross = 34
		CursorWait  = 150
		CursorIBeam = 152
		CursorHand  = 60
		CursorBlank = 0
		CursorFleur = 52

		CursorResizeVertical   = 116 // XC_sb_v_double_arrow
		CursorResizeHorizontal = 108 // XC_sb_h_double_arrow
	)

	switch mouseCursor {
	case MouseCursorNotDefined:
	case MouseCursorArrow:
		cursorShape = CursorArrow
	case MouseCursorPointer:
		cursorShape = CursorHand
	case MouseCursorResizeHor:
		cursorShape = CursorResizeHorizontal
	case MouseCursorResizeVer:
		cursorShape = CursorResizeVertical
	case MouseCursorIBeam:
		cursorShape = CursorIBeam
	case MouseCursorCross:
		cursorShape = CursorCross
	case MouseCursorMove:
		cursorShape = CursorFleur
	}
	return cursorShape
}

func (c *nativeWindow) MinimizeWindow() {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		if w.toplevel != 0 {
			w.d.req(w.toplevel, 13)
		}
		return
	}
	c.platform.ownMinimize = true
	minimizeWindowX(c.platform.display, c.platform.window)
}

func (c *nativeWindow) MaximizeWindow() {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		if w.toplevel != 0 {
			w.d.req(w.toplevel, 9)
		} else {
			c.showMaximized = true
		}
		return
	}
	if !c.platform.mappedOnce {
		c.showMaximized = true // written before the first map, see Show
		return
	}
	maximizeWindowX(c.platform.display, c.platform.window)
}

func (c *nativeWindow) RestoreWindow() {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		if w.toplevel != 0 {
			w.d.req(w.toplevel, 10)
		}
		return
	}
	if !c.platform.mappedOnce {
		c.showMaximized = false
		return
	}
	restoreWindowX(c.platform.display, c.platform.window)
}

// SetDarkMode sets _GTK_THEME_VARIANT, which GNOME and KDE use to draw the
// window decorations dark or light
func (c *nativeWindow) SetDarkMode(dark bool) {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		w.dark = dark
		w.frame.redraw()
		return
	}
	variant := []byte("light")
	if dark {
		variant = []byte("dark")
	}
	utf8StringAtom := xInternAtom(c.platform.display, "UTF8_STRING", xFalse)
	variantAtom := xInternAtom(c.platform.display, "_GTK_THEME_VARIANT", xFalse)
	xChangeProperty(c.platform.display, c.platform.window, variantAtom, utf8StringAtom, 8, xPropModeReplace, unsafe.Pointer(&variant[0]), int32(len(variant)))
	xFlush(c.platform.display)
}

func (c *nativeWindow) SetAlwaysOnTop(onTop bool) {
	if c.platform.closed {
		return
	}
	if c.platform.wl != nil {
		return // no program may with Wayland
	}
	c.setWMState("_NET_WM_STATE_ABOVE", onTop)
}

// RequestAttention sets _NET_WM_STATE_DEMANDS_ATTENTION; the window manager
// clears it when the window gets focus
func (c *nativeWindow) RequestAttention() {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		w.d.activate(w.surf.id)
		return
	}
	c.setWMState("_NET_WM_STATE_DEMANDS_ATTENTION", true)
}

// Beep plays the bell of the desktop sound theme. The X11 bell (XBell) is silent
// on most systems today - it needs a PC speaker or a sound server module that
// is usually not loaded - so it is only the fallback when no sound can be played.
func (c *nativeWindow) Beep() {
	if player, args, ok := bellSoundCommand(); ok {
		go exec.Command(player, args...).Run()
		return
	}
	if c.platform.wl != nil {
		return
	}
	xBell(c.platform.display, 0)
	xFlush(c.platform.display)
}

const bellSoundFile = "/usr/share/sounds/freedesktop/stereo/bell.oga"

// bellSoundCommand finds a way to play the bell sound: canberra-gtk-play uses the
// desktop sound theme (and its mute setting), pw-play and paplay play the file
func bellSoundCommand() (player string, args []string, ok bool) {
	if p, err := exec.LookPath("canberra-gtk-play"); err == nil {
		return p, []string{"--id=bell"}, true
	}
	if _, err := os.Stat(bellSoundFile); err != nil {
		return "", nil, false
	}
	for _, name := range []string{"pw-play", "paplay"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, []string{bellSoundFile}, true
		}
	}
	return "", nil, false
}

// SetAllowMinimize shows or hides the titlebar's minimize button via
// _MOTIF_WM_HINTS, e.g. for dialog-style windows that shouldn't offer it.
func (c *nativeWindow) SetAllowMinimize(allow bool) {
	c.platform.allowMinimize = allow
	c.applyWindowDecorations()
}

// SetAllowMaximize shows or hides the titlebar's maximize button via
// _MOTIF_WM_HINTS, e.g. for dialog-style windows that shouldn't offer it.
func (c *nativeWindow) SetAllowMaximize(allow bool) {
	c.platform.allowMaximize = allow
	c.applyWindowDecorations()
}

func (c *nativeWindow) applyWindowDecorations() {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		w.frame.redraw()
		return
	}
	setWindowDecorationsX(c.platform.display, c.platform.window, c.platform.allowMinimize, c.platform.allowMaximize)
}

// ShowModal marks the window as a modal dialog owned by parent (WM_TRANSIENT_FOR +
// _NET_WM_STATE_MODAL) and shows it, returning at once: the event loop serves
// the dialog, and parent keeps painting and running its timer. The WM
// (verified against kwin_x11/KDE) only honors this for keyboard focus, not
// pointer input, so the event loop also drops parent's keyboard/mouse
// callbacks for as long as this dialog - tracked via parent's
// modalChildCount - stays open.
func (c *nativeWindow) ShowModal(parent Window) {
	if c.platform.wl != nil {
		if p, ok := parent.(*nativeWindow); ok && p != nil {
			c.platform.modalParent = p
			atomic.AddInt32(&p.platform.modalChildCount, 1)
			p.platform.modalChildren = append(p.platform.modalChildren, c)
		}
		c.Show()
		return
	}
	// What the window manager reads when the window is mapped
	if p, ok := parent.(*nativeWindow); ok && p != nil && !c.platform.closed && !c.platform.mappedOnce {
		xSetTransientForHint(c.platform.display, c.platform.window, p.platform.window)
		if modalHintWanted() {
			c.setWMState("_NET_WM_STATE_MODAL", true)
		}
	}
	// Map first: setWindowModal's _NET_WM_STATE_MODAL request is a
	// ClientMessage sent to root, which a WM only honors for a window it
	// already manages (i.e. already mapped). Sending it before Show() maps
	// the window means the WM silently drops it - the window still opens,
	// just non-modal, since it's asking about a window it doesn't know yet.
	c.Show()
	if p, ok := parent.(*nativeWindow); ok && p != nil {
		c.platform.modalParent = p
		atomic.AddInt32(&p.platform.modalChildCount, 1)
		p.platform.modalChildren = append(p.platform.modalChildren, c)
		setWindowModalX(c.platform.display, c.platform.window, p.platform.window)
	}
}

// inputBlocked reports whether c should drop keyboard/mouse callbacks
// because a modal dialog it owns is currently open (see modalChildCount).
func (c *nativeWindow) inputBlocked() bool {
	return atomic.LoadInt32(&c.platform.modalChildCount) > 0
}

func (c *nativeWindow) SetAppIcon(icon *image.RGBA) {
	if c.platform.closed {
		return
	}
	if w := c.platform.wl; w != nil {
		w.setIcon(icon)
		return
	}
	// The property is written in one request: a larger icon (2048x2048 and
	// up with the usual limit) was refused by the server and the window had
	// none. It is scaled down to fit.
	icon = fitIcon(icon, maxPropertySize(c.platform.display)/4-2)
	width := icon.Bounds().Dx()
	height := icon.Bounds().Dy()

	// _NET_WM_ICON: [width, height, pixels...]
	dataLen := 2 + width*height
	data := make([]uintptr, dataLen)
	data[0] = uintptr(width)
	data[1] = uintptr(height)

	i := 2
	b := icon.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			offset := icon.PixOffset(x, y)
			r := icon.Pix[offset]
			g := icon.Pix[offset+1]
			b := icon.Pix[offset+2]
			a := icon.Pix[offset+3]

			argb := (uint32(a) << 24) | (uint32(r) << 16) | (uint32(g) << 8) | uint32(b)
			data[i] = uintptr(argb)
			i++
		}
	}

	atom := xInternAtom(c.platform.display, "_NET_WM_ICON", xFalse)

	xChangeProperty(
		c.platform.display,
		c.platform.window,
		atom,
		xXACardinal,
		32,
		xPropModeReplace,
		unsafe.Pointer(&data[0]),
		int32(len(data)),
	)
}

// fitIcon returns the icon, scaled down keeping its proportions when it
// has more than maxPixels pixels
func fitIcon(icon *image.RGBA, maxPixels int) *image.RGBA {
	b := icon.Bounds()
	w, h := iconSizeToFit(b.Dx(), b.Dy(), maxPixels)
	if w == b.Dx() && h == b.Dy() {
		return icon
	}
	scaled := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), icon, b, draw.Src, nil)
	return scaled
}

// iconSizeToFit is the largest size of the proportions of w x h with at
// most maxPixels pixels, w x h itself if it has no more
func iconSizeToFit(w, h, maxPixels int) (int, int) {
	if w <= 0 || h <= 0 || w*h <= maxPixels {
		return w, h
	}
	maxPixels = max(maxPixels, 1)
	k := math.Sqrt(float64(maxPixels) / (float64(w) * float64(h)))
	fw := max(1, int(float64(w)*k))
	fh := max(1, int(float64(h)*k))
	// Rounding down keeps it within maxPixels, but for an error of the
	// floats or a side, less than one pixel, made one: the other side gets
	// the rest then
	switch {
	case fw*fh <= maxPixels:
	case fh == 1:
		fw = maxPixels
	case fw == 1:
		fh = maxPixels
	default:
		for fw*fh > maxPixels {
			if fw >= fh {
				fw--
			} else {
				fh--
			}
		}
	}
	return fw, fh
}

func (c *nativeWindow) drawImageRGBA(display uintptr, window uintptr, img image.Image) {
	putImageRGBA(display, window, img.(*image.RGBA), c.windowWidth, c.windowHeight)
}

// putImageRGBA copies the top-left width x height pixels of img to window.
func putImageRGBA(display uintptr, window uintptr, img *image.RGBA, width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	dataSize := width * height * 4

	// XDestroyImage (via destroyXImage below) frees this buffer through
	// libX11's own free(), so it has to come from the same libc malloc, not
	// Go's allocator.
	cBuffer := libcMalloc(uintptr(dataSize))
	if cBuffer == nil {
		return // out of memory: this frame is not shown, the next one may be
	}

	// Copied converting RGBA to the BGRA of the X image in one pass, a
	// pixel at a time as a little-endian uint32 (all the Linux targets are)
	format := xPixelsOf(display)
	dst := unsafe.Slice((*uint32)(cBuffer), width*height)
	for y := 0; y < height && format.plain; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+width*4]
		src := unsafe.Slice((*uint32)(unsafe.Pointer(&row[0])), width)
		out := dst[y*width : (y+1)*width]
		for i, v := range src {
			out[i] = v&0xFF00FF00 | (v&0xFF)<<16 | (v>>16)&0xFF
		}
	}

	ximage := xCreateImage(
		display,
		format.visual,
		format.depth,
		xZPixmap,
		0,
		cBuffer,
		uint32(width),
		uint32(height),
		32,
		0,
	)

	if ximage == 0 {
		libcFree(uintptr(cBuffer))
		return
	}
	if header := (*xImageHeader)(unsafe.Pointer(ximage)); !format.plain && (header.BitsPerPixel == 16 || header.BitsPerPixel == 32) {
		format.write(unsafe.Slice((*byte)(cBuffer), dataSize), int(header.BytesPerLine), int(header.BitsPerPixel)/8,
			img, image.Rect(0, 0, width, height))
	}

	gc := xCreateGC(display, window, 0, 0)
	defer xFreeGC(display, gc)

	xPutImage(display, window, gc, ximage, 0, 0, 0, 0, uint32(width), uint32(height))

	destroyXImage(ximage)
}

func (c *nativeWindow) SystemHandle() any {
	return nil
}

func (c *nativeWindow) getModifierState() KeyModifiers {
	if c.platform.wl != nil {
		return modifiersOf(wl.seat.keymap.mods())
	}
	display := c.platform.display
	window := c.platform.window

	var rootRet, childRet uintptr
	var rootX, rootY, winX, winY int32
	var mask uint32

	xQueryPointer(
		display,
		window,
		unsafe.Pointer(&rootRet),
		unsafe.Pointer(&childRet),
		unsafe.Pointer(&rootX), unsafe.Pointer(&rootY),
		unsafe.Pointer(&winX), unsafe.Pointer(&winY),
		unsafe.Pointer(&mask),
	)

	return modifiersOf(mask)
}

// keyModifiersOf is the modifiers after a key event. The state of an X key event is the one
// before it: the press of Shift has no Shift in it, its release still has it. The form keeps
// the modifiers of the last key event for the mouse, so without this a click after Shift was
// released would extend the selection as if it were still held.
func keyModifiersOf(key Key, state uint32, pressed bool) KeyModifiers {
	mods := modifiersOf(state)
	switch key {
	case KeyShift:
		mods.Shift = pressed
	case KeyCtrl:
		mods.Ctrl = pressed
	case KeyAlt:
		mods.Alt = pressed
	}
	return mods
}

// modifiersOf reads the modifier keys of the state of an X event
func modifiersOf(mask uint32) KeyModifiers {
	return KeyModifiers{
		Shift: (mask & xShiftMask) != 0,
		Ctrl:  (mask & xControlMask) != 0,
		Alt:   (mask & xMod1Mask) != 0,
	}
}

func (c *nativeWindow) getFrameExtents() (left, right, top, bottom int, ok bool) {
	display := c.platform.display
	window := c.platform.window

	atom := xInternAtom(display, "_NET_FRAME_EXTENTS", xFalse)

	var actualType uintptr
	var actualFormat int32
	var nitems uintptr
	var bytesAfter uintptr
	var prop unsafe.Pointer

	if c.platform.closed {
		return 0, 0, 0, 0, false
	}

	status := xGetWindowProperty(
		display,
		window,
		atom,
		0,
		4,
		xFalse,
		xXACardinal,
		unsafe.Pointer(&actualType),
		unsafe.Pointer(&actualFormat),
		unsafe.Pointer(&nitems),
		unsafe.Pointer(&bytesAfter),
		unsafe.Pointer(&prop),
	)

	if status != xSuccess || prop == nil {
		return 0, 0, 0, 0, false
	}
	defer xFree(prop)

	if actualType != xXACardinal || actualFormat != 32 || nitems < 4 {
		return 0, 0, 0, 0, false
	}

	data := (*[4]uintptr)(prop)

	left = int(data[0])
	right = int(data[1])
	top = int(data[2])
	bottom = int(data[3])

	return left, right, top, bottom, true
}

func (c *nativeWindow) updateWindowPos() {
	if c.platform.wl != nil {
		return
	}
	if c.platform.closed {
		return
	}
	display := c.platform.display
	window := c.platform.window
	root := xRootWindow(display, c.platform.screen)

	var x, y int32
	var child uintptr

	if xTranslateCoordinates(
		display,
		window,
		root,
		0, 0,
		unsafe.Pointer(&x), unsafe.Pointer(&y),
		unsafe.Pointer(&child),
	) == 0 {
		return
	}

	c.windowPosX = int(x)
	c.windowPosY = int(y)
}

func (c *nativeWindow) ClientToScreen(x, y int) (int, int) {
	if c.platform.wl != nil {
		return x, y // where the window is nobody tells
	}
	if c.platform.closed {
		return c.PosX() + x, c.PosY() + y
	}
	display := c.platform.display
	root := xRootWindow(display, c.platform.screen)

	var sx, sy int32
	var child uintptr

	if xTranslateCoordinates(
		display,
		c.platform.window,
		root,
		int32(c.toPhysical(x)), int32(c.toPhysical(y)),
		unsafe.Pointer(&sx), unsafe.Pointer(&sy),
		unsafe.Pointer(&child),
	) == 0 {
		return c.PosX() + x, c.PosY() + y
	}
	return c.toLogicalScreen(int(sx)), c.toLogicalScreen(int(sy))
}

// ScreenWorkArea intersects the monitor with _NET_WORKAREA. The latter is a
// single rect over the whole virtual desktop, so this cuts off panels along
// the outer edges of the desktop, but not ones between monitors.
func (c *nativeWindow) ScreenWorkArea(x, y int) (int, int, int, int) {
	if w := c.platform.wl; w != nil {
		return w.workArea()
	}
	ax, ay, aw, ah := c.screenWorkAreaPhysical(c.toPhysical(x), c.toPhysical(y))
	return c.toLogicalScreen(ax), c.toLogicalScreen(ay), c.toLogical(aw), c.toLogical(ah)
}

func (c *nativeWindow) screenWorkAreaPhysical(x, y int) (int, int, int, int) {
	mx, my, mw, mh := monitorRectForWindow(c.platform.display, c.platform.screen, x, y, 1, 1)
	wx, wy, ww, wh, ok := netWorkAreaX(c.platform.display, c.platform.screen)
	if !ok {
		return mx, my, mw, mh
	}
	left, top := max(mx, wx), max(my, wy)
	right, bottom := min(mx+mw, wx+ww), min(my+mh, wy+wh)
	if right <= left || bottom <= top {
		return mx, my, mw, mh
	}
	return left, top, right - left, bottom - top
}

// xSideButton is the side button of a mouse of X11 button 8 (back) or 9
// (forward)
func xSideButton(b uint32) MouseButton {
	if b == 9 {
		return MouseButtonForward
	}
	return MouseButtonBack
}
