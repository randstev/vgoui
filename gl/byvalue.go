//go:build windows || linux || darwin

package gl

import "github.com/ebitengine/purego"

// byValue are the functions that take floats by value, which each processor
// gives in its own way: purego knows them
type byValue struct {
	blendColor     func(r, g, b, a float32)
	depthRange     func(near, far float64)
	lineWidth      func(w float32)
	polygonOffset  func(factor, units float32)
	sampleCoverage func(value float32, invert bool)
}

func (v *byValue) register(procs *[fCount]uintptr) {
	purego.RegisterFunc(&v.blendColor, procs[fBlendColor])
	purego.RegisterFunc(&v.depthRange, procs[fDepthRange])
	purego.RegisterFunc(&v.lineWidth, procs[fLineWidth])
	purego.RegisterFunc(&v.polygonOffset, procs[fPolygonOffset])
	purego.RegisterFunc(&v.sampleCoverage, procs[fSampleCoverage])
}

func (v *byValue) BlendColor(red, green, blue, alpha float32) {
	v.blendColor(red, green, blue, alpha)
}
func (v *byValue) DepthRange(near, far float64)        { v.depthRange(near, far) }
func (v *byValue) LineWidth(w float32)                 { v.lineWidth(w) }
func (v *byValue) PolygonOffset(factor, units float32) { v.polygonOffset(factor, units) }
func (v *byValue) SampleCoverage(value float32, invert bool) {
	v.sampleCoverage(value, invert)
}
