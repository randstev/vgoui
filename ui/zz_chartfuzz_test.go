package ui

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// chartKinds make a series of each kind from random data
var chartKinds = []func(p *Plot, r *rand.Rand, n int, name string) *Series{
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Line(name, fuzzXs(r, n), fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Area(name, fuzzXs(r, n), fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series { return p.Bars(name, fuzzVals(r, n)) },
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Scatter(name, fuzzVals(r, n), fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Bubbles(name, fuzzVals(r, n), fuzzVals(r, n), fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Range(name, fuzzXs(r, n), fuzzVals(r, n), fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Histogram(name, fuzzVals(r, n), r.Intn(12))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Candles(name, fuzzXs(r, n), fuzzVals(r, n), fuzzVals(r, n), fuzzVals(r, n), fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		var b [][]float64
		for range n {
			b = append(b, fuzzVals(r, r.Intn(30)))
		}
		return p.Boxes(name, b)
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series { return p.Waterfall(name, fuzzVals(r, n)) },
	func(p *Plot, r *rand.Rand, n int, name string) *Series { return p.Lollipop(name, fuzzVals(r, n)) },
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Dumbbell(name, fuzzVals(r, n), fuzzVals(r, n+r.Intn(3)))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		var b [][]float64
		for range n {
			b = append(b, fuzzVals(r, r.Intn(50)))
		}
		return p.Violin(name, b)
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.OHLC(name, fuzzXs(r, n), fuzzVals(r, n), fuzzVals(r, n), fuzzVals(r, n), fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Candles(name, fuzzXs(r, n), fuzzVals(r, n), fuzzVals(r, n), fuzzVals(r, n), fuzzVals(r, n)).Hollow().LastValue(true)
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		p.Pane(r.Float64(), Axis{Title: "pane"})
		return p.Volume(name, fuzzXs(r, n), fuzzVals(r, n), fuzzVals(r, n), fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Columns(name, fuzzXs(r, n), fuzzVals(r, n)).Overlay(r.Float64())
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		p.Bids(name+"b", fuzzVals(r, n), fuzzVals(r, n))
		return p.Asks(name, fuzzVals(r, n), fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Contour(name, fuzzXs(r, n), fuzzXs(r, n), fuzzGrid(r, n), r.Intn(9))
	},
	// without axes
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Treemap(name, fuzzTree(r, min(n, 8), 4)).DrillDown()
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Sunburst(name, fuzzTree(r, min(n, 8), 4)).Levels(r.Intn(4))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Icicle(name, fuzzTree(r, min(n, 6), 5))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		names := fuzzNames(r, 6)
		var fl []Flow
		for range n {
			fl = append(fl, Flow{names[r.Intn(6)], names[r.Intn(6)], fuzzVals(r, 1)[0]})
		}
		return p.Sankey(name, fl)
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		s := p.Funnel(fuzzNames(r, n), fuzzVals(r, n))
		if r.Intn(2) == 0 {
			s.Pyramid()
		}
		return s
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series { return p.Chord(name, fuzzGrid(r, min(n, 40))) },
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		p.Polar(PolarOptions{Start: r.NormFloat64() * 90, Sweep: r.Float64() * 400, Hole: r.Float64(), Reverse: r.Intn(2) == 0, Compass: r.Intn(2) == 0})
		switch r.Intn(4) {
		case 0:
			return p.PolarBars(name, fuzzVals(r, n))
		case 1:
			return p.Rose(name, fuzzVals(r, n))
		case 2:
			return p.PolarLine(name, fuzzVals(r, n), fuzzVals(r, n)).Fill()
		}
		return p.PolarDots(name, nil, fuzzVals(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		var days []time.Time
		for i := range n {
			days = append(days, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i*(1+r.Intn(30))))
		}
		return p.Calendar(name, days, fuzzVals(r, n), CalendarOptions{FirstDay: time.Weekday(r.Intn(7)), Levels: r.Intn(8)})
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		var tasks []Task
		names := fuzzNames(r, n)
		for i := range n {
			st := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(r.NormFloat64()*1e15) * time.Nanosecond)
			tasks = append(tasks, Task{Name: names[i], Group: names[r.Intn(n)], Start: st, End: st.Add(time.Duration(r.NormFloat64()*1e15) * time.Nanosecond),
				Milestone: r.Intn(5) == 0, Progress: fuzzVals(r, 1)[0], After: []string{names[r.Intn(n)]}})
		}
		return p.Gantt(name, tasks, GanttOptions{Today: time.Now(), List: r.Intn(2) == 0, Bottom: r.Intn(2) == 0})
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		axes := fuzzNames(r, 2+r.Intn(5))
		var recs [][]float64
		for range n {
			recs = append(recs, fuzzVals(r, len(axes)))
		}
		return p.Parallel(name, axes, recs, ParallelOptions{Color: axes[0]})
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		var items []Bullet
		for i := range n {
			v := fuzzVals(r, 5)
			items = append(items, Bullet{Name: fmt.Sprint(i), Value: v[0], Target: v[1], Ranges: v[2:], Min: v[3], Max: v[4]})
		}
		return p.Bullets(name, items)
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Marimekko(fuzzNames(r, 4), fuzzGrid(r, n))
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		return p.Pie(fuzzNames(r, n), fuzzVals(r, n)).Donut(r.Float64())
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series { return p.Radar(name, fuzzVals(r, n)) },
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		var c [][]float64
		for range n {
			c = append(c, fuzzVals(r, r.Intn(9)))
		}
		return p.HeatMap(name, c)
	},
	func(p *Plot, r *rand.Rand, n int, name string) *Series {
		v := fuzzVals(r, 3)
		return p.Gauge(name, v[0], v[1], v[2])
	},
}

// fuzzVals are values of a random scale, with the odd ones mixed in
func fuzzVals(r *rand.Rand, n int) []float64 {
	scale := math.Pow(10, float64(r.Intn(13)-6))
	off := 0.0
	if r.Intn(4) == 0 {
		off = r.NormFloat64() * scale * math.Pow(10, float64(r.Intn(6)))
	}
	out := make([]float64, n)
	for i := range out {
		switch k := r.Intn(40); {
		case k == 0:
			out[i] = math.NaN()
		case k == 1:
			out[i] = math.Inf(1 - 2*r.Intn(2))
		case k == 2:
			out[i] = 0
		case k == 3:
			out[i] = -out[max(i-1, 0)]
		default:
			out[i] = off + r.NormFloat64()*scale
		}
	}
	if r.Intn(6) == 0 && n > 0 { // all the same
		for i := range out {
			out[i] = out[0]
		}
	}
	return out
}

func fuzzXs(r *rand.Rand, n int) []float64 {
	switch r.Intn(4) {
	case 0:
		return nil
	case 1: // times, by the day
		xs := make([]float64, n)
		for i := range xs {
			xs[i] = 1.7e9 + float64(i)*86400
		}
		return xs
	case 2:
		return fuzzVals(r, n)
	}
	xs := make([]float64, n)
	for i := range xs {
		xs[i] = float64(i) * 0.5
	}
	return xs
}

func fuzzGrid(r *rand.Rand, n int) [][]float64 {
	var g [][]float64
	for range n {
		g = append(g, fuzzVals(r, n+r.Intn(3)-1))
	}
	return g
}

// fuzzTree is a tree of random values n wide at most, depth deep
func fuzzTree(r *rand.Rand, n, depth int) *ChartNode {
	nd := &ChartNode{Name: fuzzNames(r, 1)[0], Value: fuzzVals(r, 1)[0]}
	if depth > 0 {
		for range r.Intn(n + 1) {
			nd.Children = append(nd.Children, fuzzTree(r, max(1, n/2), depth-1))
		}
	}
	return nd
}

func fuzzNames(r *rand.Rand, n int) []string {
	words := []string{"a", "North", "Total revenue of the year", "Ж", "x y", "", "数据", "مرحبا"}
	out := make([]string, n)
	for i := range out {
		out[i] = words[r.Intn(len(words))]
	}
	return out
}

// TestChartFuzz draws random charts of random data at random sizes: no
// panic, no hang, no "NaN" written
func TestChartFuzz(t *testing.T) {
	seeds := 400
	if testing.Short() {
		seeds = 40
	}
	if os.Getenv("CHARTFUZZ") != "" { // more: CHARTFUZZ=1 go test -run ChartFuzz
		seeds = 5000
	}
	from := int64(1)
	if v, err := strconv.Atoi(os.Getenv("SEED")); err == nil { // one, to look at
		from, seeds = int64(v), v
	}
	for seed := from; seed <= int64(seeds); seed++ {
		r := rand.New(rand.NewSource(seed))
		var ch Chart
		ch.Title = []string{"", "Title", "A long title of a chart that goes on and on"}[r.Intn(3)]
		if r.Intn(3) == 0 {
			ch.Subtitle = "subtitle"
		}
		if r.Intn(4) == 0 {
			ch.Caption = "caption"
		}
		ch.Horizontal = r.Intn(5) == 0
		ch.Legend = LegendPlace(r.Intn(5))
		ch.Stacking = StackMode(r.Intn(3))
		ch.X.Log, ch.Y.Log = r.Intn(8) == 0, r.Intn(8) == 0
		ch.X.Inverse, ch.Y.Inverse = r.Intn(8) == 0, r.Intn(8) == 0
		ch.X.Time = r.Intn(4) == 0
		if r.Intn(3) == 0 {
			ch.X.Categories = fuzzNames(r, r.Intn(15))
		}
		if r.Intn(6) == 0 {
			ch.Y.Min, ch.Y.Max = r.NormFloat64()*10, r.NormFloat64()*10
		}
		if r.Intn(5) == 0 {
			ch.Palette = []color.NRGBA{{200, 10, 10, 255}, {10, 10, 10, 255}}
		}
		ch.Tooltip = TooltipMode(r.Intn(4))
		kinds := make([]int, 1+r.Intn(3))
		for i := range kinds {
			kinds[i] = r.Intn(len(chartKinds))
		}
		n := []int{0, 1, 2, 5, 30, 300}[r.Intn(6)]
		stack := r.Intn(2) == 0
		f := func(p *Plot) {
			rr := rand.New(rand.NewSource(seed * 7)) // the same data in every run
			for i, k := range kinds {
				s := chartKinds[k](p, rr, n, fmt.Sprintf("s%d", i))
				if stack {
					s.Stack("a")
				}
				switch rr.Intn(6) {
				case 0:
					s.Values()
				case 1:
					s.Marker(MarkerShape(rr.Intn(6)), float64(rr.Intn(8)))
				case 2:
					s.Smooth().Fill().FillOpacity(rr.Float64())
				case 3:
					s.Step().Dashed()
				case 4:
					s.OnY2()
				}
			}
			if rr.Intn(3) == 0 {
				p.LineY(rr.NormFloat64(), "limit")
				p.BandX(rr.NormFloat64(), rr.NormFloat64(), "band")
				p.Note(rr.NormFloat64(), rr.NormFloat64(), "note")
			}
		}
		w, h := 40+r.Intn(900), 30+r.Intn(600)
		name := fmt.Sprintf("seed %d %v %dx%d", seed, kinds, w, h)
		tt := edgeChartSized(t, name, w, h, ch, f)
		for _, s := range chartTexts(tt, 0) {
			if strings.Contains(s, "NaN") || strings.Contains(s, "Inf") {
				if os.Getenv("CHARTDUMP") != "" {
					for i := range tt.Ctx.shown.nodes {
						if nd := &tt.Ctx.shown.nodes[i]; nd.kind == kCanvas {
							if pt, _ := nd.ext.(*Painter); pt != nil {
								for _, it := range pt.ops {
									if it.op == opText {
										t.Logf("%q at %v", it.text, it.r)
									}
								}
							}
						}
					}
				}
				t.Errorf("%s: a text %q", name, s)
			}
		}
		tt.Close()
	}
}
