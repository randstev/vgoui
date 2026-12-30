package ui

import (
	"image"
	"math"
	"strconv"

	"github.com/randstev/vgoui/internal/platform"
)

// stepsState keeps the furthest step reached: those up to it can be gone
// back and forth to
type stepsState struct{ reached int }

const stepDot = 24 // the circle of a step

// Steps shows the steps of a wizard in a row: those done with a check,
// the current one *cur, those to come. A click on a step reached already
// (or the arrow keys, Home and End while it has the focus) goes to it; the
// steps after the furthest reached are not taken. True when *cur changed.
//
//	u.Steps("steps", &a.page, []string{"Welcome", "Licence", "Account", "Install"})
func (c *Ctx) Steps(id string, cur *int, names []string) bool {
	if c.nx.align == AlignDefault {
		c.nx.align = AlignFill
	}
	i := c.add(kSteps, id, fHover|fFocus)
	nid := c.rec.nodes[i].id
	st := state[stepsState](c, mix(nid, 0x57E95))
	k := len(names)
	*cur = max(0, min(*cur, k-1))
	st.reached = max(st.reached, *cur)
	st.reached = min(st.reached, k-1)
	old := *cur
	if p := c.prev(nid); p != nil && c.active == nid && c.ev.kind == evDown && k > 0 {
		if j := stepAt(p.r, k, c.ptrX(p.r)); j <= st.reached {
			*cur = j
		}
	}
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used && noMods(c.ev.mods) && k > 0 {
		to := *cur
		switch c.ev.key {
		case platform.KeyArrowLeft:
			to--
		case platform.KeyArrowRight:
			to++
		case platform.KeyHome:
			to = 0
		case platform.KeyEnd:
			to = st.reached
		default:
			to = -1
		}
		if to >= 0 && to <= st.reached {
			*cur = to
			c.ev.used = true
		}
	}
	n := &c.rec.nodes[i]
	n.items, n.ival, n.cols = names, *cur, st.reached
	if *cur != old {
		c.changed = true
		return true
	}
	return false
}

func stepAt(r image.Rectangle, k, x int) int {
	return max(0, min(k-1, (x-r.Min.X)*k/max(r.Dx(), 1)))
}

// stepBox is the part of the steps of the step j, left to right
func stepBox(r image.Rectangle, k, j int) image.Rectangle {
	return image.Rect(r.Min.X+r.Dx()*j/k, r.Min.Y, r.Min.X+r.Dx()*(j+1)/k, r.Max.Y)
}

func (c *Ctx) measureSteps(n *node) {
	w := 0
	f := fontSpec{Bold, c.theme.FontSize}
	for _, s := range n.items {
		w = max(w, c.textWf(s, f)+16)
	}
	w = max(w, 2*stepDot+8)
	n.nw, n.nh = w*len(n.items), stepDot+6+c.lineH()+2
}

func (c *Ctx) paintSteps(p *painter, n *node, hot, focused bool) {
	th := &c.theme
	k := len(n.items)
	if k == 0 {
		return
	}
	r := n.r
	cy := float64(r.Min.Y) + 1 + stepDot/2
	lh := c.lineH()
	for j, name := range n.items {
		b := stepBox(r, k, j)
		cx := float64(b.Min.X) + float64(b.Dx())/2
		if j+1 < k { // the line to the next
			nb := stepBox(r, k, j+1)
			nx := float64(nb.Min.X) + float64(nb.Dx())/2
			col := th.Border
			if j < n.ival {
				col = th.Accent
			}
			p.fillF(rectF{cx + stepDot/2 + 4, cy - 1, nx - stepDot/2 - 4, cy + 1}, 1, col)
		}
		dot := rectF{cx - stepDot/2, cy - stepDot/2, cx + stepDot/2, cy + stepDot/2}
		over := hot && j <= n.cols && j != n.ival && c.ptrX(r) >= b.Min.X && c.ptrX(r) < b.Max.X
		numCol, textCol := th.DimText, th.DimText
		f := c.defaultFont()
		switch {
		case j < n.ival: // done
			bg := th.Accent
			if over {
				bg = mixed(th.Text, th.Accent, 0.15)
			}
			p.fillF(dot, stepDot/2, bg)
			x, y := dot.x0, dot.y0
			keep := p.rtlKeep(rectF{dot.x0, dot.y0, dot.x1, dot.y1}.bounds())
			p.line(x+7, y+12.5, x+10.5, y+16, 2, th.AccentText)
			p.line(x+10.5, y+16, x+17, y+8.5, 2, th.AccentText)
			keep()
			textCol = th.Text
		case j == n.ival:
			p.fillF(dot, stepDot/2, th.Accent)
			numCol, textCol = th.AccentText, th.Text
			f.style |= Bold
		default:
			bg := th.Field
			if over {
				bg = th.ControlHover
			}
			p.fillF(dot, stepDot/2, bg)
			p.add(item{op: opStroke, r: dot, rad: stepDot / 2, w: 1.5, col: th.Border})
			if j <= n.cols { // reached before: it can be gone to
				textCol = th.Text
			}
		}
		if j == n.ival && focused {
			p.add(item{op: opStroke, r: rectF{dot.x0 - 3, dot.y0 - 3, dot.x1 + 3, dot.y1 + 3}, rad: stepDot/2 + 3, w: 1.5, col: th.Accent})
		}
		if j >= n.ival {
			num := strconv.Itoa(j + 1)
			nf := fontSpec{Bold, th.FontSize}
			p.textF(cx-c.measure(num, nf)/2, cy-float64(c.lineHf(nf))/2, num, numCol, nf)
		}
		s := c.elide(name, b.Dx()-4, f)
		p.textF(math.Round(cx-c.measure(s, f)/2), float64(r.Max.Y-lh-2), s, textCol, f)
	}
}

// accSteps tells screen readers the steps: tabs of a list, the current
// one selected, those not reached disabled
func (c *Ctx) accSteps(t *accTree, a *accNode, ch int32) {
	n := &c.shown.nodes[ch]
	for j, s := range n.items {
		p := &accNode{ni: ch, part: j}
		p.ID, p.Role, p.Name, p.Invoke = partID(n.id, j), platform.RoleTabItem, s, true
		p.Selected = tri(j == n.ival)
		p.Disabled = a.Disabled || j > n.cols
		p.Index, p.Count = j+1, len(n.items)
		switch {
		case j < n.ival:
			p.Help = texts.StepDone
		case j == n.ival:
			p.Help = texts.StepNow
		}
		p.Bounds = c.partBox(n, j)
		t.add(a, p)
	}
}
