package ui

import (
	"image"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

// chartGallery is every kind of chart, for the tests and the pictures
type chartGallery struct {
	charts  [12]Chart
	res     [12]ChartResult
	clicked [12]bool
}

func newGallery() *chartGallery {
	g := &chartGallery{}
	months := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun"}
	g.charts[0] = Chart{Title: "Visitors", Subtitle: "a day, last 60 days", X: Axis{Time: true}, Caption: "Made up for the test"}
	g.charts[1] = Chart{Title: "Sales by month", X: Axis{Categories: months}}
	g.charts[2] = Chart{Title: "Stacked", X: Axis{Categories: months}}
	g.charts[3] = Chart{Title: "Across", X: Axis{Categories: []string{"North", "South", "East", "West"}}, Horizontal: true}
	g.charts[4] = Chart{Title: "Bubbles", X: Axis{Title: "Price"}, Y: Axis{Title: "Rating"}}
	g.charts[5] = Chart{Title: "Share", Legend: LegendRight}
	g.charts[6] = Chart{Title: "Skills", X: Axis{Categories: []string{"Go", "SQL", "UI", "Ops", "Tests"}}}
	g.charts[7] = Chart{Title: "Load", X: Axis{Categories: []string{"Mo", "Tu", "We", "Th", "Fr"}}, Y: Axis{Categories: []string{"Morning", "Day", "Evening"}}}
	g.charts[8] = Chart{Title: "Prices", X: Axis{Categories: []string{"1", "2", "3", "4", "5", "6", "7", "8"}}}
	g.charts[9] = Chart{Title: "Spread", X: Axis{Categories: []string{"A", "B", "C"}}}
	g.charts[10] = Chart{Title: "Cash flow", X: Axis{Categories: []string{"Start", "Sales", "Costs", "Tax", "End"}}}
	g.charts[11] = Chart{Title: "CPU"}
	return g
}

func (g *chartGallery) plot(k int) func(p *Plot) {
	day := float64(time.Date(2024, 3, 1, 0, 0, 0, 0, time.Local).Unix())
	switch k {
	case 0:
		return func(p *Plot) {
			var xs, a, b, lo, hi []float64
			for i := range 60 {
				xs = append(xs, day+float64(i)*86400)
				v := 1200 + 400*math.Sin(float64(i)/6) + float64(i*13%50)
				a = append(a, v)
				b = append(b, 800+200*math.Cos(float64(i)/5))
				lo, hi = append(lo, v*0.85), append(hi, v*1.15)
			}
			b[30] = math.NaN()
			p.Range("Forecast", xs, lo, hi)
			p.Line("Desktop", xs, a).Values()
			p.Line("Mobile", xs, b).Smooth()
			p.LineY(1500, "Target")
		}
	case 1:
		return func(p *Plot) {
			p.Bars("2023", []float64{12, 19, 3, 5, 2, 3}).Values()
			p.Bars("2024", []float64{15, 21, 7, 4, 9, 6})
		}
	case 2:
		return func(p *Plot) {
			p.Bars("Tea", []float64{5, 6, 7, 6, 8, 9}).Stack("a")
			p.Bars("Coffee", []float64{8, 7, 9, 10, 9, 11}).Stack("a")
			p.Bars("Juice", []float64{2, 3, 2, 4, 3, 2}).Stack("a")
		}
	case 3:
		return func(p *Plot) { p.Bars("Revenue", []float64{420, 310, 280, 120}).Values() }
	case 4:
		return func(p *Plot) {
			p.Bubbles("Shops", []float64{10, 20, 30, 45, 60}, []float64{3.2, 4.1, 4.6, 3.9, 4.8}, []float64{5, 20, 10, 40, 15})
			p.Scatter("Online", []float64{15, 25, 35, 50}, []float64{4.0, 3.5, 4.4, 4.2})
		}
	case 5:
		return func(p *Plot) {
			p.Pie([]string{"Linux", "Windows", "macOS", "Other"}, []float64{45, 30, 20, 5}).Donut(0.55)
		}
	case 6:
		return func(p *Plot) {
			p.Radar("Ann", []float64{9, 6, 7, 5, 8})
			p.Radar("Bob", []float64{6, 9, 4, 8, 6})
		}
	case 7:
		return func(p *Plot) {
			p.HeatMap("Load", [][]float64{{1, 3, 5, 2, 4}, {6, 9, 7, 8, 5}, {2, 4, 3, 6, 1}}).Values()
		}
	case 8:
		return func(p *Plot) {
			o := []float64{10, 11, 10.5, 12, 11.5, 13, 12.5, 12}
			c := []float64{11, 10.5, 12, 11.5, 13, 12.5, 12, 14}
			var h, l []float64
			for i := range o {
				h = append(h, math.Max(o[i], c[i])+0.6)
				l = append(l, math.Min(o[i], c[i])-0.5)
			}
			p.Candles("Price", nil, o, h, l, c)
		}
	case 9:
		return func(p *Plot) {
			p.Boxes("Time", [][]float64{{1, 2, 2, 3, 3, 3, 4, 9}, {2, 3, 4, 4, 5, 6}, {3, 3.5, 4, 4.5, 5, 0.5}})
		}
	case 10:
		return func(p *Plot) { p.Waterfall("Cash", []float64{100, 60, -45, -15}).Values() }
	case 11:
		return func(p *Plot) { p.Gauge("of 8 cores", 63, 0, 100) }
	}
	return nil
}

func (g *chartGallery) view(u *Ctx) {
	u.Grid(4, []float64{1, 1, 1, 1}, func() {
		for k := range g.charts {
			u.ID(k, func() {
				g.res[k] = u.Size(0, 280).Chart("chart", &g.charts[k], g.plot(k))
				g.clicked[k] = g.clicked[k] || g.res[k].Clicked
			})
		}
	})
}

func TestChartKinds(t *testing.T) {
	g := newGallery()
	tt := NewTester(Options{Width: 1400, Height: 900}, g.view)
	defer tt.Close()
	tt.Render()
	for k := range g.charts {
		st := chartStateOf(tt, k)
		if len(st.hits) == 0 && k != 11 {
			t.Errorf("chart %d: nothing to point at", k)
		}
	}
	if dir := shotsDir(); dir != "" {
		tt.SavePNG(dir + "/charts.png")
	}
	noDamageMiss(t, tt)
}

func shotsDir() string { return os.Getenv("SHOTS") }

// chartStateOf is the state of the chart k of the window
func chartStateOf(tt *Tester, k int) *chartState {
	c := tt.Ctx
	n := 0
	for i := range c.shown.nodes {
		if nd := &c.shown.nodes[i]; nd.kind == kCanvas {
			if n == k {
				if e, ok := c.states[mix(nd.id, 0xC4A27)]; ok {
					return e.v.(*chartState)
				}
			}
			n++
		}
	}
	return &chartState{}
}

// chartBox is the box of the chart k of the window
func chartBox(tt *Tester, k int) image.Rectangle {
	n := 0
	for i := range tt.Ctx.shown.nodes {
		if nd := &tt.Ctx.shown.nodes[i]; nd.kind == kCanvas {
			if n == k {
				return nd.r
			}
			n++
		}
	}
	return image.Rectangle{}
}

func TestChartInput(t *testing.T) {
	g := newGallery()
	tt := NewTester(Options{Width: 1400, Height: 900}, g.view)
	defer tt.Close()
	tt.Render()
	// the pointer on a bar: its series and its value
	st := chartStateOf(tt, 1)
	var bar chartHit
	for _, h := range st.hits {
		if h.series == "2024" && h.index == 1 {
			bar = h
		}
	}
	box := chartBox(tt, 1)
	at := func(x, y float64) (int, int) { return box.Min.X + int(x), box.Min.Y + int(y) }
	x, y := at((bar.x0+bar.x1)/2, (bar.y0+bar.y1)/2)
	tt.Move(x, y)
	tt.Move(x+1, y)
	if r := g.res[1]; !r.Hovered || r.Series != "2024" || r.Index != 1 {
		t.Fatalf("%+v", r)
	}
	if bar.text != "21" || bar.head != "Feb" {
		t.Fatal(bar.text, bar.head)
	}
	tt.ClickAt(x, y)
	if !g.clicked[1] {
		t.Fatal("no click")
	}
	// the legend hides a series
	st = chartStateOf(tt, 1)
	var li legendItem
	for _, l := range st.legend {
		if l.name == "2023" {
			li = l
		}
	}
	tt.ClickAt(at((li.x0+li.x1)/2, (li.y0+li.y1)/2))
	if g.charts[1].SeriesShown("2023") {
		t.Fatal("not hidden")
	}
	for _, h := range chartStateOf(tt, 1).hits {
		if h.series == "2023" {
			t.Fatal("a hidden series is drawn")
		}
	}
	// the line: the wheel zooms, a drag moves, Shift and a drag zoom into a box, a double click shows all
	ch := &g.charts[0]
	gm := chartStateOf(tt, 0).geom
	box = chartBox(tt, 0)
	cx, cy := box.Min.X+int((gm.x0+gm.x1)/2), box.Min.Y+int((gm.y0+gm.y1)/2)
	tt.Move(cx, cy)
	tt.Wheel(2)
	lo, hi, ok := ch.X.View()
	if !ok || hi-lo >= gm.xhi-gm.xlo {
		t.Fatal("no zoom", lo, hi, ok)
	}
	w0 := hi - lo
	tt.Drag(cx, cy, cx-60, cy)
	lo2, hi2, _ := ch.X.View()
	if lo2 <= lo || math.Abs((hi2-lo2)-w0) > 1 {
		t.Fatal("no move", lo, lo2)
	}
	tt.DoubleClickAt(cx, cy)
	if _, _, ok := ch.X.View(); ok {
		t.Fatal("not all again")
	}
	tt.Hold(Mods{Shift: true})
	tt.Drag(cx-50, cy-20, cx+30, cy+20)
	tt.Hold(Mods{})
	lo, hi, ok = ch.X.View()
	if !ok || hi-lo > (gm.xhi-gm.xlo)/2 {
		t.Fatal("no box", lo, hi)
	}
	if _, _, ok := ch.Y.View(); !ok {
		t.Fatal("the box zooms the values too")
	}
	// the shared tooltip: every series at the X
	tt.DoubleClickAt(cx, cy)
	tt.Move(cx+3, cy)
	if st := chartStateOf(tt, 0); !st.sharedOn {
		t.Fatal("no shared tooltip")
	}
	// the menu copies the data
	tt.RightClickAt(cx, cy)
	if !tt.Click("Copy the data") {
		t.Fatal("no menu\n", tt.Dump())
	}
	if s, _ := Clipboard(); !strings.Contains(s, "Desktop\n") {
		t.Fatal(s[:min(len(s), 80)])
	}
	noDamageMiss(t, tt)
}

func TestChartPieAndDark(t *testing.T) {
	g := newGallery()
	th := DarkTheme()
	tt := NewTester(Options{Width: 1400, Height: 900, Theme: &th}, g.view)
	defer tt.Close()
	tt.Render()
	st := chartStateOf(tt, 5)
	if len(st.hits) != 4 || !st.hits[0].slice || st.hits[0].head != "Linux" || !strings.Contains(st.hits[0].text, "45.0%") {
		t.Fatalf("%+v", st.hits)
	}
	// a slice under the pointer
	h := st.hits[1]
	mid := (h.a0 + h.a1) / 2
	r := (h.r0 + h.r1) / 2
	box := chartBox(tt, 5)
	x, y := box.Min.X+int(h.cx+math.Cos(mid)*r), box.Min.Y+int(h.cy+math.Sin(mid)*r)
	tt.Move(x, y)
	tt.Move(x, y+1)
	if !g.res[5].Hovered || g.res[5].Series != "Windows" {
		t.Fatalf("%+v", g.res[5])
	}
	if dir := shotsDir(); dir != "" {
		tt.SavePNG(dir + "/charts-dark.png")
	}
}

func TestChartAnimateAndSpark(t *testing.T) {
	ch := Chart{Animate: true, X: Axis{Categories: []string{"a", "b"}}}
	vals := []float64{1, 5, 3, math.NaN(), 4}
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Sparkline(vals)
		u.Chart("c", &ch, func(p *Plot) { p.Bars("x", []float64{3, 4}) })
	})
	defer tt.Close()
	if !tt.Ctx.animating {
		t.Fatal("not animating")
	}
	time.Sleep(650 * time.Millisecond)
	tt.Ctx.Wake()
	tt.Settle()
	tt.Ctx.Wake()
	tt.Settle()
	if tt.Ctx.animating {
		t.Fatal("still animating")
	}
	if n := countKind(tt, kCanvas); n != 2 {
		t.Fatal(n)
	}
}

func TestChartTicks(t *testing.T) {
	if got := numText(12500, 2500, 12500); got != "12.5K" {
		t.Fatal(got)
	}
	if got := numText(2000, 500, 3000); got != "2,000" {
		t.Fatal(got)
	}
	if got := numText(0.25, 0.05, 1); got != "0.25" {
		t.Fatal(got)
	}
	ts, step := timeTicks(float64(time.Date(2024, 1, 1, 0, 0, 0, 0, time.Local).Unix()), float64(time.Date(2024, 12, 31, 0, 0, 0, 0, time.Local).Unix()), 6)
	if len(ts) < 4 || time.Unix(int64(ts[0]), 0).Day() != 1 || step < 28*86400 {
		t.Fatal(len(ts), step)
	}
	if q := quartiles([]float64{1, 2, 3, 4, 100}); q[4] != 4 || q[2] != 3 {
		t.Fatal(q)
	}
	xs := make([]float64, 100000)
	ys := make([]float64, len(xs))
	for i := range xs {
		xs[i], ys[i] = float64(i), math.Sin(float64(i)/1000)
	}
	dx, _, _ := decimate(xs, ys, func(x float64) float64 { return x / 100 }, 1000)
	if len(dx) > 2100 {
		t.Fatal(len(dx))
	}
}
