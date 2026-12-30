package ui

import (
	"image/color"
	"math"

	"github.com/randstev/vgoui/internal/platform"
)

// ratingStar is the side of a star of Rating, logical pixels, and the room
// between two
const (
	ratingStar = 18
	ratingGap  = 2
)

// Rating shows *v of most stars (5 if most is 0) and lets the user set it:
// a click on a star, a click on the last one lit clears them; the arrows,
// Home, End and the digits. Color before it sets the colour of the lit
// stars. True when *v changed.
func (c *Ctx) Rating(id string, v *int, most int) bool {
	if most <= 0 {
		most = 5
	}
	i := c.add(kRating, id, fHover|fFocus|fTrack)
	n := &c.rec.nodes[i]
	nid := n.id
	old := *v
	starAt := func() int { // the star under the pointer, 1..most; 0: none
		p := c.prev(nid)
		if p == nil || !c.ptr.In(p.r) {
			return 0
		}
		k := (c.ptrX(p.r)-p.r.Min.X)/(ratingStar+ratingGap) + 1 // from the right right to left
		return min(max(k, 1), most)
	}
	if c.clicked == nid {
		if k := starAt(); k > 0 {
			if k == *v {
				*v = 0
			} else {
				*v = k
			}
		}
	}
	if c.focus == nid && c.ev.kind == evKey && !c.ev.used && noMods(c.ev.mods) {
		used := true
		switch k := c.ev.key; {
		case k == platform.KeyArrowLeft || k == platform.KeyArrowDown:
			*v--
		case k == platform.KeyArrowRight || k == platform.KeyArrowUp:
			*v++
		case k == platform.KeyHome:
			*v = 0
		case k == platform.KeyEnd:
			*v = most
		case k >= platform.Key0 && k <= platform.Key0+9 && int(k-platform.Key0) <= most:
			*v = int(k - platform.Key0)
		default:
			used = false
		}
		c.ev.used = used
	}
	*v = max(0, min(*v, most))
	n = &c.rec.nodes[i]
	n.ival, n.cols = *v, most
	n.sel0 = 0
	if c.hot == nid && c.active == 0 {
		n.sel0 = starAt() // shown lit while the pointer is on it
	}
	c.last, c.lastIdx = nid, i
	if *v != old {
		c.changed = true
		return true
	}
	return false
}

func (c *Ctx) measureRating(n *node) {
	n.nw, n.nh = n.cols*(ratingStar+ratingGap)-ratingGap, max(ratingStar, c.lineH())
}

// starPath is a star of five points in the box of side d at (x, y)
func starPath(x, y, d float64) *Path {
	var t Path
	cx, cy := x+d/2, y+d/2+d*0.04
	for k := range 10 {
		rad := d / 2
		if k%2 == 1 {
			rad = d * 0.21
		}
		s, co := math.Sincos(float64(k)*math.Pi/5 - math.Pi/2)
		if k == 0 {
			t.MoveTo(cx+rad*co, cy+rad*s)
		} else {
			t.LineTo(cx+rad*co, cy+rad*s)
		}
	}
	t.Close()
	return &t
}

// RatingColor is the colour of the lit stars of Rating
var RatingColor = color.NRGBA{0xF2, 0xA9, 0x00, 255}

func (c *Ctx) paintRating(p *painter, n *node) {
	th := &c.theme
	lit := RatingColor
	if n.col.A > 0 {
		lit = n.col
	}
	dim := th.DimText
	dim.A = dim.A / 2
	show := n.ival
	if n.sel0 > 0 {
		show = n.sel0
	}
	y := float64(n.r.Min.Y) + float64(n.r.Dy()-ratingStar)/2
	for k := range n.cols {
		x := float64(n.r.Min.X + k*(ratingStar+ratingGap))
		t := starPath(x, y, ratingStar)
		col := dim
		switch {
		case k < show && n.sel0 > 0 && k >= n.ival: // the pointer's
			col = color.NRGBA{lit.R, lit.G, lit.B, 150}
		case k < show:
			col = lit
		}
		p.add(item{op: opPath, r: t.bounds(), col: col, x: &itemMore{path: t}})
	}
	if c.focus == n.id && c.focusRing {
		p.stroke(n.r.Inset(-2), th.Radius, 1, th.Accent)
	}
}

func init() { kindNames[kRating] = "rating" }
