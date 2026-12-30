package ui

import (
	"math"
	"slices"
	"strconv"
	"sync"
)

// Kinds of a plot with axes beyond the first: lollipops, dumbbells and
// violins, drawn through seriesOwn. Like bars they stand at the categories
// 0, 1, 2... of X, and go across with Chart.Horizontal.

// catExtent takes in the categories 0..n-1 with half a step about each
func catExtent(n int) func(s *Series, addX func(float64), addY func(float64)) {
	return func(s *Series, addX func(float64), addY func(float64)) {
		if n > 0 {
			addX(-0.5)
			addX(float64(n) - 0.5)
		}
		for _, v := range s.ys {
			addY(v)
		}
		for _, v := range s.lo {
			addY(v)
		}
	}
}

// ownSlot is where the series stands among the shown ones of its kind that
// share the categories, and how many there are
func (d *chartDraw) ownSlot(s *Series) (int, int) {
	k, n := 0, 0
	for _, o := range d.plot.series {
		if o.kind == sOwn && o.own.data == s.own.data && d.shown(o) && o.pane == s.pane {
			if o == s {
				k = n
			}
			n++
		}
	}
	return k, max(n, 1)
}

// slotOffset is the offset of the k-th of n marks across a category, in
// pixels: side by side, at most w apart
func (d *chartDraw) slotOffset(k, n int, w float64) float64 {
	band := math.Abs(d.g.px(1) - d.g.px(0))
	step := math.Min(w, band*0.8/float64(n))
	return (float64(k) - float64(n-1)/2) * step
}

// at is the point of the values moved across its category by off pixels
func (d *chartDraw) at(x, y float64, y2 bool, off float64) (float64, float64) {
	px, py := d.g.pt(x, y, y2)
	if d.g.horiz {
		return px, py + off
	}
	return px + off, py
}

type lollipopKind struct{}
type dumbbellKind struct{}
type violinKind struct{}

// Lollipop is a thin stem from 0 to each value with a dot at its end: bars
// with less ink, for many categories
func (p *Plot) Lollipop(name string, values []float64) *Series {
	s := &Series{kind: sOwn, name: name, xs: seq(len(values)), ys: values}
	s.own = &seriesOwn{extent: catExtent(len(values)), zero: true, data: lollipopKind{}, mark: drawLollipop}
	return p.add(s)
}

// allRoomy tells whether every value of the series fits its band: they
// are written all or none
func (d *chartDraw) allRoomy(s *Series) bool {
	for _, vals := range [][]float64{s.ys, s.lo} {
		for _, v := range vals {
			if !math.IsNaN(v) && !d.roomy(d.valText(s, v)) {
				return false
			}
		}
	}
	return true
}

func drawLollipop(d *chartDraw, s *Series) {
	g, p := &d.g, d.p
	col := d.colorOf(s)
	k, n := d.ownSlot(s)
	off := d.slotOffset(k, n, 18)
	r := 5.0
	if s.msize > 0 {
		r = s.msize
	}
	roomy := d.allRoomy(s)
	for i, v := range s.ys {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		base := math.Max(g.ylo, math.Min(0, g.yhi))
		if g.ylog {
			base = g.ylo
		}
		x0, y0 := d.at(float64(i), base, s.y2, off)
		x1, y1 := d.at(float64(i), v*d.prog+base*(1-d.prog), s.y2, off)
		x0, x1 = d.snap(x0)+0.5/d.c.scale, d.snap(x1)+0.5/d.c.scale
		if g.horiz {
			y0, y1 = d.snap(y0)+0.5/d.c.scale, d.snap(y1)+0.5/d.c.scale
		}
		p.Line(x0, y0, x1, y1, -2, col)
		d.dot(x1, y1, r, s.shape, col, true)
		d.hits = append(d.hits, chartHit{series: s.name, index: i, x: x1, y: y1, text: d.valText(s, v), head: d.xText(float64(i)), col: col})
		if s.values && roomy {
			d.endLabel(s, x1, y1, r, v)
		}
	}
}

// roomy tells whether a category's band holds a value written by its
// mark: its width under a column, a line's height beside a bar across
func (d *chartDraw) roomy(t string) bool {
	band := math.Abs(d.g.px(1) - d.g.px(0))
	if d.g.horiz {
		return band >= d.lh+2
	}
	return band >= d.measure(t, 0)+4
}

// endLabel writes a value beyond the end of a mark at (x, y) of radius r
func (d *chartDraw) endLabel(s *Series, x, y, r, v float64) {
	t := d.valText(s, v)
	if !d.roomy(t) {
		return
	}
	w := d.measure(t, 0)
	switch {
	case d.g.horiz && v < 0:
		d.text(x-r-4-w, y-d.lh/2, t, d.dim, 0)
	case d.g.horiz:
		d.text(x+r+4, y-d.lh/2, t, d.dim, 0)
	case v < 0:
		d.text(x-w/2, y+r+2, t, d.dim, 0)
	default:
		d.text(x-w/2, y-r-d.lh-1, t, d.dim, 0)
	}
}

// Dumbbell joins two values of each category, from[i] and to[i], by a
// line between their dots: before and after, a range, a gap between two
// groups. The dot of from is lighter.
func (p *Plot) Dumbbell(name string, from, to []float64) *Series {
	n := min(len(from), len(to))
	s := &Series{kind: sOwn, name: name, xs: seq(n), lo: from[:n], ys: to[:n]}
	s.own = &seriesOwn{extent: catExtent(n), data: dumbbellKind{}, mark: drawDumbbell}
	return p.add(s)
}

func drawDumbbell(d *chartDraw, s *Series) {
	g, p := &d.g, d.p
	col := d.colorOf(s)
	light := mixed(col, d.surf, 0.45)
	k, n := d.ownSlot(s)
	off := d.slotOffset(k, n, 16)
	r := 5.0
	if s.msize > 0 {
		r = s.msize
	}
	roomy := d.allRoomy(s)
	for i := range s.ys {
		a, b := s.lo[i], s.ys[i]
		if math.IsNaN(a) || math.IsNaN(b) || math.IsInf(a, 0) || math.IsInf(b, 0) {
			continue
		}
		x0, y0 := d.at(float64(i), a, s.y2, off)
		x1, y1 := d.at(float64(i), a+(b-a)*d.prog, s.y2, off)
		p.Line(x0, y0, x1, y1, -3, mixed(col, d.surf, 0.6))
		d.dot(x0, y0, r, s.shape, light, true)
		d.dot(x1, y1, r, s.shape, col, true)
		head := d.xText(float64(i))
		text := d.valText(s, a) + " – " + d.valText(s, b)
		d.hits = append(d.hits,
			chartHit{series: s.name, index: i, x: x0, y: y0, text: text, head: head, col: col},
			chartHit{series: s.name, index: i, x: x1, y: y1, text: text, head: head, col: col})
		if s.values && roomy {
			lo, hi := a, b
			xl, yl, xh, yh := x0, y0, x1, y1
			if b < a {
				lo, hi, xl, yl, xh, yh = b, a, x1, y1, x0, y0
			}
			// the low one below (left), the high one above (right)
			tl, th := d.valText(s, lo), d.valText(s, hi)
			if g.horiz {
				d.text(xl-r-4-d.measure(tl, 0), yl-d.lh/2, tl, d.dim, 0)
				d.text(xh+r+4, yh-d.lh/2, th, d.dim, 0)
			} else {
				d.text(xl-d.measure(tl, 0)/2, yl+r+2, tl, d.dim, 0)
				d.text(xh-d.measure(th, 0)/2, yh-r-d.lh-1, th, d.dim, 0)
			}
		}
	}
}

// Violin shows how each category's values spread: the shape is as wide as
// they are dense (a kernel density), with the box of the quartiles and the
// median inside
func (p *Plot) Violin(name string, data [][]float64) *Series {
	s := &Series{kind: sOwn, name: name, xs: seq(len(data)), boxes: data}
	s.own = &seriesOwn{data: violinKind{}, mark: drawViolin, extent: func(s *Series, addX func(float64), addY func(float64)) {
		if len(s.boxes) > 0 {
			addX(-0.5)
			addX(float64(len(s.boxes)) - 0.5)
		}
		for _, b := range s.boxes {
			if lo, hi, ok := violinSpan(b); ok {
				addY(lo)
				addY(hi)
			}
		}
	}}
	return p.add(s)
}

// cleanSorted is the values that are numbers, in order; kept for values
// the same as before (by a hash of them all: sorting costs more), since
// every pass of a chart asks again
func cleanSorted(vals []float64) []float64 {
	if len(vals) < 2000 {
		return sortClean(vals)
	}
	h := hasher(fnvOffset)
	h.put(uint64(len(vals)))
	for _, x := range vals {
		h.float(x)
	}
	sortedMu.Lock()
	v, ok := sortedKept[uint64(h)]
	sortedMu.Unlock()
	if ok {
		return v
	}
	v = sortClean(vals)
	sortedMu.Lock()
	if len(sortedKept) >= 64 { // the old ones out
		clear(sortedKept)
	}
	sortedKept[uint64(h)] = v
	sortedMu.Unlock()
	return v
}

var (
	sortedMu   sync.Mutex // DrawImage draws on any goroutine
	sortedKept = map[uint64][]float64{}
)

func sortClean(vals []float64) []float64 {
	v := slices.DeleteFunc(slices.Clone(vals), func(x float64) bool { return math.IsNaN(x) || math.IsInf(x, 0) })
	slices.Sort(v)
	return v
}

// bandwidth is Silverman's rule for a kernel over sorted values
func bandwidth(v []float64) float64 {
	n := float64(len(v))
	mean := 0.0
	for _, x := range v {
		mean += x
	}
	mean /= n
	sd := 0.0
	for _, x := range v {
		sd += (x - mean) * (x - mean)
	}
	sd = math.Sqrt(sd / math.Max(n-1, 1))
	q := quartiles(v)
	iqr := q[3] - q[1]
	if iqr > 0 && iqr/1.34 < sd {
		sd = iqr / 1.34
	}
	h := 0.9 * sd * math.Pow(n, -0.2)
	if !(h > 0) {
		h = math.Max(math.Abs(mean)*0.05, 1e-9)
	}
	return h
}

// violinSpan is how far a violin of the values reaches: beyond the
// extremes by two of its bandwidths, where the density is all but gone
func violinSpan(vals []float64) (float64, float64, bool) {
	v := cleanSorted(vals)
	if len(v) == 0 {
		return 0, 0, false
	}
	return spanOf(v, bandwidth(v))
}

// spanOf is violinSpan of values sorted and clean, of the bandwidth h
func spanOf(v []float64, h float64) (float64, float64, bool) {
	return v[0] - 2*h, v[len(v)-1] + 2*h, true
}

// density is the kernel density of the sorted values at n points from lo
// to hi, the largest scaled to 1
func density(v []float64, h, lo, hi float64, n int) []float64 {
	out := make([]float64, n)
	top := 0.0
	for i := range out {
		y := lo + (hi-lo)*float64(i)/float64(n-1)
		// only the values within 4 bandwidths count
		a, _ := slices.BinarySearch(v, y-4*h)
		sum := 0.0
		for k := a; k < len(v) && v[k] <= y+4*h; k++ {
			u := (y - v[k]) / h
			sum += math.Exp(-u * u / 2)
		}
		out[i] = sum
		top = math.Max(top, sum)
	}
	if top > 0 {
		for i := range out {
			out[i] /= top
		}
	}
	return out
}

func drawViolin(d *chartDraw, s *Series) {
	g, p := &d.g, d.p
	col := d.colorOf(s)
	k, n := d.ownSlot(s)
	band := math.Abs(g.px(1) - g.px(0))
	half := math.Min(48, band*0.8/float64(n)) / 2 // the widest half
	off := d.slotOffset(k, n, 2*half+6)
	fill := col
	fill.A = 70
	if s.alpha > 0 {
		fill.A = uint8(s.alpha*255 + 0.5)
	}
	for i, vals := range s.boxes {
		v := cleanSorted(vals) // once: the span, the density, the quartiles of it
		if len(v) == 0 {
			continue
		}
		h := bandwidth(v)
		lo, hi, _ := spanOf(v, h)
		const steps = 64
		dens := density(v, h, lo, hi, steps)
		// the outline: down one side, up the other
		var t Path
		at := func(j int, side float64) (float64, float64) {
			y := lo + (hi-lo)*float64(j)/float64(steps-1)
			x, py := d.at(float64(i), y, s.y2, off)
			w := side * dens[j] * half * d.prog
			if g.horiz {
				return x, py + w
			}
			return x + w, py
		}
		for j := 0; j < steps; j++ {
			x, y := at(j, 1)
			if j == 0 {
				t.MoveTo(x, y)
			} else {
				t.LineTo(x, y)
			}
		}
		for j := steps - 1; j >= 0; j-- {
			t.LineTo(at(j, -1))
		}
		t.Close()
		p.Fill(&t, fill)
		p.Stroke(&t, Stroke{Width: -1.5}, col)
		// the quartiles' box and the median, thin, in the middle
		q := quartiles(v)
		bw := math.Max(3, math.Min(8, half*0.25))
		x1, y1 := d.at(float64(i), q[1], s.y2, off)
		x3, y3 := d.at(float64(i), q[3], s.y2, off)
		xm, ym := d.at(float64(i), q[2], s.y2, off)
		xa, ya := d.at(float64(i), q[0], s.y2, off)
		xb, yb := d.at(float64(i), q[4], s.y2, off)
		p.Line(xa, ya, xb, yb, -1.5, mixed(d.ink, col, 0.5))
		if g.horiz {
			p.Rect(math.Min(x1, x3), y1-bw/2, math.Abs(x3-x1), bw, bw/2, mixed(d.ink, col, 0.35))
		} else {
			p.Rect(x1-bw/2, math.Min(y1, y3), bw, math.Abs(y3-y1), bw/2, mixed(d.ink, col, 0.35))
		}
		p.Circle(xm, ym, bw/2+1.5, d.surf)
		// the hit: the box of the whole shape
		cx, cy := d.at(float64(i), (lo+hi)/2, s.y2, off)
		hx0, hy0, hx1, hy1 := cx-half, math.Min(g.py(lo, s.y2), g.py(hi, s.y2)), cx+half, math.Max(g.py(lo, s.y2), g.py(hi, s.y2))
		if g.horiz {
			hx0, hx1 = math.Min(g.py(lo, s.y2), g.py(hi, s.y2)), math.Max(g.py(lo, s.y2), g.py(hi, s.y2))
			hy0, hy1 = cy-half, cy+half
		}
		d.hits = append(d.hits, chartHit{series: s.name, index: i, rect: true, x0: hx0, y0: hy0, x1: hx1, y1: hy1,
			text: d.valText(s, q[2]) + "  (" + d.valText(s, q[1]) + " – " + d.valText(s, q[3]) + ", " + strconv.Itoa(len(v)) + ")",
			head: d.xText(float64(i)), col: col})
	}
}
