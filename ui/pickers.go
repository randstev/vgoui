package ui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"
)

// --- Colours -------------------------------------------------------------------

type colorState struct {
	open    bool
	h, s, v float64 // what the picker shows: a grey colour has no hue of its own
	last    color.NRGBA
	init    bool
	hex     string
}

// ColorButton shows a colour; a click opens a picker of it. True when *col
// changed.
func (c *Ctx) ColorButton(id string, col *color.NRGBA) bool {
	i := c.add(kSwatch, id, fHover|fFocus)
	nid := c.rec.nodes[i].id
	st := state[colorState](c, mix(nid, 5))
	if c.clicked == nid || c.activated(nid) {
		st.open = !st.open
		c.changed = true
	}
	changed := false
	c.Popover("#color", &st.open, func() { changed = c.ColorPicker("picker", col) })
	c.rec.nodes[i].col = *col
	return changed
}

// ColorPicker edits a colour: its hue, its shade, how opaque it is
func (c *Ctx) ColorPicker(id string, col *color.NRGBA) bool {
	c.PushIDString(id)
	defer c.PopID()
	st := state[colorState](c, c.idOf("#colorstate"))
	if !st.init || st.last != *col {
		h, s, v := ToHSV(*col)
		if s > 0 && v > 0 {
			st.h = h
		}
		if v > 0 {
			st.s = s
		}
		st.v, st.last, st.init = v, *col, true
		st.hex = hexOf(*col)
	}
	old := *col
	frac := func(x, w float64) float64 { return math.Max(0, math.Min(1, x/math.Max(w, 1))) }
	set := func(a uint8) {
		*col = HSV(st.h, st.s, st.v)
		col.A = a
	}
	typed := false
	c.Col(func() {
		p, in := c.Size(220, 140).Canvas("shade")
		w, h := p.Size()
		if in.Down {
			st.s, st.v = frac(in.X, w), 1-frac(in.Y, h)
			set(col.A)
		}
		p.Gradient(0, 0, w, h, color.NRGBA{255, 255, 255, 255}, HSV(st.h, 1, 1), true)
		p.Gradient(0, 0, w, h, color.NRGBA{}, color.NRGBA{0, 0, 0, 255}, false)
		p.StrokeCircle(st.s*w, (1-st.v)*h, 6, 2, color.NRGBA{255, 255, 255, 255})
		p.StrokeCircle(st.s*w, (1-st.v)*h, 7.5, 1, color.NRGBA{0, 0, 0, 255})

		p, in = c.Size(220, 18).Canvas("hue")
		w, h = p.Size()
		if in.Down {
			st.h = math.Min(frac(in.X, w)*360, 359.9)
			set(col.A)
		}
		for k := range 6 {
			p.Gradient(w*float64(k)/6, 2, w/6+0.5, h-4, HSV(float64(k)*60, 1, 1), HSV(float64(k+1)*60, 1, 1), true)
		}
		strip(p, st.h/360*w, h)

		p, in = c.Size(220, 18).Canvas("alpha")
		w, h = p.Size()
		if in.Down {
			set(uint8(frac(in.X, w)*255 + 0.5))
		}
		p.Rect(0, 2, w, h-4, 0, color.NRGBA{255, 255, 255, 255})
		for x, k := 0.0, 0; x < w; x, k = x+7, k+1 {
			p.Rect(x, 2+float64(k%2)*7, 7, 7, 0, color.NRGBA{200, 200, 200, 255})
		}
		a, b := *col, *col
		a.A, b.A = 0, 255
		p.Gradient(0, 2, w, h-4, a, b, true)
		strip(p, float64(col.A)/255*w, h)

		c.Row(func() {
			c.Label("#")
			if c.Size(90, 0).Style(Mono).TextBox("hex", &st.hex) {
				if v, ok := parseHex(st.hex); ok {
					*col, typed = v, true
					st.h, st.s, st.v = ToHSV(v)
				}
			}
			c.Spacer()
			c.Label(fmt.Sprintf("%d, %d, %d", col.R, col.G, col.B))
		})
	})
	if *col == old {
		return false
	}
	if !typed {
		st.hex = hexOf(*col)
	}
	st.last = *col
	c.changed = true
	return true
}

func strip(p *Painter, x, h float64) {
	x = math.Round(x)
	p.StrokeRect(x-3, 0, 6, h, 2, 2, color.NRGBA{255, 255, 255, 255})
	p.StrokeRect(x-4, 0, 8, h, 2, 1, color.NRGBA{0, 0, 0, 255})
}

func hexOf(c color.NRGBA) string {
	s := fmt.Sprintf("%02X%02X%02X", c.R, c.G, c.B)
	if c.A != 255 {
		s += fmt.Sprintf("%02X", c.A)
	}
	return s
}

func parseHex(s string) (color.NRGBA, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 && len(s) != 8 {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	if len(s) == 6 {
		v = v<<8 | 255
	}
	return color.NRGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, true
}

// HSV is the colour of a hue (0..360), a saturation and a brightness (0..1)
func HSV(h, s, v float64) color.NRGBA {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 60
	f := h - math.Floor(h)
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	var r, g, b float64
	switch int(h) {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	return color.NRGBA{uint8(r*255 + 0.5), uint8(g*255 + 0.5), uint8(b*255 + 0.5), 255}
}

// ToHSV is the hue (0..360), the saturation and the brightness (0..1) of a
// colour
func ToHSV(c color.NRGBA) (h, s, v float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	d := hi - lo
	if d > 0 {
		switch hi {
		case r:
			h = math.Mod((g-b)/d+6, 6)
		case g:
			h = (b-r)/d + 2
		default:
			h = (r-g)/d + 4
		}
		s = d / hi
	}
	return h * 60, s, hi
}

// --- Dates --------------------------------------------------------------------------

type dateState struct {
	open  bool
	month time.Time // the first of the month shown, at noon: a change of the clocks skips no day
}

// DateButton shows a date; a click opens a calendar. True when *date
// changed; its time of the day and its location stay.
func (c *Ctx) DateButton(id string, date *time.Time) bool {
	c.PushIDString(id)
	defer c.PopID()
	st := state[dateState](c, c.idOf("#date"))
	if c.Icon(IconCalendar).buttonID("date", date.Format(texts.Date)) {
		st.open = !st.open
	}
	changed := false
	c.Popover("#calendar", &st.open, func() {
		if c.Calendar("days", date) {
			changed, st.open = true, false
		}
	})
	return changed
}

// Calendar shows a month to pick a day of
func (c *Ctx) Calendar(id string, date *time.Time) bool {
	c.PushIDString(id)
	defer c.PopID()
	st := state[dateState](c, c.idOf("#calendarstate"))
	loc := date.Location()
	if st.month.IsZero() {
		st.month = time.Date(date.Year(), date.Month(), 1, 12, 0, 0, 0, loc)
	}
	changed := false
	turn := func(d int) {
		st.month = st.month.AddDate(0, d, 0)
		c.changed = true
	}
	c.Size(7*32, 0).Col(func() {
		c.Row(func() {
			if c.IconButton(IconLeft, texts.PreviousMonth) {
				turn(-1)
			}
			c.Spacer()
			c.Style(Bold).Label(texts.Months[st.month.Month()-1] + " " + strconv.Itoa(st.month.Year()))
			c.Spacer()
			if c.IconButton(IconRight, texts.NextMonth) {
				turn(1)
			}
		})
		c.Spacing(2).Grid(7, nil, func() {
			for k := range 7 {
				c.Align(AlignCenter).Color(c.theme.DimText).Label(texts.Weekdays[(int(texts.FirstDay)+k)%7])
			}
			first := st.month.AddDate(0, 0, -(int(st.month.Weekday())-int(texts.FirstDay)+7)%7)
			now := time.Now().In(loc)
			same := func(a, b time.Time) bool { return a.Year() == b.Year() && a.YearDay() == b.YearDay() }
			was := *date
			for k := range 42 {
				d := first.AddDate(0, 0, k)
				i := c.add(kDay, d.Format("2006-01-02"), fHover|fFocus)
				n := &c.rec.nodes[i]
				n.text = strconv.Itoa(d.Day())
				n.on = same(d, was)
				n.sub = d.Month() != st.month.Month()
				n.val = float64(b2i(same(d, now)))
				if c.clicked == n.id || c.activated(n.id) {
					*date = time.Date(d.Year(), d.Month(), d.Day(), was.Hour(), was.Minute(), was.Second(), was.Nanosecond(), loc)
					changed = true
				}
			}
		})
	})
	if changed {
		st.month = time.Date(date.Year(), date.Month(), 1, 12, 0, 0, 0, loc)
		c.changed = true
	}
	return changed
}

// buttonID is a Button whose id is not its text
func (c *Ctx) buttonID(id, text string) bool {
	hit := c.Button(id)
	c.rec.nodes[c.lastIdx].text = text
	return hit
}
