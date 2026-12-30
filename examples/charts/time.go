package charts

import (
	"image/color"
	"math"
	"math/rand"
	"strconv"
	"time"

	"github.com/randstev/vgoui/ui"
)

// Charts of time: calendars of days, timelines of tasks

// activity is a count a day over the years from start: more on weekdays,
// a holiday in August, some days of nothing
func activity(seed int64, start time.Time, n int) ([]time.Time, []float64) {
	r := rand.New(rand.NewSource(seed))
	var ts []time.Time
	var vs []float64
	for i := range n {
		t := start.AddDate(0, 0, i)
		v := 0.0
		if wd := t.Weekday(); wd != time.Saturday && wd != time.Sunday || r.Float64() < 0.25 {
			v = math.Floor(r.ExpFloat64() * (4 + 3*math.Sin(float64(i)/40)))
		}
		if t.Month() == time.August && t.Day() < 20 {
			v = 0
		}
		ts, vs = append(ts, t), append(vs, v)
	}
	return ts, vs
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.Local) }

func init() {
	register("Time", "Calendar heat maps", func() func(u *ui.Ctx) {
		ts, vs := activity(1, date(2024, 1, 1), 731)
		var temps []float64
		tday, _ := activity(2, date(2025, 1, 1), 365)
		for i := range tday {
			temps = append(temps, 9-11*math.Cos(2*math.Pi*float64(i-15)/365)+3*math.Sin(float64(i)/3))
		}
		long, lv := activity(3, date(2016, 1, 1), 3653)
		git := ui.Chart{Title: "Contributions", Subtitle: "2024 and 2025, a week a column"}
		temp := ui.Chart{Title: "Mean temperature, °C", Subtitle: "Monday first, a smooth scale, the months parted",
			Y: ui.Axis{Format: func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) + " °C" }}}
		ten := ui.Chart{Title: "Ten years"}
		green := []color.NRGBA{{0x9B, 0xE9, 0xA8, 255}, {0x40, 0xC4, 0x63, 255}, {0x30, 0xA1, 0x4E, 255}, {0x21, 0x6E, 0x39, 255}}
		greenDark := []color.NRGBA{{0x0E, 0x44, 0x29, 255}, {0x00, 0x6D, 0x32, 255}, {0x26, 0xA6, 0x41, 255}, {0x39, 0xD3, 0x53, 255}}
		cold := []color.NRGBA{{0x31, 0x6B, 0xC4, 255}, {0x8F, 0xC1, 0xE3, 255}, {0xF3, 0xE6, 0x9B, 255}, {0xF0, 0x91, 0x4A, 255}, {0xC8, 0x3A, 0x2C, 255}}
		return func(u *ui.Ctx) {
			u.Weight(1).Row(func() {
				u.Weight(3).Col(func() {
					u.Weight(1).Chart("git", &git, func(p *ui.Plot) {
						cols := green
						if u.Theme().Dark { // the strong colour the brightest
							cols = greenDark
						}
						p.Calendar("Commits", ts, vs, ui.CalendarOptions{Levels: 4, Colors: cols})
					})
				})
				u.Weight(2).Col(func() {
					u.Weight(1).Chart("ten", &ten, func(p *ui.Plot) {
						p.Calendar("Visits", long, lv, ui.CalendarOptions{FirstDay: time.Monday, NoLegend: true})
					})
				})
			})
			u.Weight(1).Chart("temp", &temp, func(p *ui.Plot) {
				p.Calendar("Temperature", tday, temps, ui.CalendarOptions{FirstDay: time.Monday, Colors: cold, MonthLines: true,
					From: date(2025, 1, 1), To: date(2025, 12, 31)})
			})
		}
	})
	register("Time", "Timelines", func() func(u *ui.Ctx) {
		plan := []ui.Task{
			{Name: "Interviews", Group: "Research", Start: date(2026, 1, 5), End: date(2026, 1, 23), Progress: 1},
			{Name: "Survey", Group: "Research", Start: date(2026, 1, 19), End: date(2026, 2, 6), Progress: 1},
			{Name: "Findings", Group: "Research", Start: date(2026, 2, 9), Milestone: true, After: []string{"Interviews", "Survey"}},
			{Name: "Wireframes", Group: "Design", Start: date(2026, 2, 9), End: date(2026, 3, 6), Progress: 0.8, After: []string{"Findings"}},
			{Name: "Visual design", Group: "Design", Start: date(2026, 3, 2), End: date(2026, 4, 3), Progress: 0.4, After: []string{"Wireframes"}},
			{Name: "API", Group: "Build", Start: date(2026, 2, 23), End: date(2026, 4, 24), Progress: 0.35},
			{Name: "Front end", Group: "Build", Start: date(2026, 3, 23), End: date(2026, 5, 22), Progress: 0.1, After: []string{"Visual design"}},
			{Name: "Beta", Group: "Build", Start: date(2026, 5, 25), Milestone: true, After: []string{"API", "Front end"}},
			{Name: "Tests with users", Group: "Launch", Start: date(2026, 5, 25), End: date(2026, 6, 12), After: []string{"Beta"}},
			{Name: "Launch", Group: "Launch", Start: date(2026, 6, 15), Milestone: true, After: []string{"Tests with users"}},
		}
		var eras []ui.Task
		for _, e := range []struct {
			name, group string
			from, to    int
		}{
			{"Fortran", "Languages", 1957, 2025}, {"Lisp", "Languages", 1958, 2025}, {"C", "Languages", 1972, 2025},
			{"Go", "Languages", 2009, 2025}, {"Mainframes", "Machines", 1952, 1985}, {"Minicomputers", "Machines", 1965, 1990},
			{"PCs", "Machines", 1977, 2025}, {"Phones", "Machines", 2007, 2025},
		} {
			eras = append(eras, ui.Task{Name: e.name, Group: e.group, Start: date(e.from, 1, 1), End: date(e.to, 1, 1)})
		}
		eras = append(eras, ui.Task{Name: "Moon landing", Start: date(1969, 7, 20), Milestone: true})
		project := ui.Chart{Title: "Project plan", Subtitle: "groups, progress, milestones, what waits for what"}
		history := ui.Chart{Title: "Seventy years", Subtitle: "names on the bars, the time below"}
		return func(u *ui.Ctx) {
			u.Weight(3).Chart("plan", &project, func(p *ui.Plot) {
				p.Gantt("Plan", plan, ui.GanttOptions{List: true, Today: date(2026, 3, 18)})
			})
			u.Weight(2).Chart("history", &history, func(p *ui.Plot) {
				p.Gantt("Eras", eras, ui.GanttOptions{Bottom: true})
			})
		}
	})
}

// cars are a few cars of the 1970s: miles a gallon, cylinders, power,
// weight, a quarter mile in seconds, the year, where they come from
func cars() (names []string, rows [][]float64, origin []int) {
	r := rand.New(rand.NewSource(11))
	makers := [][]string{{"Chevrolet", "Ford", "Dodge", "Buick", "Pontiac"}, {"Volkswagen", "Fiat", "Peugeot", "Volvo"}, {"Toyota", "Datsun", "Honda", "Mazda"}}
	for i := range 120 {
		o := []int{0, 0, 0, 1, 2}[r.Intn(5)]
		cyl := []float64{8, 8, 6, 6, 4}[r.Intn(5)]
		if o > 0 {
			cyl = []float64{4, 4, 4, 6}[r.Intn(4)]
		}
		hp := 40 + cyl*14 + r.Float64()*40
		weight := 1600 + cyl*330 + r.NormFloat64()*200
		mpg := math.Max(9, 52-weight/120-hp/18+r.NormFloat64()*2.5+float64(o)*2)
		acc := math.Max(8, 22-hp/20+r.NormFloat64())
		year := 70 + float64(r.Intn(13))
		names = append(names, makers[o][r.Intn(len(makers[o]))]+" "+strconv.Itoa(i+1))
		rows = append(rows, []float64{math.Round(mpg*10) / 10, cyl, math.Round(hp), math.Round(weight), math.Round(acc*10) / 10, year})
		origin = append(origin, o)
	}
	return
}

func init() {
	register("More", "Parallel coordinates", func() func(u *ui.Ctx) {
		names, rows, origin := cars()
		axes := []string{"Miles/gallon", "Cylinders", "Horsepower", "Weight, lb", "0–60 s", "Year"}
		var by [3][][]float64
		var byNames [3][]string
		for i, r := range rows {
			by[origin[i]] = append(by[origin[i]], r)
			byNames[origin[i]] = append(byNames[origin[i]], names[i])
		}
		origins := ui.Chart{Title: "Cars of the 1970s", Subtitle: "by where they come from"}
		power := ui.Chart{Title: "Coloured by weight", Legend: ui.LegendNone}
		return func(u *ui.Ctx) {
			u.Weight(1).Chart("origins", &origins, func(p *ui.Plot) {
				for k, name := range []string{"USA", "Europe", "Japan"} {
					p.Parallel(name, axes, by[k], ui.ParallelOptions{Names: byNames[k]})
				}
			})
			u.Weight(1).Chart("power", &power, func(p *ui.Plot) {
				p.Parallel("", axes, rows, ui.ParallelOptions{Names: names, Color: "Weight, lb"})
			})
		}
	})
	register("More", "Bullets", func() func(u *ui.Ctx) {
		pct := func(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) + "%" }
		money := func(v float64) string { return "$" + strconv.FormatFloat(v, 'f', 0, 64) + "K" }
		kpis := []ui.Bullet{
			{Name: "Revenue", Note: "US$, thousands", Value: 270, Target: 250, Ranges: []float64{150, 225, 300}, Format: money},
			{Name: "Profit", Note: "%", Value: 22.5, Target: 26, Ranges: []float64{20, 25, 30}, Format: pct},
			{Name: "Order size", Note: "US$, average", Value: 350, Target: 550, Ranges: []float64{350, 500, 600}},
			{Name: "New customers", Note: "count", Value: 1650, Target: 2100, Ranges: []float64{1400, 2000, 2500}},
			{Name: "Satisfaction", Note: "out of 5", Value: 4.7, Target: 4.4, Ranges: []float64{3.5, 4.25, 5}, Min: 0, Max: 5},
		}
		quarter := ui.Chart{Title: "Key figures", Subtitle: "this quarter against the targets"}
		team := ui.Chart{Title: "Sprints", Subtitle: "points done; one without bands nor target"}
		return func(u *ui.Ctx) {
			u.Weight(3).Chart("kpis", &quarter, func(p *ui.Plot) { p.Bullets("This quarter", kpis) })
			u.Weight(2).Chart("team", &team, func(p *ui.Plot) {
				p.Bullets("Points", []ui.Bullet{
					{Name: "Team A", Value: 34, Target: 40, Ranges: []float64{20, 30, 45}},
					{Name: "Team B", Value: 41, Target: 38, Ranges: []float64{20, 30, 45}},
					{Name: "Team C", Value: 12, Target: 30, Ranges: []float64{20, 30, 45}},
					{Name: "Team D", Value: 27},
				}).Color(color.NRGBA{0x2E, 0x8B, 0x57, 255})
			})
		}
	})
}

func init() {
	register("More", "Marimekko and contours", func() func(u *ui.Ctx) {
		markets := []string{"North America", "Europe", "Asia", "Latin America", "Africa"}
		makers := []string{"Acme", "Globex", "Initech", "Others"}
		sales := [][]float64{{420, 310, 150, 120}, {260, 300, 210, 140}, {380, 190, 420, 260}, {60, 90, 40, 70}, {20, 35, 15, 40}}
		mekko := ui.Chart{Title: "Market by region and maker", Subtitle: "width: the region's size; height: the makers' shares",
			X: ui.Axis{Categories: markets}, Legend: ui.LegendRight}
		// a density of two kinds of eruptions: their length and the wait before
		var xs, ys []float64
		for i := range 61 {
			xs = append(xs, 1.5+float64(i)*0.06)
		}
		for j := range 51 {
			ys = append(ys, 40+float64(j)*1.1)
		}
		z := make([][]float64, len(ys))
		for j, y := range ys {
			z[j] = make([]float64, len(xs))
			for i, x := range xs {
				u0, v0 := (x-2)/0.3, (y-54)/7
				u1, v1 := (x-4.3)/0.45, (y-80)/9
				a := math.Exp(-(u0*u0 + v0*v0 - u0*v0) / 2)
				b := 1.4 * math.Exp(-(u1*u1+v1*v1-1.2*u1*v1)/2)
				z[j][i] = math.Round((a+b)*1000) / 10
			}
		}
		dens := ui.Chart{Title: "Eruptions of a geyser", Subtitle: "density of their length and the wait before",
			X: ui.Axis{Title: "Length, min", Min: 1.5, Max: 5.1}, Y: ui.Axis{Title: "Wait, min", Min: 40, Max: 95}, Legend: ui.LegendRight}
		return func(u *ui.Ctx) {
			u.Weight(1).Chart("mekko", &mekko, func(p *ui.Plot) { p.Marimekko(makers, sales) })
			u.Weight(1).Chart("dens", &dens, func(p *ui.Plot) { p.Contour("Density", xs, ys, z, 6) })
		}
	})
}
