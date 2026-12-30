package platform

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")

	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procGetWindowRect    = user32.NewProc("GetWindowRect")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procShowWindow       = user32.NewProc("ShowWindow")
	procUpdateWindow     = user32.NewProc("UpdateWindow")
	procDestroyWindow    = user32.NewProc("DestroyWindow")

	procSetCapture     = user32.NewProc("SetCapture")
	procReleaseCapture = user32.NewProc("ReleaseCapture")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")

	procBeginPaint        = user32.NewProc("BeginPaint")
	procEndPaint          = user32.NewProc("EndPaint")
	procTextOutW          = gdi32.NewProc("TextOutW")
	procSetDIBitsToDevice = gdi32.NewProc("SetDIBitsToDevice")

	procTrackMouseEvent = user32.NewProc("TrackMouseEvent")

	procInvalidateRect = user32.NewProc("InvalidateRect")

	procPostMessageW   = user32.NewProc("PostMessageW")
	procSetWindowTextW = user32.NewProc("SetWindowTextW")
	procSetWindowPos   = user32.NewProc("SetWindowPos")
	procFlashWindowEx  = user32.NewProc("FlashWindowEx")
	procMessageBeep    = user32.NewProc("MessageBeep")

	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")

	procLoadCursorW = user32.NewProc("LoadCursorW")
	procSetCursor   = user32.NewProc("SetCursor")

	procSetTimer  = user32.NewProc("SetTimer")
	procKillTimer = user32.NewProc("KillTimer")

	procSendMessageW = user32.NewProc("SendMessageW")
	procCreateIcon   = user32.NewProc("CreateIcon")

	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procGetDoubleClickTime = user32.NewProc("GetDoubleClickTime")

	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procIsZoomed           = user32.NewProc("IsZoomed")
	procIsIconic           = user32.NewProc("IsIconic")
	procGetWindowPlacement = user32.NewProc("GetWindowPlacement")

	procAdjustWindowRectEx       = user32.NewProc("AdjustWindowRectEx")
	procAdjustWindowRectExForDpi = user32.NewProc("AdjustWindowRectExForDpi") // Windows 10 1607+
	procGetKeyState              = user32.NewProc("GetKeyState")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")

	procEnableWindow        = user32.NewProc("EnableWindow")
	procGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")

	modDwmapi                 = systemDLL("dwmapi.dll") // not of the program's folder
	procDwmSetWindowAttribute = modDwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	c_WS_OVERLAPPEDWINDOW = 0x00CF0000
	c_WS_MAXIMIZE         = 0x01000000
	c_WS_VISIBLE          = 0x10000000
	c_CW_USEDEFAULT       = 0x80000000

	c_SW_HIDE          = 0
	c_SW_SHOW          = 5
	c_SW_SHOWNORMAL    = 1
	c_SW_SHOWMINIMIZED = 2
	c_SW_SHOWMAXIMIZED = 3
	c_SW_RESTORE       = 9
	c_SW_SHOWDEFAULT   = 10

	c_SM_CXSCREEN = 0
	c_SM_CYSCREEN = 1

	c_SWP_NOSIZE       = 0x0001
	c_SWP_NOMOVE       = 0x0002
	c_SWP_NOZORDER     = 0x0004
	c_SWP_NOACTIVATE   = 0x0010
	c_SWP_FRAMECHANGED = 0x0020

	c_WS_MINIMIZEBOX = 0x00020000
	c_WS_MAXIMIZEBOX = 0x00010000

	c_WM_SETICON      = 0x0080
	c_ICON_SMALL      = 0
	c_ICON_BIG        = 1
	c_IMAGE_ICON      = 1
	c_LR_DEFAULTCOLOR = 0x0000

	c_IDC_ARROW   = uintptr(32512)
	c_IDC_HAND    = uintptr(32649)
	c_IDC_SIZEWE  = uintptr(32644)
	c_IDC_SIZENS  = uintptr(32645)
	c_IDC_IBEAM   = uintptr(32513)
	c_IDC_CROSS   = uintptr(32515)
	c_IDC_SIZEALL = uintptr(32646)

	c_CS_DBLCLKS = 0x0008
	c_CS_OWNDC   = 0x0020

	c_WM_MOVE = 0x0003
	c_WM_SIZE = 0x0005

	c_SIZE_MINIMIZED = 1 // wParam of WM_SIZE

	c_WM_CLOSE      = 0x0010
	c_WM_SYSCOMMAND = 0x0112
	c_SC_MINIMIZE   = 0xF020 // wParam of WM_SYSCOMMAND
	c_WM_DESTROY    = 0x0002

	// c_WM_VGOUI_CLOSE asks the UI thread to destroy the window (see nativeWindow.Close)
	c_WM_VGOUI_CLOSE = c_WM_APP + 2

	c_WM_KEYDOWN = 0x0100
	c_WM_KEYUP   = 0x0101
	c_WM_CHAR    = 0x0102

	c_WM_SYSKEYDOWN = 0x0104
	c_WM_SYSKEYUP   = 0x0105
	c_WM_SYSCHAR    = 0x0106

	c_WM_LBUTTONDOWN = 0x0201
	c_WM_LBUTTONUP   = 0x0202
	c_WM_MOUSEMOVE   = 0x0200
	c_WM_RBUTTONDOWN = 0x0204
	c_WM_RBUTTONUP   = 0x0205
	c_WM_MBUTTONDOWN = 0x0207
	c_WM_MBUTTONUP   = 0x0208
	c_WM_MOUSEWHEEL  = 0x020A // Dec: 522
	c_WM_XBUTTONDOWN = 0x020B
	c_WM_XBUTTONUP   = 0x020C

	// dec 132 to hex is 0x84

	c_WM_LBUTTONDBLCLK = 0x0203
	c_WM_RBUTTONDBLCLK = 0x0206
	c_WM_MBUTTONDBLCLK = 0x0209

	c_WM_MOUSELEAVE = 0x02A3

	c_TME_LEAVE = 0x00000002

	c_WM_TIMER     = 0x0113
	timerID        = 1 // OnTimer, see SetTimer
	timerIDRepaint = 2 // a frame that didn't get to the window is painted again

	c_DWMWA_USE_IMMERSIVE_DARK_MODE_OLD = 19
	c_DWMWA_USE_IMMERSIVE_DARK_MODE     = 20
)

type t_WNDCLASSEXW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     syscall.Handle
	hIcon         syscall.Handle
	hCursor       syscall.Handle
	hbrBackground syscall.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       syscall.Handle
}

type t_PAINTSTRUCT struct {
	hdc         syscall.Handle
	fErase      int32
	rcPaint     struct{ left, top, right, bottom int32 }
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type t_MSG struct {
	hwnd    syscall.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

type t_BITMAPINFOHEADER struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type t_RGBQUAD struct {
	Blue     byte
	Green    byte
	Red      byte
	Reserved byte
}

type t_BITMAPINFO struct {
	Header t_BITMAPINFOHEADER
	Colors [3]t_RGBQUAD
}

type t_TRACKMOUSEEVENT struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   syscall.Handle
	dwHoverTime uint32
}

const (
	c_WM_PAINT = 0x000F
)

const (
	c_HORZRES   = 8
	c_VERTRES   = 10
	c_BITSPIXEL = 12
	c_PLANES    = 14

	c_OBJ_DC        = 1
	c_OBJ_MEMDC     = 10
	c_OBJ_ENHMETADC = 12
)

type rect struct {
	left, top, right, bottom int32
}

type point struct {
	x, y int32
}

// minMaxInfo mirrors MINMAXINFO, the lParam of WM_GETMINMAXINFO
type minMaxInfo struct {
	reserved     point
	maxSize      point
	maxPosition  point
	minTrackSize point
	maxTrackSize point
}

// c_WM_GETMINMAXINFO asks the window for its smallest and largest sizes
const c_WM_GETMINMAXINFO = 0x0024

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

func getNativeWindowByHandle(hwnd windowId) *nativeWindow {
	appWindowsMu.Lock()
	defer appWindowsMu.Unlock()
	if w, ok := app.windows[hwnd]; ok {
		return w
	}
	return nil
}

// clientSize is the size of the client area of the window in physical pixels
func clientSize(hwnd uintptr) (width, height int32) {
	var r rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r.right - r.left, r.bottom - r.top
}

// drawRGBAToHDC copies the top-left width x height pixels of img to hdc with
// SetDIBitsToDevice, in one call. The fallback of backBuffer.present when no
// DIB section can be made.
func drawRGBAToHDC(img *image.RGBA, hdc uintptr, width, height int32) bool {
	pix := make([]uint32, int(width)*int(height))
	copyRGBAToBGRA(pix, int(width), img, image.Rect(0, 0, int(width), int(height)))
	bi := t_BITMAPINFO{
		Header: t_BITMAPINFOHEADER{
			Size:     uint32(unsafe.Sizeof(t_BITMAPINFOHEADER{})),
			Width:    width,
			Height:   -height,
			Planes:   1,
			BitCount: 32,
		},
	}
	lines, _, _ := procSetDIBitsToDevice.Call(
		hdc,
		0, 0, // xDest, yDest
		uintptr(width), uintptr(height),
		0, 0, // xSrc, ySrc
		0, uintptr(height), // start scan line, number of scan lines
		uintptr(unsafe.Pointer(&pix[0])),
		uintptr(unsafe.Pointer(&bi)),
		c_DIB_RGB_COLORS,
	)
	return lines != 0
}

// Sanity caps on a single window's paintable area, not a shared buffer size:
// above any real screen setup (a window maximized over several 4K monitors
// is ~11500 pixels wide), so they never cut off a part of a window.
const maxCanvasWidth = 16384
const maxCanvasHeight = 16384

// ensureCanvasBuffer grows this window's own paint buffer to fit size bytes, if needed.
func (c *nativeWindow) ensureCanvasBuffer(size int) []byte {
	return growBuffer(&c.platform.canvasBuffer, size)
}

// repaintRetryMs is when a window whose frame didn't get to the screen is
// painted again
const repaintRetryMs = 100

// fillCanvasBuffer paints buf with this window's solid background color.
func fillCanvasBuffer(buf []byte, col color.RGBA) {
	for i := 0; i+3 < len(buf); i += 4 {
		buf[i+0] = col.R
		buf[i+1] = col.G
		buf[i+2] = col.B
		buf[i+3] = col.A
	}
}

// releaseCapture gives the mouse back once no button is held: wParam is of
// a button's release
// xButton is the side button of WM_XBUTTONDOWN and WM_XBUTTONUP: XBUTTON1
// (1) goes back, XBUTTON2 (2) forward
func xButton(wParam uintptr) MouseButton {
	if (wParam>>16)&0xFFFF == 2 {
		return MouseButtonForward
	}
	return MouseButtonBack
}

func releaseCapture(wParam uintptr) {
	const held = 0x01 | 0x02 | 0x10 | 0x20 | 0x40 // MK_LBUTTON, MK_RBUTTON, MK_MBUTTON, MK_XBUTTON1, MK_XBUTTON2
	if wParam&held == 0 {
		procReleaseCapture.Call()
	}
}

// wheelSteps counts the whole notches of a wheel: a precise wheel and a
// touchpad send parts of them
type wheelSteps int

func (w *wheelSteps) add(wParam uintptr) int {
	const notch = 120
	d := int(int16((wParam >> 16) & 0xFFFF))
	if (d > 0) != (*w > 0) {
		*w = 0 // turned back: the rest of the other way is dropped
	}
	*w += wheelSteps(d)
	n := int(*w) / notch
	*w -= wheelSteps(n * notch)
	return n
}

// paintFrame paints what changed into the window's buffer and copies it to
// hdc: the damage alone, or (all) the whole frame
func (c *nativeWindow) paintFrame(hdc uintptr, all bool) {
	t0 := time.Now()
	width, height := clientSize(uintptr(c.hwnd))
	width, height = min(width, maxCanvasWidth), min(height, maxCanvasHeight)
	if width <= 0 || height <= 0 || c.painting { // minimized
		return
	}
	// The buffer keeps the last frame: the form paints over it what
	// changed, its background too
	buf := c.ensureCanvasBuffer(int(width) * int(height) * 4)
	if c.onPaint == nil {
		fillCanvasBuffer(buf, c.platform.bgColor)
	}
	img := &image.RGBA{Pix: buf, Stride: int(width) * 4, Rect: image.Rect(0, 0, int(width), int(height))}
	damage := c.runPaint(img)
	if !c.platform.back.present(img, hdc, damage, all) {
		procSetTimer.Call(uintptr(c.hwnd), timerIDRepaint, repaintRetryMs, 0)
	}
	c.drawTimes[c.drawTimesIndex] = time.Since(t0).Microseconds()
	c.drawTimesIndex = (c.drawTimesIndex + 1) % len(c.drawTimes)
}

const c_WM_MOUSEHWHEEL = 0x020E

func wndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	//fmt.Println("Message:", native.MessageName(msg))

	/*ctrl, alt, shift := getModifierState()
	fmt.Println("Keys State:", "Ctrl:", ctrl, "Alt:", alt, "Shift:", shift)*/

	win := getNativeWindowByHandle(windowId(hwnd))

	switch msg {
	case c_WM_PAINT:
		var ps t_PAINTSTRUCT
		hdc, _, _ := procBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if win == nil || hdc == 0 {
			procEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			return 0
		}

		// The frame is made whole, whatever part is invalid; the update
		// region clips the copy to the screen
		win.paintFrame(hdc, true)
		procEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		return 0

	case c_WM_ERASEBKGND:
		// WM_PAINT paints every pixel. Erasing with the class brush first
		// shows a white rectangle until the paint comes, and over a slow
		// connection (RDP) that rectangle may be what stays on the screen.
		return 1

	case c_WM_DISPLAYCHANGE, c_WM_WTSSESSION_CHANGE:
		// A new display mode, a session connected again or unlocked: the
		// screen may not hold the window's content any more
		procInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0

	case c_WM_ACTIVATE:
		if wParam&0xFFFF == c_WA_INACTIVE {
			if win != nil && win.onDeactivate != nil {
				win.onDeactivate()
			}
		} else if win != nil && win.onActivate != nil {
			win.onActivate()
		}
		// No return: DefWindowProc sets the keyboard focus on activation

	case c_WM_DROPFILES:
		if win != nil {
			win.processDropFiles(wParam)
		} else {
			procDragFinish.Call(wParam)
		}
		return 0

	case c_WM_VGOUI_CREATE_POPUP:
		// Popups are created on their owner's thread (see createPopupWindow)
		return createPopupHwnd(hwnd)

	case c_WM_DESTROY:
		procKillTimer.Call(uintptr(hwnd), timerID)
		procKillTimer.Call(uintptr(hwnd), timerIDRepaint)
		unregisterSessionNotification(uintptr(hwnd))
		if win != nil {
			win.closeAccess()
			win.platform.back.release()
			win.destroyIcon()
		}
		appWindowsMu.Lock()
		delete(app.windows, windowId(hwnd))
		appWindowsMu.Unlock()
		// The message loop is shared by all the windows and keeps running;
		// only the loops and goroutines waiting for this window end (see Exec)
		if win != nil && !win.platform.closed {
			win.releaseModalOwner()
			win.platform.closed = true
			close(win.platform.done)
		}
		return 0

	case c_WM_KEYDOWN:
		scanCode := uint32(wParam)

		k := Key(scanCode)
		if scanCode == 0x5B || scanCode == 0x5C {
			k = KeyWin
		}

		if win != nil && win.onKeyDown != nil {
			win.onKeyDown(k, keyDownMods(wParam, lParam))
		}
		return 0

	case c_WM_KEYUP:
		scanCode := uint32(wParam)

		k := Key(scanCode)
		if scanCode == 0x5B || scanCode == 0x5C {
			k = KeyWin
		}

		if win != nil && win.onKeyUp != nil {
			win.onKeyUp(k, getModifierState())
		}
		return 0

	case c_WM_SYSKEYDOWN:
		scanCode := uint32(wParam)

		k := Key(scanCode)
		if scanCode == 0x5B || scanCode == 0x5C {
			k = KeyWin
		}

		if k == KeyF4 && getModifierState().Alt {
			break
		}

		/*fmt.Println("SYSKEY_DOWN", k.String())

		if k == KeyEnter {
			fmt.Println("Enter key pressed with Alt")
		}*/

		/*if k != KeyShift &&
			k != KeyCtrl &&
			k != KeyAlt &&
			k != KeyF10 {
			break
		}*/

		if win != nil && win.onKeyDown != nil {
			win.onKeyDown(k, getModifierState())
		}
		return 0

	case c_WM_SYSKEYUP:
		scanCode := uint32(wParam)

		k := Key(scanCode)
		if scanCode == 0x5B || scanCode == 0x5C {
			k = KeyWin
		}

		if win != nil && win.onKeyUp != nil {
			win.onKeyUp(k, getModifierState())
		}
		return 0

	case c_WM_SYSCHAR:
		// Alt+letter: the menu mnemonics and shortcuts were handled with
		// WM_SYSKEYDOWN; DefWindowProc would only beep for a letter the window
		// menu doesn't have. Alt+Space still opens the window menu.
		if wParam != ' ' {
			return 0
		}

	case c_WM_CHAR:
		// A character beyond the BMP (an emoji from the input method or the
		// emoji panel) comes as two messages, the halves of a surrogate pair
		r := rune(wParam)
		if win != nil {
			if utf16.IsSurrogate(r) {
				if r < 0xDC00 {
					win.platform.highSurrogate = r
					return 0
				}
				r = utf16.DecodeRune(win.platform.highSurrogate, r)
			}
			// A high half not followed by its low one is dropped
			win.platform.highSurrogate = 0
			if win.onChar != nil && r >= 32 && r != utf8.RuneError {
				win.onChar(r)
			}
		}
		return 0

	case c_WM_IME_STARTCOMPOSITION:
		// The composition starts at the caret; DefWindowProc shows its window
		if win != nil {
			win.applyTextInputRect()
			if win.composes() {
				return 0
			}
		}

	case c_WM_IME_SETCONTEXT:
		if win != nil && win.onCompose != nil {
			lParam &^= 0x80000000 // not the system's window of the composition
		}

	case c_WM_IME_COMPOSITION:
		if win != nil && win.compositionMessage(lParam) {
			return 0
		}

	case c_WM_IME_ENDCOMPOSITION:
		if win != nil && win.composes() {
			win.onCompose("", 0)
			return 0
		}

	case c_WM_POINTERDOWN, c_WM_POINTERUPDATE, c_WM_POINTERUP, c_WM_POINTERCAPTURECHANGED:
		if win != nil && win.pointerMessage(msg, wParam) {
			return 0
		}

	case c_WM_GETOBJECT:
		if win != nil {
			if ret, ok := win.getObject(wParam, lParam); ok {
				return ret
			}
		}

	case c_WM_QUERYENDSESSION:
		if win != nil {
			if win.onSessionEnd != nil {
				win.onSessionEnd(false)
			}
			if win.platform.shutdownReason != "" {
				return 0
			}
		}
		return 1

	case c_WM_ENDSESSION:
		if win != nil && wParam != 0 && win.onSessionEnd != nil {
			win.onSessionEnd(true)
		}
		return 0

	case c_WM_MOUSEMOVE:
		if win != nil && win.onMouseMove != nil {
			x, y := win.mousePos(lParam)
			win.onMouseMove(x, y)
		}

		if win == nil {
			return 0
		}
		if !win.mouseInside {
			win.mouseInside = true
			win.lastSetCursor = MouseCursorNotDefined
			if win.onMouseEnter != nil {
				win.onMouseEnter()
			}

			tme := t_TRACKMOUSEEVENT{
				cbSize:    uint32(unsafe.Sizeof(t_TRACKMOUSEEVENT{})),
				dwFlags:   c_TME_LEAVE,
				hwndTrack: hwnd,
			}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		}

		win.changeMouseCursor(win.currentCursor)
		return 0

	case c_WM_LBUTTONDOWN:
		procSetCapture.Call(uintptr(hwnd))
		if win != nil && win.onMouseButtonDown != nil {
			x, y := win.mousePos(lParam)
			win.onMouseButtonDown(MouseButtonLeft, int(x), int(y))
			doubleClickDetected := false
			if win.lastMouseButton == MouseButtonLeft {
				if time.Since(win.lastMouseDownTime) < win.dblClickTime &&
					win.nearLastDown(int(x), int(y)) {
					if win.onMouseButtonDblClick != nil {
						win.onMouseButtonDblClick(MouseButtonLeft, int(x), int(y))
					}
					doubleClickDetected = true
				}
			}
			win.lastMouseDownX = int(x)
			win.lastMouseDownY = int(y)
			win.lastMouseButton = MouseButtonLeft
			if doubleClickDetected {
				win.lastMouseDownTime = time.Now().Add(-win.dblClickTime * 2)
			} else {
				win.lastMouseDownTime = time.Now()
			}
		}
		return 0

	case c_WM_LBUTTONUP:
		releaseCapture(wParam)
		if win != nil && win.onMouseButtonUp != nil {
			x, y := win.mousePos(lParam)
			win.onMouseButtonUp(MouseButtonLeft, int(x), int(y))
		}
		return 0

	case c_WM_RBUTTONDOWN:
		procSetCapture.Call(uintptr(hwnd))
		if win != nil && win.onMouseButtonDown != nil {
			x, y := win.mousePos(lParam)
			win.onMouseButtonDown(MouseButtonRight, int(x), int(y))
			doubleClickDetected := false
			if win.lastMouseButton == MouseButtonRight {
				if time.Since(win.lastMouseDownTime) < win.dblClickTime &&
					win.nearLastDown(int(x), int(y)) {
					if win.onMouseButtonDblClick != nil {
						win.onMouseButtonDblClick(MouseButtonRight, int(x), int(y))
					}
					doubleClickDetected = true
				}
			}
			win.lastMouseDownX = int(x)
			win.lastMouseDownY = int(y)
			win.lastMouseButton = MouseButtonRight
			if doubleClickDetected {
				win.lastMouseDownTime = time.Now().Add(-win.dblClickTime * 2)
			} else {
				win.lastMouseDownTime = time.Now()
			}
		}
		return 0

	case c_WM_RBUTTONUP:
		releaseCapture(wParam)
		if win != nil && win.onMouseButtonUp != nil {
			x, y := win.mousePos(lParam)
			win.onMouseButtonUp(MouseButtonRight, int(x), int(y))
		}
		return 0

	case c_WM_MBUTTONDOWN:
		procSetCapture.Call(uintptr(hwnd))
		if win != nil && win.onMouseButtonDown != nil {
			x, y := win.mousePos(lParam)

			win.onMouseButtonDown(MouseButtonMiddle, int(x), int(y))
			doubleClickDetected := false
			if win.lastMouseButton == MouseButtonMiddle {
				if time.Since(win.lastMouseDownTime) < win.dblClickTime &&
					win.nearLastDown(int(x), int(y)) {
					if win.onMouseButtonDblClick != nil {
						win.onMouseButtonDblClick(MouseButtonMiddle, int(x), int(y))
					}
					doubleClickDetected = true
				}
			}
			win.lastMouseDownX = int(x)
			win.lastMouseDownY = int(y)
			win.lastMouseButton = MouseButtonMiddle
			if doubleClickDetected {
				win.lastMouseDownTime = time.Now().Add(-win.dblClickTime * 2)
			} else {
				win.lastMouseDownTime = time.Now()
			}
		}
		return 0

	case c_WM_MBUTTONUP:
		releaseCapture(wParam)
		if win != nil && win.onMouseButtonUp != nil {
			x, y := win.mousePos(lParam)
			win.onMouseButtonUp(MouseButtonMiddle, int(x), int(y))
		}
		return 0

	// The side buttons: XBUTTON1 (back) or XBUTTON2 (forward) in the high
	// word of wParam. A window that handles them returns TRUE.
	case c_WM_XBUTTONDOWN:
		procSetCapture.Call(uintptr(hwnd))
		if win != nil && win.onMouseButtonDown != nil {
			x, y := win.mousePos(lParam)
			win.onMouseButtonDown(xButton(wParam), int(x), int(y))
		}
		return 1

	case c_WM_XBUTTONUP:
		releaseCapture(wParam)
		if win != nil && win.onMouseButtonUp != nil {
			x, y := win.mousePos(lParam)
			win.onMouseButtonUp(xButton(wParam), int(x), int(y))
		}
		return 1

	case c_WM_MOUSEWHEEL:
		if win != nil && win.onWheelFine != nil {
			win.onWheelFine(0, float64(int16((wParam>>16)&0xFFFF))/120)
			return 0
		}
		if win != nil && win.onMouseWheel != nil {
			if n := win.platform.wheelY.add(wParam); n != 0 {
				win.onMouseWheel(0, n)
			}
		}
		return 0

	case c_WM_MOUSEHWHEEL:
		if win != nil && win.onWheelFine != nil {
			win.onWheelFine(-float64(int16((wParam>>16)&0xFFFF))/120, 0)
			return 0
		}
		// The horizontal wheel counts to the right; the library's is positive
		// to the left, as X11's
		if win != nil && win.onMouseWheel != nil {
			if n := win.platform.wheelX.add(wParam); n != 0 {
				win.onMouseWheel(-n, 0)
			}
		}
		return 0

	/*case c_WM_LBUTTONDBLCLK:
		if win != nil && win.onMouseButtonDblClick != nil {
			x := int16(lParam & 0xFFFF)
			y := int16((lParam >> 16) & 0xFFFF)
			win.onMouseButtonDblClick(MouseButtonLeft, int(x), int(y))
		}
		return 0

	case c_WM_RBUTTONDBLCLK:
		if win != nil && win.onMouseButtonDblClick != nil {
			x := int16(lParam & 0xFFFF)
			y := int16((lParam >> 16) & 0xFFFF)
			win.onMouseButtonDblClick(MouseButtonRight, int(x), int(y))
		}
		return 0

	case c_WM_MBUTTONDBLCLK:
		if win != nil && win.onMouseButtonDblClick != nil {
			x := int16(lParam & 0xFFFF)
			y := int16((lParam >> 16) & 0xFFFF)
			win.onMouseButtonDblClick(MouseButtonMiddle, int(x), int(y))
		}
		return 0*/

	case c_WM_MOUSELEAVE:
		if win != nil {
			win.mouseInside = false
			if win.onMouseLeave != nil {
				win.onMouseLeave()
			}
		}
		return 0

	case c_WM_SIZE:
		// A minimized window reports a client area of 0x0: it keeps its
		// size, as on the other platforms, where it isn't resized
		if win != nil && wParam != c_SIZE_MINIMIZED {
			// The client area in logical pixels
			width := win.toLogicalSize(int(uint16(lParam & 0xFFFF)))
			height := win.toLogicalSize(int(uint16((lParam >> 16) & 0xFFFF)))
			win.windowWidth = width
			win.windowHeight = height
			if win.onResize != nil {
				win.onResize(width, height)
			}
		}
		procInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0

	case c_WM_MOVE:
		// A minimized window is moved to -32000, -32000: it keeps its place
		if iconic, _, _ := procIsIconic.Call(uintptr(hwnd)); win != nil && iconic == 0 {
			x := win.toLogicalScreen(int(int16(lParam & 0xFFFF)))
			y := win.toLogicalScreen(int(int16((lParam >> 16) & 0xFFFF)))
			win.windowPosX = x
			win.windowPosY = y
			if win.onMove != nil {
				win.onMove(x, y)
			}
		}
		return 0

	case c_WM_GETMINMAXINFO:
		if win != nil && lParam != 0 {
			if w, h, ok := win.minTrackSize(); ok {
				mmi := (*minMaxInfo)(unsafe.Pointer(lParam))
				mmi.minTrackSize = point{w, h}
				return 0
			}
		}

	case c_WM_SETCURSOR:
		// over a window that is disabled by its dialog
		if lParam&0xFFFF == 0xFFFE && lParam>>16&0xFFFF == c_WM_LBUTTONDOWN {
			flashDialog(hwnd)
			return 1
		}

	case c_WM_DPICHANGED:
		if win != nil {
			win.dpiChanged(wParam, lParam)
		}
		return 0

	case c_WM_VGOUI_CLOSE:
		if win != nil {
			win.destroy()
		} else {
			procDestroyWindow.Call(uintptr(hwnd))
		}
		return 0

	case c_WM_SYSCOMMAND:
		// The button of the frame, the window menu or the taskbar. The low
		// four bits are the system's own.
		if wParam&0xFFF0 == c_SC_MINIMIZE && win != nil && win.onMinimizeRequest != nil && !win.onMinimizeRequest() {
			return 0
		}

	case c_WM_CLOSE:
		if win != nil && win.onCloseRequest != nil {
			allow := win.onCloseRequest()
			if !allow {
				return 0
			}
		}
		if win != nil {
			win.releaseModalOwner()
		}
		procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return 0

	case c_WM_TIMER:
		procKillTimer.Call(uintptr(hwnd), wParam) // each is for once
		switch {
		case wParam == timerIDRepaint:
			procInvalidateRect.Call(uintptr(hwnd), 0, 0)
		case wParam == timerID && win != nil && win.onTimer != nil:
			win.onTimer()
		}
		return 0

	}

	ret, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

// mousePos returns the mouse position of the message in logical pixels
func (c *nativeWindow) mousePos(lParam uintptr) (int, int) {
	x := int(int16(lParam & 0xFFFF))
	y := int(int16((lParam >> 16) & 0xFFFF))
	return c.toLogical(x), c.toLogical(y)
}

func (c *nativeWindow) changeMouseCursor(cursor MouseCursor) bool {
	if c.lastSetCursor == cursor && c.lastSetCursor != MouseCursorNotDefined {
		return true
	}

	hCursor := loadMouseCursor(cursor)
	if hCursor == 0 {
		return false
	}

	c.lastSetCursor = cursor
	//fmt.Println("Setting cursor to:", cursor)

	ret, _, _ := procSetCursor.Call(hCursor)
	return ret != 0
}

// loadMouseCursor returns the system cursor for the cursor kind, 0 if none.
func loadMouseCursor(cursor MouseCursor) uintptr {
	var cursorID uintptr
	switch cursor {
	case MouseCursorArrow:
		cursorID = c_IDC_ARROW
	case MouseCursorPointer:
		cursorID = c_IDC_HAND
	case MouseCursorResizeHor:
		cursorID = c_IDC_SIZEWE
	case MouseCursorResizeVer:
		cursorID = c_IDC_SIZENS
	case MouseCursorIBeam:
		cursorID = c_IDC_IBEAM
	case MouseCursorCross:
		cursorID = c_IDC_CROSS
	case MouseCursorMove:
		cursorID = c_IDC_SIZEALL
	default:
		return 0
	}
	hCursor, _, _ := procLoadCursorW.Call(0, cursorID)
	return hCursor
}

func createHICONFromRGBA(img *image.RGBA) syscall.Handle {
	width := img.Bounds().Dx()
	height := img.Bounds().Dy()
	if width <= 0 || height <= 0 {
		return 0
	}

	pixels := make([]byte, 0, width*height*4)

	for y := 0; y < height; y++ {
		rowStart := y * img.Stride
		for x := 0; x < width; x++ {
			i := rowStart + x*4
			r := img.Pix[i]
			g := img.Pix[i+1]
			b := img.Pix[i+2]
			a := img.Pix[i+3]

			pixels = append(pixels, b, g, r, a)
		}
	}

	/*for y := height - 1; y >= 0; y-- {
		rowStart := y * img.Stride
		for x := 0; x < width; x++ {
			i := rowStart + x*4
			r := img.Pix[i]
			g := img.Pix[i+1]
			b := img.Pix[i+2]
			a := img.Pix[i+3]

			// Windows expects BGRA
			pixels = append(pixels, b, g, r, a)
		}
	}*/

	hIcon, _, _ := procCreateIcon.Call(
		0, // hInstance (0 = current)
		uintptr(width),
		uintptr(height),
		1,  // Planes
		32, // BitsPerPixel
		0,  // XOR mask (set to 0 — not used)
		uintptr(unsafe.Pointer(&pixels[0])),
	)

	return syscall.Handle(hIcon)
}

func getScreenSize() (width, height int) {
	w, _, _ := procGetSystemMetrics.Call(c_SM_CXSCREEN)
	h, _, _ := procGetSystemMetrics.Call(c_SM_CYSCREEN)
	return int(w), int(h)
}

func setDarkMode(hwnd uintptr, enable bool) {
	var useDark uint32
	if enable {
		useDark = 1
	}

	// First with attribute 20
	ret, _, _ := procDwmSetWindowAttribute.Call(
		hwnd,
		uintptr(c_DWMWA_USE_IMMERSIVE_DARK_MODE),
		uintptr(unsafe.Pointer(&useDark)),
		unsafe.Sizeof(useDark),
	)

	// If that failed, with 19 (older Windows 10)
	if ret != 0 {
		procDwmSetWindowAttribute.Call(
			hwnd,
			uintptr(c_DWMWA_USE_IMMERSIVE_DARK_MODE_OLD),
			uintptr(unsafe.Pointer(&useDark)),
			unsafe.Sizeof(useDark),
		)
	}
}

const (
	VK_SHIFT   = 0x10
	VK_CONTROL = 0x11
	VK_MENU    = 0x12 // the Alt key
)

// currentModifierState is the state of the keys right now (GetAsyncKeyState),
// not as of the last message like getModifierState
func currentModifierState() KeyModifiers {
	isPressed := func(vk int) bool {
		ret, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
		return (uint16(ret) & 0x8000) != 0
	}
	return KeyModifiers{
		Ctrl:  isPressed(VK_CONTROL),
		Alt:   isPressed(VK_MENU),
		Shift: isPressed(VK_SHIFT),
	}
}

var (
	procToUnicodeEx       = user32.NewProc("ToUnicodeEx")
	procGetKeyboardLayout = user32.NewProc("GetKeyboardLayout")
)

// keyDownMods are the modifiers of a key pressed. AltGr is the right Alt
// with a left Ctrl the system adds: a key that types a character with it
// (ą, ż, }, @) has neither Ctrl nor Alt, or Ctrl+A would select all before
// the letter comes.
func keyDownMods(vk, lParam uintptr) KeyModifiers {
	m := getModifierState()
	if !m.Ctrl || !m.Alt {
		return m
	}
	const vkLControl, vkRControl, vkRMenu = 0xA2, 0xA3, 0xA5
	isPressed := func(vk int) bool {
		ret, _, _ := procGetKeyState.Call(uintptr(vk))
		return uint16(ret)&0x8000 != 0
	}
	if !isPressed(vkRMenu) || !isPressed(vkLControl) || isPressed(vkRControl) {
		return m
	}
	var state [256]byte
	for _, k := range []int{VK_CONTROL, VK_MENU, vkLControl, vkRMenu} {
		state[k] = 0x80
	}
	if m.Shift {
		state[VK_SHIFT] = 0x80
	}
	if ret, _, _ := procGetKeyState.Call(0x14); ret&1 != 0 { // Caps Lock
		state[0x14] = 1
	}
	var buf [8]uint16
	layout, _, _ := procGetKeyboardLayout.Call(0)
	const keepState = 4 // the dead keys typed so far stay (Windows 10 1607)
	n, _, _ := procToUnicodeEx.Call(vk, (lParam>>16)&0xFF, uintptr(unsafe.Pointer(&state[0])),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), keepState, layout)
	if int32(n) != 0 { // a character, or a dead key (-1)
		m.Ctrl, m.Alt = false, false
	}
	return m
}

func getModifierState() KeyModifiers {
	// Highest bit (0x8000) indicates the key is pressed
	isPressed := func(vk int) bool {
		ret, _, _ := procGetKeyState.Call(uintptr(vk))
		return (uint16(ret) & 0x8000) != 0
	}

	ctrl := isPressed(VK_CONTROL)
	alt := isPressed(VK_MENU)
	shift := isPressed(VK_SHIFT)

	return KeyModifiers{
		Ctrl:  ctrl,
		Alt:   alt,
		Shift: shift,
	}
}

// nearLastDown tells whether a press at (x, y) is near enough to the last
// for a double click: in the rectangle the system's settings tell
func (c *nativeWindow) nearLastDown(x, y int) bool {
	const smCXDoubleClk, smCYDoubleClk = 36, 37
	w, _, _ := procGetSystemMetrics.Call(smCXDoubleClk)
	h, _, _ := procGetSystemMetrics.Call(smCYDoubleClk)
	dx, dy := x-c.lastMouseDownX, y-c.lastMouseDownY
	inside := func(d int, size uintptr) bool {
		half := max(c.toLogical(int(size)/2), 1)
		return -half <= d && d <= half
	}
	return inside(dx, w) && inside(dy, h)
}
