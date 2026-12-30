package platform

import (
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	procGetSysColor                = user32.NewProc("GetSysColor")
	procShutdownBlockReasonCreate  = user32.NewProc("ShutdownBlockReasonCreate")
	procShutdownBlockReasonDestroy = user32.NewProc("ShutdownBlockReasonDestroy")
	procGetPointerType             = user32.NewProc("GetPointerType")
	procGetPointerInfo             = user32.NewProc("GetPointerInfo")
	procGetPointerPenInfo          = user32.NewProc("GetPointerPenInfo")
	procScreenToClient             = user32.NewProc("ScreenToClient")
	procImmGetCompositionStringW   = imm32.NewProc("ImmGetCompositionStringW")
	procImmNotifyIME               = imm32.NewProc("ImmNotifyIME")
)

const (
	c_WM_QUERYENDSESSION = 0x0011
	c_WM_ENDSESSION      = 0x0016
	c_WM_SYSCOLORCHANGE  = 0x0015
	c_WM_THEMECHANGED    = 0x031A

	c_WM_POINTERUPDATE         = 0x0245
	c_WM_POINTERDOWN           = 0x0246
	c_WM_POINTERUP             = 0x0247
	c_WM_POINTERLEAVE          = 0x024A
	c_WM_POINTERCAPTURECHANGED = 0x024C

	c_WM_IME_SETCONTEXT     = 0x0281
	c_WM_IME_ENDCOMPOSITION = 0x010E
	c_WM_IME_COMPOSITION    = 0x010F

	c_GCS_COMPSTR   = 0x0008
	c_GCS_CURSORPOS = 0x0080
	c_GCS_RESULTSTR = 0x0800
)

// --- The high contrast theme ---------------------------------------------------

func systemHighContrast() (HighContrast, bool) {
	const spiGetHighContrast, on = 0x0042, 1
	var hc struct {
		size, flags uint32
		scheme      uintptr
	}
	hc.size = uint32(unsafe.Sizeof(hc))
	if ok, _, _ := procSystemParametersInfoW.Call(spiGetHighContrast, uintptr(hc.size), uintptr(unsafe.Pointer(&hc)), 0); ok == 0 || hc.flags&on == 0 {
		return HighContrast{}, false
	}
	col := func(i uintptr) uint32 {
		v, _, _ := procGetSysColor.Call(i) // 0x00BBGGRR
		return uint32(v)&0xFF<<16 | uint32(v)&0xFF00 | uint32(v)>>16&0xFF
	}
	return HighContrast{
		Window: col(5), Text: col(8), Highlight: col(13), HighlightText: col(14),
		Button: col(15), ButtonText: col(18), Gray: col(17), Link: col(26),
	}, true
}

// --- The end of the session ------------------------------------------------------

// SetShutdownReason holds the end of the session: Windows shows the reason
// and asks the user whether to end the program all the same; "" lets it go
func (c *nativeWindow) SetShutdownReason(reason string) {
	c.platform.shutdownReason = reason
	if reason == "" {
		procShutdownBlockReasonDestroy.Call(uintptr(c.hwnd))
		return
	}
	if p, err := syscall.UTF16PtrFromString(reason); err == nil {
		procShutdownBlockReasonCreate.Call(uintptr(c.hwnd), uintptr(unsafe.Pointer(p)))
	}
}

// --- Fingers and pens --------------------------------------------------------------

type pointerInfo struct {
	kind, id, frame, flags uint32
	device, target         uintptr
	at                     point
	_                      [3]point
	_                      [4]uint32
	_                      uint64
	change                 uint32
	_                      uint32
}

type pointerPenInfo struct {
	pointerInfo
	flags, mask, pressure, rotation uint32
	tiltX, tiltY                    int32
}

// pointerMessage handles a message of a finger or a pen; false: the
// system makes mouse messages of it
func (c *nativeWindow) pointerMessage(msg uint32, wParam uintptr) bool {
	if c.onTouch == nil || procGetPointerType.Find() != nil {
		return false
	}
	const ptTouch, ptPen = 2, 3
	const inContact, canceled = 0x4, 0x8000
	id := wParam & 0xFFFF
	var kind uint32
	if ok, _, _ := procGetPointerType.Call(id, uintptr(unsafe.Pointer(&kind))); ok == 0 || kind != ptTouch && kind != ptPen {
		return false
	}
	ev := TouchEvent{ID: int(id), Pen: kind == ptPen}
	var info pointerPenInfo
	get := procGetPointerInfo
	if ev.Pen {
		get = procGetPointerPenInfo
	}
	if ok, _, _ := get.Call(id, uintptr(unsafe.Pointer(&info))); ok == 0 && msg != c_WM_POINTERCAPTURECHANGED {
		return false
	}
	at := info.at
	procScreenToClient.Call(uintptr(c.hwnd), uintptr(unsafe.Pointer(&at)))
	s := c.Scale()
	ev.X, ev.Y = float64(at.x)/s, float64(at.y)/s
	ev.Contact = info.pointerInfo.flags&inContact != 0
	if ev.Pen {
		ev.Barrel, ev.Eraser = info.flags&1 != 0, info.flags&6 != 0
		if info.mask&1 != 0 {
			ev.Pressure = float64(info.pressure) / 1024
		}
	}
	switch msg {
	case c_WM_POINTERDOWN:
		ev.Kind = TouchDown
	case c_WM_POINTERUPDATE:
		ev.Kind = TouchMove
	case c_WM_POINTERUP:
		ev.Kind = TouchUp
		if info.pointerInfo.flags&canceled != 0 {
			ev.Kind = TouchCancel
		}
	default:
		ev.Kind = TouchCancel
	}
	c.onTouch(ev)
	return true
}

// --- The input method ----------------------------------------------------------------

// composes: the window shows what is being composed itself
func (c *nativeWindow) composes() bool { return c.onCompose != nil && c.platform.textActive }

// compositionMessage handles WM_IME_COMPOSITION
func (c *nativeWindow) compositionMessage(lParam uintptr) bool {
	if !c.composes() || procImmGetContext.Find() != nil {
		return false
	}
	himc, _, _ := procImmGetContext.Call(uintptr(c.hwnd))
	if himc == 0 {
		return false
	}
	get := func(what uintptr) []uint16 {
		n, _, _ := procImmGetCompositionStringW.Call(himc, what, 0, 0)
		if int32(n) <= 1 {
			return nil
		}
		buf := make([]uint16, (n+1)/2)
		procImmGetCompositionStringW.Call(himc, what, uintptr(unsafe.Pointer(&buf[0])), n)
		return buf
	}
	var result, comp []uint16
	if lParam&c_GCS_RESULTSTR != 0 {
		result = get(c_GCS_RESULTSTR)
	}
	caret := 0
	if lParam&c_GCS_COMPSTR != 0 {
		comp = get(c_GCS_COMPSTR)
		v, _, _ := procImmGetCompositionStringW.Call(himc, c_GCS_CURSORPOS, 0, 0)
		caret = min(max(int(int32(v)), 0), len(comp))
	}
	procImmReleaseContext.Call(uintptr(c.hwnd), himc)
	if lParam&c_GCS_RESULTSTR != 0 {
		c.onCompose("", 0)
		for _, r := range utf16.Decode(result) {
			if c.onChar != nil && r >= 32 {
				c.onChar(r)
			}
		}
	}
	if lParam&c_GCS_COMPSTR != 0 || lParam&c_GCS_RESULTSTR == 0 {
		c.onCompose(string(utf16.Decode(comp)), len(string(utf16.Decode(comp[:caret]))))
	}
	return true
}

// FinishComposition takes what is being composed as it is
func (c *nativeWindow) FinishComposition() {
	if procImmNotifyIME.Find() != nil {
		return
	}
	himc, _, _ := procImmGetContext.Call(uintptr(c.hwnd))
	if himc == 0 {
		return
	}
	const niCompositionStr, cpsComplete = 0x15, 1
	procImmNotifyIME.Call(himc, niCompositionStr, cpsComplete, 0)
	procImmReleaseContext.Call(uintptr(c.hwnd), himc)
}
