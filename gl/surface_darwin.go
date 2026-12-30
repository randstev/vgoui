package gl

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Surface is a picture in the memory of the graphics that OpenGL draws into
// and that ui.Painter.Underlay shows, without its pixels being copied: an
// IOSurface.
type Surface struct {
	// Texture is of the target TEXTURE_RECTANGLE, for a framebuffer or a
	// shader; it is of the context that made the surface, and is deleted by
	// DeleteTexture. The row 0 is the upper one where the surface is shown.
	Texture uint32
	ref     uintptr
	w, h    int
}

// TEXTURE_RECTANGLE is the target of the texture of a Surface
const TEXTURE_RECTANGLE = 0x84F5

var surfaces struct {
	sync.Once
	err                                    error
	create, lock, unlock, base, row, inUse uintptr
	texImage, current, release             uintptr
	dict, setValue, number, key            uintptr
	keyCalls, valueCalls                   uintptr
}

func openSurfaces() error {
	s := &surfaces
	s.Do(func() {
		load := func(lib string, list map[string]*uintptr) {
			h, err := purego.Dlopen("/System/Library/Frameworks/"+lib+".framework/"+lib, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				s.err = fmt.Errorf("%w: %v", ErrNotSupported, err)
				return
			}
			for name, p := range list {
				if *p, err = purego.Dlsym(h, name); err != nil {
					s.err = fmt.Errorf("%w: no %s", ErrNotSupported, name)
				}
			}
		}
		load("IOSurface", map[string]*uintptr{"IOSurfaceCreate": &s.create, "IOSurfaceLock": &s.lock, "IOSurfaceUnlock": &s.unlock,
			"IOSurfaceGetBaseAddress": &s.base, "IOSurfaceGetBytesPerRow": &s.row, "IOSurfaceIsInUse": &s.inUse})
		load("OpenGL", map[string]*uintptr{"CGLTexImageIOSurface2D": &s.texImage, "CGLGetCurrentContext": &s.current})
		load("CoreFoundation", map[string]*uintptr{"CFRelease": &s.release, "CFDictionaryCreateMutable": &s.dict, "CFDictionarySetValue": &s.setValue,
			"CFNumberCreate": &s.number, "CFStringCreateWithCString": &s.key,
			"kCFTypeDictionaryKeyCallBacks": &s.keyCalls, "kCFTypeDictionaryValueCallBacks": &s.valueCalls})
	})
	return s.err
}

// NewSurface makes a surface with a texture of the context that is bound. It
// leaves no texture bound to TEXTURE_RECTANGLE. ErrNotSupported: there are
// none on this system.
func (g *GL) NewSurface(w, h int) (*Surface, error) {
	if err := openSurfaces(); err != nil {
		return nil, err
	}
	if w <= 0 || h <= 0 || w > 1<<15 || h > 1<<15 {
		return nil, fmt.Errorf("gl: a surface of %d by %d", w, h)
	}
	s := &surfaces
	d := call(s.dict, 0, 0, s.keyCalls, s.valueCalls)
	if d == 0 {
		return nil, ErrNotSupported
	}
	defer call(s.release, d)
	for name, v := range map[string]int32{"IOSurfaceWidth": int32(w), "IOSurfaceHeight": int32(h), "IOSurfaceBytesPerElement": 4, "IOSurfacePixelFormat": 0x42475241 /* BGRA */} {
		text := append([]byte(name), 0)
		k := call(s.key, 0, uintptr(unsafe.Pointer(&text[0])), 0x08000100) // UTF-8
		n := call(s.number, 0, 3 /* kCFNumberSInt32Type */, uintptr(unsafe.Pointer(&v)))
		if k != 0 && n != 0 {
			call(s.setValue, d, k, n)
		}
		for _, x := range []uintptr{k, n} {
			if x != 0 {
				call(s.release, x)
			}
		}
	}
	x := &Surface{ref: call(s.create, d), w: w, h: h}
	if x.ref == 0 {
		return nil, fmt.Errorf("gl: no memory for a surface of %d by %d", w, h)
	}
	runtime.AddCleanup(x, func(ref uintptr) { call(surfaces.release, ref) }, x.ref)
	x.Texture = g.GenTexture()
	g.BindTexture(TEXTURE_RECTANGLE, x.Texture)
	code := call(s.texImage, call(s.current), TEXTURE_RECTANGLE, 0x8058 /* RGBA8 */, uintptr(w), uintptr(h), 0x80E1 /* BGRA */, 0x8367 /* UNSIGNED_INT_8_8_8_8_REV */, x.ref, 0)
	g.BindTexture(TEXTURE_RECTANGLE, 0)
	if !cglOK(code) {
		g.DeleteTexture(x.Texture)
		return nil, fmt.Errorf("gl: CGLTexImageIOSurface2D: %d", int32(code))
	}
	return x, nil
}

// Ref is the surface for ui.Underlay
func (s *Surface) Ref() uintptr { return s.ref }

// InUse reports whether the window server, or another, reads it
func (s *Surface) InUse() bool { return call(surfaces.inUse, s.ref)&0xFF != 0 }

// Read gives f the pixels, once what was drawn is there: 4 bytes each, blue,
// green, red and alpha, in rows of stride bytes. They are not to be kept.
func (s *Surface) Read(f func(pix []byte, stride int)) error {
	const readOnly = 1
	if code := call(surfaces.lock, s.ref, readOnly, 0); int32(code) != 0 {
		return fmt.Errorf("gl: IOSurfaceLock: %d", int32(code))
	}
	defer runtime.KeepAlive(s)
	defer call(surfaces.unlock, s.ref, readOnly, 0)
	base, stride := call(surfaces.base, s.ref), int(call(surfaces.row, s.ref))
	if base == 0 {
		return ErrNotSupported
	}
	f(unsafe.Slice(*(**byte)(unsafe.Pointer(&base)), stride*s.h), stride)
	return nil
}
