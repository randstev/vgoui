package ui

import (
	"cmp"
	"image/color"
	"math"
	"slices"
	"strconv"
)

// The charts of flows: a sankey, a funnel (or a pyramid), a chord diagram

// Flow is a link of a Sankey diagram: Value goes from one node to another
type Flow struct {
	From, To string
	Value    float64
}

type sankeyData struct {
	flows []Flow
	names []string // the nodes first, in this order
}

// Sankey shows flows between nodes: the nodes in columns from the sources
// at the left, each as high as what goes through it, the flows as bands as
// wide as their values. A flow that closes a cycle is left out (the
// smallest of the cycle), as is one of 0, below 0 or NaN.
func (p *Plot) Sankey(name string, flows []Flow) *Series {
	s := &Series{kind: sOwn, name: name}
	s.own = &seriesOwn{area: drawSankey, legend: noLegend, data: &sankeyData{flows: flows}}
	return p.add(s)
}

// Nodes names the nodes of a Sankey or a Chord first, in this order,
// those without flows too
func (s *Series) Nodes(names ...string) *Series {
	if s.own != nil {
		switch d := s.ownData().(type) {
		case *sankeyData:
			d.names = names
		case *chordData:
			d.names = names
		}
	}
	return s
}

func noLegend(d *chartDraw, s *Series) []legendEntry { return []legendEntry{} }

// --- The sankey's layout -----------------------------------------------------------------

type skNode struct {
	name           string
	in, out        []int // its links
	col            int   // its column
	v              float64
	x0, y0, x1, y1 float64
}

type skLink struct {
	flow   int // its place in the flows
	src    int
	dst    int
	v      float64
	w      float64 // its width
	sy, ty float64 // its top at the source and at the target
}

type sankeyLayout struct {
	nodes []skNode
	links []skLink
	cols  int
}

func (n *skNode) mid() float64 { return (n.y0 + n.y1) / 2 }

// sankeyBackLinks are the links left out to break the cycles: only links
// within a strongly connected part can be on one; there the links are
// taken from the largest, and one that would close a cycle with those
// taken is left out, the smallest of that cycle (whatever the order given)
func sankeyBackLinks(nn int, links []skLink) []bool {
	back := make([]bool, len(links))
	out := make([][]int, nn) // the links out of each node
	in := make([][]int, nn)
	for i, k := range links {
		out[k.src] = append(out[k.src], i)
		in[k.dst] = append(in[k.dst], i)
	}
	// the strongly connected parts (Kosaraju): the order the nodes are done
	type frame struct{ n, next int }
	seen := make([]bool, nn)
	order := make([]int, 0, nn)
	var stack []frame
	for start := range nn {
		if seen[start] {
			continue
		}
		seen[start] = true
		stack = append(stack[:0], frame{start, 0})
		for len(stack) > 0 {
			f := &stack[len(stack)-1]
			if f.next == len(out[f.n]) {
				order = append(order, f.n)
				stack = stack[:len(stack)-1]
				continue
			}
			d := links[out[f.n][f.next]].dst
			f.next++
			if !seen[d] {
				seen[d] = true
				stack = append(stack, frame{d, 0})
			}
		}
	}
	comp := make([]int, nn)
	for i := range comp {
		comp[i] = -1
	}
	var todo []int
	nc := 0
	for k := len(order) - 1; k >= 0; k-- {
		if comp[order[k]] >= 0 {
			continue
		}
		comp[order[k]] = nc
		todo = append(todo[:0], order[k])
		for len(todo) > 0 {
			n := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			for _, li := range in[n] {
				if s := links[li].src; comp[s] < 0 {
					comp[s] = nc
					todo = append(todo, s)
				}
			}
		}
		nc++
	}
	var inner []int
	for i, k := range links {
		if comp[k.src] == comp[k.dst] {
			inner = append(inner, i)
		}
	}
	if len(inner) == 0 {
		return back
	}
	slices.SortStableFunc(inner, func(a, b int) int { return cmp.Compare(links[b].v, links[a].v) })
	// taken: the links kept so far, by node; mark: the nodes seen in a search
	taken := make([][]int, nn)
	mark := make([]int, nn)
	stamp := 0
	reaches := func(from, to int) bool {
		stamp++
		mark[from] = stamp
		todo = append(todo[:0], from)
		for len(todo) > 0 {
			n := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if n == to {
				return true
			}
			for _, d := range taken[n] {
				if mark[d] != stamp {
					mark[d] = stamp
					todo = append(todo, d)
				}
			}
		}
		return false
	}
	for _, li := range inner {
		k := links[li]
		if reaches(k.dst, k.src) {
			back[li] = true
			continue
		}
		taken[k.src] = append(taken[k.src], k.dst)
	}
	return back
}

// layoutSankey places the nodes and the links in the box
func layoutSankey(flows []Flow, names []string, x0, y0, x1, y1, nodeW, pad float64) *sankeyLayout {
	l := &sankeyLayout{}
	at := map[string]int{}
	node := func(name string) int {
		if i, ok := at[name]; ok {
			return i
		}
		at[name] = len(l.nodes)
		l.nodes = append(l.nodes, skNode{name: name})
		return len(l.nodes) - 1
	}
	for _, n := range names {
		node(n)
	}
	for i, f := range flows {
		if !(f.Value > 0) || math.IsInf(f.Value, 1) || f.From == f.To {
			continue
		}
		l.links = append(l.links, skLink{flow: i, src: node(f.From), dst: node(f.To), v: f.Value})
	}
	if len(l.nodes) == 0 {
		return l
	}
	// the links that close a cycle are left out: the smallest of each cycle
	back := sankeyBackLinks(len(l.nodes), l.links)
	kept := l.links[:0]
	for i, k := range l.links {
		if !back[i] {
			kept = append(kept, k)
		}
	}
	l.links = kept
	for i, k := range l.links {
		l.nodes[k.src].out = append(l.nodes[k.src].out, i)
		l.nodes[k.dst].in = append(l.nodes[k.dst].in, i)
	}
	// the columns: the longest way from a source; the ends at the right
	indeg := make([]int, len(l.nodes))
	for _, k := range l.links {
		indeg[k.dst]++
	}
	var queue []int
	for i := range l.nodes {
		if indeg[i] == 0 {
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, li := range l.nodes[n].out {
			d := l.links[li].dst
			l.nodes[d].col = max(l.nodes[d].col, l.nodes[n].col+1)
			if indeg[d]--; indeg[d] == 0 {
				queue = append(queue, d)
			}
		}
	}
	last := 0
	for _, n := range l.nodes {
		last = max(last, n.col)
	}
	for i := range l.nodes {
		n := &l.nodes[i]
		if len(n.out) == 0 && len(n.in) > 0 {
			n.col = last
		}
		sin, sout := 0.0, 0.0
		for _, li := range n.in {
			sin += l.links[li].v
		}
		for _, li := range n.out {
			sout += l.links[li].v
		}
		n.v = math.Max(sin, sout)
	}
	l.cols = last + 1
	cols := make([][]int, l.cols)
	for i, n := range l.nodes {
		cols[n.col] = append(cols[n.col], i)
	}
	// the scale: the fullest column fills the height
	h := y1 - y0
	most := 1
	for _, c := range cols {
		most = max(most, len(c))
	}
	if most > 1 {
		pad = math.Min(pad, h*0.4/float64(most-1))
	}
	ky := math.Inf(1)
	for _, c := range cols {
		sum := 0.0
		for _, i := range c {
			sum += l.nodes[i].v
		}
		if sum > 0 {
			ky = math.Min(ky, (h-float64(len(c)-1)*pad)/sum)
		}
	}
	if math.IsInf(ky, 1) || ky < 0 {
		ky = 0
	}
	for i := range l.links {
		l.links[i].w = l.links[i].v * ky
	}
	step := 0.0
	if l.cols > 1 {
		step = (x1 - x0 - nodeW) / float64(l.cols-1)
	}
	for c, ns := range cols {
		y := y0
		x := x0 + float64(c)*step
		if l.cols == 1 {
			x = (x0 + x1 - nodeW) / 2
		}
		sum := 0.0
		for _, i := range ns {
			sum += l.nodes[i].v * ky
		}
		y += (h - sum - float64(len(ns)-1)*pad) / 2 // in the middle at first
		for _, i := range ns {
			n := &l.nodes[i]
			n.x0, n.x1 = x, x+nodeW
			n.y0, n.y1 = y, y+n.v*ky
			y = n.y1 + pad
		}
	}
	// the order: each node towards those it is linked to, then apart again
	settle := func(ns []int) {
		slices.SortStableFunc(ns, func(a, b int) int {
			switch ya, yb := l.nodes[a].y0, l.nodes[b].y0; {
			case ya < yb:
				return -1
			case ya > yb:
				return 1
			}
			return 0
		})
		y := y0
		for _, i := range ns {
			n := &l.nodes[i]
			if n.y0 < y {
				n.y1 += y - n.y0
				n.y0 = y
			}
			y = n.y1 + pad
		}
		y = y1
		for k := len(ns) - 1; k >= 0; k-- {
			n := &l.nodes[ns[k]]
			if n.y1 > y {
				n.y0 -= n.y1 - y
				n.y1 = y
			}
			y = n.y0 - pad
		}
	}
	alpha := 1.0
	for range 8 {
		for dir := 0; dir < 2; dir++ {
			for k := range cols {
				c := k
				if dir == 1 {
					c = len(cols) - 1 - k
				}
				for _, i := range cols[c] {
					n := &l.nodes[i]
					links, sum, wsum := n.in, 0.0, 0.0
					if dir == 1 {
						links = n.out
					}
					for _, li := range links {
						o := l.links[li].src
						if dir == 1 {
							o = l.links[li].dst
						}
						sum += l.nodes[o].mid() * l.links[li].v
						wsum += l.links[li].v
					}
					if wsum > 0 {
						dy := (sum/wsum - n.mid()) * alpha
						n.y0, n.y1 = n.y0+dy, n.y1+dy
					}
				}
				settle(cols[c])
			}
		}
		alpha *= 0.8
	}
	// where each link leaves and comes in: in the order of the other ends
	for i := range l.nodes {
		n := &l.nodes[i]
		byMid := func(other func(li int) int) func(a, b int) int {
			return func(a, b int) int {
				ma, mb := l.nodes[other(a)].mid(), l.nodes[other(b)].mid()
				switch {
				case ma < mb:
					return -1
				case ma > mb:
					return 1
				}
				return 0
			}
		}
		slices.SortStableFunc(n.out, byMid(func(li int) int { return l.links[li].dst }))
		slices.SortStableFunc(n.in, byMid(func(li int) int { return l.links[li].src }))
		y := n.y0
		for _, li := range n.out {
			l.links[li].sy = y
			y += l.links[li].w
		}
		y = n.y0
		for _, li := range n.in {
			l.links[li].ty = y
			y += l.links[li].w
		}
	}
	return l
}

// --- Drawing the sankey ------------------------------------------------------------------

func drawSankey(d *chartDraw, s *Series, left, top, right, bottom float64) {
	sd := s.ownData().(*sankeyData)
	p := d.p
	nodeW := math.Max(6, math.Min(14, (right-left)/60))
	l := layoutSankey(sd.flows, sd.names, left, top+2, right, bottom-2, nodeW, math.Max(8, d.lh*0.7))
	if len(l.nodes) == 0 {
		return
	}
	hovNode, hovLink := -1, -1
	if st := d.st; st.hover >= 0 && st.hover < len(st.hits) {
		if h := st.hits[st.hover]; h.series == s.name {
			if h.node != nil {
				for i, n := range l.nodes {
					if n.name == h.node.Name {
						hovNode = i
					}
				}
			} else {
				hovLink = h.index
			}
		}
	}
	colOf := func(i int) color.NRGBA {
		if s.col.A != 0 {
			return s.col
		}
		return d.series(i)
	}
	// the links, under the nodes
	base := uint8(90)
	if p.Theme().Dark {
		base = 110
	}
	for i, k := range l.links {
		src, dst := &l.nodes[k.src], &l.nodes[k.dst]
		col := colOf(k.src)
		lit := hovLink == k.flow || hovNode == k.src || hovNode == k.dst
		switch {
		case lit:
			col.A = 200
		case hovLink >= 0 || hovNode >= 0:
			col.A = base / 2
		default:
			col.A = base
		}
		sx, tx := src.x1, dst.x0
		xm := (sx + tx) / 2
		w := math.Max(k.w, 0.75)
		var t Path
		t.MoveTo(sx, k.sy)
		t.CubicTo(xm, k.sy, xm, k.ty, tx, k.ty)
		t.LineTo(tx, k.ty+w)
		t.CubicTo(xm, k.ty+w, xm, k.sy+w, sx, k.sy+w)
		t.Close()
		p.Fill(&t, col)
		text := valueText(&d.ch.Y, k.v)
		if src.v > 0 {
			text += "  (" + pctText(k.v/src.v) + " of " + src.name + ")"
		}
		hit := chartHit{series: s.name, index: k.flow, rect: true, text: text, head: src.name + " › " + dst.name, col: colOf(k.src)}
		const steps = 12
		bz := func(t, a, b float64) float64 { // the cubic from a to b, flat at both ends
			u := 1 - t
			return u*u*u*a + 3*u*u*t*a + 3*u*t*t*b + t*t*t*b
		}
		for j := range steps {
			ta, tb := float64(j)/steps, float64(j+1)/steps
			ya, yb := bz(ta, k.sy, k.ty), bz(tb, k.sy, k.ty)
			hit.x0, hit.x1 = bz(ta, sx, tx), bz(tb, sx, tx)
			hit.y0, hit.y1 = math.Min(ya, yb), math.Max(ya, yb)+w
			if j == 0 {
				hit.x0 = sx
			}
			d.hits = append(d.hits, hit)
		}
		_ = i
	}
	// the nodes and their names
	var placed []rectF // the names drawn, and the nodes: a name goes where it covers none
	for _, n := range l.nodes {
		placed = append(placed, rectF{n.x0, n.mid() - math.Max(n.y1-n.y0, 2)/2, n.x1, n.mid() + math.Max(n.y1-n.y0, 2)/2})
	}
	order := make([]int, len(l.nodes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { // the large ones keep their names first
		switch va, vb := l.nodes[a].v, l.nodes[b].v; {
		case va > vb:
			return -1
		case va < vb:
			return 1
		}
		return 0
	})
	step := right - left
	if l.cols > 1 {
		step = (right - left - nodeW) / float64(l.cols-1)
	}
	for i, n := range l.nodes {
		col := colOf(i)
		h := math.Max(n.y1-n.y0, 2)
		y0 := n.mid() - h/2
		p.Rect(n.x0, y0, nodeW, h, math.Min(2, nodeW/4), col)
		if hovNode == i {
			p.StrokeRect(n.x0-1, y0-1, nodeW+2, h+2, 2, -1.5, d.ink)
		}
		text := valueText(&d.ch.Y, n.v)
		d.hits = append(d.hits, chartHit{series: s.name, index: -1, rect: true, x0: n.x0 - 2, y0: y0 - 1, x1: n.x1 + 2, y1: y0 + h + 1,
			text: text, head: n.name, col: col, node: &ChartNode{Name: n.name, Value: n.v}})
	}
	// the names first, each where it covers no node and no other name: beside
	// its node, else moved up or down a little (a small node's name may stand
	// out of it), else with the names next to it moved apart; then the
	// values, where they fit after their names
	room := step - nodeW - 12
	if l.cols == 1 {
		room = (right-left-nodeW)/2 - 8
	}
	// placed by bands of the height of a line: what may cover a place is
	// looked for in its bands only
	bandH := math.Max(d.lh, 4)
	bands := map[int][]int{}
	bandOf := func(y float64) int { return int(math.Floor((y - top) / bandH)) }
	index := func(j int) {
		r := placed[j]
		for b := bandOf(r.y0); b <= bandOf(r.y1) && b-bandOf(r.y0) < 1<<12; b++ {
			bands[b] = append(bands[b], j)
		}
	}
	for j := range placed {
		index(j)
	}
	seen := make([]int, 0, len(placed))
	stamp := 0
	// near calls f with each placed j (once) that may be between y0 and y1
	near := func(y0, y1 float64, f func(j int) bool) {
		stamp++
		for len(seen) < len(placed) {
			seen = append(seen, 0)
		}
		for b := bandOf(y0); b <= bandOf(y1) && b-bandOf(y0) < 1<<12; b++ {
			for _, j := range bands[b] {
				if seen[j] != stamp {
					seen[j] = stamp
					if !f(j) {
						return
					}
				}
			}
		}
	}
	place := func(r rectF) int { // a new one
		placed = append(placed, r)
		index(len(placed) - 1)
		return len(placed) - 1
	}
	move := func(j int, r rectF) { // in its new bands too: a stale band is checked again
		placed[j] = r
		index(j)
	}
	overlaps := func(r rectF, skip func(j int) bool) bool {
		hit := false
		near(r.y0, r.y1, func(j int) bool {
			o := placed[j]
			if r.x0 < o.x1 && o.x0 < r.x1 && r.y0 < o.y1 && o.y0 < r.y1 && (skip == nil || !skip(j)) {
				hit = true
			}
			return !hit
		})
		return hit
	}
	// findY is the top nearest to want, within lo..hi, of a line of text
	// from x0 to x1 that covers nothing but what skip tells
	findY := func(x0, x1, want, lo, hi float64, skip func(j int) bool) (float64, bool) {
		lo, hi = math.Max(lo, top), math.Min(hi, bottom-d.lh)
		if hi < lo-1e-9 {
			return 0, false
		}
		cands := []float64{want, math.Max(lo, math.Min(want, hi))}
		near(lo-d.lh, hi+d.lh, func(j int) bool { // the others are out of lo..hi
			if o := placed[j]; o.x1 > x0 && x1 > o.x0 && (skip == nil || !skip(j)) {
				cands = append(cands, o.y1, o.y0-d.lh)
			}
			return true
		})
		slices.SortStableFunc(cands, func(a, b float64) int {
			da, db := math.Abs(a-want), math.Abs(b-want)
			switch {
			case da < db:
				return -1
			case da > db:
				return 1
			}
			return 0
		})
		for _, y := range cands {
			if y >= lo-1e-9 && y <= hi+1e-9 && !overlaps(rectF{x0, y, x1, y + d.lh}, skip) {
				return y, true
			}
		}
		return 0, false
	}
	type skLabel struct {
		node        int
		name        string
		x, y, w     float64
		want, reach float64 // where it would be, and how far it may move
		atRight     bool    // at the right of its node
		at          int     // its place in placed
		full        bool
	}
	var labels []skLabel
	sidesOf := func(n *skNode) []bool { // at the right, at the left
		switch {
		case n.col == 0:
			return []bool{true}
		case n.col == l.cols-1:
			return []bool{false}
		}
		return []bool{true, false}
	}
	xOf := func(n *skNode, atRight bool, w float64) float64 {
		if atRight {
			return n.x1 + 6
		}
		return n.x0 - 6 - w
	}
	var missed []skLabel
	// a column's side holds so many names at most, one under the other: the
	// smaller nodes of a full one are not tried
	most := int((bottom-top)/d.lh) + 1
	count := map[[2]int]int{} // by the column and the side (1: at the right)
	sideKey := func(n *skNode, atRight bool) [2]int {
		if atRight {
			return [2]int{n.col, 1}
		}
		return [2]int{n.col, 0}
	}
	full := func(n *skNode) bool {
		for _, atRight := range sidesOf(n) {
			if count[sideKey(n, atRight)] < most {
				return false
			}
		}
		return true
	}
	for _, i := range order {
		n := &l.nodes[i]
		if full(n) {
			continue
		}
		name := d.elided(n.name, room, 0, d.fs)
		if name == "" {
			continue
		}
		w := d.measure(name, 0)
		lb := skLabel{node: i, name: name, w: w, want: n.mid() - d.lh/2, reach: math.Max(n.y1-n.y0, 2)/2 + d.lh*1.25}
		best := math.Inf(1)
		for _, atRight := range sidesOf(n) {
			x := xOf(n, atRight, w)
			if x-3 < left-4 || x+w+3 > right+4 || count[sideKey(n, atRight)] >= most {
				continue
			}
			if y, ok := findY(x-3, x+w+3, lb.want, lb.want-lb.reach, lb.want+lb.reach, nil); ok && math.Abs(y-lb.want) < best-0.5 {
				best, lb.x, lb.y, lb.atRight = math.Abs(y-lb.want), x, y, atRight
			}
		}
		if math.IsInf(best, 1) {
			missed = append(missed, lb)
			continue
		}
		lb.at = place(rectF{lb.x - 3, lb.y, lb.x + w + 3, lb.y + d.lh})
		labels = append(labels, lb)
		count[sideKey(n, lb.atRight)]++
	}
	// a name with no room: the names of its column, on its side, stacked
	// anew with it, one under the other, as near as they come to their nodes
	for _, lb := range missed {
		n := &l.nodes[lb.node]
		for _, atRight := range sidesOf(n) {
			lb.atRight, lb.x = atRight, xOf(n, atRight, lb.w)
			if lb.x-3 < left-4 || lb.x+lb.w+3 > right+4 || count[sideKey(n, atRight)] >= most {
				continue
			}
			var group []int // labels' indices; -1 is lb
			in := map[int]bool{}
			for k, o := range labels {
				if o.atRight == atRight && l.nodes[o.node].col == n.col {
					group = append(group, k)
					in[o.at] = true
				}
			}
			group = append(group, -1)
			get := func(k int) *skLabel {
				if k < 0 {
					return &lb
				}
				return &labels[k]
			}
			slices.SortStableFunc(group, func(a, b int) int {
				switch wa, wb := get(a).want, get(b).want; {
				case wa < wb:
					return -1
				case wa > wb:
					return 1
				}
				return 0
			})
			ys := make([]float64, len(group))
			for k, g := range group {
				ys[k] = math.Max(top, math.Min(get(g).want, bottom-d.lh))
				if k > 0 {
					ys[k] = math.Max(ys[k], ys[k-1]+d.lh)
				}
			}
			for k := len(group) - 1; k >= 0; k-- {
				if k == len(group)-1 {
					ys[k] = math.Min(ys[k], bottom-d.lh)
				} else {
					ys[k] = math.Min(ys[k], ys[k+1]-d.lh)
				}
			}
			ok := len(ys) > 0 && ys[0] >= top-1e-9
			skip := func(j int) bool { return in[j] }
			for k, g := range group {
				o := get(g)
				if !ok {
					break
				}
				r := rectF{o.x - 3, ys[k], o.x + o.w + 3, ys[k] + d.lh}
				ok = math.Abs(ys[k]-o.want) <= o.reach+d.lh && !overlaps(r, skip)
			}
			if !ok {
				continue
			}
			for k, g := range group {
				o := get(g)
				o.y = ys[k]
				if g >= 0 {
					move(o.at, rectF{o.x - 3, o.y, o.x + o.w + 3, o.y + d.lh})
				}
			}
			lb.at = place(rectF{lb.x - 3, lb.y, lb.x + lb.w + 3, lb.y + d.lh})
			labels = append(labels, lb)
			count[sideKey(n, atRight)]++
			break
		}
	}
	for li := range labels {
		lb := &labels[li]
		n := l.nodes[lb.node]
		if lb.name != n.name {
			continue
		}
		add := 8 + d.measure(valueText(&d.ch.Y, n.v), 0)
		if lb.w+add > room {
			continue
		}
		x0, x1 := lb.x-3, lb.x+lb.w+3+add
		if !lb.atRight {
			x0, x1 = lb.x-3-add, lb.x+lb.w+3
		}
		if x0 < left-4 || x1 > right+4 {
			continue
		}
		reach := lb.reach
		if h := n.y1 - n.y0; h >= 2*d.lh { // a large node keeps its name on it
			reach = math.Max(h/2-d.lh/2, math.Abs(lb.y-lb.want))
		}
		at := lb.at
		if y, ok := findY(x0, x1, lb.y, lb.want-reach, lb.want+reach, func(j int) bool { return j == at }); ok {
			move(at, rectF{x0, y, x1, y + d.lh})
			lb.full, lb.y, lb.x = true, y, x0+3
		}
	}
	for _, lb := range labels {
		n := l.nodes[lb.node]
		w := lb.w
		if lb.full {
			w = placed[lb.at].x1 - placed[lb.at].x0 - 6
		}
		// a name moved off its node: a line to it
		h := math.Max(n.y1-n.y0, 2)
		ny0, ny1 := n.mid()-h/2, n.mid()+h/2
		if lm := lb.y + d.lh/2; lm < ny0 || lm > ny1 {
			nx, tx := n.x1, lb.x-2
			if !lb.atRight {
				nx, tx = n.x0, lb.x+w+2
			}
			p.Line(nx, math.Max(ny0, math.Min(lm, ny1)), tx, lm, -1, d.dim)
		}
		// a veil under the text, for the bands it lies on
		p.Rect(lb.x-2, lb.y, w+4, d.lh, 3, color.NRGBA{d.surf.R, d.surf.G, d.surf.B, 150})
		nw := d.text(lb.x, lb.y, lb.name, d.ink, 0)
		if lb.full {
			d.text(lb.x+nw+8, lb.y, valueText(&d.ch.Y, n.v), d.dim, 0)
		}
	}
}

// --- The funnel ------------------------------------------------------------------------

type funnelData struct {
	labels  []string
	values  []float64
	pyramid bool
}

// Funnel shows stages one under the other, each as wide as its value: the
// steps of a sale, of a sign-up. Each tells its share of the first, and
// the gap between two the share of the one before.
func (p *Plot) Funnel(labels []string, values []float64) *Series {
	s := &Series{kind: sOwn}
	s.own = &seriesOwn{area: drawFunnel, legend: noLegend, data: &funnelData{labels: labels, values: values}}
	return p.add(s)
}

// Pyramid makes a funnel a triangle, the first stage at its top, each
// stage's area as large as its value
func (s *Series) Pyramid() *Series {
	if s.own != nil {
		if fd, ok := s.ownData().(*funnelData); ok {
			fd.pyramid = true
		}
	}
	return s
}

func drawFunnel(d *chartDraw, s *Series, left, top, right, bottom float64) {
	fd := s.ownData().(*funnelData)
	p := d.p
	n := len(fd.values)
	if n == 0 {
		return
	}
	vals := make([]float64, n)
	vmax, total := 0.0, 0.0
	for i, v := range fd.values {
		if v > 0 && !math.IsInf(v, 1) {
			vals[i] = v
			vmax = math.Max(vmax, v)
			total += v
		}
	}
	if !(vmax > 0) {
		return
	}
	label := func(i int) string {
		if i < len(fd.labels) {
			return fd.labels[i]
		}
		return ""
	}
	// the names in a column at the left
	gw := 0.0
	for i := range n {
		gw = math.Max(gw, d.measure(label(i), 0))
	}
	gw = math.Min(gw, (right-left)*0.3)
	x0 := left
	if gw > 0 {
		x0 += gw + 12
	}
	W, H := right-x0, bottom-top
	if W < 20 || H < 10 {
		return
	}
	first := vals[0]
	share := func(v, of float64) string {
		if !(of > 0) {
			return "—"
		}
		return pctText(v / of)
	}
	hov := -1
	if st := d.st; st.hover >= 0 && st.hover < len(st.hits) && st.hits[st.hover].series == s.name && st.hits[st.hover].rect {
		hov = st.hits[st.hover].index
	}
	cx := x0 + W/2
	colOf := func(i int) color.NRGBA {
		c := d.series(i)
		if s.col.A != 0 {
			c = mixed(d.surf, s.col, 0.12*float64(i)/math.Max(1, float64(n-1))*3)
		}
		if hov >= 0 && hov != i {
			c = mixed(d.surf, c, 0.3)
		}
		return c
	}
	type stage struct{ y0, y1, w, wb float64 } // w: the width at the middle, wb at the widest
	stages := make([]stage, n)
	gap := 3.0
	if fd.pyramid {
		base := math.Min(W, H*1.3)
		cum := 0.0
		for i := range n {
			a, b := math.Sqrt(cum/total), math.Sqrt((cum+vals[i])/total)
			cum += vals[i]
			stages[i] = stage{top + a*H, top + b*H, base * (a + b) / 2, base * b}
			if vals[i] <= 0 {
				continue
			}
			wa, wb := base*a, base*b
			p.Polygon(colOf(i), cx-wa/2, top+a*H, cx+wa/2, top+a*H, cx+wb/2, top+b*H, cx-wb/2, top+b*H)
		}
		for i := 1; i < n; i++ { // the surface between the stages
			y := stages[i].y0
			w := base * (y - top) / H
			p.Line(cx-w/2-2, y, cx+w/2+2, y, -2, d.surf)
		}
	} else {
		if H/float64(n) > 2*d.lh+10 {
			gap = d.lh + 6 // room for the share of the one before
		}
		bh := (H - gap*float64(n-1)) / float64(n)
		if bh < 2 {
			gap, bh = 0, H/float64(n)
		}
		for i := range n {
			y := top + float64(i)*(bh+gap)
			w := math.Max(vals[i]/vmax*W, 2)
			stages[i] = stage{y, y + bh, w, w}
		}
		for i := range n {
			st := stages[i]
			col := colOf(i)
			if vals[i] > 0 {
				p.Rect(cx-st.w/2, st.y0, st.w, bh, math.Min(3, bh/3), col)
			}
			if i+1 < n && gap > 0 {
				nx := stages[i+1]
				p.Polygon(mixed(d.surf, col, 0.8), cx-st.w/2, st.y1, cx+st.w/2, st.y1, cx+nx.w/2, nx.y0, cx-nx.w/2, nx.y0)
				if gap >= d.lh+2 && vals[i] > 0 {
					t := share(vals[i+1], vals[i])
					q := d.measure(t, 0) + 12
					ty := st.y1 + (gap-d.lh)/2
					a, m := cx-q/2+4, ty+d.lh/2 // an arrow down, then the share
					p.Polygon(d.dim, a-4, m-2.5, a+4, m-2.5, a, m+3)
					d.text(cx-q/2+12, ty, t, d.ink, 0)
				}
			}
		}
	}
	// the value and its share inside a stage, else beside it; the shares on
	// all the stages or on none
	type place struct {
		txt    string
		x      float64
		inside bool
		ok     bool
	}
	placeOf := func(i int, withPct bool) place {
		st := stages[i]
		h := st.y1 - st.y0
		if h < d.lh*0.8 {
			return place{}
		}
		txt := valueText(&d.ch.Y, vals[i])
		if withPct && (i > 0 || fd.pyramid) {
			if fd.pyramid {
				txt += "  " + share(vals[i], total)
			} else {
				txt += "  " + share(vals[i], first)
			}
		}
		room := st.w - 12
		if fd.pyramid { // the narrower top of the stage
			room = st.w*(st.y0-top+h*0.25)/math.Max(1, (st.y0+st.y1)/2-top) - 12
		}
		tw := d.measure(txt, Bold)
		if tw <= room && h >= d.lh {
			return place{txt, cx - tw/2, true, true}
		}
		if x := cx + st.wb/2 + 8; x+tw <= right {
			return place{txt, x, false, true}
		}
		return place{}
	}
	withPct := true
	for i := range stages {
		if stages[i].y1-stages[i].y0 >= d.lh*0.8 && !placeOf(i, true).ok {
			withPct = false
		}
	}
	for i, st := range stages {
		col := colOf(i)
		h := st.y1 - st.y0
		mid := (st.y0 + st.y1) / 2
		if name := d.elided(label(i), gw, 0, d.fs); name != "" && h >= d.lh*0.8 {
			d.text(x0-12-d.measure(name, 0), mid-d.lh/2, name, d.ink, 0)
		}
		if pl := placeOf(i, withPct); pl.ok {
			tc := d.ink
			if pl.inside {
				tc = inkOn(col)
			}
			d.text(pl.x, mid-d.lh/2, pl.txt, tc, Bold)
		}
		text := valueText(&d.ch.Y, fd.values[i])
		switch {
		case fd.pyramid:
			text += "  (" + share(vals[i], total) + ")"
		case i > 0:
			text += "  · " + share(vals[i], first) + " of the first · " + share(vals[i], vals[i-1]) + " of the one before"
		}
		d.hits = append(d.hits, chartHit{series: s.name, index: i, rect: true, x0: left, y0: st.y0, x1: right, y1: st.y1,
			text: text, head: label(i), col: d.series(i)})
	}
}

// --- The chord diagram -------------------------------------------------------------------

type chordData struct {
	matrix [][]float64
	names  []string
}

// Chord shows what goes between the nodes of a matrix: matrix[i][j] from
// the node i to the node j (see Nodes for their names). Each node is an arc
// of a circle as long as all it gives and takes (its row's and its
// column's sums), each flow a ribbon between two arcs, as wide at both
// ends, in the colour of where it comes from. Of very many flows only the
// largest 3000 are drawn.
func (p *Plot) Chord(name string, matrix [][]float64) *Series {
	s := &Series{kind: sOwn, name: name}
	s.own = &seriesOwn{area: drawChord, legend: noLegend, data: &chordData{matrix: matrix}}
	return p.add(s)
}

// chordMaxRibbons: more are thinner than a pixel, and slow to draw
const chordMaxRibbons = 3000

func drawChord(d *chartDraw, s *Series, left, top, right, bottom float64) {
	cd := s.ownData().(*chordData)
	p := d.p
	n := len(cd.matrix)
	val := func(i, j int) float64 {
		if j < len(cd.matrix[i]) {
			if v := cd.matrix[i][j]; v > 0 && !math.IsInf(v, 1) {
				return v
			}
		}
		return 0
	}
	name := func(i int) string {
		if i < len(cd.names) {
			return cd.names[i]
		}
		return "#" + strconv.Itoa(i+1)
	}
	// a node's arc: all it gives and takes, the row's sum and the column's
	tot := make([]float64, n)
	all := 0.0
	for i := range n {
		for j := range n {
			v := val(i, j)
			tot[i] += v
			tot[j] += v
		}
	}
	for i := range n {
		all += tot[i]
	}
	if !(all > 0) {
		return
	}
	cx, cy := (left+right)/2, (top+bottom)/2
	gapA := math.Min(0.04, math.Pi/float64(max(n, 1)))
	k := (2*math.Pi - gapA*float64(n)) / all
	// the ends of the ribbons: in a node's arc, for each other node in
	// turn, what it gives to it (out) and then what it takes from it (in);
	// a flow i›j is a ribbon from out[i][j] to in[j][i], as wide at both
	a0s := make([]float64, n)
	type end struct{ a0, a1 float64 }
	out, in := make([][]end, n), make([][]end, n)
	a := -math.Pi / 2
	for i := range n {
		a0s[i] = a
		out[i], in[i] = make([]end, n), make([]end, n)
		for j := range n {
			out[i][j] = end{a, a + val(i, j)*k}
			a = out[i][j].a1
			in[i][j] = end{a, a + val(j, i)*k}
			a = in[i][j].a1
		}
		a += gapA
	}
	// the names outside the circle: the radius is the largest at which they
	// all fit whole, else cut, else the circle keeps half its size and the
	// names that do not fit are left out
	type chordLabel struct {
		txt  string
		x, y float64
	}
	labelsAt := func(R float64, cut, drop bool) ([]chordLabel, bool) {
		var out []chordLabel
		var placed []rectF
		for i := range n {
			a0, a1 := a0s[i], a0s[i]+tot[i]*k
			if tot[i] <= 0 || (a1-a0)*R < d.lh*0.9 {
				continue
			}
			mid := (a0 + a1) / 2
			c, sn := math.Cos(mid), math.Sin(mid)
			lx, ly := cx+(R+6)*c, cy+(R+6)*sn
			y := ly - d.lh/2 + sn*d.lh/2
			// the room beside the circle, and whether the name stays in the box
			room := right - lx
			switch {
			case c < -0.2:
				room = lx - left
			case math.Abs(c) <= 0.2:
				room = 2 * math.Min(lx-left, right-lx)
			}
			txt := name(i)
			if d.measure(txt, 0) > room || y < top-1 || y+d.lh > bottom+1 {
				if !cut || y < top-1 || y+d.lh > bottom+1 {
					if drop {
						continue
					}
					return nil, false
				}
				if txt = d.elided(txt, room, 0, d.fs); txt == "" {
					if drop {
						continue
					}
					return nil, false
				}
			}
			tw := d.measure(txt, 0)
			x := lx
			if c < -0.2 {
				x = lx - tw
			} else if math.Abs(c) <= 0.2 {
				x = lx - tw/2
			}
			r := rectF{x - 2, y, x + tw + 2, y + d.lh}
			if slices.ContainsFunc(placed, func(o rectF) bool { return r.x0 < o.x1 && o.x0 < r.x1 && r.y0 < o.y1 && o.y0 < r.y1 }) {
				if drop {
					continue
				}
				return nil, false
			}
			placed = append(placed, r)
			out = append(out, chordLabel{txt, x, y})
		}
		return out, true
	}
	Rmax := math.Min(right-left, bottom-top)/2 - 2
	Rmin := math.Max(20, Rmax*0.5)
	if Rmax < 20 {
		return
	}
	R, labels := Rmin, []chordLabel(nil)
	found := false
	for _, cut := range []bool{false, true} {
		for r := math.Floor(Rmax); r >= Rmin && !found; r-- {
			if ls, ok := labelsAt(r, cut, false); ok {
				R, labels, found = r, ls, true
			}
		}
	}
	if !found {
		labels, _ = labelsAt(R, true, true)
	}
	thick := math.Max(6, R*0.07)
	ri := R - thick - 2 // the ribbons' ends
	hovNode, hovPair := -1, -1
	if st := d.st; st.hover >= 0 && st.hover < len(st.hits) {
		if h := st.hits[st.hover]; h.series == s.name {
			if h.node != nil {
				hovNode = h.index
			} else {
				hovPair = h.index
			}
		}
	}
	col := func(i int) color.NRGBA {
		if s.col.A != 0 {
			return s.col
		}
		return d.series(i)
	}
	// the ribbons, a flow each in the colour of where it comes from: of
	// very many only the largest (the others are thinner than a pixel)
	type ribbon struct {
		i, j int
		v    float64
	}
	var ribbons []ribbon
	for i := range n {
		for j := range n {
			if v := val(i, j); v > 0 {
				ribbons = append(ribbons, ribbon{i, j, v})
			}
		}
	}
	if len(ribbons) > chordMaxRibbons {
		slices.SortStableFunc(ribbons, func(a, b ribbon) int { return cmp.Compare(b.v, a.v) })
		ribbons = ribbons[:chordMaxRibbons]
	}
	for _, rb := range ribbons {
		i, j, v := rb.i, rb.j, rb.v
		ea, eb := out[i][j], in[j][i]
		c := col(i)
		pair := i*n + j
		switch {
		case hovPair == pair || hovPair == j*n+i || hovNode == i || hovNode == j: // the way back too
			c.A = 210
		case hovPair >= 0 || hovNode >= 0:
			c.A = 35
		default:
			c.A = 130
		}
		var t Path
		t.Arc(cx, cy, ri, ea.a0, ea.a1)
		t.QuadTo(cx, cy, cx+ri*math.Cos(eb.a0), cy+ri*math.Sin(eb.a0))
		t.Arc(cx, cy, ri, eb.a0, eb.a1)
		t.QuadTo(cx, cy, cx+ri*math.Cos(ea.a0), cy+ri*math.Sin(ea.a0))
		t.Close()
		p.Fill(&t, c)
		text := valueText(&d.ch.Y, v)
		head := name(i) + " › " + name(j)
		if w := val(j, i); w > 0 && i != j {
			text += "  ·  " + name(j) + " › " + name(i) + ": " + valueText(&d.ch.Y, w)
		}
		// the hit: the ribbon's middle
		ma, mb := (ea.a0+ea.a1)/2, (eb.a0+eb.a1)/2
		for _, f := range []float64{0.25, 0.5, 0.75} {
			x0, y0 := cx+ri*math.Cos(ma), cy+ri*math.Sin(ma)
			x1, y1 := cx+ri*math.Cos(mb), cy+ri*math.Sin(mb)
			u := 1 - f
			x := u*u*x0 + 2*u*f*cx + f*f*x1
			y := u*u*y0 + 2*u*f*cy + f*f*y1
			d.hits = append(d.hits, chartHit{series: s.name, index: pair, x: x, y: y, text: text, head: head, col: col(i)})
		}
	}
	// the arcs and the names
	for i := range n {
		if tot[i] <= 0 {
			continue
		}
		a0, a1 := a0s[i], a0s[i]+tot[i]*k
		c := col(i)
		if hovNode >= 0 && hovNode != i {
			c = mixed(d.surf, c, 0.4)
		}
		var t Path
		t.Arc(cx, cy, R, a0, a1)
		t.Arc(cx, cy, R-thick, a1, a0)
		t.Close()
		p.Fill(&t, c)
		d.hits = append(d.hits, chartHit{series: s.name, index: i, slice: true, cx: cx, cy: cy, r0: R - thick, r1: R, a0: a0, a1: a1,
			text: valueText(&d.ch.Y, tot[i]) + "  (" + pctText(tot[i]/all) + ")", head: name(i), col: col(i), node: &ChartNode{Name: name(i), Value: tot[i]}})
	}
	for _, l := range labels {
		d.text(l.x, l.y, l.txt, d.ink, 0)
	}
}
