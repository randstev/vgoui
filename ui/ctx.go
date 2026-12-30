// Package ui is an immediate-mode user interface over a retained frame.
//
// The program describes its whole interface in a view function, from its
// own data, every time something happens:
//
//	func view(u *ui.Ctx) {
//		u.Label("Name:")
//		u.TextBox("name", &app.name)
//		if u.Button("Greet") {
//			app.greeting = "Hello, " + app.name + "!"
//		}
//		u.Label(app.greeting)
//	}
//
// There are no widget objects. A widget call returns what happened to it
// in this pass and edits the program's values through pointers. The
// library keeps what the program does not: the recorded tree, its layout,
// the display list and a little state per widget id (a caret, a scroll
// offset).
//
// Rules:
//   - view runs on the UI thread, which is the main goroutine of the
//     program; other goroutines change the data and call Wake.
//   - Input is matched against the tree the user saw; after a widget
//     reports a change, view runs once more before drawing, so the
//     picture never lags behind the data.
//   - Nothing runs while nothing happens: no frames, no timers but the
//     caret's while a text box has the focus.
//
// AGENTS.md at the root of the module is the guide: rules, mistakes to
// avoid, recipes. The functions of Ctx, by what they do:
//
//   - Layout: Col, Row, Grid, Wrap, Group, Foldout, Scroll, ScrollXY,
//     SplitH, SplitV, Tabs, TabBar, Toolbar, StatusBar, Spacer, Space,
//     Separator, WindowPadding.
//   - Settings of the next widget: Weight, Size, Align, Padding, Spacing,
//     Enabled, Style, FontSize, Color, Icon, Primary, Placeholder,
//     Expanded.
//   - Text: Label, Labelf, Text (wrapped), Link, IconLabel, Tooltip,
//     Toast.
//   - Input: Button, IconButton, ToggleButton, IconToggle, Checkbox,
//     Switch, Radio, Segments, Slider, Number, Combo, TextBox, Password,
//     TextArea, Suggest, Editor (over a TextDoc), ColorButton,
//     ColorPicker, DateButton, Calendar.
//   - Data: List, Table, TableTree, Tree, Chart, Sparkline.
//   - Looks: Look, Themed, SetTheme, SetZoom, Zoom, ZoomKeys.
//   - Data: List, Table, Tree and TreeItem, Progress, Spinner, Image,
//     Canvas.
//   - Menus and dialogs: MenuBar, Menu, MenuItem, MenuCheck,
//     MenuSeparator, ContextMenu, Popover, Dialog, Message, Confirm,
//     Prompt, OpenFile, SaveFile, SelectFolder, Print.
//   - Dragging: DragSource, DropTarget, DropHovering, Dragging, DragFiles,
//     Dropped, DroppedHere; DropIndex, DragPreview, Glide (reorder.go).
//   - The keyboard and the pointer: Shortcut, Typed, KeyMods, Focus,
//     Focused, ClearFocus, Hovered, SetCursor.
//   - The window: SetTitle, SetTheme, FollowSystemTheme, CloseRequested, MinimizeRequested,
//     Close, Done, Hide, Show, Active, Minimize, Maximize, Maximized,
//     Restore, SetFullscreen, Fullscreen, SetAlwaysOnTop, SetOpacity,
//     MoveWindow, ResizeWindow, WindowPos, WindowSize, RequestAttention,
//     SetTaskbarProgress, Beep.
//   - Runs of view: Wake, WakeIn, Animate, Changed; Stats.
//   - Ids: ID, PushID, PushIDString, PopID.
//
// Functions of the package reach the system: NewTray, Notify, Hotkey,
// OpenURL, Clipboard, SetAutostart, KeepAwake, SingleInstance, Screens...
//
// Ids: a widget's id is its whole label hashed with the ids pushed by
// PushID and with the nearest interactive widget around it; only the part
// before "##" is shown, so "Delete##3" is a Delete button of its own. Give
// the rows of a loop an id with PushID or ID.
package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/randstev/vgoui/internal/platform"
)

// Options of a window
type Options struct {
	Title         string
	Width, Height int // logical pixels; 0: 640 x 480
	MinWidth      int
	MinHeight     int
	Maximized     bool
	Theme         *Theme // nil: LightTheme
	// Adjust changes the themes of the desktop, light and dark, for SystemTheme:
	// the accent, the density
	Adjust      func(Theme) Theme
	Icon        image.Image // the window's icon; nil: the system's
	SystemTheme bool        // the theme follows the desktop's, light or dark
	Hidden      bool        // the window is not shown until Ctx.Show (a program in the tray)
	Dialogs     DialogStyle // where Dialog, Message... are shown
	Menus       MenuPlace   // where MenuBar puts the menus: the system's bar on a Mac
	Zoom        float64     // of the whole content, see Ctx.SetZoom; 0: 1
	// Remember keeps the window's place and size from run to run under
	// this name (the program's own), in the user's config folder
	Remember string
	// OnClose is asked when the user closes the window; false keeps it
	// open. nil: it closes.
	OnClose func() bool
}

// Stats tell what the last passes did
type Stats struct {
	Runs, ReRuns int // runs of view
	Frames       int // paints that drew something
	Nodes, Items int // in the shown tree and its display list
	DupIDs       int // interactive widgets that had to get a derived id
	Damage       []image.Rectangle
	View, Layout time.Duration
	Paint        time.Duration
}

// Mods are the modifier keys
type Mods = platform.KeyModifiers

// Key is a key code
type Key = platform.Key

// Ctx is a window and its user interface. view gets it in every pass.
type Ctx struct {
	win platform.Window
	// underlays are those of the paint going on, and hadUnderlays whether the
	// last one had any
	underlays    []platform.Underlay
	hadUnderlays bool
	view         func(*Ctx)
	opts         Options

	theme       Theme
	themeChange bool
	styled      bool  // the theme has Styles
	themed      *look // of the Themed being recorded
	fonts       *fonts
	zoom        float64
	scale       float64 // of the window, for measuring text: what the layout was made for

	trees         [2]tree
	title         string
	shown         *tree // what the user sees: input is matched against it
	rec           *tree // being recorded
	cur           int32 // the parent of the next node
	last          uint64
	lastIdx       int32
	nx            next
	idStack       []uint64
	passive       []passiveCount // per depth of the id stack: the passive nodes of its scope so far
	passiveAll    uint64
	feeds         []uint64        // the ScrollViews of this run
	reveal        uint64          // the widget to scroll to after the layout
	submitted     uint64          // the text box or area submitted in this run
	badge         string          // of SetBadge
	textSel       textSel         // in a RichText
	hoverWatch    []uint64        // the boxes whose hover matters: a move in or out of one runs a pass
	boxWasHovered map[uint64]bool // what Hovered said of them
	textCap       int             // while measuring: the MaxWidth of the container around
	downAt        image.Point
	upClick       bool // the left button went up in this pass where it went down, not after a drag

	states map[uint64]*stateEntry
	runs   uint32

	// Input
	ev          event
	ptr         image.Point
	hot         uint64 // under the pointer
	active      uint64 // pressed, until the button is released
	focus       uint64
	clicked     uint64 // pressed and released on the same widget, in this pass
	wheelTarget uint64
	popup       uint64 // the widget whose pop-up is open
	focusText   bool   // the focus is on a text box
	ownText     uint64 // the canvas with a text of the program (TextInput)
	textRect    image.Rectangle
	changed     bool
	again       bool            // view asked for another run
	assumed     []assumedSize   // the sizes lists and tables recorded their rows for
	lastUsed    bool            // a widget used the key of the last pass
	focusMoved  bool            // by Focus: the caret goes to the end of the text
	selectAll   uint64          // by SelectAll: the text box whose text is all selected in its next pass
	textWin     platform.Window // that was told of focusText
	dialogWins  []*dialogWin    // the dialogs in windows of their own
	onTop       bool            // SetAlwaysOnTop
	dialogClose uint64          // the one whose close button was pressed
	opened      bool            // Open is done: dialogs may have windows
	focusRing   bool            // the keyboard is in use: the focus is shown on buttons and tabs too
	tabbed      bool            // the focus came by Tab in this pass
	hoverMoved  bool            // the pointer moved onto another widget in this pass
	altDown     bool

	tree       *treeCtx        // the Tree being recorded
	wrapW      map[uint64]int  // the width each paragraph was given
	arena      []int           // the layout's scratch ints
	xsCache    [16]lineXsEntry // the editor's last lines measured
	xsNext     int
	relayout   bool // a paragraph got another width: lay out again
	menu       menus
	dialogs    []shownDialog
	modal      uint64 // the backdrop of the modal dialog, 0 if none
	modalLevel int
	recLevel   int // while recording: the level of the dialog being recorded
	cursor     platform.MouseCursor

	blinkOn bool
	blinkAt time.Time

	// the tooltip: shown after the pointer rests on a widget
	tipSince   time.Time
	tipShown   bool
	tipBlocked bool // a press hides it until the pointer moves to another widget
	tipAt      image.Point

	// Painting
	dl        [2]displayList
	drawn     *displayList // what the buffer holds
	building  *displayList
	lastPix   *uint8
	lastSize  image.Point
	lastScale float64
	paints    int
	cv        canvas
	par       paintPar // rasterpar.go
	damage    []image.Rectangle
	images    map[image.Image]*shownImage
	themeGen  int
	layerSeq  uint64
	animating bool      // Animate asked for another frame
	frameAt   time.Time // when it is due
	grab      uint64    // the canvas that got the right or the middle button, until its release
	timerAt   time.Time
	wakeAt    time.Time    // a pass is due then
	runNo     atomic.Int64 // counts the runs of view
	wakeMu    sync.Mutex
	wakes     map[uintptr]*wakeLater // of WakeIn, by who called
	toasts    []toast
	drag      dragging
	inactive  bool // another window has the keyboard

	winPlace windowPlace
	unfollow func() // stops following the system's theme

	stats   Stats
	dupWarn func(label string)
	closed  bool
	inPass  bool
	waking  atomic.Bool
	// the close button: watched while view asks CloseRequested
	watchClose, closeReq bool
	// the minimize button, the same way
	watchMin, minReq bool
	// the pop-ups in windows of their own; over is the one under the pointer
	popouts           []*popout
	over              *popout
	noPopouts, hidden bool
	touch             touches
	penDown, penRight bool
	wheelX, wheelY    float64 // the parts of a notch so far
	acc               accWin  // what the screen readers were told
	accSet            uint64
	accSetTo          float64
	accSaid           int
	ending            bool   // the session ends, in this pass
	hold, held        string // HoldShutdown: asked for by view, told to the system
	compose           string // in the input method
	nativeItems       map[uint64][]platform.NativeMenuItem
	nativeSig         uint64
	nativeOn          bool // the menus are in the system's bar
	nativeRec         bool // this run of view recorded them
	composeAt         int  // the caret in it
	done              chan struct{}
	doneOnce          sync.Once

	dnd   dndState // reorder.go, motion.go: the drag of items, what glides
	forms forms    // validation, mnemonics, the default buttons, right to left (forms.go, rtl.go)
}

type evKind uint8

const (
	evNone evKind = iota
	evMove
	evDown
	evUp
	evWheel
	evKey
	evChar
	evDrop  // files dropped on the window
	evPinch // two fingers on a canvas
)

type event struct {
	kind   evKind
	dbl    bool
	btn    platform.MouseButton
	key    platform.Key
	mods   platform.KeyModifiers
	ch     rune
	dx, dy int     // evWheel: whole notches
	wx, wy float64 // evWheel: notches and their parts, or (pixels) logical pixels
	pixels bool
	zoom   float64 // evPinch
	used   bool
	files  []string // evDrop
}

// Run opens a window, runs until it is closed and returns. Call it from
// main: the main goroutine is the UI thread.
//
// Without a display (a server) it tells so on stderr and returns the error.
func Run(opts Options, view func(u *Ctx)) error {
	if err := CanOpen(); err != nil {
		fmt.Fprintln(os.Stderr, "vgoui: cannot open a window:", err)
		return err
	}
	Exec(Open(opts, view))
	return nil
}

// CanOpen tells why no window can be opened, nil if one can: on a server
// without a display a program may go on without windows. Call it from main.
func CanOpen() error { return platform.CanOpen() }

// Exec runs the event loop until the window c is closed (the loop serves
// every window). Call it from main.
func Exec(c *Ctx) { c.win.Exec() }

// Open opens a window that runs view; the event loop of Run (or of the
// first window's Run) serves it. On the UI thread only. Without a display it
// ends the program: see CanOpen.
func Open(opts Options, view func(u *Ctx)) *Ctx {
	if opts.Width <= 0 || opts.Height <= 0 {
		opts.Width, opts.Height = 640, 480
	}
	c := &Ctx{view: view, opts: opts, fonts: sharedFonts(), states: map[uint64]*stateEntry{}, done: make(chan struct{}), scale: 1, zoom: 1}
	if opts.Zoom > 0 {
		c.zoom = min(max(opts.Zoom, minZoom), maxZoom)
	}
	c.setTheme(LightTheme())
	if opts.Theme != nil {
		c.setTheme(*opts.Theme)
	}
	if opts.SystemTheme {
		c.setTheme(c.systemTheme())
	}
	c.shown, c.rec = &c.trees[0], &c.trees[1]
	c.drawn, c.building = &c.dl[0], &c.dl[1]
	if os.Getenv("VGOUI_DEBUG_IDS") != "" {
		c.dupWarn = func(label string) { println("ui: duplicate id:", label) }
	}
	c.nx.clear()
	c.menu.level, c.menu.hlFirst = -1, -1

	w := platform.CreateWindow(opts.Title, -1, -1, opts.Width, opts.Height, true, opts.Maximized)
	c.title = opts.Title
	if opts.Icon != nil {
		b := opts.Icon.Bounds()
		icon := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(icon, icon.Rect, opts.Icon, b.Min, draw.Src)
		w.SetAppIcon(icon)
		platform.RememberAppIcon(icon) // of the dialogs, the notifications
	}
	c.win = zoomWin{w, c}
	w = c.win
	if opts.MinWidth > 0 || opts.MinHeight > 0 {
		w.SetMinSize(opts.MinWidth, opts.MinHeight)
	}
	c.applyWindowTheme()
	if opts.Remember != "" {
		c.restorePlace()
	}
	c.connect()
	if opts.SystemTheme {
		c.FollowSystemTheme(true)
	}
	c.pass()
	c.hidden = opts.Hidden
	if !opts.Hidden {
		w.Show()
	}
	switch {
	case len(c.dialogs) == 0:
		c.opened = true
	case runtime.GOOS == "linux" && !platform.IsHeadless():
		// one is open from the start; the window manager is still placing
		// the window it is to be over
		time.AfterFunc(200*time.Millisecond, func() {
			platform.Post(func() {
				c.opened = true
				c.Wake()
			})
		})
	default:
		c.opened = true
		c.Wake()
	}
	c.notePlace()
	return c
}

func rgbaOf(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

func (c *Ctx) applyWindowTheme() {
	bg := c.theme.Background
	c.win.SetBackgroundColor(rgbaOf(bg))
	c.win.SetDarkMode(c.theme.Dark)
	for _, d := range c.dialogWins {
		c.dialogTheme(d)
	}
}

func (c *Ctx) connect() {
	w := c.win
	w.OnPaint(c.paint)
	w.OnResize(func(int, int) {
		c.notePlace()
		c.pass()
	})
	w.OnMove(func(int, int) {
		c.notePlace()
		c.movedWindow()
	})
	w.OnMouseMove(func(x, y int) {
		c.over = nil
		c.mouseMove(x, y)
	})
	w.OnMouseButtonDown(func(b platform.MouseButton, x, y int) { c.mouseDown(b, x, y, false) })
	w.OnMouseButtonDblClick(func(b platform.MouseButton, x, y int) { c.mouseDown(b, x, y, true) })
	w.OnMouseButtonUp(c.mouseUp)
	w.OnMouseLeave(func() {
		if c.over == nil { // else it went to a pop-up's own window
			c.mouseLeave()
		}
	})
	w.OnMouseWheel(c.mouseWheel)
	w.OnMouseWheelFine(c.mouseWheelFine)
	w.OnScroll(c.mouseScroll)
	w.OnMagnify(c.magnify)
	w.OnTouch(c.onTouch)
	w.SetAccess(accessProvider{c, nil})
	w.OnSessionEnd(c.sessionEnd)
	w.OnCompose(c.composed)
	w.OnFilesDropped(c.filesDropped)
	w.OnKeyDown(c.keyDown)
	w.OnKeyUp(func(k platform.Key, _ platform.KeyModifiers) { c.keyUp(k) })
	w.OnChar(c.char)
	w.OnTimer(c.timer)
	w.OnDeactivate(c.lostActive)
	w.OnActivate(c.gotActive)
	w.OnCloseRequest(func() bool {
		if c.closed {
			return true
		}
		if c.watchClose && !c.closed {
			c.closeReq = true // view decides, and closes it with Close
			c.pass()
			return false
		}
		if c.opts.OnClose != nil && !c.opts.OnClose() {
			return false
		}
		c.markClosed()
		return true
	})
	w.OnMinimizeRequest(func() bool {
		if c.closed || !c.watchMin {
			return true
		}
		c.minReq = true // view decides
		c.pass()
		return false
	})
}

// lostActive: the user went to another window
func (c *Ctx) lostActive() {
	if c.closed {
		return
	}
	c.altDown = false
	c.inactive, c.blinkOn = true, false
	if c.active != 0 && !c.inPass {
		// a press whose release goes elsewhere (Alt+Tab, Win+L, a prompt of
		// the system): no drag goes on, no click comes of the release
		c.active = 0
		c.drag = dragging{}
		c.pass()
	}
	c.update()
	c.schedule()
	if !c.menuOpen() && c.popup == 0 && !c.anyPopout() {
		return
	}
	f := func() { // an open menu does not stay above another program
		if !c.closed && c.inactive {
			c.closeMenus()
			c.popup = 0
			c.pass()
		}
	}
	if c.inPass {
		platform.Post(f)
	} else {
		f()
	}
}

func (c *Ctx) gotActive() {
	if c.closed {
		return
	}
	was := c.inactive
	c.inactive = false
	if c.nativeOn && nativeOwner != c { // its menus in the bar
		c.nativeSig = 0
		c.Wake()
	} else if !c.nativeOn && nativeOwner != nil && nativeOwner != c {
		nativeOwner.dropNativeBar() // not another window's menus over this one
	}
	if was && len(c.dialogWins) > 0 {
		c.Wake() // the pop-ups of a dialog get their windows back
	}
	c.showCaret()
	c.update()
	c.schedule()
}

func (c *Ctx) composed(text string, caret int) {
	c.compose, c.composeAt = text, min(max(caret, 0), len(text))
	if c.ownText != 0 { // the program draws it
		if c.inPass {
			c.Wake()
			return
		}
		c.ev = event{}
		c.pass()
		return
	}
	c.showCaret()
	c.update()
}

func (c *Ctx) filesDropped(files []string, x, y int) {
	c.ptr = image.Pt(x, y)
	c.hot = c.hit(x, y)
	c.ev = event{kind: evDrop, files: files, mods: c.KeyMods()}
	c.pass()
}

func (c *Ctx) keyUp(k platform.Key) {
	if k == platform.KeyAlt && c.altDown && !c.closed {
		c.altDown = false
		c.update()
	}
}

// movedWindow: the menus close, the rest goes along with the window
func (c *Ctx) movedWindow() {
	if c.closed || !c.anyPopout() || c.inPass {
		return
	}
	c.closeMenus()
	c.popup = 0
	for _, po := range c.popouts {
		po.r = image.Rectangle{}
	}
	c.pass()
}

func (c *Ctx) markClosed() {
	c.savePlace()
	c.dropNativeBar()
	if c.unfollow != nil {
		c.unfollow()
	}
	c.closed = true
	for len(c.dialogWins) > 0 {
		c.closeDialogWin()
	}
	c.closePopouts()
	c.wakeMu.Lock()
	for _, w := range c.wakes {
		w.timer.Stop()
	}
	c.wakeMu.Unlock()
	c.doneOnce.Do(func() { close(c.done) })
}

// Close closes the window (from view too: after the pass)
func (c *Ctx) Close() {
	if c.closed {
		return
	}
	c.markClosed()
	if c.inPass {
		platform.Post(func() { c.win.Close() })
		return
	}
	c.win.Close()
}

// CloseRequested is true in the pass of a press on the window's close
// button (or Alt+F4). While view asks it, the window does not close by
// itself: view closes it with Close, after a question for example.
func (c *Ctx) CloseRequested() bool {
	c.watchClose = true
	return c.closeReq
}

// MinimizeRequested is true in the pass of a press on the window's minimize
// button. While view asks it, the window is not minimized by itself: view
// calls Hide, to leave only the icon in the tray, or Minimize.
func (c *Ctx) MinimizeRequested() bool {
	c.watchMin = true
	return c.minReq
}

// Done is closed when the window closes: the goroutines that serve the
// window stop on it
func (c *Ctx) Done() <-chan struct{} { return c.done }

// Post runs f on the UI thread after the current event; any goroutine.
// Open a window from a widget's handler through it.
func Post(f func()) { platform.Post(f) }

// WakeIn runs view again after d: for what changes with time, like a
// clock. Any goroutine. Called by every run of view it does not pile up: a
// later run's call takes the place of the one the same line made before.
func (c *Ctx) WakeIn(d time.Duration) {
	var pc [1]uintptr
	runtime.Callers(2, pc[:])
	run, at := c.runNo.Load(), time.Now().Add(d)
	c.wakeMu.Lock()
	defer c.wakeMu.Unlock()
	w := c.wakes[pc[0]]
	if w == nil {
		if c.wakes == nil {
			c.wakes = map[uintptr]*wakeLater{}
		}
		w = &wakeLater{timer: time.AfterFunc(d, c.Wake), at: at, run: run}
		c.wakes[pc[0]] = w
		return
	}
	if w.run == run && w.at.After(time.Now()) && at.After(w.at) {
		return // in a loop of one run: the soonest
	}
	w.timer.Reset(d)
	w.at, w.run = at, run
}

// wakeLater is what a line of the program asked of WakeIn
type wakeLater struct {
	timer *time.Timer
	at    time.Time
	run   int64
}

// Wake runs view again, for data changed outside it (a download finished,
// a channel delivered). Any goroutine.
func (c *Ctx) Wake() {
	if c.waking.Swap(true) {
		return // one is on its way
	}
	platform.Post(func() {
		c.waking.Store(false)
		if !c.closed {
			c.pass()
		}
	})
}

// Animate asks for another run of view after this frame, some 60 a second
// while every run calls it, and returns the time now:
//
//	if app.spinning {
//		app.angle = float64(u.Animate().UnixMilli()%1000) / 1000
//	}
func (c *Ctx) Animate() time.Time {
	c.animating = true
	return time.Now()
}

// Cursor is the look of the pointer
type Cursor int

const (
	CursorDefault   = Cursor(platform.MouseCursorNotDefined) // the widget's own
	CursorArrow     = Cursor(platform.MouseCursorArrow)
	CursorHand      = Cursor(platform.MouseCursorPointer)
	CursorResizeHor = Cursor(platform.MouseCursorResizeHor)
	CursorResizeVer = Cursor(platform.MouseCursorResizeVer)
	CursorText      = Cursor(platform.MouseCursorIBeam)
	CursorCross     = Cursor(platform.MouseCursorCross)
	CursorMove      = Cursor(platform.MouseCursorMove)
)

// SetCursor sets the look of the pointer over the last widget
func (c *Ctx) SetCursor(cur Cursor) {
	if c.last != 0 {
		c.rec.nodes[c.lastNode()].cursor = cur
	}
}

// Changed tells that view changed the program's data in a way no widget
// reported: view runs once more before drawing
func (c *Ctx) Changed() { c.again = true }

// SetTheme changes the theme; the next frame is drawn whole
func (c *Ctx) SetTheme(t Theme) {
	if c.unfollow == nil && t == c.theme { // the same, set in each run: nothing to draw again
		return
	}
	c.FollowSystemTheme(false)
	c.applyTheme(t)
}

func (c *Ctx) applyTheme(t Theme) {
	c.setTheme(t)
	c.themeGen++
	c.themeChange = true
	c.applyWindowTheme()
	c.again = true
}

// Theme returns the theme in use
func (c *Ctx) Theme() Theme { return c.theme }

// Stats returns what the last passes did
func (c *Ctx) Stats() Stats { return c.stats }

// WindowSize is the window's client size in logical pixels
func (c *Ctx) WindowSize() (w, h int) { return c.win.Size() }

// SetTitle changes the title of the window; it may be called on every pass
func (c *Ctx) SetTitle(title string) {
	if title != c.title {
		c.title = title
		c.win.SetTitle(title)
	}
}

// mouseLeave: the pointer is over nothing of the window
func (c *Ctx) mouseLeave() {
	was := c.ptr
	c.ptr = nowhere
	if c.active == 0 && c.hot == 0 && c.crossedBox(was, nowhere) {
		c.pass()
		return
	}
	if c.hot != 0 && c.active == 0 {
		c.hot = 0
		c.pass()
	}
}

// --- Input -----------------------------------------------------------------

func (c *Ctx) mouseMove(x, y int) {
	was := c.ptr
	c.ptr = image.Pt(x, y)
	h := c.hit(x, y)
	if c.active != 0 || c.grab != 0 {
		c.hot = h
		c.ev = event{kind: evMove}
		c.pass()
		return
	}
	if h != c.hot {
		c.hot = h
		c.ev = event{kind: evMove}
		c.hoverMoved = true
		c.tipShown, c.tipBlocked, c.tipSince = false, false, time.Now()
		c.pass()
		return
	}
	if n := c.shown.find(h); n != nil && n.flags&fTrack != 0 || c.crossedBox(was, c.ptr) {
		c.ev = event{kind: evMove}
		c.pass()
	}
}

// isMenuTitle tells whether the shown node is a title of the menu bar
func (c *Ctx) isMenuTitle(id uint64) bool {
	n := c.shown.find(id)
	return n != nil && n.kind == kMenuTitle
}

func (c *Ctx) mouseDown(b platform.MouseButton, x, y int, dbl bool) {
	c.finishCompose()
	c.focusRing = false
	c.ptr = image.Pt(x, y)
	h := c.hit(x, y)
	c.hot = h
	c.tipShown, c.tipBlocked = false, true
	if c.textSel.id != 0 && h != c.textSel.id && b == platform.MouseButtonLeft {
		c.textSel = textSel{} // a press elsewhere: nothing selected
	}
	if c.popup != 0 && h != c.popup && !c.inOverlay(h) {
		c.popup = 0 // a press elsewhere closes the pop-up and goes on
	}
	if c.menuOpen() && !c.inOverlay(h) && !c.isMenuTitle(h) {
		c.closeMenus() // so do the menus
	}
	if b == platform.MouseButtonLeft && c.isMenuTitle(h) {
		c.active = h // a title keeps the focus where it was
	} else if b != platform.MouseButtonLeft {
		if n := c.shown.find(h); n != nil && n.kind == kCanvas {
			c.grab = h
		}
	} else {
		c.active = h
		if f := c.focusableAt(h); f != 0 {
			c.setFocus(f)
		} else if !c.inOverlay(h) {
			c.setFocus(0)
		}
	}
	if b == platform.MouseButtonLeft {
		c.downAt = c.ptr
	}
	c.ev = event{kind: evDown, btn: b, dbl: dbl, mods: c.KeyMods()}
	c.pass()
}

func (c *Ctx) mouseUp(b platform.MouseButton, x, y int) {
	c.ptr = image.Pt(x, y)
	h := c.hit(x, y)
	c.hot = h
	if b == platform.MouseButtonLeft {
		if c.active != 0 && h == c.active {
			c.clicked = h
		}
		c.active = 0
		c.upClick = !c.drag.on
		if c.drag.on {
			c.clicked, c.drag.landed = 0, true
		}
	} else {
		c.grab = 0
	}
	c.ev = event{kind: evUp, btn: b, mods: c.KeyMods()}
	c.pass()
}

func (c *Ctx) mouseWheel(dx, dy int) {
	c.wheelTarget = c.hitFlag(c.ptr.X, c.ptr.Y, fWheel)
	c.ev = event{kind: evWheel, dx: dx, dy: dy, wx: float64(dx), wy: float64(dy), mods: c.KeyMods()}
	c.pass()
}

// mouseWheelFine is the wheel by parts of a notch: what counts notches
// gets a whole one when the parts make it
func (c *Ctx) mouseWheelFine(dx, dy float64) {
	c.wheel(dx, dy, 1)
}

// scrollNotch is how many pixels of a touchpad are a notch of the wheel,
// for what counts notches
const scrollNotch = 40

// mouseScroll is a touchpad that tells the pixels to scroll by
func (c *Ctx) mouseScroll(dx, dy float64) { c.wheel(dx, dy, scrollNotch) }

// wheel scrolls by dx, dy, of which a notch is so many
func (c *Ctx) wheel(dx, dy, notch float64) {
	whole := func(sum *float64, d float64) int {
		if d != 0 && (d > 0) != (*sum > 0) {
			*sum = 0 // turned back
		}
		*sum += d
		n := math.Trunc(*sum + 1e-9*d)
		*sum -= n
		return int(n)
	}
	c.wheelTarget = c.hitFlag(c.ptr.X, c.ptr.Y, fWheel)
	c.ev = event{kind: evWheel, dx: whole(&c.wheelX, dx/notch), dy: whole(&c.wheelY, dy/notch), wx: dx, wy: dy,
		pixels: notch != 1, mods: c.KeyMods()}
	c.pass()
}

// magnify is two fingers moved apart on a touchpad
func (c *Ctx) magnify(zoom float64) {
	if c.closed || zoom <= 0 {
		return
	}
	c.wheelTarget = c.hitFlag(c.ptr.X, c.ptr.Y, fWheel)
	c.ev = event{kind: evPinch, zoom: zoom, mods: c.KeyMods()}
	c.pass()
}

// wheelBy is how far the wheel scrolls, where a notch is of notch pixels
func (c *Ctx) wheelBy(notch float64) (dx, dy float64) {
	if c.ev.pixels {
		return c.ev.wx, c.ev.wy
	}
	return c.ev.wx * notch, c.ev.wy * notch
}

// finishCompose: the text being composed goes where it belongs, before
// the focus moves
func (c *Ctx) finishCompose() {
	if c.compose != "" && !c.inPass && !c.closed {
		c.inputWin().FinishComposition()
		c.compose = ""
	}
}

func (c *Ctx) keyDown(k platform.Key, mods platform.KeyModifiers) bool {
	if k == platform.KeyAlt {
		if !c.altDown {
			c.altDown = true // the mnemonics are underlined while it is held
			c.update()
		}
		if !c.menuOpen() {
			return false
		}
	}
	switch k {
	case platform.KeyTab, platform.KeyEnter, platform.KeySpace:
		c.focusRing = true
	case platform.KeyArrowLeft, platform.KeyArrowRight, platform.KeyArrowUp, platform.KeyArrowDown, platform.KeyHome, platform.KeyEnd:
		// moving in a list, a tree, a table, a text shows no rings: from one
		// widget to another (radio buttons, tabs) it does
		if n := c.shown.find(c.focus); n == nil || !movesInside(n.kind) {
			c.focusRing = true
		}
	}
	if c.menuOpen() {
		c.menuKey(k, mods)
		c.pass()
		return true
	}
	if k == platform.KeyEsc && c.popup != 0 {
		c.popup = 0
		c.pass()
		return true
	}
	if k == platform.KeyTab && !mods.Alt && !mods.Cmd && !mods.Ctrl && !c.wantsTab() {
		c.tabFocus(mods.Shift)
		c.pass()
		return true
	}
	if runtime.GOOS == "darwin" && c.focusText {
		k, mods = macTextKey(k, mods)
	}
	// rtl.go, forms.go: Left and Right swapped; Enter on a checkbox
	k = c.rtlKey(k)
	if c.enterToDefault(k, mods) {
		return true
	}
	c.ev = event{kind: evKey, key: k, mods: mods}
	c.pass()
	if !c.lastUsed && k == platform.KeyTab && mods.Ctrl && !mods.Alt && !mods.Cmd && c.wantsTab() {
		c.tabFocus(mods.Shift) // the program has no use for it
		c.pass()
		return true
	}
	if !c.lastUsed && c.unusedKey(k, mods) { // forms.go: mnemonics, OnEnter, OnEscape
		return true
	}
	return c.lastUsed
}

// macTextKey: in a text on a Mac Cmd with an arrow goes to the end of the
// line or of the text (Option with one goes by words, as Ctrl does elsewhere)
func macTextKey(k platform.Key, mods platform.KeyModifiers) (platform.Key, platform.KeyModifiers) {
	if !mods.Cmd || mods.Ctrl || mods.Alt {
		return k, mods
	}
	shift := platform.KeyModifiers{Shift: mods.Shift}
	all := platform.KeyModifiers{Shift: mods.Shift, Cmd: true}
	switch k {
	case platform.KeyArrowLeft:
		return platform.KeyHome, shift
	case platform.KeyArrowRight:
		return platform.KeyEnd, shift
	case platform.KeyArrowUp:
		return platform.KeyHome, all
	case platform.KeyArrowDown:
		return platform.KeyEnd, all
	}
	return k, mods
}

// wantsTab: the focused widget takes Tab itself (an editor); Ctrl+Tab
// moves the focus then
func (c *Ctx) wantsTab() bool {
	n := c.shown.find(c.focus)
	return n != nil && n.kind == kEditor && n.on
}

func (c *Ctx) char(ch rune) {
	if ch < 32 || ch == 127 || !utf8.ValidRune(ch) {
		return
	}
	c.ev = event{kind: evChar, ch: ch, mods: c.KeyMods()}
	c.pass()
}

func (c *Ctx) timer() {
	if c.closed {
		return
	}
	now := time.Now()
	c.timerAt = time.Time{}
	c.touchTimer(touchNow())
	if c.closed {
		return
	}
	pass, paint := false, false
	if at := c.tipDue(); !at.IsZero() && !now.Before(at) {
		c.tipShown, c.tipAt = true, c.ptr
		pass = true
	}
	if c.animating && !now.Before(c.frameAt) || !c.wakeAt.IsZero() && !now.Before(c.wakeAt) {
		pass = true
	}
	if c.blinks() && !now.Before(c.blinkAt) {
		c.blinkOn = !c.blinkOn
		c.blinkAt = now.Add(time.Duration(c.theme.BlinkMs) * time.Millisecond)
		paint = true
	}
	switch {
	case pass:
		c.pass()
	case paint:
		c.update()
	}
	c.schedule()
}

// tipDue is when the tooltip under the pointer is to be shown; zero: none is
func (c *Ctx) tipDue() time.Time {
	if c.tipShown || c.tipBlocked || c.hot == 0 || c.active != 0 || c.menuOpen() {
		return time.Time{}
	}
	if n := c.shown.find(c.hot); n == nil || n.tip == "" {
		return time.Time{}
	}
	return c.tipSince.Add(time.Duration(c.theme.TooltipMs) * time.Millisecond)
}

func (c *Ctx) blinks() bool { return c.focusText && c.theme.BlinkMs > 0 && !c.inactive }

// frameTime is the time from one frame of an animation to the next
const frameTime = 16 * time.Millisecond

// schedule asks the window for a call of timer when something is due:
// nothing runs while nothing is
func (c *Ctx) schedule() {
	var at time.Time
	due := func(t time.Time) {
		if at.IsZero() || t.Before(at) {
			at = t
		}
	}
	if t := c.tipDue(); !t.IsZero() {
		due(t)
	}
	if c.blinks() {
		due(c.blinkAt)
	}
	if !c.wakeAt.IsZero() {
		due(c.wakeAt)
	}
	if c.animating {
		due(c.frameAt)
	}
	if t := c.touch.due(); !t.IsZero() {
		due(t)
	}
	if at.Equal(c.timerAt) || c.closed {
		return
	}
	c.timerAt = at
	if at.IsZero() {
		c.win.SetTimer(-1)
		return
	}
	c.win.SetTimer(max(0, time.Until(at)))
}

// showCaret restarts the blinking with the caret shown: after an edit or a move
func (c *Ctx) showCaret() {
	c.blinkOn = true
	c.blinkAt = time.Now().Add(time.Duration(c.theme.BlinkMs) * time.Millisecond)
}

func (c *Ctx) setFocus(id uint64) {
	if c.focus != id {
		c.focus = id
		c.focusMoved = false
		c.showCaret()
	}
}

// tabFocus moves the focus to the next (or previous) focusable widget of
// the shown tree, in tree order, wrapping
func (c *Ctx) tabFocus(back bool) {
	c.finishCompose()
	var order []uint64
	var walk func(i int32)
	walk = func(i int32) {
		n := &c.shown.nodes[i]
		if n.flags&fFocus != 0 {
			order = append(order, n.id)
		}
		c.shown.children(i, walk)
	}
	root := int32(rootMain)
	if c.popup != 0 {
		root = rootOverlay
	}
	if i, ok := c.shown.byID[c.modal]; ok && c.modal != 0 {
		root = i
	}
	if len(c.shown.nodes) > int(root) {
		walk(root)
	}
	if root == rootMain { // the panels over the window come after it
		c.shown.children(rootOverlay, walk)
	}
	if len(order) == 0 {
		return
	}
	at := -1
	for i, id := range order {
		if id == c.focus {
			at = i
		}
	}
	switch {
	case at < 0 && back:
		at = len(order) - 1
	case at < 0:
		at = 0
	case back:
		at = (at - 1 + len(order)) % len(order)
	default:
		at = (at + 1) % len(order)
	}
	c.setFocus(order[at])
	c.tabbed = true
	c.scrollIntoView(order[at])
}

// scrollIntoView scrolls the Scrolls around the shown node so that it is
// seen
func (c *Ctx) scrollIntoView(id uint64) bool {
	t := c.shown
	i, ok := t.byID[id]
	if !ok {
		return false
	}
	moved := false
	r := t.nodes[i].r
	for p := t.nodes[i].parent; p >= 0; p = t.nodes[p].parent {
		sn := &t.nodes[p]
		if sn.kind != kScroll {
			continue
		}
		s, ok := c.states[sn.id]
		if !ok {
			continue
		}
		st := scrollOf(s.v)
		if st == nil {
			continue
		}
		view := sn.r
		d := 0
		switch {
		case r.Dy() > view.Dy() || r.Min.Y < view.Min.Y:
			d = r.Min.Y - view.Min.Y
		case r.Max.Y > view.Max.Y:
			d = r.Max.Y - view.Max.Y
		}
		if d != 0 {
			st.off = max(0, st.off+float64(d))
			moved = true
		}
		r = r.Sub(image.Pt(0, d))
		moved = c.revealX(sn, st, &r, false) || moved
	}
	return moved
}

// scrollOf is the scroll state of a Scroll or a ScrollView
func scrollOf(v any) *scrollState {
	switch st := v.(type) {
	case *scrollState:
		return st
	case *feedState:
		return &st.scrollState
	}
	return nil
}

// hit is the deepest node taking the pointer at (x, y) in the shown
// tree: the overlay first; later siblings win
func (c *Ctx) hit(x, y int) uint64 { return c.hitFlag(x, y, fHover) }

func (c *Ctx) hitFlag(x, y int, fl flags) uint64 {
	t := c.shown
	if len(t.nodes) <= rootOverlay {
		return 0
	}
	p := image.Pt(x, y)
	var walk func(i int32) int32
	walk = func(i int32) int32 {
		n := &t.nodes[i]
		if i > rootOverlay && !p.In(n.r) {
			return -1
		}
		res := int32(-1)
		if n.flags&fl != 0 {
			res = i
		}
		if !n.inner.Empty() && !p.In(n.inner) {
			return res
		}
		for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
			if r := walk(ch); r >= 0 {
				res = r
			}
		}
		return res
	}
	if c.modal != 0 {
		// only the modal dialog and what lies above it
		res, from := int32(-1), false
		for ch := t.nodes[rootOverlay].first; ch >= 0; ch = t.nodes[ch].next {
			if t.nodes[ch].id == c.modal {
				from = true
			}
			if from {
				if r := walk(ch); r >= 0 {
					res = r
				}
			}
		}
		if res >= 0 {
			return t.nodes[res].id
		}
		return 0
	}
	if r := walk(rootOverlay); r >= 0 {
		return t.nodes[r].id
	}
	if r := walk(rootMain); r >= 0 {
		return t.nodes[r].id
	}
	return 0
}

// focusableAt is the node itself or its nearest ancestor that takes the focus
func (c *Ctx) focusableAt(id uint64) uint64 {
	t := c.shown
	i, ok := t.byID[id]
	for ok && i > rootOverlay {
		if t.nodes[i].flags&fFocus != 0 {
			return t.nodes[i].id
		}
		i = t.nodes[i].parent
	}
	return 0
}

func (c *Ctx) inOverlay(id uint64) bool {
	t := c.shown
	i, ok := t.byID[id]
	if !ok {
		return false
	}
	for i > rootOverlay {
		i = t.nodes[i].parent
	}
	return i == rootOverlay
}

// --- The pass ----------------------------------------------------------------

// pass handles the event in c.ev: one run of view, and one more without
// the event when something changed; then the window is asked to paint
func (c *Ctx) pass() {
	if c.closed {
		return
	}
	if c.inPass {
		// a system dialog's loop called back in: after this pass
		ev := c.ev
		platform.Post(func() {
			c.ev = ev
			c.pass()
		})
		return
	}
	start := time.Now()
	c.inPass = true
	defer func() { c.inPass = false }()
	c.runView()
	c.lastUsed = c.ev.used
	c.closeReq, c.minReq, c.ending = false, false, false
	c.dialogClose = 0
	// what changed is shown at once: view runs again without the event (a
	// few times at most, when a run opens what the next one fills)
	for k := 0; k < 3 && (c.changed || c.again); k++ {
		c.ev = event{}
		c.clicked = 0
		c.stats.ReRuns++
		c.runView()
	}
	c.ev = event{}
	c.clicked = 0
	c.upClick = false
	c.tabbed = false
	c.hoverMoved = false
	if c.active == 0 {
		c.drag = dragging{}
	}
	c.menu.pick = 0
	c.menu.hlFirst = -1
	c.afterPass()
	if c.animating {
		// from the start of the pass, so that a long one does not make the
		// frames rarer; a little later than now, to let the window paint
		c.frameAt = start.Add(frameTime)
		if t := time.Now().Add(frameTime / 4); c.frameAt.Before(t) {
			c.frameAt = t
		}
	}
	c.update()
	c.schedule()
}

// assumedSize is the size a widget took its node to have while it recorded
// what is visible of it; zero when it was not shown before
type assumedSize struct {
	id   uint64
	size image.Point
}

func (c *Ctx) runView() {
	t0 := clock()
	c.runs++
	c.stats.Runs++
	c.changed, c.again = false, false
	c.assumed = c.assumed[:0]
	c.watchClose, c.watchMin, c.animating = false, false, false
	c.hold = ""
	c.wakeAt = time.Time{}
	c.runNo.Add(1)
	if s := c.win.Scale(); s > 0 && s != c.scale {
		c.scale = s // text is measured at the new size: the layout follows
	}
	c.passive, c.passiveAll = c.passive[:0], 0
	c.feeds = c.feeds[:0]
	c.submitted = 0
	c.hoverWatch = c.hoverWatch[:0]
	if c.boxWasHovered == nil || len(c.boxWasHovered) > 64 {
		c.boxWasHovered = map[uint64]bool{}
	}
	c.rec.reset()
	c.idStack = append(c.idStack[:0], 0)
	c.nx.clear()
	w, h := c.win.Size()
	c.rec.nodes = append(c.rec.nodes,
		node{kind: kRoot, id: 1, first: -1, last: -1, next: -1, parent: -1, weight: -1, pad: c.theme.Padding, gap: -1, r: image.Rect(0, 0, w, h)},
		node{kind: kRoot, id: 2, first: -1, last: -1, next: -1, parent: -1, weight: -1, pad: 0, gap: -1, r: image.Rect(0, 0, w, h)},
	)
	c.rec.byID[1], c.rec.byID[2] = rootMain, rootOverlay
	c.cur = rootMain
	c.menu.level, c.menu.inBar, c.recLevel = -1, false, 0
	c.themed = nil
	c.nativeRec = false
	c.view(c)
	if c.nativeOn && !c.nativeRec { // the program stopped showing its menus
		c.nativeOn = false
		c.dropNativeBar()
	}
	c.recordToasts()
	c.recordDrag()
	t1 := clock()
	c.layout(c.rec)
	c.stats.View = t1 - t0
	c.stats.Layout = clock() - t1
	c.shown, c.rec = c.rec, c.shown
	for i := range c.shown.nodes {
		// a canvas of a new size is drawn again for it, by another run
		if n := &c.shown.nodes[i]; n.kind == kCanvas {
			if p, ok := n.ext.(*Painter); ok && (p.w != float64(n.r.Dx()) || p.h != float64(n.r.Dy())) {
				c.again = true
			}
		}
	}
	// a list or a table placed at another size than it recorded its rows
	// for (the first time, a bigger window) records them again
	for _, a := range c.assumed {
		if n := c.shown.find(a.id); n != nil && n.r.Size() != a.size {
			c.again = true
		}
	}
	c.stats.Nodes = len(c.shown.nodes)
	c.afterLayout()
	c.dndAfterLayout()
	c.sweepStates()
	// what went away loses the pointer, the focus, the pop-up
	for _, id := range []*uint64{&c.hot, &c.active, &c.focus, &c.popup} {
		if *id != 0 && c.shown.find(*id) == nil && (id != &c.active || !c.drag.on) { // a drag goes on without its item
			*id = 0
		}
	}
	if n := c.shown.find(c.focus); n != nil && n.flags&fDisabled != 0 { // and what was disabled, the focus
		c.focus = 0
	}
	c.updateModal()
	// a menu whose list was not recorded is closed, with the deeper ones;
	// unless view asked for another run, which records the ones it opened
	t := c.shown
	for lvl := range c.menu.chain {
		if c.again {
			break
		}
		found := false
		for ch := t.nodes[rootOverlay].first; ch >= 0; ch = t.nodes[ch].next {
			if n := &t.nodes[ch]; n.kind == kMenu && n.ival == lvl && n.anchor == c.menu.chain[lvl] {
				found = true
			}
		}
		if !found {
			c.menu.chain = c.menu.chain[:lvl]
			break
		}
	}
	if !c.menuOpen() {
		c.menu.kbd = false
	}
}

// afterPass tells the window what the tree implies: the cursor, the input
// method's place
func (c *Ctx) afterPass() {
	c.syncDialogs()
	c.syncPopouts()
	c.setHold()
	c.tellAccess()
	cur := platform.MouseCursorArrow
	if n := c.shown.find(c.hot); n != nil {
		switch n.kind {
		case kTextBox, kEditor:
			cur = platform.MouseCursorIBeam
		case kRich:
			cur = platform.MouseCursorIBeam
			if c.richCursor(n) {
				cur = platform.MouseCursorPointer
			}
		case kTable, kTableHead:
			if n.kind == kTableHead && n.parent >= 0 {
				n = &c.shown.nodes[n.parent]
			}
			if c.tableCursor(n) {
				cur = platform.MouseCursorResizeHor
			}
		case kSplit:
			cur = platform.MouseCursorResizeHor
			if n.on {
				cur = platform.MouseCursorResizeVer
			}
		case kSwitch, kToggle, kLink, kSegments, kFoldout, kSwatch, kDay, kTabBar,
			kButton, kCheck, kRadio, kCombo, kTabs, kPopupItem, kIconButton:
			cur = platform.MouseCursorPointer
		}
	}
	if n := c.shown.find(c.active); n != nil && n.kind == kTable && c.tableCursor(n) {
		cur = platform.MouseCursorResizeHor
	}
	if n := c.shown.find(c.active); n != nil && n.kind == kSplit {
		cur = platform.MouseCursorResizeHor
		if n.on {
			cur = platform.MouseCursorResizeVer
		}
	}
	if n := c.shown.find(c.hot); n != nil && n.cursor != 0 {
		cur = platform.MouseCursor(n.cursor)
	}
	if n := c.shown.find(c.active); n != nil && n.cursor != 0 {
		cur = platform.MouseCursor(n.cursor)
	}
	if cur != c.cursor {
		c.cursor = cur
		c.win.SetMouseCursor(cur)
		if c.over != nil {
			c.over.win.SetMouseCursor(cur)
		}
	}
	in, org := c.inputWin(), image.Point{}
	if k := len(c.dialogWins); k > 0 {
		in.SetMouseCursor(cur)
		org = c.dialogWins[k-1].org
	}
	n := c.shown.find(c.focus)
	text := n != nil && n.flags&fText != 0
	own := uint64(0) // (a menu that is open takes the letters)
	typing := c.shown.typing
	if o := c.shown.find(typing.id); o != nil && !text && !c.menuOpen() {
		own = typing.id
	}
	if text != c.focusText || own != c.ownText || in != c.textWin {
		c.focusText, c.ownText, c.textWin = text, own, in
		if !text {
			c.compose = ""
		}
		in.SetTextInputActive(text || own != 0)
	}
	if w, ok := in.(interface{ SetTextInputBypass(bool) }); ok {
		// a password is not for an input method, nor are the letters of a menu
		w.SetTextInputBypass(text && n.kind == kTextBox && n.sub || c.menuOpen())
	}
	if text {
		r := c.textRect.Sub(org)
		in.SetTextInputRect(r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	} else if own != 0 {
		p := c.shown.find(own).r.Min.Sub(org)
		in.SetTextInputRect(p.X+int(math.Round(typing.x)), p.Y+int(math.Round(typing.y)), 1, max(1, int(math.Round(typing.h))))
	}
}

// movesInside tells whether the arrows move inside the widget (its rows,
// its text) rather than the focus between widgets
func movesInside(k kind) bool {
	switch k {
	case kList, kTree, kTable, kTextBox, kEditor, kVirtual, kGridView:
		return true
	}
	return false
}
