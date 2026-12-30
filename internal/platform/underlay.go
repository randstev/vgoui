package platform

import "image"

// Underlay is a picture in the memory of the graphics that a window shows
// under its frame, where the frame is transparent
type Underlay struct {
	// Surface is the picture: an IOSurfaceRef on macOS
	Surface uintptr
	// Keep is referred to as long as the system may read the surface
	Keep any
	// Rect is where it is shown, in the pixels of the frame, and Crop which
	// part of the surface (x, y, width, height; the whole: 0, 0, 1, 1)
	Rect image.Rectangle
	Crop [4]float64
}

// Underlayer is a window that can show underlays
type Underlayer interface {
	// Underlays tells whether it does
	Underlays() bool
	// SetUnderlays is called inside OnPaint: these are shown with the frame,
	// the last one on top, in place of those of the last frame
	SetUnderlays(list []Underlay)
}

// SetUnderlays keeps the underlays of the last frame, see ShownUnderlays
func (w *HeadlessWindow) SetUnderlays(list []Underlay) {
	w.underlays = append(w.underlays[:0], list...)
}

// Underlays tells what AllowUnderlays said
func (w *HeadlessWindow) Underlays() bool { return w.allowUnderlays }

// AllowUnderlays makes it a window that can show underlays
func (w *HeadlessWindow) AllowUnderlays(on bool) { w.allowUnderlays = on }

// ShownUnderlays are the underlays of the last frame
func (w *HeadlessWindow) ShownUnderlays() []Underlay { return w.underlays }
