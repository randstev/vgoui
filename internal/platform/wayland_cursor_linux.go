//go:build linux

package platform

import (
	"image"
	"math"

	"golang.org/x/image/vector"
)

// Cursors drawn by the program, for compositors without cursor-shape-v1:
// each one is a picture in shared memory (wl_shm) on a surface of its own,
// given to the pointer with wl_pointer.set_cursor. The shapes are those of
// cursor-shape-v1, drawn black with a white edge; a shape not drawn here is
// the arrow.

// wlCursorSize is the size of a drawn cursor, logical
const wlCursorSize = 24

// wlCursorKey is a drawn cursor: a shape of cursor-shape-v1 at a scale
type wlCursorKey struct {
	shape uint32
	scale int
}

// wlDrawnCursor is a cursor in a buffer and its hot spot, logical
type wlDrawnCursor struct {
	buf        *wlBuffer
	hotX, hotY int
}

// wlCursors are the drawn cursors of a seat and the surface that shows them
type wlCursors struct {
	surface  uint32
	pictures map[wlCursorKey]*wlDrawnCursor
}

// show gives the pointer the cursor of the shape, drawn at the scale
func (c *wlCursors) show(s *wlSeat, shape uint32, scale int) {
	d := s.d
	key := wlCursorKey{shape, scale}
	p := c.pictures[key]
	if p == nil {
		img, hotX, hotY := drawWlCursor(shape, scale)
		b := d.newBuffer(img.Rect.Dx(), img.Rect.Dy(), wlARGB)
		if b == nil {
			return
		}
		copyRGBAToBGRA(wordsOf(b.data), img.Rect.Dx(), img, img.Rect)
		p = &wlDrawnCursor{buf: b, hotX: hotX, hotY: hotY}
		if c.pictures == nil {
			c.pictures = map[wlCursorKey]*wlDrawnCursor{}
		}
		c.pictures[key] = p
	}
	if c.surface == 0 {
		c.surface = d.new(nil)
		d.req(d.compositor, 0, c.surface)
	}
	// The role first, then the picture, as the toolkits do
	d.req(s.pointer, 0, s.enterSerial, c.surface, p.hotX, p.hotY)
	d.req(c.surface, 8, scale)
	d.req(c.surface, 1, p.buf.id, 0, 0)
	d.req(c.surface, 9, 0, 0, p.buf.w, p.buf.h)
	d.req(c.surface, 6)
}

// wlCursorScale is the whole scale of a cursor for a window of the scale:
// the compositor makes it smaller for a scale with a fraction
func wlCursorScale(scale float64) int {
	return min(max(1, int(math.Ceil(scale-0.01))), 4)
}

// wlPoly is a polygon, logical
type wlPoly [][2]float64

func wlRect(x0, y0, x1, y1 float64) wlPoly {
	return wlPoly{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
}

// wlCursorPolys are the polygons of the shape of cursor-shape-v1 and its
// hot spot
func wlCursorPolys(shape uint32) (polys []wlPoly, hotX, hotY float64) {
	// a double arrow, left to right; the others are it turned
	double := []wlPoly{
		wlRect(6, 11, 18, 13),
		{{2, 12}, {7.5, 6.5}, {7.5, 17.5}},
		{{22, 12}, {16.5, 6.5}, {16.5, 17.5}},
	}
	switch shape {
	case 4: // pointer: a hand
		return []wlPoly{
			wlRect(8, 3, 11, 13),
			{{5, 13}, {8, 11.5}, {17.5, 11}, {17.5, 17}, {15.5, 21}, {8, 21}, {4.5, 16}},
		}, 9.5, 3
	case 7, 8: // cell, crosshair
		return []wlPoly{wlRect(3, 11, 21, 13), wlRect(11, 3, 13, 21)}, 12, 12
	case 9: // text
		return []wlPoly{wlRect(11, 5, 13, 19), wlRect(8, 4, 16, 5), wlRect(8, 19, 16, 20)}, 12, 12
	case 18, 25, 26, 30: // e, w, ew, col resize
		return double, 12, 12
	case 19, 22, 27, 31: // n, s, ns, row resize
		return wlTurn(double, math.Pi/2), 12, 12
	case 20, 24, 28: // ne, sw, nesw resize
		return wlTurn(double, -math.Pi/4), 12, 12
	case 21, 23, 29: // nw, se, nwse resize
		return wlTurn(double, math.Pi/4), 12, 12
	case 13, 32: // move, all scroll
		return append(double, wlTurn(double, math.Pi/2)...), 12, 12
	}
	return []wlPoly{{{2, 2}, {2, 18.5}, {6, 14.5}, {8.8, 21}, {11.6, 19.8}, {8.9, 13.6}, {14.5, 13.6}}}, 2, 2
}

// wlTurn turns the polygons about the middle of the cursor; y goes down
func wlTurn(polys []wlPoly, angle float64) []wlPoly {
	const mid = wlCursorSize / 2
	sin, cos := math.Sincos(angle)
	out := make([]wlPoly, len(polys))
	for i, poly := range polys {
		out[i] = make(wlPoly, len(poly))
		for j, p := range poly {
			x, y := p[0]-mid, p[1]-mid
			out[i][j] = [2]float64{mid + x*cos - y*sin, mid + x*sin + y*cos}
		}
	}
	return out
}

// drawWlCursor draws the cursor of the shape at the scale: black, with a
// white edge of a logical pixel. The hot spot is logical.
func drawWlCursor(shape uint32, scale int) (img *image.RGBA, hotX, hotY int) {
	polys, hx, hy := wlCursorPolys(shape)
	size := wlCursorSize * scale
	k := float32(scale)
	mask := image.NewAlpha(image.Rect(0, 0, size, size))
	for _, poly := range polys {
		z := vector.NewRasterizer(size, size)
		z.MoveTo(float32(poly[0][0])*k, float32(poly[0][1])*k)
		for _, p := range poly[1:] {
			z.LineTo(float32(p[0])*k, float32(p[1])*k)
		}
		z.ClosePath()
		z.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	}
	edge := dilateAlpha(mask, scale)
	img = image.NewRGBA(mask.Rect)
	for i, m := range mask.Pix {
		white := uint8(uint32(edge.Pix[i]) * uint32(255-m) / 255)
		img.Pix[4*i+0], img.Pix[4*i+1], img.Pix[4*i+2] = white, white, white
		img.Pix[4*i+3] = m + white
	}
	return img, int(math.Round(hx)), int(math.Round(hy))
}

// dilateAlpha is the mask grown by r pixels: each pixel the most of those
// within r of it
func dilateAlpha(mask *image.Alpha, r int) *image.Alpha {
	out := image.NewAlpha(mask.Rect)
	w, h := mask.Rect.Dx(), mask.Rect.Dy()
	for y := range h {
		for x := range w {
			var most uint8
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					if dx*dx+dy*dy > r*r+r {
						continue
					}
					if sx, sy := x+dx, y+dy; sx >= 0 && sy >= 0 && sx < w && sy < h {
						most = max(most, mask.Pix[sy*mask.Stride+sx])
					}
				}
			}
			out.Pix[y*out.Stride+x] = most
		}
	}
	return out
}
