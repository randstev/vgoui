package platform

import (
	"image"
	"time"
)

type nativeWindow struct {
	hwnd windowId

	extraCallbacks

	platform nativeWindowPlatform

	currentCursor MouseCursor
	lastSetCursor MouseCursor

	showMaximized bool

	mouseInside bool

	windowPosX   int
	windowPosY   int
	windowWidth  int
	windowHeight int

	lastMouseDownX    int
	lastMouseDownY    int
	lastMouseButton   MouseButton
	lastMouseDownTime time.Time
	dblClickTime      time.Duration

	drawTimes      [32]int64
	drawTimesIndex int

	// scale is how many pixels of the paint buffer a logical pixel takes,
	// set by the platform before each paint; 0 means 1
	scale float64

	// damage is what SetDamage told in the paint going on; nil if it didn't
	damage    []image.Rectangle
	damageSet bool
	painting  bool

	onKeyDown func(keyCode Key, mods KeyModifiers) bool
	onKeyUp   func(keyCode Key, mods KeyModifiers)
	onChar    func(char rune)

	// Mouse events
	onMouseEnter          func()
	onMouseLeave          func()
	onMouseMove           func(x, y int)
	onMouseButtonDown     func(button MouseButton, x, y int)
	onMouseButtonUp       func(button MouseButton, x, y int)
	onMouseButtonDblClick func(button MouseButton, x, y int)
	onMouseWheel          func(deltaX int, deltaY int)

	// Window events
	onCreated         func()
	onPaint           func(rgba *image.RGBA)
	onMove            func(x, y int)
	onResize          func(width, height int)
	onCloseRequest    func() bool
	onMinimizeRequest func() bool
	onTimer           func()
	onDeactivate      func()
	onActivate        func()
	onFilesDropped    func(files []string, x, y int)
}

// OnFilesDropped sets the function called when files dragged from the system
// (e.g. from the file manager) are dropped on the window; x, y is the point in
// client coordinates.
func (c *nativeWindow) OnFilesDropped(f func(files []string, x, y int)) {
	c.onFilesDropped = f
}

// SetDamage tells, inside OnPaint, what of the image changed
func (c *nativeWindow) SetDamage(rects []image.Rectangle) {
	c.damage = append(c.damage[:0], rects...)
	c.damageSet = true
}

// runPaint calls OnPaint; what is left of SetDamage's rectangles in the
// image: all of it if the function didn't call SetDamage
func (c *nativeWindow) runPaint(img *image.RGBA) []image.Rectangle {
	c.damageSet, c.painting = false, true
	if c.onPaint != nil {
		c.onPaint(img)
	}
	c.painting = false
	if !c.damageSet {
		c.damage = append(c.damage[:0], img.Rect)
	}
	out := c.damage[:0]
	for _, r := range c.damage {
		if r = r.Intersect(img.Rect); !r.Empty() {
			out = append(out, r)
		}
	}
	c.damage = out
	return out
}

func (c *nativeWindow) OnKeyDown(f func(keyCode Key, mods KeyModifiers) bool) {
	c.onKeyDown = f
}

func (c *nativeWindow) OnKeyUp(f func(keyCode Key, mods KeyModifiers)) {
	c.onKeyUp = f
}

func (c *nativeWindow) OnChar(f func(char rune)) {
	c.onChar = f
}

func (c *nativeWindow) OnMouseEnter(f func()) {
	c.onMouseEnter = f
}

func (c *nativeWindow) OnMouseLeave(f func()) {
	c.onMouseLeave = f
}

func (c *nativeWindow) OnMouseMove(f func(x, y int)) {
	c.onMouseMove = f
}

func (c *nativeWindow) OnMouseButtonDown(f func(button MouseButton, x, y int)) {
	c.onMouseButtonDown = f
}

func (c *nativeWindow) OnMouseButtonUp(f func(button MouseButton, x, y int)) {
	c.onMouseButtonUp = f
}

func (c *nativeWindow) OnMouseButtonDblClick(f func(button MouseButton, x, y int)) {
	c.onMouseButtonDblClick = f
}

func (c *nativeWindow) OnMouseWheel(f func(deltaX int, deltaY int)) {
	c.onMouseWheel = f
}

func (c *nativeWindow) OnCreated(f func()) {
	c.onCreated = f
}

func (c *nativeWindow) OnPaint(f func(rgba *image.RGBA)) {
	c.onPaint = f
}

func (c *nativeWindow) OnMove(f func(x, y int)) {
	c.onMove = f
}

func (c *nativeWindow) OnResize(f func(width, height int)) {
	c.onResize = f
}

func (c *nativeWindow) OnCloseRequest(f func() bool) {
	c.onCloseRequest = f
}

func (c *nativeWindow) OnMinimizeRequest(f func() bool) {
	c.onMinimizeRequest = f
}

func (c *nativeWindow) OnTimer(f func()) {
	c.onTimer = f
}

func (c *nativeWindow) OnDeactivate(f func()) {
	c.onDeactivate = f
}

func (c *nativeWindow) OnActivate(f func()) {
	c.onActivate = f
}

// growBuffer grows *buf to fit size bytes, if needed. Each window (and
// popup) owns its buffers, so concurrent paints on different windows never
// share memory.
func growBuffer(buf *[]byte, size int) []byte {
	if cap(*buf) < size {
		*buf = make([]byte, size)
	} else {
		*buf = (*buf)[:size]
	}
	return *buf
}

// Scale returns how many pixels of the image given to OnPaint a logical
// pixel (a unit of the window's sizes and of the mouse coordinates) takes:
// 1, or e.g. 2 on a Retina screen
func (c *nativeWindow) Scale() float64 {
	if c.scale <= 0 {
		return 1
	}
	return c.scale
}
