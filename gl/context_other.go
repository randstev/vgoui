//go:build !windows && !linux && !darwin

package gl

// sysContext: not on this system
type sysContext struct{}

func (s *sysContext) open(procs *[fCount]uintptr) error { return ErrNotSupported }
func (s *sysContext) current() error                    { return ErrNotSupported }
func (s *sysContext) release()                          {}
func (s *sysContext) close()                            {}

type byValue struct{}

func (v *byValue) register(procs *[fCount]uintptr) {}

func (v *byValue) BlendColor(r, g, b, a float32)    {}
func (v *byValue) DepthRange(near, far float64)     {}
func (v *byValue) LineWidth(w float32)              {}
func (v *byValue) PolygonOffset(f, u float32)       {}
func (v *byValue) SampleCoverage(x float32, i bool) {}

//go:uintptrescapes
func call(proc uintptr, args ...uintptr) uintptr { return 0 }
