package gl

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

// sysContext is a context of CGL without a window. Apple calls OpenGL
// deprecated, but it is there: 4.1, over Metal on the processors of Apple.
type sysContext struct {
	context    uintptr
	setCurrent uintptr // CGLSetCurrentContext
	destroy    uintptr // CGLDestroyContext
}

const (
	cglPFAAccelerated   = 73
	cglPFAOpenGLProfile = 99
	cglProfile32Core    = 0x3200 // the newest there is: 4.1
)

func (s *sysContext) open(procs *[fCount]uintptr) error {
	lib, err := purego.Dlopen("/System/Library/Frameworks/OpenGL.framework/OpenGL", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotSupported, err)
	}
	sym := func(name string) uintptr {
		p, _ := purego.Dlsym(lib, name)
		return p
	}
	choose, create := sym("CGLChoosePixelFormat"), sym("CGLCreateContext")
	destroyFormat := sym("CGLDestroyPixelFormat")
	s.setCurrent = sym("CGLSetCurrentContext")
	s.destroy = sym("CGLDestroyContext")
	if s.destroy == 0 || choose == 0 || create == 0 || destroyFormat == 0 || s.setCurrent == 0 {
		return fmt.Errorf("%w: no CGL", ErrNotSupported)
	}
	for k, name := range names {
		if procs[k] = sym(name); procs[k] == 0 {
			return fmt.Errorf("%w: no %s", ErrNotSupported, name)
		}
	}

	var code uintptr
	for _, attribs := range [][]int32{
		{cglPFAOpenGLProfile, cglProfile32Core, cglPFAAccelerated, 0},
		{cglPFAOpenGLProfile, cglProfile32Core, 0}, // drawn by the processor: a virtual machine
	} {
		var format uintptr
		var n int32
		code = call(choose, uintptr(unsafe.Pointer(&attribs[0])), uintptr(unsafe.Pointer(&format)), uintptr(unsafe.Pointer(&n)))
		if !cglOK(code) || format == 0 {
			continue
		}
		code = call(create, format, 0, uintptr(unsafe.Pointer(&s.context)))
		call(destroyFormat, format)
		if cglOK(code) && s.context != 0 {
			return s.current()
		}
		s.context = 0
	}
	return fmt.Errorf("%w: CGL error %d", ErrNotSupported, int32(code))
}

// cglOK is a result of CGL, of 32 bits
func cglOK(code uintptr) bool { return int32(code) == 0 }

func (s *sysContext) current() error {
	if code := call(s.setCurrent, s.context); !cglOK(code) {
		return fmt.Errorf("%w: CGLSetCurrentContext: %d", ErrNotSupported, int32(code))
	}
	return nil
}

func (s *sysContext) release() { call(s.setCurrent, 0) }

func (s *sysContext) close() { call(s.destroy, s.context) }

//go:uintptrescapes
func call(proc uintptr, args ...uintptr) uintptr {
	r, _, _ := purego.SyscallN(proc, args...)
	return r
}
