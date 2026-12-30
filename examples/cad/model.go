package cad

import (
	"fmt"
	"image/color"
	"math"
)

// pt is a point of the drawing, in millimetres, y up
type pt struct{ x, y float64 }

func (a pt) add(b pt) pt            { return pt{a.x + b.x, a.y + b.y} }
func (a pt) sub(b pt) pt            { return pt{a.x - b.x, a.y - b.y} }
func (a pt) mul(k float64) pt       { return pt{a.x * k, a.y * k} }
func (a pt) dist(b pt) float64      { return math.Hypot(a.x-b.x, a.y-b.y) }
func (a pt) angle(b pt) float64     { return math.Atan2(b.y-a.y, b.x-a.x) }
func polar(c pt, r, ang float64) pt { return pt{c.x + r*math.Cos(ang), c.y + r*math.Sin(ang)} }

// limit is the farthest coordinate of a drawing: 1000 km. Farther ones
// would lose their fractions, and the view its way.
const limit = 1e9

type kind int

const (
	line   kind = iota // p[0] to p[1]
	poly               // through p; closed or not
	circle             // about p[0], radius r
	arc                // about p[0], radius r, from a0 to a1 anticlockwise
	text               // s at p[0], height r
	dim                // the distance from p[0] to p[1], its line through p[2]
)

var kindNames = []string{"Line", "Polyline", "Circle", "Arc", "Text", "Dimension"}

// entity is a thing drawn. Entities are never changed in place: an edit
// puts a new one, so the history only keeps the old slices.
type entity struct {
	kind   kind
	p      []pt
	r      float64
	a0, a1 float64
	closed bool
	s      string
	layer  int
}

type layer struct {
	name   string
	col    color.NRGBA
	hidden bool
}

// model is a drawing
type model struct {
	ents   []entity
	layers []layer
	ver    int // grows with each change
}

func newModel() *model {
	return &model{layers: []layer{
		{name: "0", col: color.NRGBA{0xE8, 0xE8, 0xE8, 255}},
		{name: "Walls", col: color.NRGBA{0xFF, 0xB0, 0x40, 255}},
		{name: "Axes", col: color.NRGBA{0xF0, 0x50, 0x50, 255}},
		{name: "Dimensions", col: color.NRGBA{0x50, 0xC8, 0x78, 255}},
	}}
}

// box is a rectangle of the drawing; empty when x1 < x0
type box struct{ x0, y0, x1, y1 float64 }

var noBox = box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}

func (b box) empty() bool { return b.x1 < b.x0 }

func (b box) with(p pt) box {
	return box{math.Min(b.x0, p.x), math.Min(b.y0, p.y), math.Max(b.x1, p.x), math.Max(b.y1, p.y)}
}

func (b box) union(o box) box {
	return box{math.Min(b.x0, o.x0), math.Min(b.y0, o.y0), math.Max(b.x1, o.x1), math.Max(b.y1, o.y1)}
}

func (b box) has(p pt) bool { return p.x >= b.x0 && p.x <= b.x1 && p.y >= b.y0 && p.y <= b.y1 }

func (b box) holds(o box) bool {
	return !o.empty() && o.x0 >= b.x0 && o.x1 <= b.x1 && o.y0 >= b.y0 && o.y1 <= b.y1
}

func (b box) meets(o box) bool { return o.x0 <= b.x1 && o.x1 >= b.x0 && o.y0 <= b.y1 && o.y1 >= b.y0 }

func (e *entity) bounds() box {
	b := noBox
	switch e.kind {
	case circle:
		c := e.p[0]
		return box{c.x - e.r, c.y - e.r, c.x + e.r, c.y + e.r}
	case arc:
		for _, s := range e.segments() {
			b = b.with(s[0]).with(s[1])
		}
		return b
	case text:
		c := e.p[0]
		return box{c.x, c.y, c.x + e.r*0.6*float64(len([]rune(e.s))), c.y + e.r}
	case dim: // the line and its text too, as view.go draws them
		a, d := e.dimLine()
		mid := a.add(d).mul(0.5)
		t := entity{kind: text, p: []pt{mid.add(pt{1, 1.5})}, r: 5, s: dimText(e)}
		b = b.with(a).with(d).union(t.bounds())
	}
	for _, p := range e.p {
		b = b.with(p)
	}
	return b
}

// angleIn tells whether the angle is on the arc
func (e *entity) angleIn(a float64) bool {
	if e.kind != arc {
		return true
	}
	return norm(a-e.a0) <= norm(e.a1-e.a0)+1e-9
}

// norm brings an angle into 0..2π
func norm(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

// segments are the lines that make the entity, a circle as many of them
func (e *entity) segments() [][2]pt {
	var out [][2]pt
	switch e.kind {
	case line, poly:
		for k := 0; k+1 < len(e.p); k++ {
			out = append(out, [2]pt{e.p[k], e.p[k+1]})
		}
		if e.closed && len(e.p) > 2 {
			out = append(out, [2]pt{e.p[len(e.p)-1], e.p[0]})
		}
	case circle, arc:
		a0, sweep := 0.0, 2*math.Pi
		if e.kind == arc {
			a0, sweep = e.a0, norm(e.a1-e.a0)
		}
		n := max(4, int(sweep/(math.Pi/32)))
		last := polar(e.p[0], e.r, a0)
		for k := 1; k <= n; k++ {
			q := polar(e.p[0], e.r, a0+sweep*float64(k)/float64(n))
			out = append(out, [2]pt{last, q})
			last = q
		}
	case dim:
		a, b := e.dimLine()
		out = append(out, [2]pt{e.p[0], a}, [2]pt{a, b}, [2]pt{b, e.p[1]})
	case text:
		b := e.bounds()
		c := []pt{{b.x0, b.y0}, {b.x1, b.y0}, {b.x1, b.y1}, {b.x0, b.y1}}
		for k := range c {
			out = append(out, [2]pt{c[k], c[(k+1)%4]})
		}
	}
	return out
}

// dimLine is the line of a dimension: beside p[0] p[1], through p[2]
func (e *entity) dimLine() (pt, pt) {
	a, b := e.p[0], e.p[1]
	l := a.dist(b)
	if l == 0 {
		return a, b
	}
	n := pt{-(b.y - a.y) / l, (b.x - a.x) / l}
	d := (e.p[2].x-a.x)*n.x + (e.p[2].y-a.y)*n.y
	return a.add(n.mul(d)), b.add(n.mul(d))
}

func segDist(p, a, b pt) float64 {
	d := b.sub(a)
	l := d.x*d.x + d.y*d.y
	if l == 0 {
		return p.dist(a)
	}
	t := math.Max(0, math.Min(1, ((p.x-a.x)*d.x+(p.y-a.y)*d.y)/l))
	return p.dist(a.add(d.mul(t)))
}

// dist is how far the point is from the entity
func (e *entity) dist(p pt) float64 {
	switch e.kind {
	case circle:
		return math.Abs(p.dist(e.p[0]) - e.r)
	case arc:
		if e.angleIn(e.p[0].angle(p)) {
			return math.Abs(p.dist(e.p[0]) - e.r)
		}
		return math.Min(p.dist(polar(e.p[0], e.r, e.a0)), p.dist(polar(e.p[0], e.r, e.a1)))
	case text:
		if e.bounds().has(p) {
			return 0
		}
	}
	best := math.Inf(1)
	for _, s := range e.segments() {
		best = math.Min(best, segDist(p, s[0], s[1]))
	}
	return best
}

// crosses tells whether a part of the entity is in the box
func (e *entity) crosses(b box) bool {
	if !b.meets(e.bounds()) {
		return false
	}
	c := []pt{{b.x0, b.y0}, {b.x1, b.y0}, {b.x1, b.y1}, {b.x0, b.y1}}
	for _, s := range e.segments() {
		if b.has(s[0]) || b.has(s[1]) {
			return true
		}
		for k := range c {
			if _, ok := cross(s[0], s[1], c[k], c[(k+1)%4]); ok {
				return true
			}
		}
	}
	return false
}

// cross is where two lines between points meet
func cross(a, b, c, d pt) (pt, bool) {
	r, s := b.sub(a), d.sub(c)
	den := r.x*s.y - r.y*s.x
	if math.Abs(den) < 1e-12 {
		return pt{}, false
	}
	q := c.sub(a)
	t := (q.x*s.y - q.y*s.x) / den
	u := (q.x*r.y - q.y*r.x) / den
	if t < -1e-9 || t > 1+1e-9 || u < -1e-9 || u > 1+1e-9 {
		return pt{}, false
	}
	return a.add(r.mul(t)), true
}

func (e entity) mapped(f func(pt) pt) entity {
	p := make([]pt, len(e.p))
	for k, q := range e.p {
		p[k] = f(q)
	}
	e.p = p
	return e
}

func (e entity) moved(d pt) entity { return e.mapped(func(q pt) pt { return q.add(d) }) }

func (e entity) rotated(c pt, ang float64) entity {
	s, co := math.Sincos(ang)
	e = e.mapped(func(q pt) pt {
		d := q.sub(c)
		return pt{c.x + d.x*co - d.y*s, c.y + d.x*s + d.y*co}
	})
	e.a0 += ang
	e.a1 += ang
	return e
}

func (e entity) scaled(c pt, k float64) entity {
	e = e.mapped(func(q pt) pt { return c.add(q.sub(c).mul(k)) })
	e.r *= k
	return e
}

func (e *entity) length() float64 {
	switch e.kind {
	case circle:
		return 2 * math.Pi * e.r
	case arc:
		return e.r * norm(e.a1-e.a0)
	case dim:
		return e.p[0].dist(e.p[1])
	}
	l := 0.0
	for _, s := range e.segments() {
		l += s[0].dist(s[1])
	}
	return l
}

func (e *entity) area() float64 {
	switch {
	case e.kind == circle:
		return math.Pi * e.r * e.r
	case e.kind == poly && e.closed:
		a := 0.0
		for k, p := range e.p {
			q := e.p[(k+1)%len(e.p)]
			a += p.x*q.y - q.x*p.y
		}
		return math.Abs(a) / 2
	}
	return 0
}

// --- Snapping ---------------------------------------------------------------------

type snap struct {
	at   pt
	name string
	d    float64
}

// snapAt is the point of the entities nearest to p, within the reach
func (m *model) snapAt(p pt, reach float64) (snap, bool) {
	best := snap{d: reach}
	found := false
	try := func(q pt, name string, handicap float64) {
		if d := q.dist(p) + handicap*reach; d < best.d {
			best, found = snap{q, name, d}, true
		}
	}
	around := box{p.x - reach, p.y - reach, p.x + reach, p.y + reach}
	var near [][2]pt
	for i := range m.ents {
		e := &m.ents[i]
		if m.layers[e.layer].hidden {
			continue
		}
		b := e.bounds()
		if e.kind == dim || e.kind == text || !around.meets(b) {
			if e.kind == circle || e.kind == arc {
				if p.dist(e.p[0]) < reach {
					try(e.p[0], "Center", 0.1)
				}
			}
			continue
		}
		switch e.kind {
		case line, poly:
			for _, s := range e.segments() {
				try(s[0], "Endpoint", 0)
				try(s[1], "Endpoint", 0)
				try(s[0].add(s[1]).mul(0.5), "Midpoint", 0.1)
				if segDist(p, s[0], s[1]) < reach && len(near) < 24 {
					near = append(near, s)
				}
			}
		case circle:
			try(e.p[0], "Center", 0.1)
			for k := range 4 {
				try(polar(e.p[0], e.r, float64(k)*math.Pi/2), "Quadrant", 0.1)
			}
		case arc:
			try(e.p[0], "Center", 0.1)
			try(polar(e.p[0], e.r, e.a0), "Endpoint", 0)
			try(polar(e.p[0], e.r, e.a1), "Endpoint", 0)
		}
	}
	for i := range near {
		for j := range i {
			if q, ok := cross(near[i][0], near[i][1], near[j][0], near[j][1]); ok {
				try(q, "Intersection", 0.05)
			}
		}
	}
	return best, found
}

// pick is the entity nearest to p, within the reach; -1: none
func (m *model) pick(p pt, reach float64) int {
	best, at := reach, -1
	around := box{p.x - reach, p.y - reach, p.x + reach, p.y + reach}
	for i := range m.ents {
		e := &m.ents[i]
		if m.layers[e.layer].hidden || !around.meets(e.bounds()) && e.kind != dim {
			continue
		}
		if d := e.dist(p); d <= best {
			best, at = d, i
		}
	}
	return at
}

func (m *model) bounds() box {
	b := noBox
	for i := range m.ents {
		if e := &m.ents[i]; !m.layers[e.layer].hidden {
			b = b.union(e.bounds())
		}
	}
	return b
}

// arc3 is the arc through three points
func arc3(a, b, c pt) (entity, error) {
	d := 2 * (a.x*(b.y-c.y) + b.x*(c.y-a.y) + c.x*(a.y-b.y))
	if math.Abs(d) < 1e-9 {
		return entity{}, fmt.Errorf("the three points are on a line")
	}
	sq := func(p pt) float64 { return p.x*p.x + p.y*p.y }
	o := pt{(sq(a)*(b.y-c.y) + sq(b)*(c.y-a.y) + sq(c)*(a.y-b.y)) / d,
		(sq(a)*(c.x-b.x) + sq(b)*(a.x-c.x) + sq(c)*(b.x-a.x)) / d}
	e := entity{kind: arc, p: []pt{o}, r: o.dist(a), a0: o.angle(a), a1: o.angle(c)}
	if !e.angleIn(o.angle(b)) {
		e.a0, e.a1 = e.a1, e.a0
	}
	return e, nil
}
