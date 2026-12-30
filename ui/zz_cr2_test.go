package ui

import (
	"image/color"
	"math"
	"math/rand"
	"testing"
	"time"
)

// The calendar's hits (and so ChartResult.Index) carry the day's number
// since 1970, not the place of the day in the data given
func TestCr2CalendarIndex(t *testing.T) {
	days := []time.Time{time.Date(2024, 3, 5, 12, 0, 0, 0, time.UTC)}
	hits := drawChart(&Chart{}, 1000, 300, false, func(p *Plot) {
		p.Calendar("c", days, []float64{7}, CalendarOptions{})
	})
	for _, h := range hits {
		if h.text != "—" {
			if h.index != 0 {
				t.Fatalf("the only day of the data has Index %d, not 0", h.index)
			}
		}
	}
}

// A task without a Start in a group: its zero time (as UnixNano, ~1754)
// stretches the group's span far to the left
func TestCr2GanttZeroStartInGroup(t *testing.T) {
	d0 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	tasks := []Task{
		{Name: "a", Group: "G", Start: d0, End: d0.AddDate(0, 0, 10)},
		{Name: "b", Group: "G", Start: d0.AddDate(0, 0, 20), End: d0.AddDate(0, 0, 30)},
		{Name: "later", Group: "G"}, // not planned yet
	}
	var a float64
	DrawImage(800, 300, 1, func(q *Painter) {
		ch := &Chart{}
		plot := &Plot{ch: ch}
		plot.Gantt("g", tasks, GanttOptions{List: true})
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: 800, h: 300}
		d.draw()
		var ax0 float64
		for _, h := range d.hits {
			if h.index == 0 {
				ax0 = h.x0
			}
		}
		// the group's bracket: a Rect of height 4 starting left of task a
		for _, it := range q.ops {
			if it.op == opFill && it.r.y1-it.r.y0 == 4 && it.r.x0 < ax0-5 {
				a = it.r.x0
			}
		}
	})
	if a != 0 {
		t.Fatalf("the group's bracket starts at %v, left of its first task", a)
	}
}

// Times beyond 2262 (UnixNano overflows) are placed wrongly
func TestCr2GanttFarFuture(t *testing.T) {
	tasks := []Task{
		{Name: "a", Start: time.Date(2262, 1, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2262, 3, 1, 0, 0, 0, 0, time.UTC)},
		{Name: "b", Start: time.Date(2262, 6, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2263, 1, 1, 0, 0, 0, 0, time.UTC)},
	}
	hits := drawChart(&Chart{}, 800, 300, false, func(p *Plot) { p.Gantt("g", tasks, GanttOptions{}) })
	var ha, hb chartHit
	for _, h := range hits {
		switch h.index {
		case 0:
			ha = h
		case 1:
			hb = h
		}
	}
	if !(hb.x0 > ha.x1) || hb.x1-hb.x0 < ha.x1-ha.x0 {
		t.Fatalf("b (Jun..Dec 2262) at %v..%v, a (Jan..Mar) at %v..%v; b's text %q", hb.x0, hb.x1, ha.x0, ha.x1, hb.text)
	}
}

// Two sibling groups of one name: a click on the second shows the first
func TestCr2TreeDrillSameName(t *testing.T) {
	root := &ChartNode{Name: "r", Children: []*ChartNode{
		{Name: "x", Children: []*ChartNode{{Name: "a1", Value: 50}, {Name: "a2", Value: 40}}},
		{Name: "x", Children: []*ChartNode{{Name: "b1", Value: 5}, {Name: "b2", Value: 4}}},
	}}
	ch := &Chart{}
	f := func(p *Plot) { p.Treemap("t", root).DrillDown() }
	hits := drawChart(ch, 600, 400, false, f)
	for _, h := range hits {
		if h.node == root.Children[1] && h.act != nil {
			h.act()
		}
	}
	hits = drawChart(ch, 600, 400, false, f)
	for _, h := range hits {
		if h.node != nil && h.node.Name == "a1" {
			t.Fatalf("drilled into the second x (b1, b2), shows the first: path %v", ch.drill)
		}
	}
}

// squarify: each rectangle's area is its share of the whole
func TestCr2SquarifyAreas(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for it := 0; it < 2000; it++ {
		n := 1 + r.Intn(30)
		vals := make([]float64, n)
		tot := 0.0
		for i := range vals {
			vals[i] = math.Exp(r.Float64() * 8)
			if r.Intn(8) == 0 {
				vals[i] = 0
			}
			tot += vals[i]
		}
		// sorted, the largest first, as the callers give them
		for i := range vals {
			for j := i + 1; j < n; j++ {
				if vals[j] > vals[i] {
					vals[i], vals[j] = vals[j], vals[i]
				}
			}
		}
		box := rectF{0, 0, 100 + r.Float64()*900, 100 + r.Float64()*900}
		if tot == 0 {
			continue
		}
		A := (box.x1 - box.x0) * (box.y1 - box.y0)
		for i, q := range squarify(vals, box) {
			a := (q.x1 - q.x0) * (q.y1 - q.y0)
			if want := vals[i] / tot * A; math.Abs(a-want) > 1e-6*A+1e-6 {
				t.Fatalf("it %d: rect %d area %v, want %v (vals %v)", it, i, a, want, vals)
			}
		}
	}
}

// Chord: "each node is an arc as long as all it gives and takes", but a
// node that only takes has no arc, no name, no hit
func TestCr2ChordSink(t *testing.T) {
	hits := drawChart(&Chart{}, 500, 500, false, func(p *Plot) {
		p.Chord("c", [][]float64{{0, 10, 5}, {3, 0, 0}, {0, 0, 0}}).Nodes("A", "B", "Sink")
	})
	for _, h := range hits {
		if h.node != nil && h.node.Name == "Sink" {
			return
		}
	}
	t.Fatal("the node Sink, which takes 5, is not shown")
}

// Sankey: of a two-way pair, which flow is left out depends on the order
// of the flows, not on their values: the big one may go
func TestCr2SankeyCycleDropsBig(t *testing.T) {
	l := layoutSankey([]Flow{{"B", "A", 1}, {"A", "B", 100}, {"B", "C", 1}}, nil, 0, 0, 600, 400, 10, 8)
	for _, k := range l.links {
		if k.v == 100 {
			return
		}
	}
	t.Fatalf("the flow A›B of 100 left out for B›A of 1: %+v", l.links)
}

func TestCr2Big(t *testing.T) {
	d0 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, n := range []int{1000, 4000} {
		var tasks []Task
		for i := range n {
			tk := Task{Name: "t" + cr2itoa(i), Group: "g" + cr2itoa(i/2), Start: d0.Add(time.Duration(i%50) * 24 * time.Hour)}
			tk.End = tk.Start.Add(72 * time.Hour)
			if i > 0 {
				tk.After = []string{"t" + cr2itoa(i-1), "t" + cr2itoa(i/2)}
			}
			tasks = append(tasks, tk)
		}
		st := time.Now()
		drawChart(&Chart{}, 1200, 20000, false, func(p *Plot) { p.Gantt("g", tasks, GanttOptions{List: true}) })
		t.Logf("gantt %d: %v", n, time.Since(st))
		var flows []Flow
		for i := range n {
			flows = append(flows, Flow{"n" + cr2itoa(i/10), "m" + cr2itoa(i), 1 + float64(i%7)})
			flows = append(flows, Flow{"m" + cr2itoa(i), "z" + cr2itoa(i%5), 1})
		}
		st = time.Now()
		drawChart(&Chart{}, 1200, 800, false, func(p *Plot) { p.Sankey("s", flows) })
		t.Logf("sankey %d: %v", n, time.Since(st))
		m := make([][]float64, n/20)
		for i := range m {
			m[i] = make([]float64, n/20)
			for j := range m[i] {
				m[i][j] = float64((i * j) % 7)
			}
		}
		st = time.Now()
		drawChart(&Chart{}, 800, 800, false, func(p *Plot) { p.Chord("c", m) })
		t.Logf("chord %d: %v", n/20, time.Since(st))
		ts, vs := []time.Time{}, []float64{}
		for i := range n * 5 {
			ts = append(ts, d0.AddDate(0, 0, -i))
			vs = append(vs, float64(i%9))
		}
		st = time.Now()
		drawChart(&Chart{}, 1000, 800, false, func(p *Plot) { p.Calendar("c", ts, vs, CalendarOptions{}) })
		t.Logf("calendar %d days: %v", n*5, time.Since(st))
	}
}

func cr2itoa(i int) string {
	return string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676%26))
}

// Chart.Palette is ignored by the treemap, the sankey, the funnel, the
// chord, the gantt's groups, the marimekko
func TestCr2PaletteIgnored(t *testing.T) {
	root := &ChartNode{Children: []*ChartNode{{Name: "a", Value: 3}, {Name: "b", Value: 2}}}
	red := []color.NRGBA{{255, 0, 0, 255}, {0, 0, 255, 255}}
	kinds := map[string]func(p *Plot){
		"treemap": func(p *Plot) { p.Treemap("t", root) },
		"sankey":  func(p *Plot) { p.Sankey("s", []Flow{{"a", "b", 1}}) },
		"funnel":  func(p *Plot) { p.Funnel([]string{"a", "b"}, []float64{3, 2}) },
		"chord":   func(p *Plot) { p.Chord("c", [][]float64{{0, 1}, {1, 0}}) },
	}
	for name, f := range kinds {
		h1 := drawChart(&Chart{}, 500, 400, false, f)
		h2 := drawChart(&Chart{Palette: red}, 500, 400, false, f)
		same := len(h1) == len(h2)
		for i := range h1 {
			if same && h1[i].col != h2[i].col {
				same = false
			}
		}
		if same {
			t.Errorf("%s: the same colours with a Palette", name)
		}
	}
}

// A Rose in the chart turns the radii of PolarBars to areas
func TestCr2PolarBarsWithRose(t *testing.T) {
	ch := &Chart{X: Axis{Categories: []string{"a", "b", "c", "d"}}}
	f := func(rose bool) func(p *Plot) {
		return func(p *Plot) {
			p.Polar(PolarOptions{})
			p.PolarBars("bars", []float64{25, 50, 75, 100})
			if rose {
				p.Rose("rose", []float64{1, 1, 1, 1})
			}
		}
	}
	ratio := func(hs []chartHit) float64 {
		var r [4]float64
		for _, h := range hs {
			if h.series == "bars" {
				r[h.index] = h.r1
			}
		}
		return r[0] / r[3]
	}
	a, b := ratio(drawChart(ch, 500, 500, false, f(false))), ratio(drawChart(ch, 500, 500, false, f(true)))
	if math.Abs(a-b) > 0.02 {
		t.Fatalf("the bar of 25 is %.2f of the bar of 100 alone, %.2f with a rose", a, b)
	}
}
