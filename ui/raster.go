package ui

import (
	"image"
	"image/color"
	"math"
)

// canvas draws into the window's buffer in device pixels, never outside
// clip: the buffer keeps the last frame, and only the damaged rectangles
// are drawn again over it.
type canvas struct {
	img  *image.RGBA
	clip image.Rectangle
	pr   pathRaster
	sx   []int // the columns of an image drawn as squares
	// imageRound's: the picture before its corners are cut, and the masks
	// of the corners by their size
	tmp   []uint8
	masks map[roundKey][]uint8
	// drawDamage's: the items covered, the rectangles that cover
	under []int32
	occ   []image.Rectangle
	big   []image.Rectangle
	parts []image.Rectangle
}

// rectF is a rectangle in device pixels with fractional edges
type rectF struct{ x0, y0, x1, y1 float64 }

// bounds is the whole pixels that cover r; what lies absurdly far is cut,
// so that the numbers stay sane
func (r rectF) bounds() image.Rectangle {
	const far = 1 << 24
	i := func(v float64) int { return int(max(-far, min(v, far))) }
	return image.Rect(i(math.Floor(r.x0)), i(math.Floor(r.y0)), i(math.Ceil(r.x1)), i(math.Ceil(r.y1)))
}

// div255 divides by 255, rounded
func div255(v uint32) uint32 { v += 128; return (v + v>>8) >> 8 }

// blend puts col over the pixel at offset i with the coverage cov (0..1)
func blend(p []uint8, i int, col color.NRGBA, cov float64) {
	if a := uint32(float64(col.A)*cov + 0.5); a > 0 {
		blendA(p[i:i+4:i+4], col, a)
	}
}

// blendA puts col over the pixel d with the alpha a, whatever col's own
func blendA(d []uint8, col color.NRGBA, a uint32) {
	_ = d[3]
	if a >= 255 {
		d[0], d[1], d[2], d[3] = col.R, col.G, col.B, 255
		return
	}
	na := 255 - a
	d[0] = uint8(div255(uint32(col.R)*a + uint32(d[0])*na))
	d[1] = uint8(div255(uint32(col.G)*a + uint32(d[1])*na))
	d[2] = uint8(div255(uint32(col.B)*a + uint32(d[2])*na))
	d[3] = uint8(a + div255(uint32(d[3])*na))
}

// span fills the pixels x0..x1 of the row y, which lie inside the clip,
// with the coverage cov
func (c *canvas) span(y, x0, x1 int, col color.NRGBA, cov float64) {
	if x1 <= x0 {
		return
	}
	if a := uint32(float64(col.A)*cov + 0.5); a > 0 {
		i := c.img.PixOffset(x0, y)
		fillRun(c.img.Pix[i:i+(x1-x0)*4], col, a)
	}
}

// rect fills whole pixels
func (c *canvas) rect(r image.Rectangle, col color.NRGBA) {
	r = r.Intersect(c.clip).Intersect(c.img.Rect)
	if r.Empty() {
		return
	}
	if col.A < 255 {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			c.span(y, r.Min.X, r.Max.X, col, 1)
		}
		return
	}
	c.span(r.Min.Y, r.Min.X, r.Max.X, col, 1)
	i := c.img.PixOffset(r.Min.X, r.Min.Y)
	first := c.img.Pix[i : i+r.Dx()*4]
	for y := r.Min.Y + 1; y < r.Max.Y; y++ {
		i += c.img.Stride
		copy(c.img.Pix[i:], first)
	}
}

// fill fills the whole clip with an opaque colour
func (c *canvas) fill(col color.NRGBA) {
	col.A = 255
	c.rect(c.clip, col)
}

// rrectCoverage is how much of the pixel centred at (px, py) lies inside
// the rounded rectangle: an estimate from the signed distance to its edge
func rrectCoverage(r rectF, rad, px, py float64) float64 {
	cx, cy := (r.x0+r.x1)/2, (r.y0+r.y1)/2
	hw, hh := (r.x1-r.x0)/2, (r.y1-r.y0)/2
	qx := math.Abs(px-cx) - (hw - rad)
	qy := math.Abs(py-cy) - (hh - rad)
	var d float64
	if qx > 0 && qy > 0 {
		d = math.Sqrt(qx*qx+qy*qy) - rad
	} else {
		d = max(qx, qy) - rad
	}
	return clamp01(0.5 - d)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// fillRRect fills a rectangle with corners of radius rad (0: square)
func (c *canvas) fillRRect(r rectF, rad float64, col color.NRGBA) {
	c.rrect(r, rad, 0, col)
}

// strokeRRect draws the border of width w inside the rounded rectangle
func (c *canvas) strokeRRect(r rectF, rad, w float64, col color.NRGBA) {
	if w > 0 {
		c.rrect(r, rad, w, col)
	}
}

// rrect fills a rounded rectangle, or (w > 0) draws its border of width w.
// Only the pixels near the edges need the distance to them: in a row, the
// coverage is the same all the way between the edges' zones.
func (c *canvas) rrect(r rectF, rad, w float64, col color.NRGBA) {
	if col.A == 0 || r.x1 <= r.x0 || r.y1 <= r.y0 {
		return
	}
	b := r.bounds().Intersect(c.clip).Intersect(c.img.Rect)
	if b.Empty() {
		return
	}
	rad = max(0, min(rad, min(r.x1-r.x0, r.y1-r.y0)/2))
	if w == 0 && rad == 0 && r == (rectF{math.Floor(r.x0), math.Floor(r.y0), math.Floor(r.x1), math.Floor(r.y1)}) {
		c.rect(b, col)
		return
	}
	in := rectF{r.x0 + w, r.y0 + w, r.x1 - w, r.y1 - w}
	inRad := max(rad-w, 0)
	hole := w > 0 && in.x1 > in.x0 && in.y1 > in.y0
	cover := func(px, py float64) float64 {
		cov := rrectCoverage(r, rad, px, py)
		if hole && cov > 0 {
			cov -= rrectCoverage(in, inRad, px, py)
		}
		return cov
	}
	opaque := struct{ x0, x1, y int }{y: math.MinInt} // the opaque middle of the last row drawn so
	for y := b.Min.Y; y < b.Max.Y; y++ {
		py := float64(y) + 0.5
		out, mid, ok := rrectZone(r, rad, py)
		if !ok {
			continue
		}
		if hole {
			if _, m, ok := rrectZone(in, inRad, py); ok {
				mid = max(mid, m+w)
			}
		}
		// the zones: out..mid on the left, and the same mirrored; far away
		// they are cut to the box
		lo, hi := float64(b.Min.X-2), float64(b.Max.X+2)
		at := func(v float64) float64 { return max(lo, min(v, hi)) }
		l0, l1 := int(math.Floor(at(r.x0+out))), int(math.Ceil(at(r.x0+mid)))
		r0, r1 := int(math.Floor(at(r.x1-mid))), int(math.Ceil(at(r.x1-out)))
		if r.x0+mid >= r.x1-mid-1 { // they meet
			l1, r0 = r1, r1
		}
		i := c.img.PixOffset(b.Min.X, y) - b.Min.X*4
		for x := max(l0, b.Min.X); x < min(l1, b.Max.X); x++ {
			if cov := cover(float64(x)+0.5, py); cov > 0 {
				blend(c.img.Pix, i+x*4, col, cov)
			}
		}
		if r0 > l1 {
			if cov := cover((r.x0+r.x1)/2, py); cov > 0 {
				x0, x1 := max(l1, b.Min.X), min(r0, b.Max.X)
				if uint32(float64(col.A)*cov+0.5) < 255 {
					c.span(y, x0, x1, col, cov)
				} else if y == opaque.y+1 && x0 == opaque.x0 && x1 == opaque.x1 && x1 > x0 { // the row above, again
					copy(c.img.Pix[i+x0*4:i+x1*4], c.img.Pix[i-c.img.Stride+x0*4:])
					opaque.y = y
				} else {
					c.span(y, x0, x1, col, cov)
					opaque = struct{ x0, x1, y int }{x0, x1, y}
				}
			}
		}
		for x := max(r0, b.Min.X); x < min(r1, b.Max.X); x++ {
			if cov := cover(float64(x)+0.5, py); cov > 0 {
				blend(c.img.Pix, i+x*4, col, cov)
			}
		}
	}
}

// rrectZone is how far from the left side of a rounded rectangle, in the
// row of the pixels centred at py, its edge begins and ends being seen;
// false if the row lies outside
func rrectZone(r rectF, rad, py float64) (out, mid float64, ok bool) {
	dy := max(r.y0+rad-py, py-(r.y1-rad)) // into the corners' rows
	if dy <= 0 {
		return -1, 1, true
	}
	if dy > rad+0.5 {
		return 0, 0, false
	}
	out, mid = -1, rad
	if q := (rad+1)*(rad+1) - dy*dy; q > 0 {
		out = rad - math.Sqrt(q)
	}
	if dy < rad-1 {
		mid = rad - math.Sqrt((rad-1)*(rad-1)-dy*dy)
	}
	return out, max(mid, 1), true
}

// line draws a segment of width w with round ends
func (c *canvas) line(x0, y0, x1, y1, w float64, col color.NRGBA) {
	if w <= 0 {
		return
	}
	thin := 1.0
	if w < 1 { // thinner than a pixel: a pixel, fainter
		w, thin = 1, w
	}
	hw := w / 2
	b := rectF{min(x0, x1) - hw - 1, min(y0, y1) - hw - 1, max(x0, x1) + hw + 1, max(y0, y1) + hw + 1}.
		bounds().Intersect(c.clip).Intersect(c.img.Rect)
	if b.Empty() {
		return
	}
	dx, dy := x1-x0, y1-y0
	l := math.Hypot(dx, dy)
	ux, uy := 1.0, 0.0
	if l > 0 {
		ux, uy = dx/l, dy/l
	}
	reach := hw + 0.5
	for y := b.Min.Y; y < b.Max.Y; y++ {
		py := float64(y) + 0.5
		// the part of the segment near the row bounds the pixels near it
		bx0, bx1 := b.Min.X, b.Max.X
		if math.Abs(dy) > 1e-9 {
			xa := x0 + clamp01((py-hw-1-y0)/dy)*dx
			xb := x0 + clamp01((py+hw+1-y0)/dy)*dx
			bx0 = int(math.Floor(max(min(xa, xb)-hw-1, float64(bx0))))
			bx1 = int(math.Ceil(min(max(xa, xb)+hw+1, float64(bx1))))
		}
		if bx1 <= bx0 {
			continue
		}
		i := c.img.PixOffset(bx0, y)
		// how far the pixel is along the line and beside it: both grow
		// evenly with x
		ex, ey := float64(bx0)+0.5-x0, py-y0
		along, beside := ex*ux+ey*uy, ex*uy-ey*ux
		for x := bx0; x < bx1; x++ {
			d := beside
			if d < 0 {
				d = -d
			}
			if d < reach {
				if along < 0 {
					d = math.Sqrt(d*d + along*along)
				} else if along > l {
					d = math.Sqrt(d*d + (along-l)*(along-l))
				}
				if cover := reach - d; cover > 0 {
					blend(c.img.Pix, i, col, min(cover, 1)*thin)
				}
			}
			along += ux
			beside += uy
			i += 4
		}
	}
}

// gradient fills a rectangle with colours from c0 to c1, downwards or to
// the right
func (c *canvas) gradient(r rectF, c0, c1 color.NRGBA, down bool) {
	b := imageBox(r).Intersect(c.clip).Intersect(c.img.Rect)
	if b.Empty() {
		return
	}
	if down {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			c.rect(image.Rect(b.Min.X, y, b.Max.X, y+1), mixColor(c0, c1, (float64(y)+0.5-r.y0)/(r.y1-r.y0)))
		}
		return
	}
	for x := b.Min.X; x < b.Max.X; x++ {
		col := mixColor(c0, c1, (float64(x)+0.5-r.x0)/(r.x1-r.x0))
		if col.A == 0 {
			continue
		}
		i := c.img.PixOffset(x, b.Min.Y)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			blendA(c.img.Pix[i:i+4:i+4], col, uint32(col.A))
			i += c.img.Stride
		}
	}
}

// mixColor is the colour t of the way from a to b
func mixColor(a, b color.NRGBA, t float64) color.NRGBA {
	t = clamp01(t)
	m := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), m(a.A, b.A)}
}
