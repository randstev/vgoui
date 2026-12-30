// Package data is a dashboard: charts of sales, a table of orders that
// sorts, filters, groups, sums and edits, a tree of projects in columns,
// and the themes, densities and zooms of the library.
package data

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

type order struct {
	id       int
	customer string
	region   string
	product  string
	qty      int
	price    float64
	date     time.Time
	paid     bool
	status   string
}

type task struct {
	name   string
	owner  string
	hours  float64
	done   float64 // 0..1
	due    time.Time
	parent int
	kids   []int
}

type app struct {
	orders []order
	tasks  []task
	roots  []int

	tab     int
	theme   int
	density int
	themes  []ui.NamedTheme
	applied [2]int

	grid  ui.Table
	tree  ui.Table
	sales ui.Chart
	share ui.Chart
	trend ui.Chart
	heat  ui.Chart
	note  string
}

var (
	regions   = []string{"North", "South", "East", "West"}
	products  = []string{"Tea", "Coffee", "Juice", "Water", "Cocoa"}
	customers = []string{"Ann", "Boris", "Chen", "Dana", "Emil", "Fatima", "Goran", "Hana"}
	statuses  = []string{"New", "Paid", "Sent", "Closed"}
)

// New returns the view of a dashboard with made-up data
func New() func(u *ui.Ctx) { return newApp().view }

func newApp() *app {
	a := &app{themes: ui.Themes(), applied: [2]int{-1, -1}, density: 1}
	r := rand.New(rand.NewPCG(1, 2))
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.Local)
	for i := range 2000 {
		o := order{id: 1001 + i, customer: customers[r.IntN(len(customers))], region: regions[r.IntN(len(regions))],
			product: products[r.IntN(len(products))], qty: 1 + r.IntN(20), price: float64(2+r.IntN(30)) + 0.5,
			date: start.AddDate(0, 0, r.IntN(360)), paid: r.IntN(3) > 0}
		o.status = statuses[r.IntN(len(statuses))]
		a.orders = append(a.orders, o)
	}
	a.makeTasks(r)
	a.setupGrid()
	a.setupTree()
	a.sales = ui.Chart{Title: "Revenue by region", Subtitle: "a quarter each", X: ui.Axis{Categories: []string{"Q1", "Q2", "Q3", "Q4"}}}
	a.share = ui.Chart{Title: "Products", Legend: ui.LegendRight}
	a.trend = ui.Chart{Title: "Orders a week", X: ui.Axis{Time: true}, Caption: "Wheel: zoom · drag: move · Shift+drag: a box · double click: all"}
	a.heat = ui.Chart{Title: "Orders by weekday", X: ui.Axis{Categories: []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"}},
		Y: ui.Axis{Categories: regions}}
	return a
}

func (a *app) makeTasks(r *rand.Rand) {
	add := func(name, owner string, parent int) int {
		t := task{name: name, owner: owner, parent: parent, due: time.Date(2025, time.Month(1+r.IntN(12)), 1+r.IntN(28), 0, 0, 0, 0, time.Local)}
		a.tasks = append(a.tasks, t)
		i := len(a.tasks) - 1
		if parent < 0 {
			a.roots = append(a.roots, i)
		} else {
			a.tasks[parent].kids = append(a.tasks[parent].kids, i)
		}
		return i
	}
	for _, p := range []string{"Website", "Mobile app", "Warehouse"} {
		pi := add(p, customers[r.IntN(len(customers))], -1)
		for _, s := range []string{"Design", "Build", "Test"} {
			si := add(s, customers[r.IntN(len(customers))], pi)
			for k := range 2 + r.IntN(3) {
				ti := add(fmt.Sprintf("%s step %d", s, k+1), customers[r.IntN(len(customers))], si)
				a.tasks[ti].hours = float64(2 + r.IntN(40))
				a.tasks[ti].done = math.Round(r.Float64()*10) / 10
			}
		}
	}
}

func (a *app) setupGrid() {
	o := func(r int) *order { return &a.orders[r] }
	money := func(v any) string {
		f, _ := v.(float64)
		return fmt.Sprintf("%.2f", f)
	}
	a.grid = ui.Table{Multi: true, Checks: true, FilterRow: true, GroupPanel: true, Stripes: true, Empty: "No orders",
		Columns: []ui.Column{
			{Title: "No.", ID: "id", Width: 70, Pin: ui.PinLeft, Value: func(r int) any { return o(r).id }, NoHide: true},
			{Title: "Customer", Width: 110, Band: "Who", Value: func(r int) any { return o(r).customer },
				Set: func(r int, v any) error {
					s := strings.TrimSpace(v.(string))
					if s == "" {
						return errors.New("a customer has a name")
					}
					o(r).customer = s
					return nil
				}},
			{Title: "Region", Width: 90, Band: "Who", Value: func(r int) any { return o(r).region }},
			{Title: "Product", Width: 90, Value: func(r int) any { return o(r).product },
				Edit: ui.EditChoice, Choices: products, Set: func(r int, v any) error { o(r).product = v.(string); return nil }},
			{Title: "Qty", Width: 60, Align: ui.AlignEnd, Sum: ui.SumTotal, Value: func(r int) any { return o(r).qty }},
			{Title: "Price", Width: 80, Align: ui.AlignEnd, Format: money, Sum: ui.SumAverage, Value: func(r int) any { return o(r).price },
				Edit: ui.EditNumber, Set: func(r int, v any) error {
					f := v.(float64)
					if f <= 0 {
						return errors.New("a price is above zero")
					}
					o(r).price = f
					return nil
				}},
			{Title: "Total", Width: 90, Align: ui.AlignEnd, Format: money, Sum: ui.SumTotal, Grow: 1,
				Value: func(r int) any { return float64(o(r).qty) * o(r).price },
				Style: func(r int) ui.CellStyle {
					return ui.CellStyle{Bar: float64(o(r).qty) * o(r).price / 600}
				}},
			{Title: "Date", Width: 100, Value: func(r int) any { return o(r).date },
				Edit: ui.EditDate, Set: func(r int, v any) error { o(r).date = v.(time.Time); return nil }},
			{Title: "Paid", Width: 60, Edit: ui.EditCheck, Value: func(r int) any { return o(r).paid },
				Set: func(r int, v any) error { o(r).paid = v.(bool); return nil }},
			{Title: "Status", Width: 80, Value: func(r int) any { return o(r).status }, Pin: ui.PinRight,
				Style: func(r int) ui.CellStyle {
					if o(r).status == "New" {
						return ui.CellStyle{Font: ui.Bold}
					}
					return ui.CellStyle{}
				}},
		}}
}

func (a *app) setupTree() {
	t := func(r int) *task { return &a.tasks[r] }
	a.tree = ui.Table{Checks: true, Lines: ui.LinesRows, Columns: []ui.Column{
		{Title: "Task", Width: 220, Value: func(r int) any { return t(r).name }},
		{Title: "Owner", Width: 90, Value: func(r int) any { return t(r).owner }},
		{Title: "Hours", Width: 80, Align: ui.AlignEnd, Sum: ui.SumTotal, Value: func(r int) any {
			if len(t(r).kids) > 0 {
				return nil // the sum of what is under it
			}
			return t(r).hours
		}},
		{Title: "Done", Width: 120, Align: ui.AlignEnd, Value: func(r int) any { return a.done(r) },
			Format: func(v any) string { return fmt.Sprintf("%.0f%%", v.(float64)*100) },
			Style:  func(r int) ui.CellStyle { return ui.CellStyle{Bar: a.done(r)} }},
		{Title: "Due", Width: 100, Grow: 1, Value: func(r int) any { return t(r).due }},
	}}
	a.tree.Expand(a.roots[0], true)
}

// done is how much of a task is done: of a branch, by the hours under it
func (a *app) done(r int) float64 {
	t := &a.tasks[r]
	if len(t.kids) == 0 {
		return t.done
	}
	var h, d float64
	var walk func(i int)
	walk = func(i int) {
		x := &a.tasks[i]
		if len(x.kids) == 0 {
			h += x.hours
			d += x.hours * x.done
		}
		for _, k := range x.kids {
			walk(k)
		}
	}
	walk(r)
	if h == 0 {
		return 0
	}
	return d / h
}

func (a *app) view(u *ui.Ctx) {
	u.ZoomKeys()
	if a.applied == [2]int{-1, -1} && ui.SystemDark() { // as the desktop, at first
		a.theme = 1 // Dark
	}
	if a.applied != [2]int{a.theme, a.density} {
		a.applied = [2]int{a.theme, a.density}
		u.SetTheme(a.themes[a.theme].Theme.WithDensity(ui.Density(a.density - 1)))
	}
	u.Toolbar(func() {
		names := make([]string, len(a.themes))
		for i, t := range a.themes {
			names[i] = t.Name
		}
		u.Label("Theme:")
		u.Combo("theme", &a.theme, names)
		u.Label("Density:")
		u.Segments("density", &a.density, []string{"Compact", "Normal", "Wide", "Touch"})
		u.Spacer()
		u.Labelf("Zoom %.0f%% (Ctrl + and −)", u.Zoom()*100)
	})
	u.Tabs("tabs", &a.tab, []string{"Sales", "Orders", "Projects"})
	switch a.tab {
	case 0:
		a.charts(u)
	case 1:
		a.orderTable(u)
	case 2:
		a.projects(u)
	}
	u.StatusBar(func() { u.Label(a.note) })
}

func (a *app) charts(u *ui.Ctx) {
	byRegion := make([][]float64, len(regions))
	share := make([]float64, len(products))
	weeks := map[int]float64{}
	heat := make([][]float64, len(regions))
	for i := range regions {
		byRegion[i] = make([]float64, 4)
		heat[i] = make([]float64, 7)
	}
	for _, o := range a.orders {
		ri := indexOf(regions, o.region)
		total := float64(o.qty) * o.price
		byRegion[ri][(int(o.date.Month())-1)/3] += total
		share[indexOf(products, o.product)] += total
		weeks[o.date.YearDay()/7] += 1
		heat[ri][(int(o.date.Weekday())+6)%7]++
	}
	var xs, ys []float64
	for w := range 52 {
		xs = append(xs, float64(time.Date(2024, 1, 1+7*w, 0, 0, 0, 0, time.Local).Unix()))
		ys = append(ys, weeks[w])
	}
	u.Weight(1).Row(func() {
		res := u.Weight(1).Chart("sales", &a.sales, func(p *ui.Plot) {
			for i, r := range regions {
				p.Bars(r, byRegion[i]).Stack("all")
			}
		})
		if res.Clicked {
			a.note = fmt.Sprintf("%s, Q%d", res.Series, res.Index+1)
		}
		u.Weight(1).Chart("share", &a.share, func(p *ui.Plot) { p.Pie(products, share).Donut(0.55) })
	})
	u.Weight(1).Row(func() {
		u.Weight(1).Chart("trend", &a.trend, func(p *ui.Plot) {
			p.Line("Orders", xs, ys).Fill()
			avg := 0.0
			for _, v := range ys {
				avg += v
			}
			p.LineY(avg/float64(len(ys)), "Average")
		})
		u.Weight(1).Chart("heat", &a.heat, func(p *ui.Plot) { p.HeatMap("Orders", heat).Values() })
	})
}

func (a *app) orderTable(u *ui.Ctx) {
	u.Row(func() {
		u.Weight(1).Placeholder("Search the orders").TextBox("search", &a.grid.Search)
		if u.Button("Group by region") {
			a.grid.GroupBy = []int{2}
		}
		if u.Button("Export…") {
			u.SaveFile(ui.FileDialog{Title: "Export", Name: "orders.csv"}, func(path string, err error) {
				if err == nil && path != "" {
					writeFile(path, a.grid.Export(','))
					a.note = "Saved " + path
				}
			})
		}
	})
	res := u.Table("orders", &a.grid, len(a.orders), nil)
	if res.Edited {
		a.note = fmt.Sprintf("Order %d: %s changed", a.orders[res.EditRow].id, a.grid.Columns[res.EditCol].Title)
	}
	if res.Activated && a.grid.Cursor >= 0 {
		a.note = fmt.Sprintf("Order %d of %s", a.orders[a.grid.Cursor].id, a.orders[a.grid.Cursor].customer)
	}
	if res.Checked {
		a.note = fmt.Sprintf("%d checked", len(a.grid.CheckedRows()))
	}
	u.Labelf("%d of %d orders", a.grid.Shown(), len(a.orders))
}

func (a *app) projects(u *ui.Ctx) {
	children := func(r int) []int {
		if r < 0 {
			return a.roots
		}
		return a.tasks[r].kids
	}
	res := u.TableTree("projects", &a.tree, children, nil)
	if res.Moved && res.MoveWhere == ui.DropInto {
		a.note = "Moved"
	}
	if res.Checked {
		a.note = fmt.Sprintf("%d checked", len(a.tree.CheckedRows()))
	}
	u.Row(func() {
		if u.Button("Expand all") {
			a.tree.ExpandAll(true)
		}
		if u.Button("Collapse all") {
			a.tree.ExpandAll(false)
		}
	})
}

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return 0
}

func writeFile(path, text string) { os.WriteFile(path, []byte(text), 0o644) }
