package ui

import (
	"image"

	"github.com/randstev/vgoui/internal/platform"
)

// Underlay is a picture that is in the memory of the graphics already (a
// frame that the system's decoder of video gave, one drawn by the graphics
// card), which Painter.Underlay shows without its pixels being copied or
// drawn by the program.
type Underlay struct {
	// Surface is the picture: an IOSurfaceRef on macOS, of any format that a
	// layer can show (RGBA, the biplanar YCbCr of video)
	Surface uintptr
	// Keep is referred to until the system reads the surface no more: what
	// frees or reuses the surface once nothing refers to it
	Keep any
}

// Underlays tells whether the window can show underlays: on macOS. Where it
// does not, Painter.Underlay draws nothing; draw the picture with Image.
func (c *Ctx) Underlays() bool {
	u, ok := rawWin(c.win).(platform.Underlayer)
	return ok && u.Underlays()
}

// Underlay shows a picture of the graphics scaled to the box. It is under
// all that the window draws: what was drawn in the box before is erased
// there, and what is drawn over it later shows over it. Another surface in
// the same box costs no drawing. Not in a Layer.
func (p *Painter) Underlay(s Underlay, x, y, w, h float64) {
	if s.Surface == 0 || !p.c.Underlays() {
		return
	}
	p.add(item{op: opUnderlay, r: p.box(rectF{x, y, x + w, y + h}), x: p.more(itemMore{under: s})})
}

// addUnderlay notes the underlay of an item for the window
func (p *painter) addUnderlay(it *item) {
	s := p.scale
	box := imageBox(rectF{it.r.x0 * s, it.r.y0 * s, it.r.x1 * s, it.r.y1 * s})
	vis := box.Intersect(deviceClip(it.clip, s)).Intersect(p.bound)
	if vis.Empty() {
		return
	}
	w, h := float64(box.Dx()), float64(box.Dy())
	p.c.underlays = append(p.c.underlays, platform.Underlay{Surface: it.x.under.Surface, Keep: it.x.under.Keep, Rect: vis,
		Crop: [4]float64{float64(vis.Min.X-box.Min.X) / w, float64(vis.Min.Y-box.Min.Y) / h, float64(vis.Dx()) / w, float64(vis.Dy()) / h}})
}

// tellUnderlays gives the underlays of a paint to the window
func (c *Ctx) tellUnderlays() {
	if u, ok := rawWin(c.win).(platform.Underlayer); ok && (len(c.underlays) > 0 || c.hadUnderlays) {
		u.SetUnderlays(c.underlays)
	}
	c.hadUnderlays = len(c.underlays) > 0
	clear(c.underlays)
	c.underlays = c.underlays[:0]
}

// erase makes the pixels of a box transparent
func (c *canvas) erase(r rectF) {
	b := imageBox(r).Intersect(c.clip).Intersect(c.img.Rect)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		i := c.img.PixOffset(b.Min.X, y)
		clear(c.img.Pix[i : i+4*b.Dx()])
	}
}

// AllowUnderlays has the window of the test show underlays, which it keeps
// (ShownUnderlays) and does not draw
func (t *Tester) AllowUnderlays(on bool) { t.w.AllowUnderlays(on) }

// ShownUnderlay is an underlay as the window shows it: the part Crop of the
// picture (x, y, width, height, of 1) in the pixels Rect of the window
type ShownUnderlay struct {
	Underlay
	Rect image.Rectangle
	Crop [4]float64
}

// ShownUnderlays are those of the last paint, the last one on top
func (t *Tester) ShownUnderlays() (list []ShownUnderlay) {
	for _, u := range t.w.ShownUnderlays() {
		list = append(list, ShownUnderlay{Underlay{u.Surface, u.Keep}, u.Rect, u.Crop})
	}
	return list
}
