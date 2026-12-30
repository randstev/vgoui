package ui

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The charts of a tree: a treemap, a sunburst, an icicle. They share the
// data (ChartNode), the colours and the drill-down.

// ChartNode is a node of a tree for a Treemap, a Sunburst, an Icicle: a
// leaf has its Value, a group the sum of its Children's
//
//	root := &ui.ChartNode{Name: "Disk", Children: []*ui.ChartNode{
//		{Name: "Photos", Value: 120},
//		{Name: "Code", Children: []*ui.ChartNode{{Name: "go", Value: 30}, {Name: "js", Value: 12}}},
//	}}
type ChartNode struct {
	Name     string
	Value    float64 // a leaf's size; a group's is that of its children. NaN or below 0: none
	Children []*ChartNode
	Color    color.NRGBA // its own colour, and its children's; zero: its group's
	Heat     float64     // a second value for the colours, with Series.ByHeat: a change, a score
}

// Total is the node's value as the charts take it: a leaf's own, a group's
// the sum of its children's
func (n *ChartNode) Total() float64 {
	t := buildTree(n, nil)
	if t.root == nil {
		return 0
	}
	return t.root.v
}

// Find is the node at the path of names under n; nil: none
func (n *ChartNode) Find(path ...string) *ChartNode {
	for _, name := range path {
		if n == nil {
			return nil
		}
		var next *ChartNode
		for _, c := range n.Children {
			if c != nil && c.Name == name {
				next = c
				break
			}
		}
		n = next
	}
	return n
}

// DrillPath is the path of names from the root to the node a Treemap, a
// Sunburst, an Icicle shows; nil: the whole tree
func (ch *Chart) DrillPath() []string {
	out := slices.Clone(ch.drill)
	for i, k := range out {
		out[i] = keyName(k)
	}
	return out
}

// DrillTo shows the node at the path of names under the root (none: the
// whole tree), as a click on a group does with DrillDown. Of siblings of
// one name, a name is the first of them.
func (ch *Chart) DrillTo(path ...string) { ch.drill = slices.Clone(path) }

// The drill path keeps keys: the name of a node, and of a second, third...
// sibling of the same name, the name, a zero byte and its number (1, 2...)

// nodeKey is the key of the occ-th sibling (from 0) of a name
func nodeKey(name string, occ int) string {
	if occ == 0 {
		return name
	}
	return name + "\x00" + strconv.Itoa(occ)
}

// keyName is the name of a key
func keyName(k string) string {
	if i := strings.IndexByte(k, 0); i >= 0 {
		return k[:i]
	}
	return k
}

const (
	treeMap uint8 = iota
	treeSun
	treeIcicle
)

// treeData is what a series of a tree keeps
type treeData struct {
	root    *ChartNode
	kind    uint8
	levels  int
	drill   bool
	heat    bool
	heatFmt func(v float64) string
}

func (p *Plot) tree(name string, root *ChartNode, kind uint8) *Series {
	s := &Series{kind: sOwn, name: name}
	s.own = &seriesOwn{area: drawTree, legend: treeLegend, data: &treeData{root: root, kind: kind}}
	return p.add(s)
}

// Treemap shows a tree as rectangles in rectangles, each as large as its
// value: what fills a disk, where a budget goes. A group has its name above
// its children; Chart.Y.Format writes the values.
func (p *Plot) Treemap(name string, root *ChartNode) *Series { return p.tree(name, root, treeMap) }

// Sunburst shows a tree as rings about its root, a ring for each level
func (p *Plot) Sunburst(name string, root *ChartNode) *Series { return p.tree(name, root, treeSun) }

// Icicle shows a tree as columns from the root at the left, each node as
// high as its value
func (p *Plot) Icicle(name string, root *ChartNode) *Series { return p.tree(name, root, treeIcicle) }

func (s *Series) treeData() *treeData {
	if s.own != nil {
		if td, ok := s.ownData().(*treeData); ok {
			return td
		}
	}
	return nil
}

// Levels shows n levels of a tree at once (0: all); a group below them is
// shown whole, to drill into
func (s *Series) Levels(n int) *Series {
	if td := s.treeData(); td != nil {
		td.levels = max(0, n)
	}
	return s
}

// DrillDown makes a click on a group show only that group, with the path
// above it to go back (and the middle of a sunburst); see Chart.DrillTo
func (s *Series) DrillDown() *Series {
	if td := s.treeData(); td != nil {
		td.drill = true
	}
	return s
}

// ByHeat colours the nodes of a tree by their Heat, not by their group: red
// below 0 and green above (a market's map), or light to dark when none is
// below 0. format writes the heat on the tiles and in the tooltip; nil: as
// a number.
func (s *Series) ByHeat(format func(v float64) string) *Series {
	if td := s.treeData(); td != nil {
		td.heat, td.heatFmt = true, format
	}
	return s
}

// --- The tree as the charts take it -----------------------------------------------------

// tnode is a node of a tree as it is drawn
type tnode struct {
	n      *ChartNode
	key    string  // its name, told from its siblings of the same name (nodeKey)
	v      float64 // its value, NaN and less than 0 as 0
	id     int     // its place in the tree in pre-order: the root 0
	depth  int
	top    int     // the place of its group among the root's children: its colour
	rank   float64 // among its siblings: 0 the largest .. 1 the smallest
	parent *tnode
	kids   []*tnode // the largest first
}

type ntree struct {
	root     *tnode
	all      []*tnode // by id
	maxDepth int
}

const (
	treeMaxDepth = 400     // deeper is shown as leaves
	treeMaxNodes = 1 << 18 // a graph that shares nodes may be far larger as a tree
)

// buildTree takes a tree of ChartNodes: a node that is its own ancestor is
// left out, and so are the root's children of the hidden names
func buildTree(root *ChartNode, hidden map[string]bool) *ntree {
	t := &ntree{}
	on := map[*ChartNode]bool{} // the nodes on the way down
	var walk func(n *ChartNode, parent *tnode, depth, top int) *tnode
	walk = func(n *ChartNode, parent *tnode, depth, top int) *tnode {
		tn := &tnode{n: n, id: len(t.all), depth: depth, top: top, parent: parent}
		t.all = append(t.all, tn)
		t.maxDepth = max(t.maxDepth, depth)
		if depth < treeMaxDepth {
			on[n] = true
			var seen map[string]int // the siblings of each name so far
			for i, c := range n.Children {
				if c == nil || on[c] || len(t.all) >= treeMaxNodes || depth == 0 && hidden[c.Name] {
					continue
				}
				tp := top
				if depth == 0 {
					tp = i
				}
				if seen == nil {
					seen = map[string]int{}
				}
				occ := seen[c.Name]
				seen[c.Name]++
				k := walk(c, tn, depth+1, tp)
				k.key = nodeKey(c.Name, occ)
				tn.kids = append(tn.kids, k)
			}
			delete(on, n)
		}
		if len(tn.kids) > 0 || len(n.Children) > 0 {
			for _, k := range tn.kids {
				tn.v += k.v
			}
		} else if n.Value > 0 && !math.IsInf(n.Value, 1) {
			tn.v = n.Value
		}
		if math.IsInf(tn.v, 0) || math.IsNaN(tn.v) {
			tn.v = 0
		}
		slices.SortStableFunc(tn.kids, func(a, b *tnode) int {
			switch {
			case a.v > b.v:
				return -1
			case a.v < b.v:
				return 1
			}
			return 0
		})
		for i, k := range tn.kids {
			if len(tn.kids) > 1 {
				k.rank = float64(i) / float64(len(tn.kids)-1)
			}
		}
		return tn
	}
	if root != nil {
		t.root = walk(root, nil, 0, 0)
	}
	return t
}

// find is the node at the path of keys, or the deepest of it there is
func (t *ntree) find(path []string) *tnode {
	n := t.root
	for _, key := range path {
		var next *tnode
		for _, k := range n.kids {
			if k.key == key {
				next = k
				break
			}
		}
		if next == nil || len(next.kids) == 0 {
			break
		}
		n = next
	}
	return n
}

// path is the names from the root down to n
func (n *tnode) path() []string {
	var out []string
	for ; n != nil && n.parent != nil; n = n.parent {
		out = append(out, n.n.Name)
	}
	slices.Reverse(out)
	return out
}

// keys is the keys from the root down to n: its drill path
func (n *tnode) keys() []string {
	var out []string
	for ; n != nil && n.parent != nil; n = n.parent {
		out = append(out, n.key)
	}
	slices.Reverse(out)
	return out
}

// under tells whether n is a or below it
func (n *tnode) under(a *tnode) bool {
	for ; n != nil; n = n.parent {
		if n == a {
			return true
		}
	}
	return false
}

// height is the number of levels below n, at most lim
func (n *tnode) height(lim int) int {
	if lim <= 0 {
		return 0
	}
	h := 0
	for _, k := range n.kids {
		if k.v > 0 {
			h = max(h, 1+k.height(lim-1))
		}
	}
	return h
}

// --- Squares ---------------------------------------------------------------------------

// squarify lays out the values, the largest first, in r: rectangles as near
// to squares as they come (Bruls, Huizing, van Wijk), each as large as its
// value, together r. A value of 0 has an empty rectangle.
func squarify(vals []float64, r rectF) []rectF {
	out := make([]rectF, len(vals))
	total := 0.0
	for _, v := range vals {
		if v > 0 {
			total += v
		}
	}
	for i := range out {
		out[i] = rectF{r.x0, r.y0, r.x0, r.y0}
	}
	if !(total > 0) || r.x1 <= r.x0 || r.y1 <= r.y0 {
		return out
	}
	scale := (r.x1 - r.x0) * (r.y1 - r.y0) / total
	left := total
	i := 0
	for i < len(vals) && left > 0 {
		w, h := r.x1-r.x0, r.y1-r.y0
		side := math.Min(w, h)
		// the row grows while its worst ratio gets better
		j, sum, worst := i, 0.0, math.Inf(1)
		amax, amin := 0.0, math.Inf(1)
		for j < len(vals) {
			a := math.Max(vals[j], 0) * scale
			if a <= 0 {
				break
			}
			s, mx, mn := sum+a, math.Max(amax, a), math.Min(amin, a)
			wr := math.Max(side*side*mx/(s*s), s*s/(side*side*mn))
			if wr > worst {
				break
			}
			sum, worst, amax, amin = s, wr, mx, mn
			j++
		}
		if j == i { // only zeros are left
			break
		}
		last := true
		for k := j; k < len(vals); k++ {
			if vals[k] > 0 {
				last = false
			}
		}
		if w >= h { // a column at the left
			t := sum / h
			if last {
				t = w
			}
			y := r.y0
			for k := i; k < j; k++ {
				y1 := y + math.Max(vals[k], 0)*scale/t
				if k == j-1 {
					y1 = r.y1
				}
				out[k] = rectF{r.x0, y, math.Min(r.x0+t, r.x1), y1}
				y = y1
			}
			r.x0 = math.Min(r.x0+t, r.x1)
		} else { // a row at the top
			t := sum / w
			if last {
				t = h
			}
			x := r.x0
			for k := i; k < j; k++ {
				x1 := x + math.Max(vals[k], 0)*scale/t
				if k == j-1 {
					x1 = r.x1
				}
				out[k] = rectF{x, r.y0, x1, math.Min(r.y0+t, r.y1)}
				x = x1
			}
			r.y0 = math.Min(r.y0+t, r.y1)
		}
		for k := i; k < j; k++ {
			left -= math.Max(vals[k], 0)
		}
		i = j
	}
	for k := i; k < len(out); k++ {
		out[k] = rectF{r.x0, r.y0, r.x0, r.y0}
	}
	return out
}

// --- Colours and texts -------------------------------------------------------------------

// inkOn is a text's colour on a fill: nearly black or white, the one of
// the better contrast (WCAG's ratio of relative luminances)
func inkOn(fill color.NRGBA) color.NRGBA {
	return betterInk(fill, rgb(0x161616), rgb(0xFFFFFF))
}

// wcagLum is the relative luminance of a colour (WCAG 2): 0 black .. 1 white
func wcagLum(c color.NRGBA) float64 {
	lin := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// wcagContrast is WCAG's contrast ratio of two colours: 1 .. 21
func wcagContrast(a, b color.NRGBA) float64 {
	la, lb := wcagLum(a), wcagLum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// betterInk is of the two colours of a text the one that stands out more on
// the fill
func betterInk(fill, dark, light color.NRGBA) color.NRGBA {
	if wcagContrast(fill, dark) > wcagContrast(fill, light) {
		return dark
	}
	return light
}

// diverging is the colour of f -1..1: red, a grey at 0, green
func diverging(f float64, dark bool) color.NRGBA {
	mid, neg, pos := rgb(0xB4B9C2), rgb(0xD12F2F), rgb(0x1E8E4E)
	if dark {
		mid, neg, pos = rgb(0x464C58), rgb(0xE5484D), rgb(0x2FA866)
	}
	if math.IsNaN(f) {
		return mid
	}
	f = math.Max(-1, math.Min(1, f))
	k := math.Pow(math.Abs(f), 0.6)
	if f < 0 {
		return mixColor(mid, neg, k)
	}
	return mixColor(mid, pos, k)
}

// pctText writes a share 0..1 as a percent
func pctText(f float64) string {
	switch {
	case !(f > 0):
		return "0%"
	case f < 0.001:
		return "<0.1%"
	case f >= 0.995:
		return strconv.FormatFloat(f*100, 'f', 0, 64) + "%"
	}
	return strconv.FormatFloat(f*100, 'f', 1, 64) + "%"
}

// elided cuts s to the width w with an ellipsis; "" when not even a few
// letters fit
func (d *chartDraw) elided(s string, w float64, style FontStyle, size float64) string {
	if s == "" || w < 8 {
		return ""
	}
	out := d.p.c.elide(s, int(w), fontSpec{style, size})
	if out != s && (out == "…" || len([]rune(out)) < 5) { // "Abc…" tells little
		return ""
	}
	return out
}

// pathText writes the names of a path, without its first ones when it is
// too long for w
func (d *chartDraw) pathText(names []string, w float64) string {
	s := strings.Join(names, " / ")
	for k := 1; k < len(names)-1 && d.measure(s, 0) > w; k++ {
		s = "… / " + strings.Join(names[k:], " / ")
	}
	if d.measure(s, 0) > w {
		s = d.p.c.elide(s, int(w), fontSpec{0, d.fs})
	}
	return s
}

// treeDraw is what the three kinds share while one is drawn
type treeDraw struct {
	*chartDraw
	s        *Series
	td       *treeData
	t        *ntree
	view     *tnode // the node shown: the root or where the user drilled
	hov      *tnode // under the pointer, nil
	hlo, hhi float64
}

func (q *treeDraw) color(n *tnode) color.NRGBA {
	if q.td.heat {
		v := n.n.Heat
		if len(n.kids) > 0 { // a group: the mean of its leaves by their values
			v = q.meanHeat(n)
		}
		if q.hlo < 0 {
			ext := math.Max(-q.hlo, q.hhi)
			if ext == 0 {
				return diverging(0, q.p.Theme().Dark)
			}
			return diverging(v/ext, q.p.Theme().Dark)
		}
		if q.hhi > q.hlo {
			return sequential(0.15+0.85*(v-q.hlo)/(q.hhi-q.hlo), q.p.Theme().Dark)
		}
		return sequential(0.6, q.p.Theme().Dark)
	}
	base, from := q.series(n.top), 1
	if q.s.col.A != 0 {
		base = q.s.col
	}
	for a := n; a != nil && a.depth > 0; a = a.parent {
		if a.n.Color.A != 0 {
			base, from = a.n.Color, a.depth
			break
		}
	}
	k := 0.13*float64(n.depth-from) + 0.22*n.rank
	return mixed(q.surf, base, math.Min(k, 0.55))
}

func (q *treeDraw) meanHeat(n *tnode) float64 {
	sum, w := 0.0, 0.0
	var walk func(n *tnode)
	walk = func(n *tnode) {
		if len(n.kids) == 0 {
			if h := n.n.Heat; !math.IsNaN(h) && !math.IsInf(h, 0) && n.v > 0 {
				sum, w = sum+h*n.v, w+n.v
			}
			return
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(n)
	if w == 0 {
		return math.NaN()
	}
	return sum / w
}

func (q *treeDraw) heatText(v float64) string {
	if q.td.heatFmt != nil {
		return q.td.heatFmt(v)
	}
	s := valueText(nil, v)
	if v > 0 {
		s = "+" + s
	}
	return s
}

// valueOf is what a tile says under its name: its value, or its heat
func (q *treeDraw) valueOf(n *tnode) string {
	if q.td.heat && len(n.kids) == 0 {
		return q.heatText(n.n.Heat)
	}
	return valueText(&q.ch.Y, n.v)
}

// hit is the tooltip of a node, and the drill into it on a click
func (q *treeDraw) hit(n *tnode, col color.NRGBA) chartHit {
	names := n.path()
	if q.t.root.n.Name != "" {
		names = append([]string{q.t.root.n.Name}, names...)
	}
	text := valueText(&q.ch.Y, n.v)
	if q.view.v > 0 && n != q.view {
		text += "  (" + pctText(n.v/q.view.v) + ")"
	}
	if q.td.heat && len(n.kids) == 0 {
		text += "  " + q.heatText(n.n.Heat)
	}
	h := chartHit{series: q.s.name, index: n.id, text: text, head: q.pathText(names, math.Min(q.w*0.7, 420)), col: col, node: n.n}
	if q.td.drill {
		switch {
		case n == q.view && n.parent != nil:
			up := n.parent.keys()
			h.act = func() { q.ch.drill = up }
		case n != q.view && len(n.kids) > 0:
			to := n.keys()
			h.act = func() { q.ch.drill = to }
		}
	}
	return h
}

// crumbs draws the path to the node shown, each name a way back; it gives
// the top of what is left
func (q *treeDraw) crumbs(left, top, right float64) float64 {
	if q.view == q.t.root {
		return top
	}
	type crumb struct {
		name string
		to   []string
	}
	root := q.t.root.n.Name
	if root == "" {
		root = "All"
	}
	all := []crumb{{root, nil}}
	names, keys := q.view.path(), q.view.keys()
	for i, name := range names {
		all = append(all, crumb{name, keys[:i+1]})
	}
	sep := "  ›  "
	sw := q.measure(sep, 0)
	width := func(cs []crumb) float64 {
		w := 0.0
		for i, c := range cs {
			w += q.measure(c.name, Bold)
			if i > 0 {
				w += sw
			}
		}
		return w
	}
	shown := all
	for len(shown) > 2 && width(shown) > right-left { // the first, …, the last ones
		shown = append([]crumb{all[0], {"…", nil}}, shown[3:]...)
		if shown[1].name == "…" && len(shown) > 2 && shown[2].name == "…" {
			shown = append(shown[:1], shown[2:]...)
		}
	}
	x := left
	for i, c := range shown {
		if i > 0 {
			x += q.text(x, top, sep, q.dim, 0)
		}
		name := q.elided(c.name, right-x, Bold, q.fs)
		if name == "" {
			break
		}
		if i == len(shown)-1 {
			q.text(x, top, name, q.ink, Bold)
			break
		}
		col := q.p.Theme().Accent
		if c.name == "…" {
			col = q.dim
		}
		w := q.text(x, top, name, col, 0)
		if c.name != "…" {
			to := c.to
			q.hits = append(q.hits, chartHit{index: -1, rect: true, x0: x, y0: top, x1: x + w, y1: top + q.lh, act: func() { q.ch.drill = to }})
		}
		x += w
	}
	return top + q.lh + 8
}

// drawTree draws a tree of any of the three kinds over the whole plot
func drawTree(d *chartDraw, s *Series, left, top, right, bottom float64) {
	td := s.treeData()
	q := &treeDraw{chartDraw: d, s: s, td: td, t: buildTree(td.root, d.ch.hidden)}
	if q.t.root == nil || !(q.t.root.v > 0) {
		return
	}
	q.view = q.t.find(d.ch.drill)
	if st := d.st; st.hover >= 0 && st.hover < len(st.hits) {
		if h := st.hits[st.hover]; h.node != nil && h.series == s.name && h.index < len(q.t.all) {
			q.hov = q.t.all[h.index]
		}
	}
	if td.heat {
		q.hlo, q.hhi = math.Inf(1), math.Inf(-1)
		for _, n := range q.t.all {
			if h := n.n.Heat; len(n.kids) == 0 && !math.IsNaN(h) && !math.IsInf(h, 0) && n.under(q.view) {
				q.hlo, q.hhi = math.Min(q.hlo, h), math.Max(q.hhi, h)
			}
		}
		if math.IsInf(q.hlo, 1) {
			q.hlo, q.hhi = 0, 0
		}
	}
	top = q.crumbs(left, top, right)
	if right-left < 20 || bottom-top < 20 {
		return
	}
	switch td.kind {
	case treeSun:
		q.sunburst(left, top, right, bottom)
	case treeIcicle:
		q.icicle(left, top, right, bottom)
	default:
		q.treemap(left, top, right, bottom)
	}
}

func treeLegend(d *chartDraw, s *Series) []legendEntry {
	td := s.treeData()
	if d.ch.Legend == LegendAuto || d.ch.Legend == LegendNone || td.heat || td.root == nil {
		return []legendEntry{}
	}
	var out []legendEntry
	for i, c := range td.root.Children {
		if c == nil {
			continue
		}
		col := d.series(i)
		if c.Color.A != 0 {
			col = c.Color
		}
		out = append(out, legendEntry{name: c.Name, col: col, shown: !d.ch.hidden[c.Name]})
	}
	return out
}

// --- The treemap -------------------------------------------------------------------------

func (q *treeDraw) treemap(left, top, right, bottom float64) {
	var hovR rectF
	hovOn := false
	// quiet: the group above has no room for its name, so its children
	// tell none of theirs: a group's name comes before its children's
	var lay func(n *tnode, r rectF, rel int, quiet bool)
	lay = func(n *tnode, r rectF, rel int, quiet bool) {
		in := rectF{r.x0 + 1, r.y0 + 1, r.x1 - 1, r.y1 - 1}
		w, h := in.x1-in.x0, in.y1-in.y0
		if w < 1 || h < 1 || !(n.v > 0) {
			return
		}
		col := q.color(n)
		hit := q.hit(n, col)
		hit.rect, hit.x0, hit.y0, hit.x1, hit.y1 = true, in.x0, in.y0, in.x1, in.y1
		q.hits = append(q.hits, hit)
		if n == q.hov {
			hovR, hovOn = in, true
		}
		radius := 0.0
		if w > 10 && h > 10 {
			radius = 2
		}
		// a group opens when there is room for its name above its children
		hh := q.lh + 4
		open := len(n.kids) > 0 && (q.td.levels == 0 || rel < q.td.levels) && h > 2.5*hh && w > 40
		if !open {
			q.p.Rect(in.x0, in.y0, w, h, radius, col)
			if !quiet {
				q.tileLabel(n, in, col)
			}
			return
		}
		// a group: its name above, its children below
		{
			q.p.Rect(in.x0+1, in.y0+1, w-2, hh, radius, col)
			tc := inkOn(col)
			x, room := in.x0+6, w-12
			name := ""
			if !quiet {
				name = q.elided(n.n.Name, room, Bold, q.fs)
			}
			quiet = name == ""
			if name != "" {
				nw := q.text(x, in.y0+3, name, tc, Bold)
				vt := q.valueOf(n)
				if vw := q.measure(vt, 0); name == n.n.Name && nw+10+vw <= room {
					q.text(in.x1-6-vw, in.y0+3, vt, mixed(tc, col, 0.75), 0)
				}
			}
		}
		area := rectF{in.x0, in.y0 + 1 + hh, in.x1, in.y1}
		vals := make([]float64, len(n.kids))
		for i, k := range n.kids {
			vals[i] = k.v
		}
		for i, rr := range squarify(vals, area) {
			lay(n.kids[i], rr, rel+1, quiet)
		}
	}
	if len(q.view.kids) == 0 {
		lay(q.view, rectF{left - 1, top - 1, right + 1, bottom + 1}, 1, false)
	} else {
		vals := make([]float64, len(q.view.kids))
		for i, k := range q.view.kids {
			vals[i] = k.v
		}
		for i, r := range squarify(vals, rectF{left - 1, top - 1, right + 1, bottom + 1}) {
			lay(q.view.kids[i], r, 1, false)
		}
	}
	if hovOn {
		q.p.StrokeRect(hovR.x0, hovR.y0, hovR.x1-hovR.x0, hovR.y1-hovR.y0, 2, -2, q.ink)
	}
}

// tileLabel writes a tile's name, and its value under it when there is room
func (q *treeDraw) tileLabel(n *tnode, r rectF, col color.NRGBA) {
	const pad = 5.0
	w, h := r.x1-r.x0-2*pad, r.y1-r.y0
	if w < 16 || h < q.lh+4 {
		return
	}
	name := q.elided(n.n.Name, w, 0, q.fs)
	if name == "" {
		return
	}
	tc := inkOn(col)
	q.text(r.x0+pad, r.y0+3, name, tc, 0)
	if h >= 2*q.lh+8 {
		vt := q.valueOf(n)
		if q.measure(vt, 0) <= w {
			q.text(r.x0+pad, r.y0+3+q.lh, vt, mixed(tc, col, 0.78), 0)
		}
	}
}

// --- The sunburst ------------------------------------------------------------------------

func (q *treeDraw) sunburst(left, top, right, bottom float64) {
	p := q.p
	cx, cy := (left+right)/2, (top+bottom)/2
	R := math.Min(right-left, bottom-top)/2 - 2
	if R < 20 {
		return
	}
	lim := q.td.levels
	if lim == 0 {
		lim = treeMaxDepth
	}
	levels := max(1, q.view.height(min(lim, int((R*0.7)/10)))) // rings of 10 px at least: deeper by a drill
	hole := R * 0.3
	if levels == 1 {
		hole = R * 0.45
	}
	ring := (R - hole) / float64(levels)
	sweep := 2 * math.Pi * q.prog
	type label struct {
		n              *tnode
		a0, a1, r0, r1 float64
		col            color.NRGBA
	}
	var labels []label
	var walk func(n *tnode, a0, a1 float64, rel int)
	walk = func(n *tnode, a0, a1 float64, rel int) {
		if rel > levels || !(n.v > 0) {
			return
		}
		a := a0
		for _, k := range n.kids {
			da := k.v / n.v * (a1 - a0)
			if !(k.v > 0) {
				continue
			}
			r0, r1 := hole+float64(rel-1)*ring, hole+float64(rel)*ring
			col := q.color(k)
			if q.hov != nil && !q.hov.under(k) && !k.under(q.hov) {
				col = mixed(q.surf, col, 0.55)
			}
			if da*r1 >= 0.4 {
				var t Path
				t.Arc(cx, cy, r1, a, a+da)
				t.Arc(cx, cy, r0, a+da, a)
				t.Close()
				p.Fill(&t, col)
				if da*(r0+r1)/2 > 3 {
					p.Stroke(&t, Stroke{Width: -1.5}, q.surf)
				}
				hit := q.hit(k, q.color(k))
				hit.slice, hit.cx, hit.cy, hit.r0, hit.r1, hit.a0, hit.a1 = true, cx, cy, r0, r1, a, a+da
				q.hits = append(q.hits, hit)
				labels = append(labels, label{k, a, a + da, r0, r1, col})
				walk(k, a, a+da, rel+1)
			}
			a += da
		}
	}
	walk(q.view, -math.Pi/2, -math.Pi/2+sweep, 1)
	if q.prog >= 1 {
		for _, l := range labels {
			q.ringLabel(l.n, cx, cy, l.a0, l.a1, l.r0, l.r1, l.col)
		}
	}
	// the middle: the node shown and its total, a way up
	if q.view != q.t.root {
		p.Circle(cx, cy, hole-1.5, mixed(q.surf, q.color(q.view), 0.75))
	}
	hit := q.hit(q.view, q.color(q.view))
	hit.slice, hit.cx, hit.cy, hit.r0, hit.r1, hit.a0, hit.a1 = true, cx, cy, 0, hole-6, -math.Pi/2, 3*math.Pi/2
	q.hits = append(q.hits, hit)
	total := valueText(&q.ch.Y, q.view.v)
	size := q.fs * 1.4
	tw, th := p.MeasureText(total, Bold, size)
	if tw > 2*hole-12 {
		size = q.fs
		tw, th = p.MeasureText(total, Bold, size)
	}
	if tw <= 2*hole-8 {
		name := q.view.n.Name
		ty := cy - th/2
		if name != "" && 2*hole > th+2*q.lh {
			if name = q.elided(name, 2*hole-16, 0, q.fs); name != "" {
				ty = cy - (th+q.lh)/2
				q.text(cx-q.measure(name, 0)/2, ty+th, name, q.dim, 0)
			}
		}
		p.TextStyle(cx-tw/2, ty, total, q.ink, Bold, size)
	}
}

// ringLabel writes the name of a part of a ring across it or along it, as
// it fits, or not at all
func (q *treeDraw) ringLabel(n *tnode, cx, cy, a0, a1, r0, r1 float64, col color.NRGBA) {
	name := n.n.Name
	if name == "" {
		return
	}
	mid, rm := (a0+a1)/2, (r0+r1)/2
	along := (a1 - a0) * rm // the room along the ring
	across := r1 - r0       // and across it
	inner := (a1 - a0) * r0 // the narrowest along
	tw := q.measure(name, 0)
	var txt string
	var rot float64
	// along the ring the text is straight, a tangent: its far corners must
	// stay inside the outer circle
	if out := rm + q.lh*0.4; r1-1 > out { // the letters are lower than a line
		along = math.Min(along, 10+2*math.Sqrt((r1-1)*(r1-1)-out*out))
	} else {
		along = 0
	}
	switch {
	case across >= q.lh+4 && along-10 >= math.Min(tw, 50):
		if txt = q.elided(name, along-10, 0, q.fs); txt != "" { // along the ring
			rot = mid + math.Pi/2
			if math.Sin(mid) > 0 {
				rot = mid - math.Pi/2
			}
		}
	}
	if txt == "" || txt != name && inner >= q.lh+2 && across-10 >= tw {
		if inner >= q.lh+2 { // across the ring
			if t := q.elided(name, across-10, 0, q.fs); t != "" {
				txt, rot = t, mid
				if math.Cos(mid) < 0 {
					rot = mid + math.Pi
				}
			}
		}
	}
	if txt == "" {
		return
	}
	w := q.measure(txt, 0)
	q.p.Save()
	q.p.Translate(cx+math.Cos(mid)*rm, cy+math.Sin(mid)*rm)
	q.p.Rotate(rot)
	q.p.TextStyle(-w/2, -q.lh/2, txt, inkOn(col), 0, q.fs)
	q.p.Restore()
}

// --- The icicle --------------------------------------------------------------------------

func (q *treeDraw) icicle(left, top, right, bottom float64) {
	lim := q.td.levels
	if lim == 0 {
		lim = treeMaxDepth
	}
	cols := 1 + max(1, q.view.height(min(lim, int((right-left)/36)))) // columns of 36 px at least
	// the root's column narrower: it tells only the total
	cw0 := math.Min((right-left+2)/float64(cols), math.Max(90, q.measure(q.view.n.Name, 0)+16))
	cw := (right - left + 2 - cw0) / float64(cols-1)
	var hovR rectF
	hovOn := false
	var lay func(n *tnode, y0, y1 float64, rel int)
	lay = func(n *tnode, y0, y1 float64, rel int) {
		x0, x1 := left-1, left-1+cw0
		if rel > 0 {
			x0 = left - 1 + cw0 + float64(rel-1)*cw
			x1 = x0 + cw
		}
		r := rectF{x0 + 1, y0 + 1, x1 - 1, y1 - 1}
		if r.y1-r.y0 >= 0.5 {
			col := q.color(n)
			if n == q.view {
				col = mixed(q.surf, col, 0.7)
				if q.view == q.t.root {
					col = mixed(q.ink, q.surf, 0.12)
				}
			}
			shown := col
			if q.hov != nil && !q.hov.under(n) && !n.under(q.hov) {
				shown = mixed(q.surf, col, 0.55)
			}
			radius := 0.0
			if r.y1-r.y0 > 8 {
				radius = 2
			}
			q.p.Rect(r.x0, r.y0, r.x1-r.x0, r.y1-r.y0, radius, shown)
			hit := q.hit(n, col)
			hit.rect, hit.x0, hit.y0, hit.x1, hit.y1 = true, r.x0, r.y0, r.x1, r.y1
			q.hits = append(q.hits, hit)
			if n == q.hov {
				hovR, hovOn = r, true
			}
			q.tileLabel(n, r, shown)
		}
		if rel+1 >= cols || !(n.v > 0) {
			return
		}
		y := y0
		for _, k := range n.kids {
			dy := k.v / n.v * (y1 - y0)
			if k.v > 0 {
				lay(k, y, y+dy, rel+1)
			}
			y += dy
		}
	}
	lay(q.view, top-1, bottom+1, 0)
	if hovOn {
		q.p.StrokeRect(hovR.x0, hovR.y0, hovR.x1-hovR.x0, hovR.y1-hovR.y0, 2, -2, q.ink)
	}
}
