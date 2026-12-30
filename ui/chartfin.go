package ui

import (
	"image/color"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"
)

// The charts of markets: candles and bars of prices, volume, columns of
// an indicator, the depth of an order book; the axis of trading time
// without gaps, the crosshair, the labels of the last values. The marks
// of prices are drawn on whole pixels of the screen: their edges are
// sharp, the candles of one width.

const (
	candleFilled uint8 = iota
	candleHollow
	candleBars
)

// --- The series ------------------------------------------------------------------------

// finBars is a series of thin bars from 0, one a period: volume, the
// columns of an indicator
type finBars struct {
	open, close []float64 // volume: the prices of the period, for its colour
	volume      bool
}

// Volume is bars of the volume traded in each period, in the colour of
// the period's rise or fall: close against open (open nil: against the
// last close). Usually in a Pane of its own, or Overlay at the foot of the
// prices.
func (p *Plot) Volume(name string, xs, volume, open, close []float64) *Series {
	if xs == nil {
		xs = seq(len(volume))
	}
	s := &Series{kind: sOwn, name: name, xs: xs, ys: volume}
	s.own = &seriesOwn{mark: drawFinBars, points: finBarPoints, legend: finLegend, zero: true, shared: true, order: -2,
		data: &finBars{open: open, close: close, volume: true}}
	return p.add(s)
}

// Columns are bars of the values from 0, one a period, in the colour of
// their sign (Colors): the histogram of a MACD
func (p *Plot) Columns(name string, xs, values []float64) *Series {
	if xs == nil {
		xs = seq(len(values))
	}
	s := &Series{kind: sOwn, name: name, xs: xs, ys: values}
	s.own = &seriesOwn{mark: drawFinBars, points: finBarPoints, legend: finLegend, zero: true, shared: true, order: -1,
		data: &finBars{}}
	return p.add(s)
}

func finBarPoints(s *Series, add func(x, y float64)) {
	n := min(len(s.xs), len(s.ys))
	for i := range n {
		add(s.xs[i], s.ys[i])
	}
	if n > 0 {
		a, b := padsOf(s.xs[:n], false)
		add(a, math.NaN())
		add(b, math.NaN())
	}
}

func finLegend(d *chartDraw, s *Series) []legendEntry {
	if s.name == "" {
		return nil
	}
	up, _ := d.upDown(s)
	if s.col.A != 0 {
		up = s.col
	}
	var g uint8 = glyphColumns
	if fb, ok := s.ownData().(*finBars); ok && fb.volume {
		g = glyphVolume
	}
	return []legendEntry{{name: s.name, col: up, shown: d.shown(s), glyph: g}}
}

// the small pictures of the legend of markets' series
const (
	glyphCandle uint8 = 1 + iota
	glyphHollow
	glyphOHLC
	glyphVolume
	glyphColumns
)

// candleGlyph is the picture of candles in the legend, of their look
func candleGlyph(s *Series) uint8 {
	switch s.look {
	case candleHollow:
		return glyphHollow
	case candleBars:
		return glyphOHLC
	}
	return glyphCandle
}

// legendGlyph draws a small picture of a series of markets, 10 wide from
// x, about the middle cy: a candle, a bar, the bars of volume
func (d *chartDraw) legendGlyph(glyph uint8, x, cy float64, col color.NRGBA) {
	p := d.p
	x, cy = math.Round(x), math.Round(cy)
	switch glyph {
	case glyphCandle, glyphHollow:
		p.Rect(x+4.5, cy-6, 1, 12, 0, col) // the wick
		if glyph == glyphHollow {
			p.Rect(x+2, cy-3, 6, 7, 0, d.surf)
			p.StrokeRect(x+2.5, cy-2.5, 5, 6, 0, 1, col)
		} else {
			p.Rect(x+2, cy-3, 6, 7, 1, col)
		}
	case glyphOHLC:
		p.Rect(x+4, cy-6, 1.5, 12, 0, col)
		p.Rect(x+1, cy-2, 3, 1.5, 0, col)
		p.Rect(x+5.5, cy+1, 3, 1.5, 0, col)
	case glyphVolume:
		for i, h := range []float64{6, 10, 4} {
			p.Rect(x+float64(i)*3.5, cy+5-h, 2.5, h, 0, col)
		}
	default: // columns about 0
		for i, h := range []float64{5, 3, -4} {
			y := cy - h
			if h < 0 {
				y = cy
			}
			p.Rect(x+float64(i)*3.5, y, 2.5, math.Abs(h), 0, col)
		}
	}
}

// upDown are the colours of a rise and a fall of a series
func (d *chartDraw) upDown(s *Series) (color.NRGBA, color.NRGBA) {
	up, down := s.up, s.down
	if up.A == 0 {
		up = d.p.Theme().Success
	}
	if down.A == 0 {
		down = d.p.Theme().Danger
	}
	return up, down
}

// --- Pixels -------------------------------------------------------------------------------

// scale is the screen's pixels in a logical one
func (d *chartDraw) scale() float64 {
	if s := d.p.c.scale; s > 0 {
		return s
	}
	return 1
}

// rectPx fills a rectangle given in the screen's pixels
func (d *chartDraw) rectPx(x0, y0, x1, y1 float64, col color.NRGBA) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	sc := d.scale()
	d.p.Rect(x0/sc, y0/sc, (x1-x0)/sc, (y1-y0)/sc, 0, col)
}

// visible is the range of the indices of the sorted xs inside the plot,
// with one more at each end
func (d *chartDraw) visible(xs []float64) (int, int) {
	g := &d.g
	if !slices.IsSorted(xs) {
		return 0, len(xs)
	}
	lo, hi := g.toX(g.x0), g.toX(g.x1)
	if lo > hi {
		lo, hi = hi, lo
	}
	a := sort.SearchFloat64s(xs, lo)
	b := sort.SearchFloat64s(xs, hi)
	return max(0, a-1), min(len(xs), b+1)
}

// stepPx is the room between two neighbouring xs on the screen, in its
// pixels: the most usual one of what is shown
func (d *chartDraw) stepPx(xs []float64) float64 {
	g := &d.g
	sc := d.scale()
	if len(xs) < 2 {
		w := (g.x1 - g.x0) * sc
		if g.xidx != nil || len(xs) == 1 {
			// one period of the axis, if it has a size
			if k := math.Abs(g.px(xs[0]+1)-g.px(xs[0])) * sc; len(xs) == 1 && g.xidx == nil && k > 0 && k < w {
				return k
			}
		}
		return w / 3
	}
	a, b := d.visible(xs)
	b = min(b, len(xs)-1)
	stride := max(1, (b-a)/256)
	var steps []float64
	for i := a; i < b; i += stride {
		if v := math.Abs(g.px(xs[i+1])-g.px(xs[i])) * sc; v > 0 && !math.IsInf(v, 0) {
			steps = append(steps, v)
		}
	}
	if len(steps) == 0 {
		for i := 0; i+1 < len(xs) && len(steps) < 256; i++ {
			if v := math.Abs(g.px(xs[i+1])-g.px(xs[i])) * sc; v > 0 && !math.IsInf(v, 0) {
				steps = append(steps, v)
			}
		}
	}
	if len(steps) == 0 {
		return (g.x1 - g.x0) * sc / 3
	}
	slices.Sort(steps)
	return steps[len(steps)/2]
}

// padsOf are the ends of the xs and half a period beyond them; gapless:
// by the periods at the ends, which the axis spaces as all the others
func padsOf(xs []float64, gapless bool) (float64, float64) {
	n := len(xs)
	if n == 0 {
		return math.NaN(), math.NaN()
	}
	lo, hi := slices.Min(xs), slices.Max(xs)
	if n == 1 || !(hi > lo) {
		return lo - 0.5, hi + 0.5
	}
	if gapless && slices.IsSorted(xs) {
		return xs[0] - (xs[1]-xs[0])/2, xs[n-1] + (xs[n-1]-xs[n-2])/2
	}
	step := math.Inf(1)
	for i := 1; i < n; i++ {
		if v := math.Abs(xs[i] - xs[i-1]); v > 0 && v < step {
			step = v
		}
	}
	return lo - step/2, hi + step/2
}

// xPads are where X starts and ends for marks of a period at the xs
func (d *chartDraw) xPads(xs []float64) (float64, float64) {
	clean := slices.DeleteFunc(slices.Clone(xs), func(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) })
	return padsOf(clean, d.ch.X.Gapless)
}

// widths are a mark's width and its line's in the screen's pixels, of
// the same parity so that the line is in the middle; ok false: too thin
// for marks of their own
func (d *chartDraw) widths(step, part float64) (body, line float64, ok bool) {
	sc := d.scale()
	line = math.Max(1, math.Floor(sc))
	if step < 2.5*line {
		return line, line, false
	}
	body = math.Min(math.Floor(step*part), math.Round(24*sc))
	if int(body-line)%2 != 0 {
		body--
	}
	return math.Max(body, line), line, true
}

// overlayRoom lowers the start of a pane's scale so that its data stays
// above the series overlaid at its foot
func (d *chartDraw) overlayRoom(pd *paneDraw, lo, hi float64) float64 {
	share := d.overlayShare(pd)
	if share == 0 || share >= 0.9 || !(hi > lo) || pd.ax.viewOn || pd.ax.Min != 0 || pd.ax.Max != 0 || pd.ax.Log && !(lo > 0) {
		return lo
	}
	k := share * 0.85 / (1 - share*0.85) // the bars' tops may reach into the prices a little
	x, y := tf(lo, pd.ax.Log), tf(hi, pd.ax.Log)
	return itf(x-(y-x)*k, pd.ax.Log)
}

// overlayShare is the largest share of the series overlaid at the foot of a pane
func (d *chartDraw) overlayShare(pd *paneDraw) float64 {
	share := 0.0
	for _, s := range d.plot.series {
		if s.overlay > 0 && d.shown(s) && (s.pane == pd.paneIndex || len(d.plot.panes) == 0 || d.g.horiz) {
			share = math.Max(share, s.overlay)
		}
	}
	return share
}

// overlayTop is the height where the room made by overlayRoom starts: the
// scale has no labels under it, beside the overlaid bars (+Inf: none)
func (d *chartDraw) overlayTop(pd *paneDraw) float64 {
	g := &d.g
	share := d.overlayShare(pd)
	if share == 0 || share >= 0.9 || g.horiz || pd.ax.viewOn || pd.ax.Min != 0 || pd.ax.Max != 0 {
		return math.Inf(1)
	}
	return g.y1 - share*(g.y1-g.y0)
}

// --- Candles and bars ------------------------------------------------------------------

func (d *chartDraw) drawCandles(s *Series) {
	g := &d.g
	n := min(len(s.xs), len(s.ys), len(s.open), len(s.hi), len(s.lo))
	if n == 0 {
		return
	}
	sc := d.scale()
	up, down := d.upDown(s)
	step := d.stepPx(s.xs[:n])
	part := 0.7
	if s.look == candleBars {
		part = 0.8
	}
	bw, lw, ok := d.widths(step, part)
	a, b := d.visible(s.xs[:n])
	yOf := func(v float64) float64 { return math.Round(g.py(v, s.y2) * sc) }
	bad := func(i int) bool {
		for _, v := range []float64{s.open[i], s.hi[i], s.lo[i], s.ys[i], s.xs[i]} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return true
			}
		}
		return false
	}
	if !ok { // thinner than a pixel or two: a line from the low to the high a column
		col, hi, lo, o, c := math.NaN(), 0.0, 0.0, 0.0, 0.0
		flush := func() {
			if !math.IsNaN(col) {
				cc := up
				if c < o {
					cc = down
				}
				d.rectPx(col, hi, col+lw, math.Max(lo, hi+lw), cc)
			}
		}
		for i := a; i < b; i++ {
			if bad(i) {
				continue
			}
			x := math.Round(g.px(s.xs[i])*sc - lw/2)
			yh, yl := yOf(s.hi[i]), yOf(s.lo[i])
			if x != col {
				flush()
				col, hi, lo, o = x, yh, yl, s.open[i]
			}
			hi, lo, c = math.Min(hi, yh), math.Max(lo, yl), s.ys[i]
			d.candleHit(s, i, up, down, (x-2)/sc, (x+lw+2)/sc)
		}
		flush()
		return
	}
	for i := a; i < b; i++ {
		if bad(i) {
			continue
		}
		o, h, l, c := s.open[i], s.hi[i], s.lo[i], s.ys[i]
		col := up
		if c < o {
			col = down
		}
		wx := math.Round(g.px(s.xs[i])*sc - lw/2) // the wick's left edge
		x0, x1 := wx-(bw-lw)/2, wx+lw+(bw-lw)/2
		yo, yc := yOf(o), yOf(c)
		top, bot := math.Min(yo, yc), math.Max(yo, yc)
		if bot-top < lw {
			bot = top + lw
		}
		yh, yl := math.Min(yOf(h), top), math.Max(yOf(l), bot)
		switch {
		case s.look == candleBars:
			d.rectPx(wx, yh, wx+lw, math.Max(yl, yh+lw), col)
			if bw >= lw+2 {
				d.rectPx(x0, yo-math.Floor(lw/2), wx, yo-math.Floor(lw/2)+lw, col)
				d.rectPx(wx+lw, yc-math.Floor(lw/2), x1, yc-math.Floor(lw/2)+lw, col)
			}
		default:
			d.rectPx(wx, yh, wx+lw, top, col) // the wicks above and below the body
			d.rectPx(wx, bot, wx+lw, yl, col)
			if s.look == candleHollow && c >= o && bw >= 3*lw && bot-top >= 3*lw {
				d.rectPx(x0, top, x1, top+lw, col)
				d.rectPx(x0, bot-lw, x1, bot, col)
				d.rectPx(x0, top+lw, x0+lw, bot-lw, col)
				d.rectPx(x1-lw, top+lw, x1, bot-lw, col)
			} else {
				d.rectPx(x0, top, x1, bot, col)
			}
		}
		d.candleHit(s, i, up, down, math.Min(x0, wx-2)/sc, math.Max(x1, wx+lw+2)/sc)
	}
}

func (d *chartDraw) candleHit(s *Series, i int, up, down color.NRGBA, x0, x1 float64) {
	if len(d.hits) >= 20000 {
		return
	}
	g := &d.g
	c := up
	if s.ys[i] < s.open[i] {
		c = down
	}
	y0, y1 := g.py(s.hi[i], s.y2), g.py(s.lo[i], s.y2)
	// No text: the tooltip of candles is finTip's, made of the series for
	// the one hovered (candleRows); written here it was a date and a value
	// formatted for each of thousands of candles in every pass.
	d.hits = append(d.hits, chartHit{series: s.name, index: i, rect: true, x0: x0, y0: math.Min(y0, y1), x1: x1, y1: math.Max(y0, y1), col: c})
}

// drawFinBars draws volume and columns
func drawFinBars(d *chartDraw, s *Series) {
	g := &d.g
	fb := s.ownData().(*finBars)
	n := min(len(s.xs), len(s.ys))
	if n == 0 {
		return
	}
	sc := d.scale()
	up, down := d.upDown(s)
	if s.col.A != 0 && fb.volume {
		up, down = s.col, s.col
	}
	alpha := uint8(255)
	if fb.volume {
		alpha = 120
		if s.overlay > 0 {
			alpha = 90
		}
	}
	up.A, down.A = uint8(int(up.A)*int(alpha)/255), uint8(int(down.A)*int(alpha)/255)
	colOf := func(i int) color.NRGBA {
		switch {
		case !fb.volume:
			if s.ys[i] < 0 {
				return down
			}
		case i < len(fb.close) && i < len(fb.open) && fb.open[i] == fb.open[i]: // not NaN
			if fb.close[i] < fb.open[i] {
				return down
			}
		case i < len(fb.close) && i > 0:
			if fb.close[i] < fb.close[i-1] {
				return down
			}
		}
		return up
	}
	zero := math.Max(g.ylo, math.Min(0, g.yhi))
	if g.ylog {
		zero = g.ylo
	}
	y0 := math.Round(g.py(zero, s.y2) * sc)
	bw, lw, ok := d.widths(d.stepPx(s.xs[:n]), 0.7)
	if !ok {
		bw = lw
	}
	a, b := d.visible(s.xs[:n])
	lastCol, lastTop := math.NaN(), 0.0
	ax := d.yAxisOf(s)
	for i := a; i < b; i++ {
		v := s.ys[i]
		if math.IsNaN(v) || math.IsInf(v, 0) || math.IsNaN(s.xs[i]) {
			continue
		}
		wx := math.Round(g.px(s.xs[i])*sc - lw/2)
		x0, x1 := wx-(bw-lw)/2, wx+lw+(bw-lw)/2
		y := math.Round(g.py(v, s.y2) * sc)
		if v != 0 && math.Abs(y-y0) < 1 { // never lost
			y = y0 - 1
			if v < 0 && !g.yinv {
				y = y0 + 1
			}
		}
		top, bot := math.Min(y, y0), math.Max(y, y0)
		if !ok && x0 == lastCol { // many in a column: the tallest
			if top >= lastTop {
				continue
			}
		}
		lastCol, lastTop = x0, top
		d.rectPx(x0, top, x1, bot, colOf(i))
		if len(d.hits) < 20000 {
			c := colOf(i)
			c.A = 255
			d.hits = append(d.hits, chartHit{series: s.name, index: i, rect: true, x0: math.Min(x0, wx-2) / sc, y0: top / sc,
				x1: math.Max(x1, wx+lw+2) / sc, y1: math.Max(bot, top+3) / sc, text: d.finValue(ax, v), head: d.xText(s.xs[i]), col: c})
		}
	}
}

// drawOverlay draws a series in the foot of its plot, on its own scale
func (d *chartDraw) drawOverlay(s *Series, stacks map[string]map[float64][2]float64) {
	g := &d.g
	saved := *g
	_, _, lo, hi, lo2, hi2, zero := d.ranges(-1, s)
	if s.y2 {
		lo, hi = lo2, hi2
	}
	if math.IsInf(lo, 1) {
		return
	}
	if zero {
		lo, hi = math.Min(lo, 0), math.Max(hi, 0)
	}
	if !(hi > lo) {
		hi = lo + 1
	}
	g.y0 = g.y1 - s.overlay*(g.y1-g.y0)
	g.ylo, g.yhi, g.ylog, g.yinv = lo, hi, false, false
	g.y2lo, g.y2hi, g.y2log = lo, hi, false
	d.drawSeries(s, stacks)
	*g = saved
}

// --- The depth of an order book ------------------------------------------------------

type depthSide struct {
	bids bool
	at   []int // the places in the program's data of the points, in their order of price
}

// Bids are the buy orders of a book, prices and sizes: drawn as a step
// area of their sums from the best price down, to the left of the middle
// price. With Asks: a depth chart.
func (p *Plot) Bids(name string, prices, sizes []float64) *Series {
	return p.depth(name, prices, sizes, true)
}

// Asks are the sell orders of a book: the sums from the best price up,
// to the right of the middle price
func (p *Plot) Asks(name string, prices, sizes []float64) *Series {
	return p.depth(name, prices, sizes, false)
}

func (p *Plot) depth(name string, prices, sizes []float64, bids bool) *Series {
	type order struct {
		p, s float64
		i    int // its place in the program's data
	}
	var os []order
	for i := range min(len(prices), len(sizes)) {
		if v, z := prices[i], sizes[i]; !math.IsNaN(v) && !math.IsInf(v, 0) && !math.IsNaN(z) && !math.IsInf(z, 0) && z > 0 {
			os = append(os, order{v, z, i})
		}
	}
	// from the best price away
	slices.SortFunc(os, func(a, b order) int {
		if bids {
			return cmpF(b.p, a.p)
		}
		return cmpF(a.p, b.p)
	})
	xs, ys := make([]float64, len(os)), make([]float64, len(os))
	at := make([]int, len(os))
	sum := 0.0
	for i, o := range os {
		if finite(sum + o.s) { // beyond the floats: the sum stays
			sum += o.s
		}
		xs[i], ys[i], at[i] = o.p, sum, o.i
	}
	s := &Series{kind: sOwn, name: name, xs: xs, ys: ys}
	s.own = &seriesOwn{mark: drawDepth, legend: depthLegend, zero: true, order: -1, data: &depthSide{bids: bids, at: at},
		extent: func(s *Series, addX func(float64), addY func(float64)) {
			for i := range s.xs {
				addX(s.xs[i])
				addY(s.ys[i])
			}
		}}
	return p.add(s)
}

func depthLegend(d *chartDraw, s *Series) []legendEntry {
	if s.name == "" {
		return nil
	}
	return []legendEntry{{name: s.name, col: d.depthColor(s), shown: d.shown(s)}}
}

func (d *chartDraw) depthColor(s *Series) color.NRGBA {
	if s.col.A != 0 {
		return s.col
	}
	up, down := d.upDown(s)
	if s.ownData().(*depthSide).bids {
		return up
	}
	return down
}

// depthMid is the middle between the best bid and the best ask
func (d *chartDraw) depthMid() (float64, bool) {
	bid, ask := math.NaN(), math.NaN()
	for _, s := range d.plot.series {
		if s.kind != sOwn || len(s.xs) == 0 {
			continue
		}
		if ds, ok := s.ownData().(*depthSide); ok {
			if ds.bids {
				bid = s.xs[0]
			} else {
				ask = s.xs[0]
			}
		}
	}
	if math.IsNaN(bid) || math.IsNaN(ask) {
		return 0, false
	}
	return (bid + ask) / 2, true
}

func drawDepth(d *chartDraw, s *Series) {
	g, p := &d.g, d.p
	if len(s.xs) == 0 {
		return
	}
	col := d.depthColor(s)
	mid, ok := d.depthMid()
	if !ok {
		mid = s.xs[0]
	}
	zero := math.Max(g.ylo, math.Min(0, g.yhi))
	var t Path
	x, y := g.pt(mid, zero, s.y2)
	t.MoveTo(x, y)
	x, _ = g.pt(s.xs[0], 0, s.y2)
	t.LineTo(x, y)
	prev := zero
	for i := range s.xs {
		x, _ := g.pt(s.xs[i], 0, s.y2)
		t.LineTo(x, g.py(prev, s.y2))
		t.LineTo(x, g.py(s.ys[i], s.y2))
		prev = s.ys[i]
	}
	// the last sum holds to the edge of the plot
	edge := g.x0
	if !s.ownData().(*depthSide).bids {
		edge = g.x1
	}
	if g.xinv {
		edge = g.x0 + g.x1 - edge
	}
	t.LineTo(edge, g.py(prev, s.y2))
	line := t
	t.LineTo(edge, y)
	t.Close()
	fc := col
	fc.A = 50
	p.Fill(&t, fc)
	p.Stroke(&line, Stroke{Width: -2}, col)
	at := s.ownData().(*depthSide).at
	for i := range s.xs {
		x, y := g.pt(s.xs[i], s.ys[i], s.y2)
		if len(d.hits) < 20000 {
			d.hits = append(d.hits, chartHit{series: s.name, index: at[i], x: x, y: y, text: valueText(d.yAxisOf(s), s.ys[i]),
				head: valueText(&d.ch.X, s.xs[i]), col: col})
		}
	}
	if ok && s.ownData().(*depthSide).bids { // the middle, once
		x := math.Round(g.px(mid)) + 0.5
		p.DashLine(x, g.y0, x, g.y1, -1, 4, d.dim)
		t := valueText(&d.ch.X, mid)
		w := d.measure(t, Bold)
		p.Rect(x-w/2-4, g.y0, w+8, d.lh+2, 3, d.surf)
		d.text(x-w/2, g.y0+1, t, d.ink, Bold)
	}
}

// --- The axis of trading time -------------------------------------------------------

// allXs are the xs of all the series, sorted, once each
func (d *chartDraw) allXs() []float64 {
	var first []float64
	same := true
	for _, s := range d.plot.series {
		if len(s.xs) == 0 {
			continue
		}
		if first == nil {
			first = s.xs
		} else if len(s.xs) != len(first) || &s.xs[0] != &first[0] {
			same = false
		}
	}
	if same && first != nil && sortedUnique(first) {
		return first
	}
	var all []float64
	for _, s := range d.plot.series {
		for _, x := range s.xs {
			if !math.IsNaN(x) && !math.IsInf(x, 0) {
				all = append(all, x)
			}
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}

func sortedUnique(xs []float64) bool {
	for i := 1; i < len(xs); i++ {
		if !(xs[i] > xs[i-1]) {
			return false
		}
	}
	return len(xs) > 0 && !math.IsNaN(xs[0]) && !math.IsInf(xs[0], 0) && !math.IsInf(xs[len(xs)-1], 0)
}

// idxOf is the place of x among the sorted xs: its index, between two the
// part of the way; beyond the ends by the period at the end
func idxOf(xs []float64, x float64) float64 {
	n := len(xs)
	if math.IsNaN(x) {
		return x
	}
	k, hi := 0, n // the first not below x
	for k < hi {
		m := int(uint(k+hi) >> 1)
		if xs[m] < x {
			k = m + 1
		} else {
			hi = m
		}
	}
	switch {
	case k == 0:
		return (x - xs[0]) / (xs[1] - xs[0])
	case k >= n:
		return float64(n-1) + (x-xs[n-1])/(xs[n-1]-xs[n-2])
	}
	return float64(k-1) + (x-xs[k-1])/(xs[k]-xs[k-1])
}

// idxTo is the value at the place f of idxOf
func idxTo(xs []float64, f float64) float64 {
	n := len(xs)
	switch {
	case math.IsNaN(f):
		return f
	case f <= 0:
		return xs[0] + f*(xs[1]-xs[0])
	case f >= float64(n-1):
		return xs[n-1] + (f-float64(n-1))*(xs[n-1]-xs[n-2])
	}
	k := int(f)
	return xs[k] + (f-float64(k))*(xs[k+1]-xs[k])
}

// tickWeight is how strong a boundary of time lies between two bars
func tickWeight(t, prev time.Time) int {
	return tickWeightOf(fieldsOf(t), fieldsOf(prev))
}

// timeFields are the parts of a local time tickWeight compares
type timeFields struct {
	unix     int64
	year, yd int
	month    time.Month
	wd       time.Weekday
	minute   int // of the day
}

// fieldsOf finds the zone of t once: each of Year, Month, Weekday... of a
// local time looks for it again, slowly for a time outside the zone's
// present period (all of a history of years)
func fieldsOf(t time.Time) timeFields {
	_, off := t.Zone()
	u := t.UTC().Add(time.Duration(off) * time.Second) // its wall clock, as UTC
	h, m, _ := u.Clock()
	return timeFields{unix: t.Unix(), year: u.Year(), yd: u.YearDay(), month: u.Month(), wd: u.Weekday(), minute: h*60 + m}
}

func tickWeightOf(t, prev timeFields) int {
	switch {
	case t.year != prev.year:
		return 8
	case t.month != prev.month:
		return 7
	case t.yd != prev.yd && (t.wd < prev.wd || t.unix-prev.unix >= 7*24*3600):
		return 6 // a week: the labels of days are a week apart when they are many
	case t.yd != prev.yd:
		return 5
	}
	m0, m1 := prev.minute, t.minute
	for i, k := range []int{60, 30, 15, 5, 1} {
		if m1/k != m0/k {
			return 4 - i
		}
	}
	return -1
}

// gaplessTicks are the labels of a gapless axis: on the bars that start
// a year, a month, a day, an hour..., the strongest first, as many as
// leave room between them
func (d *chartDraw) gaplessTicks() ([]float64, []string) {
	g := &d.g
	xs := g.xidx
	a := max(0, int(math.Ceil(idxOf(xs, math.Min(g.xlo, g.xhi))-1e-9)))
	b := min(len(xs)-1, int(math.Floor(idxOf(xs, math.Max(g.xlo, g.xhi))+1e-9)))
	if a > b {
		return nil, nil
	}
	ax := g.xax
	if !ax.Time {
		vt, _ := niceTicks(float64(a), float64(b), max(2, int((g.x1-g.x0)/100)))
		var ts []float64
		var ss []string
		for _, v := range vt {
			if k := int(math.Round(v)); k >= a && k <= b && math.Abs(v-float64(k)) < 1e-9 {
				ts = append(ts, xs[k])
				if ax.Format != nil {
					ss = append(ss, ax.Format(xs[k]))
				} else {
					ss = append(ss, valueText(nil, xs[k]))
				}
			}
		}
		return ts, ss
	}
	daily := (xs[len(xs)-1]-xs[0])/float64(len(xs)-1) >= 20*3600
	type cand struct {
		i, w int
		x    float64
		s    string
		half float64
	}
	// the label of a candidate, written only for those tried: of thousands
	// of bars a few have room
	label := func(c cand) string {
		if ax.Format != nil {
			return ax.Format(xs[c.i])
		}
		t := time.Unix(int64(math.Round(xs[c.i])), 0)
		switch w := c.w; {
		case c.i == 0: // the first bar starts a day
			return localTime(t, "Jan 2")
		case w == 8:
			return t.Format("2006")
		case w == 7:
			return localTime(t, "Jan")
		case (w == 5 || w == 6) && daily:
			return t.Format("2")
		case w == 5 || w == 6:
			return localTime(t, "Jan 2")
		}
		return t.Format("15:04")
	}
	fields := func(i int) timeFields { return fieldsOf(time.Unix(int64(math.Round(xs[i])), 0)) }
	var cs []cand
	stride := max(1, (b-a)/4000) // a pass over what is shown, not more
	var prev timeFields          // of the bar stride before i
	for i := a; i <= b; i += stride {
		if i == 0 {
			cs = append(cs, cand{i: 0, w: 6, x: g.px(xs[0])})
			prev = fields(0)
			continue
		}
		if i == a { // the bar before is not of a turn before; none before the first
			prev = fields(max(0, i-stride))
		}
		t := fields(i)
		w := tickWeightOf(t, prev)
		prev = t
		if w < 0 {
			continue
		}
		cs = append(cs, cand{i: i, w: w, x: g.px(xs[i])})
	}
	slices.SortStableFunc(cs, func(p, q cand) int { return q.w - p.w })
	var placed []cand
	full := -1 // the weight at which some had no room: none weaker then, so that they stay even
	for _, c := range cs {
		if full >= 0 && c.w < full {
			break
		}
		c.s = label(c)
		c.half = d.measure(c.s, 0) / 2
		if c.i == 0 && !g.xinv { // the start: moved in from the edge, as drawn
			c.x = math.Max(c.x, g.x0-8+c.half)
		}
		if c.x-c.half < g.x0-8 || c.x+c.half > g.x1+8 {
			continue
		}
		fits := true
		for _, o := range placed {
			if math.Abs(c.x-o.x) < c.half+o.half+14 {
				fits = false
				break
			}
		}
		if fits {
			placed = append(placed, c)
		} else if full < 0 {
			full = c.w
		}
	}
	slices.SortFunc(placed, func(p, q cand) int { return p.i - q.i })
	if g.xinv {
		slices.Reverse(placed) // the first from the left
	}
	// the first says the larger unit too, as the boundaries after it: the
	// year of a month, the month of a day, the day of a time; the next
	// makes room for it, if not stronger: then that one is the first
	for ax.Format == nil && len(placed) > 0 {
		c := &placed[0]
		t := time.Unix(int64(math.Round(xs[c.i])), 0)
		var s string
		switch {
		case c.w == 7:
			s = localTime(t, "Jan 2006")
		case (c.w == 5 || c.w == 6) && daily:
			s = localTime(t, "Jan 2")
		case c.w >= 0 && c.w <= 4:
			s = localTime(t, "Jan 2 15:04")
		}
		if s == "" || s == c.s {
			break
		}
		half := d.measure(s, 0) / 2
		l := math.Max(g.x0-8, math.Min(c.x-half, g.x1+8-2*half))
		for len(placed) > 1 && l+2*half+14 > placed[1].x-placed[1].half && placed[1].w <= c.w {
			placed = slices.Delete(placed, 1, 2)
		}
		if len(placed) == 1 || l+2*half+14 <= placed[1].x-placed[1].half {
			c.s, c.half = s, half
			break
		}
		placed = placed[1:]
	}
	if g.xinv {
		slices.Reverse(placed)
	}
	ts, ss := make([]float64, len(placed)), make([]string, len(placed))
	for i, c := range placed {
		ts[i], ss[i] = xs[c.i], c.s
	}
	return ts, ss
}

// --- The labels of the last values -------------------------------------------------

type finTag struct {
	pane int
	y    float64
	text string
	col  color.NRGBA
	line bool
}

// lastOf is the last value of a series and its colour
func (d *chartDraw) lastOf(s *Series) (float64, color.NRGBA, bool) {
	for i := len(s.ys) - 1; i >= 0; i-- {
		v := s.ys[i]
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		col := d.colorOf(s)
		switch {
		case s.kind == sCandles && i < len(s.open):
			up, down := d.upDown(s)
			col = up
			if v < s.open[i] {
				col = down
			}
		case s.kind == sOwn:
			if _, ok := s.ownData().(*finBars); ok {
				up, down := d.upDown(s)
				col = up
				if v < 0 {
					col = down
				}
			}
		}
		return v, col, true
	}
	return 0, color.NRGBA{}, false
}

// tagText is a value as a label on its scale
func (d *chartDraw) tagText(s *Series, v float64) string { return d.finValue(d.yAxisOf(s), v) }

// finValue writes a value of a market's chart: big ones short
func (d *chartDraw) finValue(a *Axis, v float64) string {
	if a != nil && a.Format != nil {
		return a.Format(v)
	}
	if math.Abs(v) >= 1e5 && !math.IsInf(v, 0) {
		return numText(v, math.Abs(v)/1000, v)
	}
	return valueText(a, v)
}

// tagRoom is the width the labels on the scale need: the last values,
// the crosshair's
func (d *chartDraw) tagRoom(panes []*paneDraw) float64 {
	w := 0.0
	for _, s := range d.plot.series {
		if s.last > 0 && s.overlay == 0 && d.shown(s) {
			if v, _, ok := d.lastOf(s); ok {
				w = math.Max(w, d.measure(d.tagText(s, v), 0)+14)
			}
		}
	}
	if d.ch.Crosshair != CrosshairNone {
		for _, pd := range panes {
			if !pd.ax.Hidden {
				for _, v := range []float64{pd.ylo, pd.yhi} {
					w = math.Max(w, d.measure(d.crossText(pd, v), 0)+14)
				}
			}
		}
	}
	return w
}

// lastTags finds the labels of the last values of a pane's series
func (d *chartDraw) lastTags(pd *paneDraw) {
	g := &d.g
	for _, s := range d.plot.series {
		if s.last == 0 || s.overlay > 0 || !d.shown(s) || s.pane != pd.paneIndex && !g.horiz && len(d.plot.panes) > 0 || g.horiz {
			continue
		}
		v, col, ok := d.lastOf(s)
		if !ok {
			continue
		}
		y := g.py(v, s.y2)
		if y < g.y0-1 || y > g.y1+1 {
			continue
		}
		pd.tags = append(pd.tags, math.Max(g.y0+d.lh/2, math.Min(y, g.y1-d.lh/2)))
		d.tags = append(d.tags, finTag{pane: pd.paneIndex, y: y, text: d.tagText(s, v), col: col, line: s.last == 2})
	}
}

// underTag tells whether a label of the scale at ty is not to be
// written: under a tag (a last value's, the crosshair's) or beside the
// series overlaid at the foot
func (d *chartDraw) underTag(pd *paneDraw, ty float64) bool {
	cy := ty + d.lh/2
	near := d.lh*0.85 + 1 // the letters of the label touch the box of the tag
	for _, y := range pd.tags {
		if math.Abs(cy-y) < near {
			return true
		}
	}
	if y, ok := d.crossY(pd); ok && math.Abs(cy-y) < near {
		return true
	}
	return cy > d.overlayTop(pd)
}

// contrastText is white or near black, whichever reads better on bg (the
// contrast of WCAG 2)
func contrastText(bg color.NRGBA) color.NRGBA {
	lin := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	l := 0.2126*lin(bg.R) + 0.7152*lin(bg.G) + 0.0722*lin(bg.B)
	dark := rgb(0x111111)
	ld := 0.2126*lin(dark.R) + 0.7152*lin(dark.G) + 0.0722*lin(dark.B)
	if (1.05)/(l+0.05) >= (l+0.05)/(ld+0.05) {
		return rgb(0xFFFFFF)
	}
	return dark
}

// tagBox draws a label on the scale at the height y, filled with bg
func (d *chartDraw) tagBox(y float64, text string, bg color.NRGBA) {
	g := &d.g
	w := d.measure(text, 0)
	fg := contrastText(bg)
	h := d.lh + 2
	y = math.Round(math.Max(g.y0, math.Min(y-h/2, g.y1-h)))
	x := g.x1 + 3
	if !d.ch.Y.Right {
		x = g.x0 - 3 - (w + 10)
	}
	d.p.Rect(x, y, w+10, h, 3, bg)
	d.text(x+5, y+1, text, fg, 0)
}

func (d *chartDraw) drawTags(pd *paneDraw) {
	g, p := &d.g, d.p
	for _, t := range d.tags {
		if t.pane != pd.paneIndex {
			continue
		}
		if t.line {
			c := t.col
			c.A = 160
			y := math.Round(t.y) + 0.5
			p.DashLine(g.x0, y, g.x1, y, -1, 3, c)
		}
		if !pd.ax.Hidden {
			d.tagBox(t.y, t.text, t.col)
		}
	}
}

// paneLegend writes in the corner of a pane its title and, if the chart
// has no legend of its own, its series, which a click hides
func (d *chartDraw) paneLegend(pd *paneDraw) {
	g, p := &d.g, d.p
	var items []legendEntry
	h := pd.y1 - pd.y0
	if h < 2*d.lh {
		return
	}
	if d.paneLegends && h >= 3*d.lh {
		for _, s := range d.plot.series {
			if s.pane != pd.paneIndex || s.name == "" || pd.paneIndex > 0 && s.name == pd.ax.Title {
				continue
			}
			switch {
			case s.kind == sOwn && s.own.legend != nil:
				items = append(items, s.own.legend(d, s)...)
			case s.kind == sCandles:
				up, _ := d.upDown(s)
				items = append(items, legendEntry{name: s.name, col: up, shown: d.shown(s), glyph: candleGlyph(s)})
			default:
				items = append(items, legendEntry{name: s.name, col: d.colorOf(s), line: s.kind == sLine, shown: d.shown(s)})
			}
		}
	}
	title := ""
	if pd.paneIndex > 0 {
		title = pd.ax.Title
	}
	if title == "" && len(items) == 0 {
		return
	}
	x, y := g.x0+6, g.y0+3
	w := 0.0
	if title != "" {
		w = d.measure(title, Bold) + 12
	}
	n := 0
	for _, it := range items {
		iw := d.measure(it.name, 0) + 30
		if x+w+iw > g.x1-6 {
			break
		}
		w += iw
		n++
	}
	bg := d.surf
	bg.A = 200
	p.Rect(x-4, y-1, w+2, d.lh+2, 3, bg)
	if title != "" {
		x += d.text(x, y, title, d.dim, Bold) + 12
	}
	for _, it := range items[:n] {
		cy := y + d.lh/2
		col := it.col
		tc := d.ink
		if !it.shown {
			col, tc = mixed(d.dim, d.surf, 0.35), d.dim
		}
		if it.line {
			p.Line(x, cy, x+12, cy, 2, col)
		} else if it.glyph != 0 {
			d.legendGlyph(it.glyph, x+1, cy, col)
		} else {
			p.Rect(x+1, cy-4, 9, 9, 2, col)
		}
		tw := d.text(x+17, y, it.name, tc, 0)
		d.legend = append(d.legend, legendItem{it.name, x - 2, y - 2, x + 17 + tw + 2, y + d.lh + 2})
		x += tw + 30
	}
}

// --- The crosshair ------------------------------------------------------------------------

func (d *chartDraw) crossText(pd *paneDraw, v float64) string {
	if pd.ax.Format != nil {
		return pd.ax.Format(v)
	}
	return numText(v, pd.ystep/100, pd.big)
}

// crossY is the height of the crosshair's label on the scale of a pane,
// if it has one: the labels under it are not written
func (d *chartDraw) crossY(pd *paneDraw) (float64, bool) {
	if !d.st.cross || d.ch.Crosshair == CrosshairNone || pd.ax.Hidden || d.g.horiz {
		return 0, false
	}
	g := &d.g
	px, py := d.st.pointer()
	if v, ok := d.plot.nearestX(*g, px, d.ch); ok && d.ch.Crosshair == CrosshairSnap {
		px = g.px(v)
	}
	if px < g.x0 || px > g.x1 || py < pd.y0 || py > pd.y1 {
		return 0, false
	}
	h := d.lh + 2 // where tagBox puts it
	return math.Round(math.Max(g.y0, math.Min(py-h/2, g.y1-h))) + h/2, true
}

func (d *chartDraw) drawCrosshair(panes []*paneDraw, main chartGeom) {
	if !d.st.cross || d.ch.Crosshair == CrosshairNone || len(panes) == 0 {
		return
	}
	g, p := &d.g, d.p
	px, py := d.st.pointer()
	x := g.toX(px)
	if v, ok := d.plot.nearestX(*g, px, d.ch); ok {
		x = v // the label of the nearest bar
		if d.ch.Crosshair == CrosshairSnap {
			px = g.px(v)
		}
	}
	if px < g.x0 || px > g.x1 {
		return
	}
	col := mixed(d.ink, d.surf, 0.5)
	last := panes[len(panes)-1]
	lx := math.Round(px) + 0.5
	p.DashLine(lx, panes[0].y0, lx, last.y1, -1, 4, col)
	for _, pd := range panes {
		if py < pd.y0 || py > pd.y1 {
			continue
		}
		d.usePane(pd, main)
		ly := math.Round(py) + 0.5
		p.DashLine(g.x0, ly, g.x1, ly, -1, 4, col)
		if !pd.ax.Hidden {
			d.tagBox(py, d.crossText(pd, g.toY(py)), d.ink)
		}
	}
	d.usePane(panes[0], main)
	if d.ch.X.Hidden {
		return
	}
	s := d.finXText(x)
	w := d.measure(s, 0) + 10
	bx := math.Max(g.x0-8, math.Min(px-w/2, g.x1+8-w))
	by := last.y1 + 4
	p.Rect(bx, by, w, d.lh+2, 3, d.ink)
	d.text(bx+5, by+1, s, d.surf, 0)
}

// priceText writes a price with the decimals of its scale's steps, and
// one more, the same for all: 101.20, not 101.2
func (d *chartDraw) priceText(s *Series, ax *Axis, v float64) string {
	if ax != nil && ax.Format != nil || math.Abs(v) >= 1e5 || isBad(v) {
		return d.finValue(ax, v)
	}
	dec := 2
	if s.pane < len(d.steps) && d.steps[s.pane] > 0 {
		dec = max(2, min(8, decimalsOf(d.steps[s.pane])+1))
	}
	return groupDigits(strconv.FormatFloat(v, 'f', dec, 64))
}

// daily tells whether the bars are a day or more apart
func (d *chartDraw) daily() bool {
	for _, s := range d.plot.series {
		if n := len(s.xs); n > 1 && slices.IsSorted(s.xs) {
			return (s.xs[n-1]-s.xs[0])/float64(n-1) >= 20*3600
		}
	}
	return false
}

// finXText writes a place of X in full: the date, and the time if not midnight
func (d *chartDraw) finXText(x float64) string {
	ax := &d.ch.X
	if ax.Time && ax.Format == nil {
		t := time.Unix(int64(math.Round(x)), 0)
		if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 || d.daily() {
			return localTime(t, "Mon Jan 2, 2006")
		}
		return localTime(t, "Mon Jan 2, 2006 15:04")
	}
	return d.xText(x)
}

// --- The tooltip of markets ------------------------------------------------------------

// readable is a colour of a series made readable as text on the popup
func (d *chartDraw) readable(c color.NRGBA) color.NRGBA {
	if dark := d.p.Theme().Dark; !dark && luma(c) > 160 || dark && luma(c) < 90 {
		return mixed(c, d.ink, 0.6)
	}
	return c
}

// finTip tells whether the tooltip is the one of markets: rows of names
// and values, beside the pointer at the top of the plot
func (d *chartDraw) finTip() bool {
	if !d.plot.cartesian() || d.ch.Horizontal {
		return false
	}
	if len(d.plot.panes) > 0 || d.ch.Crosshair != CrosshairNone {
		return true
	}
	for _, s := range d.plot.series {
		if s.kind == sCandles {
			return true
		}
		if s.kind == sOwn {
			if _, ok := s.ownData().(*finBars); ok {
				return true
			}
		}
	}
	return false
}

type tipRow struct {
	col    color.NRGBA // of the swatch; none: no swatch
	name   string
	value  string
	valCol color.NRGBA // of the value; none: the text's
	// a second pair in the row
	name2, value2 string
	valCol2       color.NRGBA
}

// candleRows are the rows of a period of candles: its name and change,
// then the open and the high, the low and the close side by side
func (d *chartDraw) candleRows(s *Series, k int) []tipRow {
	if k < 0 || k >= len(s.ys) || k >= len(s.open) || k >= len(s.hi) || k >= len(s.lo) {
		return nil
	}
	ax := d.yAxisOf(s)
	up, down := d.upDown(s)
	o, h, l, c := s.open[k], s.hi[k], s.lo[k], s.ys[k]
	col := up
	if c < o {
		col = down
	}
	name := s.name
	if name == "" {
		name = texts.Close2
	}
	head := tipRow{col: col, name: name, valCol: col}
	if o != 0 && !isBad(o) && !isBad(c) {
		ch := (c - o) / math.Abs(o) * 100
		head.value = strconv.FormatFloat(ch, 'f', 2, 64) + "%"
		if ch >= 0 {
			head.value = "+" + head.value
		}
	}
	return []tipRow{head,
		{name: texts.OHLC[0], value: d.priceText(s, ax, o), name2: texts.OHLC[1], value2: d.priceText(s, ax, h)},
		{name: texts.OHLC[2], value: d.priceText(s, ax, l), name2: texts.OHLC[3], value2: d.priceText(s, ax, c), valCol2: col},
	}
}

func (d *chartDraw) drawFinTip() {
	st := d.st
	p, th := d.p, d.p.Theme()
	g := &d.g
	var head string
	var rows []tipRow
	var panes []int // of each row, the pane of its series
	switch {
	case st.sharedOn:
		x := st.shared
		px := g.px(x)
		y0, y1 := st.plotSpan()
		if d.ch.Crosshair == CrosshairNone {
			p.Line(px, y0, px, y1, -1, mixed(d.ink, d.surf, 0.35))
		}
		head = d.finXText(x)
		for _, s := range d.plot.series {
			if !d.shown(s) || s.kind == sBoxes || s.kind == sOwn && !s.own.shared {
				continue
			}
			k := slices.Index(s.xs, x)
			if k < 0 || k >= len(s.ys) || math.IsNaN(s.ys[k]) {
				continue
			}
			if s.kind == sCandles {
				cr := d.candleRows(s, k)
				rows = append(rows, cr...)
				for range cr {
					panes = append(panes, -1) // the prices: in every tooltip
				}
				continue
			}
			col := d.colorOf(s)
			value := d.finValue(d.yAxisOf(s), s.ys[k])
			if s.kind == sOwn {
				up, down := d.upDown(s)
				col = up
				if fb, ok := s.ownData().(*finBars); ok && fb.volume && s.col.A != 0 {
					col = s.col
				} else if s.ys[k] < 0 {
					col = down
				}
			}
			if s.kind == sRange && k < len(s.lo) {
				value = d.finValue(d.yAxisOf(s), s.lo[k]) + " – " + value
			}
			for _, h := range d.hits { // the marker where the line is
				if h.series == s.name && h.index == k && !h.rect {
					p.Circle(h.x, h.y, 5, d.surf)
					p.Circle(h.x, h.y, 3.5, col)
				}
			}
			rows = append(rows, tipRow{col: col, name: s.name, value: value})
			panes = append(panes, s.pane)
		}
	case st.hover >= 0 && st.hover < len(d.hits):
		h := d.hits[st.hover]
		head = h.head
		for _, s := range d.plot.series {
			if s.name == h.series && s.kind == sCandles {
				rows = d.candleRows(s, h.index)
				head = d.finXText(s.xs[h.index])
			}
		}
		if rows == nil {
			if !h.rect && !h.slice {
				p.Circle(h.x, h.y, 7, d.surf)
				p.Circle(h.x, h.y, 5, h.col)
			}
			rows = []tipRow{{col: h.col, name: h.series, value: h.text}}
		}
	default:
		return
	}
	if len(rows) == 0 {
		return
	}
	// compact: two columns, the names, the values at the right
	pad, rowH, sw := 6.0, d.lh+1, 18.0 // the swatch and its room
	px, py := st.pointer()
	y0, y1 := st.plotSpan()
	measure := func(rows []tipRow) (w, h, nameW, valW float64) {
		oneW, name2W, val2W := 0.0, 0.0, 0.0
		for _, r := range rows {
			if r.name2 == "" {
				oneW = math.Max(oneW, sw+d.measure(r.name, 0)+12+d.measure(r.value, Bold))
				continue
			}
			nameW = math.Max(nameW, d.measure(r.name, 0))
			valW = math.Max(valW, d.measure(r.value, Bold))
			name2W = math.Max(name2W, d.measure(r.name2, 0))
			val2W = math.Max(val2W, d.measure(r.value2, Bold))
		}
		pairW := 0.0
		if name2W > 0 {
			pairW = sw + nameW + 6 + valW + 12 + name2W + 6 + val2W
		}
		w = math.Max(math.Max(oneW, pairW), d.measure(head, 0))
		h = float64(len(rows)) * rowH
		if head != "" {
			h += d.lh + 2
		}
		return w + 2*pad, h + 2*pad - 1, nameW, valW
	}
	w, h, nameW, valW := measure(rows)
	if len(panes) == len(rows) && len(st.panes) > 1 && h > 0.6*(y1-y0) {
		// too many for the room: the prices and the pane under the pointer
		k := len(st.panes) - 1
		for i, pg := range st.panes {
			if py < pg.y1+5 {
				k = i
				break
			}
		}
		var few []tipRow
		for i, r := range rows {
			if panes[i] < 0 || panes[i] == k {
				few = append(few, r)
			}
		}
		if len(few) > 0 {
			rows = few
			w, h, nameW, valW = measure(rows)
		}
	}
	// at the top of the plot, on the side away from the pointer, never
	// over the scale; under the legend of the first pane
	top := y0 + 4
	if d.paneLegends && len(st.panes) > 1 {
		top += d.lh + 4
	}
	x, y := g.x1-6-w, top
	if px > (g.x0+g.x1)/2 {
		x = g.x0 + 6
	}
	x = math.Max(math.Min(x, g.x1-w), math.Max(2, g.x0))
	x = math.Max(2, math.Min(x, d.w-2-w))
	y = math.Max(2, math.Min(y, d.h-2-h))
	p.Rect(x+1, y+2, w, h, th.Radius+2, color.NRGBA{0, 0, 0, 30})
	p.Rect(x, y, w, h, th.Radius+2, th.Popup)
	p.StrokeRect(x, y, w, h, th.Radius+2, -1, th.Border)
	ty := y + pad
	if head != "" {
		d.text(x+pad, ty, head, d.dim, 0)
		ty += d.lh + 2
	}
	for _, r := range rows {
		if r.col.A != 0 {
			p.Rect(x+pad, ty+d.lh/2-3.5, 10, 7, 2, r.col)
		}
		name, nc := r.name, d.dim
		if r.col.A != 0 {
			nc = d.ink
		}
		d.text(x+pad+sw, ty, name, nc, 0)
		vc := d.ink
		if r.valCol.A != 0 {
			vc = d.readable(r.valCol)
		}
		if r.name2 != "" { // two pairs, their values at the right of their columns
			vx := x + pad + sw + nameW + 6 + valW
			d.text(vx-d.measure(r.value, Bold), ty, r.value, vc, Bold)
			d.text(vx+12, ty, r.name2, nc, 0)
			vc2 := d.ink
			if r.valCol2.A != 0 {
				vc2 = d.readable(r.valCol2)
			}
			d.text(x+w-pad-d.measure(r.value2, Bold), ty, r.value2, vc2, Bold)
		} else {
			d.text(x+w-pad-d.measure(r.value, Bold), ty, r.value, vc, Bold)
		}
		ty += rowH
	}
}

// --- The scales of panes --------------------------------------------------------------

// yTickCount is how many values a scale of the height n would have: on
// the charts of markets more, a label about every 40 pixels and 3 at least
func (d *chartDraw) yTickCount(n float64, multi bool) int {
	if multi || d.has(sCandles) || d.hasFinBars() {
		return max(3, int(n/40))
	}
	return max(2, int(n/56))
}

// hasFinBars tells whether a series is of volume or columns
func (d *chartDraw) hasFinBars() bool {
	for _, s := range d.plot.series {
		if s.kind == sOwn {
			if _, ok := s.ownData().(*finBars); ok {
				return true
			}
		}
	}
	return false
}

// bySeparator tells whether a line of the grid at y would lie along the
// line between two panes, which stands for it
func (d *chartDraw) bySeparator(pd *paneDraw, y float64) bool {
	if len(d.plot.panes) == 0 || d.g.horiz {
		return false
	}
	return pd.paneIndex > 0 && y-pd.y0 < 4 || pd.paneIndex < len(d.plot.panes) && pd.y1-y < 4
}

// Sessions breaks a line where a day begins (of the local time; the xs
// are seconds, as Times gives): an indicator that starts again each
// session, as VWAP, is not joined across the night by a jump
func (s *Series) Sessions() *Series { s.session = true; return s }
