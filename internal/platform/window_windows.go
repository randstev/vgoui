package platform

import (
	"image"
	"sync"
	"syscall"
	"unsafe"
)

// The window's less usual states: full screen, transparency, the progress
// on the taskbar button.

var (
	procSetWindowPlacement         = user32.NewProc("SetWindowPlacement")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")

	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

// SetFullscreen covers the monitor the window is on, without the frame; the
// place and the style come back with false
func (c *nativeWindow) SetFullscreen(on bool) {
	p := &c.platform
	if on == p.fullscreen {
		return
	}
	hwnd := uintptr(c.hwnd)
	const frame = c_SWP_NOZORDER | c_SWP_FRAMECHANGED
	if on {
		p.fullPlace.length = uint32(unsafe.Sizeof(p.fullPlace))
		procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&p.fullPlace)))
		p.fullStyle, _, _ = procGetWindowLongPtrW.Call(hwnd, gwlStyleIndex())
		mi := t_MONITORINFO{cbSize: uint32(unsafe.Sizeof(t_MONITORINFO{}))}
		var r rect
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), c_MONITOR_DEFAULTTONEAREST)
		if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
			return
		}
		p.fullscreen = true
		m := mi.rcMonitor
		procSetWindowLongPtrW.Call(hwnd, gwlStyleIndex(), p.fullStyle&^c_WS_OVERLAPPEDWINDOW)
		procSetWindowPos.Call(hwnd, 0, uintptr(m.left), uintptr(m.top), uintptr(m.right-m.left), uintptr(m.bottom-m.top), frame)
		return
	}
	p.fullscreen = false
	procSetWindowLongPtrW.Call(hwnd, gwlStyleIndex(), p.fullStyle)
	procSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&p.fullPlace)))
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, frame|c_SWP_NOMOVE|c_SWP_NOSIZE)
}

func (c *nativeWindow) IsFullscreen() bool { return c.platform.fullscreen }

// SetOpacity makes the whole window see-through
func (c *nativeWindow) SetOpacity(opacity float64) {
	const layered, lwaAlpha = 0x00080000, 2
	hwnd := uintptr(c.hwnd)
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlIndexToUintptr(-20)) // GWL_EXSTYLE
	if opacity >= 1 {
		procSetWindowLongPtrW.Call(hwnd, gwlIndexToUintptr(-20), ex&^layered)
		c.Update()
		return
	}
	procSetWindowLongPtrW.Call(hwnd, gwlIndexToUintptr(-20), ex|layered)
	procSetLayeredWindowAttributes.Call(hwnd, 0, uintptr(max(0, opacity)*255), lwaAlpha)
}

// comObject is a COM object: a pointer to the table of its methods
type comObject struct{ vtbl *[64]uintptr }

// call: what args point to is kept until it returns
//
//go:uintptrescapes
func (o *comObject) call(method int, args ...uintptr) uintptr {
	hr, _, _ := syscall.SyscallN(o.vtbl[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return hr
}

// taskbarList is the ITaskbarList3 of the process, nil where there is none
var taskbarList = sync.OnceValue(func() *comObject {
	// CLSID_TaskbarList, IID_ITaskbarList3
	clsid := [16]byte{0x44, 0xF3, 0xFD, 0x56, 0x6D, 0xFD, 0xD0, 0x11, 0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90}
	iid := [16]byte{0x91, 0xFB, 0x1A, 0xEA, 0x28, 0x9E, 0x86, 0x4B, 0x90, 0xE9, 0x9E, 0x9F, 0x8A, 0x5E, 0xEF, 0xAF}
	procCoInitializeEx.Call(0, 2) // apartment-threaded, as the UI thread is
	var obj *comObject
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&obj)))
	if int32(hr) < 0 || obj == nil || int32(obj.call(3)) < 0 { // HrInit
		return nil
	}
	return obj
})

// SetBadge puts the picture of the text over the taskbar button: an
// overlay icon
func (c *nativeWindow) SetBadge(text string, icon *image.RGBA) {
	obj := taskbarList()
	if obj == nil {
		return
	}
	const setOverlayIcon = 18
	var h uintptr
	if text != "" && icon != nil {
		h = uintptr(createHICONFromRGBA(icon))
	}
	desc, _ := syscall.UTF16PtrFromString(text)
	obj.call(setOverlayIcon, uintptr(c.hwnd), h, uintptr(unsafe.Pointer(desc)))
	if c.platform.badge != 0 {
		procDestroyIcon.Call(c.platform.badge)
	}
	c.platform.badge = h
}

// SetProgress shows the progress of a task on the taskbar button; a
// negative one: none
func (c *nativeWindow) SetProgress(frac float64) {
	if frac < 0 && !c.platform.progressSet {
		return
	}
	obj := taskbarList()
	if obj == nil {
		return
	}
	const setValue, setState = 9, 10
	if frac < 0 {
		c.platform.progressSet = false
		obj.call(setState, uintptr(c.hwnd), 0)
		return
	}
	c.platform.progressSet = true
	// SetProgressValue takes 64-bit numbers: two words each on 32-bit Windows
	v := uintptr(min(frac, 1) * 1000)
	if unsafe.Sizeof(v) == 8 {
		obj.call(setValue, uintptr(c.hwnd), v, 1000)
	} else {
		obj.call(setValue, uintptr(c.hwnd), v, 0, 1000, 0)
	}
}
