package gl

import (
	"fmt"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

// sysContext is a context of EGL without a window: X11 is not needed for it
type sysContext struct {
	display, context uintptr
	surface          uintptr // of 16x16, 0 where the driver does without

	bindAPI, makeCurrent uintptr // functions of EGL
	lib                  *eglLib
}

const (
	eglNone            = 0x3038
	eglSurfaceType     = 0x3033
	eglRenderableType  = 0x3040
	eglOpenGLBit       = 8
	eglPbufferBit      = 1
	eglHeight          = 0x3056
	eglWidth           = 0x3057
	eglOpenGLAPI       = 0x30A2
	eglContextMajor    = 0x3098
	eglContextMinor    = 0x30FB
	eglContextProfile  = 0x30FD
	eglContextCore     = 1
	eglSurfacelessMesa = 0x31DD // EGL_PLATFORM_SURFACELESS_MESA
)

// eglLib is libEGL and the libraries with the functions of OpenGL itself
type eglLib struct {
	egl     uintptr
	gl      []uintptr
	getProc uintptr // eglGetProcAddress
}

func loadEGL() (*eglLib, error) {
	h, err := purego.Dlopen("libEGL.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	l := &eglLib{egl: h}
	l.getProc = l.sym("eglGetProcAddress")
	for _, name := range []string{"eglGetDisplay", "eglInitialize", "eglBindAPI", "eglChooseConfig",
		"eglCreateContext", "eglDestroyContext", "eglCreatePbufferSurface", "eglDestroySurface",
		"eglMakeCurrent", "eglGetProcAddress"} {
		if l.sym(name) == 0 {
			return nil, fmt.Errorf("no %s in libEGL", name)
		}
	}
	for _, name := range []string{"libOpenGL.so.0", "libGL.so.1"} {
		if h, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			l.gl = append(l.gl, h)
		}
	}
	return l, nil
}

// sym is a function of EGL, 0 if there is none
func (l *eglLib) sym(name string) uintptr {
	p, _ := purego.Dlsym(l.egl, name)
	return p
}

// address is a function of OpenGL, 0 if there is none
func (l *eglLib) address(name string) uintptr {
	s := append([]byte(name), 0)
	if p := call(l.getProc, uintptr(unsafe.Pointer(&s[0]))); p != 0 {
		return p
	}
	// before EGL 1.5 it may know only the functions of extensions
	for _, h := range l.gl {
		if p, err := purego.Dlsym(h, name); err == nil && p != 0 {
			return p
		}
	}
	return 0
}

// displays are where a context may be, the best first
func (l *eglLib) displays() []uintptr {
	var all []uintptr
	get := l.sym("eglGetPlatformDisplay") // EGL 1.5
	if get == 0 {
		s := []byte("eglGetPlatformDisplayEXT\x00")
		get = call(l.getProc, uintptr(unsafe.Pointer(&s[0])))
	}
	if get != 0 {
		if d := call(get, eglSurfacelessMesa, 0, 0); d != 0 {
			all = append(all, d)
		}
	}
	if d := call(l.sym("eglGetDisplay"), 0); d != 0 && (len(all) == 0 || d != all[0]) {
		all = append(all, d)
	}
	return all
}

func (s *sysContext) open(procs *[fCount]uintptr) error {
	l, err := loadEGL()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotSupported, err)
	}
	// Where the driver of the card does not know the surfaceless display,
	// Mesa may give one that draws by the processor: that is the last resort
	var slow *sysContext
	var slowProcs [fCount]uintptr
	last := error(ErrNotSupported)
	for _, d := range l.displays() {
		one := &sysContext{lib: l, display: d, bindAPI: l.sym("eglBindAPI"), makeCurrent: l.sym("eglMakeCurrent")}
		var p [fCount]uintptr
		if err := one.openOn(l, &p); err != nil {
			one.destroy(l)
			last = err
			continue
		}
		if !bySoftware(&p) {
			if slow != nil {
				slow.destroy(l)
			}
			*s, *procs = *one, p
			return nil
		}
		one.release()
		if slow != nil {
			one.destroy(l)
			continue
		}
		slow, slowProcs = one, p
	}
	if slow == nil {
		return last
	}
	*s, *procs = *slow, slowProcs
	return nil
}

// openOn makes a context on s.display and leaves it current
func (s *sysContext) openOn(l *eglLib, procs *[fCount]uintptr) error {
	if !eglOK(call(l.sym("eglInitialize"), s.display, 0, 0)) || !eglOK(call(s.bindAPI, eglOpenGLAPI)) {
		return ErrNotSupported
	}
	var config uintptr
	for _, surface := range []int32{eglPbufferBit, 0} {
		attribs := [...]int32{eglRenderableType, eglOpenGLBit, eglSurfaceType, surface, eglNone}
		var n int32
		ok := call(l.sym("eglChooseConfig"), s.display, uintptr(unsafe.Pointer(&attribs)),
			uintptr(unsafe.Pointer(&config)), 1, uintptr(unsafe.Pointer(&n)))
		if eglOK(ok) && n > 0 {
			break
		}
		config = 0
	}
	if config == 0 {
		return ErrNotSupported
	}
	attribs := [...]int32{eglContextMajor, 3, eglContextMinor, 3, eglContextProfile, eglContextCore, eglNone}
	s.context = call(l.sym("eglCreateContext"), s.display, config, 0, uintptr(unsafe.Pointer(&attribs)))
	if s.context == 0 {
		return ErrNotSupported
	}
	if s.current() != nil { // not without a surface
		attribs := [...]int32{eglWidth, 16, eglHeight, 16, eglNone}
		s.surface = call(l.sym("eglCreatePbufferSurface"), s.display, config, uintptr(unsafe.Pointer(&attribs)))
		if s.surface == 0 {
			return ErrNotSupported
		}
		if err := s.current(); err != nil {
			return err
		}
	}
	for k, name := range names {
		if procs[k] = l.address(name); procs[k] == 0 {
			return fmt.Errorf("%w: no %s", ErrNotSupported, name)
		}
	}
	return nil
}

// destroy frees what openOn made
func (s *sysContext) destroy(l *eglLib) {
	if s.context == 0 {
		return
	}
	s.release()
	if s.surface != 0 {
		call(l.sym("eglDestroySurface"), s.display, s.surface)
	}
	call(l.sym("eglDestroyContext"), s.display, s.context)
	s.context, s.surface = 0, 0
}

func (s *sysContext) close() { s.destroy(s.lib) }

// bySoftware is whether the current context draws by the processor
func bySoftware(procs *[fCount]uintptr) bool {
	name := (&GL{procs: *procs}).GetString(RENDERER)
	for _, s := range []string{"llvmpipe", "softpipe", "swrast", "Software Rasterizer"} {
		if strings.Contains(name, s) {
			return true
		}
	}
	return false
}

// eglOK is a result of EGL, whose booleans are of 32 bits
func eglOK(r uintptr) bool { return uint32(r) != 0 }

// The API bound is kept by each thread, at first OpenGL ES, and the thread
// is another one each time.

func (s *sysContext) current() error {
	call(s.bindAPI, eglOpenGLAPI)
	if !eglOK(call(s.makeCurrent, s.display, s.surface, s.surface, s.context)) {
		return fmt.Errorf("%w: eglMakeCurrent failed", ErrNotSupported)
	}
	return nil
}

func (s *sysContext) release() {
	call(s.bindAPI, eglOpenGLAPI)
	call(s.makeCurrent, s.display, 0, 0, 0)
}

//go:uintptrescapes
func call(proc uintptr, args ...uintptr) uintptr {
	r, _, _ := purego.SyscallN(proc, args...)
	return r
}
