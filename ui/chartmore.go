package ui

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"weak"
)

// What the kinds of charts of the files chart*.go share, and the rarer
// kinds: parallel coordinates, bullets, marimekko, contours

// onFill is the colour of a text on a fill: dark or white, the one of the
// better contrast
func onFill(c color.NRGBA) color.NRGBA {
	return betterInk(c, rgb(0x0B0B0B), rgb(0xFFFFFF))
}

// fitText cuts s with "…" to be at most w wide; "" if not even a letter fits
func (d *chartDraw) fitText(s string, w float64, style FontStyle) string {
	if d.measure(s, style) <= w {
		return s
	}
	r := []rune(s)
	for n := len(r) - 1; n > 0; n-- {
		t := string(r[:n]) + "…"
		if d.measure(t, style) <= w {
			return t
		}
	}
	return ""
}

// hovered is the hit under the pointer in the last picture, if it is of the
// series
func (d *chartDraw) hovered(s *Series) (chartHit, bool) {
	st := d.st
	if st.hover < 0 || st.hover >= len(st.hits) || st.hits[st.hover].series != s.name {
		return chartHit{}, false
	}
	return st.hits[st.hover], true
}

// ownSeries are the series whose own data is a T, the shown ones
func ownSeries[T any](d *chartDraw) []*Series {
	var out []*Series
	for _, s := range d.plot.series {
		if s.kind == sOwn {
			if _, ok := s.ownData().(T); ok && d.shown(s) {
				out = append(out, s)
			}
		}
	}
	return out
}

// haloText writes a text on a box of the surface, readable over lines
func (d *chartDraw) haloText(x, y float64, s string, col color.NRGBA) {
	w := d.measure(s, 0)
	bg := d.surf
	bg.A = 225
	d.p.Rect(x-3, y, w+6, d.lh, 3, bg)
	d.text(x, y, s, col, 0)
}

// smallText writes a text a bit smaller than the chart's
func (d *chartDraw) smallText(x, y float64, s string, col color.NRGBA) float64 {
	fs := math.Max(9, d.fs*0.85)
	d.p.TextStyle(x, y, s, col, 0, fs)
	w, _ := d.p.MeasureText(s, 0, fs)
	return w
}

func (d *chartDraw) smallMeasure(s string) (float64, float64) {
	return d.p.MeasureText(s, 0, math.Max(9, d.fs*0.85))
}

func overlaps(a, b [4]float64, m float64) bool {
	return a[0] < b[2]+m && b[0] < a[2]+m && a[1] < b[3]+m && b[1] < a[3]+m
}

// lineRamp is the colour of a share 0..1 for lines and dots: middle tones
// from blue to orange, seen on a light and a dark surface alike
func lineRamp(f float64) color.NRGBA {
	ramp := []uint32{0x3B6FD6, 0x7A5BD0, 0xB4479F, 0xE0566A, 0xF08A3C}
	if !(f > 0) {
		f = 0
	}
	f = math.Min(1, f) * float64(len(ramp)-1)
	i := min(int(f), len(ramp)-2)
	return mixColor(rgb(ramp[i]), rgb(ramp[i+1]), f-float64(i))
}

// rampOf is the colour of a share 0..1 on the colours given, else on the
// theme's sequential scale
func rampOf(cols []color.NRGBA, f float64, dark bool) color.NRGBA {
	if len(cols) == 0 {
		return sequential(f, dark)
	}
	if len(cols) == 1 {
		return cols[0]
	}
	if !(f > 0) {
		f = 0
	}
	f = math.Min(1, f) * float64(len(cols)-1)
	i := min(int(f), len(cols)-2)
	return mixColor(cols[i], cols[i+1], f-float64(i))
}

// --- Parallel coordinates ---------------------------------------------------------------

// ParallelOptions sets up parallel coordinates
type ParallelOptions struct {
	Names []string // of the records, for the tooltip
	// Color is the axis whose values colour the lines, from blue (little)
	// to orange (much); "": the series' colour
	Color string
}

type parallelData struct {
	axes []string
	rows [][]float64
	o    ParallelOptions
}

// Parallel draws records of several numbers as lines across axes side by
// side, one an axis (a dimension); the series with the same axes share
// them, each in its colour. The pointer on a line shows its record.
func (p *Plot) Parallel(name string, axes []string, records [][]float64, o ParallelOptions) *Series {
	s := p.add(&Series{kind: sOwn, name: name, cells: records, labels: o.Names})
	s.own = &seriesOwn{area: drawParallel, data: &parallelData{axes, records, o}}
	return s
}

func drawParallel(d *chartDraw, _ *Series, left, top, right, bottom float64) {
	p := d.p
	all := ownSeries[*parallelData](d)
	var axes []string
	var by *parallelData // the series coloured by an axis
	for _, s := range d.plot.series {
		if pd, ok := s.ownData().(*parallelData); ok && s.kind == sOwn {
			if len(pd.axes) > len(axes) {
				axes = pd.axes
			}
			if pd.o.Color != "" && by == nil {
				by = pd
			}
		}
	}
	n := len(axes)
	if n < 2 {
		return
	}
	// the ranges of the axes
	lo, hi := make([]float64, n), make([]float64, n)
	for k := range n {
		lo[k], hi[k] = math.Inf(1), math.Inf(-1)
	}
	for _, s := range all {
		for _, r := range s.ownData().(*parallelData).rows {
			for k, v := range r[:min(len(r), n)] {
				if finite(v) {
					lo[k], hi[k] = math.Min(lo[k], v), math.Max(hi[k], v)
				}
			}
		}
	}
	colorAxis := -1
	if by != nil {
		for k, a := range axes {
			if a == by.o.Color {
				colorAxis = k
			}
		}
	}
	if colorAxis >= 0 { // the scale of the colour, at the bottom
		k := colorAxis
		bottom -= d.lh
		a, b := valueText(nil, lo[k]), valueText(nil, hi[k])
		if math.IsInf(lo[k], 1) {
			a, b = "", ""
		}
		bw := math.Min(120, (right-left)/4)
		x := right - d.measure(b, 0) - 6 - bw
		for j := range 24 {
			p.Rect(x+float64(j)*bw/24, bottom+d.lh/2-4, bw/24+0.5, 8, 0, lineRamp(float64(j)/23))
		}
		d.text(x+bw+6, bottom, b, d.dim, 0)
		x -= d.measure(a, 0) + 6
		d.text(x, bottom, a, d.dim, 0)
		name := d.fitText(axes[k], x-8-left, 0)
		d.text(x-8-d.measure(name, 0), bottom, name, d.dim, 0)
		bottom -= 8
	}
	y0 := top + d.lh + 8 // the names of the axes above
	y1 := bottom - 4
	if y1-y0 < 30 {
		return
	}
	nt := max(2, int((y1-y0)/48))
	ticks := make([][]float64, n)
	steps := make([]float64, n)
	for k := range n {
		if math.IsInf(lo[k], 1) {
			lo[k], hi[k] = 0, 1
		}
		whole := true // all its values whole numbers (years, counts): whole steps
		for _, s := range all {
			for _, r := range s.ownData().(*parallelData).rows {
				if k < len(r) && finite(r[k]) && r[k] != math.Trunc(r[k]) {
					whole = false
				}
			}
		}
		a := Axis{}
		lo[k], hi[k] = fitAxis(&a, lo[k], hi[k], false, nt)
		ticks[k], steps[k] = niceTicks(lo[k], hi[k], nt)
		if st := steps[k]; whole && st != math.Trunc(st) {
			st = wholeStep(st)
			lo[k], hi[k] = math.Floor(lo[k]/st)*st, math.Ceil(hi[k]/st)*st
			ticks[k], steps[k] = nil, st
			for v := lo[k]; v <= hi[k]+st/2; v += st {
				ticks[k] = append(ticks[k], v)
			}
		}
	}
	label := func(k int, t float64) string {
		return numText(t, steps[k], math.Max(math.Abs(lo[k]), math.Abs(hi[k])))
	}
	// the axes' places: room for the values of the first and the names
	w0 := 0.0
	for _, t := range ticks[0] {
		w0 = math.Max(w0, d.measure(label(0, t), 0))
	}
	x0 := left + math.Max(w0+10, math.Min(d.measure(axes[0], Bold), 120)/2)
	x1 := right - math.Min(d.measure(axes[n-1], Bold), 120)/2
	if x1-x0 < float64(n)*12 {
		return
	}
	gap := (x1 - x0) / float64(n-1)
	ax := func(k int) float64 { return math.Round(x0+float64(k)*gap) + 0.5 }
	ay := func(k int, v float64) float64 { return y1 - frac(v, lo[k], hi[k], false)*(y1-y0) }
	colorOf := func(s *Series, r []float64) color.NRGBA {
		if colorAxis >= 0 && s.ownData().(*parallelData).o.Color != "" && colorAxis < len(r) && finite(r[colorAxis]) {
			k := colorAxis
			return lineRamp(frac(r[k], lo[k], hi[k], false))
		}
		return d.colorOf(s)
	}
	// the lines; the one under the pointer last, strong, the others faint
	hov, hovS := -1, (*Series)(nil)
	for _, s := range all {
		if h, ok := d.hovered(s); ok {
			hov, hovS = h.index, s
		}
	}
	count := 0
	for _, s := range all {
		count += len(s.ownData().(*parallelData).rows)
	}
	alpha := math.Max(60, math.Min(230, 230*math.Sqrt(30/math.Max(1, float64(count)))))
	if hov >= 0 {
		alpha = math.Max(30, alpha*0.45)
	}
	// a line's points; NaN: a gap
	points := func(r []float64) []float64 {
		var xy []float64
		for k := range n {
			if k >= len(r) || !finite(r[k]) {
				xy = append(xy, math.NaN(), math.NaN())
				continue
			}
			xy = append(xy, ax(k), y1-(y1-ay(k, r[k]))*d.prog)
		}
		return xy
	}
	line := func(p *Painter, xy []float64, col color.NRGBA, w float64) {
		from := 0
		for i := 0; i <= len(xy); i += 2 {
			if i == len(xy) || math.IsNaN(xy[i]) {
				if i-from >= 4 {
					p.Polyline(w, col, xy[from:i]...)
				}
				from = i + 2
			}
		}
	}
	// the faint lines are drawn again only when what they show changes:
	// the pointer moving over them draws only the strong one
	key := fnvMix(0, float64(n), alpha, d.prog, y0, y1, x0, x1, float64(colorAxis))
	for _, s := range all {
		c := d.colorOf(s)
		key = fnvMix(key, float64(len(s.ownData().(*parallelData).rows)), float64(uint32(c.R)<<24|uint32(c.G)<<16|uint32(c.B)<<8|uint32(c.A)))
		for _, r := range s.ownData().(*parallelData).rows {
			key = fnvMix(key, r...)
		}
	}
	for k := range n {
		key = fnvMix(key, lo[k], hi[k])
	}
	p.Layer(key, func(lp *Painter) {
		for _, s := range all {
			for _, r := range s.ownData().(*parallelData).rows {
				c := colorOf(s, r)
				c.A = uint8(alpha)
				line(lp, points(r), c, -1.2)
			}
		}
	})
	// the places of the pointer: along the segments
	for _, s := range all {
		for i, r := range s.ownData().(*parallelData).rows {
			xy := points(r)
			h := d.parallelHit(s, i, r, axes, 0, 0, colorOf(s, r))
			for k := 0; k+1 < len(xy); k += 2 {
				x, y := xy[k], xy[k+1]
				if math.IsNaN(x) {
					continue
				}
				if k >= 2 && !math.IsNaN(xy[k-2]) {
					px, py := xy[k-2], xy[k-1]
					steps := max(1, int(gap/10))
					for j := 1; j < steps; j++ {
						f := float64(j) / float64(steps)
						h.x, h.y = px+(x-px)*f, py+(y-py)*f
						d.hits = append(d.hits, h)
					}
				}
				h.x, h.y = x, y
				d.hits = append(d.hits, h)
			}
		}
	}
	if hov >= 0 {
		if r := hovS.ownData().(*parallelData).rows; hov < len(r) {
			col := colorOf(hovS, r[hov])
			xy := points(r[hov])
			line(p, xy, d.surf, -5)
			line(p, xy, col, -2.5)
		}
	}
	// the axes, their names and values over the lines
	for k := range n {
		x := ax(k)
		p.Line(x, y0, x, y1, -1, d.axis)
		name := d.fitText(axes[k], math.Max(gap-8, 30), Bold)
		w := d.measure(name, Bold)
		p.TextStyle(math.Max(left, math.Min(x-w/2, right-w)), top, name, d.ink, Bold, d.fs)
		last := math.Inf(1)
		for _, t := range ticks[k] {
			y := ay(k, t)
			if last-y < d.lh+2 {
				continue
			}
			last = y
			s := label(k, t)
			p.Line(x-3, y, x, y, -1, d.axis)
			d.haloText(x-6-d.measure(s, 0), math.Max(y0-d.lh/2, math.Min(y-d.lh/2, y1-d.lh/2)), s, d.dim)
		}
	}
	if hov >= 0 { // its values on the axes
		if rows := hovS.ownData().(*parallelData).rows; hov < len(rows) {
			r := rows[hov]
			col := colorOf(hovS, r)
			for k := range n {
				if k < len(r) && finite(r[k]) {
					y := ay(k, r[k])
					p.Circle(ax(k), y, 5, d.surf)
					p.Circle(ax(k), y, 3.5, col)
				}
			}
		}
	}
}

// wholeStep is a step of whole numbers near st: 1, 2, 5, 10, 20...
func wholeStep(st float64) float64 {
	w := 1.0
	for w < st*0.75 {
		switch m := w / math.Pow(10, math.Floor(math.Log10(w)+1e-9)); {
		case m < 1.5:
			w *= 2
		case m < 3:
			w = w / 2 * 5
		default:
			w *= 2
		}
	}
	return w
}

// fnvMix mixes numbers into a hash h: the key of a layer
func fnvMix(h uint64, vs ...float64) uint64 {
	if h == 0 {
		h = 14695981039346656037
	}
	for _, v := range vs {
		h ^= math.Float64bits(v)
		h *= 1099511628211
		h ^= h >> 29
	}
	return h
}

func (d *chartDraw) parallelHit(s *Series, i int, r []float64, axes []string, x, y float64, col color.NRGBA) chartHit {
	pd := s.ownData().(*parallelData)
	head := "#" + strconv.Itoa(i+1)
	if i < len(pd.o.Names) {
		head = pd.o.Names[i]
	}
	if s.name != "" {
		head += " · " + s.name
	}
	h := chartHit{series: s.name, index: i, x: x, y: y, head: head, col: col}
	for k, a := range axes {
		v := math.NaN()
		if k < len(r) {
			v = r[k]
		}
		h.more = append(h.more, [2]string{valueText(nil, v), a})
	}
	return h
}

// --- Bullets -------------------------------------------------------------------------------

// Bullet is a row of a bullet chart: a value as a bar, over bands of how
// good it is, with a mark of the target
type Bullet struct {
	Name     string
	Note     string // under the name: the unit, the period
	Value    float64
	Target   float64   // the mark of the goal; 0: none
	Ranges   []float64 // the ends of the bands, from the worst (the darkest) up
	Min, Max float64   // the scale; both 0: from 0 to the largest of the row
	Format   func(v float64) string
}

type bulletData struct{ items []Bullet }

// Bullets are bullet charts, a row each: the value as a bar, the target
// as a line across it, the bands of the ranges behind, darker the worse
func (p *Plot) Bullets(name string, items []Bullet) *Series {
	s := p.add(&Series{kind: sOwn, name: name})
	for _, b := range items {
		s.labels = append(s.labels, b.Name)
		s.ys = append(s.ys, b.Value)
	}
	s.own = &seriesOwn{area: drawBullets, data: &bulletData{items}, legend: func(*chartDraw, *Series) []legendEntry { return nil }}
	return s
}

func drawBullets(d *chartDraw, s *Series, left, top, right, bottom float64) {
	p := d.p
	items := s.ownData().(*bulletData).items
	if len(items) == 0 {
		return
	}
	text := func(b *Bullet, v float64) string {
		if !finite(v) { // no number to write
			return "—"
		}
		if b.Format != nil {
			return b.Format(v)
		}
		return valueText(&d.ch.Y, v)
	}
	// the columns: the names, the bullets, the values
	nameW, valW := 0.0, 0.0
	for i := range items {
		b := &items[i]
		nameW = math.Max(nameW, math.Max(d.measure(b.Name, Bold), d.measure(b.Note, 0)))
		valW = math.Max(valW, d.measure(text(b, b.Value), Bold))
	}
	nameW = math.Min(nameW, (right-left)*0.3)
	x0, x1 := left+nameW+12, right-valW-10
	if x1-x0 < 40 {
		return
	}
	rowH := math.Min(64, (bottom-top)/float64(len(items)))
	if rowH < 6 {
		return
	}
	_, sh := d.smallMeasure("0")
	scale := rowH >= 2*d.lh+12 // room for the values of the scale under it
	band := math.Min(28, rowH*0.7)
	if scale {
		band = math.Min(28, rowH-sh-18)
	}
	notes := rowH >= 2*d.lh+4
	col := d.colorOf(s)
	hov, hovOn := d.hovered(s)
	for i := range items {
		b := &items[i]
		ry := top + float64(i)*rowH
		by := math.Round(ry + (rowH-band)/2)
		if scale {
			by = math.Round(ry + (rowH-band-d.lh)/2)
		}
		// the scale
		num := func(v float64) float64 { // what is not a number is not on the scale
			if finite(v) {
				return v
			}
			return 0
		}
		lo, hi := num(b.Min), num(b.Max)
		if lo == 0 && hi == 0 {
			hi = math.Max(num(b.Value), num(b.Target))
			lo = math.Min(0, num(b.Value))
			a := Axis{}
			lo, hi = fitAxis(&a, lo, hi, true, max(2, int((x1-x0)/120)))
			if k := len(b.Ranges); k > 0 && finite(b.Ranges[k-1]) && b.Ranges[k-1] >= math.Max(num(b.Value), num(b.Target)) {
				hi = b.Ranges[k-1] // the bands fill the scale
			}
		}
		if !(hi > lo) {
			hi = lo + 1
		}
		px := func(v float64) float64 {
			return x0 + math.Max(0, math.Min(1, (v-lo)/(hi-lo)))*(x1-x0)
		}
		// the name and the note, at the right of their column
		ny := by + band/2 - d.lh/2
		if notes && b.Note != "" {
			ny = math.Max(ry, by+band/2-d.lh)
		}
		name := d.fitText(b.Name, nameW, Bold)
		p.TextStyle(x0-12-d.measure(name, Bold), ny, name, d.ink, Bold, d.fs)
		if notes && b.Note != "" {
			note := d.fitText(b.Note, nameW, 0)
			d.text(x0-12-d.measure(note, 0), ny+d.lh, note, d.dim, 0)
		}
		// the bands, darker the worse
		from := lo
		n := len(b.Ranges)
		for k, r := range b.Ranges {
			shade := 0.26 - 0.18*float64(k)/math.Max(1, float64(n-1))
			if n == 1 {
				shade = 0.14
			}
			p.Rect(px(from), by, px(r)-px(from), band, 0, mixed(d.ink, d.surf, shade))
			from = r
		}
		if from < hi {
			p.Rect(px(from), by, px(hi)-px(from), band, 0, mixed(d.ink, d.surf, 0.05))
		}
		// the value, the target
		vh := math.Max(3, math.Round(band/3))
		v0, v1 := px(math.Max(lo, math.Min(0, hi))), px(lo+(b.Value-lo)*d.prog)
		if finite(b.Value) {
			p.Rect(math.Min(v0, v1), by+(band-vh)/2, math.Abs(v1-v0), vh, 0, col)
		}
		if b.Target != 0 {
			tx := math.Round(px(b.Target))
			p.Rect(tx-1.5, by+band*0.12, 3, band*0.76, 1, d.ink)
		}
		if hovOn && hov.index == i {
			p.StrokeRect(x0-2, by-2, x1-x0+4, band+4, 3, -1, d.axis)
		}
		vt := text(b, b.Value)
		p.TextStyle(x1+10, by+band/2-d.lh/2, vt, d.ink, Bold, d.fs)
		if scale {
			ts, step := niceTicks(lo, hi, max(2, int((x1-x0)/120)))
			big := math.Max(math.Abs(lo), math.Abs(hi))
			last := math.Inf(-1)
			for _, t := range ts {
				x := math.Round(px(t)) + 0.5
				l := numText(t, step, big)
				if b.Format != nil && t != 0 { // zero is 0 in any unit: not $0K
					l = b.Format(t)
				}
				w, _ := d.smallMeasure(l)
				lx := math.Max(x0, math.Min(x-w/2, x1-w))
				if lx < last+6 {
					continue
				}
				last = lx + w
				p.Line(x, by+band, x, by+band+3, -1, d.axis)
				d.smallText(lx, by+band+4, l, d.dim)
			}
		}
		h := chartHit{series: s.name, index: i, rect: true, x0: x0, y0: by, x1: x1, y1: by + band, text: vt, head: b.Name, col: col}
		if b.Target != 0 {
			h.more = append(h.more, [2]string{text(b, b.Target), texts.Target})
		}
		d.hits = append(d.hits, h)
	}
}

// --- Marimekko ------------------------------------------------------------------------------

type mekkoData struct {
	segments []string
	values   [][]float64
}

// Marimekko is bars as wide as their totals, each split into the shares
// of the segments: values[column][segment], the columns named by
// X.Categories (the markets), the segments by segments (the makers). The
// legend hides a segment.
func (p *Plot) Marimekko(segments []string, values [][]float64) *Series {
	s := p.add(&Series{kind: sOwn, cells: values, labels: segments})
	s.own = &seriesOwn{area: drawMekko, data: &mekkoData{segments, values}, legend: func(d *chartDraw, s *Series) []legendEntry {
		var out []legendEntry
		for k, name := range segments {
			out = append(out, legendEntry{name: name, col: d.series(k), shown: !d.ch.hidden[name]})
		}
		return out
	}}
	return s
}

func drawMekko(d *chartDraw, s *Series, left, top, right, bottom float64) {
	p, ch := d.p, d.ch
	md := s.ownData().(*mekkoData)
	part := func(c, k int) float64 {
		if k < len(md.segments) && ch.hidden[md.segments[k]] || c >= len(md.values) || k >= len(md.values[c]) {
			return 0
		}
		if v := md.values[c][k]; finite(v) && v > 0 {
			return v
		}
		return 0
	}
	nseg := len(md.segments)
	for _, r := range md.values {
		nseg = max(nseg, len(r))
	}
	totals := make([]float64, len(md.values))
	all := 0.0
	for c := range md.values {
		for k := range nseg {
			totals[c] += part(c, k)
		}
		all += totals[c]
	}
	if all <= 0 {
		return
	}
	pct := func(v float64) string { return strconv.FormatFloat(v*100, 'f', 0, 64) + "%" }
	yw := d.measure("100%", 0) + 8
	x0, x1 := left+yw, right-2
	y0, y1 := top, bottom-2*d.lh-10
	if x1-x0 < 40 || y1-y0 < 30 {
		return
	}
	step := 0.25
	for step < 1 && step*(y1-y0) < d.lh+4 {
		step *= 2
	}
	for f := 0.0; f <= 1; f += step {
		y := math.Round(y1-f*(y1-y0)) + 0.5
		t := pct(f)
		d.text(x0-8-d.measure(t, 0), y-d.lh/2, t, d.dim, 0)
	}
	hov, hovOn := d.hovered(s)
	x := x0
	lastEnd := math.Inf(-1)
	for c := range md.values {
		w := totals[c] / all * (x1 - x0)
		if totals[c] <= 0 {
			continue
		}
		y := y1
		for k := range nseg {
			v := part(c, k)
			if v <= 0 {
				continue
			}
			h := v / totals[c] * (y1 - y0) * d.prog
			col := d.series(k)
			// the surface between the parts: a pixel on each side
			p.Rect(x+1, y-h+1, math.Max(1, w-2), math.Max(1, h-2), 0, col)
			name := ""
			if k < len(md.segments) {
				name = md.segments[k]
			}
			head := name
			if c < len(ch.X.Categories) {
				head = ch.X.Categories[c] + " · " + name
			}
			d.hits = append(d.hits, chartHit{series: s.name, index: c*nseg + k, rect: true, x0: x, y0: y - h, x1: x + w, y1: y,
				text: valueText(&ch.Y, v) + "  (" + pct(v/totals[c]) + ")", head: head, col: col})
			if hovOn && hov.index == c*nseg+k {
				p.StrokeRect(x+1, y-h+1, math.Max(1, w-2), math.Max(1, h-2), 0, -2, d.ink)
			}
			if t := pct(v / totals[c]); d.prog >= 1 && d.measure(t, 0)+8 <= w && h >= d.lh+4 {
				label := t
				if n := name + " " + t; d.measure(n, 0)+8 <= w && h >= d.lh+4 {
					label = n
				}
				d.text(x+6, y-h+4, label, onFill(col), 0)
			}
			y -= h
		}
		// the column's name and its share of all, under it
		if c < len(ch.X.Categories) {
			name := ch.X.Categories[c]
			share := pct(totals[c] / all)
			nw, sw := d.measure(name, 0), d.measure(share, 0)
			cw := math.Max(nw, sw)
			if mid := math.Max(left+cw/2, math.Min(x+w/2, right-cw/2)); mid-cw/2 >= lastEnd+6 {
				d.text(mid-nw/2, y1+6, name, d.ink, 0)
				d.text(mid-sw/2, y1+6+d.lh, share, d.dim, 0)
				lastEnd = mid + cw/2
			}
		}
		x += w
	}
}

// --- Contours ------------------------------------------------------------------------------

type contourData struct {
	xs, ys []float64
	z      [][]float64
	levels int
}

// Contour draws a grid of values, z[row][col] at (xs[col], ys[row]), as
// bands of colour between levels with lines along them: heights, a
// density. xs, ys nil: 0, 1, 2...; levels: about so many steps (0: 8). It
// goes in a plot with axes, which zoom; the legend hides a band.
func (p *Plot) Contour(name string, xs, ys []float64, z [][]float64, levels int) *Series {
	cols := 0
	for _, r := range z {
		cols = max(cols, len(r))
	}
	if xs == nil {
		xs = seq(cols)
	}
	if ys == nil {
		ys = seq(len(z))
	}
	if levels <= 0 {
		levels = 8
	}
	cd := &contourData{xs, ys, z, levels}
	s := p.add(&Series{kind: sOwn, name: name, cells: z})
	s.own = &seriesOwn{mark: drawContour, data: cd, order: -1,
		extent: func(s *Series, addX, addY func(float64)) {
			for _, v := range cd.xs {
				addX(v)
			}
			for _, v := range cd.ys {
				addY(v)
			}
		},
		legend: func(d *chartDraw, s *Series) []legendEntry {
			var out []legendEntry
			lv, lo, hi := cd.bands()
			for k := 0; k+1 < len(lv); k++ {
				name := contourBand(lv, k)
				out = append(out, legendEntry{name: name, col: sequential(frac((lv[k]+lv[k+1])/2, lo, hi, false), d.p.Theme().Dark),
					shown: !d.ch.hidden[name]})
			}
			return out
		}}
	return s
}

// bands are the levels from below the least value to above the most
func (cd *contourData) bands() (lv []float64, lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, r := range cd.z {
		for _, v := range r {
			if finite(v) {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
	}
	if math.IsInf(lo, 1) {
		return nil, 0, 1
	}
	if hi == lo {
		hi = lo + 1
	}
	ts, step := niceTicks(lo, hi, cd.levels)
	if len(ts) == 0 || !(step > 0) {
		return []float64{lo, hi}, lo, hi
	}
	if ts[0] > lo {
		ts = append([]float64{ts[0] - step}, ts...)
	}
	if ts[len(ts)-1] < hi {
		ts = append(ts, ts[len(ts)-1]+step)
	}
	ts = slices.DeleteFunc(ts, func(v float64) bool { return !finite(v) }) // beyond the floats
	if len(ts) < 2 {
		return []float64{lo, hi}, lo, hi
	}
	return ts, ts[0], ts[len(ts)-1]
}

func contourBand(lv []float64, k int) string {
	_, step := niceTicks(lv[0], lv[len(lv)-1], len(lv)-1)
	big := math.Max(math.Abs(lv[0]), math.Abs(lv[len(lv)-1]))
	return numText(lv[k], step, big) + "–" + numText(lv[k+1], step, big)
}

// at is the value at the place (fx, fy) of the grid, between its nodes
func (cd *contourData) at(fx, fy float64) float64 {
	i, j := int(math.Floor(fx)), int(math.Floor(fy))
	if fx < 0 || fy < 0 || j >= len(cd.z) || i >= len(cd.xs) {
		return math.NaN()
	}
	i1, j1 := min(i+1, len(cd.xs)-1), min(j+1, len(cd.z)-1)
	v := func(j, i int) float64 {
		if i < len(cd.z[j]) {
			return cd.z[j][i]
		}
		return math.NaN()
	}
	tx, ty := fx-float64(i), fy-float64(j)
	a := v(j, i)*(1-tx) + v(j, i1)*tx
	b := v(j1, i)*(1-tx) + v(j1, i1)*tx
	return a*(1-ty) + b*ty
}

// place is the place of a value among sorted nodes, fractional; -1 beyond
func place(ns []float64, v float64) float64 {
	n := len(ns)
	if n == 0 || !(v >= ns[0]) || v > ns[n-1] {
		if n == 1 && v == ns[0] {
			return 0
		}
		return -1
	}
	k, _ := slices.BinarySearch(ns, v)
	if k == 0 {
		return 0
	}
	return float64(k-1) + (v-ns[k-1])/(ns[k]-ns[k-1])
}

type contourKey struct {
	data       uint64 // a hash of xs, ys, z and the levels: data changed in place
	rows, cols int
	w, h       int
	view       [4]float64
	dark       bool
	hidden     string
}

type contourPic struct {
	key contourKey
	img *image.RGBA
}

// contourID is a contour of a chart: two in one chart keep a picture each
type contourID struct {
	ch     weak.Pointer[Chart]
	series string
}

// contourPics keep the last picture of each contour: the same one is not
// drawn again while the pointer moves over it
var (
	contourMu    sync.Mutex
	contourPics  = map[contourID]*contourPic{}
	contourDraws int // since the last sweep of the charts gone
)

// hash is a hash of the values of the contour
func (cd *contourData) hash() uint64 {
	var h hasher
	h.put(uint64(cd.levels))
	h.put(uint64(len(cd.xs)))
	for _, v := range cd.xs {
		h.float(v)
	}
	h.put(uint64(len(cd.ys)))
	for _, v := range cd.ys {
		h.float(v)
	}
	h.put(uint64(len(cd.z)))
	for _, r := range cd.z {
		h.put(uint64(len(r)))
		for _, v := range r {
			h.float(v)
		}
	}
	return uint64(h)
}

func drawContour(d *chartDraw, s *Series) {
	p, g := d.p, &d.g
	cd := s.ownData().(*contourData)
	if len(cd.z) == 0 || len(cd.xs) == 0 || g.horiz || !slices.IsSorted(cd.xs) || !slices.IsSorted(cd.ys) {
		return
	}
	lv, lo, hi := cd.bands()
	if len(lv) < 2 {
		return
	}
	dark := p.Theme().Dark
	hidden := ""
	for k := 0; k+1 < len(lv); k++ {
		if d.ch.hidden[contourBand(lv, k)] {
			hidden += strconv.Itoa(k) + ","
		}
	}
	// the bands as a picture, a pixel each two
	px0, py0 := math.Max(g.x0, g.px(cd.xs[0])), math.Max(g.y0, math.Min(g.py(cd.ys[0], s.y2), g.py(cd.ys[len(cd.ys)-1], s.y2)))
	px1, py1 := math.Min(g.x1, g.px(cd.xs[len(cd.xs)-1])), math.Min(g.y1, math.Max(g.py(cd.ys[0], s.y2), g.py(cd.ys[len(cd.ys)-1], s.y2)))
	if g.xinv {
		px0, px1 = math.Max(g.x0, g.px(cd.xs[len(cd.xs)-1])), math.Min(g.x1, g.px(cd.xs[0]))
	}
	if px1-px0 < 2 || py1-py0 < 2 {
		return
	}
	iw, ih := max(1, int((px1-px0)/2)), max(1, int((py1-py0)/2))
	key := contourKey{cd.hash(), len(cd.z), len(cd.xs), iw, ih, [4]float64{px0, py0, g.xlo, g.xhi + g.ylo*3 + g.yhi*7}, dark, hidden}
	id := contourID{weak.Make(d.ch), s.name}
	contourMu.Lock()
	defer contourMu.Unlock()
	if contourDraws++; contourDraws >= 256 || len(contourPics) > 64 && contourDraws >= 16 {
		contourDraws = 0
		for k := range contourPics { // the charts gone
			if k.ch.Value() == nil {
				delete(contourPics, k)
			}
		}
	}
	pic := contourPics[id]
	if pic == nil || pic.key != key {
		img := image.NewRGBA(image.Rect(0, 0, iw, ih))
		for y := range ih {
			vy := g.toY(py0 + (float64(y)+0.5)*(py1-py0)/float64(ih))
			fy := place(cd.ys, vy)
			for x := range iw {
				fx := place(cd.xs, g.toX(px0+(float64(x)+0.5)*(px1-px0)/float64(iw)))
				v := cd.at(fx, fy)
				if fx < 0 || fy < 0 || !finite(v) {
					continue
				}
				k := 0
				for k+2 < len(lv) && v >= lv[k+1] {
					k++
				}
				if strings.Contains(","+hidden, ","+strconv.Itoa(k)+",") {
					continue
				}
				c := sequential(frac((lv[k]+lv[k+1])/2, lo, hi, false), dark)
				o := img.PixOffset(x, y)
				img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c.R, c.G, c.B, 255
			}
		}
		pic = &contourPic{key, img}
		contourPics[id] = pic
	}
	p.Save()
	p.Clip(g.x0, g.y0, g.x1-g.x0, g.y1-g.y0)
	p.Image(pic.img, px0, py0, px1-px0, py1-py0)
	// the lines along the levels: marching squares
	lc := mixed(d.ink, d.surf, 0.45)
	lc.A = 150
	// the places of the nodes, once: the levels' lines go through them all
	nx, ny := make([]float64, len(cd.xs)), make([]float64, len(cd.ys))
	for i, x := range cd.xs {
		nx[i] = g.px(x)
	}
	for j, y := range cd.ys {
		ny[j] = g.py(y, s.y2)
	}
	node := func(j, i int) (float64, float64, float64) {
		v := math.NaN()
		if i < len(cd.z[j]) {
			v = cd.z[j][i]
		}
		if g.horiz {
			return ny[j], nx[i], v
		}
		return nx[i], ny[j], v
	}
	for _, l := range lv[1 : len(lv)-1] {
		for j := 0; j+1 < len(cd.z) && j+1 < len(cd.ys); j++ {
			for i := 0; i+1 < len(cd.xs); i++ {
				var c [4][3]float64
				c[0][0], c[0][1], c[0][2] = node(j, i)
				c[1][0], c[1][1], c[1][2] = node(j, i+1)
				c[2][0], c[2][1], c[2][2] = node(j+1, i+1)
				c[3][0], c[3][1], c[3][2] = node(j+1, i)
				var pts []float64
				for e := range 4 {
					a, b := c[e], c[(e+1)%4]
					if !finite(a[2]) || !finite(b[2]) {
						pts = nil
						break
					}
					if (a[2] < l) != (b[2] < l) {
						t := (l - a[2]) / (b[2] - a[2])
						pts = append(pts, a[0]+(b[0]-a[0])*t, a[1]+(b[1]-a[1])*t)
					}
				}
				switch len(pts) {
				case 4:
					p.Line(pts[0], pts[1], pts[2], pts[3], -1, lc)
				case 8: // a saddle: by the middle's value
					if m := (c[0][2] + c[1][2] + c[2][2] + c[3][2]) / 4; (m < l) == (c[0][2] < l) {
						p.Line(pts[0], pts[1], pts[6], pts[7], -1, lc)
						p.Line(pts[2], pts[3], pts[4], pts[5], -1, lc)
					} else {
						p.Line(pts[0], pts[1], pts[2], pts[3], -1, lc)
						p.Line(pts[4], pts[5], pts[6], pts[7], -1, lc)
					}
				}
			}
		}
	}
	p.Restore()
	// the nodes for the pointer, a few hundred at most
	stepJ := max(1, len(cd.z)/24)
	stepI := max(1, len(cd.xs)/32)
	for j := 0; j < len(cd.z) && j < len(cd.ys); j += stepJ {
		for i := 0; i < len(cd.xs); i += stepI {
			x, y, v := node(j, i)
			if !finite(v) || !finite(x) || !finite(y) || x < g.x0 || x > g.x1 || y < g.y0 || y > g.y1 {
				continue
			}
			head := axisText(&d.ch.X, cd.xs[i], 0) + ", " + axisText(&d.ch.Y, cd.ys[j], 0)
			d.hits = append(d.hits, chartHit{series: s.name, index: j*len(cd.xs) + i, x: x, y: y, text: valueText(nil, v), head: head,
				col: sequential(frac(v, lo, hi, false), dark)})
		}
	}
}
