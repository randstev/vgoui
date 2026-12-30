package charts

import (
	"fmt"
	"math"
	"math/rand"

	"github.com/randstev/vgoui/ui"
)

// Trees and flows: treemaps, sunbursts, icicles; sankeys, funnels, chords

// leaf and group make a tree short to write
func leaf(name string, v float64) *ui.ChartNode { return &ui.ChartNode{Name: name, Value: v} }
func group(name string, kids ...*ui.ChartNode) *ui.ChartNode {
	return &ui.ChartNode{Name: name, Children: kids}
}

// bytes writes a size in MB as a disk's tool does
func bytes(mb float64) string {
	switch {
	case mb >= 1024:
		return fmt.Sprintf("%.1f GB", mb/1024)
	case mb >= 1:
		return fmt.Sprintf("%.0f MB", mb)
	}
	return fmt.Sprintf("%.0f KB", mb*1024)
}

// disk is a home folder, in MB
func disk() *ui.ChartNode {
	return group("home",
		group("Photos",
			group("2022", leaf("Holiday", 8200), leaf("Family", 5300), leaf("Misc", 1200)),
			group("2023", leaf("Wedding", 12400), leaf("Trips", 7100), leaf("Phone", 3900)),
			group("2024", leaf("Phone", 9800), leaf("Camera", 6400), leaf("Scans", 900)),
		),
		group("Code",
			group("go", leaf("pkg/mod", 4100), leaf("build cache", 2600), leaf("src", 540)),
			group("node_modules", leaf("web", 1900), leaf("admin", 1300), leaf("docs", 420)),
			group("rust", leaf("target", 5200), leaf("registry", 880)),
		),
		group("Music", leaf("Lossless", 15600), leaf("MP3", 4800), leaf("Podcasts", 2100)),
		group("Videos", leaf("Movies", 21000), leaf("Screen recordings", 3400), leaf("Edits", 6100)),
		group("Documents", leaf("Taxes", 310), leaf("Papers", 940), leaf("Books", 2300), leaf("Notes", 45), leaf("Letters", 12)),
		group("Library",
			group("Caches", leaf("Browser", 2200), leaf("Xcode", 7800), leaf("Spotify", 3100)),
			leaf("Mail", 4300), leaf("Containers", 6900), leaf("Logs", 380),
		),
		leaf("Downloads", 9100),
		leaf(".Trash", 1700),
	)
}

// budget is the spending of a town, in thousands
func budget() *ui.ChartNode {
	return group("Budget",
		group("Education", leaf("Schools", 41200), leaf("Libraries", 3100), leaf("Adult learning", 1900), leaf("School buses", 4300)),
		group("Health and care", leaf("Elderly care", 22800), leaf("Disability", 9400), leaf("Public health", 5100), leaf("Children's services", 11200)),
		group("Transport", leaf("Roads", 9800), leaf("Public transport", 7600), leaf("Cycling", 1400), leaf("Parking", 900)),
		group("Environment", leaf("Waste", 8700), leaf("Parks", 4100), leaf("Street cleaning", 2600), leaf("Flood defence", 1200)),
		group("Housing", leaf("Social housing", 6300), leaf("Homelessness", 3900), leaf("Planning", 1800)),
		group("Safety", leaf("Fire service", 7200), leaf("Community safety", 1500), leaf("Emergency planning", 300)),
		group("Administration", leaf("Staff", 4800), leaf("IT", 2900), leaf("Elections", 400), leaf("Legal", 700)),
		group("Culture", leaf("Museums", 1300), leaf("Sport centres", 2400), leaf("Events", 600)),
	)
}

// market is a market's map: the sizes of firms, their change today in Heat
func market() *ui.ChartNode {
	r := rand.New(rand.NewSource(11))
	sector := func(name string, firms ...string) *ui.ChartNode {
		g := group(name)
		for i, f := range firms {
			cap := 900 / math.Pow(float64(i+1), 0.9) * (0.6 + r.Float64())
			g.Children = append(g.Children, &ui.ChartNode{Name: f, Value: math.Round(cap), Heat: math.Round((r.NormFloat64()*1.4+0.2)*100) / 100})
		}
		return g
	}
	return group("Market",
		sector("Technology", "AAPL", "MSFT", "NVDA", "AVGO", "ORCL", "ADBE", "CRM", "AMD", "INTC", "QCOM", "TXN", "IBM"),
		sector("Communication", "GOOGL", "META", "NFLX", "DIS", "TMUS", "VZ", "T"),
		sector("Consumer", "AMZN", "TSLA", "HD", "MCD", "NKE", "SBUX", "LOW", "BKNG"),
		sector("Financials", "BRK.B", "JPM", "V", "MA", "BAC", "WFC", "GS", "MS", "AXP"),
		sector("Health", "LLY", "UNH", "JNJ", "MRK", "ABBV", "PFE", "TMO", "ABT"),
		sector("Energy", "XOM", "CVX", "COP", "SLB", "EOG"),
		sector("Industrials", "GE", "CAT", "UNP", "HON", "BA", "RTX", "DE"),
	)
}

func signed(v float64) string { return fmt.Sprintf("%+.2f%%", v) }

// billions writes a value in billions of dollars: $622B, $3.5T
func billions(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("$%.1fT", v/1000)
	}
	return fmt.Sprintf("$%.0fB", v)
}

func thousands(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("$%.1fM", v/1000)
	}
	return fmt.Sprintf("$%.0fK", v)
}

// energy is the flows of a country's energy in a year, in TWh
var energy = []ui.Flow{
	fl("Imports", "Oil", 520), fl("Imports", "Gas", 310), fl("Imports", "Electricity", 24),
	fl("North Sea", "Oil", 380), fl("North Sea", "Gas", 330),
	fl("Coal", "Power stations", 18), fl("Coal", "Industry", 22),
	fl("Gas", "Power stations", 260), fl("Gas", "Homes", 290), fl("Gas", "Industry", 70), fl("Gas", "Services", 60), fl("Gas", "Exports", 25),
	fl("Oil", "Transport", 560), fl("Oil", "Industry", 50), fl("Oil", "Homes", 30), fl("Oil", "Exports", 220), fl("Oil", "Losses", 40),
	fl("Nuclear", "Power stations", 150), fl("Wind", "Electricity", 80), fl("Solar", "Electricity", 14),
	fl("Bioenergy", "Power stations", 60), fl("Bioenergy", "Transport", 16), fl("Bioenergy", "Homes", 12),
	fl("Power stations", "Electricity", 250), fl("Power stations", "Losses", 238),
	fl("Electricity", "Homes", 105), fl("Electricity", "Industry", 90), fl("Electricity", "Services", 100), fl("Electricity", "Transport", 8), fl("Electricity", "Losses", 41), fl("Electricity", "Exports", 24),
}

// hiring is how candidates went through a year of hiring
var hiring = []ui.Flow{
	fl("Applications", "Screened", 1260), fl("Applications", "Rejected", 3400), fl("Applications", "Withdrew", 340),
	fl("Screened", "Interview", 520), fl("Screened", "Rejected", 690), fl("Screened", "Withdrew", 50),
	fl("Interview", "Offer", 96), fl("Interview", "Rejected", 390), fl("Interview", "Withdrew", 34),
	fl("Offer", "Hired", 78), fl("Offer", "Declined", 18),
}

func init() {
	register("Parts of a whole", "Treemaps", func() func(u *ui.Ctx) {
		root, bud, mkt := disk(), budget(), market()
		home := ui.Chart{Title: "Disk usage", Subtitle: "click a folder to open it", Y: ui.Axis{Format: bytes}}
		flat := ui.Chart{Title: "Two levels", Subtitle: "the rest by a click", Y: ui.Axis{Format: bytes}}
		town := ui.Chart{Title: "A town's budget", Y: ui.Axis{Format: thousands}, Caption: "Spending in 2024, in dollars"}
		mk := ui.Chart{Title: "Market map", Subtitle: "size: value; colour: change today", Y: ui.Axis{Format: billions}}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("disk", &home, func(p *ui.Plot) { p.Treemap("", root).DrillDown() })
			}, func() {
				u.Chart("levels", &flat, func(p *ui.Plot) { p.Treemap("", root).Levels(1).DrillDown() })
			}, func() {
				u.Chart("budget", &town, func(p *ui.Plot) { p.Treemap("", bud) })
			}, func() {
				u.Chart("market", &mk, func(p *ui.Plot) { p.Treemap("", mkt).ByHeat(signed).DrillDown() })
			})
		}
	})
	register("Parts of a whole", "Sunburst, icicle", func() func(u *ui.Ctx) {
		root, bud := disk(), budget()
		sun := ui.Chart{Title: "Sunburst", Subtitle: "click to go in, the middle to go out", Y: ui.Axis{Format: bytes}}
		two := ui.Chart{Title: "Two rings", Y: ui.Axis{Format: thousands}}
		ice := ui.Chart{Title: "Icicle", Y: ui.Axis{Format: bytes}}
		iceB := ui.Chart{Title: "Budget, an icicle of two levels", Y: ui.Axis{Format: thousands}}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("sun", &sun, func(p *ui.Plot) { p.Sunburst("", root).DrillDown() })
			}, func() {
				u.Chart("sun2", &two, func(p *ui.Plot) { p.Sunburst("", bud).Levels(2).DrillDown() })
			}, func() {
				u.Chart("icicle", &ice, func(p *ui.Plot) { p.Icicle("", root).DrillDown() })
			}, func() {
				u.Chart("icicle2", &iceB, func(p *ui.Plot) { p.Icicle("", bud).Levels(2).DrillDown() })
			})
		}
	})
	register("Flows", "Sankey", func() func(u *ui.Ctx) {
		en := ui.Chart{Title: "Energy flows", Subtitle: "TWh in a year", Y: ui.Axis{Format: func(v float64) string { return fmt.Sprintf("%.0f TWh", v) }}}
		hire := ui.Chart{Title: "Hiring", Subtitle: "where the candidates went"}
		return func(u *ui.Ctx) {
			u.Weight(3).Col(func() {
				u.Chart("energy", &en, func(p *ui.Plot) { p.Sankey("Energy", energy) })
			})
			u.Weight(2).Col(func() {
				u.Chart("hiring", &hire, func(p *ui.Plot) {
					p.Sankey("Candidates", hiring).Nodes("Applications", "Screened", "Interview", "Offer", "Hired")
				})
			})
		}
	})
	register("Flows", "Funnel, pyramid, chord", func() func(u *ui.Ctx) {
		sales := ui.Chart{Title: "Sales funnel"}
		web := ui.Chart{Title: "Sign-ups, one colour"}
		pyr := ui.Chart{Title: "Pyramid"}
		chord := ui.Chart{Title: "Moves between regions", Subtitle: "thousands of people"}
		regions := []string{"North", "South", "East", "West", "Capital", "Abroad"}
		moves := [][]float64{
			{0, 12, 4, 6, 18, 3},
			{9, 0, 7, 5, 22, 4},
			{3, 6, 0, 2, 11, 2},
			{5, 4, 3, 0, 14, 6},
			{14, 19, 9, 12, 0, 16},
			{2, 3, 1, 4, 21, 0},
		}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("funnel", &sales, func(p *ui.Plot) {
					p.Funnel([]string{"Visits", "Product views", "Added to cart", "Checkout", "Purchased"}, []float64{48200, 21900, 6400, 3100, 2350})
				})
			}, func() {
				u.Chart("funnel2", &web, func(p *ui.Plot) {
					p.Funnel([]string{"Landing", "Sign-up form", "Confirmed email", "First project", "Paid plan", "Annual plan"}, []float64{12000, 4100, 3300, 1450, 310, 85}).Color(u.Theme().Accent)
				})
			}, func() {
				u.Chart("pyramid", &pyr, func(p *ui.Plot) {
					p.Funnel([]string{"Strategy", "Tactics", "Operations", "Tasks"}, []float64{10, 25, 60, 140}).Pyramid()
				})
			}, func() {
				u.Chart("chord", &chord, func(p *ui.Plot) { p.Chord("Moves", moves).Nodes(regions...) })
			})
		}
	})
}

func fl(from, to string, v float64) ui.Flow { return ui.Flow{From: from, To: to, Value: v} }
