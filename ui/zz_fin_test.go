package ui

import (
	"fmt"
	"github.com/randstev/vgoui/internal/platform"
	"image/color"
	"math"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func nearAll(t *testing.T, name string, got, want []float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d values, want %d", name, len(got), len(want))
	}
	for i := range got {
		if math.IsNaN(want[i]) != math.IsNaN(got[i]) || !math.IsNaN(want[i]) && math.Abs(got[i]-want[i]) > 1e-9*math.Max(1, math.Abs(want[i])) {
			t.Errorf("%s[%d] = %v, want %v (all %v)", name, i, got[i], want[i], got)
		}
	}
}

func TestIndicators(t *testing.T) {
	nearAll(t, "SMA", SMA([]float64{1, 2, 3, 4, 5}, 3), []float64{nan, nan, 2, 3, 4})
	nearAll(t, "SMA nan", SMA([]float64{1, 2, nan, 4, 5, 6, 7}, 2), []float64{nan, 1.5, nan, nan, 4.5, 5.5, 6.5})
	nearAll(t, "SMA 0", SMA([]float64{1, 2}, 0), []float64{nan, nan})
	nearAll(t, "EMA", EMA([]float64{1, 2, 3, 4, 5}, 3), []float64{nan, nan, 2, 3, 4})
	nearAll(t, "EMA nan", EMA([]float64{nan, 2, 4, nan, 8}, 2), []float64{nan, nan, 3, nan, 3 + 2.0/3*5})
	nearAll(t, "WMA", WMA([]float64{1, 2, 3, 4}, 3), []float64{nan, nan, 14.0 / 6, 20.0 / 6})
	mid, lo, hi := Bollinger([]float64{1, 2, 3}, 3, 2)
	sd := math.Sqrt(2.0 / 3)
	nearAll(t, "Bollinger mid", mid, []float64{nan, nan, 2})
	nearAll(t, "Bollinger lo", lo, []float64{nan, nan, 2 - 2*sd})
	nearAll(t, "Bollinger hi", hi, []float64{nan, nan, 2 + 2*sd})
	nearAll(t, "RSI", RSI([]float64{1, 2, 3, 2, 3}, 2), []float64{nan, nan, 100, 50, 75})
	nearAll(t, "RSI flat", RSI([]float64{5, 5, 5}, 2), []float64{nan, nan, 50})
	nearAll(t, "RSI short", RSI([]float64{1, 2}, 5), []float64{nan, nan})
	line, sig, hist := MACD([]float64{1, 2, 3, 4, 5, 6}, 2, 3, 2)
	nearAll(t, "MACD", line, []float64{nan, nan, 0.5, 0.5, 0.5, 0.5})
	nearAll(t, "MACD signal", sig, []float64{nan, nan, nan, 0.5, 0.5, 0.5})
	nearAll(t, "MACD hist", hist, []float64{nan, nan, nan, 0, 0, 0})
	k, d := Stochastic([]float64{3, 4, 5}, []float64{1, 2, 3}, []float64{2, 3, 5}, 2, 1)
	nearAll(t, "%K", k, []float64{nan, 200.0 / 3, 100})
	nearAll(t, "%D", d, []float64{nan, 200.0 / 3, 100})
	_, d = Stochastic([]float64{3, 4, 5}, []float64{1, 2, 3}, []float64{2, 3, 5}, 2, 2)
	nearAll(t, "%D 2", d, []float64{nan, nan, (200.0/3 + 100) / 2})
	nearAll(t, "TR", TrueRange([]float64{2, 3, 4}, []float64{1, 1, 2}, []float64{1.5, 2.5, 3}), []float64{1, 2, 2})
	nearAll(t, "ATR", ATR([]float64{2, 3, 4}, []float64{1, 1, 2}, []float64{1.5, 2.5, 3}, 2), []float64{nan, 1.5, 1.75})
	nearAll(t, "VWAP", VWAP(nil, []float64{10, 20}, []float64{10, 20}, []float64{10, 20}, []float64{1, 3}), []float64{10, 17.5})
	day := float64(time.Date(2024, 3, 4, 10, 0, 0, 0, time.Local).Unix())
	nearAll(t, "VWAP days", VWAP([]float64{day, day + 3600, day + 86400}, []float64{10, 20, 30}, []float64{10, 20, 30}, []float64{10, 20, 30}, []float64{1, 3, 2}),
		[]float64{10, 17.5, 30})
	o, h, l, c := HeikinAshi([]float64{1, 2}, []float64{3, 4}, []float64{0, 1}, []float64{2, 3})
	nearAll(t, "HA open", o, []float64{1.5, 1.5})
	nearAll(t, "HA high", h, []float64{3, 4})
	nearAll(t, "HA low", l, []float64{0, 1})
	nearAll(t, "HA close", c, []float64{1.5, 2.5})
	// a long SMA keeps its precision
	r := rand.New(rand.NewSource(1))
	v := make([]float64, 5000)
	for i := range v {
		v[i] = 1e6 + r.Float64()
	}
	s := SMA(v, 50)
	want := 0.0
	for _, x := range v[len(v)-50:] {
		want += x
	}
	if got := s[len(s)-1]; math.Abs(got-want/50) > 1e-6 {
		t.Errorf("SMA drifts: %v, want %v", got, want/50)
	}
	// nothing to compute: no panic
	for _, f := range []func(){
		func() { EMA(nil, 3) }, func() { WMA([]float64{1}, 0) }, func() { Bollinger(nil, 20, 2) },
		func() { MACD(nil, 12, 26, 9) }, func() { Stochastic(nil, nil, nil, 0, 0) }, func() { ATR(nil, nil, nil, 14) },
		func() { VWAP(nil, nil, nil, nil, nil) }, func() { HeikinAshi(nil, nil, nil, nil) }, func() { RSI([]float64{nan, 1, 2}, 1) },
	} {
		f()
	}
}

func TestGaplessIndex(t *testing.T) {
	xs := []float64{0, 1, 2, 10, 11} // a weekend between 2 and 10
	for _, c := range []struct{ x, f float64 }{{0, 0}, {2, 2}, {6, 2.5}, {10, 3}, {11, 4}, {-1, -1}, {13, 6}} {
		if got := idxOf(xs, c.x); math.Abs(got-c.f) > 1e-12 {
			t.Errorf("idxOf(%v) = %v, want %v", c.x, got, c.f)
		}
		if got := idxTo(xs, c.f); math.Abs(got-c.x) > 1e-12 {
			t.Errorf("idxTo(%v) = %v, want %v", c.f, got, c.x)
		}
	}
}

// finBars are made-up prices of n trading days
func finData(n int) (ts, o, h, l, c, v []float64) {
	r := rand.New(rand.NewSource(3))
	var tt []time.Time
	for d := time.Date(2024, 1, 1, 0, 0, 0, 0, time.Local); len(tt) < n; d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			tt = append(tt, d)
		}
	}
	ts = Times(tt)
	p := 100.0
	for range n {
		op := p + r.NormFloat64()
		cl := op + r.NormFloat64()*2
		o, c = append(o, op), append(c, cl)
		h, l = append(h, math.Max(op, cl)+r.Float64()), append(l, math.Min(op, cl)-r.Float64())
		v = append(v, 1e6+r.Float64()*1e6)
		p = cl
	}
	return
}

func TestFinPanes(t *testing.T) {
	ts, o, h, l, c, v := finData(120)
	ch := Chart{X: Axis{Time: true, Gapless: true}, Y: Axis{Right: true}, Legend: LegendNone, Crosshair: CrosshairSnap, FitY: true}
	var res ChartResult
	tt := NewTester(Options{Width: 800, Height: 600}, func(u *Ctx) {
		res = u.Chart("c", &ch, func(p *Plot) {
			p.Candles("Price", ts, o, h, l, c).LastValue(true)
			p.Line("SMA", ts, SMA(c, 10))
			p.Pane(0.2, Axis{})
			p.Volume("Volume", ts, v, o, c)
			p.Pane(0.25, Axis{Min: 0, Max: 100})
			p.Line("RSI", ts, RSI(c, 14))
		})
	})
	defer tt.Close()
	tt.Render()
	st := chartStateOf(tt, 0)
	if len(st.panes) != 3 {
		t.Fatalf("%d panes, want 3", len(st.panes))
	}
	var hs []float64
	for i, pg := range st.panes {
		hs = append(hs, pg.y1-pg.y0)
		if i > 0 && !(pg.y0 > st.panes[i-1].y1) {
			t.Errorf("pane %d at %v..%v overlaps the one above (%v)", i, pg.y0, pg.y1, st.panes[i-1].y1)
		}
	}
	total := hs[0] + hs[1] + hs[2]
	if math.Abs(hs[1]/total-0.2) > 0.01 || math.Abs(hs[2]/total-0.25) > 0.01 {
		t.Errorf("pane heights %v: not their shares", hs)
	}
	if st.panes[2].ylo != 0 || st.panes[2].yhi != 100 {
		t.Errorf("the pane's Min and Max: %v..%v", st.panes[2].ylo, st.panes[2].yhi)
	}
	// the labels of X only under the last pane; inside the plots nothing
	// but the labels at the right
	b := chartBox(tt, 0)
	g := st.geom
	under := 0
	p := chartPainter(tt, 0)
	for _, it := range p.ops {
		if it.op != opText {
			continue
		}
		x, y := it.r.x0, it.r.y0
		if y >= st.panes[2].y1 {
			under++
			continue
		}
		if x >= g.x0 && x < g.x1-4 && y > st.panes[0].y0 {
			t.Errorf("a text %q at %v,%v inside the plots", it.text, x, y)
		}
	}
	if under < 3 {
		t.Errorf("%d labels under the last pane", under)
	}
	// the gapless axis: the bars evenly spaced across the weekends
	d0, d1 := g.px(ts[4])-g.px(ts[3]), g.px(ts[5])-g.px(ts[4]) // Friday to Monday, Monday to Tuesday
	if math.Abs(d0-d1) > 1e-6 {
		t.Errorf("a weekend leaves a gap: %v against %v", d0, d1)
	}
	// the crosshair over the RSI pane: a value of it, the date in full
	mid := st.panes[2]
	tt.Move(b.Min.X+int(g.x0+(g.x1-g.x0)/2), b.Min.Y+int((mid.y0+mid.y1)/2))
	tt.Render()
	st = chartStateOf(tt, 0)
	if !st.cross {
		t.Fatal("no crosshair")
	}
	if !(res.Y > 20 && res.Y < 80) {
		t.Errorf("the pointer's Y %v is not of the pane under it", res.Y)
	}
	texts := strings.Join(chartTexts(tt, 0), "|")
	if !strings.Contains(texts, ", 2024") {
		t.Errorf("no date of the crosshair in %s", texts)
	}
	for _, s := range []string{"O", "H", "L", "C", "Volume", "RSI", "SMA"} {
		if !strings.Contains("|"+texts+"|", "|"+s+"|") {
			t.Errorf("the shared tooltip has no %q: %s", s, texts)
		}
	}
	// the wheel zooms X of all the panes, and the prices fit what is shown
	y0, y1 := st.panes[0].ylo, st.panes[0].yhi
	for range 4 {
		tt.Wheel(1)
	}
	tt.Render()
	st = chartStateOf(tt, 0)
	if !ch.X.viewOn {
		t.Fatal("the wheel did not zoom")
	}
	if len(st.panes) != 3 || st.panes[2].ylo != 0 {
		t.Error("the panes are lost in the zoom")
	}
	if !(st.panes[0].yhi-st.panes[0].ylo < y1-y0) {
		t.Errorf("FitY: the prices' range %v..%v not narrower than %v..%v", st.panes[0].ylo, st.panes[0].yhi, y0, y1)
	}
	from, _, _ := ch.X.View()
	tt.Drag(b.Min.X+400, b.Min.Y+100, b.Min.X+300, b.Min.Y+100)
	if f2, _, _ := ch.X.View(); !(f2 > from) {
		t.Errorf("a drag to the left did not move the view on: %v, %v", from, f2)
	}
	if dir := shotsDir(); dir != "" {
		tt.Move(b.Min.X+300, b.Min.Y+200)
		tt.SavePNG(filepath.Join(dir, "fin-zoomed.png"))
	}
	tt.DoubleClickAt(b.Min.X+400, b.Min.Y+100)
	if ch.X.viewOn {
		t.Error("a double click did not show all")
	}
}

// chartPainter is the painter of the chart k
func chartPainter(tt *Tester, k int) *Painter {
	n := 0
	for i := range tt.Ctx.shown.nodes {
		if nd := &tt.Ctx.shown.nodes[i]; nd.kind == kCanvas {
			if n == k {
				p, _ := nd.ext.(*Painter)
				return p
			}
			n++
		}
	}
	return &Painter{}
}

// TestCandlesCrisp: the candles are whole pixels of their colours, and
// of one width
func TestCandlesCrisp(t *testing.T) {
	ts, o, h, l, c, _ := finData(60)
	for _, look := range []uint8{candleFilled, candleHollow, candleBars} {
		for _, n := range []int{60, 25} {
			ch := Chart{X: Axis{Time: true, Gapless: true, Hidden: true, NoGrid: true}, Y: Axis{Hidden: true, NoGrid: true}, Legend: LegendNone}
			plot := &Plot{ch: &ch}
			s := plot.Candles("p", ts[:n], o, h, l, c)
			s.look = look
			var g chartGeom
			img := DrawImage(500, 300, 1, func(q *Painter) {
				d := &chartDraw{c: q.c, p: q, ch: &ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 500, h: 300}
				d.draw()
				g = d.g
			})
			th := LightTheme()
			ok := map[color.RGBA]bool{rgbaOf(th.Success): true, rgbaOf(th.Danger): true, rgbaOf(th.Field): true}
			bad := 0
			widths := map[int]int{}
			for y := int(g.y0) + 2; y < int(g.y1)-2; y++ {
				run := 0
				for x := int(g.x0) + 2; x < int(g.x1)-2; x++ {
					px := img.RGBAAt(x, y)
					if !ok[px] {
						bad++
					}
					if px == rgbaOf(th.Success) || px == rgbaOf(th.Danger) {
						run++
					} else if run > 0 {
						widths[run]++
						run = 0
					}
				}
			}
			if bad > 0 {
				t.Errorf("look %d, %d candles: %d pixels blurred", look, n, bad)
			}
			if look == candleFilled && len(widths) > 3 { // the body, the wick (and where a wick meets a body)
				t.Errorf("%d candles of many widths: %v", n, widths)
			}
		}
	}
}

func TestFinEdges(t *testing.T) {
	ts, o, h, l, c, v := finData(30)
	big := 100000
	bt, bo, bh, bl, bc, bv := finData(big)
	cases := []struct {
		name string
		ch   Chart
		f    func(p *Plot)
	}{
		{"candles empty", Chart{X: Axis{Gapless: true, Time: true}}, func(p *Plot) { p.Candles("a", nil, nil, nil, nil, nil) }},
		{"candles one", Chart{X: Axis{Gapless: true, Time: true}, Crosshair: CrosshairSnap}, func(p *Plot) {
			p.Candles("a", ts[:1], o, h, l, c).LastValue(true)
			p.Volume("v", ts[:1], v, o, c)
		}},
		{"candles nan", Chart{X: Axis{Time: true}, FitY: true}, func(p *Plot) {
			p.Candles("a", ts[:4], []float64{nan, 1, pinf, 2}, []float64{3, nan, 4, 5}, []float64{0, 1, ninf, 1}, []float64{1, 2, 3, nan}).Hollow().LastValue(true)
		}},
		{"ohlc short", Chart{}, func(p *Plot) { p.OHLC("a", nil, []float64{1, 2, 3}, []float64{2}, nil, []float64{1, 2}) }},
		{"xs nan", Chart{X: Axis{Gapless: true}}, func(p *Plot) { p.Candles("a", []float64{0, nan, 2, 2}, o, h, l, c) }},
		{"xs unsorted", Chart{X: Axis{Gapless: true, Time: true}}, func(p *Plot) { p.Candles("a", []float64{ts[3], ts[1], ts[2]}, o, h, l, c) }},
		{"panes empty", Chart{Crosshair: CrosshairFree}, func(p *Plot) { p.Pane(0, Axis{}); p.Pane(-1, Axis{Title: "x"}) }},
		{"panes many", Chart{Crosshair: CrosshairSnap}, func(p *Plot) {
			p.Line("a", nil, c)
			for range 9 {
				p.Pane(0.3, Axis{Title: "p"})
				p.Columns("m", nil, []float64{1, -1, nan, pinf})
			}
		}},
		{"panes horiz", Chart{Horizontal: true}, func(p *Plot) { p.Bars("a", c[:3]); p.Pane(0.3, Axis{}); p.Bars("b", c[:3]) }},
		{"panes log", Chart{FitY: true, Y: Axis{Log: true}}, func(p *Plot) {
			p.Line("a", nil, []float64{-1, 0, 5})
			p.Pane(0.3, Axis{Log: true})
			p.Line("b", nil, []float64{0, 0})
		}},
		{"volume nan", Chart{}, func(p *Plot) { p.Volume("v", nil, []float64{nan, pinf, -1}, nil, []float64{1, nan}).Overlay(0.3) }},
		{"overlay alone", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{nan, nan}).Overlay(2) }},
		{"depth empty", Chart{}, func(p *Plot) { p.Bids("b", nil, nil); p.Asks("a", []float64{1}, []float64{nan}) }},
		{"depth one side", Chart{}, func(p *Plot) { p.Asks("a", []float64{3, 1, 2}, []float64{1, 1, 1}) }},
		{"gapless one", Chart{X: Axis{Gapless: true, Time: true}}, func(p *Plot) { p.Line("a", ts[:1], c) }},
		{"gapless same", Chart{X: Axis{Gapless: true, Time: true}}, func(p *Plot) { p.Line("a", []float64{5, 5, 5}, c) }},
		{"gapless numbers", Chart{X: Axis{Gapless: true}}, func(p *Plot) { p.Line("a", []float64{1, 2, 50, 51}, c) }},
		{"gapless huge", Chart{X: Axis{Gapless: true, Time: true}}, func(p *Plot) { p.Line("a", []float64{-1e300, 0, 1e300}, c) }},
		{"many candles", Chart{X: Axis{Gapless: true, Time: true}, FitY: true, Crosshair: CrosshairSnap}, func(p *Plot) {
			p.Candles("a", bt, bo, bh, bl, bc).LastValue(true)
			p.Line("s", bt, SMA(bc, 200))
			p.Pane(0.2, Axis{})
			p.Volume("v", bt, bv, bo, bc)
		}},
	}
	for _, tc := range cases {
		inTime(t, tc.name, 10*time.Second, func() {
			tt := edgeChart(t, tc.name, tc.ch, tc.f)
			for _, s := range chartTexts(tt, 0) {
				if badChartText.MatchString(s) {
					t.Errorf("%s: bad text %q", tc.name, s)
				}
			}
			tt.Close()
		})
	}
}

// TestFinTicks: the labels of trading days are the months and the days
// of the data, and leave room between them
func TestFinTicks(t *testing.T) {
	ts, o, h, l, c, _ := finData(250)
	ch := Chart{X: Axis{Time: true, Gapless: true}, Legend: LegendNone}
	tt := NewTester(Options{Width: 900, Height: 400}, func(u *Ctx) {
		u.Chart("c", &ch, func(p *Plot) { p.Candles("a", ts, o, h, l, c) })
	})
	defer tt.Close()
	tt.Render()
	p := chartPainter(tt, 0)
	st := chartStateOf(tt, 0)
	var xs []float64
	months := 0
	for _, it := range p.ops {
		if it.op == opText && it.r.y0 > st.geom.y1 {
			xs = append(xs, it.r.x0)
			if _, err := time.Parse("Jan", it.text); err == nil {
				months++
			}
		}
	}
	if months < 6 {
		t.Errorf("%d months among the labels", months)
	}
	for i := 1; i < len(xs); i++ {
		if xs[i]-xs[i-1] < 20 {
			t.Errorf("labels at %v and %v: too close", xs[i-1], xs[i])
		}
	}
}

// stockView is a chart of prices with three panes under it, as the gallery's
func stockView(ch *Chart, ts, o, h, l, c, v []float64) func(u *Ctx) {
	return func(u *Ctx) {
		u.Chart("c", ch, func(p *Plot) {
			_, lo, hi := Bollinger(c, 20, 2)
			p.Range("Bollinger", ts, lo, hi)
			p.Candles("ACME", ts, o, h, l, c).LastValue(true)
			p.Line("SMA 20", ts, SMA(c, 20))
			p.Pane(0.14, Axis{Title: "Volume"})
			p.Volume("Volume", ts, v, o, c)
			p.Pane(0.16, Axis{Title: "RSI 14", Min: 0, Max: 100})
			p.Line("RSI", ts, RSI(c, 14)).LastValue(false)
			p.Pane(0.18, Axis{Title: "MACD"})
			m, sig, hist := MACD(c, 12, 26, 9)
			p.Columns("Histogram", ts, hist)
			p.Line("MACD", ts, m)
			p.Line("Signal", ts, sig)
		})
	}
}

// scaleLabels are the texts of the scale at the right of the plot: the
// labels (in the dim colour) and the others (the tags), as boxes
func scaleLabels(tt *Tester, g chartGeom, lh float64) (labels, tags []rectF, texts []string) {
	dim := tt.Ctx.Theme().DimText
	for _, it := range chartPainter(tt, 0).ops {
		if it.op != opText || it.r.x0 < g.x1+2 {
			continue
		}
		r := rectF{it.r.x0, it.r.y0, it.r.x0 + 1, it.r.y0 + lh}
		if it.col == dim {
			labels = append(labels, r)
			texts = append(texts, it.text)
		} else {
			tags = append(tags, r)
		}
	}
	return
}

// TestFinPaneEdges: at the scales of screens, one line between two panes
// (no line of the grid along it), the lines of the grid of X on to it,
// the labels clear of it, two labels at least in the prices, no label
// under a tag
func TestFinPaneEdges(t *testing.T) {
	defer platform.SetHeadlessScreen(1920, 1080, 1)
	ts, o, h, l, c, v := finData(160)
	for _, scale := range []float64{1, 1.5, 2} {
		for _, size := range [][2]int{{1000, 640}, {520, 380}} {
			for _, dark := range []bool{false, true} {
				platform.SetHeadlessScreen(1920, 1080, scale)
				ch := Chart{X: Axis{Time: true, Gapless: true}, Y: Axis{Right: true}, Crosshair: CrosshairSnap, FitY: true}
				view := stockView(&ch, ts, o, h, l, c, v)
				tt := NewTester(Options{Width: size[0], Height: size[1]}, func(u *Ctx) {
					if dark {
						u.SetTheme(DarkTheme())
					}
					u.Weight(1).Col(func() { view(u) })
				})
				name := func() string { return fmt.Sprintf("scale %v %v dark %v", scale, size, dark) }
				tt.Render()
				st := chartStateOf(tt, 0)
				b := chartBox(tt, 0)
				g := st.geom
				panes := st.panes
				if len(panes) != 4 {
					t.Fatalf("%s: %d panes", name(), len(panes))
				}
				// the crosshair at the top of the volume
				tt.Move(b.Min.X+int(g.x0+(g.x1-g.x0)*0.8), b.Min.Y+int(panes[1].y0+3))
				tt.Render()
				st = chartStateOf(tt, 0)
				g, panes = st.geom, st.panes
				var seps []float64
				for _, pg := range panes[1:] {
					seps = append(seps, math.Round(pg.y0-5)+0.5)
				}
				vert := 0
				for _, it := range chartPainter(tt, 0).ops {
					if it.op != opLine {
						continue
					}
					if it.r.x0 == it.r.x1 && it.r.y0 <= panes[0].y0+0.5 && it.r.y1 >= panes[len(panes)-1].y1-0.5 {
						vert++
					}
					if it.r.y0 != it.r.y1 || it.r.x0 > g.x0+1 || it.r.x1 < g.x1-1 || it.r.x0 < g.x0-1 {
						continue // not a line of the grid across the plot
					}
					for _, sy := range seps {
						if math.Abs(it.r.y0-sy) < 8 {
							t.Errorf("%s: a line at %v by the one between the panes at %v", name(), it.r.y0, sy)
						}
					}
				}
				if vert < 3 {
					t.Errorf("%s: %d lines of X through all the panes", name(), vert)
				}
				lh := chartLH(tt)
				labels, tags, texts := scaleLabels(tt, g, lh)
				for _, r := range labels {
					for _, sy := range seps {
						if r.y0 < sy+2 && r.y1 > sy-2 {
							t.Errorf("%s: a label at %v..%v on the line between the panes at %v", name(), r.y0, r.y1, sy)
						}
					}
					for _, q := range tags { // the letters, a line's middle part
						if r.y0+3 < q.y1-3 && q.y0+3 < r.y1-3 {
							t.Errorf("%s: a label at %v under a tag at %v", name(), r.y0, q.y0)
						}
					}
				}
				main := 0
				for _, r := range labels {
					if r.y0 >= panes[0].y0-lh && r.y1 <= panes[0].y1+lh {
						main++
					}
				}
				if main < 2 {
					t.Errorf("%s: %d labels of the prices: %v", name(), main, texts)
				}
				if dir := shotsDir(); dir != "" && size[0] == 520 && !dark {
					tt.SavePNG(filepath.Join(dir, fmt.Sprintf("fin-edges-%v.png", scale)))
				}
				tt.Close()
			}
		}
	}
}

// chartLH is the height of a line of the charts' text
func chartLH(tt *Tester) float64 {
	var lh float64
	DrawImage(10, 10, 1, func(p *Painter) { _, lh = p.MeasureText("Ag", 0, tt.Ctx.Theme().FontSize) })
	return lh
}

// TestFinOverlayLabels: no label of the prices beside the volume at the foot
func TestFinOverlayLabels(t *testing.T) {
	ts, o, h, l, c, v := finData(90)
	for _, size := range [][2]int{{1000, 640}, {520, 380}} {
		ch := Chart{X: Axis{Time: true, Gapless: true}, Y: Axis{Right: true}, Legend: LegendNone}
		tt := NewTester(Options{Width: size[0], Height: size[1]}, func(u *Ctx) {
			u.Chart("c", &ch, func(p *Plot) {
				p.Volume("Volume", ts, v, o, c).Overlay(0.22)
				p.Candles("Price", ts, o, h, l, c).LastValue(true)
			})
		})
		tt.Render()
		g := chartStateOf(tt, 0).geom
		lh := chartLH(tt)
		labels, _, texts := scaleLabels(tt, g, lh)
		top := g.y1 - 0.22*(g.y1-g.y0)
		for i, r := range labels {
			if (r.y0+r.y1)/2 > top {
				t.Errorf("%v: the label %q at %v beside the volume (from %v)", size, texts[i], r.y0, top)
			}
		}
		if len(labels) < 3 {
			t.Errorf("%v: labels %v", size, texts)
		}
		tt.Close()
	}
}

// TestFinSessions: a line of Sessions is broken where a day begins; the
// same without is joined
func TestFinSessions(t *testing.T) {
	var ts, ys []float64
	for d := range 2 {
		for m := range 40 {
			ts = append(ts, float64(time.Date(2024, 3, 4+d, 9, 30+5*m, 0, 0, time.Local).Unix()))
			ys = append(ys, float64(10+10*d))
		}
	}
	for _, broken := range []bool{false, true} {
		ch := Chart{X: Axis{Time: true, Gapless: true, NoGrid: true}, Y: Axis{NoGrid: true, Min: 0, Max: 30}, Legend: LegendNone}
		plot := &Plot{ch: &ch}
		s := plot.Line("v", ts, ys).Color(color.NRGBA{255, 0, 0, 255})
		if broken {
			s.Sessions()
		}
		var g chartGeom
		img := DrawImage(400, 300, 1, func(q *Painter) {
			d := &chartDraw{c: q.c, p: q, ch: &ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 400, h: 300}
			d.draw()
			g = d.g
		})
		x := int((g.px(ts[39]) + g.px(ts[40])) / 2)
		red := 0
		for y := int(g.py(13, false)); y > int(g.py(17, false)); y-- {
			if px := img.RGBAAt(x, y); px.R > 200 && px.G < 120 {
				red++
			}
		}
		if broken && red > 0 || !broken && red == 0 {
			t.Errorf("Sessions %v: %d pixels of the jump between the days", broken, red)
		}
	}
	day := float64(time.Date(2024, 3, 4, 15, 55, 0, 0, time.Local).Unix())
	if newDay(day, day+60) || !newDay(day, day+18*3600) || newDay(math.NaN(), day) || newDay(-1e300, day) {
		t.Error("newDay")
	}
}

// TestFinFirstLabel: the first label of a gapless axis of time says the
// larger unit: no bare day nor bare month
func TestFinFirstLabel(t *testing.T) {
	ts, o, h, l, c, _ := finData(800)
	for _, size := range [][2]int{{1000, 400}, {520, 380}, {360, 300}} {
		for _, from := range []int{0, 37, 600} {
			ch := Chart{X: Axis{Time: true, Gapless: true}, Legend: LegendNone}
			ch.X.SetView(ts[from], ts[len(ts)-1])
			tt := NewTester(Options{Width: size[0], Height: size[1]}, func(u *Ctx) {
				u.Chart("c", &ch, func(p *Plot) { p.Candles("a", ts, o, h, l, c) })
			})
			tt.Render()
			st := chartStateOf(tt, 0)
			first := ""
			fx := math.Inf(1)
			for _, it := range chartPainter(tt, 0).ops {
				if it.op == opText && it.r.y0 > st.geom.y1 && it.r.x0 < fx {
					first, fx = it.text, it.r.x0
				}
			}
			_, errMonth := time.Parse("Jan", first)
			_, errDay := time.Parse("2", first)
			if first == "" || errMonth == nil || errDay == nil {
				t.Errorf("%v from %d: the first label %q", size, from, first)
			}
			tt.Close()
		}
	}
}

// TestFinTagText: the text of a tag is the one of more contrast
func TestFinTagText(t *testing.T) {
	ratio := func(a, b color.NRGBA) float64 {
		lum := func(c color.NRGBA) float64 {
			f := func(v uint8) float64 {
				x := float64(v) / 255
				if x <= 0.04045 {
					return x / 12.92
				}
				return math.Pow((x+0.055)/1.055, 2.4)
			}
			return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
		}
		x, y := lum(a), lum(b)
		return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
	}
	for _, th := range []Theme{LightTheme(), DarkTheme()} {
		for _, bg := range []color.NRGBA{th.Success, th.Danger, th.Accent, th.Text, {0x12, 0x9C, 0x8E, 255}, {255, 255, 0, 255}} {
			fg := contrastText(bg)
			other := rgb(0xFFFFFF)
			if fg == other {
				other = rgb(0x111111)
			}
			if ratio(fg, bg) < ratio(other, bg) {
				t.Errorf("on %v: %v of less contrast", bg, fg)
			}
		}
	}
	if contrastText(DarkTheme().Success) == rgb(0xFFFFFF) {
		t.Error("white on the bright green of the dark theme")
	}
}

// TestFinLegendGlyphs: candles and volume have pictures of their own in
// the legend, not the same squares
func TestFinLegendGlyphs(t *testing.T) {
	ts, o, h, l, c, v := finData(30)
	ch := Chart{X: Axis{Time: true, Gapless: true}}
	plot := &Plot{ch: &ch}
	plot.Candles("Price", ts, o, h, l, c)
	plot.Volume("Volume", ts, v, o, c).Overlay(0.2)
	plot.Columns("Hist", ts, c)
	plot.OHLC("Bars", ts, o, h, l, c)
	var items []legendEntry
	DrawImage(500, 300, 1, func(q *Painter) {
		d := &chartDraw{c: q.c, p: q, ch: &ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 500, h: 300}
		d.draw()
		items = d.legendItems()
	})
	seen := map[uint8]string{}
	for _, it := range items {
		if it.glyph == 0 {
			t.Errorf("%s: no picture of its own", it.name)
		}
		if o, ok := seen[it.glyph]; ok {
			t.Errorf("%s and %s: the same picture", o, it.name)
		}
		seen[it.glyph] = it.name
	}
}

// TestFinTipCompact: the tooltip of a small chart with panes has the
// prices and the pane under the pointer, away from the pointer, not over
// the scale
func TestFinTipCompact(t *testing.T) {
	ts, o, h, l, c, v := finData(160)
	ch := Chart{X: Axis{Time: true, Gapless: true}, Y: Axis{Right: true}, Crosshair: CrosshairSnap, FitY: true}
	tt := NewTester(Options{Width: 520, Height: 380}, stockView(&ch, ts, o, h, l, c, v))
	defer tt.Close()
	tt.Render()
	count := func(s string) int {
		n := 0
		for _, x := range chartTexts(tt, 0) {
			if x == s {
				n++
			}
		}
		return n
	}
	sig, sma := count("Signal"), count("SMA 20")
	st := chartStateOf(tt, 0)
	b := chartBox(tt, 0)
	g := st.geom
	rsi := st.panes[2]
	px := g.x0 + (g.x1-g.x0)*0.75
	tt.Move(b.Min.X+int(px), b.Min.Y+int((rsi.y0+rsi.y1)/2))
	tt.Render()
	if count("RSI") == 0 || count("O") != 1 {
		t.Errorf("no RSI or prices in the tooltip: %v", chartTexts(tt, 0))
	}
	if count("Signal") != sig || count("SMA 20") != sma {
		t.Errorf("the tooltip of a small chart has the series of other panes: %v", chartTexts(tt, 0))
	}
	popup := tt.Ctx.Theme().Popup
	found := false
	for _, it := range chartPainter(tt, 0).ops {
		if it.op == opFill && it.col == popup && it.r.x0 > 0 && it.r.x1-it.r.x0 > 40 && it.r.y1-it.r.y0 > 30 {
			found = true
			if it.r.x1 > g.x1+0.5 || it.r.x1 > px {
				t.Errorf("the tooltip %v over the scale (%v) or the pointer (%v)", it.r, g.x1, px)
			}
		}
	}
	if !found {
		t.Error("no tooltip")
	}
}

// A view that starts a few bars in, over more bars than the labels go
// through one by one: the bar before the first tried is not before the data
// (it was xs[-1])
func TestGaplessViewNearStart(t *testing.T) {
	bt, bo, bh, bl, bc, _ := finData(20000)
	ch := Chart{X: Axis{Gapless: true, Time: true}}
	ch.X.SetView(bt[3], bt[len(bt)-1])
	inTime(t, "near start", 10*time.Second, func() {
		tt := NewTester(Options{Width: 420, Height: 300}, func(u *Ctx) {
			u.Chart("c", &ch, func(p *Plot) { p.Candles("a", bt, bo, bh, bl, bc) })
		})
		defer tt.Close()
		tt.Render()
		if len(chartTexts(tt, 0)) == 0 {
			t.Error("no labels")
		}
	})
}

// fieldsOf finds the zone once and reads the rest of the wall clock: the
// same as the methods of the local time, over years and the changes of
// summer time, in a zone with them
func TestFieldsOfLocal(t *testing.T) {
	for _, name := range []string{"Local", "Europe/Berlin", "America/New_York", "Australia/Lord_Howe"} {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Logf("%s: %v", name, err)
			continue
		}
		for u := time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC); u.Year() < 2300; u = u.Add(7*time.Hour + 13*time.Minute) {
			lt := u.In(loc)
			f := fieldsOf(lt)
			if f.year != lt.Year() || f.month != lt.Month() || f.yd != lt.YearDay() || f.wd != lt.Weekday() ||
				f.minute != lt.Hour()*60+lt.Minute() || f.unix != lt.Unix() {
				t.Fatalf("%s %v: %+v", name, lt, f)
			}
			if u.Year() > 2030 { // far on: a sample a month
				u = u.AddDate(0, 1, 0)
			}
		}
	}
}
