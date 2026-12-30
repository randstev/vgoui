//go:build !darwin

package gl

// Surface is a picture in the memory of the graphics that OpenGL draws into
// and that ui.Painter.Underlay shows: on macOS.
type Surface struct {
	Texture uint32
}

// TEXTURE_RECTANGLE is the target of the texture of a Surface
const TEXTURE_RECTANGLE = 0x84F5

// NewSurface makes a surface with a texture of the context that is bound.
// ErrNotSupported: there are none on this system.
func (g *GL) NewSurface(w, h int) (*Surface, error) { return nil, ErrNotSupported }

// Ref is the surface for ui.Underlay
func (s *Surface) Ref() uintptr { return 0 }

// InUse reports whether the window server, or another, reads it
func (s *Surface) InUse() bool { return false }

// Read gives f the pixels, once what was drawn is there: 4 bytes each, blue,
// green, red and alpha, in rows of stride bytes. They are not to be kept.
func (s *Surface) Read(f func(pix []byte, stride int)) error { return ErrNotSupported }
