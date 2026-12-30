package gl

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	opengl32 = systemDLL("opengl32.dll")

	procRegisterClassW    = user32.NewProc("RegisterClassW")
	procCreateWindowExW   = user32.NewProc("CreateWindowExW")
	procDestroyWindow     = user32.NewProc("DestroyWindow")
	procDefWindowProcW    = user32.NewProc("DefWindowProcW")
	procGetDC             = user32.NewProc("GetDC")
	procGetModuleHandleW  = kernel32.NewProc("GetModuleHandleW")
	procChoosePixelFormat = gdi32.NewProc("ChoosePixelFormat")
	procSetPixelFormat    = gdi32.NewProc("SetPixelFormat")
	procCreateContext     = opengl32.NewProc("wglCreateContext")
	procDeleteContext     = opengl32.NewProc("wglDeleteContext")
	procMakeCurrent       = opengl32.NewProc("wglMakeCurrent")
	procGetProcAddress    = opengl32.NewProc("wglGetProcAddress")
)

// systemDLL is a DLL of the system's folder: not in KnownDLLs, it would be
// looked for in the program's folder first, where anyone may put one
func systemDLL(name string) *syscall.LazyDLL {
	buf := make([]uint16, 512)
	n, _, _ := kernel32.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || int(n) >= len(buf) {
		return syscall.NewLazyDLL(name)
	}
	return syscall.NewLazyDLL(syscall.UTF16ToString(buf[:n]) + `\` + name)
}

// sysContext is a context over the DC of a window that is never shown
type sysContext struct{ dc, rc uintptr }

// hidden is that window. It is one for all the contexts, which draw into
// pictures of their own: a window can be destroyed by its thread only, and
// that of a context may be any.
var hidden struct {
	sync.Mutex
	dc uintptr
}

func hiddenDC() (uintptr, error) {
	hidden.Lock()
	defer hidden.Unlock()
	if hidden.dc != 0 {
		return hidden.dc, nil
	}
	inst, _, _ := procGetModuleHandleW.Call(0)
	name, _ := syscall.UTF16PtrFromString("vgouiGL")
	wc := wndClass{style: 0x20 /* CS_OWNDC */, wndProc: procDefWindowProcW.Addr(), instance: inst, className: name}
	procRegisterClassW.Call(uintptr(unsafe.Pointer(&wc))) // registered already: the same one
	wnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(name)), 0, 0x80000000 /* WS_POPUP */, 0, 0, 16, 16, 0, 0, inst, 0)
	runtime.KeepAlive(name)
	if wnd == 0 {
		return 0, ErrNotSupported
	}
	dc, _, _ := procGetDC.Call(wnd)
	const drawToWindow, supportOpenGL = 0x4, 0x20
	pf := pixelFormat{version: 1, flags: drawToWindow | supportOpenGL, colorBits: 32}
	pf.size = uint16(unsafe.Sizeof(pf))
	n, _, _ := procChoosePixelFormat.Call(dc, uintptr(unsafe.Pointer(&pf)))
	if n != 0 {
		n, _, _ = procSetPixelFormat.Call(dc, n, uintptr(unsafe.Pointer(&pf)))
	}
	if n == 0 {
		procDestroyWindow.Call(wnd)
		return 0, ErrNotSupported
	}
	hidden.dc = dc
	return dc, nil
}

type wndClass struct {
	style                              uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
}

type pixelFormat struct {
	size, version                                                  uint16
	flags                                                          uint32
	pixelType, colorBits, red, redShift, green, greenShift, blue   byte
	blueShift, alpha, alphaShift, accum, accRed, accGreen, accBlue byte
	accAlpha, depth, stencil, aux, layer, reserved                 byte
	layerMask, visibleMask, damageMask                             uint32
}

func (s *sysContext) open(procs *[fCount]uintptr) (err error) {
	if err := opengl32.Load(); err != nil {
		return fmt.Errorf("%w: %v", ErrNotSupported, err)
	}
	defer func() {
		if err == nil {
			return
		}
		procMakeCurrent.Call(0, 0)
		if s.rc != 0 {
			procDeleteContext.Call(s.rc)
		}
	}()
	if s.dc, err = hiddenDC(); err != nil {
		return err
	}
	// a context of the old kind first: only it tells how to make a new one
	old, _, _ := procCreateContext.Call(s.dc)
	if old == 0 {
		return ErrNotSupported
	}
	defer procDeleteContext.Call(old)
	if ok, _, _ := procMakeCurrent.Call(s.dc, old); ok == 0 {
		return ErrNotSupported
	}
	create := address("wglCreateContextAttribsARB")
	if create == 0 {
		return ErrNotSupported
	}
	attribs := [...]int32{
		0x2091, 3, // major
		0x2092, 3, // minor
		0x9126, 1, // core profile
		0,
	}
	s.rc, _, _ = syscall.SyscallN(create, s.dc, 0, uintptr(unsafe.Pointer(&attribs)))
	if s.rc == 0 {
		return ErrNotSupported
	}
	if err := s.current(); err != nil {
		return err
	}
	for k, name := range names {
		if procs[k] = address(name); procs[k] == 0 {
			return fmt.Errorf("%w: no %s", ErrNotSupported, name)
		}
	}
	return nil
}

// address of a function; those of OpenGL 1.1 are in the DLL itself
func address(name string) uintptr {
	s := append([]byte(name), 0)
	p, _, _ := procGetProcAddress.Call(uintptr(unsafe.Pointer(&s[0])))
	if p > 3 && p != ^uintptr(0) {
		return p
	}
	if proc := opengl32.NewProc(name); proc.Find() == nil {
		return proc.Addr()
	}
	return 0
}

func (s *sysContext) current() error {
	if ok, _, err := procMakeCurrent.Call(s.dc, s.rc); ok == 0 {
		return fmt.Errorf("gl: wglMakeCurrent: %v", err)
	}
	return nil
}

func (s *sysContext) release() { procMakeCurrent.Call(0, 0) }

func (s *sysContext) close() { procDeleteContext.Call(s.rc) }

//go:uintptrescapes
func call(proc uintptr, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(proc, args...)
	return r
}
