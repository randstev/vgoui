package ui

import (
	"image/color"
	"math"
	"strconv"
)

// The polar kinds: bars and a rose round a circle, lines round it (a radar
// of numbers: the direction of the wind)

// PolarOptions sets up the circle of the polar kinds (PolarBars, Rose,
// PolarLine, PolarDots). Chart.X is the axis round: its Categories, or
// values from X.Min to X.Max (both 0: degrees, 0 to 360); Chart.Y is the
// axis out from the middle (Min, Max, Log, Format, Title).
type PolarOptions struct {
	Start   float64 // where the axis round starts, in degrees clockwise from the top
	Sweep   float64 // how far round it goes, in degrees; 0: all round (180: a half circle)
	Hole    float64 // the empty middle, a part of the radius, 0..0.8
	Reverse bool    // the axis goes round anticlockwise
	Compass bool    // the degrees are written N, NE, E...
}

// Polar sets up the circle of the polar series
func (p *Plot) Polar(o PolarOptions) { p.polar = &o }

type polarKind uint8

const (
	polarBars polarKind = iota
	polarRose
	polarLine
	polarDots
)

func (p *Plot) polarSeries(k polarKind, name string, xs, ys []float64) *Series {
	s := p.add(&Series{kind: sOwn, name: name, xs: xs, ys: ys})
	s.own = &seriesOwn{area: drawPolar, data: k}
	if k == polarLine {
		s.own.legend = func(d *chartDraw, s *Series) []legendEntry {
			if s.name == "" {
				return nil
			}
			return []legendEntry{{name: s.name, col: d.colorOf(s), line: true, shown: d.shown(s)}}
		}
	}
	return s
}

// PolarBars are bars out from the middle, one a category of X.Categories
// round the circle; the bars of several series stand side by side, or on
// each other in a Stack
func (p *Plot) PolarBars(name string, values []float64) *Series {
	return p.polarSeries(polarBars, name, nil, values)
}

// Rose is a Nightingale rose: a wedge a category, the whole width of its
// sector, its area (not its radius) as the value. In a Stack the wedges
// pile up: a wind rose of the speeds. The rings of the grid are by area
// while all the polar series are roses, else by radius, for the others.
func (p *Plot) Rose(name string, values []float64) *Series {
	return p.polarSeries(polarRose, name, nil, values)
}

// PolarLine joins the values round the circle, at the angles (values of
// the axis round; nil: one a category). It closes when it goes all round;
// Fill fills it, Markers marks the points. A NaN leaves a gap.
func (p *Plot) PolarLine(name string, angles, values []float64) *Series {
	return p.polarSeries(polarLine, name, angles, values)
}

// PolarDots are dots at the angles and the distances
func (p *Plot) PolarDots(name string, angles, values []float64) *Series {
	return p.polarSeries(polarDots, name, angles, values)
}

var compass16 = []string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}

// compassText is a direction in degrees as N, NE... or as degrees
func compassText(deg float64, step float64) string {
	k := math.Mod(deg, 360)
	if k < 0 {
		k += 360
	}
	if j := k / 22.5; math.Abs(j-math.Round(j)) < 1e-6 && (step == 0 || math.Mod(step, 22.5) < 1e-6) {
		return compass16[int(math.Round(j))%16]
	}
	return strconv.FormatFloat(k, 'f', -1, 64) + "°"
}

type polarGeom struct {
	cx, cy, r0, r1 float64
	o              PolarOptions
	sweep          float64
	full           bool
	n              int     // the categories
	alo, ahi       float64 // the axis round
	degrees        bool    // its values are degrees
	rlo, rhi       float64 // the axis out
	log            bool
	rose           bool // the rings of the grid by area: all the series are roses
	anyRose        bool
}

// ang is the angle on the canvas of a place round, 0..1
func (g *polarGeom) ang(t float64) float64 {
	deg := g.o.Start + t*g.sweep
	if g.o.Reverse {
		deg = g.o.Start - t*g.sweep
	}
	return (deg - 90) * math.Pi / 180
}

// catT is the place round of the middle of a category
func (g *polarGeom) catT(k float64) float64 {
	if g.full {
		return k / float64(g.n)
	}
	return (k + 0.5) / float64(g.n)
}

func (g *polarGeom) valT(a float64) float64 {
	if g.ahi == g.alo {
		return 0
	}
	return (a - g.alo) / (g.ahi - g.alo)
}

// rad is the distance from the middle of a value, grown by prog; area:
// of a rose, the area (not the radius) as the value
func (g *polarGeom) rad(v, prog float64, area bool) float64 {
	f := frac(v, g.rlo, g.rhi, g.log)
	if !(f > 0) {
		f = 0
	}
	f = math.Min(f, 1) * prog
	if area {
		return math.Sqrt(g.r0*g.r0 + (g.r1*g.r1-g.r0*g.r0)*f)
	}
	return g.r0 + (g.r1-g.r0)*f
}

func (g *polarGeom) at(a, r float64) (float64, float64) {
	return g.cx + math.Cos(a)*r, g.cy + math.Sin(a)*r
}

func drawPolar(d *chartDraw, _ *Series, left, top, right, bottom float64) {
	p, ch := d.p, d.ch
	g := polarGeom{}
	if d.plot.polar != nil {
		g.o = *d.plot.polar
	}
	g.sweep = g.o.Sweep
	if !(g.sweep > 0) || g.sweep > 360 {
		g.sweep = 360
	}
	g.full = g.sweep >= 359.999
	hole := math.Max(0, math.Min(g.o.Hole, 0.8))
	all := ownSeries[polarKind](d)
	cats := ch.X.Categories
	g.n = len(cats)
	numeric := false
	for _, s := range d.plot.series {
		if k, ok := s.ownData().(polarKind); ok && s.kind == sOwn {
			if s.xs == nil || k == polarBars || k == polarRose {
				g.n = max(g.n, len(s.ys))
			} else {
				numeric = true
			}
		}
	}
	g.alo, g.ahi = 0, 360
	if ch.X.Min != 0 || ch.X.Max != 0 {
		g.alo, g.ahi = ch.X.Min, ch.X.Max
	} else {
		g.degrees = true
	}
	// the radial scale: the stacks' sums, the values
	lo, hi := 0.0, math.Inf(-1)
	sums := map[string][]float64{}
	for _, s := range all {
		k := s.ownData().(polarKind)
		g.anyRose = g.anyRose || k == polarRose
		for i, v := range s.ys {
			if !finite(v) {
				continue
			}
			if (k == polarBars || k == polarRose) && s.stack != "" {
				sm := sums[s.stack]
				for len(sm) <= i {
					sm = append(sm, 0)
				}
				sm[i] += math.Max(0, v)
				sums[s.stack] = sm
				hi = math.Max(hi, sm[i])
				continue
			}
			hi = math.Max(hi, v)
			if k == polarLine || k == polarDots {
				lo = math.Min(lo, v)
			}
		}
	}
	if math.IsInf(hi, -1) {
		hi = 1
	}
	g.rose = g.anyRose
	for _, s := range all {
		if s.ownData().(polarKind) != polarRose {
			g.rose = false // the rings for the radii of the others
		}
	}
	g.log = ch.Y.Log && !g.anyRose
	ya := ch.Y
	ya.Log = g.log
	g.rlo, g.rhi = fitAxis(&ya, lo, hi, true, 4)
	// the labels round: categories, or ticks of the axis round
	type angLabel struct {
		t    float64
		text string
	}
	var labels []angLabel
	var spokes []float64 // where the lines out are, 0..1
	if g.n > 0 && (!numeric || cats != nil) {
		for k := range g.n {
			if k < len(cats) {
				labels = append(labels, angLabel{g.catT(float64(k)), cats[k]})
			}
			spokes = append(spokes, g.catT(float64(k))-0.5/float64(g.n))
		}
		if !g.full {
			spokes = append(spokes, 1)
		}
	} else {
		var ts []float64
		var step float64
		if g.degrees && g.o.Compass {
			step = 45
			for v := 0.0; v < 360; v += step {
				ts = append(ts, v)
			}
		} else {
			ts, step = niceTicks(g.alo, g.ahi, max(4, int(12*g.sweep/360)))
			if g.degrees {
				ts, step = nil, 30
				if g.sweep < 360 {
					step = 15
				}
				for v := 0.0; v <= 360; v += step {
					ts = append(ts, v)
				}
			}
		}
		for _, v := range ts {
			t := g.valT(v)
			if t < -1e-9 || t > 1+1e-9 || g.full && t > 1-1e-9 {
				continue
			}
			text := ""
			switch {
			case ch.X.Format != nil:
				text = ch.X.Format(v)
			case g.degrees && g.o.Compass:
				text = compassText(v, step)
			case g.degrees:
				text = strconv.FormatFloat(v, 'f', -1, 64) + "°"
			default:
				text = numText(v, step, math.Max(math.Abs(g.alo), math.Abs(g.ahi)))
			}
			labels = append(labels, angLabel{t, text})
			spokes = append(spokes, t)
		}
	}
	// the size: the circle's part (and the middle) in the room the labels leave
	bx0, by0, bx1, by1 := 0.0, 0.0, 0.0, 0.0
	for i := 0; i <= 180; i++ {
		x, y := math.Cos(g.ang(float64(i)/180)), math.Sin(g.ang(float64(i)/180))
		bx0, bx1, by0, by1 = math.Min(bx0, x), math.Max(bx1, x), math.Min(by0, y), math.Max(by1, y)
	}
	allLabels := labels
	var lw, lh float64 // the room of the labels round
	fit := func(lw, lh float64) {
		W, H := right-left-2*lw, bottom-top-2*lh
		g.r1 = math.Min(W/(bx1-bx0), H/(by1-by0))
		g.cx = left + lw + (W-g.r1*(bx1-bx0))/2 - bx0*g.r1
		g.cy = top + lh + (H-g.r1*(by1-by0))/2 - by0*g.r1
	}
	size := func() {
		labels = allLabels
		lw = 0
		for _, l := range labels {
			lw = math.Max(lw, d.measure(l.text, 0))
		}
		lw, lh = lw+10, d.lh+8
		fit(lw, lh)
		if g.r1 < 60 && len(labels) > 4 { // small: four labels, a quarter apart
			k := (len(labels) + 3) / 4
			var few []angLabel
			lw = 0
			for i := 0; i < len(labels); i += k {
				few = append(few, labels[i])
				lw = math.Max(lw, d.measure(labels[i].text, 0))
			}
			labels = few
			lw += 10
			fit(lw, lh)
		}
		if g.r1 < 28 && len(labels) > 0 { // smaller: the circle before its labels
			labels = nil
			lw, lh = 4, 4
			fit(lw, lh)
		}
	}
	size()
	// the title of the axis out: in the corner when the circle leaves it room, else above
	if ch.Y.Title != "" {
		tw := d.measure(ch.Y.Title, 0)
		cb := [4]float64{g.cx + bx0*g.r1 - lw, g.cy + by0*g.r1 - lh, g.cx + bx1*g.r1 + lw, g.cy + by1*g.r1 + lh}
		if overlaps(cb, [4]float64{left, top, left + tw, top + d.lh}, 2) {
			d.text(left, top, ch.Y.Title, d.dim, 0)
			top += d.lh + 6
			size()
		} else {
			d.text(left, top, ch.Y.Title, d.dim, 0)
		}
	}
	if g.r1 < 12 {
		return
	}
	g.r1 = math.Floor(g.r1)
	g.r0 = g.r1 * hole
	a0, a1 := g.ang(0), g.ang(1)
	if a1 < a0 {
		a0, a1 = a1, a0
	}
	ring := func(r float64, col color.NRGBA) {
		if g.full {
			p.StrokeCircle(g.cx, g.cy, r, -1, col)
		} else {
			p.Arc(g.cx, g.cy, r, a0, a1, -1, col)
		}
	}
	// the grid
	rt, rstep := d.ticksOf(&ya, g.rlo, g.rhi, max(2, min(5, int((g.r1-g.r0)/36))))
	for _, t := range rt {
		if r := g.rad(t, 1, g.rose); r > g.r0+0.5 && r < g.r1-0.5 {
			ring(r, d.grid)
		}
	}
	for _, t := range spokes {
		x0, y0 := g.at(g.ang(t), g.r0)
		x1, y1 := g.at(g.ang(t), g.r1)
		p.Line(x0, y0, x1, y1, -1, d.grid)
	}
	ring(g.r1, d.axis)
	if g.r0 > 0 {
		ring(g.r0, d.axis)
	}
	if !g.full {
		for _, a := range []float64{a0, a1} {
			x0, y0 := g.at(a, g.r0)
			x1, y1 := g.at(a, g.r1)
			p.Line(x0, y0, x1, y1, -1, d.axis)
		}
	}
	// the labels round: as many as have room
	rects := make([][4]float64, len(labels))
	for i, l := range labels {
		a := g.ang(l.t)
		w := d.measure(l.text, 0)
		x, y := g.at(a, g.r1+8)
		c, s := math.Cos(a), math.Sin(a)
		switch {
		case c < -0.25:
			x -= w
		case c < 0.25:
			x -= w / 2
		}
		switch {
		case s < -0.5:
			y -= d.lh
		case s < 0.5:
			y -= d.lh / 2
		}
		rects[i] = [4]float64{x, y, x + w, y + d.lh}
	}
	every := 1
	for ; every < len(labels); every++ {
		clash := false
		for i := 0; i < len(labels) && !clash; i += every {
			for j := i + every; j < len(labels); j += every {
				if overlaps(rects[i], rects[j], 3) {
					clash = true
					break
				}
			}
		}
		if !clash {
			break
		}
	}
	for i := 0; i < len(labels); i += every {
		x := math.Max(left, math.Min(rects[i][0], right-(rects[i][2]-rects[i][0])))
		d.text(x, rects[i][1], labels[i].text, d.dim, 0)
	}
	// the series: bars and wedges, then lines and dots
	slot, slots := map[*Series]int{}, 0
	stackSlot := map[string]int{}
	for _, s := range all {
		if k := s.ownData().(polarKind); k == polarBars || k == polarRose {
			if s.stack != "" {
				if j, ok := stackSlot[s.stack]; ok {
					slot[s] = j
					continue
				}
				stackSlot[s.stack] = slots
			}
			slot[s] = slots
			slots++
		}
	}
	base := map[string][]float64{}
	for _, s := range all {
		k := s.ownData().(polarKind)
		if k != polarBars && k != polarRose {
			continue
		}
		col := d.colorOf(s)
		band := 1.0
		if k == polarBars {
			band = 0.72
		}
		hov, hovOn := d.hovered(s)
		for i, v := range s.ys {
			if !finite(v) || v <= 0 && s.stack != "" {
				continue
			}
			b0 := g.rlo
			if s.stack != "" {
				bs := base[s.stack]
				for len(bs) <= i {
					bs = append(bs, 0)
				}
				b0 = bs[i]
				bs[i] += v
				base[s.stack] = bs
			}
			t0 := g.catT(float64(i)) - band/2/float64(g.n) + float64(slot[s])*band/float64(g.n)/float64(slots)
			t1 := t0 + band/float64(g.n)/float64(slots)
			area := k == polarRose
			ra, rb := g.rad(math.Max(b0, g.rlo), d.prog, area), g.rad(b0+v, d.prog, area)
			if s.stack == "" {
				ra, rb = g.rad(g.rlo, d.prog, area), g.rad(v, d.prog, area)
			}
			if b0 > 0 {
				ra += 1 // the surface between the stacked wedges
			}
			on := hovOn && hov.index == i
			if on {
				rb += 3
			}
			if rb-ra < 0.5 {
				continue
			}
			th0, th1 := g.ang(t0), g.ang(t1)
			if th1 < th0 {
				th0, th1 = th1, th0
			}
			d.wedge(g.cx, g.cy, ra, rb, th0, th1, col)
			head := strconv.Itoa(i + 1)
			if i < len(cats) {
				head = cats[i]
			}
			d.hits = append(d.hits, chartHit{series: s.name, index: i, slice: true, cx: g.cx, cy: g.cy, r0: ra, r1: rb,
				a0: th0, a1: th1, text: valueText(&ch.Y, v), head: head, col: col})
			if s.values && d.prog >= 1 { // inside its outer end, if it fits
				d.polarValue(valueText(&ch.Y, v), ra, rb, th0, th1, &g, onFill(col))
			}
		}
	}
	for _, s := range all {
		k := s.ownData().(polarKind)
		if k != polarLine && k != polarDots {
			continue
		}
		col := d.colorOf(s)
		var pts []float64 // x, y; NaN: a gap
		closed := s.xs == nil && g.full
		if s.xs != nil && len(s.xs) > 1 && g.full {
			span := (s.xs[len(s.xs)-1] - s.xs[0]) / (g.ahi - g.alo)
			closed = span*float64(len(s.xs))/float64(len(s.xs)-1) > 0.999
		}
		for i, v := range s.ys {
			t := 0.0
			switch {
			case s.xs == nil:
				t = g.catT(float64(i))
			case i < len(s.xs) && finite(s.xs[i]):
				t = g.valT(s.xs[i])
			default:
				v = math.NaN()
			}
			if !finite(v) {
				pts = append(pts, math.NaN(), math.NaN())
				closed = false
				continue
			}
			x, y := g.at(g.ang(t), g.rad(v, d.prog, false))
			pts = append(pts, x, y)
			head := ""
			switch {
			case s.xs == nil && i < len(cats):
				head = cats[i]
			case s.xs == nil:
				head = strconv.Itoa(i + 1)
			case ch.X.Format != nil:
				head = ch.X.Format(s.xs[i])
			case g.degrees && g.o.Compass:
				head = compassText(s.xs[i], 0)
			case g.degrees:
				head = valueText(nil, s.xs[i]) + "°"
			default:
				head = valueText(nil, s.xs[i])
			}
			d.hits = append(d.hits, chartHit{series: s.name, index: i, x: x, y: y, text: valueText(&ch.Y, v), head: head, col: col})
		}
		if k == polarLine {
			var t Path
			open := true
			for i := 0; i+1 < len(pts); i += 2 {
				if math.IsNaN(pts[i]) {
					open = true
					continue
				}
				if open {
					t.MoveTo(pts[i], pts[i+1])
					open = false
				} else {
					t.LineTo(pts[i], pts[i+1])
				}
			}
			if closed {
				t.Close()
				if s.fill {
					fc := col
					fc.A = 40
					p.Fill(&t, fc)
				}
			}
			p.Stroke(&t, Stroke{Width: -s.width, Dash: dashOf(s)}, col)
		}
		if k == polarDots || s.markers {
			r := math.Max(2, math.Min(3.5, g.r1/30))
			if k == polarDots {
				r = math.Max(2.5, math.Min(4, g.r1/25))
			}
			for i := 0; i+1 < len(pts); i += 2 {
				if !math.IsNaN(pts[i]) {
					p.Circle(pts[i], pts[i+1], r+1.5, d.surf)
					p.Circle(pts[i], pts[i+1], r, col)
				}
			}
		}
	}
	// the values out, along a line between the wedges, over them
	ra := g.ang(0)
	switch { // all round: between two spokes, clear of their lines
	case g.full && g.n > 0 && !numeric:
		ra = g.ang(-0.5 / float64(g.n))
	case g.full && len(spokes) >= 2:
		ra = g.ang((spokes[1] - spokes[0]) / 2)
	}
	big := math.Max(math.Abs(g.rlo), math.Abs(g.rhi))
	var done [][4]float64
	for _, t := range rt {
		r := g.rad(t, 1, g.rose)
		if r < g.r0+2 && g.r0 == 0 || r < g.r0-0.5 || r > g.r1+0.5 {
			continue
		}
		s := numText(t, rstep, big)
		switch {
		case ch.Y.Format != nil:
			s = ch.Y.Format(t)
		case g.log:
			s = numText(t, t, t)
		}
		w := d.measure(s, 0)
		x, y := g.at(ra, r)
		x, y = x-w/2, y-d.lh/2
		if !g.full { // beside the edge, out of the way
			c, sn := math.Cos(ra), math.Sin(ra)
			if math.Abs(sn) > math.Abs(c) { // an edge up or down: the labels at its side
				x += w/2 + 4
				if g.o.Reverse == (sn < 0) {
					x -= w + 8
				}
			} else {
				y += d.lh/2 + 3
			}
		}
		rc := [4]float64{x - 3, y, x + w + 3, y + d.lh}
		clash := false
		for _, o := range done {
			clash = clash || overlaps(rc, o, 1)
		}
		if clash {
			continue
		}
		done = append(done, rc)
		bg := d.surf // over the rings, the spokes, the marks: on the surface
		bg.A = 240
		p.Rect(x-3, y+1, w+6, d.lh-2, 3, bg)
		d.text(x, y, s, d.dim, 0)
	}
}

// polarValue writes a value inside the outer end of a bar from ra to rb
// between the angles th0, th1: across, in the chart's font or a smaller
// one, where the box of its letters fits in the wedge
func (d *chartDraw) polarValue(txt string, ra, rb, th0, th1 float64, g *polarGeom, col color.NRGBA) {
	m := (th0 + th1) / 2
	c, sn := math.Abs(math.Cos(m)), math.Abs(math.Sin(m))
	for _, fs := range []float64{d.fs, math.Max(9, d.fs*0.85)} {
		w, lh := d.p.MeasureText(txt, 0, fs)
		h := fs * 0.78 // the height of the digits, not of the line
		along, across := c*w+sn*h, sn*w+c*h
		// the box's side nearest the middle must be in the wedge
		rc := rb - 4 - along/2
		if rc-along/2 < ra+2 || 2*(rc-along/2)*math.Sin(math.Min(th1-th0, math.Pi)/2) < across+2 {
			continue
		}
		x, y := g.at(m, rc)
		d.p.TextStyle(x-w/2, y-lh/2, txt, col, 0, fs)
		return
	}
}

func dashOf(s *Series) []float64 {
	if s.dashed {
		return []float64{6, 4}
	}
	return nil
}

// wedge fills the part of a ring from r0 to r1 between the angles, with a
// pixel of the surface at its sides
func (d *chartDraw) wedge(cx, cy, r0, r1, a0, a1 float64, col color.NRGBA) {
	const gap = 1.0
	var t Path
	o0, o1 := a0+gap/r1, a1-gap/r1
	if o1 <= o0 {
		o0, o1 = (a0+a1)/2-0.0005, (a0+a1)/2+0.0005
	}
	t.Arc(cx, cy, r1, o0, o1)
	if r0 > 2 {
		i0, i1 := a0+gap/r0, a1-gap/r0
		if i1 <= i0 {
			m := (a0 + a1) / 2
			t.LineTo(cx+math.Cos(m)*r0, cy+math.Sin(m)*r0)
		} else {
			t.Arc(cx, cy, r0, i1, i0)
		}
	} else {
		m := (a0 + a1) / 2
		off := gap / math.Max(math.Sin((a1-a0)/2), 0.05) // where the sides' gaps meet
		t.LineTo(cx+math.Cos(m)*math.Min(off, r1/2), cy+math.Sin(m)*math.Min(off, r1/2))
	}
	t.Close()
	d.p.Fill(&t, col)
}
