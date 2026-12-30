package charts

import (
	"math"
	"math/rand"
	"time"

	"github.com/randstev/vgoui/ui"
)

// The kinds the chart had from the start: lines, areas, bars, dots, parts

// quad lays out up to four charts two by two, each with the space it gets
func quad(u *ui.Ctx, fs ...func()) {
	row := func(a, b func()) {
		u.Weight(1).Row(func() {
			u.Weight(1).Col(a)
			if b != nil {
				u.Weight(1).Col(b)
			}
		})
	}
	for i := 0; i < len(fs); i += 2 {
		var b func()
		if i+1 < len(fs) {
			b = fs[i+1]
		}
		row(fs[i], b)
	}
}

// walk is a random walk from 100, the same every time for a seed
func walk(seed int64, n int, step float64) []float64 {
	r := rand.New(rand.NewSource(seed))
	out := make([]float64, n)
	v := 100.0
	for i := range out {
		v += r.NormFloat64() * step
		out[i] = v
	}
	return out
}

func days(n int) []float64 {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	ts := make([]time.Time, n)
	for i := range ts {
		ts[i] = start.AddDate(0, 0, i)
	}
	return ui.Times(ts)
}

var quarters = []string{"Q1", "Q2", "Q3", "Q4"}

func init() {
	register("Basic", "Lines and areas", func() func(u *ui.Ctx) {
		xs := days(120)
		a, b, c := walk(1, 120, 2), walk(2, 120, 2), walk(3, 120, 1.5)
		lo, hi := make([]float64, 120), make([]float64, 120)
		for i := range lo {
			lo[i], hi[i] = c[i]-6-float64(i)/20, c[i]+6+float64(i)/20
		}
		lines := ui.Chart{Title: "Lines", Subtitle: "smooth, dashed, steps, markers", X: ui.Axis{Time: true}}
		areas := ui.Chart{Title: "Stacked areas", X: ui.Axis{Time: true}}
		band := ui.Chart{Title: "A forecast's range", X: ui.Axis{Time: true}}
		few := ui.Chart{Title: "Few points", Legend: ui.LegendRight}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("lines", &lines, func(p *ui.Plot) {
					p.Line("Smooth", xs, a).Smooth()
					p.Line("Dashed", xs, b).Dashed()
					p.Line("Steps", xs[:30], c[:30]).Step()
					p.LineY(100, "Start")
				})
			}, func() {
				u.Chart("areas", &areas, func(p *ui.Plot) {
					for i, s := range [][]float64{a, b, c} {
						v := make([]float64, len(s))
						for k := range s {
							v[k] = math.Abs(s[k]-90) + 5
						}
						p.Area([]string{"North", "South", "East"}[i], xs, v).Stack("all")
					}
				})
			}, func() {
				u.Chart("band", &band, func(p *ui.Plot) {
					p.Range("Range", xs, lo, hi)
					p.Line("Expected", xs, c)
					p.BandX(xs[60], xs[90], "Holidays")
				})
			}, func() {
				u.Chart("few", &few, func(p *ui.Plot) {
					p.Line("One", []float64{1, 2, 3}, []float64{3, 1, 2}).Markers().Values()
					p.Line("Two", []float64{1, 2, 3}, []float64{2, 2.5, math.NaN()}).Markers()
					p.Note(2, 1, "the lowest")
				})
			})
		}
	})
	register("Basic", "Bars", func() func(u *ui.Ctx) {
		grouped := ui.Chart{Title: "Side by side", X: ui.Axis{Categories: quarters}}
		stacked := ui.Chart{Title: "Stacked, negative too", X: ui.Axis{Categories: quarters}}
		across := ui.Chart{Title: "Across", Horizontal: true, X: ui.Axis{Categories: []string{"Germany", "France", "Italy", "Spain", "Netherlands", "Belgium", "Austria"}}}
		hist := ui.Chart{Title: "Histogram", Subtitle: "2000 values of a normal law"}
		r := rand.New(rand.NewSource(7))
		vals := make([]float64, 2000)
		for i := range vals {
			vals[i] = r.NormFloat64()*15 + 50
		}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("grouped", &grouped, func(p *ui.Plot) {
					p.Bars("2023", []float64{12, 19, 7, 15}).Values()
					p.Bars("2024", []float64{15, 21, 9, 18}).Values()
					p.Bars("2025", []float64{17, 18, 12, 22}).Values()
				})
			}, func() {
				u.Chart("stacked", &stacked, func(p *ui.Plot) {
					p.Bars("Income", []float64{30, 35, 28, 40}).Stack("a")
					p.Bars("Other", []float64{10, 8, 12, 9}).Stack("a")
					p.Bars("Costs", []float64{-25, -30, -32, -28}).Stack("a")
				})
			}, func() {
				u.Chart("across", &across, func(p *ui.Plot) {
					p.Bars("Population, M", []float64{84, 68, 59, 48, 18, 11.8, 9.1}).Values()
				})
			}, func() {
				u.Chart("hist", &hist, func(p *ui.Plot) { p.Histogram("Values", vals, 0) })
			})
		}
	})
	register("Basic", "Dots", func() func(u *ui.Ctx) {
		r := rand.New(rand.NewSource(3))
		n := 300
		xs, ys := make([]float64, n), make([]float64, n)
		for i := range xs {
			xs[i] = r.Float64() * 100
			ys[i] = xs[i]*0.6 + r.NormFloat64()*10
		}
		bx, by, bs := []float64{10, 25, 40, 70, 85}, []float64{30, 70, 45, 60, 20}, []float64{5, 40, 12, 80, 25}
		scatter := ui.Chart{Title: "Scatter", X: ui.Axis{Title: "Height"}, Y: ui.Axis{Title: "Weight"}}
		bubbles := ui.Chart{Title: "Bubbles"}
		logs := ui.Chart{Title: "Log scales", X: ui.Axis{Log: true}, Y: ui.Axis{Log: true}}
		errs := ui.Chart{Title: "Error bars", X: ui.Axis{Categories: []string{"A", "B", "C", "D", "E"}}}
		lx, ly := make([]float64, 50), make([]float64, 50)
		for i := range lx {
			lx[i] = math.Pow(10, float64(i)/10)
			ly[i] = lx[i] * lx[i] * (1 + r.Float64())
		}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("scatter", &scatter, func(p *ui.Plot) { p.Scatter("People", xs, ys) })
			}, func() {
				u.Chart("bubbles", &bubbles, func(p *ui.Plot) { p.Bubbles("Cities", bx, by, bs) })
			}, func() {
				u.Chart("logs", &logs, func(p *ui.Plot) { p.Scatter("Power", lx, ly) })
			}, func() {
				u.Chart("errs", &errs, func(p *ui.Plot) {
					p.Line("Mean", nil, []float64{5, 7, 6, 9, 8}).Markers().Errors([]float64{4, 5.5, 5, 7, 7.2}, []float64{6, 8.5, 7, 11, 8.8})
				})
			})
		}
	})
	register("Parts of a whole", "Pie, donut, radar, gauge", func() func(u *ui.Ctx) {
		pie := ui.Chart{Title: "Pie"}
		donut := ui.Chart{Title: "Donut", Legend: ui.LegendRight}
		radar := ui.Chart{Title: "Radar", X: ui.Axis{Categories: []string{"Speed", "Power", "Range", "Comfort", "Price", "Safety"}}}
		gauge := ui.Chart{Title: "Gauge"}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("pie", &pie, func(p *ui.Plot) {
					p.Pie([]string{"Tea", "Coffee", "Juice", "Water", "Milk", "Other"}, []float64{30, 25, 15, 12, 10, 2})
				})
			}, func() {
				u.Chart("donut", &donut, func(p *ui.Plot) {
					p.Pie([]string{"Chrome", "Safari", "Edge", "Firefox"}, []float64{65, 19, 5, 3}).Donut(0.6)
				})
			}, func() {
				u.Chart("radar", &radar, func(p *ui.Plot) {
					p.Radar("Car A", []float64{8, 6, 7, 5, 4, 9})
					p.Radar("Car B", []float64{6, 8, 5, 8, 7, 6})
				})
			}, func() {
				u.Chart("gauge", &gauge, func(p *ui.Plot) { p.Gauge("Load", 72, 0, 100) })
			})
		}
	})
	register("Statistics", "Boxes, heat map, waterfall", func() func(u *ui.Ctx) {
		r := rand.New(rand.NewSource(5))
		var data [][]float64
		for k := 0; k < 5; k++ {
			v := make([]float64, 60)
			for i := range v {
				v[i] = r.NormFloat64()*float64(5+k) + float64(40+k*6)
			}
			v = append(v, 95-float64(k)*3) // an outlier
			data = append(data, v)
		}
		cells := make([][]float64, 5)
		for i := range cells {
			cells[i] = make([]float64, 7)
			for j := range cells[i] {
				cells[i][j] = math.Round(50 + 30*math.Sin(float64(i+j)) + r.Float64()*10)
			}
		}
		boxes := ui.Chart{Title: "Box plots", X: ui.Axis{Categories: []string{"Mon", "Tue", "Wed", "Thu", "Fri"}}}
		heat := ui.Chart{Title: "Heat map", X: ui.Axis{Categories: []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"}}, Y: ui.Axis{Categories: []string{"8h", "10h", "12h", "14h", "16h"}}}
		fall := ui.Chart{Title: "Waterfall", X: ui.Axis{Categories: []string{"Start", "Sales", "Services", "Costs", "Taxes", "Total"}}}
		candles := ui.Chart{Title: "Candles", X: ui.Axis{Time: true}}
		cx := days(60)
		cl := walk(9, 60, 2)
		op, hi, lo := make([]float64, 60), make([]float64, 60), make([]float64, 60)
		for i := range cl {
			op[i] = cl[i] + r.NormFloat64()*1.5
			hi[i] = math.Max(op[i], cl[i]) + r.Float64()*2
			lo[i] = math.Min(op[i], cl[i]) - r.Float64()*2
		}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("boxes", &boxes, func(p *ui.Plot) { p.Boxes("Times", data) })
			}, func() {
				u.Chart("heat", &heat, func(p *ui.Plot) { p.HeatMap("Visits", cells) })
			}, func() {
				u.Chart("fall", &fall, func(p *ui.Plot) { p.Waterfall("Cash", []float64{100, 40, 25, -60, -20}).Values() })
			}, func() {
				u.Chart("candles", &candles, func(p *ui.Plot) { p.Candles("Price", cx, op, hi, lo, cl) })
			})
		}
	})
}
