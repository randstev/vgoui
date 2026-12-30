package platform

import (
	"image"
	"image/color"
	"time"
)

// DragEffect is what the application that took dragged files did with them
type DragEffect int

const (
	DragEffectNone DragEffect = iota
	DragEffectCopy
	DragEffectMove
	DragEffectLink
)

// Window is a native window. All the windows live on the UI thread (the main
// OS thread): its event loop serves them all and calls every callback there,
// so callbacks of different windows never run concurrently. Call the methods
// on the UI thread too - from the callbacks, or via Post/RunOnUIThread from
// other goroutines. Update, Close and Exec may be called from any goroutine.
type Window interface {
	// Change window
	Show()                   // Shows the window, non-modal; returns immediately. Brings a hidden window back.
	Hide()                   // Hides the window until the next Show; it stays open
	ShowModal(parent Window) // Shows the window as a modal dialog owned by parent; returns immediately
	Update()                 // Updates the window content
	Close() bool             // Closes the window
	Exec()                   // Waits for the window to close, running the event loop on the UI thread

	SystemHandle() any

	// Keyboard events
	OnKeyDown(func(keyCode Key, mods KeyModifiers) bool)
	OnKeyUp(func(keyCode Key, mods KeyModifiers))
	OnChar(func(char rune))

	// Mouse events
	OnMouseEnter(func())
	OnMouseLeave(func())
	OnMouseMove(func(x, y int))
	OnMouseButtonDown(func(btn MouseButton, x int, y int))
	OnMouseButtonUp(func(btn MouseButton, x int, y int))
	OnMouseButtonDblClick(func(btn MouseButton, x int, y int))
	OnMouseWheel(func(deltaX int, deltaY int))

	// What not every system has, see extraCallbacks
	OnMouseWheelFine(func(dx, dy float64))
	OnScroll(func(dx, dy float64))
	OnMagnify(func(zoom float64))
	OnTouch(func(TouchEvent))
	OnCompose(func(text string, caret int))
	FinishComposition()
	OnSessionEnd(func(final bool))
	SetShutdownReason(reason string)
	SetAccess(p AccessProvider)
	// AccessChanged tells the screen readers, if there are any
	AccessChanged(ev AccessEvent, id uint64, text string)
	// AccessWanted tells whether a screen reader or the like listens
	AccessWanted() bool

	// Window events
	OnCreated(func())
	OnPaint(func(rgba *image.RGBA))
	// SetDamage is called inside OnPaint: only these rectangles of the image,
	// in its pixels, differ from the last frame (none: nothing does). Not
	// called, the whole image is taken as changed.
	SetDamage(rects []image.Rectangle)
	OnMove(func(x, y int))
	OnResize(func(width, height int))
	OnCloseRequest(func() bool)
	// OnMinimizeRequest is called when the user minimizes the window; false
	// keeps it as it is. Where the system only tells of it afterwards (Linux,
	// macOS) the window comes back, unless it was hidden meanwhile.
	OnMinimizeRequest(func() bool)
	OnTimer(func())
	// SetTimer has OnTimer called once, after d; a negative d: never. A new
	// call replaces the one before.
	SetTimer(d time.Duration)
	// OnDeactivate is called when the window loses activation (keyboard
	// focus): the user switched to another window or application
	OnDeactivate(func())
	// OnActivate is called when the window gets activation (keyboard focus);
	// it may come more than once in a row
	OnActivate(func())
	// OnFilesDropped is called when files dragged from the system (e.g. from
	// the file manager) are dropped on the window, at (x, y) in client
	// coordinates
	OnFilesDropped(func(files []string, x, y int))
	// StartFileDrag drags the files out to other applications (e.g. to the
	// file manager) while the left button is held; done gets the result when
	// they are dropped (dropped is true, effect is what the target did with
	// them) or the drag is cancelled: before StartFileDrag returns on Windows
	// and Linux, later on macOS, where the drag goes on in the event loop.
	// It returns false where the drag couldn't start: nothing happened then.
	StartFileDrag(files []string, done func(effect DragEffect, dropped bool)) bool

	// Window appearance
	SetTitle(title string)
	SetAppIcon(icon *image.RGBA)
	SetBackgroundColor(color color.RGBA)
	SetMouseCursor(cursor MouseCursor)
	// SetDarkMode switches the window frame (title bar) to its dark or light
	// look, to match the application's theme
	SetDarkMode(dark bool)

	Move(width int, height int)
	// MoveClient puts the corner of the client area at a point of the screen
	// (of ClientToScreen)
	MoveClient(x, y int)
	MoveToCenterOfScreen()
	Resize(width int, height int)
	// SetMinSize keeps the user from making the client area smaller than
	// width x height (logical pixels)
	SetMinSize(width int, height int)
	MinimizeWindow()
	MaximizeWindow()
	// RestoreWindow returns a maximized window to its normal size
	RestoreWindow()
	IsMaximized() bool
	// SetFullscreen covers the whole screen with the window, without its
	// frame, or brings it back
	SetFullscreen(on bool)
	IsFullscreen() bool
	// SetOpacity makes the whole window see-through: 0..1, 1 opaque
	SetOpacity(opacity float64)
	// SetProgress shows a task's progress on the taskbar button, 0..1; a
	// negative value: none. Where the system has none it does nothing.
	SetProgress(frac float64)
	// SetBadge shows a short text on the program's icon: in the dock of a
	// Mac (text), over the taskbar button on Windows (icon, a small
	// picture of it); "" takes it away. Where the system has none it does
	// nothing.
	SetBadge(text string, icon *image.RGBA)
	// SetAlwaysOnTop keeps the window above the other windows
	SetAlwaysOnTop(onTop bool)
	// RequestAttention marks the window in the taskbar/dock until the user looks at it
	RequestAttention()
	// Beep plays the system alert sound
	Beep()

	SetAllowMinimize(allow bool)
	SetAllowMaximize(allow bool)
	// SetDialogFrame gives the window the frame of a dialog: no buttons but
	// the close one, no icon, a size the user does not change
	SetDialogFrame()

	// Get window information
	Size() (width, height int)
	Pos() (x, y int)
	PosX() int
	PosY() int
	Width() int
	Height() int
	KeyModifiers() KeyModifiers
	DrawTimeUs() int64
	// Scale returns how many pixels of the image given to OnPaint a logical
	// pixel takes: 1, or e.g. 2 on a Retina screen. The sizes, positions and
	// mouse coordinates are all logical.
	Scale() float64

	// SetTextInputRect tells the input method where the caret is, in the
	// client area: the window of a composition (Chinese, Japanese, Korean)
	// and its candidates are shown next to it
	SetTextInputRect(x, y, width, height int)
	// SetTextInputActive tells whether the focus is in a field that takes
	// text (a text box): only then do the keys go to the input method of
	// macOS (UseMacInputMethod); elsewhere they come to the form as they
	// are - a held key repeats, no composition starts on a button
	SetTextInputActive(active bool)

	// ClientToScreen converts a point in the window's client area to screen coordinates
	ClientToScreen(x, y int) (screenX, screenY int)
	// ScreenWorkArea returns the usable area (without taskbar/dock) of the
	// monitor containing the screen point (x, y)
	ScreenWorkArea(x, y int) (areaX, areaY, areaWidth, areaHeight int)
}
