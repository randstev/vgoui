package ui

import (
	"image"
	"math"
	"slices"
)

// What an opaque rectangle covers wholly is not drawn under it: of a
// window drawn anew, the panels, the rows and the cards cover much of the
// background and of one another. An opaque fill of whole pixels sets them
// to its colour, whatever was there; an item whose box (which bounds all
// it draws) lies inside one drawn later changes nothing that shows.

// occluderMin is the least area (device pixels) of a rectangle worth
// looking under
const occluderMin = 1024

// occluderMax bounds the rectangles compared with each item
const occluderMax = 48

// drawDamage clears the rectangle d of the buffer to the background and
// draws the items there, but for those covered; of a fill, only what
// shows is drawn
func (c *Ctx) drawDamage(cv *canvas, items []item, d image.Rectangle, scale float64) {
	if cap(cv.under) < len(items) {
		cv.under = make([]int32, len(items))
	}
	under := cv.under[:len(items)] // -1: covered; of a fill, the number of rectangles over it
	occ := cv.occ[:0]              // the last item's first
	start := 0                     // what is under an item that covers all of d is not drawn, nor the background
	bg := true
	for k := len(items) - 1; k >= 0; k-- {
		it := &items[k]
		under[k] = 0
		if !it.box.Overlaps(d) {
			continue
		}
		vis := it.box.Intersect(d)
		for _, o := range occ {
			if vis.In(o) {
				under[k] = -1
				break
			}
		}
		if under[k] < 0 {
			continue
		}
		if it.op == opFill || it.op == opStroke {
			under[k] = int32(len(occ))
		}
		o, ok := occluder(it, d, scale)
		if !ok {
			continue
		}
		if d.In(o) {
			start, bg = k, false
			break
		}
		if len(occ) < occluderMax {
			occ = append(occ, o)
		}
	}
	cv.occ = occ
	if bg { // but under the largest rectangles drawn over it
		big := append(cv.big[:0], occ...)
		slices.SortFunc(big, func(a, b image.Rectangle) int { return rectArea(b) - rectArea(a) })
		cv.big = big
		c.drawShown(cv, d, big[:min(len(big), 8)], func() { cv.fill(c.theme.Background) })
	}
	for k := start; k < len(items); k++ {
		it := &items[k]
		if under[k] < 0 || !it.box.Overlaps(d) {
			continue
		}
		if it.op == opLayer {
			c.drawItems(cv, it.x.layer.list.items, d, scale)
			continue
		}
		cl := d.Intersect(deviceClip(it.clip, scale))
		if n := under[k]; n > 0 && rectArea(it.box) >= 4*occluderMin { // a fill draws each pixel by itself: what is covered is left out
			c.drawShown(cv, cl.Intersect(it.box), occ[:n], func() { c.drawItem(cv, it, scale) })
			continue
		}
		cv.clip = cl
		c.drawItem(cv, it, scale)
	}
}

// drawShown runs draw with the clip set to each part of r out of the
// rectangles over it
func (c *Ctx) drawShown(cv *canvas, r image.Rectangle, over []image.Rectangle, draw func()) {
	parts := append(cv.parts[:0], r)
	for _, o := range over[:min(len(over), 16)] {
		if o.Overlaps(r) {
			parts = cutRects(parts, o)
		}
	}
	cv.parts = parts
	for i := range parts {
		cv.clip = parts[i]
		draw()
	}
}

// deviceClip is the item's clip in device pixels, as drawItems makes it
func deviceClip(cl image.Rectangle, scale float64) image.Rectangle {
	return image.Rect(int(math.Floor(float64(cl.Min.X)*scale)), int(math.Floor(float64(cl.Min.Y)*scale)),
		int(math.Ceil(float64(cl.Max.X)*scale)), int(math.Ceil(float64(cl.Max.Y)*scale)))
}

// occluder is the rectangle of d the item sets to an opaque colour, if it
// is one that does and is big enough to matter
func occluder(it *item, d image.Rectangle, s float64) (image.Rectangle, bool) {
	b, ok := opaqueRect(it, s)
	if !ok {
		return image.Rectangle{}, false
	}
	o := b.Intersect(d).Intersect(deviceClip(it.clip, s))
	if o.Dx()*o.Dy() < occluderMin && !d.In(o) {
		return image.Rectangle{}, false
	}
	return o, true
}

// opaqueRect is the pixels an opaque fill sets to its colour, whatever was
// there (but for its clip). Of whole device pixels it is drawn by
// canvas.rect; of a rounded or fractional one, a pixel whose centre lies
// half a pixel inside the edge, and not in the rows of the corners, has
// the coverage 1 (rrect).
func opaqueRect(it *item, s float64) (image.Rectangle, bool) {
	if it.op != opFill || it.col.A != 255 || !(it.rad < 1e6) {
		return image.Rectangle{}, false
	}
	r := rectF{it.r.x0 * s, it.r.y0 * s, it.r.x1 * s, it.r.y1 * s}
	if !(r.x1 > r.x0 && r.y1 > r.y0) || !(r.x0 > -1e9 && r.y0 > -1e9 && r.x1 < 1e9 && r.y1 < 1e9) {
		return image.Rectangle{}, false
	}
	rad := max(0, min(it.rad*s, min(r.x1-r.x0, r.y1-r.y0)/2))
	if rad == 0 && r == (rectF{math.Floor(r.x0), math.Floor(r.y0), math.Floor(r.x1), math.Floor(r.y1)}) {
		return r.bounds(), true
	}
	// the centres x+0.5 in [x0+0.5, x1-0.5], y+0.5 in [y0+rad+0.5, y1-rad-0.5]
	// (not image.Rect: of a thin one, that would swap the sides)
	b := image.Rectangle{image.Pt(int(math.Ceil(r.x0)), int(math.Ceil(r.y0+rad))), image.Pt(int(math.Floor(r.x1)), int(math.Floor(r.y1-rad)))}
	return b, !b.Empty()
}

// cutRects takes o out of the rectangles; when they become too many, the
// rest is left as it is
func cutRects(rs []image.Rectangle, o image.Rectangle) []image.Rectangle {
	n := len(rs)
	if n > 64 {
		return rs
	}
	for k := range n {
		r := rs[k]
		x := r.Intersect(o)
		if x.Empty() {
			rs = append(rs, r)
			continue
		}
		for _, p := range [4]image.Rectangle{
			image.Rect(r.Min.X, r.Min.Y, r.Max.X, x.Min.Y),
			image.Rect(r.Min.X, x.Max.Y, r.Max.X, r.Max.Y),
			image.Rect(r.Min.X, x.Min.Y, x.Min.X, x.Max.Y),
			image.Rect(x.Max.X, x.Min.Y, r.Max.X, x.Max.Y),
		} {
			if !p.Empty() {
				rs = append(rs, p)
			}
		}
	}
	return append(rs[:0], rs[n:]...)
}
