package ui

import (
	"math"
	"math/rand"
	"testing"
	"time"
	"weak"
)

func weakOf(ch *Chart) weak.Pointer[Chart] { return weak.Make(ch) }

func crHits(hits []chartHit, series string) []chartHit {
	var out []chartHit
	for _, h := range hits {
		if h.series == series {
			out = append(out, h)
		}
	}
	return out
}

// Bars in a pane are placed side by side with the bars of the other panes
func TestCrBarSlotsAcrossPanes(t *testing.T) {
	alone := crHits(drawChart(&Chart{}, 600, 400, false, func(p *Plot) {
		p.Bars("A", []float64{1, 2, 3})
		p.Pane(0.3, Axis{})
		p.Line("L", nil, []float64{1, 2, 3})
	}), "A")
	with := crHits(drawChart(&Chart{}, 600, 400, false, func(p *Plot) {
		p.Bars("A", []float64{1, 2, 3})
		p.Pane(0.3, Axis{})
		p.Bars("B", []float64{1, 2, 3})
	}), "A")
	if len(alone) == 0 || len(with) == 0 {
		t.Fatal("no hits")
	}
	wa, wb := alone[0].x1-alone[0].x0, with[0].x1-with[0].x0
	ca, cb := (alone[0].x0+alone[0].x1)/2, (with[0].x0+with[0].x1)/2
	if math.Abs(wa-wb) > 1 || math.Abs(ca-cb) > 1 {
		t.Fatalf("bars of pane 0 changed by bars of pane 1: width %.1f→%.1f centre %.1f→%.1f", wa, wb, ca, cb)
	}
}

// A stack of the same name in two panes piles the second pane's bars on the first's
func TestCrStackAcrossPanes(t *testing.T) {
	var hits []chartHit
	var pane1 paneGeom
	DrawImage(600, 400, 1, func(q *Painter) {
		ch := &Chart{}
		plot := &Plot{ch: ch}
		plot.Bars("A", []float64{100, 100}).Stack("s")
		plot.Pane(0.4, Axis{})
		plot.Bars("B", []float64{1, 1}).Stack("s")
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 600, h: 400}
		d.draw()
		hits = d.hits
		pane1 = d.st.panes[1]
	})
	b := crHits(hits, "B")
	if len(b) == 0 {
		t.Fatal("no B")
	}
	if b[0].y1 < pane1.y1-3 || b[0].y0 < pane1.y0 {
		t.Fatalf("B's bar %v..%v is not at the foot of its pane %v..%v", b[0].y0, b[0].y1, pane1.y0, pane1.y1)
	}
}

// OnY2 in a pane: the pane's scale does not take in its values, yet it is drawn on it
func TestCrY2InPane(t *testing.T) {
	var hits []chartHit
	var pane1 paneGeom
	DrawImage(600, 400, 1, func(q *Painter) {
		ch := &Chart{}
		plot := &Plot{ch: ch}
		plot.Line("A", nil, []float64{1, 2, 3})
		plot.Pane(0.4, Axis{})
		plot.Line("B", nil, []float64{1, 2, 3})
		plot.Line("C", nil, []float64{1000, 2000, 3000}).OnY2()
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 600, h: 400}
		d.draw()
		hits = d.hits
		pane1 = d.st.panes[1]
	})
	for _, h := range crHits(hits, "C") {
		if h.y < pane1.y0-1 || h.y > pane1.y1+1 {
			t.Fatalf("C's point at y %.0f, its pane is %.0f..%.0f", h.y, pane1.y0, pane1.y1)
		}
	}
}

// A Range with more points than 4 per pixel: the lower line, decimated
// apart, may have another length: then the band is filled down to 0
func TestCrRangeDecimated(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	n := 5000
	lo, hi := make([]float64, n), make([]float64, n)
	for i := range n {
		m := 100 + 10*math.Sin(float64(i)/300)
		lo[i], hi[i] = 50, m+5+r.Float64()*3 // a band from a floor
	}
	// drawn in a 400 px plot: below the floor of 50 nothing is filled
	ch := &Chart{Y: Axis{Min: 0, Max: 120}}
	var g chartGeom
	img := DrawImage(440, 300, 1, func(q *Painter) {
		plot := &Plot{ch: ch}
		plot.Range("R", nil, lo, hi)
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 440, h: 300}
		d.draw()
		g = d.g
	})
	x, y := int((g.x0+g.x1)/2), int(g.py(20, false))
	want := img.At(4, y) // the chart's surface, left of the labels
	if got := img.At(x, y); got != want {
		t.Fatalf("filled below the band's floor: %v, the surface %v", got, want)
	}
}

// A stacked area decimated: each series keeps other xs, and the next one
// finds no base there (0)
func TestCrStackedAreaDecimated(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	n := 5000
	a, b := make([]float64, n), make([]float64, n)
	for i := range n {
		a[i], b[i] = 100+r.Float64()*10, 100+r.Float64()*10
	}
	var hits []chartHit
	var g chartGeom
	DrawImage(500, 300, 1, func(q *Painter) {
		ch := &Chart{}
		plot := &Plot{ch: ch}
		plot.Area("A", nil, a).Stack("s")
		plot.Area("B", nil, b).Stack("s")
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 500, h: 300}
		d.draw()
		hits, g = d.hits, d.g
	})
	bad := 0
	for _, h := range crHits(hits, "B") {
		want := g.py(a[h.index]+b[h.index], false)
		if math.Abs(h.y-want) > 2 {
			bad++
		}
	}
	if bad > 0 {
		t.Fatalf("%d points of B are not on A+B (on B alone)", bad)
	}
}

// The contour's picture is kept by the first value's address: data changed
// in place keeps the old picture (while its lines are drawn anew)
func TestCrContourStale(t *testing.T) {
	z := [][]float64{{0, 1, 2}, {1, 2, 3}, {2, 3, 4}}
	ch := &Chart{}
	pic := func() []byte {
		var out []byte
		DrawImage(400, 300, 1, func(q *Painter) {
			plot := &Plot{ch: ch}
			plot.Contour("c", nil, nil, z, 4)
			d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 400, h: 300}
			d.draw()
			contourMu.Lock()
			out = append([]byte(nil), contourPics[contourID{weakOf(ch), "c"}].img.Pix...)
			contourMu.Unlock()
		})
		return out
	}
	p1 := pic()
	for _, r := range z { // reversed, the same range
		r[0], r[2] = r[2], r[0]
	}
	p2 := pic()
	if string(p1) == string(p2) {
		t.Fatal("the contour's picture did not change with its data")
	}
}

// Ticks of days and weeks are on midnights of the offset of lo: past a
// change of the clocks they are at 23:00 and are written as the day before
func TestCrTimeTicksDST(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	old := time.Local
	time.Local = berlin
	defer func() { time.Local = old }()
	lo := float64(time.Date(2024, 10, 1, 0, 0, 0, 0, berlin).Unix())
	hi := float64(time.Date(2024, 11, 30, 0, 0, 0, 0, berlin).Unix())
	ts, step := timeTicks(lo, hi, 20)
	for _, v := range ts {
		tm := time.Unix(int64(v), 0).In(berlin)
		if tm.Hour() != 0 {
			t.Fatalf("step %vd: a tick at %v, labelled %q", step/86400, tm, timeText(v, step))
		}
	}
}

// Horizontal with a line: the shared tooltip looks for the X under in.X,
// but X goes down the chart
func TestCrHorizontalSharedTip(t *testing.T) {
	ch := &Chart{Horizontal: true}
	var hits []chartHit
	var g chartGeom
	var plot *Plot
	DrawImage(600, 400, 1, func(q *Painter) {
		plot = &Plot{ch: ch}
		plot.Line("L", nil, []float64{5, 1, 9, 3, 7, 2, 8, 4, 6, 0})
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 600, h: 400}
		d.draw()
		hits, g = d.hits, d.g
	})
	if !plot.sharedTip() {
		t.Skip("no shared tip")
	}
	h := crHits(hits, "L")[7]
	x, ok := plot.nearestX(g, h.x, ch) // as Chart calls it: in.X
	if !ok || x != 7 {
		t.Fatalf("the pointer on the point of index 7 (%.0f,%.0f): the shared tooltip shows X %v (ok %v)", h.x, h.y, x, ok)
	}
}

func crTexts(ch *Chart, w, h float64, f func(p *Plot)) []string {
	var out []string
	DrawImage(w, h, 1, func(q *Painter) {
		plot := &Plot{ch: ch}
		f(plot)
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: w, h: h}
		d.draw()
		for _, it := range q.ops {
			if it.op == opText {
				out = append(out, it.text)
			}
		}
	})
	return out
}

// Horizontal with OnY2: the series is drawn on a second scale that is not shown
func TestCrY2Horizontal(t *testing.T) {
	ts := crTexts(&Chart{Horizontal: true, X: Axis{Categories: []string{"a", "b", "c"}}}, 600, 400, func(p *Plot) {
		p.Bars("A", []float64{1, 2, 3})
		p.Bars("B", []float64{1000, 2000, 3000}).OnY2()
	})
	for _, s := range ts {
		if s == "3,000" || s == "3000" || s == "2,000" || s == "2,500" || s == "1,000" {
			return
		}
	}
	t.Fatalf("no labels of the Y2 scale: %q", ts)
}

// Copy data of candles copies the closes alone
func TestCrTSVCandles(t *testing.T) {
	ch := &Chart{}
	p := &Plot{ch: ch}
	p.Candles("C", nil, []float64{10}, []float64{12}, []float64{9}, []float64{11})
	s := p.tsv(ch)
	for _, want := range []string{"10", "12", "9"} {
		if !containsField(s, want) {
			t.Fatalf("the copied data has no %s: %q", want, s)
		}
	}
}

func containsField(s, f string) bool {
	for _, line := range splitAny(s) {
		if line == f {
			return true
		}
	}
	return false
}

func splitAny(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\t' || r == '\n' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(r)
	}
	return append(out, cur)
}

// RSI: one NaN among the first n closes and there is no RSI at all, ever
func TestCrRSINaNAtStart(t *testing.T) {
	c := make([]float64, 100)
	for i := range c {
		c[i] = 100 + 5*math.Sin(float64(i)/4)
	}
	c[0] = math.NaN() // a missing first quote
	r := RSI(c, 14)
	for _, v := range r {
		if !math.IsNaN(v) {
			return
		}
	}
	t.Fatal("RSI is NaN everywhere after one NaN at the start (SMA, EMA recover)")
}

func crTime(t *testing.T, name string, w, h float64, ch *Chart, f func(p *Plot)) {
	start := time.Now()
	DrawImage(w, h, 1, func(q *Painter) {
		plot := &Plot{ch: ch}
		f(plot)
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: w, h: h}
		d.draw()
	})
	t.Logf("%-28s %v", name, time.Since(start))
}

func TestCrPerf(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	big := make([]float64, 1_000_000)
	for i := range big {
		big[i] = r.NormFloat64()
	}
	crTime(t, "violin 3x333k", 800, 500, &Chart{}, func(p *Plot) {
		p.Violin("v", [][]float64{big[:333000], big[333000:666000], big[666000:]})
	})
	crTime(t, "boxes 3x333k", 800, 500, &Chart{}, func(p *Plot) {
		p.Boxes("b", [][]float64{big[:333000], big[333000:666000], big[666000:]})
	})
	crTime(t, "line 1M", 800, 500, &Chart{}, func(p *Plot) { p.Line("l", nil, big) })
	crTime(t, "scatter 200k", 800, 500, &Chart{}, func(p *Plot) { p.Scatter("s", seq(200000), big[:200000]) })
	z := make([][]float64, 300)
	for j := range z {
		z[j] = make([]float64, 300)
		for i := range z[j] {
			z[j][i] = math.Sin(float64(i)/20) * math.Cos(float64(j)/15)
		}
	}
	ch := &Chart{}
	crTime(t, "contour 300x300 first", 800, 500, ch, func(p *Plot) { p.Contour("c", nil, nil, z, 10) })
	crTime(t, "contour 300x300 cached", 800, 500, ch, func(p *Plot) { p.Contour("c", nil, nil, z, 10) })
	n := 200000
	xs := make([]float64, n)
	for i := range xs {
		xs[i] = float64(1.7e9 + i*60)
	}
	xs2 := append([]float64(nil), xs...)
	crTime(t, "gapless 200k same xs", 800, 500, &Chart{X: Axis{Time: true, Gapless: true}}, func(p *Plot) {
		p.Line("a", xs, big[:n])
		p.Line("b", xs, big[n:2*n])
	})
	crTime(t, "gapless 200k other xs", 800, 500, &Chart{X: Axis{Time: true, Gapless: true}}, func(p *Plot) {
		p.Line("a", xs, big[:n])
		p.Line("b", xs2, big[n:2*n])
	})
	crTime(t, "stacked bars 50k", 800, 500, &Chart{}, func(p *Plot) {
		p.Bars("a", big[:50000]).Stack("s")
		p.Bars("b", big[50000:100000]).Stack("s")
	})
}

// A depth chart's hits carry the place in the sorted book, not in the data given
func TestCrDepthIndex(t *testing.T) {
	prices := []float64{99, 100, 98}
	sizes := []float64{5, 1, 2}
	hits := crHits(drawChart(&Chart{}, 600, 400, false, func(p *Plot) {
		p.Bids("B", prices, sizes)
		p.Asks("A", []float64{101}, []float64{1})
	}), "B")
	for _, h := range hits {
		if h.index < 0 || h.index >= len(prices) {
			t.Fatalf("index %d", h.index)
		}
		// its head is the price: it must be the price of the data at Index
		if h.head != valueText(nil, prices[h.index]) {
			t.Fatalf("a hit at price %s has Index %d, whose price is %v", h.head, h.index, prices[h.index])
		}
	}
}

// A negative value in a stacked area is drawn down from the series below
// (algebraically), but the scale is fitted to the stack's negatives apart
// (as bars): room below 0 that nothing fills
func TestCrStackedAreaNegative(t *testing.T) {
	var g chartGeom
	var hits []chartHit
	DrawImage(600, 400, 1, func(q *Painter) {
		ch := &Chart{}
		plot := &Plot{ch: ch}
		plot.Area("A", nil, []float64{10, 10, 10}).Stack("s")
		plot.Area("B", nil, []float64{-5, -5, -5}).Stack("s")
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 600, h: 400}
		d.draw()
		g, hits = d.g, d.hits
	})
	b := crHits(hits, "B")
	if g.ylo < 0 && len(b) > 0 && b[0].y < g.py(0, false) {
		t.Fatalf("the scale goes down to %v for B's -5, but B is drawn at %v (above 0: from A's top)", g.ylo, g.toY(b[0].y))
	}
}
