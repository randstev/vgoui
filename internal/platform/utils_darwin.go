package platform

// Darwin: callbacks from cocoa_darwin.go's ObjC classes plus Mac-specific
// input / size helpers. No cgo - callers are Go closures in the same binary.

import (
	"image"
	"image/color"
	"slices"
	"time"
	"unicode"
	"unsafe"
)

func go_on_paint(hwnd windowId, ptr unsafe.Pointer, width int, height int, scale float64) {
	// width/height come from drawRect's drawable rect in cocoa_darwin.go,
	// in pixels: points times scale.
	img := &image.RGBA{
		Pix:    unsafe.Slice((*uint8)(ptr), width*height*4),
		Stride: width * 4,
		Rect:   image.Rect(0, 0, width, height),
	}

	if win, ok := hwnds[hwnd]; ok {
		win.scale = scale
		win.windowPaint(img)
	}
}

func go_on_resize(hwnd windowId, width int, height int) {
	// width/height: NSWindow.contentLayoutRect (client area)
	if win, ok := hwnds[hwnd]; ok {
		if win.platform.maximizing && isWindowZoomed(hwnd) {
			win.platform.maximizing = false // the animation got there
		}
		win.windowResized(width, height)
	}
}

// zoomAnimationLimit is longer than the animation of zoom: (about 0.35 s):
// should the window never get maximized (e.g. it already fills the screen),
// it stops counting as maximizing then
const zoomAnimationLimit = time.Second

// go_on_will_zoom: the window is about to be maximized (or restored)
func go_on_will_zoom(hwnd windowId, maximize bool) {
	win, ok := hwnds[hwnd]
	if !ok || !maximize {
		return
	}
	win.platform.maximizing = true
	win.platform.zooms++
	zoom := win.platform.zooms
	time.AfterFunc(zoomAnimationLimit, func() {
		dispatchAsyncMain(func() {
			if win.platform.zooms == zoom {
				win.platform.maximizing = false
			}
		})
	})
}

// inputWindow is the window that gets the input of hwnd: none while a
// dialog is open over it (see ShowModal)
func inputWindow(hwnd windowId) (*nativeWindow, bool) {
	win, ok := hwnds[hwnd]
	if !ok || len(win.platform.modalChildren) > 0 {
		return nil, false
	}
	return win, true
}

// focusDialog brings the dialog a window waits for to the front, after the
// event being handled
func focusDialog(hwnd windowId) {
	dispatchAsyncMain(func() {
		if win, ok := hwnds[hwnd]; ok {
			if d := win.topDialog(); d != nil {
				makeWindowKey(d.hwnd, true)
			}
		}
	})
}

// waitsForDialog tells whether a dialog is open over the window
func waitsForDialog(hwnd windowId) bool {
	win, ok := hwnds[hwnd]
	return ok && len(win.platform.modalChildren) > 0
}

func go_on_close_request(hwnd windowId) bool {
	if waitsForDialog(hwnd) {
		focusDialog(hwnd)
		return false
	}
	win, ok := hwnds[hwnd]
	if !ok || win.onCloseRequest == nil {
		return true
	}
	return win.onCloseRequest()
}

// go_on_minimize_request tells whether a window just minimized is to come back
func go_on_minimize_request(hwnd windowId) bool {
	win, ok := hwnds[hwnd]
	if !ok {
		return false
	}
	p := &win.platform
	if p.ownMinimize {
		p.ownMinimize = false
		return false
	}
	if waitsForDialog(hwnd) {
		return true // it stays with its dialog
	}
	p.hidden = false
	if win.onMinimizeRequest == nil || win.onMinimizeRequest() {
		return false
	}
	own := p.ownMinimize // the handler minimized it: it stays
	p.ownMinimize = false
	return !own && !p.hidden
}

func go_on_window_will_close(hwnd windowId) {
	closePopupsOf(hwnd)
	if win, ok := hwnds[hwnd]; ok && !win.platform.closed {
		forgetAccess(win, func(uint64) bool { return false })
		win.platform.closed = true
		close(win.platform.done)
		if p := win.platform.modalParent; p != nil {
			p.platform.modalChildren = slices.DeleteFunc(p.platform.modalChildren, func(d *nativeWindow) bool { return d == win })
			win.platform.modalParent = nil
		}
		for _, d := range win.platform.modalChildren {
			d.platform.modalParent = nil
		}
		win.platform.modalChildren = nil
		if win.platform.dialog { // no Exec waits for it
			delete(hwnds, hwnd)
			return
		}
	}
	delete(hwnds, hwnd)
	wakeEventLoop() // an Exec may wait for this window
}

// requestQuit closes the windows, each asked first as by its close button: a
// window that refuses (unsaved changes) stays, and the application with it.
// Quit in the application menu and in the Dock come here.
func requestQuit() {
	var asked []*nativeWindow
	for id, w := range hwnds {
		if !waitsForDialog(id) { // its dialog is asked
			asked = append(asked, w)
		}
	}
	for _, w := range asked {
		if w.platform.closed {
			continue
		}
		if w.onCloseRequest == nil || w.onCloseRequest() {
			w.Close()
		}
	}
}

// requestSessionEnd tells the windows that the session ends; false: one of
// them still has something to lose
func requestSessionEnd() bool {
	for _, w := range openWindows() {
		if w.onSessionEnd != nil {
			w.onSessionEnd(false) // it saves now
		}
	}
	all := openWindows()
	for _, w := range all {
		if w.platform.holdReason != "" {
			w.Show()
			return false
		}
	}
	for _, w := range all {
		if w.onSessionEnd != nil {
			w.onSessionEnd(true)
		}
	}
	return true
}

func openWindows() []*nativeWindow {
	list := make([]*nativeWindow, 0, len(hwnds))
	for _, w := range hwnds {
		list = append(list, w)
	}
	return list
}

// showHidden shows the windows hidden with Hide
func showHidden() {
	for _, w := range openWindows() {
		if w.platform.hidden && !w.platform.closed {
			w.Show()
		}
	}
}

func go_on_window_deactivate(hwnd windowId) {
	if win, ok := inputWindow(hwnd); ok && win.onDeactivate != nil {
		win.onDeactivate()
	}
}

func go_on_window_activate(hwnd windowId) {
	if waitsForDialog(hwnd) {
		focusDialog(hwnd)
		return
	}
	if win, ok := hwnds[hwnd]; ok && win.onActivate != nil {
		win.onActivate()
	}
}

// go_on_key_down returns true if the window handled the key
func go_on_key_down(hwnd windowId, key Key) bool {
	if waitsForDialog(hwnd) {
		return true // the key is for nobody
	}
	if win, ok := hwnds[hwnd]; ok {
		return win.windowKeyDown(key)
	}
	return false
}

func go_on_key_up(hwnd windowId, key Key) {
	if win, ok := inputWindow(hwnd); ok {
		win.windowKeyUp(key)
	}
}

func go_on_modifier_change(hwnd windowId, shift, ctrl, alt, cmd, caps, num, fnKey bool) {
	if win, ok := inputWindow(hwnd); ok {
		win.windowKeyModifiersChanged(shift, ctrl, alt, cmd, caps, num, fnKey)
	}
}

func go_on_char(hwnd windowId, codepoint int) {
	if win, ok := inputWindow(hwnd); ok {
		win.windowChar(rune(codepoint))
	}
}

// convertMacMouseButtons is the button of an NSEvent's buttonNumber: 3 and
// 4 are the side buttons, back and forward, as browsers on a Mac take them;
// false for one after them
func convertMacMouseButtons(button int) (MouseButton, bool) {
	switch button {
	case 0:
		return MouseButtonLeft, true
	case 1:
		return MouseButtonRight, true
	case 2:
		return MouseButtonMiddle, true
	case 3:
		return MouseButtonBack, true
	case 4:
		return MouseButtonForward, true
	}
	return MouseButtonLeft, false
}

func go_on_window_move(hwnd windowId, x int, y int) {
	// x,Y: frame left and top-down Y from cocoa_darwin.go (matches Move()).
	if win, ok := hwnds[hwnd]; ok {
		win.windowMoved(x, y)
	}
}

func go_on_declare_draw_time(hwnd windowId, dt int) {
	if win, ok := hwnds[hwnd]; ok {
		win.windowDeclareDrawTime(dt)
	}
}

func go_on_mouse_down(hwnd windowId, button, x, y int) {
	if win, ok := inputWindow(hwnd); ok {
		if b, ok := convertMacMouseButtons(button); ok {
			win.windowMouseButtonDown(b, x, y)
		}
	}
}

func go_on_mouse_up(hwnd windowId, button, x, y int) {
	if win, ok := inputWindow(hwnd); ok {
		if b, ok := convertMacMouseButtons(button); ok {
			win.windowMouseButtonUp(b, x, y)
		}
	}
}

func go_on_files_dropped(hwnd windowId, files []string, x, y int) {
	if win, ok := inputWindow(hwnd); ok && win.onFilesDropped != nil {
		// Flip Y: see windowMouseMove.
		_, areaH := win.requestClientAreaSize()
		win.onFilesDropped(files, x, areaH-y)
	}
}

func go_on_mouse_move(hwnd windowId, x, y int) {
	if win, ok := inputWindow(hwnd); ok {
		win.windowMouseMove(x, y)
		// AppKit sets a cursor of its own by the edges of the window
		win.lastSetCursor = MouseCursorNotDefined
		win.macSetMouseCursor(win.currentCursor)
	}
}

// go_on_mouse_scroll: points of a touchpad (precise), or notches of a wheel
func go_on_mouse_scroll(hwnd windowId, dx, dy float64, precise bool) {
	win, ok := inputWindow(hwnd)
	if !ok {
		return
	}
	if precise && win.onScroll != nil {
		win.onScroll(dx, dy)
	} else if !precise && win.onWheelFine != nil {
		win.onWheelFine(dx, dy)
	}
}

func go_on_mouse_enter(hwnd windowId) {
	if win, ok := inputWindow(hwnd); ok {
		win.windowMouseEnter()
	}
}

func go_on_mouse_leave(hwnd windowId) {
	if win, ok := inputWindow(hwnd); ok {
		win.windowMouseLeave()
	}
}

func go_on_mouse_double_click(hwnd windowId, button, x, y int) {
	if win, ok := inputWindow(hwnd); ok {
		if b, ok := convertMacMouseButtons(button); ok && b <= MouseButtonRight {
			win.windowMouseButtonDblClick(b, x, y)
		} else if ok {
			win.windowMouseButtonDown(b, x, y) // each press of a side button is one
		}
	}
}

func go_on_timer(hwnd windowId) {
	if win, ok := hwnds[hwnd]; ok && win.onTimer != nil {
		win.onTimer()
	}
}

// Main display frame in points (see cocoa_darwin.go getScreenWidth/Height).
func GetScreenSize() (width, height int) {
	return getScreenWidth(), getScreenHeight()
}

var macToPCScanCode = map[int]Key{
	0x00: KeyA,
	0x01: KeyS,
	0x02: KeyD,
	0x03: KeyF,
	0x04: KeyH,
	0x05: KeyG,
	0x06: KeyZ,
	0x07: KeyX,
	0x08: KeyC,
	0x09: KeyV,
	0x0B: KeyB,
	0x0C: KeyQ,
	0x0D: KeyW,
	0x0E: KeyE,
	0x0F: KeyR,
	0x10: KeyY,
	0x11: KeyT,
	0x12: Key1,
	0x13: Key2,
	0x14: Key3,
	0x15: Key4,
	0x16: Key6,
	0x17: Key5,
	0x18: KeyEqual,
	0x19: Key9,
	0x1A: Key7,
	0x1B: KeyMinus,
	0x1C: Key8,
	0x1D: Key0,
	0x1E: KeyRightBracket,
	0x1F: KeyO,
	0x20: KeyU,
	0x21: KeyLeftBracket,
	0x22: KeyI,
	0x23: KeyP,
	0x25: KeyL,
	0x26: KeyJ,
	0x27: KeyApostrophe,
	0x28: KeyK,
	0x29: KeySemicolon,
	0x2A: KeyBackslash,
	0x2B: KeyComma,
	0x2C: KeySlash,
	0x2D: KeyN,
	0x2E: KeyM,
	0x2F: KeyDot,
	0x32: KeyGrave,
	0x41: KeyNumpadDot,
	0x43: KeyNumpadAsterisk,
	0x45: KeyNumpadPlus,
	//0x47: KeyNumpadClear,
	0x4B: KeyNumpadSlash,
	0x4C: KeyEnter,
	0x4E: KeyNumpadMinus,
	//0x51: KeyNumpadEquals,
	0x52: KeyNumpad0,
	0x53: KeyNumpad1,
	0x54: KeyNumpad2,
	0x55: KeyNumpad3,
	0x56: KeyNumpad4,
	0x57: KeyNumpad5,
	0x58: KeyNumpad6,
	0x59: KeyNumpad7,
	0x5B: KeyNumpad8,
	0x5C: KeyNumpad9,
	0x0A: KeyGrave, // by the left Shift of a European keyboard
	0x24: KeyEnter,
	0x30: KeyTab,
	0x31: KeySpace,
	0x33: KeyBackspace,
	0x35: KeyEsc,
	0x36: KeyCommand,
	0x37: KeyCommand,
	0x38: KeyShift,
	0x39: KeyCapsLock,
	0x3A: KeyAlt,
	0x3D: KeyAlt,
	0x3B: KeyCtrl,
	0x3C: KeyShift,
	0x3E: KeyCtrl,
	0x3F: KeyFunction,
	0x40: KeyF17,
	0x4F: KeyF18,
	0x50: KeyF19,
	0x5A: KeyF20,
	0x60: KeyF5,
	0x61: KeyF6,
	0x62: KeyF7,
	0x63: KeyF3,
	0x64: KeyF8,
	0x65: KeyF9,
	0x67: KeyF11,
	0x69: KeyF13,
	0x6A: KeyF16,
	0x6B: KeyF14,
	0x6D: KeyF10,
	0x6F: KeyF12,
	0x71: KeyF15,
	0x72: KeyInsert, // Help
	0x73: KeyHome,
	0x74: KeyPageUp,
	0x75: KeyDelete,
	0x76: KeyF4,
	0x77: KeyEnd,
	0x78: KeyF2,
	0x79: KeyPageDown,
	0x7A: KeyF1,
	0x7B: KeyArrowLeft,
	0x7C: KeyArrowRight,
	0x7D: KeyArrowDown,
	0x7E: KeyArrowUp,
}

func ConvertMacOSKeyToXgKey(macosKey int) Key {
	if key, ok := macToPCScanCode[macosKey]; ok {
		return key
	}
	return Key(0)
}

// layoutKey is the key at the place of key, where the layout has the
// character ch
func layoutKey(key Key, ch rune) Key {
	letter := key >= KeyA && key <= KeyZ
	switch {
	case ch >= 'a' && ch <= 'z':
		ch -= 'a' - 'A'
	case ch >= 'A' && ch <= 'Z':
	default:
		// a punctuation mark where others have a letter (Dvorak)
		if k, ok := markKeys[ch]; ok && letter {
			return k
		}
		return key
	}
	if _, mark := markPlaces[key]; letter || mark {
		return Key(ch)
	}
	return key
}

var markKeys = map[rune]Key{';': KeySemicolon, ':': KeySemicolon, '\'': KeyApostrophe, '"': KeyApostrophe,
	',': KeyComma, '<': KeyComma, '.': KeyDot, '>': KeyDot, '/': KeySlash, '?': KeySlash, '[': KeyLeftBracket, '{': KeyLeftBracket,
	']': KeyRightBracket, '}': KeyRightBracket, '-': KeyMinus, '_': KeyMinus, '=': KeyEqual, '+': KeyEqual}

var markPlaces = func() map[Key]bool {
	m := map[Key]bool{KeyBackslash: true, KeyGrave: true}
	for _, k := range markKeys {
		m[k] = true
	}
	return m
}()

func (c *nativeWindow) windowMouseMove(x, y int) {
	if c.onMouseMove != nil {
		// NSView coords: origin bottom-left; the library uses top-left Y.
		_, areaH := c.requestClientAreaSize()
		y = areaH - y
		c.onMouseMove(x, y)
	}
	c.Update()
}

func (c *nativeWindow) windowResized(width, height int) {
	// Client-area width/height from window.m (contentLayoutRect).
	c.windowWidth = width
	c.windowHeight = height
	if c.onResize != nil {
		c.onResize(width, height)
	}
}

func (c *nativeWindow) windowMouseEnter() {
	if c.onMouseEnter != nil {
		c.onMouseEnter()
	}
	c.macSetMouseCursor(c.currentCursor)
}

func (c *nativeWindow) windowMouseLeave() {
	if c.onMouseLeave != nil {
		c.onMouseLeave()
	}
	c.macSetMouseCursor(MouseCursorArrow)
}

// key modifiers
// The new state is stored before the key event, so the event (and the form's
// modifiers it records for the following mouse clicks) already includes it
func (c *nativeWindow) windowKeyModifiersChanged(shift bool, ctrl bool, alt bool, cmd bool, caps bool, num bool, _ bool) {
	// Key shift
	if c.platform.keyModifiers.Shift != shift {
		c.platform.keyModifiers.Shift = shift
		if shift {
			c.windowKeyDown(KeyShift)
		} else {
			c.windowKeyUp(KeyShift)
		}
	}

	// Key ctrl
	if c.platform.keyModifiers.Ctrl != ctrl {
		c.platform.keyModifiers.Ctrl = ctrl
		if ctrl {
			c.windowKeyDown(KeyCtrl)
		} else {
			c.windowKeyUp(KeyCtrl)
		}
	}

	// Key alt
	if c.platform.keyModifiers.Alt != alt {
		c.platform.keyModifiers.Alt = alt
		if alt {
			c.windowKeyDown(KeyAlt)
		} else {
			c.windowKeyUp(KeyAlt)
		}
	}

	// Key cmd
	if c.platform.keyModifiers.Cmd != cmd {
		c.platform.keyModifiers.Cmd = cmd
		if cmd {
			c.windowKeyDown(KeyCommand)
		} else {
			c.windowKeyUp(KeyCommand)
		}
	}

	if caps != c.platform.lastCapsLockState {
		if caps {
			c.windowKeyDown(KeyCapsLock)
		} else {
			c.windowKeyDown(KeyCapsLock)
		}
		c.platform.lastCapsLockState = caps
	}

	if num != c.platform.lastNumLockState {
		if num {
			c.windowKeyDown(KeyNumLock)
		} else {
			c.windowKeyDown(KeyNumLock)
		}
		c.platform.lastNumLockState = num
	}
}

func (c *nativeWindow) windowKeyDown(keyCode Key) bool {
	if c.onKeyDown != nil {
		return c.onKeyDown(keyCode, c.platform.keyModifiers)
	}
	return false
}

func (c *nativeWindow) windowKeyUp(keyCode Key) {
	if c.onKeyUp != nil {
		keyModifiers := c.platform.keyModifiers
		if keyCode == KeyShift {
			keyModifiers.Shift = false
		}
		if keyCode == KeyCtrl {
			keyModifiers.Ctrl = false
		}
		if keyCode == KeyAlt {
			keyModifiers.Alt = false
		}
		if keyCode == KeyCommand {
			keyModifiers.Cmd = false
		}
		c.onKeyUp(keyCode, keyModifiers)
	}
}

func (c *nativeWindow) windowDeclareDrawTime(dt int) {
	c.drawTimes[c.drawTimesIndex] = int64(dt)
	c.drawTimesIndex++
	if c.drawTimesIndex >= len(c.drawTimes) {
		c.drawTimesIndex = 0
	}
}

// fillRGBA fills img with col: the first row pixel by pixel, the other rows
// copied from it
func fillRGBA(img *image.RGBA, col color.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	row := img.Pix[:w*4]
	for i := 0; i < len(row); i += 4 {
		row[i], row[i+1], row[i+2], row[i+3] = col.R, col.G, col.B, col.A
	}
	for y := 1; y < h; y++ {
		copy(img.Pix[y*img.Stride:y*img.Stride+w*4], row)
	}
}

// windowPaint paints the frame. The buffer keeps the last frame: the form
// paints over it what changed, its background too.
func (c *nativeWindow) windowPaint(rgba *image.RGBA) {
	if c.onPaint != nil {
		c.onPaint(rgba)
	} else {
		fillRGBA(rgba, c.platform.bgColor)
	}
}

func (c *nativeWindow) windowChar(char rune) {
	if !unicode.IsPrint(char) {
		return
	}

	if c.onChar != nil {
		c.onChar(char)
	}
}

func (c *nativeWindow) windowMouseButtonDown(button MouseButton, x, y int) {
	if c.onMouseButtonDown != nil {
		// Flip Y: see windowMouseMove.
		_, areaH := c.requestClientAreaSize()
		y = areaH - y
		c.onMouseButtonDown(button, x, y)
	}
	c.macSetMouseCursor(c.currentCursor)
}

func (c *nativeWindow) windowMouseButtonUp(button MouseButton, x, y int) {
	if c.onMouseButtonUp != nil {
		// Flip Y: see windowMouseMove.
		_, areaH := c.requestClientAreaSize()
		y = areaH - y
		c.onMouseButtonUp(button, x, y)
	}
	c.macSetMouseCursor(c.currentCursor)
}

func (c *nativeWindow) windowMouseButtonDblClick(button MouseButton, x, y int) {
	if c.onMouseButtonDblClick != nil {
		// Flip Y: see windowMouseMove.
		_, areaH := c.requestClientAreaSize()
		y = areaH - y
		c.onMouseButtonDblClick(button, x, y)
	}
	c.macSetMouseCursor(c.currentCursor)
}

func (c *nativeWindow) windowMoved(x, y int) {
	c.windowPosX = x
	c.windowPosY = y
	if c.onMove != nil {
		c.onMove(x, y)
	}
}

// Frame position: X is Cocoa left edge; Y is top-down distance to window top (cocoa_darwin.go helpers).
func (c *nativeWindow) requestWindowPosition() (int, int) {
	return getWindowPositionX(c.hwnd), getWindowPositionY(c.hwnd)
}

// Client-area size via contentLayoutRect (same getters as getWindowWidth/Height in cocoa_darwin.go).
func (c *nativeWindow) requestWindowSize() (int, int) {
	return getWindowWidth(c.hwnd), getWindowHeight(c.hwnd)
}

// On Darwin, identical dimensions to requestWindowSize (thin bridge to ObjC symmetry).
func (c *nativeWindow) requestClientAreaSize() (int, int) {
	return getClientAreaWidth(c.hwnd), getClientAreaHeight(c.hwnd)
}
