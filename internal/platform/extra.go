package platform

// extraCallbacks are the callbacks of a window that came later: not every
// system has what calls them
type extraCallbacks struct {
	onWheelFine  func(dx, dy float64)
	onScroll     func(dx, dy float64)
	onMagnify    func(zoom float64)
	onTouch      func(TouchEvent)
	onCompose    func(text string, caret int)
	onSessionEnd func(final bool)
	access       AccessProvider
}

// OnMouseWheelFine is called instead of OnMouseWheel where the system
// tells parts of a notch (a touchpad, a precise wheel): notches, with
// their signs
func (c *extraCallbacks) OnMouseWheelFine(f func(dx, dy float64)) { c.onWheelFine = f }

// OnScroll is called instead of OnMouseWheel for a touchpad that tells how
// far to scroll (macOS): logical pixels, with their signs
func (c *extraCallbacks) OnScroll(f func(dx, dy float64)) { c.onScroll = f }

// OnMagnify is called for two fingers moved apart on a touchpad (macOS):
// what to multiply the scale by, about the pointer
func (c *extraCallbacks) OnMagnify(f func(zoom float64)) { c.onMagnify = f }

// OnTouch is called for the fingers on a touch screen and for a pen; they
// do not come as the mouse then
func (c *extraCallbacks) OnTouch(f func(TouchEvent)) { c.onTouch = f }

// OnCompose is called with the text being composed in the input method
// and the caret in it, in bytes; "": none. What is composed comes to OnChar.
// Where it is never called the system shows the composition itself.
func (c *extraCallbacks) OnCompose(f func(text string, caret int)) { c.onCompose = f }

// OnSessionEnd is called when the user logs off or the computer is being
// shut down: first asking (final is false), then when it is decided; the
// program ends soon after that
func (c *extraCallbacks) OnSessionEnd(f func(final bool)) { c.onSessionEnd = f }

// SetAccess sets what tells the screen readers about the window
func (c *extraCallbacks) SetAccess(p AccessProvider) { c.access = p }

// TouchKind is what a finger or a pen did
type TouchKind int

const (
	TouchDown TouchKind = iota
	TouchMove           // of a pen: above the screen too
	TouchUp
	TouchCancel // the system took it
)

// TouchEvent is of one finger, or of a pen
type TouchEvent struct {
	Kind     TouchKind
	ID       int     // of the finger
	X, Y     float64 // logical pixels of the client area
	Pen      bool
	Barrel   bool // the pen's button is held
	Eraser   bool // the pen's other end
	Contact  bool // it touches the screen
	Pressure float64
}

// HighContrast are the colours of the system's high contrast theme, 0xRRGGBB
type HighContrast struct {
	Window, Text, Highlight, HighlightText uint32
	Button, ButtonText, Gray, Link         uint32
}

// SystemHighContrast returns the colours of the high contrast theme, if it is on
func SystemHighContrast() (HighContrast, bool) {
	if IsHeadless() {
		if Headless.HighContrast != nil {
			return *Headless.HighContrast, true
		}
		return HighContrast{}, false
	}
	return systemHighContrast()
}

// SetHighContrast turns the high contrast theme on, or (nil) off
func (h *HeadlessSystem) SetHighContrast(hc *HighContrast) {
	h.HighContrast = hc
	themeChanged()
}
