package ui

import (
	"image"
	"math"

	"github.com/randstev/vgoui/internal/platform"
)

// The zoom of a window: everything in it larger or smaller, as a browser
// shows a page. The rest of the package sees windows whose logical pixels
// are so much larger: their sizes, the pointer's coordinates and the scale
// all come through zoomWin.

// The zooms SetZoom takes
const (
	minZoom = 0.5
	maxZoom = 3.0
)

var zoomSteps = []float64{0.5, 0.67, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5, 3}

// Zoom is how much larger the window's content is shown, 1 at first
func (c *Ctx) Zoom() float64 { return c.zoom }

// SetZoom shows everything in the window larger or smaller: 1.25 is a
// quarter larger. From 0.5 to 3. It may be called in every run.
func (c *Ctx) SetZoom(k float64) {
	if math.IsNaN(k) || k <= 0 {
		k = 1
	}
	k = math.Max(minZoom, math.Min(k, maxZoom))
	if k == c.zoom {
		return
	}
	// the pointer stays over the same place of the screen
	if c.ptr != nowhere {
		c.ptr = image.Pt(int(float64(c.ptr.X)*c.zoom/k), int(float64(c.ptr.Y)*c.zoom/k))
	}
	c.zoom = k
	c.themeChange = true
	c.themeGen++
	c.again = true
}

// ZoomKeys lets the user change the zoom as in a browser: Ctrl with +, -
// and 0. True when it changed. Call it in every run.
func (c *Ctx) ZoomKeys() bool {
	step := func(d int) {
		k := 0
		for i, z := range zoomSteps {
			if math.Abs(z-c.zoom) < math.Abs(zoomSteps[k]-c.zoom) {
				k = i
			}
		}
		c.SetZoom(zoomSteps[max(0, min(k+d, len(zoomSteps)-1))])
	}
	old := c.zoom
	ctrl, shift := Mods{Ctrl: true}, Mods{Ctrl: true, Shift: true}
	switch {
	case c.Shortcut(platform.KeyEqual, ctrl), c.Shortcut(platform.KeyEqual, shift), c.Shortcut(platform.KeyNumpadPlus, ctrl):
		step(1)
	case c.Shortcut(platform.KeyMinus, ctrl), c.Shortcut(platform.KeyNumpadMinus, ctrl):
		step(-1)
	case c.Shortcut(platform.Key0, ctrl), c.Shortcut(platform.KeyNumpad0, ctrl):
		c.SetZoom(1)
	}
	return c.zoom != old
}

// zoomWin is a window in the zoomed coordinates
type zoomWin struct {
	platform.Window
	c *Ctx
}

// rawWin is the window of the system
func rawWin(w platform.Window) platform.Window {
	if z, ok := w.(zoomWin); ok {
		return z.Window
	}
	return w
}

// in is a length of the window in the zoomed pixels, out the other way
func (w zoomWin) in(v int) int {
	if w.c.zoom == 1 {
		return v
	}
	return int(math.Floor(float64(v) / w.c.zoom))
}

func (w zoomWin) out(v int) int {
	if w.c.zoom == 1 {
		return v
	}
	return int(math.Round(float64(v) * w.c.zoom))
}

func (w zoomWin) inF(v float64) float64 { return v / w.c.zoom }

func (w zoomWin) Scale() float64 { return w.Window.Scale() * w.c.zoom }

func (w zoomWin) Size() (int, int) {
	x, y := w.Window.Size()
	return w.in(x), w.in(y)
}

// Resize takes a size that is enough for so much of the zoomed content
func (w zoomWin) Resize(x, y int) {
	k := w.c.zoom
	w.Window.Resize(int(math.Ceil(float64(x)*k)), int(math.Ceil(float64(y)*k)))
}

func (w zoomWin) MoveClient(x, y int) { w.Window.MoveClient(w.out(x), w.out(y)) }

func (w zoomWin) ClientToScreen(x, y int) (int, int) {
	x, y = w.Window.ClientToScreen(w.out(x), w.out(y))
	return w.in(x), w.in(y)
}

func (w zoomWin) ScreenWorkArea(x, y int) (ax, ay, aw, ah int) {
	ax, ay, aw, ah = w.Window.ScreenWorkArea(w.out(x), w.out(y))
	return w.in(ax), w.in(ay), w.in(aw), w.in(ah)
}

func (w zoomWin) SetTextInputRect(x, y, wd, h int) {
	w.Window.SetTextInputRect(w.out(x), w.out(y), w.out(wd), w.out(h))
}

func (w zoomWin) SetTextInputBypass(on bool) {
	if b, ok := w.Window.(interface{ SetTextInputBypass(bool) }); ok {
		b.SetTextInputBypass(on)
	}
}

func (w zoomWin) OnMouseMove(f func(x, y int)) {
	w.Window.OnMouseMove(func(x, y int) { f(w.in(x), w.in(y)) })
}

func (w zoomWin) OnMouseButtonDown(f func(b platform.MouseButton, x, y int)) {
	w.Window.OnMouseButtonDown(func(b platform.MouseButton, x, y int) { f(b, w.in(x), w.in(y)) })
}

func (w zoomWin) OnMouseButtonUp(f func(b platform.MouseButton, x, y int)) {
	w.Window.OnMouseButtonUp(func(b platform.MouseButton, x, y int) { f(b, w.in(x), w.in(y)) })
}

func (w zoomWin) OnMouseButtonDblClick(f func(b platform.MouseButton, x, y int)) {
	w.Window.OnMouseButtonDblClick(func(b platform.MouseButton, x, y int) { f(b, w.in(x), w.in(y)) })
}

func (w zoomWin) OnFilesDropped(f func(files []string, x, y int)) {
	w.Window.OnFilesDropped(func(files []string, x, y int) { f(files, w.in(x), w.in(y)) })
}

func (w zoomWin) OnScroll(f func(dx, dy float64)) {
	w.Window.OnScroll(func(dx, dy float64) { f(w.inF(dx), w.inF(dy)) })
}

func (w zoomWin) OnTouch(f func(platform.TouchEvent)) {
	w.Window.OnTouch(func(ev platform.TouchEvent) {
		ev.X, ev.Y = w.inF(ev.X), w.inF(ev.Y)
		f(ev)
	})
}

// zoomPopup is a pop-up's window in the zoomed coordinates
type zoomPopup struct {
	platform.PopupWindow
	z zoomWin
}

func (p zoomPopup) Scale() float64 { return p.PopupWindow.Scale() * p.z.c.zoom }

func (p zoomPopup) OnMouseMove(f func(x, y int)) {
	p.PopupWindow.OnMouseMove(func(x, y int) { f(p.z.in(x), p.z.in(y)) })
}

func (p zoomPopup) OnMouseButtonDown(f func(b platform.MouseButton, x, y int)) {
	p.PopupWindow.OnMouseButtonDown(func(b platform.MouseButton, x, y int) { f(b, p.z.in(x), p.z.in(y)) })
}

func (p zoomPopup) OnMouseButtonUp(f func(b platform.MouseButton, x, y int)) {
	p.PopupWindow.OnMouseButtonUp(func(b platform.MouseButton, x, y int) { f(b, p.z.in(x), p.z.in(y)) })
}

func (p zoomPopup) OnScroll(f func(dx, dy float64)) {
	p.PopupWindow.OnScroll(func(dx, dy float64) { f(p.z.inF(dx), p.z.inF(dy)) })
}

func (p zoomPopup) ShowAt(x, y, w, h int) {
	o := p.z.out
	k := p.z.c.zoom
	p.PopupWindow.ShowAt(o(x), o(y), int(math.Ceil(float64(w)*k)), int(math.Ceil(float64(h)*k)))
}
