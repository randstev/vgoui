// Package widgetkit is a library of widgets made outside package ui, as a
// third party would make them, with nothing but its public API: a knob,
// chips, swatches, a slider of a range, a stepper, a sparkline, a ring of
// progress, a search field. Each is one function in the library's style:
// it takes the program's values by pointers and returns what happened;
// settings chained before it (Size, Weight, Enabled, Look) are its own,
// and so are the questions after it (Focused, Hovered, Tooltip).
//
// Each widget is a ui.Widget: it takes the focus by Tab and shows it, takes
// the keys, the pointer and the wheel, paints with the theme, is mirrored
// right to left, is told to screen readers, and Tester finds it by its id
// (and its parts by their names). SearchField is made of other widgets.
package widgetkit

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/randstev/vgoui/ui"
)

// --- Knob --------------------------------------------------------------------------

// knobState is what a knob keeps between runs: the value where a drag began
type knobState struct{ from float64 }

// Knob is a rotary dial of *v in lo..hi by step (0: a hundredth of the
// range): a drag up or to the right turns it up, so do the wheel, the
// arrows Up and Right; Page Up and Down by ten steps, Home and End. Its
// value is written in its middle. A screen reader hears a slider. True
// when *v changed.
func Knob(u *ui.Ctx, id string, v *float64, lo, hi, step float64) bool {
	const size = 60
	w := u.Widget(id, ui.WidgetSpec{Width: size, Height: size, Focusable: true, Wheel: true, Drags: true,
		Cursor: ui.CursorResizeVer})
	st := ui.StateOf[knobState](u, id)
	old := *v
	if hi <= lo {
		hi = lo + 1
	}
	if step <= 0 {
		step = (hi - lo) / 100
	}
	in := w.In
	switch {
	case in.Pressed:
		st.from = *v
	case in.Down: // 200 pixels for the whole range; Shift: finer
		d := (in.X - in.PressX) + (in.PressY - in.Y)
		k := (hi - lo) / 200
		if in.Mods.Shift {
			k /= 10
		}
		*v = st.from + d*k
	}
	*v += float64(in.Wheel) * step
	switch {
	case w.Key(ui.KeyUp), w.Key(ui.KeyRight):
		*v += step
	case w.Key(ui.KeyDown), w.Key(ui.KeyLeft):
		*v -= step
	case w.Key(ui.KeyPageUp):
		*v += 10 * step
	case w.Key(ui.KeyPageDown):
		*v -= 10 * step
	case w.Key(ui.KeyHome):
		*v = lo
	case w.Key(ui.KeyEnd):
		*v = hi
	}
	if x, ok := w.AccessSet(); ok {
		*v = x
	}
	*v = snap(*v, lo, hi, step)

	th := w.Theme()
	sw, sh := w.Size()
	d := math.Min(sw, sh)
	cx, cy, r := sw/2, sh/2, d/2-6
	const a0, sweep = 0.75 * math.Pi, 1.5 * math.Pi // from the bottom left, clockwise to the bottom right
	f := (*v - lo) / (hi - lo)
	w.Arc(cx, cy, r, a0, a0+sweep, 4, th.Track)
	if f > 0 {
		w.Arc(cx, cy, r, a0, a0+sweep*f, 4, th.Accent)
	}
	face := th.Control
	switch {
	case in.Down:
		face = th.ControlPressed
	case in.Hovered && !w.Disabled():
		face = th.ControlHover
	}
	w.Circle(cx, cy, r-6, face)
	w.StrokeCircle(cx, cy, r-6, 1, th.Border)
	a := a0 + sweep*f
	s, c := math.Sincos(a)
	w.Line(cx+c*(r-14), cy+s*(r-14), cx+c*(r-8), cy+s*(r-8), 2.5, th.Accent)
	text := strconv.FormatFloat(*v, 'f', decimals(step), 64)
	w.TextIn(0, 0, sw, sh, text, th.Text, ui.AlignCenter)
	if w.FocusRing() { // round, not the box's
		w.StrokeCircle(cx, cy, r+3, 1.5, th.Accent)
	}
	w.Access(ui.Access{Role: ui.RoleSlider, Value: text, Min: lo, Max: hi, Num: *v})
	return *v != old
}

// snap puts x on a step in lo..hi
func snap(x, lo, hi, step float64) float64 {
	if math.IsNaN(x) {
		x = lo
	}
	if step > 0 {
		x = lo + math.Round((x-lo)/step)*step
	}
	return math.Max(lo, math.Min(hi, x))
}

// decimals is how many decimals a step needs
func decimals(step float64) int {
	n := 0
	for n < 6 && math.Abs(step-math.Round(step)) > 1e-9 {
		step *= 10
		n++
	}
	return n
}

// --- Chips -------------------------------------------------------------------------

// chipsState is the chip the keyboard is on, and the width the chips
// were given: they go on below by it
type chipsState struct {
	cursor int
	width  float64
}

const chipGap = 6

// Chips is a group of chips, each on or off: on[i] is of names[i]. It is
// as wide as its column and goes on below when the chips do not fit. A
// click turns one; Left and Right go along them, Space or Enter turns the
// one the keyboard is on. A screen reader hears a group of checkboxes.
// True when on changed.
func Chips(u *ui.Ctx, id string, on []bool, names []string) bool {
	h := float64(u.Theme().ControlHeight)
	pad := float64(u.Theme().ControlPad) + 2
	st := ui.StateOf[chipsState](u, id)
	n := min(len(on), len(names))
	// the chips are laid out in the width of the last layout: the height
	// follows it, and the run after a change of width lays them out again
	boxes := make([][4]float64, n)
	widest, x, y := 0.0, 0.0, 0.0
	for i := range n {
		tw, _ := u.MeasureText(names[i], 0, 0)
		cw := math.Ceil(tw + 2*pad + 14) // and a check mark
		widest = math.Max(widest, cw)
		if x > 0 && st.width > 0 && x+cw > st.width {
			x, y = 0, y+h+chipGap
		}
		boxes[i] = [4]float64{x, y, cw, h}
		x += cw + chipGap
	}
	w := u.Widget(id, ui.WidgetSpec{Width: int(widest), Height: int(y + h), FillX: true, Focusable: n > 0,
		Cursor: ui.CursorHand})
	st.width, _ = w.Size()
	changed := false
	at := func(px, py float64) int { // the chip there
		for i, b := range boxes {
			if px >= b[0]-chipGap/2 && px < b[0]+b[2]+chipGap/2 && py >= b[1] && py < b[1]+b[3] {
				return i
			}
		}
		return -1
	}
	if w.In.Clicked {
		if k := at(w.In.X, w.In.Y); k >= 0 {
			on[k] = !on[k]
			st.cursor, changed = k, true
		}
	}
	switch {
	case w.Key(ui.KeyRight):
		st.cursor++
	case w.Key(ui.KeyLeft):
		st.cursor--
	case w.Key(ui.KeyHome):
		st.cursor = 0
	case w.Key(ui.KeyEnd):
		st.cursor = n - 1
	case w.Key(ui.KeySpace), w.Key(ui.KeyEnter):
		if st.cursor >= 0 && st.cursor < n {
			on[st.cursor] = !on[st.cursor]
			changed = true
		}
	}
	st.cursor = max(0, min(st.cursor, n-1))

	th := w.Theme() // with the Look before it, dimmed when disabled
	hover := -1
	if w.In.Hovered && !w.Disabled() {
		hover = at(w.In.X, w.In.Y)
	}
	ring := w.FocusRing()
	for i, b := range boxes {
		x, y, cw, ch := b[0], b[1], b[2], b[3]
		rad := ch / 2
		fill, text := th.Control, th.Text
		if on[i] {
			fill, text = th.Accent, th.AccentText
		} else if i == hover {
			fill = th.ControlHover
		}
		w.Rect(x, y, cw, ch, rad, fill)
		if !on[i] {
			w.StrokeRect(x, y, cw, ch, rad, 1, th.Border)
		}
		tw, lh := w.MeasureText(names[i], 0, 0)
		tx := x + (cw-tw)/2 // the name in the middle; on, a check mark before it
		cy := y + ch/2
		if on[i] {
			tx += 7
			w.Unmirrored(tx-14, cy-4, 10, 8, func() { // a check mark is not mirrored
				w.Polyline(1.8, text, tx-14, cy, tx-10.5, cy+3.5, tx-4, cy-3.5)
			})
		}
		w.Text(tx, cy-lh/2, names[i], text)
		if ring && i == st.cursor {
			w.StrokeRect(x-2, y-2, cw+4, ch+4, rad+2, 1.5, th.Accent)
		}
		w.AccessPart(ui.Access{Role: ui.RoleCheckBox, Name: names[i], Checked: ui.TriOf(on[i]),
			Current: w.Focused() && i == st.cursor}, x, y, cw, ch)
	}
	w.Access(ui.Access{Role: ui.RoleGroup})
	return changed
}

// --- Swatches ----------------------------------------------------------------------

const swatch, swatchGap = 26, 6

// Swatches lets the user pick one of colors (names are theirs, for screen
// readers and tests) in rows of cols: a click, the arrows (Up and Down by
// a row), Home and End. True when *sel changed.
func Swatches(u *ui.Ctx, id string, sel *int, colors []color.NRGBA, names []string, cols int) bool {
	n := len(colors)
	cols = max(1, min(cols, n))
	rows := (n + cols - 1) / cols
	w := u.Widget(id, ui.WidgetSpec{Width: cols*(swatch+swatchGap) - swatchGap + 4,
		Height: max(rows, 1)*(swatch+swatchGap) - swatchGap + 4, Focusable: n > 0, Cursor: ui.CursorHand})
	old := *sel
	at := func(x, y float64) int {
		c, r := int((x-2)/(swatch+swatchGap)), int((y-2)/(swatch+swatchGap))
		if x < 2 || y < 2 || c >= cols || r >= rows {
			return -1
		}
		if k := r*cols + c; k < n {
			return k
		}
		return -1
	}
	if w.In.Clicked {
		if k := at(w.In.X, w.In.Y); k >= 0 {
			*sel = k
		}
	}
	switch {
	case w.Key(ui.KeyRight):
		*sel++
	case w.Key(ui.KeyLeft):
		*sel--
	case w.Key(ui.KeyDown):
		if *sel+cols < n {
			*sel += cols
		}
	case w.Key(ui.KeyUp):
		if *sel-cols >= 0 {
			*sel -= cols
		}
	case w.Key(ui.KeyHome):
		*sel = 0
	case w.Key(ui.KeyEnd):
		*sel = n - 1
	}
	*sel = max(0, min(*sel, n-1))

	th := w.Theme()
	hover := -1
	if w.In.Hovered && !w.Disabled() {
		hover = at(w.In.X, w.In.Y)
	}
	ring := w.FocusRing()
	for k, col := range colors {
		x, y := float64(2+k%cols*(swatch+swatchGap)), float64(2+k/cols*(swatch+swatchGap))
		if w.Disabled() {
			col.A /= 3
		}
		d := 0.0
		if k == hover {
			d = 1.5
		}
		w.Rect(x-d, y-d, swatch+2*d, swatch+2*d, 6, col)
		w.StrokeRect(x-d, y-d, swatch+2*d, swatch+2*d, 6, 1, color.NRGBA{128, 128, 128, 90}) // seen on black in the dark
		if k == *sel {
			w.StrokeRect(x-2.5, y-2.5, swatch+5, swatch+5, 8, 2, th.Text)
			mark := color.NRGBA{255, 255, 255, 255}
			if lum(col) > 0.6 {
				mark = color.NRGBA{0, 0, 0, 255}
			}
			cx, cy := x+swatch/2, y+swatch/2
			w.Unmirrored(cx-5, cy-4, 10.5, 8, func() {
				w.Polyline(2, mark, cx-5, cy, cx-1.5, cy+3.5, cx+5.5, cy-4)
			})
			if ring {
				w.StrokeRect(x-4.5, y-4.5, swatch+9, swatch+9, 10, 1.5, th.Accent)
			}
		}
		name := fmt.Sprintf("#%02x%02x%02x", col.R, col.G, col.B)
		if k < len(names) {
			name = names[k]
		}
		w.AccessPart(ui.Access{Role: ui.RoleListItem, Name: name, Selected: ui.TriOf(k == *sel),
			Current: w.Focused() && k == *sel}, x, y, swatch, swatch)
	}
	value := ""
	if *sel < len(names) && *sel >= 0 {
		value = names[*sel]
	}
	w.Access(ui.Access{Role: ui.RoleList, Value: value})
	return *sel != old
}

// lum is how light a colour looks, 0..1
func lum(c color.NRGBA) float64 {
	return (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)) / 255
}

// --- RangeSlider -------------------------------------------------------------------

// rangeState is the thumb the keyboard moves and the pointer holds
type rangeState struct{ thumb int }

const thumbR = 8

// RangeSlider sets a range *a..*b in lo..hi by step (0: a hundredth) with
// two thumbs: a press moves the nearer one and drags it; the arrows move
// the one last moved, Space switches to the other; Page Up and Down by ten
// steps, Home and End. It is as wide as its column. True when changed.
func RangeSlider(u *ui.Ctx, id string, a, b *float64, lo, hi, step float64) bool {
	w := u.Widget(id, ui.WidgetSpec{Width: 200, FillX: true, Focusable: true, Drags: true, Cursor: ui.CursorHand})
	st := ui.StateOf[rangeState](u, id)
	oa, ob := *a, *b
	if hi <= lo {
		hi = lo + 1
	}
	if step <= 0 {
		step = (hi - lo) / 100
	}
	sw, sh := w.Size()
	x0, x1 := float64(thumbR+2), sw-thumbR-2
	toX := func(v float64) float64 { return x0 + (v-lo)/(hi-lo)*(x1-x0) }
	toV := func(x float64) float64 {
		if x1 <= x0 {
			return lo
		}
		return lo + (x-x0)/(x1-x0)*(hi-lo)
	}
	vals := [2]*float64{a, b}
	in := w.In
	if in.Pressed { // the nearer thumb; of two on one place, the one the pointer leaves toward
		da, db := math.Abs(in.X-toX(*a)), math.Abs(in.X-toX(*b))
		st.thumb = 0
		if db < da || db == da && in.X > toX(*b) {
			st.thumb = 1
		}
	}
	if in.Down {
		*vals[st.thumb] = toV(in.X)
	}
	cur := vals[st.thumb]
	switch {
	case w.Key(ui.KeyRight), w.Key(ui.KeyUp):
		*cur += step
	case w.Key(ui.KeyLeft), w.Key(ui.KeyDown):
		*cur -= step
	case w.Key(ui.KeyPageUp):
		*cur += 10 * step
	case w.Key(ui.KeyPageDown):
		*cur -= 10 * step
	case w.Key(ui.KeyHome):
		*cur = lo
	case w.Key(ui.KeyEnd):
		*cur = hi
	case w.Key(ui.KeySpace):
		st.thumb = 1 - st.thumb
	}
	*a, *b = snap(*a, lo, hi, step), snap(*b, lo, hi, step)
	if *a > *b { // a thumb does not pass the other
		if st.thumb == 0 {
			*a = *b
		} else {
			*b = *a
		}
	}

	th := w.Theme()
	cy := sh / 2
	w.Rect(x0, cy-2, x1-x0, 4, 2, th.Track)
	w.Rect(toX(*a), cy-2, toX(*b)-toX(*a), 4, 2, th.Accent)
	ring := w.FocusRing()
	for k, v := range vals {
		x := toX(*v)
		face := th.Control
		if in.Down && k == st.thumb {
			face = th.ControlPressed
		}
		w.Circle(x, cy, thumbR, face)
		w.StrokeCircle(x, cy, thumbR, 2, th.Accent)
		if ring && k == st.thumb {
			w.StrokeCircle(x, cy, thumbR+3, 1.5, th.Accent)
		}
		name := [2]string{"From", "To"}[k]
		w.AccessPart(ui.Access{Role: ui.RoleSlider, Name: name, Min: lo, Max: hi, Num: *v,
			Current: w.Focused() && k == st.thumb}, x-thumbR, cy-thumbR, 2*thumbR, 2*thumbR)
	}
	d := decimals(step)
	w.Access(ui.Access{Role: ui.RoleGroup, Value: strconv.FormatFloat(*a, 'f', d, 64) + " – " + strconv.FormatFloat(*b, 'f', d, 64)})
	return *a != oa || *b != ob
}

// --- Stepper -----------------------------------------------------------------------

// stepState is when a held button repeats next
type stepState struct {
	next time.Time
	side int
}

// Stepper is a whole number *v in lo..hi between a button less and a
// button more: a click, held it repeats; the arrows Up and Down (and Right
// and Left), + and - typed, Page Up and Down by ten, Home and End. A
// screen reader hears a spin button. True when *v changed.
func Stepper(u *ui.Ctx, id string, v *int, lo, hi int) bool {
	th := u.Theme()
	h := th.ControlHeight
	w := u.Widget(id, ui.WidgetSpec{Width: 3*h + 24, Height: h, Focusable: true, Wheel: true, Cursor: ui.CursorHand})
	st := ui.StateOf[stepState](u, id)
	th = *w.Theme()
	old := *v
	sw, sh := w.Size()
	bw := sh  // the buttons are square
	side := 0 // under the pointer: -1 less, 1 more
	if w.In.Hovered || w.In.Down {
		switch {
		case w.In.X < bw:
			side = -1
		case w.In.X >= sw-bw:
			side = 1
		}
	}
	now := time.Now()
	switch {
	case w.In.Pressed && side != 0:
		*v += side
		st.next, st.side = now.Add(400*time.Millisecond), side
	case w.In.Down && side == st.side && side != 0: // held: it repeats
		if !now.Before(st.next) {
			*v += side
			st.next = now.Add(70 * time.Millisecond)
		}
		u.WakeIn(st.next.Sub(now))
	}
	*v += w.In.Wheel
	switch {
	case w.Key(ui.KeyUp), w.Key(ui.KeyRight):
		*v++
	case w.Key(ui.KeyDown), w.Key(ui.KeyLeft):
		*v--
	case w.Key(ui.KeyPageUp):
		*v += 10
	case w.Key(ui.KeyPageDown):
		*v -= 10
	case w.Key(ui.KeyHome):
		*v = lo
	case w.Key(ui.KeyEnd):
		*v = hi
	}
	if s, ok := w.Typed(); ok {
		switch s {
		case "+", "=":
			*v++
		case "-":
			*v--
		}
	}
	if x, ok := w.AccessSet(); ok {
		*v = int(math.Round(x))
	}
	*v = max(lo, min(*v, hi))

	rad := th.Radius
	w.Rect(0, 0, sw, sh, rad, th.Field)
	for k, s := range [2]int{-1, 1} {
		x := 0.0
		if s > 0 {
			x = sw - bw
		}
		fill := th.Control
		if side == s && !w.Disabled() {
			fill = th.ControlHover
			if w.In.Down {
				fill = th.ControlPressed
			}
		}
		w.Save()
		w.Clip(x, 0, bw, sh)
		w.Rect(0, 0, sw, sh, rad, fill)
		w.Restore()
		col := th.Text
		if s < 0 && *v <= lo || s > 0 && *v >= hi {
			col = th.DimText
		}
		cx, cy := x+bw/2, sh/2
		w.Line(cx-5, cy, cx+5, cy, 1.6, col)
		if s > 0 {
			w.Line(cx, cy-5, cx, cy+5, 1.6, col)
		}
		_ = k
	}
	w.Rect(bw, 0, 1, sh, 0, th.Border)
	w.Rect(sw-bw-1, 0, 1, sh, 0, th.Border)
	w.StrokeRect(0, 0, sw, sh, rad, 1, th.Border)
	w.TextIn(bw, 0, sw-2*bw, sh, strconv.Itoa(*v), th.Text, ui.AlignCenter)
	w.Access(ui.Access{Role: ui.RoleSpinButton, Value: strconv.Itoa(*v), Min: float64(lo), Max: float64(hi), Num: float64(*v)})
	return *v != old
}

// --- Sparkline ---------------------------------------------------------------------

// sparkState is the point the keyboard is on, -1 none
type sparkState struct{ at int }

// Sparkline draws values as a small line as wide as its column; the
// pointer on it (or Left and Right while it has the focus) shows the value
// of a point, written by format (nil: %g). It stays left to right in a
// window laid out right to left, as time goes. It returns the point
// shown, -1 if none.
func Sparkline(u *ui.Ctx, id string, values []float64, format func(float64) string) int {
	w := u.Widget(id, ui.WidgetSpec{Width: 160, Height: 44, FillX: true, Focusable: len(values) > 0, KeepLTR: true,
		Cursor: ui.CursorCross})
	st := ui.StateOf[sparkState](u, id)
	if format == nil {
		format = func(v float64) string { return strconv.FormatFloat(v, 'g', 4, 64) }
	}
	n := len(values)
	if !w.Focused() {
		st.at = -1
	}
	switch {
	case w.Key(ui.KeyRight):
		st.at = min(st.at+1, n-1)
	case w.Key(ui.KeyLeft):
		if st.at < 0 {
			st.at = n
		}
		st.at = max(st.at-1, 0)
	case w.Key(ui.KeyHome):
		st.at = 0
	case w.Key(ui.KeyEnd):
		st.at = n - 1
	}
	th := w.Theme()
	sw, sh := w.Size()
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range values {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	if hi <= lo {
		hi = lo + 1
	}
	const top, bottom, side = 14, 4, 4
	px := func(i int) float64 {
		if n < 2 {
			return sw / 2
		}
		return side + float64(i)*(sw-2*side)/float64(n-1)
	}
	py := func(v float64) float64 { return top + (hi-v)/(hi-lo)*(sh-top-bottom) }
	shown := st.at
	if w.In.Hovered && n > 0 {
		shown = int(math.Round((w.In.X - side) / math.Max(sw-2*side, 1) * float64(n-1)))
		shown = max(0, min(shown, n-1))
	}
	if n > 0 {
		pts := make([]float64, 0, 2*n)
		for i, v := range values {
			pts = append(pts, px(i), py(v))
		}
		fill := append([]float64{px(0), sh - bottom}, pts...)
		fill = append(fill, px(n-1), sh-bottom)
		a := th.Accent
		a.A = 40
		w.Polygon(a, fill...)
		w.Polyline(1.5, th.Accent, pts...)
	}
	label := ""
	if shown >= 0 && shown < n {
		x, y := px(shown), py(values[shown])
		w.Line(x, top-2, x, sh-bottom, 1, th.Border)
		w.Circle(x, y, 3.5, th.Accent)
		label = format(values[shown])
		tw, _ := w.MeasureText(label, ui.Bold, 11)
		tx := math.Max(0, math.Min(x-tw/2, sw-tw))
		w.TextStyle(tx, -1, label, th.Text, ui.Bold, 11)
	} else if n > 0 {
		label = format(values[n-1])
	}
	value := ""
	if n > 0 {
		value = fmt.Sprintf("%s, from %s to %s", label, format(lo), format(hi))
		if shown >= 0 {
			value = fmt.Sprintf("point %d of %d: %s", shown+1, n, label)
		}
	}
	w.Access(ui.Access{Role: ui.RoleImage, Value: value})
	if !w.In.Hovered && !w.Focused() {
		return -1
	}
	return shown
}

// --- ProgressRing ------------------------------------------------------------------

// ProgressRing is a ring filled by frac (0..1) with the percent in its
// middle; below 0 an arc turns round it: nobody knows how long.
func ProgressRing(u *ui.Ctx, id string, frac float64) {
	w := u.Widget(id, ui.WidgetSpec{Width: 52, Height: 52})
	th := w.Theme()
	sw, sh := w.Size()
	cx, cy := sw/2, sh/2
	r := math.Min(sw, sh)/2 - 4
	w.StrokeCircle(cx, cy, r, 5, th.Track)
	a := ui.Access{Role: ui.RoleProgress}
	if frac < 0 || math.IsNaN(frac) {
		t := float64(u.Animate().UnixMilli()%1200) / 1200 // it keeps view running while shown
		a0 := t * 2 * math.Pi
		w.Arc(cx, cy, r, a0, a0+math.Pi/2, 5, th.Accent)
	} else {
		frac = math.Min(frac, 1)
		if frac > 0 {
			w.Arc(cx, cy, r, -math.Pi/2, -math.Pi/2+2*math.Pi*frac, 5, th.Accent)
		}
		s := strconv.Itoa(int(math.Round(frac*100))) + "%"
		w.TextIn(0, 0, sw, sh, s, th.Text, ui.AlignCenter)
		a.Min, a.Max, a.Num, a.Value = 0, 100, math.Round(frac*100), s
	}
	w.Access(a)
}

// --- SearchField: a widget made of others ------------------------------------------

// searchState keeps whether the field had the focus: its frame is lit by
// what the run before found
type searchState struct{ lit bool }

// SearchField is a field to search with: a magnifier, the text (hint
// while it is empty) and a button that clears it. Enter submits. Its
// frame is lit while the text has the focus. Settings before it (Weight,
// Size, Look) are of its frame, and so are the questions after it
// (Hovered, Tooltip). It returns whether *s changed and whether it was
// submitted.
func SearchField(u *ui.Ctx, id, hint string, s *string) (changed, submitted bool) {
	u.PushIDString(id) // its parts have ids of their own: two fields do not mix
	defer u.PopID()
	st := ui.StateOf[searchState](u, "frame")
	th := u.Theme()
	border := th.Border
	if st.lit {
		border = th.Accent
	}
	rad := float64(th.ControlHeight) / 2
	u.Look(ui.WidgetStyle{Fill: th.Field, Border: border, Radius: rad}).Padding(1).Spacing(0).Row(func() {
		u.Space(6)
		u.Align(ui.AlignCenter).IconLabel(ui.IconSearch)
		changed = u.Weight(1).Look(ui.WidgetStyle{NoBorder: true, Fill: th.Field, Accent: th.Field, Radius: rad}).Placeholder(hint).
			TextBox("text", s)
		submitted = u.Submitted()
		if *s != "" {
			if u.Look(ui.WidgetStyle{Radius: rad}).IconButton(ui.IconClose, "Clear") {
				*s, changed = "", true
			}
		}
		u.Space(4) // the field's fill keeps off the round end
	})
	if lit := u.FocusInside(); lit != st.lit { // the frame follows: once more
		st.lit = lit
		u.Changed()
	}
	return changed, submitted
}
