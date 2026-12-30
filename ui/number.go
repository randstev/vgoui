package ui

import (
	"math"
	"strconv"
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

type numberState struct {
	text  string
	shown float64 // the value the text was made from
	init  bool
}

// Number edits *v as text with buttons to step it, between lo and hi; Up
// and Down step it too, the wheel over it as well. The text is taken when
// it is a number in range. True when *v changed.
func (c *Ctx) Number(id string, v *float64, lo, hi, step float64) bool {
	if !(step > 0) || math.IsInf(step, 0) {
		step = 1
	}
	// as many decimals as the step has (0.25: 2), a few more than its
	// magnitude at most (1/3)
	decimals := max(0, int(math.Ceil(-math.Log10(step)-1e-9)))
	most := decimals + 3
	for d := step * math.Pow(10, float64(decimals)); decimals < most && math.Abs(d-math.Round(d)) > 1e-9*math.Max(1, d); d *= 10 {
		decimals++
	}
	format := func(x float64) string { return strconv.FormatFloat(x, 'f', decimals, 64) }
	clampV := func(x float64) float64 {
		x = math.Round(x/step) * step
		return math.Max(lo, math.Min(hi, x))
	}
	old := *v
	c.PushIDString(id)
	st := state[numberState](c, c.idOf("#number"))
	box := c.add(kRow, id, 0)
	c.rec.nodes[box].gap = 2
	o := c.begin(box)

	if !st.init || !sameFloat(st.shown, *v) {
		st.text, st.shown, st.init = format(*v), *v, true
	}
	c.nx.weight, c.nx.weightSet = 1, true
	c.nx.fixW = 80
	if c.TextBox("value", &st.text) {
		if x, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(st.text, ",", ".")), 64); err == nil && x >= lo && x <= hi {
			*v = clampV(x) // on the step: what the text shows when the focus goes
			st.shown = *v
		}
	}
	tid := c.last
	c.rec.nodes[c.rec.byID[tid]].flags |= fWheel
	focused := c.focus == tid
	if !focused && st.text != format(*v) && c.prev(tid) != nil {
		st.text = format(*v) // what was left unfinished goes when the focus does
	}
	stepBy := func(k float64) {
		*v = clampV(*v + k*step)
		st.text, st.shown = format(*v), *v
	}
	if focused && c.ev.kind == evKey && !c.ev.used {
		switch c.ev.key {
		case platform.KeyArrowUp:
			stepBy(1)
			c.ev.used = true
		case platform.KeyArrowDown:
			stepBy(-1)
			c.ev.used = true
		case platform.KeyPageUp:
			stepBy(10)
			c.ev.used = true
		case platform.KeyPageDown:
			stepBy(-10)
			c.ev.used = true
		}
	}
	if c.ev.kind == evWheel && !c.ev.used && c.wheelTarget == tid && c.ev.dy != 0 {
		stepBy(float64(c.ev.dy))
		c.ev.used = true
	}
	ch := c.theme.ControlHeight
	if c.Size(ch, 0).Enabled(*v > lo).Button("−##dec") {
		stepBy(-1)
	}
	if c.Size(ch, 0).Enabled(*v < hi).Button("+##inc") {
		stepBy(1)
	}
	c.end(o)
	c.PopID()
	c.last = tid
	if !sameFloat(*v, old) {
		c.changed = true
		return true
	}
	return false
}
