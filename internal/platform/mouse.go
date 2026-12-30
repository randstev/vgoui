package platform

type MouseCursor int

const (
	MouseCursorNotDefined MouseCursor = 0
	MouseCursorArrow      MouseCursor = 1
	MouseCursorPointer    MouseCursor = 2
	MouseCursorResizeHor  MouseCursor = 3
	MouseCursorResizeVer  MouseCursor = 4
	MouseCursorIBeam      MouseCursor = 5
	MouseCursorCross      MouseCursor = 6 // a thin cross: drawing, picking points
	MouseCursorMove       MouseCursor = 7 // arrows to four sides: moving, panning
)

type MouseButton int

const (
	MouseButtonLeft   MouseButton = 0
	MouseButtonMiddle MouseButton = 1
	MouseButtonRight  MouseButton = 2
	// The side buttons of a mouse, under the thumb, which go back and forward
	// in the history of a browser: X11 buttons 8 and 9, XBUTTON1 and XBUTTON2
	// of Windows, NSEvent buttonNumber 3 and 4 of a Mac, BTN_SIDE (BTN_BACK)
	// and BTN_EXTRA (BTN_FORWARD) of evdev under Wayland
	MouseButtonBack    MouseButton = 3
	MouseButtonForward MouseButton = 4
)

func (m MouseButton) String() string {
	switch m {
	case MouseButtonLeft:
		return "Left"
	case MouseButtonMiddle:
		return "Middle"
	case MouseButtonRight:
		return "Right"
	case MouseButtonBack:
		return "Back"
	case MouseButtonForward:
		return "Forward"
	}
	return "Unknown"
}
