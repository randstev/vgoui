package ui

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// treeChart renders a chart at a size, moves the pointer over a grid of
// places and clicks some, within a time limit; with SHOTS=dir the picture
// is saved there
func treeChart(t *testing.T, name string, w, h int, ch *Chart, f func(p *Plot)) {
	t.Helper()
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		tt := NewTester(Options{Width: w, Height: h}, func(u *Ctx) { u.Chart("c", ch, f) })
		defer tt.Close()
		tt.Render()
		for i := 1; i < 8; i++ {
			for j := 1; j < 6; j++ {
				tt.Move(w*i/8, h*j/6)
			}
		}
		tt.ClickAt(w/3, h/2)
		tt.ClickAt(w/2, h/2)
		tt.ClickAt(30, 50) // a breadcrumb, if there is one
		tt.Move(w*3/5, h*2/5)
		tt.Render()
		if dir := os.Getenv("SHOTS"); dir != "" {
			tt.SavePNG(filepath.Join(dir, "tree-"+name+".png"))
		}
	}()
	select {
	case r := <-done:
		if r != nil {
			t.Fatalf("%s: panic: %v", name, r)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("%s: hangs", name)
	}
}

func chain(depth int) *ChartNode {
	n := &ChartNode{Name: "leaf", Value: 1}
	for i := depth; i > 0; i-- {
		n = &ChartNode{Name: fmt.Sprintf("level %d", i), Children: []*ChartNode{n, {Name: "side", Value: 1}}}
	}
	return n
}

func bigTree(n int, seed int64) *ChartNode {
	r := rand.New(rand.NewSource(seed))
	root := &ChartNode{Name: "root"}
	all := []*ChartNode{root}
	for i := 0; i < n; i++ {
		p := all[r.Intn(len(all))]
		c := &ChartNode{Name: fmt.Sprintf("n%d", i), Value: r.ExpFloat64() * 100, Heat: r.NormFloat64()}
		p.Children = append(p.Children, c)
		all = append(all, c)
	}
	return root
}

func TestSquarifyCovers(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for trial := 0; trial < 200; trial++ {
		n := 1 + r.Intn(60)
		vals := make([]float64, n)
		for i := range vals {
			vals[i] = r.ExpFloat64() * 10
			if r.Intn(10) == 0 {
				vals[i] = 0
			}
		}
		// the largest first, as the tree gives them
		for i := range vals {
			for j := i + 1; j < len(vals); j++ {
				if vals[j] > vals[i] {
					vals[i], vals[j] = vals[j], vals[i]
				}
			}
		}
		box := rectF{10, 20, 10 + 50 + r.Float64()*700, 20 + 30 + r.Float64()*500}
		rs := squarify(vals, box)
		total, sum := 0.0, 0.0
		for _, v := range vals {
			total += v
		}
		area := (box.x1 - box.x0) * (box.y1 - box.y0)
		for i, q := range rs {
			a := (q.x1 - q.x0) * (q.y1 - q.y0)
			sum += a
			if q.x0 < box.x0-1e-9 || q.y0 < box.y0-1e-9 || q.x1 > box.x1+1e-9 || q.y1 > box.y1+1e-9 || q.x1 < q.x0 || q.y1 < q.y0 {
				t.Fatalf("trial %d: rect %d %v outside %v", trial, i, q, box)
			}
			if total > 0 {
				if want := vals[i] / total * area; math.Abs(a-want) > 1e-6*area {
					t.Fatalf("trial %d: rect %d has %v, want %v", trial, i, a, want)
				}
			}
			for j := i + 1; j < len(rs); j++ {
				o := rs[j]
				ix := math.Min(q.x1, o.x1) - math.Max(q.x0, o.x0)
				iy := math.Min(q.y1, o.y1) - math.Max(q.y0, o.y0)
				if ix > 1e-6 && iy > 1e-6 {
					t.Fatalf("trial %d: rects %d and %d overlap: %v %v", trial, i, j, q, o)
				}
			}
		}
		if total > 0 && math.Abs(sum-area) > 1e-6*area {
			t.Fatalf("trial %d: the rects cover %v of %v", trial, sum, area)
		}
	}
	// the squares are near squares
	rs := squarify([]float64{6, 6, 4, 3, 2, 2, 1}, rectF{0, 0, 600, 400})
	for i, q := range rs {
		if w, h := q.x1-q.x0, q.y1-q.y0; math.Max(w/h, h/w) > 4 {
			t.Errorf("rect %d is %vx%v", i, w, h)
		}
	}
	// nothing, all zeros, NaN
	for _, vals := range [][]float64{nil, {0, 0}, {math.NaN(), 1}, {1, math.NaN()}} {
		squarify(vals, rectF{0, 0, 100, 100})
	}
}

func TestBuildTree(t *testing.T) {
	root := &ChartNode{Name: "r", Children: []*ChartNode{
		{Name: "a", Value: 3},
		{Name: "b", Value: math.NaN()},
		{Name: "c", Value: -4},
		{Name: "d", Children: []*ChartNode{{Name: "x", Value: 2}, {Name: "y", Value: math.Inf(1)}, nil}},
		nil,
	}}
	root.Children[3].Children = append(root.Children[3].Children, root) // a cycle
	tr := buildTree(root, nil)
	if tr.root.v != 5 {
		t.Fatalf("total %v, want 5", tr.root.v)
	}
	if root.Total() != 5 {
		t.Fatalf("Total %v", root.Total())
	}
	if root.Find("d", "x") == nil || root.Find("d", "z") != nil {
		t.Fatal("Find")
	}
	for i, n := range tr.all {
		if n.id != i {
			t.Fatalf("ids")
		}
	}
	if tr := buildTree(chain(1000), nil); tr.maxDepth > treeMaxDepth {
		t.Fatalf("depth %d", tr.maxDepth)
	}
	// a graph that shares its nodes is cut, not explored for ever
	n := &ChartNode{Name: "end", Value: 1}
	for i := 0; i < 60; i++ {
		n = &ChartNode{Name: "g", Children: []*ChartNode{n, n}}
	}
	if tr := buildTree(n, nil); len(tr.all) > treeMaxNodes+1 {
		t.Fatalf("%d nodes", len(tr.all))
	}
}

func TestTreeCharts(t *testing.T) {
	disk := &ChartNode{Name: "home", Children: []*ChartNode{
		{Name: "Photos", Children: []*ChartNode{{Name: "2023", Value: 30}, {Name: "2024", Value: 20}}},
		{Name: "Music", Value: 25},
		{Name: "Code", Children: []*ChartNode{{Name: "go", Value: 10}, {Name: "js", Value: 5}}},
	}}
	cyc := &ChartNode{Name: "loop", Value: 1}
	cyc.Children = []*ChartNode{cyc, {Name: "x", Value: 2}}
	trees := map[string]*ChartNode{
		"nil":      nil,
		"empty":    {},
		"zeros":    {Children: []*ChartNode{{Name: "a"}, {Name: "b", Value: -1}, {Name: "c", Value: math.NaN()}}},
		"single":   {Name: "one", Value: 5},
		"one-kid":  {Children: []*ChartNode{{Name: "only", Value: 1}}},
		"infinite": {Children: []*ChartNode{{Name: "a", Value: math.Inf(1)}, {Name: "b", Value: math.MaxFloat64}, {Name: "c", Value: math.MaxFloat64}}},
		"tiny":     {Children: []*ChartNode{{Name: "a", Value: 1e-300}, {Name: "b", Value: 1e300}}},
		"deep":     chain(50),
		"big":      bigTree(4000, 3),
		"cycle":    cyc,
		"disk":     disk,
	}
	kinds := map[string]func(p *Plot, n *ChartNode) *Series{
		"treemap":  func(p *Plot, n *ChartNode) *Series { return p.Treemap("t", n) },
		"sunburst": func(p *Plot, n *ChartNode) *Series { return p.Sunburst("t", n) },
		"icicle":   func(p *Plot, n *ChartNode) *Series { return p.Icicle("t", n) },
	}
	for tn, root := range trees {
		for kn, kind := range kinds {
			for _, opt := range []int{0, 1, 2} {
				name := fmt.Sprintf("%s-%s-%d", kn, tn, opt)
				var ch Chart
				for _, size := range [][2]int{{500, 340}, {90, 60}} {
					treeChart(t, fmt.Sprintf("%s-%d", name, size[0]), size[0], size[1], &ch, func(p *Plot) {
						s := kind(p, root)
						switch opt {
						case 1:
							s.DrillDown().Levels(2)
						case 2:
							s.ByHeat(nil).DrillDown()
						}
					})
				}
			}
		}
	}
}

// TestTreemapPointer: the tile under the pointer is the result's node; a
// click on a group drills into it, a click on the path goes back
func TestTreemapPointer(t *testing.T) {
	big := &ChartNode{Name: "Big", Children: []*ChartNode{{Name: "b1", Value: 60}, {Name: "b2", Value: 30}}}
	root := &ChartNode{Name: "All", Children: []*ChartNode{big, {Name: "Small", Value: 10}}}
	var ch Chart
	var res ChartResult
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.WindowPadding(0)
		res = u.Chart("c", &ch, func(p *Plot) { p.Treemap("t", root).DrillDown() })
	})
	defer tt.Close()
	tt.Render()
	tt.Move(100, 150) // in b1, the largest, at the left
	tt.Move(101, 150)
	if !res.Hovered || res.Node == nil || res.Node.Name != "b1" {
		t.Fatalf("hovered %+v", res)
	}
	tt.Move(100, 20) // Big's header
	tt.Move(101, 20)
	if res.Node != big {
		t.Fatalf("hovered %+v, want Big", res.Node)
	}
	tt.ClickAt(101, 20)
	if p := ch.DrillPath(); len(p) != 1 || p[0] != "Big" {
		t.Fatalf("drill path %v", p)
	}
	tt.Render()
	tt.ClickAt(18, 18) // the root in the path above
	tt.Render()
	if p := ch.DrillPath(); len(p) != 0 {
		t.Fatalf("after the breadcrumb: %v", p)
	}
	ch.DrillTo("Big", "b1") // a leaf: its group is shown
	tt.Render()
	ch.DrillTo("nothing")
	tt.Render()
}

func TestSankeyLayout(t *testing.T) {
	flows := []Flow{
		{"A", "B", 10}, {"A", "C", 5}, {"B", "D", 8}, {"C", "D", 5}, {"B", "E", 2},
		{"D", "A", 3},          // closes a cycle: left out
		{"E", "E", 4},          // to itself
		{"F", "G", math.NaN()}, // nothing
		{"C", "E", -1},
	}
	l := layoutSankey(flows, []string{"Lonely"}, 0, 0, 800, 400, 10, 10)
	if len(l.links) != 5 {
		t.Fatalf("%d links", len(l.links))
	}
	ky := 0.0
	for _, n := range l.nodes {
		if n.v > 0 {
			k := (n.y1 - n.y0) / n.v
			if ky == 0 {
				ky = k
			} else if math.Abs(k-ky) > 1e-9 {
				t.Fatalf("%s: height %v for %v", n.name, n.y1-n.y0, n.v)
			}
		}
		if n.y0 < -1e-9 || n.y1 > 400+1e-9 {
			t.Fatalf("%s out of the box: %v..%v", n.name, n.y0, n.y1)
		}
		in, out := 0.0, 0.0
		for _, li := range n.in {
			in += l.links[li].w
			if k := l.links[li]; k.ty < n.y0-1e-9 || k.ty+k.w > n.y1+1e-9 {
				t.Fatalf("%s: a link comes in outside it", n.name)
			}
		}
		for _, li := range n.out {
			out += l.links[li].w
			if k := l.links[li]; k.sy < n.y0-1e-9 || k.sy+k.w > n.y1+1e-9 {
				t.Fatalf("%s: a link leaves outside it", n.name)
			}
		}
		if h := n.y1 - n.y0; math.Abs(math.Max(in, out)-h) > 1e-6 {
			t.Fatalf("%s: in %v out %v height %v", n.name, in, out, h)
		}
	}
	for _, k := range l.links {
		if l.nodes[k.dst].col <= l.nodes[k.src].col {
			t.Fatalf("a link goes back: %s to %s", l.nodes[k.src].name, l.nodes[k.dst].name)
		}
	}
	// the nodes of a column do not overlap
	for i, a := range l.nodes {
		for _, b := range l.nodes[i+1:] {
			if a.col == b.col && a.y0 < b.y1-1e-9 && b.y0 < a.y1-1e-9 && a.v > 0 && b.v > 0 {
				t.Fatalf("%s and %s overlap", a.name, b.name)
			}
		}
	}
}

func TestFlowCharts(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	var many []Flow
	for i := 0; i < 600; i++ {
		many = append(many, Flow{fmt.Sprint("n", r.Intn(120)), fmt.Sprint("n", r.Intn(120)), r.Float64() * 10})
	}
	ring := []Flow{{"A", "B", 1}, {"B", "C", 1}, {"C", "A", 1}}
	sankeys := map[string][]Flow{
		"nil":  nil,
		"bad":  {{"A", "B", math.NaN()}, {"A", "A", 3}, {"B", "C", -2}, {"C", "D", math.Inf(1)}},
		"one":  {{"A", "B", 5}},
		"ring": ring,
		"many": many,
		"tiny": {{"A", "B", 1e-300}, {"A", "C", 1e300}},
		"chain": func() []Flow {
			var f []Flow
			for i := 0; i < 50; i++ {
				f = append(f, Flow{fmt.Sprint(i), fmt.Sprint(i + 1), 1})
			}
			return f
		}(),
	}
	for name, flows := range sankeys {
		var ch Chart
		treeChart(t, "sankey-"+name, 500, 340, &ch, func(p *Plot) { p.Sankey("s", flows).Nodes("Lonely", "A") })
		treeChart(t, "sankey-small-"+name, 80, 60, &ch, func(p *Plot) { p.Sankey("s", flows) })
	}
	funnels := map[string][]float64{
		"nil": nil, "zeros": {0, 0}, "bad": {math.NaN(), -1, math.Inf(1), 3}, "one": {5},
		"up": {1, 10, 100}, "many": func() []float64 {
			v := make([]float64, 300)
			for i := range v {
				v[i] = float64(300 - i)
			}
			return v
		}(),
	}
	for name, vals := range funnels {
		for _, pyr := range []bool{false, true} {
			var ch Chart
			treeChart(t, fmt.Sprintf("funnel-%s-%v", name, pyr), 500, 340, &ch, func(p *Plot) {
				s := p.Funnel([]string{"a"}, vals)
				if pyr {
					s.Pyramid()
				}
			})
		}
	}
	chords := map[string][][]float64{
		"nil": nil, "ragged": {{1, 2, 3}, {4}, {}}, "bad": {{math.NaN(), -1}, {math.Inf(1), 2}},
		"self": {{5}}, "big": func() [][]float64 {
			m := make([][]float64, 40)
			for i := range m {
				m[i] = make([]float64, 40)
				for j := range m[i] {
					m[i][j] = r.Float64()
				}
			}
			return m
		}(),
	}
	for name, m := range chords {
		var ch Chart
		treeChart(t, "chord-"+name, 500, 340, &ch, func(p *Plot) { p.Chord("c", m).Nodes("a", "b") })
	}
}

// drawnText is a text drawn on a chart, where
type drawnText struct {
	s    string
	x, y float64
	col  color.NRGBA
}

// renderChart draws a chart once at a size, in the light or the dark theme,
// and gives the texts on it; with SHOTS=dir the picture is saved there
func renderChart(t *testing.T, name string, w, h int, dark bool, ch *Chart, f func(p *Plot)) []drawnText {
	t.Helper()
	tt := NewTester(Options{Width: w, Height: h}, func(u *Ctx) {
		if dark {
			u.SetTheme(DarkTheme())
		}
		u.Chart("c", ch, f)
	})
	defer tt.Close()
	tt.Render()
	if dir := os.Getenv("SHOTS"); dir != "" {
		tt.SavePNG(filepath.Join(dir, "tree-"+name+".png"))
	}
	var out []drawnText
	for i := range tt.Ctx.shown.nodes {
		if nd := &tt.Ctx.shown.nodes[i]; nd.kind == kCanvas {
			if p, _ := nd.ext.(*Painter); p != nil {
				for _, it := range p.ops {
					if it.op == opText {
						out = append(out, drawnText{it.text, it.r.x0, it.r.y0, it.col})
					}
				}
			}
			break
		}
	}
	return out
}

func hasText(texts []drawnText, s string) bool {
	return slices.ContainsFunc(texts, func(d drawnText) bool { return d.s == s })
}

var testEnergy = []Flow{
	{"Imports", "Oil", 520}, {"Imports", "Gas", 310}, {"Imports", "Electricity", 24},
	{"North Sea", "Oil", 380}, {"North Sea", "Gas", 330},
	{"Coal", "Power stations", 18}, {"Coal", "Industry", 22},
	{"Gas", "Power stations", 260}, {"Gas", "Homes", 290}, {"Gas", "Industry", 70}, {"Gas", "Services", 60}, {"Gas", "Exports", 25},
	{"Oil", "Transport", 560}, {"Oil", "Industry", 50}, {"Oil", "Homes", 30}, {"Oil", "Exports", 220}, {"Oil", "Losses", 40},
	{"Nuclear", "Power stations", 150}, {"Wind", "Electricity", 80}, {"Solar", "Electricity", 14},
	{"Bioenergy", "Power stations", 60}, {"Bioenergy", "Transport", 16}, {"Bioenergy", "Homes", 12},
	{"Power stations", "Electricity", 250}, {"Power stations", "Losses", 238},
	{"Electricity", "Homes", 105}, {"Electricity", "Industry", 90}, {"Electricity", "Services", 100}, {"Electricity", "Transport", 8}, {"Electricity", "Losses", 41}, {"Electricity", "Exports", 24},
}

var testHiring = []Flow{
	{"Applications", "Screened", 1260}, {"Applications", "Rejected", 3400}, {"Applications", "Withdrew", 340},
	{"Screened", "Interview", 520}, {"Screened", "Rejected", 690}, {"Screened", "Withdrew", 50},
	{"Interview", "Offer", 96}, {"Interview", "Rejected", 390}, {"Interview", "Withdrew", 34},
	{"Offer", "Hired", 78}, {"Offer", "Declined", 18},
}

// A sankey's small nodes keep their names, moved off their nodes when they
// must; the values come after all the names, and no two texts cover each
// other
func TestSankeyLabels(t *testing.T) {
	defer platform.SetHeadlessScreen(1920, 1080, 1)
	for _, scale := range []float64{1, 2} {
		platform.SetHeadlessScreen(1920, 1080, scale)
		for _, dark := range []bool{false, true} {
			sfx := fmt.Sprintf("-x%v-%v", scale, dark)
			var en, hire Chart
			en.Y.Format = func(v float64) string { return fmt.Sprintf("%.0f TWh", v) }
			texts := renderChart(t, "sankey-energy"+sfx, 980, 330, dark, &en, func(p *Plot) { p.Sankey("Energy", testEnergy) })
			for _, n := range []string{"Imports", "Solar", "Coal", "Wind", "Electricity", "Power stations", "Services", "Losses"} {
				if !hasText(texts, n) {
					t.Errorf("energy%s: no %q in %v", sfx, n, texts)
				}
			}
			for _, v := range []string{"14 TWh", "368 TWh"} { // Solar's, Electricity's
				if !hasText(texts, v) {
					t.Errorf("energy%s: no value %q", sfx, v)
				}
			}
			texts = renderChart(t, "sankey-hiring"+sfx, 980, 250, dark, &hire, func(p *Plot) {
				p.Sankey("Candidates", testHiring).Nodes("Applications", "Screened", "Interview", "Offer", "Hired")
			})
			for _, n := range []string{"Hired", "Declined", "Withdrew", "Offer", "18", "78"} {
				if !hasText(texts, n) {
					t.Errorf("hiring%s: no %q in %v", sfx, n, texts)
				}
			}
			// small: the middle node and both ends of the offers
			texts = renderChart(t, "sankey-energy-small"+sfx, 500, 150, dark, &en, func(p *Plot) { p.Sankey("Energy", testEnergy) })
			if !hasText(texts, "Electricity") {
				t.Errorf("small energy%s: no Electricity in %v", sfx, texts)
			}
			texts = renderChart(t, "sankey-hiring-small"+sfx, 500, 150, dark, &hire, func(p *Plot) {
				p.Sankey("Candidates", testHiring).Nodes("Applications", "Screened", "Interview", "Offer", "Hired")
			})
			if !hasText(texts, "Hired") || !hasText(texts, "Declined") {
				t.Errorf("small hiring%s: %v", sfx, texts)
			}
		}
	}
}

// The text on a fill is the one of the better contrast: dark on the
// mustard of the dark theme
func TestInkOnContrast(t *testing.T) {
	fills := []color.NRGBA{rgb(0xD4900A), rgb(0xE6A817), rgb(0xFFFFFF), rgb(0x000000), rgb(0x1E8E4E), rgb(0x808080)}
	for _, th := range []Theme{LightTheme(), DarkTheme()} {
		for i := range 10 {
			fills = append(fills, th.Series(i))
		}
	}
	for _, f := range fills {
		ink := inkOn(f)
		other := rgb(0xFFFFFF)
		if ink == other {
			other = rgb(0x161616)
		}
		if wcagContrast(f, ink) < wcagContrast(f, other) {
			t.Errorf("%v: %v has %.2f, %v %.2f", f, ink, wcagContrast(f, ink), other, wcagContrast(f, other))
		}
	}
	if inkOn(rgb(0xD4900A)) == rgb(0xFFFFFF) {
		t.Error("white on mustard")
	}
	if onFill(rgb(0xD4900A)) == rgb(0xFFFFFF) {
		t.Error("onFill: white on mustard")
	}
}

// A group's name comes before its children's: a treemap too small for
// "Photos" tells none of its folders' names either
func TestTreemapParentFirst(t *testing.T) {
	leaf := func(n string, v float64) *ChartNode { return &ChartNode{Name: n, Value: v} }
	group := func(n string, k ...*ChartNode) *ChartNode { return &ChartNode{Name: n, Children: k} }
	root := group("home",
		group("Photos",
			group("2022", leaf("Holiday", 8200), leaf("Family", 5300), leaf("Misc", 1200)),
			group("2023", leaf("Wedding", 12400), leaf("Trips", 7100), leaf("Phone", 3900)),
			group("2024", leaf("Phone", 9800), leaf("Camera", 6400), leaf("Scans", 900))),
		group("Videos", leaf("Movies", 21000), leaf("Screen recordings", 3400), leaf("Edits", 6100)),
		group("Music", leaf("Lossless", 15600), leaf("MP3", 4800), leaf("Podcasts", 2100)),
		leaf("Downloads", 9100),
	)
	for _, w := range []int{200, 240, 280, 320, 380, 460, 600} {
		for _, h := range []int{200, 300, 420} {
			var ch Chart
			texts := renderChart(t, fmt.Sprintf("parent-%dx%d", w, h), w, h, false, &ch, func(p *Plot) { p.Treemap("", root) })
			photos := slices.ContainsFunc(texts, func(d drawnText) bool { return strings.HasPrefix(d.s, "Phot") })
			for _, y := range []string{"2022", "2023", "2024"} {
				if hasText(texts, y) && !photos {
					t.Errorf("%dx%d: %q without Photos: %v", w, h, y, texts)
				}
			}
		}
	}
}

// A chord diagram takes the room it has: at a small size its circle is not
// tiny and its names are there
func TestChordSize(t *testing.T) {
	regions := []string{"North", "South", "East", "West", "Capital", "Abroad"}
	moves := [][]float64{
		{0, 12, 4, 6, 18, 3}, {9, 0, 7, 5, 22, 4}, {3, 6, 0, 2, 11, 2},
		{5, 4, 3, 0, 14, 6}, {14, 19, 9, 12, 0, 16}, {2, 3, 1, 4, 21, 0},
	}
	for _, sz := range [][2]int{{250, 170}, {480, 300}} {
		var ch Chart
		texts := renderChart(t, fmt.Sprintf("chord-%dx%d", sz[0], sz[1]), sz[0], sz[1], false, &ch, func(p *Plot) { p.Chord("Moves", moves).Nodes(regions...) })
		for _, r := range regions {
			if !hasText(texts, r) {
				t.Errorf("%v: no %q in %v", sz, r, texts)
			}
		}
	}
}

// A funnel tells the shares on all its stages or on none
func TestFunnelShares(t *testing.T) {
	for _, sz := range [][2]int{{250, 170}, {300, 200}, {480, 300}} {
		for _, pyr := range []bool{false, true} {
			var ch Chart
			texts := renderChart(t, fmt.Sprintf("funnel-%dx%d-%v", sz[0], sz[1], pyr), sz[0], sz[1], false, &ch, func(p *Plot) {
				s := p.Funnel([]string{"Landing", "Sign-up form", "Confirmed email", "First project", "Paid plan", "Annual plan"}, []float64{12000, 4100, 3300, 1450, 310, 85})
				if pyr {
					s.Pyramid()
				}
			})
			with, without := 0, 0
			for _, d := range texts {
				switch {
				case d.s == "" || !strings.ContainsAny(d.s[:1], "0123456789"):
				case strings.Contains(d.s, "  "): // a value and its share
					with++
				case strings.HasSuffix(d.s, "%"): // the share of the one before
				case d.s != "12,000" || pyr: // the first stage of a funnel has none
					without++
				}
			}
			if with > 0 && without > 0 {
				t.Errorf("%v %v: shares on %d stages, not on %d: %v", sz, pyr, with, without, texts)
			}
		}
	}
}
