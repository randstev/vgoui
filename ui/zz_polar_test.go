package ui

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// drawChart draws a chart once off the screen and returns its hits
func drawChart(ch *Chart, w, h float64, dark bool, f func(p *Plot)) []chartHit {
	var hits []chartHit
	DrawImage(w, h, 1, func(q *Painter) {
		if dark {
			q.c.theme = DarkTheme()
		}
		plot := &Plot{ch: ch}
		f(plot)
		d := &chartDraw{c: q.c, p: q, ch: ch, plot: plot, st: &chartState{hover: -1}, prog: 1, w: w, h: h}
		d.draw()
		hits = d.hits
	})
	return hits
}

func inside(t *testing.T, hits []chartHit, w, h float64) {
	t.Helper()
	for _, x := range hits {
		if x.rect && (x.x0 < 0 || x.y0 < 0 || x.x1 > w || x.y1 > h || x.x1 < x.x0 || x.y1 < x.y0) {
			t.Fatalf("a box beyond the chart: %+v", x)
		}
		if !x.rect && !x.slice && (x.x < 0 || x.y < 0 || x.x > w || x.y > h || math.IsNaN(x.x+x.y)) {
			t.Fatalf("a point beyond the chart: %+v", x)
		}
	}
}

func yearDays(y int, f func(i int) float64) ([]time.Time, []float64) {
	var ts []time.Time
	var vs []float64
	for d := time.Date(y, 1, 1, 12, 0, 0, 0, time.Local); d.Year() == y; d = d.AddDate(0, 0, 1) {
		ts = append(ts, d)
		vs = append(vs, f(len(vs)))
	}
	return ts, vs
}

func TestCalendarGeometry(t *testing.T) {
	ts, vs := yearDays(2024, func(i int) float64 { return float64(i % 5) })
	for _, first := range []time.Weekday{time.Sunday, time.Monday, time.Saturday} {
		ch := &Chart{}
		hits := drawChart(ch, 1000, 300, false, func(p *Plot) {
			p.Calendar("c", ts, vs, CalendarOptions{FirstDay: first, Levels: 4})
		})
		if len(hits) != 366 {
			t.Fatalf("%d cells for a leap year", len(hits))
		}
		inside(t, hits, 1000, 300)
		rows := map[float64]bool{}
		at := map[int]chartHit{}
		for i, h := range hits { // the index is the place in ts: by the day's number
			h.index = dayNumber(ts[h.index])
			hits[i] = h
			rows[h.y0] = true
			at[h.index] = h
		}
		if len(rows) != 7 {
			t.Fatalf("%d rows", len(rows))
		}
		ys := make([]float64, 0, 7)
		for y := range rows {
			ys = append(ys, y)
		}
		slices.Sort(ys)
		pitch := ys[1] - ys[0]
		for _, h := range hits {
			day := dayTime(h.index)
			if r := (int(day.Weekday()) - int(first) + 7) % 7; h.y0 != ys[r] {
				t.Fatalf("%v (first %v) in row %v, not %d", day, first, h.y0, r)
			}
			if w, ok := at[h.index+7]; ok && math.Abs(w.x0-h.x0-pitch) > 1e-9 {
				t.Fatalf("a week later is not a column on: %v %v", h.x0, w.x0)
			}
			if day.Weekday() != (first+6)%7 { // the next day in the same week: the same column
				if n, ok := at[h.index+1]; ok && n.x0 != h.x0 {
					t.Fatalf("%v and the next day in two columns", day)
				}
			}
			if math.Abs((h.x1-h.x0)-(h.y1-h.y0)) > 1e-9 {
				t.Fatal("cells not square")
			}
		}
		// the cells do not overlap: a gap between neighbours
		if h, n := at[dayNumber(ts[0])], at[dayNumber(ts[0])+7]; h.x1 >= n.x0 {
			t.Fatal("no gap between the columns")
		}
	}
}

func TestCalendarYears(t *testing.T) {
	var ts []time.Time
	var vs []float64
	for d := time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() < 2025; d = d.AddDate(0, 0, 1) {
		ts, vs = append(ts, d), append(vs, float64(d.YearDay()%7))
	}
	for _, size := range [][2]float64{{1000, 640}, {520, 380}, {200, 120}, {60, 40}} {
		hits := drawChart(&Chart{Title: "Ten years"}, size[0], size[1], true, func(p *Plot) {
			p.Calendar("v", ts, vs, CalendarOptions{MonthLines: true})
		})
		inside(t, hits, size[0], size[1])
		years := map[int]bool{}
		for _, h := range hits {
			years[ts[h.index].Year()] = true
		}
		if size[0] >= 520 && (len(years) < 1 || !years[2024]) {
			t.Fatalf("%v: years %v; the last must be shown", size, years)
		}
		if size[0] == 1000 && len(years) < 6 {
			t.Fatalf("only %d years at 1000x640", len(years))
		}
	}
	// a range of its own, values odd
	hits := drawChart(&Chart{}, 800, 300, false, func(p *Plot) {
		p.Calendar("v", ts[:40], append([]float64{math.NaN(), -5, 0, math.Inf(1)}, vs[4:40]...),
			CalendarOptions{From: time.Date(2015, 1, 10, 0, 0, 0, 0, time.UTC), To: time.Date(2015, 3, 1, 0, 0, 0, 0, time.UTC)})
	})
	if len(hits) != 51 {
		t.Fatalf("%d days from Jan 10 to Mar 1", len(hits))
	}
}

func TestGanttGeometry(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local).AddDate(0, 0, d) }
	tasks := []Task{
		{Name: "A", Group: "G1", Start: day(0), End: day(10), Progress: 0.5},
		{Name: "B", Group: "G1", Start: day(5), End: day(30), After: []string{"A"}},
		{Name: "C", Group: "G2", Start: day(20), End: day(25)},
		{Name: "M", Group: "G2", Start: day(40), Milestone: true, After: []string{"B", "C", "nothing"}},
		{Name: "Back", Start: day(12), End: day(8)}, // ends before it starts
	}
	for _, list := range []bool{false, true} {
		hits := drawChart(&Chart{}, 900, 400, false, func(p *Plot) {
			p.Gantt("plan", tasks, GanttOptions{List: list, Today: day(15), Bottom: list})
		})
		inside(t, hits, 900, 400)
		if len(hits) != len(tasks) {
			t.Fatalf("%d hits for %d tasks", len(hits), len(tasks))
		}
		by := map[int]chartHit{}
		for _, h := range hits {
			by[h.index] = h
		}
		perDay := (by[0].x1 - by[0].x0) / 10
		for i, tk := range tasks[:3] {
			h := by[i]
			if d := tk.End.Sub(tk.Start).Hours() / 24; math.Abs(h.x1-h.x0-d*perDay) > 0.5 {
				t.Fatalf("%s: %v wide for %v days (%v a day)", tk.Name, h.x1-h.x0, d, perDay)
			}
			if s := tk.Start.Sub(tasks[0].Start).Hours() / 24; math.Abs(h.x0-by[0].x0-s*perDay) > 0.5 {
				t.Fatalf("%s starts at %v", tk.Name, h.x0)
			}
		}
		m := by[3]
		if x := (m.x0 + m.x1) / 2; math.Abs(x-by[0].x0-40*perDay) > 0.5 {
			t.Fatalf("the milestone at %v", x)
		}
		if b := by[4]; math.Abs(b.x1-b.x0-4*perDay) > 0.5 {
			t.Fatal("a task backwards is not turned round")
		}
		// the rows go down in order, the groups together
		if !(by[0].y0 < by[1].y0 && by[1].y0 < by[2].y0 && by[2].y0 < by[3].y0 && by[4].y0 < by[0].y0) {
			t.Fatalf("rows out of order: %v %v %v %v %v", by[0].y0, by[1].y0, by[2].y0, by[3].y0, by[4].y0)
		}
	}
	// decades, a century
	var long []Task
	for y := 1900; y < 2020; y += 7 {
		long = append(long, Task{Name: "Era", Start: time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC), End: time.Date(y+15, 1, 1, 0, 0, 0, 0, time.UTC)})
	}
	for _, size := range [][2]float64{{1000, 640}, {300, 150}, {50, 40}} {
		inside(t, drawChart(&Chart{}, size[0], size[1], true, func(p *Plot) { p.Gantt("long", long, GanttOptions{}) }), size[0], size[1])
	}
}

func TestPolarGeometry(t *testing.T) {
	ch := &Chart{X: Axis{Categories: []string{"N", "E", "S", "W"}}}
	hits := drawChart(ch, 600, 600, false, func(p *Plot) { p.Rose("r", []float64{1, 4, 9, 16}) })
	if len(hits) != 4 {
		t.Fatalf("%d wedges", len(hits))
	}
	// the first wedge about the top, the second about the right
	for k, want := range []float64{-math.Pi / 2, 0} {
		h := hits[k]
		if mid := (h.a0 + h.a1) / 2; math.Abs(math.Remainder(mid-want, 2*math.Pi)) > 1e-6 {
			t.Fatalf("wedge %d about %v, not %v", k, mid, want)
		}
	}
	// a rose: the area as the value, the radius as its root
	if r := hits[3].r1 / hits[1].r1; math.Abs(r-2) > 0.02 {
		t.Fatalf("radii %v and %v: not as the roots", hits[3].r1, hits[1].r1)
	}
	// bars: the radius as the value; a hole; reversed, a half circle
	hits = drawChart(ch, 600, 400, true, func(p *Plot) {
		p.Polar(PolarOptions{Hole: 0.5, Sweep: 180, Start: 270, Reverse: true})
		p.PolarBars("b", []float64{1, 2, 0, 4})
	})
	for _, h := range hits {
		if h.r0 < 10 || h.a1 < h.a0 {
			t.Fatalf("a wedge in the hole or backwards: %+v", h)
		}
	}
	// lines by degrees, dots
	hits = drawChart(&Chart{}, 400, 400, false, func(p *Plot) {
		p.Polar(PolarOptions{Compass: true})
		p.PolarLine("l", []float64{0, 90, 180, 270}, []float64{1, 1, 1, 1})
		p.PolarDots("d", []float64{45}, []float64{0.5})
	})
	inside(t, hits, 400, 400)
	if math.Abs(hits[0].x-hits[2].x) > 1e-6 || math.Abs(hits[0].y-hits[2].y) < 50 || math.Abs(hits[1].y-hits[3].y) > 1e-6 {
		t.Fatalf("the points of N, E, S, W out of place: %+v", hits[:4])
	}
	if hits[0].head != "N" || hits[1].head != "E" {
		t.Fatalf("heads %q %q", hits[0].head, hits[1].head)
	}
}

func TestParallelAndBullets(t *testing.T) {
	rows := [][]float64{{1, 10, 100}, {2, 20, math.NaN()}, {3, 5, 300}}
	hits := drawChart(&Chart{}, 600, 300, false, func(p *Plot) {
		p.Parallel("a", []string{"x", "y", "z"}, rows, ParallelOptions{Color: "y", Names: []string{"one", "two", "three"}})
	})
	inside(t, hits, 600, 300)
	seen := map[int]bool{}
	for _, h := range hits {
		seen[h.index] = true
		if len(h.more) != 3 {
			t.Fatal("the tooltip has not all the values")
		}
	}
	if len(seen) != 3 {
		t.Fatalf("records %v", seen)
	}
	hits = drawChart(&Chart{}, 600, 300, false, func(p *Plot) {
		p.Bullets("k", []Bullet{{Name: "a", Value: 5, Target: 7, Ranges: []float64{3, 6, 9}}, {Name: "b", Value: -2}})
	})
	if len(hits) != 2 || hits[0].y1 > hits[1].y0 {
		t.Fatalf("bullets %+v", hits)
	}
}

// TestOddData: nothing, one, NaN, negatives, zeros, infinities: no panic,
// at the sizes of the gallery and tiny ones
func TestOddData(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	t0 := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	plots := map[string]func(p *Plot){
		"empty polar": func(p *Plot) { p.PolarBars("", nil) },
		"empty rose":  func(p *Plot) { p.Rose("a", []float64{}).Stack("s") },
		"empty line":  func(p *Plot) { p.PolarLine("", nil, nil) },
		"odd polar": func(p *Plot) {
			p.Rose("a", []float64{nan, -1, 0, inf, 3}).Stack("s")
			p.PolarBars("b", []float64{-5, nan})
		},
		"odd line":       func(p *Plot) { p.PolarLine("l", []float64{nan, 0, inf, 90}, []float64{1, nan, 2, -3}).Fill() },
		"one polar":      func(p *Plot) { p.Polar(PolarOptions{Sweep: -5, Hole: 3}); p.PolarBars("one", []float64{1}) },
		"empty calendar": func(p *Plot) { p.Calendar("c", nil, nil, CalendarOptions{}) },
		"one day":        func(p *Plot) { p.Calendar("c", []time.Time{t0}, []float64{1}, CalendarOptions{Levels: 1}) },
		"odd calendar": func(p *Plot) {
			p.Calendar("c", []time.Time{t0, {}, t0.AddDate(0, 0, 1), t0.AddDate(0, 0, 2)}, []float64{nan, 1, -inf, 0},
				CalendarOptions{Max: -1, From: t0, To: t0.AddDate(0, 0, -5)})
		},
		"empty gantt": func(p *Plot) { p.Gantt("g", nil, GanttOptions{}) },
		"one task": func(p *Plot) {
			p.Gantt("g", []Task{{Name: "x", Start: t0, End: t0}}, GanttOptions{List: true, Today: t0})
		},
		"odd gantt": func(p *Plot) {
			p.Gantt("g", []Task{{Name: "", Group: "g"}, {Name: "x", Start: t0, End: t0.Add(time.Hour), Progress: nan, After: []string{"x", ""}},
				{Name: "y", Group: "g", Start: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), End: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), Progress: 7}}, GanttOptions{RowHeight: -3})
		},
		"empty parallel": func(p *Plot) { p.Parallel("", nil, nil, ParallelOptions{}) },
		"one record":     func(p *Plot) { p.Parallel("", []string{"a", "b"}, [][]float64{{1}}, ParallelOptions{Color: "b"}) },
		"odd parallel": func(p *Plot) {
			p.Parallel("p", []string{"a", "b", "c"}, [][]float64{{nan, inf, -1}, {}, {0, 0, 0, 9}}, ParallelOptions{Color: "a"})
		},
		"empty bullets": func(p *Plot) { p.Bullets("b", nil) },
		"empty mekko":   func(p *Plot) { p.Marimekko(nil, nil) },
		"odd mekko":     func(p *Plot) { p.Marimekko([]string{"a"}, [][]float64{{nan, -1}, {}, {inf, 0, 3}, {1}}) },
		"empty contour": func(p *Plot) { p.Contour("c", nil, nil, nil, 0) },
		"one contour":   func(p *Plot) { p.Contour("c", nil, nil, [][]float64{{1}}, 3) },
		"odd contour": func(p *Plot) {
			p.Contour("c", []float64{0, 1, 2}, []float64{5, 1}, [][]float64{{nan, 1, inf}, {-1, 2}, {3, 3, 3}}, -4)
		},
		"odd bullets": func(p *Plot) {
			p.Bullets("b", []Bullet{{Value: nan, Target: inf}, {Value: -3, Ranges: []float64{5, 2, nan}}, {Value: 1, Min: 4, Max: 2}})
		},
	}
	for name, f := range plots {
		for _, size := range [][2]float64{{1000, 640}, {520, 380}, {90, 60}, {30, 20}} {
			for _, dark := range []bool{false, true} {
				func() {
					defer func() {
						if r := recover(); r != nil {
							t.Fatalf("%s at %v: %v", name, size, r)
						}
					}()
					hits := drawChart(&Chart{Title: name, X: Axis{Categories: []string{"a", "b"}}}, size[0], size[1], dark, f)
					inside(t, hits, size[0], size[1])
				}()
			}
		}
	}
}

// TestPolarHover moves the pointer over the kinds in a window: the result
// tells what is under it
func TestPolarHover(t *testing.T) {
	ts, vs := yearDays(2025, func(i int) float64 { return float64(i % 3) })
	ch := [3]Chart{{X: Axis{Categories: []string{"N", "E", "S", "W"}}}, {}, {}}
	var res [3]ChartResult
	tt := NewTester(Options{Width: 600, Height: 600}, func(u *Ctx) {
		u.Weight(1).Row(func() {
			res[0] = u.Weight(1).Chart("rose", &ch[0], func(p *Plot) { p.Rose("r", []float64{4, 4, 4, 4}) })
			res[1] = u.Weight(1).Chart("cal", &ch[1], func(p *Plot) { p.Calendar("c", ts, vs, CalendarOptions{}) })
		})
		res[2] = u.Weight(1).Chart("gantt", &ch[2], func(p *Plot) {
			p.Gantt("g", []Task{{Name: "all", Start: ts[0], End: ts[364]}}, GanttOptions{})
		})
	})
	defer tt.Close()
	tt.Render()
	r, _ := tt.Find("rose")
	tt.Move(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-r.Dy()/6) // the top wedge
	tt.Render()
	tt.Move(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-r.Dy()/6+1)
	if !res[0].Hovered || res[0].Index != 0 {
		t.Fatalf("rose: %+v", res[0])
	}
	g, _ := tt.Find("gantt")
	tt.Move(g.Min.X+g.Dx()/2, g.Min.Y+52) // the one row, under the axis
	tt.Move(g.Min.X+g.Dx()/2+1, g.Min.Y+52)
	if !res[2].Hovered || res[2].Index != 0 {
		t.Fatalf("gantt: %+v", res[2])
	}
}

func TestMarimekkoGeometry(t *testing.T) {
	hits := drawChart(&Chart{X: Axis{Categories: []string{"a", "b"}}}, 800, 400, false, func(p *Plot) {
		p.Marimekko([]string{"x", "y"}, [][]float64{{30, 10}, {60, 60}})
	})
	if len(hits) != 4 {
		t.Fatalf("%d parts", len(hits))
	}
	wa, wb := hits[0].x1-hits[0].x0, hits[2].x1-hits[2].x0
	if math.Abs(wb/wa-3) > 1e-6 || hits[0].x1 != hits[2].x0 {
		t.Fatalf("widths %v and %v, not as 40 and 120", wa, wb)
	}
	ha, hb := hits[0].y1-hits[0].y0, hits[1].y1-hits[1].y0
	if math.Abs(ha/hb-3) > 1e-6 || math.Abs(hits[2].y1-hits[2].y0-(hits[3].y1-hits[3].y0)) > 1e-6 {
		t.Fatal("the shares of a column are not its heights")
	}
}

func TestContourValues(t *testing.T) {
	z := [][]float64{{0, 1, 2}, {1, 2, 3}, {2, 3, 4}}
	hits := drawChart(&Chart{}, 600, 400, false, func(p *Plot) { p.Contour("c", nil, nil, z, 4) })
	if len(hits) != 9 {
		t.Fatalf("%d nodes", len(hits))
	}
	for _, h := range hits {
		if h.text != valueText(nil, z[h.index/3][h.index%3]) {
			t.Fatalf("node %d says %s", h.index, h.text)
		}
	}
	cd := &contourData{xs: seq(3), ys: seq(3), z: z}
	if v := cd.at(0.5, 0.5); v != 1 {
		t.Fatalf("between the nodes %v", v)
	}
}

// chartWin is a window of one chart of w×h, drawn once
func chartWin(w, h int, dark bool, ch *Chart, f func(p *Plot)) *Tester {
	tt := NewTester(Options{Width: w, Height: h}, func(u *Ctx) {
		if dark {
			u.SetTheme(DarkTheme())
		}
		u.Weight(1).Chart("c", ch, f)
	})
	tt.Render()
	return tt
}

func tenYears() ([]time.Time, []float64) {
	var ts []time.Time
	var vs []float64
	for d := time.Date(2016, 1, 1, 12, 0, 0, 0, time.UTC); d.Year() <= 2025; d = d.AddDate(0, 0, 1) {
		ts, vs = append(ts, d), append(vs, float64(d.YearDay()%9))
	}
	return ts, vs
}

// TestCalendarUsesWidth: ten years in a wide low panel are all shown, the
// years in columns side by side; those without room are said to be
func TestCalendarUsesWidth(t *testing.T) {
	ts, vs := tenYears()
	hits := drawChart(&Chart{Title: "Ten years"}, 400, 300, false, func(p *Plot) {
		p.Calendar("v", ts, vs, CalendarOptions{FirstDay: time.Monday, NoLegend: true})
	})
	inside(t, hits, 400, 300)
	years := map[int]bool{}
	x0, x1 := math.Inf(1), math.Inf(-1)
	for _, h := range hits {
		years[ts[h.index].Year()] = true
		x0, x1 = math.Min(x0, h.x0), math.Max(x1, h.x1)
	}
	if len(years) != 10 {
		t.Fatalf("%d years of ten in 400x300", len(years))
	}
	if x1-x0 < 400*0.6 {
		t.Fatalf("the cells take %v of 400 across", x1-x0)
	}
	// too small for all: the newest shown, the others named as not shown
	tt := chartWin(300, 170, false, &Chart{Title: "Ten"}, func(p *Plot) {
		p.Calendar("v", ts, vs, CalendarOptions{NoLegend: true})
	})
	defer tt.Close()
	got := strings.Join(chartTexts(tt, 0), "|")
	if !strings.Contains(got, "2025") || !strings.Contains(got, "2016") || !strings.Contains(got, texts.NotShown) {
		t.Fatalf("texts %q", got)
	}
}

// TestCalendarCentred: a year as wide as the chart is in the middle down,
// not at the top with the room below
func TestCalendarCentred(t *testing.T) {
	ts, vs := yearDays(2025, func(i int) float64 { return float64(i % 5) })
	hits := drawChart(&Chart{}, 1000, 320, false, func(p *Plot) { p.Calendar("c", ts, vs, CalendarOptions{}) })
	y0, y1 := math.Inf(1), math.Inf(-1)
	for _, h := range hits {
		y0, y1 = math.Min(y0, h.y0), math.Max(y1, h.y1)
	}
	if above, below := y0, 320-y1; math.Abs(above-below) > 60 {
		t.Fatalf("%v above the cells, %v below", above, below)
	}
}

func planTasks() []Task {
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.Local) }
	return []Task{
		{Name: "Interviews", Group: "Research", Start: day(1, 5), End: day(1, 23), Progress: 1},
		{Name: "Survey", Group: "Research", Start: day(1, 19), End: day(2, 6), Progress: 1},
		{Name: "Findings", Group: "Research", Start: day(2, 9), Milestone: true, After: []string{"Interviews", "Survey"}},
		{Name: "Wireframes", Group: "Design", Start: day(2, 9), End: day(3, 6), Progress: 0.8, After: []string{"Findings"}},
		{Name: "Visual design", Group: "Design", Start: day(3, 2), End: day(4, 3), Progress: 0.4, After: []string{"Wireframes"}},
		{Name: "API", Group: "Build", Start: day(2, 23), End: day(4, 24), Progress: 0.35},
		{Name: "Front end", Group: "Build", Start: day(3, 23), End: day(5, 22), Progress: 0.1, After: []string{"Visual design"}},
		{Name: "Beta", Group: "Build", Start: day(5, 25), Milestone: true, After: []string{"API", "Front end"}},
		{Name: "Tests with users", Group: "Launch", Start: day(5, 25), End: day(6, 12), After: []string{"Beta"}},
		{Name: "Launch", Group: "Launch", Start: day(6, 15), Milestone: true, After: []string{"Tests with users"}},
	}
}

// TestGanttNamesWhenLow: a timeline too low for a row a task packs them
// and keeps every name; the label of today leaves the axis' labels alone
func TestGanttNamesWhenLow(t *testing.T) {
	tasks := planTasks()
	for _, list := range []bool{true, false} {
		tt := chartWin(520, 170, false, &Chart{Title: "Plan"}, func(p *Plot) {
			p.Gantt("plan", tasks, GanttOptions{List: list, Today: time.Date(2026, 3, 18, 0, 0, 0, 0, time.Local)})
		})
		got := strings.Join(chartTexts(tt, 0), "|")
		tt.Close()
		for _, tk := range tasks {
			if !strings.Contains(got, tk.Name) && !strings.Contains(got, string([]rune(tk.Name)[:3])) {
				t.Errorf("list %v: no name of %q in %q", list, tk.Name, got)
			}
		}
		if !strings.Contains(got, texts.Today) {
			t.Errorf("no label of today: %q", got)
		}
	}
}

// TestPolarValuesFit: the values of a half circle's bars are written in
// all the bars long enough for them
func TestPolarValuesFit(t *testing.T) {
	months := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	rain := []float64{78, 60, 55, 48, 52, 61, 70, 82, 66, 90, 95, 88}
	tt := chartWin(490, 310, false, &Chart{X: Axis{Categories: months}}, func(p *Plot) {
		p.Polar(PolarOptions{Start: 270, Sweep: 180, Hole: 0.35})
		p.PolarBars("Rain", rain).Values()
	})
	defer tt.Close()
	got := chartTexts(tt, 0)
	n := 0
	for _, v := range rain {
		if slices.Contains(got, strconv.Itoa(int(v))) {
			n++
		}
	}
	if n < 11 {
		t.Fatalf("%d values of 12 written: %q", n, got)
	}
}

// TestWholeSteps: an axis of whole numbers (years) has whole steps, a
// bullet's scale writes its zero as 0 whatever its format
func TestWholeSteps(t *testing.T) {
	var rows [][]float64
	for i := range 40 {
		rows = append(rows, []float64{float64(i%13) * 1.7, float64(70 + i%13)})
	}
	tt := chartWin(600, 400, false, &Chart{}, func(p *Plot) { p.Parallel("", []string{"mpg", "Year"}, rows, ParallelOptions{}) })
	got := chartTexts(tt, 0)
	tt.Close()
	for _, s := range got {
		if strings.HasSuffix(s, ".5") && strings.HasPrefix(s, "7") {
			t.Fatalf("a half year on the axis: %q", got)
		}
	}
	if !slices.Contains(got, "72") && !slices.Contains(got, "75") && !slices.Contains(got, "74") {
		t.Fatalf("no whole year: %q", got)
	}
	money := func(v float64) string { return "$" + strconv.FormatFloat(v, 'f', 0, 64) + "K" }
	tt = chartWin(800, 300, false, &Chart{}, func(p *Plot) {
		p.Bullets("k", []Bullet{{Name: "Revenue", Value: 270, Target: 250, Ranges: []float64{150, 225, 300}, Format: money}})
	})
	got = chartTexts(tt, 0)
	tt.Close()
	if slices.Contains(got, "$0K") || !slices.Contains(got, "0") || !slices.Contains(got, "$100K") {
		t.Fatalf("the scale of a bullet: %q", got)
	}
}

// TestTimeChartsScale2: the calendar, the timeline and the polar charts on
// a screen of scale 2; with SHOTS=dir the pictures are saved there
func TestTimeChartsScale2(t *testing.T) {
	platform.SetHeadlessScreen(1920, 1080, 2)
	defer platform.SetHeadlessScreen(1920, 1080, 1)
	ts, vs := tenYears()
	months := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	charts := []struct {
		name string
		f    func(p *Plot)
		ch   Chart
	}{
		{"calendar", func(p *Plot) { p.Calendar("v", ts, vs, CalendarOptions{FirstDay: time.Monday}) }, Chart{Title: "Ten years"}},
		{"gantt", func(p *Plot) {
			p.Gantt("plan", planTasks(), GanttOptions{List: true, Today: time.Date(2026, 3, 18, 0, 0, 0, 0, time.Local)})
		}, Chart{Title: "Plan"}},
		{"polar", func(p *Plot) {
			p.Polar(PolarOptions{Start: 270, Sweep: 180, Hole: 0.35})
			p.PolarBars("Rain", []float64{78, 60, 55, 48, 52, 61, 70, 82, 66, 90, 95, 88}).Values()
		}, Chart{X: Axis{Categories: months}}},
	}
	dir := os.Getenv("SHOTS")
	for _, c := range charts {
		for _, size := range [][2]int{{1000, 640}, {520, 380}} {
			tt := chartWin(size[0], size[1], true, &c.ch, c.f)
			if tt.Ctx.win.Scale() != 2 {
				t.Fatalf("scale %v", tt.Ctx.win.Scale())
			}
			if len(chartTexts(tt, 0)) == 0 {
				t.Errorf("%s %v: nothing written", c.name, size)
			}
			if dir != "" {
				tt.SavePNG(filepath.Join(dir, c.name+"-x2-"+strconv.Itoa(size[0])+".png"))
			}
			tt.Close()
		}
	}
}
