package ui

import (
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// Chart is how a chart looks and what the user did to it (the zoom, the
// series hidden by the legend). The program keeps it with its data; view
// gives the series in every run:
//
//	res := u.Chart("sales", &app.chart, func(p *ui.Plot) {
//		p.Line("Revenue", xs, revenue)
//		p.Bars("Units", units)
//	})
type Chart struct {
	Title, Subtitle string
	X, Y            Axis
	// Y2 is a second scale at the right, for the series OnY2. Two scales
	// mislead easily: two charts one above the other are better.
	Y2         Axis
	Legend     LegendPlace
	Horizontal bool // bars go across, their categories down the left
	Tooltip    TooltipMode
	NoZoom     bool   // the wheel and a drag do not zoom and move it
	ZoomY      bool   // the wheel and a drag zoom and move the values too
	Animate    bool   // the series grow in when they first show
	Caption    string // a note under it: where the data comes from, what it leaves out
	// Stacking is how the series of a Stack pile up: their values, their
	// shares of 100%, or about the middle (a stream graph)
	Stacking StackMode
	// Palette is the colours of the series in turn (else the theme's)
	Palette []color.NRGBA
	// Crosshair draws lines through the pointer across all the panes, with
	// its values on the axes
	Crosshair CrosshairMode
	// While X is zoomed, the value scales take what is shown of the data,
	// rounded out; FitY: closely, without rounding (as the charts of
	// markets do); KeepY: all the data, as before the zoom
	FitY  bool
	KeepY bool

	hidden map[string]bool
	drill  []string // the path of the node a treemap, a sunburst shows (charttree.go)
}

// Axis is a scale of a chart
type Axis struct {
	Title      string
	Min, Max   float64 // both 0: from the data
	Log        bool
	Time       bool     // the values are seconds since 1970 (see Times): dates are shown
	Categories []string // the values are their places 0, 1, 2...
	Format     func(v float64) string
	NoGrid     bool
	Hidden     bool
	Inverse    bool // from the top down, from the right to the left
	FromZero   bool // the scale takes in 0
	// Gapless (X): the values are placed by their order, evenly, all the
	// series' X together: no gaps for the nights and the weekends a market
	// is closed. With Time the labels stay dates and times.
	Gapless bool
	Right   bool // Y: the scale at the right, Y2 then at the left

	view   [2]float64
	viewOn bool
}

// SetView shows the axis from one value to another, as the user's zoom does
func (a *Axis) SetView(from, to float64) {
	if from > to {
		from, to = to, from
	}
	if to > from {
		a.view, a.viewOn = [2]float64{from, to}, true
	}
}

// View is what the axis shows now, as the user zoomed it; ok false: all
func (a *Axis) View() (from, to float64, ok bool) { return a.view[0], a.view[1], a.viewOn }

// ResetView shows all the data again
func (a *Axis) ResetView() { a.viewOn = false }

// StackMode is how the series of a stack pile up
type StackMode uint8

const (
	StackValues  StackMode = iota // each on the ones before it
	StackPercent                  // as shares of the whole at each X: the top is 100%
	StackCenter                   // about the middle: a stream graph
)

// LegendPlace is where a chart has its legend
type LegendPlace uint8

const (
	LegendAuto LegendPlace = iota // above the plot when there are two series or more
	LegendTop
	LegendRight
	LegendBottom
	LegendNone
)

// TooltipMode is what the tooltip shows
type TooltipMode uint8

const (
	TooltipAuto    TooltipMode = iota // lines and areas: all the series at the X; bars and points: the one
	TooltipShared                     // all the series at the X under the pointer
	TooltipNearest                    // the point or the bar under the pointer
	TooltipNone
)

// CrosshairMode is how the crosshair follows the pointer
type CrosshairMode uint8

const (
	CrosshairNone CrosshairMode = iota
	CrosshairSnap               // the line down is at the nearest point of the data
	CrosshairFree               // the lines are where the pointer is
)

// ShowSeries shows or hides a series, as a click on the legend does
func (ch *Chart) ShowSeries(name string, on bool) {
	if ch.hidden == nil {
		ch.hidden = map[string]bool{}
	}
	if on {
		delete(ch.hidden, name)
	} else {
		ch.hidden[name] = true
	}
}

// SeriesShown tells whether a series is shown
func (ch *Chart) SeriesShown(name string) bool { return !ch.hidden[name] }

// ChartResult is what the pointer did to a chart in this pass
type ChartResult struct {
	Hovered bool    // a point, a bar, a slice is under the pointer: Series, Index
	Clicked bool    // and the left button was clicked on it
	Series  string  // its series
	Index   int     // its place in the series' data
	X, Y    float64 // the pointer on the scales
	Zoomed  bool    // the user zoomed or moved the chart
	// Node is the node of a Treemap, a Sunburst, an Icicle under the pointer
	// (of a Sankey, a Chord: a node made for it, its Name and its Value)
	Node *ChartNode
}

// Times are times as the values of an Axis with Time
func Times(ts []time.Time) []float64 {
	out := make([]float64, len(ts))
	for i, t := range ts {
		out[i] = float64(t.Unix()) + float64(t.Nanosecond())/1e9 // not UnixNano: beyond 2262 too
	}
	return out
}

// --- The series ----------------------------------------------------------------------

type seriesKind uint8

const (
	sLine seriesKind = iota
	sArea
	sBars
	sScatter
	sCandles
	sBoxes
	sWaterfall
	sPie
	sRadar
	sHeat
	sGauge
	sRange // a band between two lines
	sOwn   // drawn by its own functions (seriesOwn): the kinds of the files chart*.go
)

// seriesOwn is how a series of its own kind draws itself; the kinds of
// charts beyond the first few live in files of their own through it
type seriesOwn struct {
	// area draws the whole plot, without axes (a treemap, a sankey); the
	// first series with one takes the chart
	area func(d *chartDraw, s *Series, left, top, right, bottom float64)
	// mark draws the series in a plot with axes (d.g maps the values)
	mark func(d *chartDraw, s *Series)
	// extent gives the values it takes, for the axes' ranges
	extent func(s *Series, addX func(float64), addY func(float64))
	// legend: its entries; nil: the series by its name
	legend func(d *chartDraw, s *Series) []legendEntry
	// shared: the shared tooltip lists it, by its xs and ys
	shared bool
	// zero: the value axis takes in 0 (bars)
	zero bool
	// order: before (<0) or after (>0) the lines, in a plot with axes;
	// -2 and below: under all the others
	order int
	// points gives the values with their X (y NaN: an X alone); used
	// instead of extent, so that the scale may fit what is shown of X
	points func(s *Series, add func(x, y float64))
	data   any // what the kind keeps
}

// Series is a series of a Plot; its methods set it up:
//
//	p.Line("Mean", xs, ys).Smooth().Markers()
type Series struct {
	kind    seriesKind
	name    string
	xs, ys  []float64
	lo, hi  []float64 // errors; a range's lower line; candles: low and high
	open    []float64 // candles
	sizes   []float64 // bubbles
	boxes   [][]float64
	labels  []string // pie, heat map: what the values are
	cells   [][]float64
	col     color.NRGBA
	slot    int
	width   float64
	dashed  bool
	smooth  bool
	step    bool
	markers bool
	values  bool // its values written by its marks
	stack   string
	y2      bool
	fill    bool
	donut   float64
	lo0     float64 // gauge: its scale
	hi0     float64
	own     *seriesOwn // sOwn: how it draws itself
	format  func(v float64) string
	shape   MarkerShape
	msize   float64 // the markers' radius, 0: as the kind has it
	alpha   float64 // the fill's opacity, 0: as the kind has it
	pane    int     // the plot it is in: 0 the first, Plot.Pane the next
	up      color.NRGBA
	down    color.NRGBA // candles, volume, columns: the colours of a rise and a fall
	look    uint8       // candles: candleFilled, candleHollow, candleBars
	overlay float64     // at the bottom of its pane, on a scale of its own
	last    uint8       // its last value on the scale: 1 a label, 2 and a line across
	session bool        // a line: broken where a day begins (Sessions)
}

// ownData is what a series of its own kind keeps; nil for the others
func (s *Series) ownData() any {
	if s.own == nil {
		return nil
	}
	return s.own.data
}

// MarkerShape is the shape of the marks of the points
type MarkerShape uint8

const (
	MarkerCircle MarkerShape = iota
	MarkerSquare
	MarkerDiamond
	MarkerTriangle
	MarkerTriangleDown
	MarkerCross
)

// Format writes the series' values (tooltips, the values by the marks);
// else as its axis does
func (s *Series) Format(f func(v float64) string) *Series { s.format = f; return s }

// Marker puts a mark of the shape and radius on each point (radius 0: as
// usual); for dots, their shape
func (s *Series) Marker(shape MarkerShape, radius float64) *Series {
	s.markers, s.shape, s.msize = true, shape, radius
	return s
}

// FillOpacity is how opaque its fill is, 0..1
func (s *Series) FillOpacity(a float64) *Series {
	s.alpha = math.Max(0.01, math.Min(a, 1))
	return s
}

// Color gives the series a colour of its own (else the next of the theme's)
func (s *Series) Color(c color.NRGBA) *Series { s.col = c; return s }

// Width is the width of its line, 2 at first
func (s *Series) Width(w float64) *Series { s.width = w; return s }

// Dashed draws its line in dashes
func (s *Series) Dashed() *Series { s.dashed = true; return s }

// Smooth draws its line as a curve through the points
func (s *Series) Smooth() *Series { s.smooth = true; return s }

// Step draws its line as steps: each value holds till the next point
func (s *Series) Step() *Series { s.step = true; return s }

// Markers puts a dot on each point
func (s *Series) Markers() *Series { s.markers = true; return s }

// Values writes the values by the marks: at the ends of bars, by the last
// point of a line
func (s *Series) Values() *Series { s.values = true; return s }

// Stack piles the series on the others of the same stack: bars, areas
func (s *Series) Stack(name string) *Series { s.stack = name; return s }

// OnY2 measures the series by the scale at the right (Chart.Y2); in a
// Horizontal chart and in a Pane, by their one scale
func (s *Series) OnY2() *Series { s.y2 = true; return s }

// Fill fills under a line, lightly
func (s *Series) Fill() *Series { s.fill = true; return s }

// Errors draws error bars from lo[i] to hi[i] at each point
func (s *Series) Errors(lo, hi []float64) *Series { s.lo, s.hi = lo, hi; return s }

// Donut makes a pie a ring: hole is its part of the radius, 0..0.9
func (s *Series) Donut(hole float64) *Series { s.donut = math.Max(0, math.Min(hole, 0.9)); return s }

// Colors are the colours of a rise and of a fall: of candles, volume,
// columns, the bids and the asks of a depth chart (else the theme's
// Success and Danger)
func (s *Series) Colors(up, down color.NRGBA) *Series { s.up, s.down = up, down; return s }

// Hollow draws the candles of a rise as outlines, those of a fall filled
func (s *Series) Hollow() *Series { s.look = candleHollow; return s }

// LastValue writes the last value of the series on its scale, in the
// series' colour; line: and a dashed line across the plot at it
func (s *Series) LastValue(line bool) *Series {
	s.last = 1
	if line {
		s.last = 2
	}
	return s
}

// Overlay draws the series in the bottom share (0..1) of its plot, on a
// scale of its own that is not shown: volume under the prices
func (s *Series) Overlay(share float64) *Series {
	s.overlay = math.Max(0.05, math.Min(share, 1))
	return s
}

// Plot is what a chart shows in this run: its series and marks
type Plot struct {
	ch     *Chart
	series []*Series
	marks  []chartMark
	polar  *PolarOptions // of the polar kinds (chartpolar.go)
	panes  []chartPane
}

// chartPane is a plot under the first, with the same X
type chartPane struct {
	share float64
	y     Axis
}

// Pane starts a plot under the others, with the same X, of share (0..1)
// of the height: the series and the marks given after it go into it. The
// first plot keeps what the panes leave of the height. y is its value
// scale (its Title is written in it, Min, Max, Format, Log...); the
// zoom and the moves of X act on all the plots together. Not in a
// Horizontal chart.
//
//	p.Candles("Price", xs, o, h, l, c)
//	p.Pane(0.2, ui.Axis{Title: "Volume"})
//	p.Volume("Volume", xs, vol, o, c)
func (p *Plot) Pane(share float64, y Axis) {
	if !(share > 0) {
		share = 0.25
	}
	y.viewOn = false
	p.panes = append(p.panes, chartPane{share: math.Min(share, 0.8), y: y})
}

type chartMark struct {
	kind   uint8 // 0 a line across at Y, 1 a line down at X, 2 a band of X, 3 a band of Y, 4 a text
	pane   int
	a, b   float64
	y      float64
	text   string
	col    color.NRGBA
	dashed bool
}

func (p *Plot) add(s *Series) *Series {
	s.slot = len(p.series)
	s.width = 2
	s.pane = len(p.panes)
	p.series = append(p.series, s)
	return s
}

func seq(n int) []float64 {
	xs := make([]float64, n)
	for i := range xs {
		xs[i] = float64(i)
	}
	return xs
}

// Line joins the points (xs[i], ys[i]); xs nil: 0, 1, 2... A value NaN
// leaves a gap.
func (p *Plot) Line(name string, xs, ys []float64) *Series {
	if xs == nil {
		xs = seq(len(ys))
	}
	return p.add(&Series{kind: sLine, name: name, xs: xs, ys: ys})
}

// Area is a line filled down to 0, or to the series below it in its Stack
func (p *Plot) Area(name string, xs, ys []float64) *Series {
	if xs == nil {
		xs = seq(len(ys))
	}
	return p.add(&Series{kind: sArea, name: name, xs: xs, ys: ys, fill: true})
}

// Range fills between two lines: a forecast's spread, the lows and the highs
func (p *Plot) Range(name string, xs, lo, hi []float64) *Series {
	if xs == nil {
		xs = seq(len(lo))
	}
	return p.add(&Series{kind: sRange, name: name, xs: xs, lo: lo, ys: hi})
}

// Bars are bars of the values, one a category (X.Categories, or 0, 1,
// 2...); the bars of several series stand side by side, or on each other
// in a Stack. A negative value goes down.
func (p *Plot) Bars(name string, values []float64) *Series {
	return p.add(&Series{kind: sBars, name: name, xs: seq(len(values)), ys: values})
}

// Histogram is bars of how many of the values fall in each of bins steps
// (0: as many as suit them)
func (p *Plot) Histogram(name string, values []float64, bins int) *Series {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range values {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if math.IsInf(lo, 1) { // none
		lo, hi = 0, 1
	}
	if bins <= 0 {
		bins = max(1, int(math.Ceil(math.Log2(float64(len(values)))+1)))
	}
	if !(hi > lo) {
		hi = lo + math.Max(1, math.Abs(lo)*1e-9) // 1e20 + 1 is 1e20
	}
	step := hi/float64(bins) - lo/float64(bins) // not hi-lo: that may be beyond the floats
	counts := make([]float64, bins)
	xs := make([]float64, bins)
	for i := range xs {
		xs[i] = lo + (float64(i)+0.5)*step
	}
	for _, v := range values {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			if k := math.Min(float64(bins-1), (v-lo)/step); k >= 0 { // not NaN
				counts[int(k)]++
			}
		}
	}
	s := p.add(&Series{kind: sBars, name: name, xs: xs, ys: counts})
	s.lo0, s.hi0 = step, 1 // contiguous bars of this width
	return s
}

// Scatter is dots at the points
func (p *Plot) Scatter(name string, xs, ys []float64) *Series {
	return p.add(&Series{kind: sScatter, name: name, xs: xs, ys: ys})
}

// Bubbles are dots whose areas are as the sizes
func (p *Plot) Bubbles(name string, xs, ys, sizes []float64) *Series {
	return p.add(&Series{kind: sScatter, name: name, xs: xs, ys: ys, sizes: sizes})
}

// Candles are the prices of each period: open, high, low, close; a
// candle as wide as the room between the xs leaves. Colors, Hollow,
// LastValue set them up; HeikinAshi smooths them.
func (p *Plot) Candles(name string, xs, open, high, low, close []float64) *Series {
	if xs == nil {
		xs = seq(len(open))
	}
	return p.add(&Series{kind: sCandles, name: name, xs: xs, open: open, hi: high, lo: low, ys: close})
}

// OHLC are the prices of each period as bars: a line from the low to the
// high, the open a tick at the left, the close at the right
func (p *Plot) OHLC(name string, xs, open, high, low, close []float64) *Series {
	s := p.Candles(name, xs, open, high, low, close)
	s.look = candleBars
	return s
}

// Boxes are box plots of each category's values: the quartiles, the
// median, the whiskers, the values beyond them
func (p *Plot) Boxes(name string, data [][]float64) *Series {
	return p.add(&Series{kind: sBoxes, name: name, xs: seq(len(data)), boxes: data})
}

// Waterfall is bars of changes that add up from one to the next; the last
// bar is the total
func (p *Plot) Waterfall(name string, changes []float64) *Series {
	return p.add(&Series{kind: sWaterfall, name: name, xs: seq(len(changes) + 1), ys: changes})
}

// Pie is the parts of a whole, a slice each; Donut makes it a ring
func (p *Plot) Pie(labels []string, values []float64) *Series {
	return p.add(&Series{kind: sPie, labels: labels, ys: values})
}

// Radar is a polygon of the values on spokes, one for each X.Categories
func (p *Plot) Radar(name string, values []float64) *Series {
	return p.add(&Series{kind: sRadar, name: name, xs: seq(len(values)), ys: values, fill: true})
}

// HeatMap colours the cells values[row][col], under the categories of X
// (the columns) and Y (the rows): from light, little, to dark, much
func (p *Plot) HeatMap(name string, values [][]float64) *Series {
	return p.add(&Series{kind: sHeat, name: name, cells: values})
}

// Gauge shows one value on a scale from lo to hi
func (p *Plot) Gauge(name string, value, lo, hi float64) *Series {
	return p.add(&Series{kind: sGauge, name: name, ys: []float64{value}, lo0: lo, hi0: hi})
}

// LineY marks a value across the chart, with a label (a target, a limit)
func (p *Plot) LineY(y float64, label string) {
	p.marks = append(p.marks, chartMark{pane: len(p.panes), kind: 0, a: y, text: label, dashed: true})
}

// LineX marks a place along the chart (a date, an event)
func (p *Plot) LineX(x float64, label string) {
	p.marks = append(p.marks, chartMark{pane: len(p.panes), kind: 1, a: x, text: label, dashed: true})
}

// BandX shades the chart from x0 to x1 (a period)
func (p *Plot) BandX(x0, x1 float64, label string) {
	p.marks = append(p.marks, chartMark{pane: len(p.panes), kind: 2, a: x0, b: x1, text: label})
}

// BandY shades the values from y0 to y1 (a normal range)
func (p *Plot) BandY(y0, y1 float64, label string) {
	p.marks = append(p.marks, chartMark{pane: len(p.panes), kind: 3, a: y0, b: y1, text: label})
}

// Note writes a text at a point of the chart
func (p *Plot) Note(x, y float64, text string) {
	p.marks = append(p.marks, chartMark{pane: len(p.panes), kind: 4, a: x, y: y, text: text})
}

// --- The widget ------------------------------------------------------------------------

type chartState struct {
	fullX    [2]float64 // the data's X: the view stays in it
	hits     []chartHit
	spare    []chartHit // the hits before the last: the next drawing's, again
	hover    int        // in hits, -1
	pressX   float64
	pressY   float64
	dragging bool
	box      bool // a box to zoom into
	boxX     float64
	boxY     float64
	view0    [4]float64
	start    time.Time
	shared   float64 // the X of the shared tooltip, NaN none
	sharedOn bool
	geom     chartGeom
	legend   []legendItem
	px, py   float64    // the pointer
	panes    []paneGeom // the plots one under the other, the first the chart's own
	cross    bool       // the crosshair is shown
}

// paneGeom is where a plot of a chart is, and its value scale
type paneGeom struct {
	y0, y1   float64
	ylo, yhi float64
	log, inv bool
}

// toY is the value at the height py of the pane
func (pg *paneGeom) toY(py float64) float64 {
	g := chartGeom{y0: pg.y0, y1: pg.y1, ylo: pg.ylo, yhi: pg.yhi, ylog: pg.log, yinv: pg.inv}
	return g.toY(py)
}

// paneAt is the pane at the height y, -1 none
func (st *chartState) paneAt(y float64) int {
	for i, pg := range st.panes {
		if y >= pg.y0-4 && y <= pg.y1+4 {
			return i
		}
	}
	return -1
}

// plotSpan is the top and the bottom of all the plots together
func (st *chartState) plotSpan() (float64, float64) {
	g := st.geom
	if n := len(st.panes); n > 1 {
		return st.panes[0].y0, st.panes[n-1].y1
	}
	return g.y0, g.y1
}

// Chart shows a chart of what f gives; without Size it takes the free
// space. The user moves the pointer over it for the values, clicks the
// legend to hide a series, turns the wheel to zoom, drags to move, drags
// with Shift to zoom into a box, double-clicks to see it all; its menu
// copies its picture and its data.
func (c *Ctx) Chart(id string, ch *Chart, f func(p *Plot)) ChartResult {
	var res ChartResult
	pt, in := c.Canvas(id)
	nid := c.last
	st := state[chartState](c, mix(nid, 0xC4A27))
	for _, a := range []*Axis{&ch.X, &ch.Y, &ch.Y2} {
		if a.Categories != nil && len(a.Categories) == 0 { // none, as nil: not an axis of categories
			a.Categories = nil
		}
	}
	plot := &Plot{ch: ch}
	if f != nil {
		f(plot)
	}
	w, h := pt.Size()
	if st.start.IsZero() {
		st.start = time.Now()
		st.hover = -1
	}
	cart := plot.cartesian()
	// --- the pointer
	g := st.geom
	spanY0, spanY1 := st.plotSpan()
	panes := len(st.panes) > 1
	inPlot := in.X >= g.x0 && in.X <= g.x1 && in.Y >= spanY0 && in.Y <= spanY1
	zoomable := cart && !ch.NoZoom && !ch.Horizontal && g.x1 > g.x0
	st.px, st.py = in.X, in.Y
	if in.Hovered || in.Down {
		res.X, res.Y = g.toX(in.X), g.toY(in.Y)
		if k := st.paneAt(in.Y); panes && k >= 0 {
			res.Y = st.panes[k].toY(in.Y)
		}
	}
	switch {
	case in.Pressed && in.DoubleClick && zoomable:
		ch.X.viewOn, ch.Y.viewOn, ch.Y2.viewOn = false, false, false
		res.Zoomed = true
	case in.Pressed:
		st.pressX, st.pressY = in.X, in.Y
		st.box = in.Mods.Shift && zoomable && inPlot
		st.dragging = !st.box && zoomable && inPlot
		st.view0 = [4]float64{g.xlo, g.xhi, g.ylo, g.yhi}
		for _, li := range st.legend {
			if in.X >= li.x0 && in.X < li.x1 && in.Y >= li.y0 && in.Y < li.y1 {
				ch.ShowSeries(li.name, ch.hidden[li.name])
				st.dragging = false
			}
		}
		if st.hover >= 0 && st.hover < len(st.hits) && !st.box {
			hit := st.hits[st.hover]
			res.Clicked, res.Series, res.Index, res.Node = true, hit.series, hit.index, hit.node
			if hit.act != nil {
				hit.act()
			}
		}
	case in.Down && st.dragging && (in.DX != 0 || in.DY != 0):
		if g.x1 > g.x0 && (math.Abs(in.X-st.pressX) > 2 || ch.X.viewOn) {
			dx := (in.X - st.pressX) / (g.x1 - g.x0)
			g.pan(&ch.X, st.view0[0], st.view0[1], -dx, ch.X.Inverse)
			keepIn(&ch.X, st.fullX)
			if ch.ZoomY && !panes {
				dy := (in.Y - st.pressY) / (g.y1 - g.y0)
				g.panY(ch, st.view0[2], st.view0[3], dy)
			}
			res.Zoomed = true
		}
	case in.Released && st.box:
		x0, x1 := g.toX(math.Min(st.pressX, in.X)), g.toX(math.Max(st.pressX, in.X))
		if math.Abs(in.X-st.pressX) > 6 {
			ch.X.SetView(x0, x1)
			keepIn(&ch.X, st.fullX)
			if math.Abs(in.Y-st.pressY) > 6 && !panes && !plot.barsFromZero() {
				ch.Y.SetView(g.toY(math.Max(st.pressY, in.Y)), g.toY(math.Min(st.pressY, in.Y)))
			}
			res.Zoomed = true
		}
		st.box = false
	}
	if !in.Down {
		st.dragging, st.box = false, false
	}
	if zoomable && in.Hovered && inPlot && (in.WheelFine != 0 || in.Pinch != 1) {
		k := math.Pow(1.25, -in.WheelFine)
		if in.Pinch != 1 && in.Pinch > 0 {
			k = 1 / in.Pinch
		}
		g.zoom(&ch.X, g.xlo, g.xhi, g.toX(in.X), k)
		keepIn(&ch.X, st.fullX)
		if (ch.ZoomY || in.Mods.Shift) && !panes {
			g.zoom(&ch.Y, g.ylo, g.yhi, g.toY(in.Y), k)
		}
		res.Zoomed = true
	}
	// --- the hover, on the hits of the last drawing
	st.hover, st.sharedOn = -1, false
	st.cross = ch.Crosshair != CrosshairNone && in.Hovered && inPlot && cart && !ch.Horizontal && !(st.dragging && in.Down)
	if in.Hovered && !in.Down && ch.Tooltip != TooltipNone {
		st.hover = nearestHit(st.hits, in.X, in.Y)
		if plot.sharedTip() && inPlot && cart {
			if x, ok := plot.nearestX(g, in.X, ch); ok {
				st.shared, st.sharedOn = x, true
			}
		}
	}
	if st.hover >= 0 {
		hit := st.hits[st.hover]
		res.Hovered, res.Series, res.Index, res.Node = true, hit.series, hit.index, hit.node
	}
	// --- the picture
	prog := 1.0
	if ch.Animate {
		if t := time.Since(st.start).Seconds() / 0.6; t < 1 {
			prog = 1 - math.Pow(1-t, 3)
			c.Animate()
		}
	}
	d := &chartDraw{c: c, p: pt, ch: ch, plot: plot, st: st, prog: prog, w: w, h: h,
		box: st.box && in.Down, boxX0: st.pressX, boxY0: st.pressY, boxX1: in.X, boxY1: in.Y, hits: st.spare[:0]}
	d.draw()
	if c.focus == nid || in.Hovered {
		c.chartKeys(ch, nid, &res)
	}
	c.SetCursor(CursorArrow)
	if st.dragging && in.Down {
		c.SetCursor(CursorMove)
	} else if st.box {
		c.SetCursor(CursorCross)
	} else if st.hover >= 0 {
		c.SetCursor(CursorHand)
	}
	c.ContextMenu("#chart", func() {
		if cart && c.Enabled(ch.X.viewOn || ch.Y.viewOn || ch.Y2.viewOn).MenuItem(texts.ResetZoom, "") {
			ch.X.viewOn, ch.Y.viewOn, ch.Y2.viewOn = false, false, false
			res.Zoomed = true
		}
		if c.MenuItem(texts.CopyPicture, "") {
			img := DrawImage(w, h, 2, func(q *Painter) {
				q.c.theme = c.theme
				(&chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: w, h: h}).draw()
			})
			SetClipboardImage(img)
		}
		if c.MenuItem(texts.CopyData, "") {
			SetClipboard(plot.tsv(ch))
		}
	})
	// what a screen reader tells of it: its title, and what it shows
	if i, ok := c.rec.byID[nid]; ok {
		n := &c.rec.nodes[i]
		n.text = ch.Title
		var names []string
		for _, s := range plot.series {
			if s.name != "" && !slices.Contains(names, s.name) {
				names = append(names, s.name)
			}
			if s.kind == sPie {
				names = append(names, s.labels...)
			}
		}
		help := ch.Subtitle
		if len(names) > 0 {
			if help != "" {
				help += ". "
			}
			help += strings.Join(names, ", ")
		}
		n.hint = help // for the screen reader alone: not a tooltip
	}
	if res.Zoomed {
		c.changed = true
	}
	if res.Clicked {
		c.changed = true
	}
	return res
}

// keepIn keeps the view of an axis within the data: zoomed out to all of
// it, it is all of it; moved beyond an end, it stops there
func keepIn(a *Axis, full [2]float64) {
	lo, hi := full[0], full[1]
	if !a.viewOn || !(hi > lo) || math.IsInf(hi-lo, 0) || a.Log && lo <= 0 {
		return
	}
	x, y, l, h := tf(a.view[0], a.Log), tf(a.view[1], a.Log), tf(lo, a.Log), tf(hi, a.Log)
	if y-x >= h-l {
		a.viewOn = false
		return
	}
	if x < l {
		x, y = l, y+(l-x)
	}
	if y > h {
		x, y = x-(y-h), h
	}
	a.view = [2]float64{itf(x, a.Log), itf(y, a.Log)}
}

func (c *Ctx) chartKeys(ch *Chart, nid uint64, res *ChartResult) {
	if c.ev.kind == evKey && !c.ev.used && c.ev.key == platform.KeyEsc && (ch.X.viewOn || ch.Y.viewOn) && c.hot == nid {
		ch.X.viewOn, ch.Y.viewOn, ch.Y2.viewOn = false, false, false
		res.Zoomed = true
		c.ev.used = true
	}
	// out of a group drilled into: a level up
	if c.ev.kind == evKey && !c.ev.used && len(ch.drill) > 0 && c.hot == nid &&
		(c.ev.key == platform.KeyEsc || c.ev.key == platform.KeyBackspace) {
		ch.drill = ch.drill[:len(ch.drill)-1]
		c.ev.used, c.changed = true, true
	}
}

// Sparkline is a small line of the values, without axes, the size of a
// line of text: for a table's cell, a figure's trend
func (c *Ctx) Sparkline(values []float64) {
	if c.nx.fixW == 0 {
		c.nx.fixW = 80
	}
	if c.nx.fixH == 0 {
		c.nx.fixH = c.lineH()
	}
	p, _ := c.Canvas("#spark")
	w, h := p.Size()
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range values {
		if !math.IsNaN(v) {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if len(values) < 2 || math.IsInf(lo, 0) {
		return
	}
	if hi == lo {
		hi, lo = hi+1, lo-1
	}
	th := p.Theme()
	xy := make([]float64, 0, 2*len(values))
	at := func(i int) (float64, float64) {
		return 2 + float64(i)/float64(len(values)-1)*(w-6), h - 2 - (values[i]-lo)/(hi-lo)*(h-4)
	}
	for i, v := range values {
		if math.IsNaN(v) {
			continue
		}
		x, y := at(i)
		xy = append(xy, x, y)
	}
	p.Polyline(1.5, th.DimText, xy...)
	x, y := at(len(values) - 1)
	p.Circle(x, y, 2.5, th.Accent)
}

// --- What the series need ------------------------------------------------------------

// cartesian tells whether the plot has axes
func (p *Plot) cartesian() bool {
	for _, s := range p.series {
		switch s.kind {
		case sPie, sRadar, sGauge, sHeat:
			return false
		case sOwn:
			if s.own.area != nil {
				return false
			}
		}
	}
	return len(p.series) > 0 || len(p.marks) > 0
}

// barsFromZero tells whether the plot has bars, which stand on 0: its box
// zooms X alone
func (p *Plot) barsFromZero() bool {
	for _, s := range p.series {
		if s.kind == sBars || s.kind == sWaterfall || s.kind == sOwn && s.own.zero {
			return true
		}
	}
	return false
}

// sharedTip tells whether the tooltip lists all the series at an X
func (p *Plot) sharedTip() bool {
	if p.ch.Horizontal { // X runs down: the one under the pointer
		return false
	}
	switch p.ch.Tooltip {
	case TooltipShared:
		return true
	case TooltipNearest, TooltipNone:
		return false
	}
	if len(p.panes) > 0 {
		return true
	}
	for _, s := range p.series {
		if s.kind == sLine || s.kind == sArea || s.kind == sRange || s.kind == sCandles || s.kind == sOwn && s.own.shared {
			return true
		}
	}
	return false
}

// nearestX is the X of the data nearest to the pointer
func (p *Plot) nearestX(g chartGeom, px float64, ch *Chart) (float64, bool) {
	best, bd := 0.0, math.Inf(1)
	for _, s := range p.series {
		if ch.hidden[s.name] || s.kind == sBars || s.kind == sScatter || s.kind == sOwn && !s.own.shared {
			continue
		}
		xs := s.xs
		k := nearestIndex(xs, g.toX(px))
		for _, j := range []int{k - 1, k, k + 1} {
			if j >= 0 && j < len(xs) && j < len(s.ys) && !math.IsNaN(s.ys[j]) {
				if d := math.Abs(g.px(xs[j]) - px); d < bd {
					best, bd = xs[j], d
				}
			}
		}
	}
	return best, !math.IsInf(bd, 1) && bd < 80
}

// nearestIndex is the index of the value of the sorted xs nearest to x
func nearestIndex(xs []float64, x float64) int {
	if len(xs) == 0 {
		return -1
	}
	k, _ := slices.BinarySearch(xs, x)
	if !slices.IsSorted(xs) {
		best, bd := 0, math.Inf(1)
		for i, v := range xs {
			if d := math.Abs(v - x); d < bd {
				best, bd = i, d
			}
		}
		return best
	}
	if k >= len(xs) {
		return len(xs) - 1
	}
	if k > 0 && x-xs[k-1] < xs[k]-x {
		return k - 1
	}
	return k
}

// at is vs[i], NaN where it has none
func at(vs []float64, i int) float64 {
	if i < len(vs) {
		return vs[i]
	}
	return math.NaN()
}

// tsv is the data as text for a spreadsheet
func (p *Plot) tsv(ch *Chart) string {
	var b strings.Builder
	for _, s := range p.series {
		name := s.name
		if name == "" {
			name = "values"
		}
		b.WriteString(name + "\n")
		// the columns of a point: its value, or what the kind has
		cols := func(i int) []float64 { return []float64{s.ys[i]} }
		switch {
		case s.kind == sCandles: // open, high, low, close
			b.WriteString("\topen\thigh\tlow\tclose\n")
			cols = func(i int) []float64 { return []float64{at(s.open, i), at(s.hi, i), at(s.lo, i), s.ys[i]} }
		case s.kind == sRange || s.lo != nil && s.kind != sOwn: // from, to; a value, its errors
			cols = func(i int) []float64 { return []float64{at(s.lo, i), s.ys[i], at(s.hi, i)} }
			if s.kind == sRange {
				cols = func(i int) []float64 { return []float64{at(s.lo, i), s.ys[i]} }
			}
		}
		for i := range s.ys {
			label := ""
			switch {
			case i < len(s.labels):
				label = s.labels[i]
			case i < len(s.xs):
				label = axisText(&ch.X, s.xs[i], 0)
			}
			b.WriteString(label)
			for _, v := range cols(i) {
				b.WriteString("\t" + formatFloat(v))
			}
			b.WriteByte('\n')
		}
		for i, box := range s.boxes { // a box plot's: its quartiles
			if q := quartiles(box); q != nil {
				label := axisText(&ch.X, float64(i), 0)
				b.WriteString(label)
				for _, v := range q {
					b.WriteString("\t" + formatFloat(v))
				}
				b.WriteByte('\n')
			}
		}
		for i, row := range s.cells {
			for j, v := range row {
				if j > 0 {
					b.WriteByte('\t')
				}
				b.WriteString(formatFloat(v))
			}
			_ = i
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	return b.String()
}
