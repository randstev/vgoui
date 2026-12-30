package ui

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The picture of a chart. The marks follow a few fixed rules: lines 2
// pixels, bars at most 24 pixels thick with a rounded end and 2 pixels of
// the surface between them, dots with a ring of the surface, fills light,
// grid lines thin and quiet; the text in the text's colours, never in a
// series' own.

// chartGeom maps the values to the plot
type chartGeom struct {
	x0, y0, x1, y1     float64 // the plot
	xlo, xhi, ylo, yhi float64 // what it shows
	y2lo, y2hi         float64
	xlog, ylog, y2log  bool
	xinv, yinv         bool
	horiz              bool
	xidx               []float64 // Gapless: the xs of all the series, sorted; X is placed by their order
	xax                *Axis     // the chart's X, which xidx is of
	xia, xib           float64   // the places of xlo and xhi among xidx
	xhint              int       // where in xidx the last x was: a series is drawn in its order
}

// setX sets what X shows
func (g *chartGeom) setX(lo, hi float64) {
	g.xlo, g.xhi = lo, hi
	if g.xidx != nil {
		g.xia, g.xib = idxOf(g.xidx, lo), idxOf(g.xidx, hi)
	}
}

// xfrac is the part of the way along X of a value
func (g *chartGeom) xfrac(x float64) float64 {
	if g.xidx != nil {
		if g.xib == g.xia {
			return 0.5
		}
		return (g.idx(x) - g.xia) / (g.xib - g.xia)
	}
	return frac(x, g.xlo, g.xhi, g.xlog)
}

// idx is idxOf(g.xidx, x), found at once for an x of xidx next to the last:
// the bars of thousands of candles are placed one after another
func (g *chartGeom) idx(x float64) float64 {
	xs := g.xidx
	for _, k := range [...]int{g.xhint + 1, g.xhint} {
		if k >= 0 && k < len(xs) && xs[k] == x {
			g.xhint = k
			return float64(k) // what idxOf gives for xs[k]
		}
	}
	f := idxOf(xs, x)
	if k := int(f); f >= 0 && k < len(xs) {
		g.xhint = k
	}
	return f
}

// tfs are the scale's transform of an axis and its inverse
func (g *chartGeom) tfs(a *Axis) (func(float64) float64, func(float64) float64) {
	if a == g.xax && g.xidx != nil {
		xs := g.xidx
		return func(v float64) float64 { return idxOf(xs, v) }, func(v float64) float64 { return idxTo(xs, v) }
	}
	return func(v float64) float64 { return tf(v, a.Log) }, func(v float64) float64 { return itf(v, a.Log) }
}

func tf(v float64, log bool) float64 {
	if log {
		if v <= 0 {
			return -300
		}
		return math.Log10(v)
	}
	return v
}

func itf(v float64, log bool) float64 {
	if log {
		return math.Pow(10, v)
	}
	return v
}

func frac(v, lo, hi float64, log bool) float64 {
	a, b := tf(lo, log), tf(hi, log)
	if b == a {
		return 0.5
	}
	if math.IsInf(b-a, 0) { // wider than the floats: in halves
		return (tf(v, log)/2 - a/2) / (b/2 - a/2)
	}
	return (tf(v, log) - a) / (b - a)
}

// px is where a value of X lies along its axis
func (g *chartGeom) px(x float64) float64 {
	t := g.xfrac(x)
	if g.xinv {
		t = 1 - t
	}
	if g.horiz {
		return g.y0 + t*(g.y1-g.y0)
	}
	return g.x0 + t*(g.x1-g.x0)
}

// py is where a value of Y lies along its axis
func (g *chartGeom) py(y float64, y2 bool) float64 {
	lo, hi, log := g.ylo, g.yhi, g.ylog
	if y2 {
		lo, hi, log = g.y2lo, g.y2hi, g.y2log
	}
	t := frac(y, lo, hi, log)
	if g.yinv {
		t = 1 - t
	}
	if g.horiz {
		return g.x0 + t*(g.x1-g.x0)
	}
	return g.y1 - t*(g.y1-g.y0)
}

// pt is the point of the values on the canvas
func (g *chartGeom) pt(x, y float64, y2 bool) (float64, float64) {
	if g.horiz {
		return g.py(y, y2), g.px(x)
	}
	return g.px(x), g.py(y, y2)
}

func (g *chartGeom) toX(px float64) float64 {
	if g.x1 <= g.x0 {
		return 0
	}
	t := (px - g.x0) / (g.x1 - g.x0)
	if g.xinv {
		t = 1 - t
	}
	if g.xidx != nil {
		return idxTo(g.xidx, g.xia+t*(g.xib-g.xia))
	}
	a, b := tf(g.xlo, g.xlog), tf(g.xhi, g.xlog)
	return itf(a+t*(b-a), g.xlog)
}

func (g *chartGeom) toY(py float64) float64 {
	if g.y1 <= g.y0 {
		return 0
	}
	t := (g.y1 - py) / (g.y1 - g.y0)
	if g.yinv {
		t = 1 - t
	}
	a, b := tf(g.ylo, g.ylog), tf(g.yhi, g.ylog)
	return itf(a+t*(b-a), g.ylog)
}

// pan moves the view of an axis by a part of it
func (g *chartGeom) pan(a *Axis, lo, hi, by float64, inv bool) {
	if inv {
		by = -by
	}
	fw, bw := g.tfs(a)
	x, y := fw(lo), fw(hi)
	d := (y - x) * by
	a.SetView(bw(x+d), bw(y+d))
}

func (g *chartGeom) panY(ch *Chart, lo, hi, by float64) {
	g.pan(&ch.Y, lo, hi, by, ch.Y.Inverse)
}

// zoom makes the view of an axis k times as wide about the value at
func (g *chartGeom) zoom(a *Axis, lo, hi, at, k float64) {
	fw, bw := g.tfs(a)
	x, y, c := fw(lo), fw(hi), fw(at)
	if !(y > x) {
		return
	}
	nx, ny := c-(c-x)*k, c+(y-c)*k
	if ny-nx < 1e-9*math.Max(1, math.Abs(c)) {
		return
	}
	if a == g.xax && g.xidx != nil && ny-nx < 2 { // two bars at least
		return
	}
	a.SetView(bw(nx), bw(ny))
}

// chartHit is a mark the pointer can rest on
type chartHit struct {
	series string
	index  int
	x, y   float64 // a point's centre
	rect   bool    // or a box
	x0, y0 float64
	x1, y1 float64
	slice  bool // or a slice of a pie
	cx, cy float64
	r0, r1 float64
	a0, a1 float64
	text   string // what the tooltip says: the value
	head   string // and above it: where
	col    color.NRGBA
	node   *ChartNode  // ChartResult.Node
	act    func()      // run when it is clicked (a treemap's drill-down)
	more   [][2]string // more rows of the tooltip: a value and its name
}

func nearestHit(hits []chartHit, x, y float64) int {
	best, bd := -1, 24.0
	box := -1 // a box under the pointer: unless a point is right there
	for i := len(hits) - 1; i >= 0; i-- {
		h := &hits[i]
		switch {
		case h.rect:
			if box < 0 && x >= h.x0-2 && x <= h.x1+2 && y >= h.y0-2 && y <= h.y1+2 {
				box = i
			}
		case h.slice:
			dx, dy := x-h.cx, y-h.cy
			r := math.Hypot(dx, dy)
			a := math.Atan2(dy, dx)
			for a < h.a0 {
				a += 2 * math.Pi
			}
			if r >= h.r0 && r <= h.r1+4 && a <= h.a1 {
				return i
			}
		default:
			if d := math.Hypot(x-h.x, y-h.y); d < bd {
				best, bd = i, d
			}
		}
	}
	if box >= 0 && !(best >= 0 && bd < 10) {
		return box
	}
	return best
}

type legendItem struct {
	name           string
	x0, y0, x1, y1 float64
}

// chartDraw draws a chart once
type chartDraw struct {
	c        *Ctx
	p        *Painter
	ch       *Chart
	plot     *Plot
	st       *chartState
	prog     float64
	w, h     float64
	g        chartGeom
	hits     []chartHit
	box      bool
	boxX0    float64
	boxY0    float64
	boxX1    float64
	boxY1    float64
	fs       float64 // the theme's font size
	lh       float64
	ink      color.NRGBA
	dim      color.NRGBA
	grid     color.NRGBA
	axis     color.NRGBA
	surf     color.NRGBA
	legend   []legendItem
	sums     map[int]map[string]*stackSum // of the stacks of each pane, once a drawing
	valLen   float64                      // the length of the value axis, about
	crossLen float64                      // and of the axis across it
	areaTops map[string]*stackTops        // of the stacks of areas, as they are drawn
	late     []func()                     // drawn after all the series: the values written by bars
	turn     float64                      // the height the categories of X take aslant, 0 across
	turnLen  float64                      // and how long one may be
	tags     []finTag                     // the labels of the last values on the scales
	steps    []float64                    // the steps of the panes' scales
	// paneLegends: each pane has its series' names in its corner
	paneLegends bool
	// exts: what each series takes, once a drawing (ranges asks it of all
	// the series and again of a pane's); extView: the view they are of
	exts    map[extKey]seriesExt
	extView [3]float64
}

type extKey struct {
	s     *Series
	xOnly bool // its X alone: a series overlaid at the foot of its plot
}

// seriesExt is what a series takes: its X, its values on Y (or Y2)
type seriesExt struct {
	xlo, xhi, ylo, yhi float64
	zero               bool // its scale takes 0: bars, areas
}

func (e *seriesExt) addX(v float64) {
	if v >= -math.MaxFloat64 && v <= math.MaxFloat64 { // not NaN, not ±Inf
		if v < e.xlo {
			e.xlo = v
		}
		if v > e.xhi {
			e.xhi = v
		}
	}
}

func (e *seriesExt) addY(v float64) {
	if v >= -math.MaxFloat64 && v <= math.MaxFloat64 {
		if v < e.ylo {
			e.ylo = v
		}
		if v > e.yhi {
			e.yhi = v
		}
	}
}

func (d *chartDraw) colorOf(s *Series) color.NRGBA {
	if s.col.A != 0 {
		return s.col
	}
	return d.series(s.slot)
}

// series is the colour of the i-th series: of the chart's palette, or the
// theme's
func (d *chartDraw) series(i int) color.NRGBA {
	if n := len(d.ch.Palette); n > 0 {
		return d.ch.Palette[i%n]
	}
	return d.p.Theme().Series(i)
}

// valText writes a value of the series: by its Format, or its axis'
func (d *chartDraw) valText(s *Series, v float64) string {
	if s.format != nil && !math.IsNaN(v) {
		return s.format(v)
	}
	return valueText(d.yAxisOf(s), v)
}

func (d *chartDraw) shown(s *Series) bool { return !d.ch.hidden[s.name] || s.name == "" }

func (d *chartDraw) text(x, y float64, s string, col color.NRGBA, style FontStyle) float64 {
	d.p.TextStyle(x, y, s, col, style, d.fs)
	w, _ := d.p.MeasureText(s, style, d.fs)
	return w
}

func (d *chartDraw) measure(s string, style FontStyle) float64 {
	w, _ := d.p.MeasureText(s, style, d.fs)
	return w
}

func (d *chartDraw) draw() {
	p, th := d.p, d.p.Theme()
	if d.ch.Horizontal { // one scale of the values, along the bottom: OnY2 is on it
		for _, s := range d.plot.series {
			s.y2 = false
		}
	}
	d.fs = th.FontSize
	_, d.lh = p.MeasureText("Ag", 0, d.fs)
	d.ink, d.dim, d.surf = th.Text, th.DimText, th.Field
	d.st.panes = d.st.panes[:0]
	d.grid = mixed(th.Text, th.Field, 0.09)
	d.axis = mixed(th.Text, th.Field, 0.24)
	p.Rect(0, 0, d.w, d.h, th.Radius, d.surf)
	if d.w < 40 || d.h < 30 {
		return
	}
	pad := 12.0
	top, bottom, left, right := pad, d.h-pad, pad, d.w-pad
	if d.ch.Title != "" { // cut short with … where the chart is narrower
		title := d.ch.Title
		if w, _ := p.MeasureText(title, Bold, d.fs*1.15); w > right-left {
			r := []rune(title)
			for n := len(r) - 1; n > 0; n-- {
				title = strings.TrimRight(string(r[:n]), " ,.:;") + "…"
				if w, _ := p.MeasureText(title, Bold, d.fs*1.15); w <= right-left {
					break
				}
			}
		}
		p.TextStyle(left, top, title, d.ink, Bold, d.fs*1.15)
		_, h := p.MeasureText(title, Bold, d.fs*1.15)
		top += h + 2
	}
	// the legend
	items := d.legendItems()
	where := d.ch.Legend
	if where == LegendAuto {
		where = LegendNone
		if len(d.plot.panes) > 0 && !d.ch.Horizontal && d.plot.cartesian() {
			d.paneLegends = true // in the corner of each pane
		} else if len(items) >= 2 {
			where = LegendTop
			if (d.plot.polar != nil || d.has(sRadar)) && d.w > 1.4*d.h { // a circle: its height is its size
				where = LegendRight
			}
		}
	}
	// a low chart keeps its room for the plot: without the subtitle, the
	// caption, then the legend above or below it
	minPlot := 5 * d.lh
	legH := 0.0
	if where == LegendTop || where == LegendBottom {
		legH = d.legendHeight(items, right-left) + 8
	}
	room := bottom - top - 6 - legH
	subtitle, caption := d.ch.Subtitle != "", d.ch.Caption != ""
	if subtitle && room-d.lh-2 < minPlot {
		subtitle = false
	}
	if subtitle {
		room -= d.lh + 2
	}
	if caption && room-d.lh-4 < minPlot {
		caption = false
	}
	if caption {
		room -= d.lh + 4
	}
	if legH > 0 && room < minPlot {
		where = LegendNone
		if d.has(sPie) && d.w >= 320 { // a pie's slices are told by it: beside, then
			where = LegendRight
		}
	}
	if subtitle {
		d.text(left, top, d.fitText(d.ch.Subtitle, right-left, 0), d.dim, 0)
		top += d.lh + 2
	}
	if caption {
		bottom -= d.lh
		d.text(left, bottom, d.fitText(d.ch.Caption, right-left, Italic), d.dim, Italic)
		bottom -= 4
	}
	if top > pad {
		top += 6
	}
	switch where {
	case LegendTop:
		top = d.drawLegend(items, left, top, right, false, bottom) + 8
	case LegendBottom:
		h := d.legendHeight(items, right-left)
		d.drawLegend(items, left, bottom-h, right, false, bottom)
		bottom -= h + 8
	case LegendRight:
		wmax := 0.0
		for _, it := range items {
			wmax = math.Max(wmax, d.measure(it.name, 0)+24)
		}
		wmax = math.Min(wmax, d.w/3)
		d.drawLegend(items, right-wmax, top, right, true, bottom)
		right -= wmax + 12
	}
	d.st.legend = d.legend
	pl := d.plot
	switch {
	case d.ownArea() != nil:
		s := d.ownArea()
		s.own.area(d, s, left, top, right, bottom)
	case d.has(sPie):
		d.drawPie(left, top, right, bottom)
	case d.has(sGauge):
		d.drawGauge(left, top, right, bottom)
	case d.has(sRadar):
		d.drawRadar(left, top, right, bottom)
	case d.has(sHeat):
		d.drawHeat(left, top, right, bottom)
	case pl.cartesian():
		d.drawCartesian(left, top, right, bottom)
	}
	d.st.legend = d.legend // and the panes'
	// the last hits are read while the next are made: those before them
	// are what the next drawing fills
	d.st.spare, d.st.hits = d.st.hits, d.hits
	d.st.geom = d.g
	d.drawTooltip()
}

// hasStacks tells whether a shown series of the pane is in a Stack
func (d *chartDraw) hasStacks(pane int) bool {
	for _, s := range d.plot.series {
		if s.stack != "" && d.shown(s) && s.pane == pane {
			return true
		}
	}
	return false
}

// ownArea is the series of its own kind that draws the whole plot
func (d *chartDraw) ownArea() *Series {
	for _, s := range d.plot.series {
		if s.kind == sOwn && s.own.area != nil && d.shown(s) {
			return s
		}
	}
	for _, s := range d.plot.series { // all hidden: still the chart's kind
		if s.kind == sOwn && s.own.area != nil {
			return s
		}
	}
	return nil
}

func (d *chartDraw) has(k seriesKind) bool {
	for _, s := range d.plot.series {
		if s.kind == k {
			return true
		}
	}
	return false
}

// --- The legend ---------------------------------------------------------------------------

type legendEntry struct {
	name   string
	col    color.NRGBA
	line   bool
	shown  bool
	marker bool // the shape of its marks over the line, or alone
	shape  MarkerShape
	dashed bool
	glyph  uint8 // of markets: glyphCandle, glyphVolume... (chartfin.go)
}

func (d *chartDraw) legendItems() []legendEntry {
	var out []legendEntry
	for _, s := range d.plot.series {
		switch s.kind {
		case sPie:
			for i, l := range s.labels {
				out = append(out, legendEntry{name: l, col: d.series(i), shown: !d.ch.hidden[l]})
			}
		case sHeat, sGauge:
		case sOwn:
			if s.own.legend != nil {
				out = append(out, s.own.legend(d, s)...)
			} else if s.name != "" {
				out = append(out, legendEntry{name: s.name, col: d.colorOf(s), shown: d.shown(s)})
			}
		default:
			if s.name != "" {
				col := d.colorOf(s)
				var glyph uint8
				if s.kind == sCandles {
					col, _ = d.upDown(s)
					glyph = candleGlyph(s)
				}
				out = append(out, legendEntry{name: s.name, col: col, line: s.kind == sLine || s.kind == sRadar, shown: d.shown(s),
					marker: s.markers && s.kind == sLine || s.kind == sScatter && s.shape != MarkerCircle, shape: s.shape, dashed: s.dashed, glyph: glyph})
			}
		}
	}
	return out
}

func (d *chartDraw) legendHeight(items []legendEntry, w float64) float64 {
	x, rows := 0.0, 1
	for _, it := range items {
		iw := d.measure(it.name, 0) + 34
		if x > 0 && x+iw > w {
			x, rows = 0, rows+1
		}
		x += iw
	}
	return float64(rows) * (d.lh + 6)
}

// drawLegend draws the items in rows (or a column) and returns its bottom
func (d *chartDraw) drawLegend(items []legendEntry, x0, y, x1 float64, column bool, y1 float64) float64 {
	x := x0
	rowH := d.lh + 6
	for i, it := range items {
		// a name wider than the room is cut short; the hit keeps the name
		name := it.name
		if room := x1 - x0 - 20; d.measure(name, 0) > room {
			if name = d.fitText(name, room, 0); name == "" {
				name = "…"
			}
		}
		iw := d.measure(name, 0) + 34
		if !column && x > x0 && x+iw > x1 {
			x, y = x0, y+rowH
		}
		if column && y+2*rowH > y1+6 && i < len(items)-1 { // no room for more: how many there are
			d.text(x+20, y, "+"+strconv.Itoa(len(items)-i), d.dim, 0)
			y += rowH
			break
		}
		cy := y + d.lh/2
		col := it.col
		if !it.shown {
			col = mixed(d.dim, d.surf, 0.35)
		}
		switch {
		case it.line && it.dashed:
			d.p.DashLine(x-1, cy, x+15, cy, 2, 4, col)
			if it.marker {
				d.dot(x+7, cy, 3.5, it.shape, col, true)
			}
		case it.line && it.marker:
			d.p.Line(x-1, cy, x+15, cy, 2, col)
			d.dot(x+7, cy, 3.5, it.shape, col, true)
		case it.marker:
			d.dot(x+7, cy, 4, it.shape, col, false)
		case it.line:
			d.p.Line(x, cy, x+14, cy, 2, col)
		case it.glyph != 0:
			d.legendGlyph(it.glyph, x+2, cy, col)
		default:
			d.p.Rect(x+2, cy-5, 10, 10, 2, col)
		}
		tc := d.ink
		if !it.shown {
			tc = d.dim
		}
		d.text(x+20, y, name, tc, 0)
		d.legend = append(d.legend, legendItem{it.name, x - 2, y - 3, x + iw - 10, y + d.lh + 3})
		if column {
			y += rowH
		} else {
			x += iw
		}
	}
	if column {
		return y
	}
	return y + d.lh
}

// --- Scales ------------------------------------------------------------------------------

// niceTicks are round values from lo to hi, about n of them, and their step
func niceTicks(lo, hi float64, n int) ([]float64, float64) {
	if !(hi > lo) || n < 1 {
		return []float64{lo}, 1
	}
	raw := hi/float64(n) - lo/float64(n)  // not hi-lo: that may be beyond the floats
	if !(raw > 0) || math.IsInf(raw, 0) { // finer than the floats
		return []float64{lo, hi}, hi - lo
	}
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step, best := mag, math.Inf(1)
	for _, m := range []float64{1, 2, 2.5, 5, 10} { // the round step nearest to raw
		if d := math.Abs(math.Log(m * mag / raw)); d < best {
			step, best = m*mag, d
		}
	}
	return stepTicks(lo, hi, step), step
}

// stepTicks are the multiples of step from lo to hi
func stepTicks(lo, hi, step float64) []float64 {
	var ts []float64
	eps := 1e-9 * math.Max(1, math.Abs(lo/step)) // of a step, as the floats tell
	k0 := math.Ceil(lo/step - eps)
	for i := 0; i <= 200; i++ {
		v := (k0 + float64(i)) * step // not a sum of steps: 0.6, not 0.6000000000000001
		if v > hi+step*eps || math.IsInf(v, 0) || math.IsNaN(v) {
			break
		}
		if math.Abs(v) < step*1e-9 {
			v = 0
		}
		if len(ts) > 0 && v <= ts[len(ts)-1] { // a step finer than the floats there
			continue
		}
		ts = append(ts, v)
	}
	return ts
}

func logTicks(lo, hi float64) []float64 {
	var ts []float64
	if lo <= 0 {
		lo = 1e-9
	}
	for e := math.Floor(math.Log10(lo)); e <= math.Ceil(math.Log10(hi)); e++ {
		v := math.Pow(10, e)
		if v >= lo*0.999 && v <= hi*1.001 {
			ts = append(ts, v)
		}
		if len(ts) > 60 {
			break
		}
	}
	return ts
}

var timeSteps = []float64{1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 3 * 3600, 6 * 3600, 12 * 3600,
	86400, 2 * 86400, 7 * 86400, 14 * 86400, 30 * 86400, 91 * 86400, 182 * 86400, 365 * 86400}

// timeTicks are moments from lo to hi on round times
func timeTicks(lo, hi float64, n int) ([]float64, float64) {
	if !(hi > lo) {
		return []float64{lo}, 1
	}
	raw := (hi - lo) / float64(max(n, 1))
	step := timeSteps[len(timeSteps)-1]
	for _, s := range timeSteps {
		if raw <= s {
			step = s
			break
		}
	}
	var ts []float64
	switch {
	case step >= 365*86400:
		years, best := 1, math.Inf(1)
		for _, y := range []int{1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000, 5000} { // the nearest to raw
			if d := math.Abs(math.Log(float64(y) * 365 * 86400 / raw)); d < best {
				years, best = y, d
			}
		}
		t := time.Unix(int64(lo), 0)
		y := t.Year() - t.Year()%years
		for k := 0; k < 200; k++ {
			v := float64(time.Date(y+k*years, 1, 1, 0, 0, 0, 0, time.Local).Unix())
			if v > hi {
				break
			}
			if v >= lo {
				ts = append(ts, v)
			}
		}
	case step >= 30*86400:
		months := int(math.Round(step / (30 * 86400)))
		months = map[bool]int{true: months, false: 1}[months > 0]
		t := time.Unix(int64(lo), 0)
		m := (int(t.Month()) - 1) / months * months
		for k := 0; k < 400; k++ {
			v := float64(time.Date(t.Year(), time.Month(m+1+k*months), 1, 0, 0, 0, 0, time.Local).Unix())
			if v > hi {
				break
			}
			if v >= lo {
				ts = append(ts, v)
			}
		}
	default:
		// whole steps of the local time, as the clocks show it: each tick is
		// the instant of its wall time (a day is not 86400 seconds across a
		// change of the clocks); weeks begin on the texts' first weekday
		_, off := time.Unix(int64(lo), 0).Zone()
		shift := 0.0
		if step == 7*86400 { // 1970-01-01 was a Thursday
			shift = float64((int(texts.FirstDay)-int(time.Thursday)+7)%7) * 86400
		}
		wall := math.Ceil((lo+float64(off)-shift)/step)*step + shift
		for k := 0; len(ts) < 400; k++ {
			w := time.Unix(int64(wall+float64(k)*step), 0).UTC()
			v := float64(time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), 0, time.Local).Unix())
			if v > hi {
				break
			}
			if v >= lo && (len(ts) == 0 || v > ts[len(ts)-1]) {
				ts = append(ts, v)
			}
		}
	}
	return ts, step
}

func timeText(v, step float64) string {
	t := time.Unix(int64(math.Round(v)), 0)
	switch {
	case step >= 365*86400:
		return t.Format("2006")
	case step >= 28*86400:
		if t.Month() == 1 {
			return localTime(t, "Jan 2006")
		}
		return localTime(t, "Jan")
	case step >= 86400:
		return localTime(t, "Jan 2")
	case step >= 60:
		if t.Hour() == 0 && t.Minute() == 0 {
			return localTime(t, "Jan 2")
		}
		return t.Format("15:04")
	}
	return t.Format("15:04:05")
}

// groupDigits writes a whole number with commas between thousands
func groupDigits(s string) string {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, part, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if part != "" {
		out += "." + part
	}
	if neg {
		out = "-" + out
	}
	return out
}

// numText writes a number of a scale: in full under 10 000, short above
// (10K, 1.5M), with as many decimals as the step needs
func numText(v, step, big float64) string {
	if math.Abs(big) >= 1e15 || step > 0 && step < 1e-7 { // beyond 1000T, below 0.0000001: 1e+15, 2.5e-9
		if v == 0 {
			return "0"
		}
		e := math.Floor(math.Log10(step))
		prec := int(math.Floor(math.Log10(math.Abs(v)))-e) + 1 + decimalsOf(step/math.Pow(10, e))
		return strconv.FormatFloat(v, 'g', max(1, min(prec, 17)), 64)
	}
	dec := decimalsOf(step)
	if math.Abs(big) >= 10000 {
		for _, u := range []struct {
			k float64
			s string
		}{{1e12, "T"}, {1e9, "B"}, {1e6, "M"}, {1e3, "K"}} {
			if math.Abs(big) >= u.k {
				if v == 0 {
					return "0" // not 0K
				}
				sd := decimalsOf(step / u.k)
				return strconv.FormatFloat(v/u.k, 'f', min(sd, 3), 64) + u.s
			}
		}
	}
	return groupDigits(strconv.FormatFloat(v, 'f', min(dec, 8), 64))
}

// decimalsOf is how many decimals a step needs
func decimalsOf(step float64) int {
	if !(step > 0) {
		return 0
	}
	for d := 0; d < 8; d++ {
		k := step * math.Pow(10, float64(d))
		if math.Round(k) >= 1 && math.Abs(k-math.Round(k)) < 1e-6*k { // 2e-7 is not 0
			return d
		}
	}
	return 8
}

// valueText writes a value as a tooltip shows it
func valueText(a *Axis, v float64) string {
	if a != nil && a.Format != nil {
		return a.Format(v)
	}
	if math.IsNaN(v) {
		return "—"
	}
	if a := math.Abs(v); math.IsInf(v, 0) || a >= 1e15 || a > 0 && a < 1e-4 {
		return strconv.FormatFloat(v, 'g', 4, 64) // +Inf, 1.5e+20, 3e-07
	}
	dec := 4
	if a := math.Abs(v); a >= 1 {
		dec = max(0, min(4, 3-int(math.Floor(math.Log10(a)))))
	}
	s := strconv.FormatFloat(v, 'f', dec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return groupDigits(s)
}

// axisText writes a value of an axis
func axisText(a *Axis, v, step float64) string {
	switch {
	case a.Format != nil:
		return a.Format(v)
	case a.Categories != nil:
		k := int(math.Round(v))
		if math.Abs(v-float64(k)) < 1e-6 && k >= 0 && k < len(a.Categories) {
			return a.Categories[k]
		}
		return ""
	case a.Time:
		if step == 0 {
			return pointTime(v)
		}
		return timeText(v, step)
	}
	if step == 0 {
		return valueText(nil, v)
	}
	return numText(v, step, 0)
}

// --- The plot with axes ------------------------------------------------------------------

// ranges finds what the series take: those of a pane (-1: all), or one
// series alone; the values only of what is shown of X, unless KeepY
func (d *chartDraw) ranges(pane int, only *Series) (xlo, xhi, ylo, yhi, y2lo, y2hi float64, zero bool) {
	xlo, ylo, y2lo = math.Inf(1), math.Inf(1), math.Inf(1)
	xhi, yhi, y2hi = math.Inf(-1), math.Inf(-1), math.Inf(-1)
	addX := func(v float64) {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			xlo, xhi = math.Min(xlo, v), math.Max(xhi, v)
		}
	}
	vlo, vhi, fit := d.ch.X.view[0], d.ch.X.view[1], d.ch.X.viewOn && !d.ch.KeepY
	if fit && d.ch.X.Categories == nil { // and a bar beyond each end
		m := (vhi - vlo) * 0.02
		vlo, vhi = vlo-m, vhi+m
	}
	addY := func(v float64, y2 bool) {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return
		}
		if y2 {
			y2lo, y2hi = math.Min(y2lo, v), math.Max(y2hi, v)
		} else {
			ylo, yhi = math.Min(ylo, v), math.Max(yhi, v)
		}
	}
	stacks := d.stackSums(pane)
	if only != nil {
		stacks = nil
	}
	for _, s := range d.plot.series {
		if !d.shown(s) || only != nil && s != only {
			continue
		}
		if only == nil && pane >= 0 && s.pane != pane {
			continue
		}
		e := d.seriesExtent(s, only == nil && s.overlay > 0, fit, vlo, vhi)
		addX(e.xlo)
		addX(e.xhi)
		addY(e.ylo, s.y2)
		addY(e.yhi, s.y2)
		zero = zero || e.zero
	}
	for _, st := range stacks {
		for x, v := range st.pos {
			if !fit || x >= vlo && x <= vhi {
				k, off := st.scale(d.ch.Stacking, x)
				addY(d.share(v*k+off), st.y2)
				addY(d.share(st.neg[x]*k+off), st.y2)
			}
		}
		for x, v := range st.neg {
			if !fit || x >= vlo && x <= vhi {
				k, off := st.scale(d.ch.Stacking, x)
				addY(d.share(v*k+off), st.y2)
			}
		}
	}
	for _, m := range d.plot.marks {
		if only != nil || pane >= 0 && m.pane != pane {
			continue
		}
		switch m.kind {
		case 0:
			addY(m.a, false)
		case 3:
			addY(m.a, false)
			addY(m.b, false)
		}
	}
	if n := len(d.ch.X.Categories); n > 0 {
		addX(-0.5)
		addX(float64(n) - 0.5)
	}
	return
}

// seriesExtent is what a series takes (ranges), found once a drawing:
// thousands of candles are not gone through again for their pane. xOnly:
// its X alone (a series overlaid at the foot of its plot).
func (d *chartDraw) seriesExtent(s *Series, xOnly, fit bool, vlo, vhi float64) seriesExt {
	view := [3]float64{vlo, vhi, 0}
	if fit {
		view[2] = 1
	}
	if d.exts == nil || d.extView != view {
		d.exts, d.extView = map[extKey]seriesExt{}, view
	}
	key := extKey{s, xOnly}
	if e, ok := d.exts[key]; ok {
		return e
	}
	e := d.measureSeries(s, xOnly, fit, vlo, vhi)
	d.exts[key] = e
	return e
}

func (d *chartDraw) measureSeries(s *Series, xOnly, fit bool, vlo, vhi float64) seriesExt {
	e := seriesExt{xlo: math.Inf(1), ylo: math.Inf(1), xhi: math.Inf(-1), yhi: math.Inf(-1)}
	if xOnly {
		for _, x := range s.xs {
			e.addX(x)
		}
		return e
	}
	if s.kind == sOwn {
		switch {
		case s.own.points != nil:
			s.own.points(s, func(x, y float64) {
				e.addX(x)
				if !fit || x >= vlo && x <= vhi {
					e.addY(y)
				}
			})
		case s.own.extent != nil:
			s.own.extent(s, e.addX, e.addY)
		}
		e.zero = s.own.zero
		return e
	}
	switch s.kind {
	case sCandles: // half a period beyond the ends
		for _, x := range s.xs {
			e.addX(x)
		}
		a, b := d.xPads(s.xs)
		e.addX(a)
		e.addX(b)
	case sBars, sWaterfall, sBoxes:
		half := 0.5
		if s.lo0 > 0 && s.kind == sBars {
			half = s.lo0 / 2
		}
		for _, x := range s.xs {
			e.addX(x - half)
			e.addX(x + half)
		}
		e.zero = s.kind == sBars || s.kind == sWaterfall
	default:
		for _, x := range s.xs {
			e.addX(x)
		}
	}
	if s.kind == sArea {
		e.zero = true
	}
	shownX := func(i int) bool {
		return !fit || i >= len(s.xs) || s.xs[i] >= vlo && s.xs[i] <= vhi
	}
	switch s.kind {
	case sBoxes:
		for i, b := range s.boxes {
			if shownX(i) {
				for _, v := range b {
					e.addY(v)
				}
			}
		}
	case sWaterfall:
		sum := 0.0
		for i, v := range s.ys {
			sum += v
			if shownX(i) {
				e.addY(sum)
			}
		}
	default:
		for _, vs := range [][]float64{s.ys, s.lo, s.hi} {
			if !fit { // all of them: no test of X for each
				for _, v := range vs {
					e.addY(v)
				}
				continue
			}
			for i, v := range vs {
				if shownX(i) {
					e.addY(v)
				}
			}
		}
	}
	return e
}

// stack is the sums of the series of a stack, at each X
type stackSum struct {
	pos, neg map[float64]float64
	y2       bool
}

// scale is how the values of a stack at x are drawn: times k, from off
func (st *stackSum) scale(mode StackMode, x float64) (k, off float64) {
	switch mode {
	case StackPercent:
		if tot := st.pos[x] - st.neg[x]; tot > 0 {
			return 100 / tot, 0
		}
	case StackCenter:
		return 1, -(st.pos[x] + st.neg[x]) / 2
	}
	return 1, 0
}

// share keeps a sum of shares within ±100%, which the floats' error may
// pass (100.00000000000001 would round the axis up to 125%)
func (d *chartDraw) share(v float64) float64 {
	if d.ch.Stacking == StackPercent {
		return math.Max(-100, math.Min(v, 100))
	}
	return v
}

// stackOf is the sums of the series' stack, nil if it has none
func (d *chartDraw) stackOf(s *Series) *stackSum {
	if s.stack == "" {
		return nil
	}
	return d.stackSums(s.pane)[strconv.Itoa(int(s.kind))+"\x00"+s.stack]
}

func (d *chartDraw) stackSums(pane int) map[string]*stackSum {
	if m, ok := d.sums[pane]; ok {
		return m
	}
	out := map[string]*stackSum{}
	if d.sums == nil {
		d.sums = map[int]map[string]*stackSum{}
	}
	d.sums[pane] = out
	for _, s := range d.plot.series {
		if s.stack == "" || !d.shown(s) || pane >= 0 && s.pane != pane {
			continue
		}
		key := strconv.Itoa(int(s.kind)) + "\x00" + s.stack
		st := out[key]
		if st == nil {
			st = &stackSum{pos: map[float64]float64{}, neg: map[float64]float64{}, y2: s.y2}
			out[key] = st
		}
		for i, x := range s.xs {
			if i < len(s.ys) && !math.IsNaN(s.ys[i]) {
				if s.ys[i] >= 0 {
					st.pos[x] += s.ys[i]
				} else {
					st.neg[x] += s.ys[i]
				}
			}
		}
	}
	return out
}

// fitAxis is the range an axis shows: its view, its Min and Max, or the
// data's, rounded out
func fitAxis(a *Axis, lo, hi float64, zero bool, ticks int) (float64, float64) {
	if a.viewOn {
		return a.view[0], a.view[1]
	}
	if a.Min != 0 || a.Max != 0 {
		return a.Min, a.Max
	}
	if math.IsInf(lo, 1) {
		lo, hi = 0, 1
	}
	if (zero || a.FromZero) && !a.Log {
		lo, hi = math.Min(lo, 0), math.Max(hi, 0)
	}
	if hi == lo {
		if a.Log {
			lo, hi = lo/10, hi*10
		} else {
			lo, hi = lo-1, hi+1
		}
	}
	if a.Log {
		if !(hi > 0) { // nothing a log scale can show
			lo, hi = 1, 10
		}
		if lo <= 0 {
			lo = hi / 1000
		}
		return math.Pow(10, math.Floor(math.Log10(lo))), math.Pow(10, math.Ceil(math.Log10(hi)))
	}
	if a.Time || a.Categories != nil {
		return lo, hi
	}
	lo, hi, _ = roundOut(lo, hi, ticks)
	return lo, hi
}

// roundOut rounds the range out to the round step of about n ticks over
// it, which it returns: its ticks are those of the step, the ends among
// them (the ticks of the rounded range by niceTicks may step otherwise)
func roundOut(lo, hi float64, n int) (float64, float64, float64) {
	_, step := niceTicks(lo, hi, n)
	a, b := math.Floor(lo/step)*step, math.Ceil(hi/step)*step
	if math.IsInf(a, 0) || math.IsInf(b, 0) || math.IsNaN(a+b) {
		return lo, hi, 0
	}
	return a, b, step
}

// axisStep is the step of the ticks of an axis that fitAxis rounded out to
// its data (lo, hi as fitAxis got them); 0: as the axis' range has it
func axisStep(a *Axis, lo, hi float64, zero bool, ticks int) float64 {
	if a.viewOn || a.Min != 0 || a.Max != 0 || a.Log || a.Time || a.Categories != nil || math.IsInf(lo, 1) || !(hi > lo) {
		return 0
	}
	if zero || a.FromZero {
		lo, hi = math.Min(lo, 0), math.Max(hi, 0)
	}
	_, _, step := roundOut(lo, hi, ticks)
	return step
}

// fitClose is the range of an axis close about the data, a little room
// above and below, not out to round values: for the scales of markets
func fitClose(a *Axis, lo, hi float64, zero bool, ticks int) (float64, float64) {
	if a.viewOn || a.Min != 0 || a.Max != 0 || math.IsInf(lo, 1) || a.Categories != nil || a.Time {
		return fitAxis(a, lo, hi, zero, ticks)
	}
	if (zero || a.FromZero) && !a.Log {
		lo, hi = math.Min(lo, 0), math.Max(hi, 0)
	}
	if a.Log && !(lo > 0) {
		return fitAxis(a, lo, hi, zero, ticks)
	}
	x, y := tf(lo, a.Log), tf(hi, a.Log)
	if !(y > x) {
		return fitAxis(a, lo, hi, zero, ticks)
	}
	m := (y - x) * 0.07
	if lo == 0 && !a.Log {
		return 0, itf(y+m, a.Log)
	}
	if hi == 0 && !a.Log {
		return itf(x-m, a.Log), 0
	}
	return itf(x-m, a.Log), itf(y+m, a.Log)
}

func (d *chartDraw) ticksOf(a *Axis, lo, hi float64, n int) ([]float64, float64) {
	switch {
	case a.Log:
		ts := logTicks(lo, hi)
		pow10 := func(v float64) bool { e := math.Log10(v); return math.Abs(e-math.Round(e)) < 1e-9 }
		if len(ts) < 4 && lo > 0 && !(pow10(lo) && pow10(hi)) { // a close range: 1, 2, 5 of each decade
			ts = ts[:0]
			for e := math.Floor(math.Log10(lo)); e <= math.Ceil(math.Log10(hi)) && len(ts) < 60; e++ {
				for _, m := range []float64{1, 2, 5} {
					if v := m * math.Pow(10, e); v >= lo*0.999 && v <= hi*1.001 {
						ts = append(ts, v)
					}
				}
			}
		}
		if len(ts) >= 2 {
			return ts, 0
		}
		return niceTicks(lo, hi, n) // within a decade
	case a.Time:
		return timeTicks(lo, hi, n)
	case a.Categories != nil:
		var ts []float64
		every := max(1, int(math.Ceil(float64(len(a.Categories))/float64(max(n, 1)))))
		for k := 0; k < len(a.Categories); k += every {
			if v := float64(k); v >= lo-1e-9 && v <= hi+1e-9 {
				ts = append(ts, v)
			}
		}
		return ts, 1
	}
	return niceTicks(lo, hi, n)
}

// paneDraw is a plot of a chart with axes: the first, or one of Plot.Pane
type paneDraw struct {
	ax        *Axis
	y0, y1    float64
	ylo, yhi  float64
	zero      bool
	yt        []float64
	ystep     float64
	big       float64
	tags      []float64 // the heights of the labels of the last values
	paneIndex int
	percent   bool // its stacks are of shares: 50%
}

// label writes a value of the pane's scale
func (pd *paneDraw) label(v float64) string {
	a := pd.ax
	if a.Format != nil || a.Time || a.Categories != nil || a.Log {
		if a.Log && a.Format == nil {
			return logText(v)
		}
		return axisText(a, v, pd.ystep)
	}
	if pd.percent {
		return numText(v, pd.ystep, 0) + "%"
	}
	return numText(v, pd.ystep, pd.big)
}

// usePane points the geometry at a pane's plot and scale
func (d *chartDraw) usePane(pd *paneDraw, main chartGeom) {
	g := &d.g
	g.y0, g.y1, g.ylo, g.yhi = pd.y0, pd.y1, pd.ylo, pd.yhi
	g.ylog, g.yinv = pd.ax.Log, pd.ax.Inverse
	g.y2lo, g.y2hi, g.y2log = main.y2lo, main.y2hi, main.y2log
	if pd.paneIndex > 0 { // no Y2 in the panes: on the pane's own scale
		g.y2lo, g.y2hi, g.y2log = pd.ylo, pd.yhi, pd.ax.Log
	}
}

func (d *chartDraw) drawCartesian(left, top, right, bottom float64) {
	p, ch := d.p, d.ch
	g := &d.g
	g.horiz = ch.Horizontal
	g.xax, g.xidx = &ch.X, nil
	np := 1
	if !g.horiz {
		np += len(d.plot.panes)
	}
	multi := np > 1
	xlo, xhi, ylo, yhi, y2lo, y2hi, zero := d.ranges(-1, nil)
	d.st.fullX = [2]float64{xlo, xhi} // where the zoom and the moves stop
	if multi {
		_, _, ylo, yhi, y2lo, y2hi, zero = d.ranges(0, nil)
	}
	if ch.X.Gapless && !g.horiz {
		if xs := d.allXs(); len(xs) >= 2 {
			g.xidx = xs
		}
	}
	hasY2 := !math.IsInf(y2lo, 1)
	g.xlog, g.ylog, g.y2log = ch.X.Log, ch.Y.Log, ch.Y2.Log
	g.xinv, g.yinv = ch.X.Inverse, ch.Y.Inverse
	yAxis, xAxis := &ch.Y, &ch.X
	// the titles of the axes, where the plot keeps its room: a small chart
	// is told by its title, the scales by their numbers
	roomy := bottom-top >= 10*d.lh && right-left >= 220
	yTitle, y2Title, xTitle := yAxis.Title != "" && roomy, hasY2 && ch.Y2.Title != "" && roomy, xAxis.Title != "" && roomy
	plotTop := top
	if yTitle || y2Title {
		plotTop += d.lh + 6
	}
	// the panes one under the other, a gap between them
	panes := make([]*paneDraw, np)
	panes[0] = &paneDraw{ax: yAxis, zero: zero, percent: ch.Stacking == StackPercent && d.hasStacks(0)}
	const gap = 10.0
	if multi {
		y1 := bottom
		if !xAxis.Hidden {
			y1 -= d.lh + 8
		}
		if xTitle {
			y1 -= d.lh + 4
		}
		total := y1 - plotTop - gap*float64(np-1)
		sub := 0.0
		for _, pn := range d.plot.panes {
			sub += pn.share
		}
		k := 1.0
		if sub > 0.8 {
			k = 0.8 / sub
		}
		y := plotTop + total*(1-sub*k)
		panes[0].y0, panes[0].y1 = plotTop, y
		for i := range d.plot.panes {
			pn := &d.plot.panes[i]
			_, _, lo, hi, lo2, hi2, z := d.ranges(i+1, nil)
			lo, hi = math.Min(lo, lo2), math.Max(hi, hi2) // a pane has one scale: OnY2 is on it
			pd := &paneDraw{ax: &pn.y, zero: z, paneIndex: i + 1, ylo: lo, yhi: hi, percent: ch.Stacking == StackPercent && d.hasStacks(i+1)}
			pd.y0 = y + gap
			pd.y1 = pd.y0 + total*pn.share*k
			y = pd.y1
			panes[i+1] = pd
		}
	}
	// the value axis (Y) along the height (or the width, across)
	valLen := bottom - top - d.lh - 8
	if g.horiz {
		valLen = right - left
	}
	d.valLen = valLen
	d.crossLen = bottom - top - d.lh - 8 // the categories' length, across
	// the values written beyond the ends of the marks are not cut by the edges
	if hiRoom, loRoom := d.valueRoom(g.horiz); (hiRoom > 0 || loRoom > 0) && yhi > ylo && !ch.Y.Log {
		k := (yhi - ylo) / math.Max(valLen-hiRoom-loRoom, 20)
		if yhi > 0 || loRoom > 0 && hiRoom > 0 {
			yhi += hiRoom * k
		}
		if ylo < 0 || loRoom > 0 && ylo > 0 {
			ylo -= loRoom * k
			if ylo < 0 && ylo+loRoom*k >= 0 && !d.lowLabels() {
				ylo = 0
			}
		}
	}
	bub := d.bubbleRoom() // the largest bubble is not cut by the edges
	if bub > 0 && yhi > ylo && !ch.Y.Log && !g.horiz {
		m := (yhi - ylo) * bub / math.Max(valLen-2*bub, 20)
		if ylo >= 0 && ylo-m < 0 {
			ylo = 0
		} else {
			ylo -= m
		}
		yhi += m
	}
	for i, pd := range panes {
		n := valLen
		if multi {
			n = pd.y1 - pd.y0
		}
		lo, hi := pd.ylo, pd.yhi
		if i == 0 {
			lo, hi = ylo, yhi
		}
		lo = d.overlayRoom(pd, lo, hi)
		want := d.yTickCount(n, multi)
		center := ch.Stacking == StackCenter && d.hasStacks(i) && pd.ax.Min == 0 && pd.ax.Max == 0 && !pd.ax.viewOn
		switch {
		case center && hi > lo: // a stream: about the middle, as high as it goes
			m := math.Max(math.Abs(lo), math.Abs(hi)) * 1.04
			pd.ylo, pd.yhi = -m, m
		case i == 0 && ch.FitY:
			pd.ylo, pd.yhi = fitClose(&ch.Y, lo, hi, zero, want)
		case i == 0:
			pd.ylo, pd.yhi = fitAxis(&ch.Y, lo, hi, zero, want)
		default:
			pd.ylo, pd.yhi = fitClose(pd.ax, lo, hi, pd.zero, want)
		}
		if i == 0 {
			g.ylo, g.yhi = pd.ylo, pd.yhi
		}
		pd.yt, pd.ystep = d.ticksOf(pd.ax, pd.ylo, pd.yhi, want)
		if i == 0 && !ch.FitY && !center { // the ends are ticks: of the step they were rounded to
			if st := axisStep(pd.ax, lo, hi, zero, want); st > 0 {
				pd.yt, pd.ystep = stepTicks(pd.ylo, pd.yhi, st), st
			}
		}
		pd.big = math.Max(math.Abs(pd.ylo), math.Abs(pd.yhi))
		d.steps = append(d.steps, pd.ystep)
	}
	if hasY2 {
		g.y2lo, g.y2hi = fitAxis(&ch.Y2, y2lo, y2hi, zero, max(2, int(valLen/56)))
	}
	if g.horiz && ch.X.Categories != nil && !ch.X.viewOn && ch.X.Min == 0 && ch.X.Max == 0 {
		xlo, xhi = -0.5, float64(len(ch.X.Categories))-0.5
	}
	g.xlo, g.xhi = fitAxis(&ch.X, xlo, xhi, false, 6)
	if ch.X.Categories == nil && !ch.X.Time && !ch.X.Log && !ch.X.viewOn && ch.X.Min == 0 && ch.X.Max == 0 {
		g.xlo, g.xhi = xlo, xhi // the data reaches the edges
		if math.IsInf(xlo, 1) {
			g.xlo, g.xhi = 0, 1
		} else if xhi == xlo {
			g.xlo, g.xhi = xlo-1, xhi+1
		} else if d.has(sScatter) { // dots are not cut by the edges
			m := (xhi - xlo) * 0.06
			if bub > 0 { // nor the bubbles
				m = math.Max(m, (xhi-xlo)*bub/math.Max(right-left-2*bub-60, 20))
			}
			g.xlo, g.xhi = xlo-m, xhi+m
		}
	}
	g.setX(g.xlo, g.xhi)
	// the labels' room
	var y2t []float64
	var y2step float64
	big2 := math.Max(math.Abs(g.y2lo), math.Abs(g.y2hi))
	if hasY2 {
		y2t, y2step = d.ticksOf(&ch.Y2, g.y2lo, g.y2hi, max(2, int(valLen/56)))
		if st := axisStep(&ch.Y2, y2lo, y2hi, zero, max(2, int(valLen/56))); st > 0 {
			y2t, y2step = stepTicks(g.y2lo, g.y2hi, st), st
		}
	}
	y2label := func(v float64) string {
		if ch.Y2.Format != nil {
			return ch.Y2.Format(v)
		}
		return numText(v, y2step, big2)
	}
	onRight := yAxis.Right && !g.horiz
	if g.horiz {
		// categories down the left, values along the bottom
		catW := 0.0
		if !xAxis.Hidden {
			for _, s := range xAxis.Categories {
				catW = math.Max(catW, d.measure(s, 0))
			}
			catW = math.Min(catW+10, (right-left)/3)
		}
		g.x0, g.x1 = left+catW, right-8
		g.y0, g.y1 = plotTop, bottom-d.lh-8
		if xTitle {
			g.y1 -= d.lh + 4
		}
	} else {
		yw := 0.0
		for _, pd := range panes {
			if pd.ax.Hidden {
				continue
			}
			w := 0.0
			for _, v := range pd.yt {
				w = math.Max(w, d.measure(pd.label(v), 0))
			}
			yw = math.Max(yw, w+10)
		}
		yw = math.Max(yw, d.tagRoom(panes))
		y2w := 0.0
		if hasY2 && !ch.Y2.Hidden {
			for _, v := range y2t {
				y2w = math.Max(y2w, d.measure(y2label(v), 0))
			}
			y2w += 10
		}
		if onRight {
			g.x0, g.x1 = left+math.Max(y2w, 8), right-yw
		} else {
			g.x0, g.x1 = left+yw, right-math.Max(y2w, 8)
		}
		g.y0, g.y1 = plotTop, bottom
		if !xAxis.Hidden {
			g.y1 -= d.lh + 8
			// categories wider than their room are written aslant, below
			d.turn = d.turnedCategories(g, bottom-plotTop)
			g.y1 -= d.turn
		}
		if xTitle {
			g.y1 -= d.lh + 4
		}
	}
	if !multi {
		panes[0].y0, panes[0].y1 = g.y0, g.y1
	}
	main := *g
	d.st.panes = d.st.panes[:0]
	for _, pd := range panes {
		d.st.panes = append(d.st.panes, paneGeom{pd.y0, pd.y1, pd.ylo, pd.yhi, pd.ax.Log, pd.ax.Inverse})
	}
	if g.x1-g.x0 < 20 || g.y1-g.y0 < 20 || multi && panes[0].y1-panes[0].y0 < 20 {
		return
	}
	// the titles of the axes
	if yTitle {
		x := left
		if g.horiz {
			x = g.x0
		} else if onRight {
			x = right - d.measure(yAxis.Title, 0)
		}
		d.text(x, top, yAxis.Title, d.dim, 0)
	}
	if y2Title {
		w := d.measure(ch.Y2.Title, 0)
		x := right - w
		if onRight {
			x = left
		}
		d.text(x, top, ch.Y2.Title, d.dim, 0)
	}
	if xTitle {
		w := d.measure(xAxis.Title, 0)
		if g.horiz {
			d.text(left, bottom-d.lh, xAxis.Title, d.dim, 0)
		} else {
			d.text(g.x0+(g.x1-g.x0-w)/2, bottom-d.lh, xAxis.Title, d.dim, 0)
		}
	}
	// the grid and the labels of the values
	for _, pd := range panes {
		d.usePane(pd, main)
		d.lastTags(pd)
		lastTy := math.Inf(1)
		lastEnd := math.Inf(-1) // across: where the last label ends
		for _, v := range pd.yt {
			if g.horiz {
				x := g.py(v, false)
				if !yAxis.NoGrid {
					p.Line(x, g.y0, x, g.y1, -1, d.grid)
				}
				s := pd.label(v)
				w := d.measure(s, 0)
				if lx := x - w/2; lx >= lastEnd+8 { // no room: every other one
					d.text(lx, g.y1+6, s, d.dim, 0)
					lastEnd = lx + w
				}
				continue
			}
			y := math.Round(g.py(v, false)) + 0.5
			if !pd.ax.NoGrid && !d.bySeparator(pd, y) {
				p.Line(g.x0, y, g.x1, y, -1, d.grid)
			}
			if !pd.ax.Hidden {
				s := pd.label(v)
				w := d.measure(s, 0)
				ty := y - d.lh/2
				if multi { // inside the pane and its half of the gaps
					ty = math.Max(pd.y0-gap/2+3, math.Min(ty, pd.y1+gap/2-3-d.lh))
				}
				if d.underTag(pd, ty) || math.Abs(ty-lastTy) < d.lh { // a low plot: every other
					continue
				}
				lastTy = ty
				lx := g.x0 - 8 - w
				if onRight {
					lx = g.x1 + 8
				}
				d.text(lx, ty, s, d.dim, 0)
			}
		}
	}
	d.usePane(panes[0], main)
	if hasY2 && !ch.Y2.Hidden && !g.horiz {
		for _, v := range y2t {
			y := g.py(v, true)
			s := y2label(v)
			x := g.x1 + 8
			if onRight {
				x = g.x0 - 8 - d.measure(s, 0)
			}
			d.text(x, y-d.lh/2, s, d.dim, 0)
		}
	}
	// the categories or the values of X, under the last pane
	last := panes[np-1]
	xn := max(3, int((g.x1-g.x0)/80))
	if xAxis.Categories != nil { // as many as their texts leave room for
		cw := 0.0
		for _, c := range xAxis.Categories {
			cw = math.Max(cw, d.measure(c, 0))
		}
		xn = max(1, int((g.x1-g.x0)*float64(len(xAxis.Categories))/(g.xhi-g.xlo)/(cw+8)+1e-9)) // as turnedCategories
		if d.turn > 0 {                                                                        // aslant: a line's height apart
			xn = max(1, int((g.x1-g.x0)*float64(len(xAxis.Categories))/(g.xhi-g.xlo)/(d.lh*1.3)+1e-9))
		}
	}
	var xt []float64
	var xs []string // their texts, if known
	var xstep float64
	if g.xidx != nil {
		xt, xs = d.gaplessTicks()
	} else {
		xt, xstep = d.ticksOf(xAxis, g.xlo, g.xhi, xn)
	}
	if g.horiz {
		xt, xstep = d.ticksOf(xAxis, g.xlo, g.xhi, max(2, int((g.y1-g.y0)/(d.lh+1))))
	}
	if xstep != math.Trunc(xstep) && xAxis.Categories == nil && !xAxis.Time && !xAxis.Log && d.wholeXs() {
		st := math.Max(1, math.Floor(xstep)) // places 0, 1, 2: no 2.5 (a step of 2)
		xt, xstep = stepTicks(g.xlo, g.xhi, st), st
	}
	if g.xinv && !g.horiz { // the labels from the left, for the room between them
		xt = slices.Clone(xt)
		slices.Reverse(xt)
		xs = slices.Clone(xs)
		slices.Reverse(xs)
	}
	lastEnd := math.Inf(-1)
	for i, v := range xt {
		s := ""
		switch {
		case xs != nil:
			s = xs[i]
		case xAxis.Categories == nil && !xAxis.Time && xAxis.Format == nil && !xAxis.Log:
			s = numText(v, xstep, math.Max(math.Abs(g.xlo), math.Abs(g.xhi)))
		case xAxis.Log && xAxis.Format == nil:
			s = logText(v)
		default:
			s = axisText(xAxis, v, xstep)
		}
		if g.horiz {
			y := g.px(v)
			if !xAxis.Hidden {
				s = d.fitText(s, g.x0-8-left, 0) // the room left of the plot
				w := d.measure(s, 0)
				d.text(g.x0-8-w, y-d.lh/2, s, d.dim, 0)
			}
			continue
		}
		x := g.px(v)
		if !xAxis.NoGrid && xAxis.Categories == nil && (ch.X.Time || xs != nil) {
			p.Line(x, panes[0].y0, x, last.y1, -1, d.grid) // on to the lines between the panes
		}
		if xAxis.Hidden {
			continue
		}
		if d.turn > 0 { // aslant, ending under its place; as many as their height leaves room for
			if x < lastEnd+d.lh*1.3-0.5 {
				continue
			}
			lastEnd = x
			s = d.fitText(s, d.turnLen, 0)
			w := d.measure(s, 0)
			p.Save()
			p.Translate(x-d.lh*0.35, last.y1+4) // the middle of the letters under the place
			p.Rotate(-math.Pi / 4)
			p.TextStyle(-w, 0, s, d.dim, 0, d.fs)
			p.Restore()
			continue
		}
		w := d.measure(s, 0)
		lx := math.Max(g.x0-8, math.Min(x-w/2, g.x1+8-w))
		if lx < lastEnd+8 {
			continue // no room: every other one
		}
		lastEnd = lx + w
		d.text(lx, last.y1+6, s, d.dim, 0)
	}
	stacks := map[string]map[float64][2]float64{}
	for _, pd := range panes {
		d.usePane(pd, main)
		d.drawPane(pd, multi, stacks)
	}
	d.usePane(panes[0], main)
	// the lines between the panes
	for _, pd := range panes[1:] {
		y := math.Round(pd.y0-gap/2) + 0.5
		p.Line(left, y, right, y, -1, d.axis)
	}
	for _, pd := range panes {
		d.usePane(pd, main)
		d.drawTags(pd)
	}
	d.usePane(panes[0], main)
	d.drawCrosshair(panes, main)
	if d.box {
		x0, x1 := math.Min(d.boxX0, d.boxX1), math.Max(d.boxX0, d.boxX1)
		y0, y1 := math.Min(d.boxY0, d.boxY1), math.Max(d.boxY0, d.boxY1)
		if multi { // X alone
			y0, y1 = panes[0].y0, last.y1
		}
		col := d.p.Theme().Accent
		col.A = 40
		p.Rect(x0, y0, x1-x0, y1-y0, 0, col)
		p.StrokeRect(x0, y0, x1-x0, y1-y0, 0, -1, d.p.Theme().Accent)
	}
}

// drawPane draws a pane's baseline, bands, series and marks
func (d *chartDraw) drawPane(pd *paneDraw, multi bool, stacks map[string]map[float64][2]float64) {
	p, g := d.p, &d.g
	k := pd.paneIndex
	in := func(pane int) bool { return pane == k || !multi }
	// the baseline
	if g.horiz {
		x := g.py(math.Max(g.ylo, math.Min(0, g.yhi)), false)
		if g.ylo > 0 || g.ylog {
			x = g.x0
		}
		p.Line(x, g.y0, x, g.y1, -1, d.axis)
	} else {
		y := math.Round(g.py(math.Max(g.ylo, math.Min(0, g.yhi)), false)) + 0.5
		if g.ylo > 0 || g.ylog {
			y = g.y1 + 0.5
		}
		if !multi || y < g.y1-1.5 || k == len(d.plot.panes) { // the pane's foot is the line between the panes
			p.Line(g.x0, y, g.x1, y, -1, d.axis)
		}
	}
	// the bands behind the data
	p.Save()
	p.Clip(g.x0, g.y0-1, g.x1-g.x0, g.y1-g.y0+2)
	for _, m := range d.plot.marks {
		if !in(m.pane) {
			continue
		}
		col := mixed(d.ink, d.surf, 0.06)
		switch m.kind {
		case 2:
			x0, x1 := g.px(m.a), g.px(m.b)
			p.Rect(math.Min(x0, x1), g.y0, math.Abs(x1-x0), g.y1-g.y0, 0, col)
			d.text(math.Min(x0, x1)+4, g.y0+2, m.text, d.dim, 0)
		case 3:
			y0, y1 := g.py(m.a, false), g.py(m.b, false)
			p.Rect(g.x0, math.Min(y0, y1), g.x1-g.x0, math.Abs(y1-y0), 0, col)
			d.text(g.x0+4, math.Min(y0, y1)+2, m.text, d.dim, 0)
		}
	}
	// the series: areas, bars, the rest, lines on top; marks on the edges
	// whole (the clip of the bands, the plot, is narrower: a clip narrows)
	p.Restore()
	p.Save()
	// room beyond the edges for the marks there, along an axis showing all
	// its data; zoomed or bounded, the data goes on beyond: not drawn
	mx, my := 6.0, 6.0
	if d.ch.X.viewOn || d.ch.X.Min != 0 || d.ch.X.Max != 0 {
		mx = 0
	}
	if pd.ax.viewOn || pd.ax.Min != 0 || pd.ax.Max != 0 || d.ch.X.viewOn && !d.ch.KeepY {
		my = 0
	}
	if g.horiz {
		mx, my = my, mx
	}
	if multi { // not into the next pane
		my = math.Min(my, 2)
	}
	p.Clip(g.x0-mx, g.y0-my, g.x1-g.x0+2*mx, g.y1-g.y0+2*my)
	if d.prog < 1 && !g.horiz {
		p.Clip(g.x0-mx, g.y0-my, (g.x1-g.x0+2*mx)*d.prog, g.y1-g.y0+2*my)
	}
	draw := func(s *Series) {
		if s.overlay > 0 {
			d.drawOverlay(s, stacks)
			return
		}
		d.drawSeries(s, stacks)
	}
	for _, s := range d.plot.series { // the own kinds under all the others
		if s.kind == sOwn && in(s.pane) && d.shown(s) && s.own.order <= -2 {
			draw(s)
		}
	}
	order := []seriesKind{sRange, sArea, sBars, sWaterfall, sBoxes, sCandles, sOwn, sLine, sScatter}
	for _, kind := range order {
		for _, s := range d.plot.series {
			if s.kind == kind && in(s.pane) && d.shown(s) && (kind != sOwn || s.own.order <= 0 && s.own.order > -2) {
				draw(s)
			}
		}
	}
	for _, s := range d.plot.series { // the own kinds that go over the lines
		if s.kind == sOwn && in(s.pane) && d.shown(s) && s.own.order > 0 {
			draw(s)
		}
	}
	for _, f := range d.late { // the values of the bars, over the lines and dots
		f()
	}
	d.late = d.late[:0]
	p.Restore()
	// the lines and the notes, over the data
	p.Save()
	p.Clip(g.x0, g.y0-2, g.x1-g.x0, g.y1-g.y0+4)
	for _, m := range d.plot.marks {
		if !in(m.pane) {
			continue
		}
		switch m.kind {
		case 0:
			y := g.py(m.a, false)
			p.DashLine(g.x0, y, g.x1, y, -1, 5, d.dim)
			if m.text != "" { // on the surface, over the series under it
				w := d.measure(m.text, 0)
				p.Rect(g.x1-w-7, y-d.lh-3, w+6, d.lh+1, 3, d.surf)
				d.text(g.x1-w-4, y-d.lh-2, m.text, d.dim, 0)
			}
		case 1:
			x := g.px(m.a)
			p.DashLine(x, g.y0, x, g.y1, -1, 5, d.dim)
			if m.text != "" {
				p.Rect(x+1, g.y0+1, d.measure(m.text, 0)+6, d.lh+1, 3, d.surf)
				d.text(x+4, g.y0+2, m.text, d.dim, 0)
			}
		case 4:
			x, y := g.pt(m.a, m.y, false)
			if w := d.measure(m.text, 0); x+4+w > g.x1 { // not cut by the edge: to the left, or against it
				if x-4-w >= g.x0 {
					x -= 8 + w
				} else {
					x = math.Max(g.x0, g.x1-w) - 4
				}
			}
			d.text(x+4, y-d.lh-2, m.text, d.ink, 0)
		}
	}
	if multi {
		d.paneLegend(pd)
	}
	p.Restore()
}

// band is the width a category takes on its axis, in pixels
func (d *chartDraw) band(s *Series) float64 {
	g := &d.g
	step := 1.0
	if s.lo0 > 0 && s.kind == sBars {
		step = s.lo0
	}
	return math.Abs(g.px(step) - g.px(0))
}

// barSlots are the places of the bar series side by side: a stack is one
func (d *chartDraw) barSlots(pane int) (map[*Series]int, int) {
	slots := map[*Series]int{}
	byStack := map[string]int{}
	n := 0
	for _, s := range d.plot.series {
		if s.kind != sBars || !d.shown(s) || s.pane != pane { // the bars of its pane stand side by side
			continue
		}
		if s.stack != "" {
			if k, ok := byStack[s.stack]; ok {
				slots[s] = k
				continue
			}
			byStack[s.stack] = n
		}
		slots[s] = n
		n++
	}
	return slots, n
}

// bar draws a bar along the value axis from v0 to v1 at the category x,
// shifted by off and of the thickness w: rounded at its data end
func (d *chartDraw) bar(s *Series, x, off, w, v0, v1 float64, col color.NRGBA, rounded bool, gap0, gap1 float64) (float64, float64, float64, float64) {
	g := &d.g
	c := g.px(x) + off
	a, b := g.py(v0, s.y2), g.py(v1, s.y2)
	if d.prog < 1 {
		b = a + (b-a)*d.prog
	}
	// the surface's gap between the segments of a stack
	if b > a {
		a, b = a+gap0, b-gap1
	} else {
		a, b = a-gap0, b+gap1
	}
	var x0, y0, x1, y1 float64
	if g.horiz {
		x0, x1 = math.Min(a, b), math.Max(a, b)
		y0, y1 = c-w/2, c+w/2
	} else {
		y0, y1 = math.Min(a, b), math.Max(a, b)
		x0, x1 = c-w/2, c+w/2
	}
	if x1-x0 < 0.5 || y1-y0 < 0.5 {
		return x0, y0, x1, y1
	}
	// the edges on the pixels: bars of one width look alike, crisp
	x0, y0, x1, y1 = d.snap(x0), d.snap(y0), d.snap(x1), d.snap(y1)
	if one := 1 / d.c.scale; x1-x0 < one {
		x1 = x0 + one
	} else if y1-y0 < one {
		y1 = y0 + one
	}
	r := 0.0
	if rounded {
		r = math.Min(4, math.Min(x1-x0, y1-y0)/2)
	}
	if r < 1.5 { // a round too small to see: a plain box, quick for thousands
		r = 0
	}
	if r == 0 {
		d.p.Rect(x0, y0, x1-x0, y1-y0, 0, col)
		return x0, y0, x1, y1
	}
	// one shape, round at the outer end only: two shapes over each other
	// would show where their smoothed edges meet
	side := 0 // the round end: 0 up, 1 down, 2 right, 3 left
	switch {
	case g.horiz && b > a:
		side = 2
	case g.horiz:
		side = 3
	case b > a:
		side = 1
	}
	var t Path
	barShape(&t, x0, y0, x1, y1, r, side)
	d.p.Fill(&t, col)
	return x0, y0, x1, y1
}

// turnedCategories is the height the categories of X take beyond a line
// when they are written aslant, as they are when the widest is wider than
// a category's room; 0 written across. d.turnLen is how long one may be.
func (d *chartDraw) turnedCategories(g *chartGeom, height float64) float64 {
	cats := d.ch.X.Categories
	if cats == nil || g.horiz || !(g.xhi > g.xlo) {
		return 0
	}
	band := (g.x1 - g.x0) / (g.xhi - g.xlo)
	cw := 0.0
	for _, c := range cats {
		cw = math.Max(cw, d.measure(c, 0))
	}
	if cw+8 <= band || len(cats) < 2 {
		return 0
	}
	d.turnLen = math.Min(cw, math.Max(40, math.Min(160, height*0.28/0.7072)))
	return (d.turnLen+d.lh)*0.7072 - d.lh
}

// valueRoom is the room, in pixels along the value axis, that the values
// written by the marks take beyond the highest and the lowest of them
func (d *chartDraw) valueRoom(across bool) (hi, lo float64) {
	for _, s := range d.plot.series {
		if !s.values || !d.shown(s) {
			continue
		}
		switch s.kind {
		case sBars, sWaterfall, sOwn:
		default:
			continue
		}
		need := d.lh + 8
		if across && d.crossLen/float64(max(len(s.ys), len(d.ch.X.Categories), 1)) < d.lh+2 {
			continue // its rows too low for its values: none written, no room
		}
		if across { // as wide as the widest value
			need = 0
			for _, v := range s.ys {
				need = math.Max(need, d.measure(d.valText(s, v), 0)+12)
			}
			for _, v := range s.lo {
				need = math.Max(need, d.measure(d.valText(s, v), 0)+12)
			}
		}
		need = math.Min(need, 0.25*d.valLen) // a small chart: the bars first
		hi = math.Max(hi, need)
		if s.kind == sOwn && s.lo != nil || d.anyNegative(s) { // a dumbbell's low ends; bars below 0
			lo = math.Max(lo, need)
		}
	}
	return
}

// lowLabels tells whether a series writes values below its low ends (a
// dumbbell's), which want room below 0 too
func (d *chartDraw) lowLabels() bool {
	for _, s := range d.plot.series {
		if s.values && d.shown(s) && s.kind == sOwn && s.lo != nil {
			return true
		}
	}
	return false
}

func (d *chartDraw) anyNegative(s *Series) bool {
	for _, v := range s.ys {
		if v < 0 {
			return true
		}
	}
	return false
}

// bubbleRoom is how far the largest bubble reaches beyond the edge of the
// plot's clip (6 pixels) when its centre is on the edge; 0 without bubbles
func (d *chartDraw) bubbleRoom() float64 {
	for _, s := range d.plot.series {
		if s.kind == sScatter && s.sizes != nil && d.shown(s) {
			return 22 + 2 - 6
		}
	}
	return 0
}

// pointTime writes the time of a point: a date for a midnight of UTC
// (days made by Times of dates), else the date and the hour where it is
func pointTime(v float64) string {
	t := time.Unix(int64(math.Round(v)), 0)
	if u := t.UTC(); u.Hour() == 0 && u.Minute() == 0 && u.Second() == 0 {
		return u.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04")
}

// logText is the label of a power of ten: 100, 1K, 10K, 1M, not 1,000
func logText(v float64) string {
	if math.Abs(v) >= 1000 { // in its own unit: 1K, 100M; not 1,000 nor 0.1B
		return numText(v, v, math.Max(math.Abs(v), 10000))
	}
	return numText(v, v, v)
}

// dot draws a mark of a point: its shape in its colour, on a ring of the
// surface that parts it from the lines under it
func (d *chartDraw) dot(x, y, r float64, shape MarkerShape, col color.NRGBA, ring bool) {
	p := d.p
	if shape == MarkerCircle {
		if ring {
			p.Circle(x, y, r+2, d.surf)
		}
		p.Circle(x, y, r, col)
		return
	}
	if shape == MarkerCross { // lines: their ring is the width
		if ring {
			p.Line(x-r, y-r, x+r, y+r, -4.5, d.surf)
			p.Line(x-r, y+r, x+r, y-r, -4.5, d.surf)
		}
		p.Line(x-r, y-r, x+r, y+r, -2, col)
		p.Line(x-r, y+r, x+r, y-r, -2, col)
		return
	}
	shapeOf := func(r float64) *Path {
		var t Path
		switch shape {
		case MarkerSquare:
			r *= 0.9 // as much ink as a circle
			t.Rect(x-r, y-r, 2*r, 2*r)
		case MarkerDiamond:
			r *= 1.25
			t.Polyline(x, y-r, x+r, y, x, y+r, x-r, y)
		case MarkerTriangle:
			r *= 1.3
			t.Polyline(x, y-r, x+r*0.866, y+r/2, x-r*0.866, y+r/2)
		default: // down
			r *= 1.3
			t.Polyline(x, y+r, x+r*0.866, y-r/2, x-r*0.866, y-r/2)
		}
		t.Close()
		return &t
	}
	if ring {
		p.Fill(shapeOf(r+2), d.surf)
	}
	p.Fill(shapeOf(r), col)
}

// wholeXs tells whether the shown series stand at whole numbers of X
func (d *chartDraw) wholeXs() bool {
	any := false
	for _, s := range d.plot.series {
		if !d.shown(s) {
			continue
		}
		for _, x := range s.xs {
			if x != math.Trunc(x) {
				return false
			}
			any = true
		}
	}
	return any
}

// finite tells whether v is a number, not NaN nor an infinity
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// textLate writes a text after all the series of the plot: over what is
// drawn after the marks it belongs to
func (d *chartDraw) textLate(x, y float64, s string, col color.NRGBA, style FontStyle) {
	d.late = append(d.late, func() { d.text(x, y, s, col, style) })
}

// snap puts a coordinate on the nearest edge of a pixel of the screen
func (d *chartDraw) snap(v float64) float64 {
	s := d.c.scale
	if !(s > 0) {
		return v
	}
	return math.Round(v*s) / s
}

// barShape is a rectangle rounded by r at one end (side 0 the top, 1 the
// bottom, 2 the right, 3 the left)
func barShape(t *Path, x0, y0, x1, y1, r float64, side int) {
	const q = math.Pi / 2
	switch side {
	case 0:
		t.MoveTo(x0, y1)
		t.Arc(x0+r, y0+r, r, 2*q, 3*q)
		t.Arc(x1-r, y0+r, r, 3*q, 4*q)
		t.LineTo(x1, y1)
	case 1:
		t.MoveTo(x0, y0)
		t.LineTo(x1, y0)
		t.Arc(x1-r, y1-r, r, 0, q)
		t.Arc(x0+r, y1-r, r, q, 2*q)
	case 2:
		t.MoveTo(x0, y0)
		t.Arc(x1-r, y0+r, r, 3*q, 4*q)
		t.Arc(x1-r, y1-r, r, 0, q)
		t.LineTo(x0, y1)
	default:
		t.MoveTo(x1, y0)
		t.LineTo(x1, y1)
		t.Arc(x0+r, y1-r, r, q, 2*q)
		t.Arc(x0+r, y0+r, r, 2*q, 3*q)
	}
	t.Close()
}

func (d *chartDraw) xText(x float64) string {
	ax := &d.ch.X
	if ax.Categories != nil || ax.Format != nil {
		return axisText(ax, x, 1)
	}
	if ax.Time {
		return axisText(ax, x, 0)
	}
	return valueText(nil, x)
}

func (d *chartDraw) yAxisOf(s *Series) *Axis {
	if s.overlay > 0 {
		return nil
	}
	if s.pane > 0 && s.pane <= len(d.plot.panes) && !d.g.horiz {
		return &d.plot.panes[s.pane-1].y
	}
	if s.y2 {
		return &d.ch.Y2
	}
	return &d.ch.Y
}

func (d *chartDraw) drawSeries(s *Series, stacks map[string]map[float64][2]float64) {
	p, g := d.p, &d.g
	col := d.colorOf(s)
	hoverName := ""
	if d.st.hover >= 0 && d.st.hover < len(d.st.hits) {
		hoverName = d.st.hits[d.st.hover].series
	}
	switch s.kind {
	case sBars:
		slots, n := d.barSlots(s.pane)
		band := d.band(s)
		contiguous := s.lo0 > 0
		w := math.Min(24, band*0.7/float64(max(n, 1))-2)
		if contiguous {
			w = band - 2
		}
		w = math.Max(w, 1)
		total := float64(n)*w + float64(n-1)*2
		off := -total/2 + w/2 + float64(slots[s])*(w+2)
		if contiguous {
			off = 0
		}
		key := "bars\x00" + strconv.Itoa(s.pane) + "\x00" + s.stack // a stack is of its pane
		totals := d.stackOf(s)                                      // of the stack: only its outer end is rounded
		// the values written: all of them or none, as their room has them
		labelRoom := band         // over the bar: its band, or its own room among its group's
		if n > 1 && !contiguous { // its own bar's width and the gap: not touching the next
			labelRoom = w + 1
		}
		labelsFit := true
		for _, v := range s.ys {
			if !finite(v) {
				continue
			}
			if tw := d.measure(d.valText(s, v), 0); g.horiz && band < d.lh+2 || !g.horiz && tw >= labelRoom {
				labelsFit = false
				break
			}
		}
		acc := stacks[key]
		if acc == nil && s.stack != "" {
			acc = map[float64][2]float64{}
			stacks[key] = acc
		}
		for i, x := range s.xs {
			if i >= len(s.ys) || !finite(s.ys[i]) { // no bar of no length
				continue
			}
			v := s.ys[i]
			v0 := 0.0
			gap := 0.0
			k, from := 1.0, 0.0 // the stack's scale and start at x
			if totals != nil {
				k, from = totals.scale(d.ch.Stacking, x)
				v *= k
			}
			if acc != nil {
				a, ok := acc[x]
				if !ok {
					a = [2]float64{from, from}
				}
				if v >= 0 {
					v0 = a[0]
					a[0] += v
				} else {
					v0 = a[1]
					a[1] += v
				}
				acc[x] = a
				if v0 != from {
					gap = 1
				}
			}
			if d.g.ylog && v0 == 0 {
				v0 = d.g.ylo
			}
			c := col
			if hoverName == s.name && d.st.hits[d.st.hover].index == i {
				c = mixed(d.surf, col, 0.2)
			}
			outer := true
			if totals != nil {
				end := totals.pos[x]*k + from
				if v < 0 {
					end = totals.neg[x]*k + from
				}
				outer = math.Abs(v0+v-end) < 1e-9*math.Max(1, math.Abs(end))
			}
			x0, y0, x1, y1 := d.bar(s, x, off, w, v0, v0+v, c, outer, gap, 1)
			if acc != nil {
				// the next segment rounds the end; this one is square there
				_ = y1
			}
			tip := d.valText(s, s.ys[i])
			if totals != nil && d.ch.Stacking == StackPercent {
				tip += "  (" + strconv.FormatFloat(v, 'f', 1, 64) + "%)"
			}
			// the hit: the bar's whole column (or row), as tall as the plot
			hx0, hy0, hx1, hy1 := x0-1, g.y0, x1+1, g.y1
			if g.horiz {
				hx0, hy0, hx1, hy1 = g.x0, y0-1, g.x1, y1+1
			}
			if acc != nil { // a stack: each its own part
				hx0, hy0, hx1, hy1 = x0, y0, x1, y1
			}
			d.hits = append(d.hits, chartHit{series: s.name, index: i, rect: true, x0: hx0, y0: hy0, x1: hx1, y1: hy1,
				text: tip, head: d.xText(x), col: col})
			if s.values && labelsFit {
				t := d.valText(s, s.ys[i])
				tw := d.measure(t, 0)
				switch {
				case g.horiz && band < d.lh+2:
				case g.horiz && v < 0:
					d.textLate(x0-4-tw, (y0+y1)/2-d.lh/2, t, d.dim, 0)
				case g.horiz:
					d.textLate(x1+4, (y0+y1)/2-d.lh/2, t, d.dim, 0)
				case tw < labelRoom:
					ty := y0 - d.lh - 2
					if v < 0 {
						ty = y1 + 2
					}
					d.textLate((x0+x1)/2-tw/2, ty, t, d.dim, 0)
				}
			}
		}
	case sWaterfall:
		band := d.band(s)
		w := math.Max(1, math.Min(24, band*0.7))
		sum := 0.0
		down := d.p.Theme().Series(7)
		for i := 0; i <= len(s.ys); i++ {
			var v0, v1 float64
			c := col
			if i == len(s.ys) {
				v0, v1, c = 0, sum, mixed(d.ink, d.surf, 0.45)
			} else {
				ch := s.ys[i]
				if math.IsNaN(ch) || math.IsInf(ch, 0) { // no change to add
					ch = 0
				}
				v0, v1 = sum, sum+ch
				sum = v1
				if v1 < v0 {
					c = down
				}
			}
			x0, y0, x1, y1 := d.bar(s, float64(i), 0, w, v0, v1, c, false, 0, 0)
			t := d.valText(s, v1-v0)
			d.hits = append(d.hits, chartHit{series: s.name, index: i, rect: true, x0: x0, y0: y0, x1: x1, y1: y1, text: t, head: d.xText(float64(i)), col: c})
			if s.values && d.measure(t, 0) < band {
				d.text((x0+x1)/2-d.measure(t, 0)/2, y0-d.lh-2, t, d.dim, 0)
			}
			if i < len(s.ys) && !g.horiz { // the step to the next bar
				y := g.py(sum, s.y2)
				p.Line(x1, y, g.px(float64(i+1))-w/2, y, -1, mixed(d.dim, d.surf, 0.3))
			}
		}
	case sCandles:
		d.drawCandles(s)
	case sBoxes:
		band := d.band(s)
		w := math.Max(4, math.Min(40, band*0.5))
		fillc := col
		fillc.A = 46
		for i, vals := range s.boxes {
			q := quartiles(vals)
			if q == nil {
				continue
			}
			cx := g.px(float64(i))
			yq1, yq3, ym := g.py(q[1], s.y2), g.py(q[3], s.y2), g.py(q[2], s.y2)
			p.Line(cx, g.py(q[0], s.y2), cx, yq3, -1.5, col)
			p.Line(cx, yq1, cx, g.py(q[4], s.y2), -1.5, col)
			p.Line(cx-w/4, g.py(q[0], s.y2), cx+w/4, g.py(q[0], s.y2), -1.5, col)
			p.Line(cx-w/4, g.py(q[4], s.y2), cx+w/4, g.py(q[4], s.y2), -1.5, col)
			p.Rect(cx-w/2, yq3, w, yq1-yq3, 3, d.surf)
			p.Rect(cx-w/2, yq3, w, yq1-yq3, 3, fillc)
			p.StrokeRect(cx-w/2, yq3, w, yq1-yq3, 3, -1.5, col)
			p.Line(cx-w/2, ym, cx+w/2, ym, -2, col)
			for _, v := range vals {
				if v < q[0] || v > q[4] {
					p.Circle(cx, g.py(v, s.y2), 3, col)
				}
			}
			d.hits = append(d.hits, chartHit{series: s.name, index: i, rect: true, x0: cx - w/2, y0: yq3, x1: cx + w/2, y1: yq1,
				text: d.valText(s, q[2]) + "  (" + d.valText(s, q[1]) + " – " + d.valText(s, q[3]) + ")", head: d.xText(float64(i)), col: col})
		}
	case sScatter:
		maxS := 0.0
		for _, v := range s.sizes {
			maxS = math.Max(maxS, v)
		}
		dot := col
		if len(s.xs) > 200 {
			dot.A = 190
		}
		for i := range min(len(s.xs), len(s.ys)) {
			if !finite(s.ys[i]) || !finite(s.xs[i]) {
				continue
			}
			x, y := g.pt(s.xs[i], s.ys[i], s.y2)
			r := 4.0
			if s.msize > 0 {
				r = s.msize
			}
			if s.sizes != nil && maxS > 0 && i < len(s.sizes) {
				r = math.Max(3, 22*math.Sqrt(math.Max(0, s.sizes[i])/maxS))
			}
			d.dot(x, y, r, s.shape, dot, len(s.xs) <= 2000)
			if len(d.hits) < 20000 {
				t := d.valText(s, s.ys[i])
				if s.sizes != nil && i < len(s.sizes) {
					t += "  (" + valueText(nil, s.sizes[i]) + ")"
				}
				d.hits = append(d.hits, chartHit{series: s.name, index: i, x: x, y: y, text: t, head: d.xText(s.xs[i]), col: col})
			}
		}
	case sLine, sArea, sRange:
		d.drawLine(s, col, stacks)
	case sOwn:
		if s.own.mark != nil {
			s.own.mark(d, s)
		}
	}
	// error bars
	if s.lo != nil && s.hi != nil && s.kind != sRange && s.kind != sCandles && s.kind != sOwn {
		ec := mixed(d.ink, col, 0.25)
		for i := range min(len(s.xs), len(s.lo), len(s.hi)) {
			x := g.px(s.xs[i])
			a, b := g.py(s.lo[i], s.y2), g.py(s.hi[i], s.y2)
			p.Line(x, a, x, b, -1.5, ec)
			p.Line(x-4, a, x+4, a, -1.5, ec)
			p.Line(x-4, b, x+4, b, -1.5, ec)
		}
	}
}

// quartiles are the low whisker, Q1, the median, Q3, the high whisker
func quartiles(vals []float64) []float64 {
	v := cleanSorted(vals) // sorted, kept: not to be changed here
	if len(v) == 0 {
		return nil
	}
	at := func(q float64) float64 {
		f := q * float64(len(v)-1)
		i := int(f)
		if i+1 >= len(v) {
			return v[len(v)-1]
		}
		return v[i] + (f-float64(i))*(v[i+1]-v[i])
	}
	q1, q2, q3 := at(0.25), at(0.5), at(0.75)
	iqr := q3 - q1
	lo, hi := q1, q3
	for _, x := range v {
		if x >= q1-1.5*iqr {
			lo = math.Min(lo, x)
		}
		if x <= q3+1.5*iqr {
			hi = math.Max(hi, x)
		}
	}
	return []float64{lo, q1, q2, q3, hi}
}

// decimate keeps of many points the lowest and the highest of each pixel
func decimate(xs, ys []float64, px func(float64) float64, width float64) ([]float64, []float64, []int) {
	n := min(len(xs), len(ys))
	if float64(n) <= 4*width || !slices.IsSorted(xs[:n]) {
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		return xs[:n], ys[:n], idx
	}
	var ox, oy []float64
	var oi []int
	col := math.Inf(-1)
	lo, hi := -1, -1
	flush := func() {
		if lo < 0 {
			return
		}
		a, b := lo, hi
		if a > b {
			a, b = b, a
		}
		ox, oy, oi = append(ox, xs[a]), append(oy, ys[a]), append(oi, a)
		if b != a {
			ox, oy, oi = append(ox, xs[b]), append(oy, ys[b]), append(oi, b)
		}
	}
	for i := range n {
		c := math.Floor(px(xs[i]))
		if math.IsNaN(ys[i]) {
			flush()
			lo, hi = -1, -1
			ox, oy, oi = append(ox, xs[i]), append(oy, math.NaN()), append(oi, i)
			col = c
			continue
		}
		if c != col || lo < 0 { // a new column, or the first after a gap
			flush()
			col, lo, hi = c, i, i
			continue
		}
		if ys[i] < ys[lo] {
			lo = i
		}
		if ys[i] > ys[hi] {
			hi = i
		}
	}
	flush()
	return ox, oy, oi
}

func (d *chartDraw) drawLine(s *Series, col color.NRGBA, stacks map[string]map[float64][2]float64) {
	p, g := d.p, &d.g
	var xs, ys []float64
	var idx []int
	if s.stack != "" && s.kind == sArea && len(s.xs) <= 20000 {
		// a stack's areas, whole: each stands on the tops of those below
		// at its own points, which thinning would make others
		xs, ys = s.xs[:min(len(s.xs), len(s.ys))], s.ys[:min(len(s.xs), len(s.ys))]
		idx = make([]int, len(xs))
		for i := range idx {
			idx[i] = i
		}
	} else {
		xs, ys, idx = decimate(s.xs, s.ys, g.px, g.x1-g.x0)
	}
	var base []float64 // the line below, of a stack or a range
	if s.kind == sRange {
		// the two lines at the same points: those either keeps
		_, _, idx2 := decimate(s.xs, s.lo, g.px, g.x1-g.x0)
		idx = mergeIdx(idx, idx2)
		xs, ys, base = make([]float64, len(idx)), make([]float64, len(idx)), make([]float64, len(idx))
		for i, k := range idx {
			xs[i], ys[i], base[i] = s.xs[k], at(s.ys, k), at(s.lo, k)
		}
	}
	if s.stack != "" && s.kind == sArea {
		// the tops of the stack so far, above 0 and below: lines, read
		// between their points, so that series of other points (or fewer,
		// once thinned) stand on them
		key := "area\x00" + strconv.Itoa(s.pane) + "\x00" + s.stack
		if d.areaTops == nil {
			d.areaTops = map[string]*stackTops{}
		}
		tops := d.areaTops[key]
		if tops == nil {
			tops = &stackTops{}
			d.areaTops[key] = tops
		}
		base = make([]float64, len(ys))
		top := make([]float64, len(ys))
		pos, neg := make([]float64, len(ys)), make([]float64, len(ys))
		st := d.stackOf(s)
		for i, x := range xs {
			k, off := 1.0, 0.0
			if st != nil {
				k, off = st.scale(d.ch.Stacking, x)
			}
			p0, n0 := tops.at(tops.pos, x, off), tops.at(tops.neg, x, off)
			v := ys[i] * k
			if v >= 0 || math.IsNaN(v) {
				base[i] = p0
			} else {
				base[i] = n0
			}
			top[i] = base[i] + v
			pos[i], neg[i] = p0, n0
			if finite(v) && v >= 0 {
				pos[i] = top[i]
			} else if finite(v) {
				neg[i] = top[i]
			}
		}
		tops.xs, tops.pos, tops.neg = xs, pos, neg
		ys = top
	}
	// the runs without gaps
	type run struct{ a, b int }
	var runs []run
	start := -1
	for i := range ys {
		if !finite(ys[i]) || !finite(xs[i]) { // a gap: no place for it
			if start >= 0 {
				runs = append(runs, run{start, i})
			}
			start = -1
		} else if start < 0 {
			start = i
		} else if s.session && newDay(xs[i-1], xs[i]) { // a session of its own
			runs = append(runs, run{start, i})
			start = i
		}
	}
	if start >= 0 {
		runs = append(runs, run{start, len(ys)})
	}
	pathOf := func(t *Path, from, to int, vals []float64, back bool) {
		first := true
		at := func(i int) (float64, float64) { return g.pt(xs[i], vals[i], s.y2) }
		k0, k1, step := from, to, 1
		if back {
			k0, k1, step = to-1, from-1, -1
		}
		var px, py float64
		for i := k0; i != k1; i += step {
			x, y := at(i)
			switch {
			case first && !back:
				t.MoveTo(x, y)
			case first:
				t.LineTo(x, y)
			case s.step && !back:
				t.LineTo(x, py)
				t.LineTo(x, y)
			case s.step:
				t.LineTo(px, y)
				t.LineTo(x, y)
			case s.smooth && i-step != k0-step:
				// Catmull-Rom through the neighbours
				i0 := max(min(i-2*step, max(k0, k1-step)), min(k0, k1-step))
				i3 := max(min(i+step, max(k0, k1-step)), min(k0, k1-step))
				x0, y0 := at(i0)
				x3, y3 := at(i3)
				x1, y1 := px, py
				t.CubicTo(x1+(x-x0)/6, y1+(y-y0)/6, x-(x3-x1)/6, y-(y3-y1)/6, x, y)
			default:
				t.LineTo(x, y)
			}
			first = false
			px, py = x, y
		}
	}
	fill := s.fill || s.kind == sArea || s.kind == sRange
	if fill {
		fc := col
		fc.A = 26
		if s.stack != "" || s.kind == sRange {
			fc.A = 60
		}
		if s.alpha > 0 {
			fc.A = uint8(s.alpha*255 + 0.5)
		}
		for _, r := range runs {
			var t Path
			pathOf(&t, r.a, r.b, ys, false)
			if base != nil {
				pathOf(&t, r.a, r.b, base, true)
			} else {
				zero := math.Max(g.ylo, math.Min(0, g.yhi))
				if g.ylog {
					zero = g.ylo
				}
				x1, y1 := g.pt(xs[r.b-1], zero, s.y2)
				x0, y0 := g.pt(xs[r.a], zero, s.y2)
				t.LineTo(x1, y1)
				t.LineTo(x0, y0)
			}
			t.Close()
			p.Fill(&t, fc)
		}
	}
	if s.kind != sRange {
		st := Stroke{Width: -s.width}
		if s.dashed {
			st.Dash = []float64{6, 4}
		}
		for _, r := range runs {
			var t Path
			pathOf(&t, r.a, r.b, ys, false)
			if r.b-r.a == 1 {
				x, y := g.pt(xs[r.a], ys[r.a], s.y2)
				p.Circle(x, y, 4, col)
				continue
			}
			p.Stroke(&t, st, col)
		}
	} else {
		for _, r := range runs {
			for _, vals := range [][]float64{ys, base} {
				if vals == nil {
					continue
				}
				var t Path
				pathOf(&t, r.a, r.b, vals, false)
				p.Stroke(&t, Stroke{Width: -1}, col)
			}
		}
	}
	// the points: the marks, the hits
	many := len(xs) > 60
	for i := range xs {
		if !finite(ys[i]) || !finite(xs[i]) { // nowhere on the plot
			continue
		}
		x, y := g.pt(xs[i], ys[i], s.y2)
		if s.markers && (!many || s.msize > 0) {
			r := 4.0
			if s.msize > 0 {
				r = s.msize
			}
			d.dot(x, y, r, s.shape, col, true)
		}
		if len(d.hits) < 20000 {
			v := s.ys[idx[i]]
			t := d.valText(s, v)
			if s.kind == sRange && idx[i] < len(s.lo) {
				t = d.valText(s, s.lo[idx[i]]) + " – " + t
			}
			d.hits = append(d.hits, chartHit{series: s.name, index: idx[i], x: x, y: y, text: t, head: d.xText(xs[i]), col: col})
		}
	}
	if s.values && len(runs) > 0 {
		r := runs[len(runs)-1]
		i := r.b - 1
		x, y := g.pt(xs[i], ys[i], s.y2)
		t := d.valText(s, s.ys[idx[i]])
		if w := d.measure(t, Bold); x+6+w > g.x1+4 {
			d.text(x-w, y-d.lh-6, t, d.ink, Bold) // above its end
		} else {
			d.text(x+6, y-d.lh/2, t, d.ink, Bold)
		}
	}
}

// stackTops are the tops of a stack of areas so far, above 0 and below,
// at the points of the last series
type stackTops struct {
	xs, pos, neg []float64
}

// at is the line vs at x, between its points; from where none is
func (t *stackTops) at(vs []float64, x, from float64) float64 {
	n := len(t.xs)
	if n == 0 || !finite(x) {
		return from
	}
	k, _ := slices.BinarySearch(t.xs, x)
	switch {
	case k < n && t.xs[k] == x:
		return vs[k]
	case k == 0 || k == n || !slices.IsSorted(t.xs): // beyond its ends
		if i := slices.Index(t.xs, x); i >= 0 {
			return vs[i]
		}
		return from
	}
	a, b := vs[k-1], vs[k]
	f := (x - t.xs[k-1]) / (t.xs[k] - t.xs[k-1])
	if !finite(a) || !finite(b) || !finite(f) {
		return from
	}
	return a + (b-a)*f
}

// mergeIdx joins two sorted lists of indices
func mergeIdx(a, b []int) []int {
	out := make([]int, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		var v int
		switch {
		case j >= len(b) || i < len(a) && a[i] < b[j]:
			v, i = a[i], i+1
		case i >= len(a) || b[j] < a[i]:
			v, j = b[j], j+1
		default:
			v, i, j = a[i], i+1, j+1
		}
		if len(out) == 0 || out[len(out)-1] != v {
			out = append(out, v)
		}
	}
	return out
}

// --- Without axes ---------------------------------------------------------------------------

func (d *chartDraw) drawPie(left, top, right, bottom float64) {
	var s *Series
	for _, x := range d.plot.series {
		if x.kind == sPie {
			s = x
			break
		}
	}
	p := d.p
	cx, cy := (left+right)/2, (top+bottom)/2
	r := math.Min(right-left, bottom-top)/2 - 6
	if r < 10 {
		return
	}
	r0 := r * s.donut
	total := 0.0
	for i, v := range s.ys {
		if v > 0 && !math.IsInf(v, 0) && !d.hiddenLabel(s, i) {
			total += v
		}
	}
	if total <= 0 {
		return
	}
	a := -math.Pi / 2
	sweep := 2 * math.Pi * d.prog
	var edges []float64
	for i, v := range s.ys {
		if !(v > 0) || math.IsInf(v, 0) || d.hiddenLabel(s, i) { // NaN too
			continue
		}
		da := v / total * sweep
		col := d.series(i)
		hov := d.st.hover >= 0 && d.st.hover < len(d.st.hits) && d.st.hits[d.st.hover].slice && d.st.hits[d.st.hover].index == i
		rr := r
		if hov {
			rr = r + 4
		}
		var t Path
		t.Arc(cx, cy, rr, a, a+da)
		if r0 > 0 {
			t.Arc(cx, cy, r0, a+da, a)
		} else {
			t.LineTo(cx, cy)
		}
		t.Close()
		p.Fill(&t, col)
		label := ""
		if i < len(s.labels) {
			label = s.labels[i]
		}
		pct := v / total * 100
		d.hits = append(d.hits, chartHit{series: label, index: i, slice: true, cx: cx, cy: cy, r0: r0, r1: rr, a0: a, a1: a + da,
			text: valueText(&d.ch.Y, v) + "  (" + strconv.FormatFloat(pct, 'f', 1, 64) + "%)", head: label, col: col})
		// the share inside, if it fits: across the slice where it is
		// written, and in the ring's thickness
		mid := a + da/2
		lr := (r + r0) / 2
		if r0 == 0 {
			lr = r * 0.66
		}
		txt := strconv.FormatFloat(pct, 'f', 0, 64) + "%"
		tw := d.measure(txt, Bold)
		lx, ly := cx+math.Cos(mid)*lr, cy+math.Sin(mid)*lr
		if inSlice(lx-tw/2-2, ly-d.lh/2, lx+tw/2+2, ly+d.lh/2, cx, cy, r0+1, r-1, a, a+da) && d.prog >= 1 {
			tc := rgb(0xFFFFFF)
			if luma(col) > 170 {
				tc = rgb(0x0B0B0B)
			}
			p.TextStyle(cx+math.Cos(mid)*lr-tw/2, cy+math.Sin(mid)*lr-d.lh/2, txt, tc, Bold, d.fs)
		}
		edges = append(edges, a)
		a += da
	}
	if len(edges) > 1 { // the surface between the slices
		for _, e := range edges {
			p.Line(cx+math.Cos(e)*r0, cy+math.Sin(e)*r0, cx+math.Cos(e)*(r+5), cy+math.Sin(e)*(r+5), -2, d.surf)
		}
	}
	if r0 > 20 {
		txt := valueText(&d.ch.Y, total)
		for _, k := range []float64{1.6, 1.2, 1} { // as large as the hole takes
			tw, th := p.MeasureText(txt, Bold, d.fs*k)
			if tw > 2*r0-12 {
				continue
			}
			// and what it is, under it, where the hole has room
			cap := texts.Total
			if s.name != "" {
				cap = s.name
			}
			cw := d.measure(cap, 0)
			if room := 2 * math.Sqrt(math.Max(0, r0*r0-(th/2+d.lh)*(th/2+d.lh))); cw <= room-8 && r0 > th/2+d.lh+4 {
				p.TextStyle(cx-tw/2, cy-th/2-d.lh/2, txt, d.ink, Bold, d.fs*k)
				d.text(cx-cw/2, cy+th/2-d.lh/2, cap, d.dim, 0)
			} else {
				p.TextStyle(cx-tw/2, cy-th/2, txt, d.ink, Bold, d.fs*k)
			}
			break
		}
	}
}

// inSlice tells whether the box lies in the slice of the ring from r0 to
// r1 and the angles a0 to a1 about (cx, cy): its corners do, and a slice
// narrower than a half turn holds what lies between them
func inSlice(x0, y0, x1, y1, cx, cy, r0, r1, a0, a1 float64) bool {
	for _, c := range [4][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		dx, dy := c[0]-cx, c[1]-cy
		if rr := math.Hypot(dx, dy); rr < r0 || rr > r1 {
			return false
		}
		a := math.Atan2(dy, dx)
		for a < a0 {
			a += 2 * math.Pi
		}
		if a > a1 && a1-a0 < 2*math.Pi-1e-9 {
			return false
		}
	}
	// a hole's edge between two corners (a box across the hole's top)
	if r0 > 0 {
		nx, ny := math.Max(x0, math.Min(cx, x1)), math.Max(y0, math.Min(cy, y1))
		if math.Hypot(nx-cx, ny-cy) < r0 {
			return false
		}
	}
	return true
}

func (d *chartDraw) hiddenLabel(s *Series, i int) bool {
	return i < len(s.labels) && d.ch.hidden[s.labels[i]]
}

func (d *chartDraw) drawGauge(left, top, right, bottom float64) {
	var s *Series
	for _, x := range d.plot.series {
		if x.kind == sGauge {
			s = x
		}
	}
	p := d.p
	cx := (left + right) / 2
	// the ring reaches r+thick/2 up and sin(45°) of that down, the labels
	// of its ends below: as large as fits, in the middle of the height
	const k = 1.08 + 0.7072*1.08 + 0.08
	room := bottom - top - d.lh - 4
	r := math.Min((right-left)/2.2, room/k)
	if r < 20 {
		return
	}
	thick := math.Max(8, r*0.16)
	cy := top + (room-r*k)/2 + r + thick/2
	a0, a1 := math.Pi*0.75, math.Pi*2.25
	ring := func(from, to float64, col color.NRGBA) {
		var t Path
		t.Arc(cx, cy, r+thick/2, from, to)
		t.Arc(cx, cy, r-thick/2, to, from)
		t.Close()
		p.Fill(&t, col)
	}
	ring(a0, a1, mixed(d.ink, d.surf, 0.1))
	v := s.ys[0]
	f := math.Max(0, math.Min(1, (v-s.lo0)/(s.hi0-s.lo0))) * d.prog
	if f > 0 {
		ring(a0, a0+(a1-a0)*f, d.colorOf(s))
	}
	txt := valueText(&d.ch.Y, v)
	if math.IsInf(v, 0) {
		txt = "—"
	}
	tw, th := p.MeasureText(txt, Bold, d.fs*2)
	p.TextStyle(cx-tw/2, cy-th/2, txt, d.ink, Bold, d.fs*2)
	if s.name != "" && r >= 56 { // a small one: its value alone, clear of the ends' labels
		w := d.measure(s.name, 0)
		d.text(cx-w/2, cy+th/2+2, s.name, d.dim, 0)
	}
	lo, hi := valueText(&d.ch.Y, s.lo0), valueText(&d.ch.Y, s.hi0)
	if finite(s.lo0) && finite(s.hi0) { // a scale of no ends tells nothing
		d.text(cx+math.Cos(a0)*r-d.measure(lo, 0)/2, cy+math.Sin(a0)*r+thick/2+2, lo, d.dim, 0)
		d.text(cx+math.Cos(a1)*r-d.measure(hi, 0)/2, cy+math.Sin(a1)*r+thick/2+2, hi, d.dim, 0)
	}
	// the ring tells its value; its middle is the value itself, not covered
	d.hits = append(d.hits, chartHit{series: s.name, index: 0, slice: true, cx: cx, cy: cy, r0: r - thick/2, r1: r + thick/2,
		a0: a0, a1: a1, text: txt + "  (" + lo + " – " + hi + ")", head: s.name, col: d.colorOf(s)})
}

func (d *chartDraw) drawRadar(left, top, right, bottom float64) {
	p := d.p
	cats := d.ch.X.Categories
	n := 0
	for _, s := range d.plot.series {
		n = max(n, len(s.ys))
	}
	n = max(n, len(cats))
	if n < 3 {
		return
	}
	labelW := 0.0
	for _, c := range cats {
		labelW = math.Max(labelW, d.measure(c, 0))
	}
	cx, cy := (left+right)/2, (top+bottom)/2
	labels := true
	r := math.Min((right-left)/2-math.Min(labelW, (right-left)/4)-8, (bottom-top)/2-d.lh-6)
	if r < 30 { // small: the shape, without the names round it
		labels = false
		r = math.Min(right-left, bottom-top)/2 - 6
	}
	if r < 12 {
		return
	}
	hi := 0.0
	for _, s := range d.plot.series {
		if d.shown(s) {
			for _, v := range s.ys {
				hi = math.Max(hi, v)
			}
		}
	}
	_, hi = fitAxis(&d.ch.Y, 0, hi, true, 4)
	if hi <= 0 {
		hi = 1
	}
	ang := func(k int) float64 { return -math.Pi/2 + 2*math.Pi*float64(k)/float64(n) }
	for ring := 1; ring <= 4; ring++ {
		rr := r * float64(ring) / 4
		var xy []float64
		for k := 0; k <= n; k++ {
			xy = append(xy, cx+math.Cos(ang(k%n))*rr, cy+math.Sin(ang(k%n))*rr)
		}
		p.Polyline(-1, d.grid, xy...)
	}
	for k := range n {
		x, y := cx+math.Cos(ang(k))*r, cy+math.Sin(ang(k))*r
		p.Line(cx, cy, x, y, -1, d.grid)
		if k < len(cats) && labels {
			name := d.fitText(cats[k], (right-left)/2-r-10, 0) // what room is beside the shape
			w := d.measure(name, 0)
			lx := cx + math.Cos(ang(k))*(r+8)
			ly := cy + math.Sin(ang(k))*(r+8) - d.lh/2
			switch c := math.Cos(ang(k)); {
			case c < -0.2:
				lx -= w
			case c < 0.2:
				lx -= w / 2
			}
			d.text(lx, ly, name, d.dim, 0)
		}
	}
	for _, s := range d.plot.series {
		if s.kind != sRadar || !d.shown(s) {
			continue
		}
		col := d.colorOf(s)
		var t Path
		for k, v := range s.ys {
			rr := r * math.Max(0, v) / hi * d.prog
			x, y := cx+math.Cos(ang(k))*rr, cy+math.Sin(ang(k))*rr
			if k == 0 {
				t.MoveTo(x, y)
			} else {
				t.LineTo(x, y)
			}
			head := strconv.Itoa(k)
			if k < len(cats) {
				head = cats[k]
			}
			d.hits = append(d.hits, chartHit{series: s.name, index: k, x: x, y: y, text: valueText(&d.ch.Y, v), head: head, col: col})
		}
		t.Close()
		fc := col
		fc.A = 26
		p.Fill(&t, fc)
		p.Stroke(&t, Stroke{Width: -2}, col)
		for _, h := range d.hits {
			if h.series == s.name {
				p.Circle(h.x, h.y, 5, d.surf)
				p.Circle(h.x, h.y, 3.5, col)
			}
		}
	}
}

// sequential is the colour of a share 0..1 of a scale from light to dark
func sequential(f float64, dark bool) color.NRGBA {
	ramp := []uint32{0xCCE3FD, 0x9DC8F7, 0x6AABF1, 0x338CED, 0x2370CD, 0x1757AC, 0x0E3D7E}
	if dark {
		ramp = []uint32{0x0E3D7E, 0x1757AC, 0x2370CD, 0x338CED, 0x6AABF1, 0x9DC8F7, 0xCCE3FD}
	}
	if !(f > 0) { // NaN too
		f = 0
	}
	f = math.Min(1, f) * float64(len(ramp)-1)
	i := min(int(f), len(ramp)-2)
	return mixColor(rgb(ramp[i]), rgb(ramp[i+1]), f-float64(i))
}

func (d *chartDraw) drawHeat(left, top, right, bottom float64) {
	var s *Series
	for _, x := range d.plot.series {
		if x.kind == sHeat {
			s = x
		}
	}
	p := d.p
	rows := len(s.cells)
	cols := 0
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, r := range s.cells {
		cols = max(cols, len(r))
		for _, v := range r {
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
	}
	if rows == 0 || cols == 0 {
		return
	}
	if math.IsInf(lo, 1) { // nothing but NaN and infinities
		lo, hi = 0, 1
	}
	if hi == lo {
		hi = lo + 1
	}
	yw := 0.0
	for _, c := range d.ch.Y.Categories {
		yw = math.Max(yw, d.measure(c, 0))
	}
	x0, x1 := left+yw+8, right-40
	y0, y1 := top, bottom-d.lh-8
	cw, chh := (x1-x0)/float64(cols), (y1-y0)/float64(rows)
	var hl [4]float64 // the cell under the pointer
	if cw < 2 || chh < 2 {
		return
	}
	dark := p.Theme().Dark
	for r, row := range s.cells {
		y := y0 + float64(r)*chh
		if r < len(d.ch.Y.Categories) && chh >= d.lh {
			d.text(x0-8-d.measure(d.ch.Y.Categories[r], 0), y+chh/2-d.lh/2, d.ch.Y.Categories[r], d.dim, 0)
		}
		for c, v := range row {
			x := x0 + float64(c)*cw
			if math.IsNaN(v) {
				continue
			}
			f := (v - lo) / (hi - lo)
			col := sequential(f*d.prog, dark)
			p.Rect(x+1, y+1, cw-2, chh-2, math.Min(3, cw/4), col)
			t := valueText(&d.ch.Y, v)
			if s.values {
				tw := d.measure(t, 0)
				if tw < cw-4 && d.lh < chh {
					tc := rgb(0xFFFFFF)
					if luma(col) > 150 {
						tc = rgb(0x0B0B0B)
					}
					d.text(x+(cw-tw)/2, y+(chh-d.lh)/2, t, tc, 0)
				}
			}
			head := ""
			if r < len(d.ch.Y.Categories) {
				head = d.ch.Y.Categories[r]
			}
			if c < len(d.ch.X.Categories) {
				head += " · " + d.ch.X.Categories[c]
			}
			d.hits = append(d.hits, chartHit{series: s.name, index: r*cols + c, rect: true, x0: x, y0: y, x1: x + cw, y1: y + chh, text: t, head: head, col: col})
			if h := d.st.hover; h >= 0 && h < len(d.st.hits) && d.st.hits[h].index == r*cols+c && d.st.hits[h].rect && d.st.hits[h].series == s.name {
				hl = [4]float64{x, y, cw, chh} // outlined after all, over the cells about it
			}
		}
	}
	if hl[2] > 0 {
		p.StrokeRect(hl[0]+0.5, hl[1]+0.5, hl[2]-1, hl[3]-1, math.Min(4, hl[2]/4), -2, d.ink)
	}
	last := math.Inf(-1)
	for c := range cols {
		if c < len(d.ch.X.Categories) {
			t := d.ch.X.Categories[c]
			w := d.measure(t, 0)
			x := x0 + (float64(c)+0.5)*cw - w/2
			if x > last+6 {
				d.text(x, y1+6, t, d.dim, 0)
				last = x + w
			}
		}
	}
	// the scale
	sx := right - 28
	for k := range 40 {
		f := 1 - float64(k)/40
		p.Rect(sx, y0+float64(k)*(y1-y0)/40, 10, (y1-y0)/40+0.5, 0, sequential(f, dark))
	}
	ht, lt := valueText(&d.ch.Y, hi), valueText(&d.ch.Y, lo)
	d.text(sx-2-d.measure(ht, 0)+12, y0-d.lh-2, ht, d.dim, 0)
	d.text(sx-2-d.measure(lt, 0)+12, y1+2, lt, d.dim, 0)
}

// --- The tooltip -------------------------------------------------------------------------

func (d *chartDraw) drawTooltip() {
	if d.finTip() {
		d.drawFinTip()
		return
	}
	st := d.st
	p, th := d.p, d.p.Theme()
	type row struct {
		col   color.NRGBA
		value string
		name  string
		box   bool // a square of its colour (a bar, a slice), not a line
	}
	var head string
	var rows []row
	g := &d.g
	switch {
	case st.sharedOn && d.plot.cartesian():
		x := st.shared
		px := g.px(x)
		p.Line(px, g.y0, px, g.y1, -1, mixed(d.ink, d.surf, 0.35))
		head = d.xText(x)
		for _, s := range d.plot.series {
			if !d.shown(s) || s.kind == sBoxes || s.kind == sCandles {
				continue
			}
			k := slices.Index(s.xs, x)
			if k < 0 || k >= len(s.ys) || math.IsNaN(s.ys[k]) {
				continue
			}
			col := d.colorOf(s)
			v := s.ys[k]
			// the marker where the line is
			for _, h := range d.hits {
				if h.series == s.name && h.index == k && !h.rect {
					p.Circle(h.x, h.y, 6, d.surf)
					p.Circle(h.x, h.y, 4, col)
				}
			}
			rows = append(rows, row{col, d.valText(s, v), s.name, s.kind == sBars || s.kind == sWaterfall})
		}
	case st.hover >= 0 && st.hover < len(d.hits):
		h := d.hits[st.hover]
		if !h.rect && !h.slice {
			p.Circle(h.x, h.y, 7, d.surf)
			p.Circle(h.x, h.y, 5, h.col)
		}
		if h.text == "" && h.head == "" { // a breadcrumb: nothing to tell
			return
		}
		head = h.head
		name := h.series
		if name == h.head {
			name = ""
		}
		if h.text != "" || len(h.more) == 0 {
			rows = append(rows, row{h.col, h.text, name, h.rect || h.slice})
		}
		for _, m := range h.more {
			rows = append(rows, row{value: m[0], name: m[1]})
		}
	default:
		return
	}
	if len(rows) == 0 {
		return
	}
	// the box near the pointer, inside the chart
	pad := 8.0
	w := d.measure(head, 0)
	for _, r := range rows {
		w = math.Max(w, 22+d.measure(r.value, Bold)+8+d.measure(r.name, 0))
	}
	h := float64(len(rows)) * (d.lh + 4)
	if head != "" {
		h += d.lh + 4
	}
	w, h = w+2*pad, h+2*pad-4
	px, py := d.st.pointer()
	x, y := px+16, py+16
	if x+w > d.w-2 {
		x = px - 16 - w
	}
	if y+h > d.h-2 {
		y = py - 16 - h
	}
	x, y = math.Max(2, x), math.Max(2, y)
	p.Rect(x+1, y+2, w, h, th.Radius+2, color.NRGBA{0, 0, 0, 30})
	p.Rect(x, y, w, h, th.Radius+2, th.Popup)
	p.StrokeRect(x, y, w, h, th.Radius+2, -1, th.Border)
	ty := y + pad
	if head != "" {
		d.text(x+pad, ty, head, d.dim, 0)
		ty += d.lh + 4
	}
	for _, r := range rows {
		switch {
		case r.col.A != 0 && r.box:
			p.Rect(x+pad+2, ty+d.lh/2-5, 10, 10, 2, r.col)
		case r.col.A != 0:
			p.Line(x+pad, ty+d.lh/2, x+pad+14, ty+d.lh/2, 2, r.col)
		}
		vw := d.text(x+pad+22, ty, r.value, d.ink, Bold)
		d.text(x+pad+22+vw+8, ty, r.name, d.dim, 0)
		ty += d.lh + 4
	}
}

// pointer is where the pointer was over the chart
func (st *chartState) pointer() (float64, float64) { return st.px, st.py }
