package ui

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"math/bits"
)

// pathRaster finds how much of each pixel a shape covers: each edge adds
// to a buffer the signed area it cuts from the pixels of its row, and the
// running sum along the row is the coverage (so overlapping pieces turned
// the same way make one shape). Only the part of a row between the
// leftmost and the rightmost edge is ever touched.
type pathRaster struct {
	r      image.Rectangle // what the buffer is of
	acc    []float32       // zero between the shapes
	lo, hi []int32         // the pixels touched in each row
	marks  []uint64        // the cells of acc touched, a bit each: what is not is zero
	pts    []float64       // the line being stroked
	dash   []float64
}

// begin sets the buffer up for the pixels of r
func (pr *pathRaster) begin(r image.Rectangle) {
	pr.r = r
	w, h := r.Dx()+2, r.Dy()
	if len(pr.acc) < w*h {
		pr.acc = make([]float32, w*h)
	}
	if nw := (w + 63) / 64; len(pr.marks) < nw*h {
		pr.marks = make([]uint64, nw*h)
	}
	if cap(pr.lo) < h {
		pr.lo, pr.hi = make([]int32, h), make([]int32, h)
	}
	pr.lo, pr.hi = pr.lo[:h], pr.hi[:h]
	for y := range pr.lo {
		pr.lo[y], pr.hi[y] = math.MaxInt32, -1
	}
}

// edge adds an edge, in device pixels
func (pr *pathRaster) edge(x0, y0, x1, y1 float64) {
	if y0 == y1 || !(math.Abs(x0)+math.Abs(y0)+math.Abs(x1)+math.Abs(y1) < 1e12) {
		return
	}
	dir := float32(1)
	if y0 > y1 {
		x0, y0, x1, y1 = x1, y1, x0, y0
		dir = -1
	}
	ox, oy := float64(pr.r.Min.X), float64(pr.r.Min.Y)
	x0, y0, x1, y1 = x0-ox, y0-oy, x1-ox, y1-oy
	h, w := float64(pr.r.Dy()), float64(pr.r.Dx())
	if y1 <= 0 || y0 >= h {
		return
	}
	dxdy := (x1 - x0) / (y1 - y0)
	if y0 < 0 {
		x0, y0 = x0-y0*dxdy, 0
	}
	if y1 > h {
		x1, y1 = x1-(y1-h)*dxdy, h
	}
	// right of the buffer it changes nothing; left of it, it counts as on
	// its left side
	for _, at := range [2]float64{0, w} {
		if (x0 < at) != (x1 < at) {
			if ym := y0 + (at-x0)/dxdy; ym > y0 && ym < y1 {
				// cut there; with two cuts the order follows the direction
				pr.edgeCut(x0, y0, at, ym, w, dir)
				x0, y0 = at, ym
			}
		}
	}
	pr.edgeCut(x0, y0, x1, y1, w, dir)
}

// edgeCut adds an edge that crosses at most one side of the buffer
func (pr *pathRaster) edgeCut(x0, y0, x1, y1, w float64, dir float32) {
	for _, at := range [2]float64{0, w} {
		if (x0 < at) != (x1 < at) {
			if ym := y0 + (at-x0)/(x1-x0)*(y1-y0); ym > y0 && ym < y1 {
				pr.edgeSide(x0, y0, at, ym, w, dir)
				x0, y0 = at, ym
			}
		}
	}
	pr.edgeSide(x0, y0, x1, y1, w, dir)
}

// edgeSide adds an edge that crosses no side of the buffer
func (pr *pathRaster) edgeSide(x0, y0, x1, y1, w float64, dir float32) {
	switch m := (x0 + x1) / 2; {
	case m >= w:
	case m <= 0:
		pr.segment(0, y0, 0, y1, dir)
	default:
		pr.segment(max(0, min(x0, w)), y0, max(0, min(x1, w)), y1, dir)
	}
}

// segment adds an edge inside the buffer, y0 < y1
func (pr *pathRaster) segment(x0, y0, x1, y1 float64, dir float32) {
	if y1 <= y0 {
		return
	}
	stride := pr.r.Dx() + 2
	dxdy := (x1 - x0) / (y1 - y0)
	lx, hx := min(x0, x1), max(x0, x1)
	x := x0
	for y := int(y0); y < len(pr.lo) && float64(y) < y1; y++ {
		ya, yb := max(float64(y), y0), min(float64(y+1), y1)
		dy := yb - ya
		if dy <= 0 {
			continue
		}
		xn := max(lx, min(x+dxdy*dy, hx))
		l, r := x, xn
		if l > r {
			l, r = r, l
		}
		x = xn
		d := float32(dy) * dir
		row := pr.acc[y*stride : (y+1)*stride]
		li := int(l)
		ri := int(math.Ceil(r))
		pr.lo[y] = min(pr.lo[y], int32(li))
		if ri <= li+1 { // within one pixel
			pr.mark(y, li, li+1)
			m := float32(1 - ((l+r)/2 - float64(li)))
			row[li] += d * m
			row[li+1] += d - d*m
			pr.hi[y] = max(pr.hi[y], int32(li+1))
			continue
		}
		pr.hi[y] = max(pr.hi[y], int32(ri))
		pr.mark(y, li, ri)
		// across several: the area left of the edge in each
		s := float32(1 / (r - l))
		lf := float32(l - float64(li))
		a0 := 0.5 * s * (1 - lf) * (1 - lf)
		rf := float32(r - float64(ri) + 1)
		am := 0.5 * s * rf * rf
		row[li] += d * a0
		if ri == li+2 {
			row[li+1] += d * (1 - a0 - am)
		} else {
			a1 := s * (1.5 - lf)
			row[li+1] += d * (a1 - a0)
			for xi := li + 2; xi < ri-1; xi++ {
				row[xi] += d * s
			}
			a2 := a1 + float32(ri-li-3)*s
			row[ri-1] += d * (1 - a2 - am)
		}
		row[ri] += d * am
	}
}

// mark marks the cells a..b of the row y as touched
func (pr *pathRaster) mark(y, a, b int) {
	m := pr.marks[y*((pr.r.Dx()+2+63)/64):]
	for i := a >> 6; i <= b>>6; i++ {
		w := ^uint64(0)
		if i == a>>6 {
			w <<= a & 63
		}
		if i == b>>6 {
			w &= ^uint64(0) >> (63 - b&63)
		}
		m[i] |= w
	}
}

// nextMark is the first cell touched from x on, end if none before it
func nextMark(m []uint64, x, end int) int {
	i := x >> 6
	if w := m[i] >> (x & 63); w != 0 {
		return min(x+bits.TrailingZeros64(w), end)
	}
	for i++; i<<6 < end; i++ {
		if m[i] != 0 {
			return min(i<<6+bits.TrailingZeros64(m[i]), end)
		}
	}
	return end
}

// paint fills the shape with the colour and empties the buffer
func (pr *pathRaster) paint(c *canvas, col color.NRGBA, evenOdd bool) {
	w := pr.r.Dx()
	stride := w + 2
	nw := (stride + 63) / 64
	alpha := float32(col.A)
	for y := range pr.lo {
		lo, hi := int(pr.lo[y]), int(pr.hi[y])
		if hi < 0 {
			continue
		}
		row := pr.acc[y*stride : (y+1)*stride]
		hi = min(hi, len(row)-1)
		marks := pr.marks[y*nw : (y+1)*nw]
		i := c.img.PixOffset(pr.r.Min.X, pr.r.Min.Y+y)
		pix := c.img.Pix[i : i+w*4 : i+w*4]
		var sum float32
		for x := lo; x <= hi; {
			if n := nextMark(marks, x, hi+1); n > x {
				// the cells not touched are zero: the same coverage on, a run
				if a := covAlpha(sum, alpha, evenOdd); a > 0 && x < w {
					fillRun(pix[x*4:min(n, w)*4], col, a)
				}
				x = n
				continue
			}
			sum += row[x]
			row[x] = 0
			if x < w {
				if a := covAlpha(sum, alpha, evenOdd); a > 0 {
					blendA(pix[x*4:x*4+4:x*4+4], col, a)
				}
			}
			x++
		}
		clear(marks[lo>>6 : hi>>6+1])
		// right of the last edge the shape is over, but for one cut by the
		// buffer's right side
		if hi+1 < w && (sum > 0.002 || sum < -0.002) {
			if a := covAlpha(sum, alpha, evenOdd); a > 0 {
				fillRun(pix[(hi+1)*4:], col, a)
			}
		}
	}
}

func covAlpha(sum, alpha float32, evenOdd bool) uint32 {
	if sum < 0 {
		sum = -sum
	}
	if evenOdd {
		sum -= 2 * float32(int(sum/2))
		if sum > 1 {
			sum = 2 - sum
		}
	} else if sum > 1 {
		sum = 1
	}
	return uint32(sum*alpha + 0.5)
}

// fillRun blends col into a run of pixels with the alpha a
func fillRun(row []uint8, col color.NRGBA, a uint32) {
	if a >= 255 {
		if len(row) < 4 {
			return
		}
		row[0], row[1], row[2], row[3] = col.R, col.G, col.B, 255
		for n := 4; n < len(row); n *= 2 {
			copy(row[n:], row[:n])
		}
		return
	}
	na := 255 - a
	r, g, b := uint32(col.R)*a, uint32(col.G)*a, uint32(col.B)*a
	// a run is mostly over pixels of one colour: one that is the same as
	// the last takes its result again, two at a time
	var last, out uint32
	if len(row) >= 4 {
		last = ^binary.LittleEndian.Uint32(row)
	}
	for len(row) >= 4 {
		if len(row) >= 8 {
			if binary.LittleEndian.Uint64(row) == uint64(last)|uint64(last)<<32 {
				binary.LittleEndian.PutUint64(row, uint64(out)|uint64(out)<<32)
				row = row[8:]
				continue
			}
		}
		d := row[:4:4]
		if v := binary.LittleEndian.Uint32(d); v != last {
			last = v
			d[0] = uint8(div255(r + uint32(d[0])*na))
			d[1] = uint8(div255(g + uint32(d[1])*na))
			d[2] = uint8(div255(b + uint32(d[2])*na))
			d[3] = uint8(a + div255(uint32(d[3])*na))
			out = binary.LittleEndian.Uint32(d)
		} else {
			binary.LittleEndian.PutUint32(d, out)
		}
		row = row[4:]
	}
}

// fillPath fills the path scaled by s
func (c *canvas) fillPath(p *Path, s float64, col color.NRGBA, evenOdd bool) {
	b := p.bounds()
	r := rectF{b.x0*s - 1, b.y0*s - 1, b.x1*s + 1, b.y1*s + 1}.bounds().Intersect(c.clip).Intersect(c.img.Rect)
	if r.Empty() || col.A == 0 {
		return
	}
	pr := &c.pr
	pr.begin(r)
	var sx, sy, x, y float64
	p.flatten(s, func(px, py float64) { sx, sy, x, y = px, py, px, py },
		func(px, py float64) { pr.edge(x, y, px, py); x, y = px, py },
		func(bool) { pr.edge(x, y, sx, sy) })
	pr.paint(c, col, evenOdd)
}

// strokePath draws the path scaled by s as a line of the width w in
// device pixels; the dashes are scaled by ds
func (c *canvas) strokePath(p *Path, s, w float64, dash []float64, phase float64, butt bool, col color.NRGBA) {
	if w <= 0 || col.A == 0 {
		return
	}
	if w < 1 { // thinner than a pixel: a pixel, fainter
		col.A = uint8(float64(col.A)*w + 0.5)
		w = 1
	}
	hw := w / 2
	b := p.bounds()
	r := rectF{b.x0*s - hw - 1, b.y0*s - hw - 1, b.x1*s + hw + 1, b.y1*s + hw + 1}.bounds().Intersect(c.clip).Intersect(c.img.Rect)
	if r.Empty() {
		return
	}
	pr := &c.pr
	pr.begin(r)
	pr.pts = pr.pts[:0]
	add := func(x, y float64) {
		if n := len(pr.pts); n >= 2 && math.Abs(pr.pts[n-2]-x)+math.Abs(pr.pts[n-1]-y) < 1e-6 {
			return
		}
		pr.pts = append(pr.pts, x, y)
	}
	total := 0.0
	for _, d := range dash {
		total += max(d, 0) * s
	}
	p.flatten(s, func(x, y float64) { pr.pts = append(pr.pts[:0], x, y) }, add, func(closed bool) {
		if total > 0.5 {
			if closed {
				add(pr.pts[0], pr.pts[1])
			}
			pr.dashes(dash, phase*s, s, total, butt, hw)
		} else {
			pr.outline(pr.pts, closed, butt, hw)
		}
	})
	pr.paint(c, col, false)
}

// quad adds a convex polygon of four corners, turned the same way always
func (pr *pathRaster) quad(x0, y0, x1, y1, x2, y2, x3, y3 float64) {
	if (x1-x0)*(y2-y0)-(y1-y0)*(x2-x0) < 0 {
		x1, y1, x3, y3 = x3, y3, x1, y1
	}
	pr.edge(x0, y0, x1, y1)
	pr.edge(x1, y1, x2, y2)
	pr.edge(x2, y2, x3, y3)
	pr.edge(x3, y3, x0, y0)
}

// dot adds a disc
func (pr *pathRaster) dot(x, y, r float64) {
	n := max(8, min(96, int(math.Sqrt(r)*9)))
	px, py := x+r, y
	for k := 1; k <= n; k++ {
		s, c := math.Sincos(2 * math.Pi * float64(k) / float64(n))
		qx, qy := x+r*c, y+r*s
		pr.edge(px, py, qx, qy)
		px, py = qx, qy
	}
}

// outline adds the line through the points: a quad for each segment, a
// wedge where they join, a disc at the round ends
func (pr *pathRaster) outline(pts []float64, closed, butt bool, hw float64) {
	n := len(pts) / 2
	if n == 0 {
		return
	}
	if n == 1 {
		if !butt || closed {
			pr.dot(pts[0], pts[1], hw)
		}
		return
	}
	segs := n - 1
	if closed && math.Abs(pts[0]-pts[2*n-2])+math.Abs(pts[1]-pts[2*n-1]) > 1e-6 {
		segs = n
	}
	round := !butt && hw > 0.75
	var pdx, pdy float64
	if closed { // the last segment's direction, for the first join
		a, b := segs-1, segs%n
		pdx, pdy = unit(pts[2*b]-pts[2*a], pts[2*b+1]-pts[2*a+1])
	}
	for k := range segs {
		a, b := k, (k+1)%n
		x0, y0, x1, y1 := pts[2*a], pts[2*a+1], pts[2*b], pts[2*b+1]
		dx, dy := unit(x1-x0, y1-y0)
		nx, ny := -dy*hw, dx*hw
		pr.quad(x0+nx, y0+ny, x1+nx, y1+ny, x1-nx, y1-ny, x0-nx, y0-ny)
		switch {
		case k == 0 && !closed:
			if round {
				pr.dot(x0, y0, hw)
			}
		case dx*pdx+dy*pdy < 0.97: // turned: a gap on the outside
			pr.join(x0, y0, pdx, pdy, dx, dy, hw)
		}
		pdx, pdy = dx, dy
	}
	if !closed && round {
		pr.dot(pts[2*n-2], pts[2*n-1], hw)
	}
}

// join fills the outer side of a turn with a round wedge
func (pr *pathRaster) join(x, y, ax, ay, bx, by, hw float64) {
	side := -1.0
	if ax*by-ay*bx < 0 {
		side = 1
	}
	a0 := math.Atan2(side*ax, -side*ay)
	d := math.Remainder(math.Atan2(side*bx, -side*by)-a0, 2*math.Pi)
	n := int(min(math.Abs(d)*math.Sqrt(hw)*1.5, 256)) + 1 // a wide line: still a few hundred
	px, py := x+hw*math.Cos(a0), y+hw*math.Sin(a0)
	for k := 1; k <= n; k++ {
		s, c := math.Sincos(a0 + d*float64(k)/float64(n))
		qx, qy := x+hw*c, y+hw*s
		if d > 0 {
			pr.edge(x, y, px, py)
			pr.edge(px, py, qx, qy)
			pr.edge(qx, qy, x, y)
		} else {
			pr.edge(x, y, qx, qy)
			pr.edge(qx, qy, px, py)
			pr.edge(px, py, x, y)
		}
		px, py = qx, qy
	}
}

func unit(dx, dy float64) (float64, float64) {
	l := math.Hypot(dx, dy)
	if l == 0 {
		return 1, 0
	}
	return dx / l, dy / l
}

// dashes cuts the line pr.pts into dashes of the lengths dash*s, whose sum
// is total
func (pr *pathRaster) dashes(dash []float64, phase, s, total float64, butt bool, hw float64) {
	pts := pr.pts
	length := 0.0
	for k := 0; k+3 < len(pts); k += 2 {
		if l := math.Hypot(pts[k+2]-pts[k], pts[k+3]-pts[k+1]); !math.IsNaN(l) { // a NaN piece is not drawn
			length += l
		}
	}
	if !(length/total*float64(len(dash)) <= 20000) { // dust, or beyond counting
		pr.outline(pts, false, butt, hw)
		return
	}
	size := func(i int) float64 { return max(dash[i%len(dash)]*s, 1e-3) }
	idx, left := 0, math.Mod(max(phase, 0), 2*total)
	for left >= size(idx) {
		left -= size(idx)
		idx++
	}
	rest := size(idx) - left
	cur := append(pr.dash[:0], pts[0], pts[1])
	for k := 0; k+3 < len(pts); k += 2 {
		x0, y0, x1, y1 := pts[k], pts[k+1], pts[k+2], pts[k+3]
		l := math.Hypot(x1-x0, y1-y0)
		at := 0.0
		for l-at > rest {
			at += rest
			x, y := x0+(x1-x0)*at/l, y0+(y1-y0)*at/l
			if idx%2 == 0 && pr.sees(append(cur, x, y), hw) {
				pr.outline(append(cur, x, y), false, butt, hw)
			}
			cur = append(cur[:0], x, y)
			idx++
			rest = size(idx)
		}
		rest -= l - at
		cur = append(cur, x1, y1)
	}
	if idx%2 == 0 && len(cur) >= 4 && pr.sees(cur, hw) {
		pr.outline(cur, false, butt, hw)
	}
	pr.dash = cur
}

// sees tells whether a line through the points, hw wide each side, may
// touch the pixels drawn: the dashes away from them cost nothing
func (pr *pathRaster) sees(pts []float64, hw float64) bool {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for k := 0; k+1 < len(pts); k += 2 {
		x0, x1 = min(x0, pts[k]), max(x1, pts[k])
		y0, y1 = min(y0, pts[k+1]), max(y1, pts[k+1])
	}
	r := pr.r
	return x1+hw >= float64(r.Min.X)-1 && x0-hw <= float64(r.Max.X)+1 && y1+hw >= float64(r.Min.Y)-1 && y0-hw <= float64(r.Max.Y)+1
}
