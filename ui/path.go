package ui

import (
	"image"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Path is a shape of lines and curves, for Painter.Fill and Painter.Stroke.
// The zero value is empty and ready; Reset makes it so again.
//
//	var t ui.Path
//	t.MoveTo(10, 50)
//	t.LineTo(60, 50)
//	t.LineTo(35, 10)
//	t.Close()
//	p.Fill(&t, red)
type Path struct {
	off image.Point // where a canvas has already moved it
	ops []uint8     // pathMove...
	pts []float64
}

const (
	pathMove uint8 = iota
	pathLine
	pathQuad
	pathCubic
	pathClose
)

// the numbers each op takes from pts
var pathNums = [...]int{pathMove: 2, pathLine: 2, pathQuad: 4, pathCubic: 6, pathClose: 0}

// Reset empties the path, keeping its memory
func (p *Path) Reset() { p.ops, p.pts, p.off = p.ops[:0], p.pts[:0], image.Point{} }

// Empty tells whether the path has nothing in it
func (p *Path) Empty() bool { return len(p.ops) == 0 }

func (p *Path) add(op uint8, pts ...float64) {
	if len(p.ops) == 0 && op != pathMove {
		p.ops = append(p.ops, pathMove)
		p.pts = append(p.pts, 0, 0)
	}
	p.ops = append(p.ops, op)
	p.pts = append(p.pts, pts...)
}

// MoveTo starts a new piece at (x, y)
func (p *Path) MoveTo(x, y float64) { p.add(pathMove, x, y) }

// LineTo adds a line to (x, y); the first one of a path only moves there
func (p *Path) LineTo(x, y float64) {
	if len(p.ops) == 0 {
		p.MoveTo(x, y)
		return
	}
	p.add(pathLine, x, y)
}

// QuadTo adds a curve to (x, y) with one control point
func (p *Path) QuadTo(cx, cy, x, y float64) { p.add(pathQuad, cx, cy, x, y) }

// CubicTo adds a Bézier curve to (x, y) with two control points
func (p *Path) CubicTo(c0x, c0y, c1x, c1y, x, y float64) {
	p.add(pathCubic, c0x, c0y, c1x, c1y, x, y)
}

// Close joins the piece's end to its start
func (p *Path) Close() {
	if len(p.ops) > 0 {
		p.add(pathClose)
	}
}

// Rect adds a rectangle
func (p *Path) Rect(x, y, w, h float64) {
	p.MoveTo(x, y)
	p.LineTo(x+w, y)
	p.LineTo(x+w, y+h)
	p.LineTo(x, y+h)
	p.Close()
}

// Polyline adds a piece through the points xy (x0, y0, x1, y1...)
func (p *Path) Polyline(xy ...float64) {
	for k := 0; k+1 < len(xy); k += 2 {
		if k == 0 {
			p.MoveTo(xy[0], xy[1])
		} else {
			p.add(pathLine, xy[k], xy[k+1])
		}
	}
}

// Arc adds a part of the circle about (cx, cy) from the angle a0 to a1, in
// radians (0 to the right, growing clockwise on the screen), joined with a
// line to what the piece has before
func (p *Path) Arc(cx, cy, r, a0, a1 float64) { p.EllipseArc(cx, cy, r, r, a0, a1) }

// EllipseArc is Arc of an ellipse of radii rx and ry
func (p *Path) EllipseArc(cx, cy, rx, ry, a0, a1 float64) {
	p.LineTo(cx+rx*math.Cos(a0), cy+ry*math.Sin(a0))
	n := int(math.Ceil(math.Abs(a1-a0)/(math.Pi/2) - 1e-9))
	if n < 1 {
		return
	}
	n = min(n, 1024)
	d := (a1 - a0) / float64(n)
	k := 4.0 / 3 * math.Tan(d/4)
	for i := range n {
		s, e := a0+d*float64(i), a0+d*float64(i+1)
		cs, ss := math.Cos(s), math.Sin(s)
		ce, se := math.Cos(e), math.Sin(e)
		p.add(pathCubic, cx+rx*(cs-k*ss), cy+ry*(ss+k*cs), cx+rx*(ce+k*se), cy+ry*(se-k*ce), cx+rx*ce, cy+ry*se)
	}
}

// Circle adds a circle
func (p *Path) Circle(cx, cy, r float64) { p.Ellipse(cx, cy, r, r) }

// Ellipse adds an ellipse
func (p *Path) Ellipse(cx, cy, rx, ry float64) {
	p.MoveTo(cx+rx, cy)
	p.EllipseArc(cx, cy, rx, ry, 0, 2*math.Pi)
	p.Close()
}

// Text adds the outlines of the letters of s, with the top-left corner of
// its line at (x, y): text to be turned, stretched or outlined
func (p *Path) Text(x, y float64, s string, style FontStyle, size float64) {
	ff := builtinFont(style)
	ff.mu.Lock()
	defer ff.mu.Unlock()
	// the outlines at 64 units to a unit: curves of any size
	const em = 1024
	ppem := fixed.I(em)
	k := size / em / 64
	m, err := ff.f.Metrics(&ff.buf, ppem, font.HintingNone)
	if err != nil {
		return
	}
	y += float64(m.Ascent) * k
	prev := sfnt.GlyphIndex(0)
	for _, r := range s {
		g, err := ff.f.GlyphIndex(&ff.buf, r)
		if err != nil {
			continue
		}
		if prev != 0 {
			if kern, err := ff.f.Kern(&ff.buf, prev, g, ppem, font.HintingNone); err == nil {
				x += float64(kern) * k
			}
		}
		prev = g
		segs, err := ff.f.LoadGlyph(&ff.buf, g, ppem, nil)
		if err == nil {
			at := func(q fixed.Point26_6) (float64, float64) { return x + float64(q.X)*k, y + float64(q.Y)*k }
			for i, sg := range segs {
				x0, y0 := at(sg.Args[0])
				switch sg.Op {
				case sfnt.SegmentOpMoveTo:
					if i > 0 {
						p.Close()
					}
					p.MoveTo(x0, y0)
				case sfnt.SegmentOpLineTo:
					p.LineTo(x0, y0)
				case sfnt.SegmentOpQuadTo:
					x1, y1 := at(sg.Args[1])
					p.QuadTo(x0, y0, x1, y1)
				case sfnt.SegmentOpCubeTo:
					x1, y1 := at(sg.Args[1])
					x2, y2 := at(sg.Args[2])
					p.CubicTo(x0, y0, x1, y1, x2, y2)
				}
			}
			if len(segs) > 0 {
				p.Close()
			}
		}
		if a, err := ff.f.GlyphAdvance(&ff.buf, g, ppem, font.HintingNone); err == nil {
			x += float64(a) * k
		}
	}
}

// bounds is a box around the path's points
func (p *Path) bounds() rectF {
	if len(p.pts) < 2 {
		return rectF{}
	}
	r := rectF{p.pts[0], p.pts[1], p.pts[0], p.pts[1]}
	for k := 2; k+1 < len(p.pts); k += 2 {
		r.x0, r.x1 = math.Min(r.x0, p.pts[k]), math.Max(r.x1, p.pts[k])
		r.y0, r.y1 = math.Min(r.y0, p.pts[k+1]), math.Max(r.y1, p.pts[k+1])
	}
	return r
}

// affine is a transform: x' = a*x + c*y + e, y' = b*x + d*y + f
type affine struct{ a, b, c, d, e, f float64 }

var identity = affine{a: 1, d: 1}

func (m affine) apply(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

// mul is the transform that applies n, then m
func (m affine) mul(n affine) affine {
	return affine{
		m.a*n.a + m.c*n.b, m.b*n.a + m.d*n.b,
		m.a*n.c + m.c*n.d, m.b*n.c + m.d*n.d,
		m.a*n.e + m.c*n.f + m.e, m.b*n.e + m.d*n.f + m.f,
	}
}

// scale is how much longer a length gets
func (m affine) scale() float64 { return math.Sqrt(math.Abs(m.a*m.d - m.b*m.c)) }

// straight: no rotation, no mirroring, the same scale along both axes
func (m affine) straight() bool { return m.b == 0 && m.c == 0 && m.a == m.d && m.a > 0 }

// flatten walks the path scaled by s as lines: move starts a piece, line
// goes on, end ends it (closed: back to its start)
func (p *Path) flatten(s float64, move, line func(x, y float64), end func(closed bool)) {
	k := 0
	var cx, cy, sx, sy float64
	open := false
	for _, op := range p.ops {
		v := p.pts[k : k+pathNums[op]]
		k += pathNums[op]
		switch op {
		case pathMove:
			if open {
				end(false)
			}
			cx, cy = v[0]*s, v[1]*s
			sx, sy = cx, cy
			move(cx, cy)
			open = true
			continue
		case pathClose:
			if open {
				end(true)
				open = false
			}
			cx, cy = sx, sy
			continue
		}
		if !open { // after Close the piece goes on from its start
			move(sx, sy)
			open = true
		}
		switch op {
		case pathLine:
			cx, cy = v[0]*s, v[1]*s
			line(cx, cy)
		case pathQuad:
			x1, y1, x, y := v[0]*s, v[1]*s, v[2]*s, v[3]*s
			dd := math.Hypot(cx-2*x1+x, cy-2*y1+y)
			n := curveSteps(dd / 0.3)
			for i := 1; i <= n; i++ {
				t := float64(i) / float64(n)
				u := 1 - t
				line(u*u*cx+2*u*t*x1+t*t*x, u*u*cy+2*u*t*y1+t*t*y)
			}
			cx, cy = x, y
		case pathCubic:
			x1, y1, x2, y2, x, y := v[0]*s, v[1]*s, v[2]*s, v[3]*s, v[4]*s, v[5]*s
			dd := math.Max(math.Hypot(cx-2*x1+x2, cy-2*y1+y2), math.Hypot(x1-2*x2+x, y1-2*y2+y))
			n := curveSteps(dd * 3 / 0.3)
			for i := 1; i <= n; i++ {
				t := float64(i) / float64(n)
				u := 1 - t
				a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
				line(a*cx+b*x1+c*x2+d*x, a*cy+b*y1+c*y2+d*y)
			}
			cx, cy = x, y
		}
	}
	if open {
		end(false)
	}
}

// curveSteps is how many lines make a curve look smooth
func curveSteps(d float64) int {
	if !(d < 1e6) {
		return 512
	}
	return max(1, min(512, int(math.Ceil(math.Sqrt(d)))))
}

// Stroke is how Painter.Stroke draws a line
type Stroke struct {
	Width float64
	// Dash is the lengths of the dashes and the gaps, in turn; nil: solid
	Dash []float64
	// Phase is where in the dashes the line starts
	Phase float64
	// Butt ends the line flat at its ends; else it is rounded there
	Butt bool
}
