package ui

import (
	"cmp"
	"image/color"
	"math"
	"slices"
	"strconv"
	"time"
)

// The kinds of time: a calendar of days, a timeline of tasks (a Gantt chart)

// --- The calendar ----------------------------------------------------------------------------

// CalendarOptions sets up a calendar heat map
type CalendarOptions struct {
	From, To   time.Time     // the days shown; zero: the whole years of the data
	FirstDay   time.Weekday  // the top row: Sunday (0), as GitHub's; time.Monday...
	Colors     []color.NRGBA // from little to much; nil: the theme's blues
	Levels     int           // so many steps of colour, as GitHub's 4; 0: a smooth scale
	Max        float64       // the value of the strongest colour; 0: the data's largest
	MonthLines bool          // a line between the months
	NoLegend   bool
}

type calendarData struct {
	days  map[int]float64 // by the day's number since 1970
	first map[int]int     // the first place in the days given of each day: the hit's index
	o     CalendarOptions
}

// dayNumber is the day of a time, in its own zone, as days since 1970-01-01
func dayNumber(t time.Time) int {
	y, m, dd := t.Date()
	return int(time.Date(y, m, dd, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func dayTime(n int) time.Time { return time.Unix(int64(n)*86400, 0).UTC() }

// Calendar colours the days, a cell each, in columns of weeks and rows of
// weekdays, a block a year (the activity of a year, as GitHub's). The
// values of the same day add up; a day without one (or NaN) is empty.
// ChartResult.Index of a day is its place in days (of several values on
// one day, the first); of an empty day, -1.
func (p *Plot) Calendar(name string, days []time.Time, values []float64, o CalendarOptions) *Series {
	cd := &calendarData{days: map[int]float64{}, first: map[int]int{}, o: o}
	for i, t := range days {
		if i < len(values) && !math.IsNaN(values[i]) && !t.IsZero() {
			n := dayNumber(t)
			if _, ok := cd.days[n]; !ok {
				cd.first[n] = i
			}
			cd.days[n] += values[i]
		}
	}
	s := p.add(&Series{kind: sOwn, name: name, ys: values})
	for _, t := range days {
		s.labels = append(s.labels, t.Format("2006-01-02"))
	}
	s.own = &seriesOwn{area: drawCalendar, data: cd, legend: func(*chartDraw, *Series) []legendEntry { return nil }}
	return s
}

func drawCalendar(d *chartDraw, s *Series, left, top, right, bottom float64) {
	p := d.p
	cd := s.ownData().(*calendarData)
	o := cd.o
	// the days shown
	first, last := 0, -1
	if !o.From.IsZero() && !o.To.IsZero() && !o.To.Before(o.From) {
		first, last = dayNumber(o.From), dayNumber(o.To)
	} else if len(cd.days) > 0 {
		first, last = math.MaxInt, math.MinInt
		for k := range cd.days {
			first, last = min(first, k), max(last, k)
		}
		y0, y1 := dayTime(first).Year(), dayTime(last).Year()
		first = dayNumber(time.Date(y0, 1, 1, 0, 0, 0, 0, time.UTC))
		last = dayNumber(time.Date(y1, 12, 31, 0, 0, 0, 0, time.UTC))
	} else {
		y := time.Now().Year()
		first = dayNumber(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC))
		last = dayNumber(time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC))
	}
	if last-first > 200*366 { // two centuries at most
		first = last - 200*366
	}
	// the blocks: a year each
	type block struct{ from, to, start, weeks int } // start: the first day of its first week
	var blocks []block
	fd := int(o.FirstDay) % 7
	row := func(day int) int { return ((day+4)%7 - fd + 14) % 7 } // 1970-01-01 was a Thursday
	for y := dayTime(first).Year(); y <= dayTime(last).Year(); y++ {
		b := block{from: max(first, dayNumber(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC))),
			to: min(last, dayNumber(time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC)))}
		b.start = b.from - row(b.from)
		b.weeks = (b.to-b.start)/7 + 1
		blocks = append(blocks, b)
	}
	// the scale of the colours
	lo, hi := 0.0, 0.0
	for k, v := range cd.days {
		if k >= first && k <= last && finite(v) {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if o.Max != 0 {
		hi = o.Max
	}
	if hi <= lo {
		hi = lo + 1
	}
	dark := p.Theme().Dark
	empty := mixed(d.ink, d.surf, 0.07)
	colorOf := func(v float64) color.NRGBA {
		if !finite(v) || v == 0 && lo == 0 {
			return empty
		}
		f := math.Max(0, math.Min(1, (v-lo)/(hi-lo)))
		if o.Levels > 0 {
			l := math.Max(1, math.Ceil(f*float64(o.Levels)))
			f = 0
			if o.Levels > 1 {
				f = (l - 1) / float64(o.Levels-1)
			}
		}
		return rampOf(o.Colors, f, dark)
	}
	// the sizes: square cells as big as fit, the years in one column or in
	// several side by side; the older years go first when they are too many
	legendH := 0.0
	if !o.NoLegend {
		legendH = d.lh + 8
	}
	dayNames := make([]string, 7)
	dayW := 0.0
	for r := range 7 {
		dayNames[r] = texts.Weekdays[(r+fd)%7]
		dayW = math.Max(dayW, d.measure(dayNames[r], 0))
	}
	yearW := 0.0
	for _, b := range blocks {
		yearW = math.Max(yearW, d.measure(strconv.Itoa(dayTime(b.from).Year()), Bold))
	}
	monthH := d.lh + 4
	const colGap = 16.0
	// compact: the months named over the first year of a column only, the
	// years at the left of theirs, no weekdays, less room between them
	type layout struct {
		pitch   float64
		compact bool
		cols    int
	}
	weeks := 0
	labelOf := func(compact bool) float64 {
		if compact {
			return yearW + 8
		}
		return math.Max(dayW, yearW) + 8
	}
	try := func(nb, cols int, compact bool, H float64) float64 {
		n := float64((nb + cols - 1) / cols)
		pw := (right - left - float64(cols)*labelOf(compact) - float64(cols-1)*colGap) / float64(cols*weeks)
		sp := n*monthH + (n-1)*8
		if compact {
			sp = monthH + (n-1)*4
		}
		pc := math.Min(math.Min(pw, (H-sp)/(7*n)), 40)
		if pc >= 4 {
			return math.Floor(pc)
		}
		return math.Floor(pc*4) / 4
	}
	var lay layout
	hidden := 0
	for {
		weeks = 0
		for _, b := range blocks {
			weeks = max(weeks, b.weeks)
		}
		H := bottom - top - legendH
		if hidden > 0 {
			H -= d.lh + 4
		}
		nb := len(blocks)
		best := layout{pitch: -1}
		for c := 1; c <= nb; c++ {
			if pc := try(nb, c, false, H); pc > best.pitch {
				best = layout{pc, false, c}
			}
		}
		if best.pitch < 6 && nb > 1 {
			bc := layout{pitch: -1, compact: true}
			for c := 1; c <= nb; c++ {
				if pc := try(nb, c, true, H); pc >= bc.pitch { // as big: the wider, the less empty room
					bc = layout{pc, true, c}
				}
			}
			best = bc
		}
		if best.pitch >= 2.5 || nb == 1 {
			lay = best
			break
		}
		blocks = blocks[1:]
		hidden++
	}
	pitch, compact, cols := lay.pitch, lay.compact, lay.cols
	if pitch < 2 {
		return
	}
	labelW := labelOf(compact)
	rows := (len(blocks) + cols - 1) / cols
	gap := math.Max(1, math.Min(3, math.Round(pitch*0.14)))
	if pitch < 4 {
		gap = 0
	}
	cell := pitch - gap
	radius := math.Min(3, cell/4)
	// in the middle, across and down
	colW := labelW + float64(weeks)*pitch
	totalW := float64(cols)*colW + float64(cols-1)*colGap
	totalH := float64(rows)*(monthH+7*pitch) + float64(rows-1)*8
	if compact {
		totalH = monthH + float64(rows)*7*pitch + float64(rows-1)*4
	}
	totalH += legendH
	if hidden > 0 {
		totalH += d.lh + 4
	}
	xs := math.Round(left + math.Max(0, (right-left-totalW)/2))
	ys := math.Round(top + math.Max(0, (bottom-top-totalH)/2))
	// the weekdays named: as many as have room, Monday among them
	every := 1
	for float64(every)*pitch < d.lh {
		every++
	}
	monday := (int(time.Monday) - fd + 7) % 7
	hov, hovOn := d.hovered(s)
	hovX, hovY := math.NaN(), 0.0
	monthName := func(m time.Month) string {
		r := []rune(texts.Months[m-1])
		return string(r[:min(3, len(r))])
	}
	yEnd := ys
	for bi, b := range blocks {
		c, k := bi/rows, bi%rows // down a column, then the next
		x0 := xs + float64(c)*(colW+colGap) + labelW
		y := ys + float64(k)*(monthH+7*pitch+8)
		gy := y + monthH // the top of its cells
		if compact {
			y = ys
			gy = ys + monthH + float64(k)*(7*pitch+4)
		}
		year := strconv.Itoa(dayTime(b.from).Year())
		if compact {
			d.text(x0-labelW, gy+(7*pitch-d.lh)/2, year, d.ink, Bold)
		} else {
			d.text(x0-labelW, y, year, d.ink, Bold)
		}
		if every <= 3 && !compact {
			for r := monday % every; r < 7; r += every {
				d.text(x0-labelW, gy+float64(r)*pitch+(cell-d.lh)/2, dayNames[r], d.dim, 0)
			}
		}
		// the months' names above their first whole week
		lastEnd := math.Inf(-1)
		for day := b.from; day <= b.to && (!compact || k == 0); day++ {
			t := dayTime(day)
			if t.Day() != 1 && day != b.from {
				continue
			}
			col := (day - b.start) / 7
			if row(day) != 0 {
				col++
			}
			x := x0 + float64(col)*pitch
			name := monthName(t.Month())
			if w := d.measure(name, 0); x >= lastEnd+4 && x+w <= x0+float64(b.weeks)*pitch+pitch {
				d.text(x, y, name, d.dim, 0)
				lastEnd = x + w
			}
		}
		// the days
		for day := b.from; day <= b.to; day++ {
			col, r := (day-b.start)/7, row(day)
			cx, cy := x0+float64(col)*pitch, gy+float64(r)*pitch
			v, ok := cd.days[day]
			if !ok {
				v = math.NaN()
			}
			c := colorOf(v)
			if d.prog < 1 {
				c = mixColor(empty, c, d.prog)
			}
			p.Rect(cx, cy, cell, cell, radius, c)
			text, index := "—", -1
			if ok {
				text, index = valueText(&d.ch.Y, v), cd.first[day]
			}
			d.hits = append(d.hits, chartHit{series: s.name, index: index, rect: true, x0: cx, y0: cy, x1: cx + cell, y1: cy + cell,
				text: text, head: localTime(dayTime(day), "Mon, Jan 2, 2006"), col: c})
			if hovOn && hov.x0 == cx && hov.y0 == cy {
				hovX, hovY = cx, cy
			}
		}
		// the lines between the months: down the edge of each month's first day
		if o.MonthLines && gap > 0 {
			lc := mixed(d.ink, d.surf, 0.6)
			for day := b.from + 1; day <= b.to; day++ {
				if dayTime(day).Day() != 1 {
					continue
				}
				col, r := (day-b.start)/7, row(day)
				xa := x0 + float64(col)*pitch - gap/2
				yt, yr, yb := gy-gap/2, gy+float64(r)*pitch-gap/2, gy+7*pitch-gap/2
				if r == 0 {
					p.Line(xa, yt, xa, yb, -1.5, lc)
					continue
				}
				p.Polyline(-1.5, lc, xa+pitch, yt, xa+pitch, yr, xa, yr, xa, yb)
			}
		}
		yEnd = math.Max(yEnd, gy+7*pitch)
	}
	if !math.IsNaN(hovX) {
		p.StrokeRect(hovX-1, hovY-1, cell+2, cell+2, radius+1, -1.5, d.ink)
	}
	y := yEnd + 6
	// the years without room, said
	if hidden > 0 {
		a, z := dayTime(first).Year(), dayTime(blocks[0].from).Year()-1
		t := strconv.Itoa(a)
		if z > a {
			t += "–" + strconv.Itoa(z)
		}
		d.text(xs, y, d.fitText(t+" "+texts.NotShown, right-xs, 0), d.dim, 0)
		if !o.NoLegend {
			y += d.lh + 4
		}
	}
	// the legend: less ... more
	if !o.NoLegend {
		ly := y
		lt, ht := valueText(&d.ch.Y, lo), valueText(&d.ch.Y, hi)
		n := o.Levels
		if n <= 0 {
			n = 5
		}
		sw := math.Max(8, math.Min(cell, d.lh-2))
		xr := math.Min(right, xs+totalW)
		x := xr - d.measure(ht, 0) - 6 - float64(n+1)*(sw+2) - d.measure(lt, 0) - 6
		x = math.Max(left, x)
		x += d.text(x, ly, lt, d.dim, 0) + 6
		cy := ly + (d.lh-sw)/2
		if lo == 0 { // the empty days
			p.Rect(x, cy, sw, sw, math.Min(3, sw/4), empty)
			x += sw + 2
		}
		for k := range n {
			f := float64(k) / float64(max(1, n-1))
			p.Rect(x, cy, sw, sw, math.Min(3, sw/4), rampOf(o.Colors, f, dark))
			x += sw + 2
		}
		d.text(x+4, ly, ht, d.dim, 0)
	}
}

// --- The timeline -----------------------------------------------------------------------------

// Task is a row of a timeline (Gantt). A task with a zero Start is not
// planned yet: a row with its name and no bar, counted neither in its
// group's span nor in the time shown.
type Task struct {
	Name       string
	Group      string // the tasks of a group are together, under its name
	Start, End time.Time
	Milestone  bool        // a diamond at Start (also when End is Start)
	Progress   float64     // the part done, 0..1
	After      []string    // the names of the tasks it waits for: arrows from their ends
	Color      color.NRGBA // zero: its group's colour
}

// GanttOptions sets up a timeline
type GanttOptions struct {
	Today      time.Time // a line at this time; zero: none
	TodayLabel string    // its label; "": "Today"
	List       bool      // the names in a column at the left, as a plan; else on the bars
	Bottom     bool      // the axis of time under the rows; else above them
	NoArrows   bool      // without the arrows of After
	RowHeight  float64   // at most so high; 0: 30
}

type ganttData struct {
	tasks []Task
	o     GanttOptions
}

// Gantt draws tasks as bars along the time, a row each, grouped by their
// Group; their Progress darkens a part of the bar, After draws arrows,
// a Milestone is a diamond. Chart.X.Min and Max (seconds, as Times) limit
// the time shown.
func (p *Plot) Gantt(name string, tasks []Task, o GanttOptions) *Series {
	s := p.add(&Series{kind: sOwn, name: name})
	for _, t := range tasks {
		s.labels = append(s.labels, t.Name)
		s.ys = append(s.ys, t.End.Sub(t.Start).Hours()/24)
	}
	s.own = &seriesOwn{area: drawGantt, data: &ganttData{tasks, o}, legend: func(*chartDraw, *Series) []legendEntry { return nil }}
	return s
}

// unixSeconds is a time as seconds since 1970, as Times: not UnixNano,
// which overflows beyond 2262
func unixSeconds(t time.Time) float64 { return float64(t.Unix()) + float64(t.Nanosecond())/1e9 }

func drawGantt(d *chartDraw, s *Series, left, top, right, bottom float64) {
	p, ch := d.p, d.ch
	gd := s.ownData().(*ganttData)
	o := gd.o
	tasks := gd.tasks
	// the rows: the groups in the order they come, a title each
	type grow struct {
		task  int // -1: a group's title
		group int
		a, b  float64 // its time
		line  int     // where it is down: its row, or its lane when packed
	}
	var groups []string
	for _, t := range tasks {
		if t.Group != "" && !slices.Contains(groups, t.Group) {
			groups = append(groups, t.Group)
		}
	}
	times := func(t Task) (float64, float64) {
		a, b := unixSeconds(t.Start), unixSeconds(t.End)
		if t.End.IsZero() || t.Milestone {
			b = a
		}
		if b < a {
			a, b = b, a
		}
		return a, b
	}
	var rows []grow
	for i, t := range tasks {
		if t.Group == "" {
			a, b := times(t)
			rows = append(rows, grow{i, -1, a, b, 0})
		}
	}
	for gi, g := range groups {
		head := len(rows)
		rows = append(rows, grow{-1, gi, math.Inf(1), math.Inf(-1), 0})
		for i, t := range tasks {
			if t.Group == g {
				a, b := times(t)
				rows = append(rows, grow{i, gi, a, b, 0})
				if !t.Start.IsZero() { // not planned yet: not in the group's span
					rows[head].a, rows[head].b = math.Min(rows[head].a, a), math.Max(rows[head].b, b)
				}
			}
		}
	}
	for k := range rows {
		rows[k].line = k
	}
	nLines := len(rows)
	// the time shown
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, r := range rows {
		if r.task >= 0 && !tasks[r.task].Start.IsZero() {
			lo, hi = math.Min(lo, r.a), math.Max(hi, r.b)
		}
	}
	if math.IsInf(lo, 1) {
		lo, hi = float64(time.Now().Unix()), float64(time.Now().Unix())
	}
	if hi-lo < 86400 {
		lo, hi = lo-43200, hi+43200
	}
	m := (hi - lo) * 0.03
	lo, hi = lo-m, hi+m
	if ch.X.Min != 0 || ch.X.Max != 0 {
		lo, hi = ch.X.Min, ch.X.Max
	}
	if ch.X.viewOn {
		lo, hi = ch.X.view[0], ch.X.view[1]
	}
	tv := unixSeconds(o.Today)
	todayOn := !o.Today.IsZero() && tv >= lo && tv <= hi
	todayText := o.TodayLabel
	if todayText == "" {
		todayText = texts.Today
	}
	// the places: the axis, the rows, the label of today on the other side
	// (clear of the axis' labels), the names' column if they have room
	axisH := d.lh + 8
	y0, y1 := top+axisH, bottom
	if o.Bottom {
		y0, y1 = top, bottom-axisH
	}
	tagH := d.lh + 8
	if todayOn {
		if o.Bottom {
			y0 += tagH
		} else {
			y1 -= tagH
		}
	}
	if y1-y0 < 10 || len(rows) == 0 {
		return
	}
	maxRow := o.RowHeight
	if maxRow <= 0 {
		maxRow = 30
	}
	rowH := math.Min(maxRow, (y1-y0)/float64(nLines))
	if rowH >= 6 {
		rowH = math.Floor(rowH)
	}
	lfs := d.fs              // the size of the names
	labels := rowH >= d.fs+1 // a line's leading may go over the row's edge
	list := o.List
	packed := false
	// too low for a row each with its name: the tasks packed in lanes, the
	// names on the bars, smaller, the groups told by the colours alone
	if !labels {
		sf := math.Max(9, d.fs*0.85)
		mt := func(t string) float64 { w, _ := p.MeasureText(t, 0, sf); return w }
		px0, px1 := left, right-4
		if px1-px0 >= 40 {
			pxs := func(v float64) float64 { return px0 + (v-lo)/(hi-lo)*(px1-px0) }
			type ext struct {
				k      int
				ea, eb float64
			}
			var ex []ext
			for k, r := range rows {
				if r.task < 0 || tasks[r.task].Start.IsZero() {
					continue
				}
				t := tasks[r.task]
				a, b := pxs(r.a), pxs(r.b)
				w := mt(t.Name)
				var e ext
				switch {
				case t.Milestone || r.b == r.a:
					if a+12+w <= px1 || a-12-w < px0 {
						e = ext{k, a - 6, a + 12 + w}
					} else {
						e = ext{k, a - 12 - w, a + 6}
					}
				case w+12 <= b-a:
					e = ext{k, a, b}
				case b+6+w <= px1:
					e = ext{k, a, b + 6 + w}
				case a-6-w >= px0:
					e = ext{k, a - 6 - w, b}
				default:
					e = ext{k, a, px1}
				}
				ex = append(ex, e)
			}
			slices.SortStableFunc(ex, func(x, y ext) int { return cmp.Compare(x.ea, y.ea) })
			var ends []float64 // of each lane
			lane := map[int]int{}
			for _, e := range ex {
				l := slices.IndexFunc(ends, func(end float64) bool { return end+8 <= e.ea })
				if l < 0 {
					l = len(ends)
					ends = append(ends, 0)
				}
				ends[l] = e.eb
				lane[e.k] = l
			}
			if n := len(ends); n > 0 && n < nLines {
				if rh := math.Min(maxRow, (y1-y0)/float64(n)); rh >= sf*0.95 { // the letters' height is less than the font's
					var kept []grow
					for k, r := range rows {
						if l, ok := lane[k]; ok {
							r.line = l
							kept = append(kept, r)
						}
					}
					rows, nLines, rowH = kept, n, math.Floor(rh*2)/2
					labels, packed, list, lfs = true, true, false, sf
				}
			}
		}
	}
	_, llh := p.MeasureText("Ag", 0, lfs)
	mt := func(t string) float64 { w, _ := p.MeasureText(t, 0, lfs); return w }
	tx := func(x, y float64, t string, col color.NRGBA) { p.TextStyle(x, y, t, col, 0, lfs) }
	listW := 0.0
	if list && labels {
		for _, r := range rows {
			if r.task < 0 {
				listW = math.Max(listW, d.measure(groups[r.group], Bold))
			} else {
				ind := 0.0
				if r.group >= 0 {
					ind = 12
				}
				listW = math.Max(listW, ind+d.measure(tasks[r.task].Name, 0))
			}
		}
		listW = math.Min(listW+12, (right-left)*0.35)
	}
	x0, x1 := left+listW, right-4
	if x1-x0 < 40 {
		return
	}
	px := func(v float64) float64 { return x0 + (v-lo)/(hi-lo)*(x1-x0) }
	rowY := func(k int) float64 { return y0 + float64(k)*rowH }
	yEnd := rowY(nLines)
	// the bands of the groups, the grid of the time and its labels
	for _, r := range rows {
		if r.task < 0 && r.line > 0 {
			p.Line(left, rowY(r.line)+0.5, x1, rowY(r.line)+0.5, -1, d.grid)
		}
	}
	ticks, step := timeTicks(lo, hi, max(2, int((x1-x0)/110)))
	ay := top + 4
	if o.Bottom {
		ay = y1 + 6
	}
	todayL := [4]float64{} // the label of today
	if todayOn {
		w := d.measure(todayText, Bold)
		lx := math.Max(x0, math.Min(px(tv)-w/2-4, x1-w-8))
		ty := yEnd + 5
		if o.Bottom {
			ty = y0 - d.lh - 5
		}
		todayL = [4]float64{lx, ty - 2, lx + w + 8, ty + d.lh + 2}
	}
	lastEnd := math.Inf(-1)
	for _, v := range ticks {
		x := math.Round(px(v)) + 0.5
		if x < x0 || x > x1 {
			continue
		}
		p.Line(x, y0, x, yEnd, -1, d.grid)
		t := timeText(v, step)
		if ch.X.Format != nil {
			t = ch.X.Format(v)
		}
		w := d.measure(t, 0)
		lx := math.Max(x0, math.Min(x-w/2, x1-w))
		if lx < lastEnd+8 {
			continue
		}
		lastEnd = lx + w
		d.text(lx, ay, t, d.dim, 0)
	}
	axY := y0 - 0.5
	if o.Bottom {
		axY = yEnd + 0.5
	}
	p.Line(x0, axY, x1, axY, -1, d.axis)
	if listW > 0 {
		p.Line(x0-0.5, y0, x0-0.5, yEnd, -1, d.grid)
	}
	colorOf := func(i int) color.NRGBA {
		t := tasks[i]
		switch {
		case t.Color.A != 0:
			return t.Color
		case t.Group != "":
			return d.series(slices.Index(groups, t.Group))
		}
		return d.colorOf(s)
	}
	hov, hovOn := d.hovered(s)
	bh := math.Max(3, math.Round(math.Min(rowH*0.64, 22)))
	if packed {
		bh = math.Max(3, math.Round(math.Min(rowH-3, 22)))
	}
	if rowH < 6 {
		bh = math.Max(1, rowH-1)
	}
	type box struct {
		x0, x1, cy float64
		line       int
	}
	places := make([]box, len(tasks))
	for k := range places {
		places[k].cy = math.NaN()
	}
	// the hovered row lightly
	if hovOn {
		for _, r := range rows {
			if r.task == hov.index {
				p.Rect(left, rowY(r.line), x1-left, rowH, 0, mixed(d.ink, d.surf, 0.05))
			}
		}
	}
	p.Save()
	p.Clip(left, y0, right-left, yEnd-y0+1)
	for _, r := range rows {
		ry := rowY(r.line)
		cy := ry + rowH/2
		if r.task < 0 { // a group's title, and a bracket of its time
			name := groups[r.group]
			if listW > 0 {
				name = d.fitText(name, listW-8, Bold)
				d.p.TextStyle(left, cy-d.lh/2, name, d.ink, Bold, d.fs)
			}
			if math.IsInf(r.a, 1) {
				continue
			}
			bx0, bx1 := px(r.a), px(r.b)
			col := mixed(d.ink, d.surf, 0.55)
			if listW == 0 && labels {
				w := d.measure(name, Bold)
				gx := math.Max(x0+2, math.Min(bx0, x1-w))
				if rowH < d.lh+6 { // no room for the bracket under it: beside it
					d.p.TextStyle(gx, cy-d.lh/2, name, d.ink, Bold, d.fs)
					if bs := gx + w + 6; bx1-bs >= 10 {
						p.Rect(bs, cy-1.5, bx1-bs, 3, 0, col)
						p.Polygon(col, bx1, cy+1.5, bx1-4, cy+1.5, bx1, cy+5)
					}
					continue
				}
				d.p.TextStyle(gx, ry+(rowH-d.lh-6)/2, name, d.ink, Bold, d.fs)
				p.Rect(bx0, ry+(rowH+d.lh)/2-2, math.Max(1, bx1-bx0), 3, 0, col)
				continue
			}
			by := cy - 2
			p.Rect(bx0, by, math.Max(1, bx1-bx0), 4, 0, col)
			p.Polygon(col, bx0, by+4, bx0+5, by+4, bx0, by+9)
			p.Polygon(col, bx1, by+4, bx1-5, by+4, bx1, by+9)
			continue
		}
		t := tasks[r.task]
		col := colorOf(r.task)
		if list {
			ind := 0.0
			if r.group >= 0 {
				ind = 12
			}
			if labels {
				name := d.fitText(t.Name, listW-8-ind, 0)
				d.text(left+ind, cy-d.lh/2, name, d.ink, 0)
			}
		}
		if t.Start.IsZero() {
			continue
		}
		a, b := px(r.a), px(r.b)
		b = a + (b-a)*d.prog
		on := hovOn && hov.index == r.task
		head := t.Name
		if t.Group != "" {
			head = t.Group + " · " + t.Name
		}
		if t.Milestone || r.b == r.a {
			rr := math.Max(3, bh*0.55)
			if packed {
				rr = math.Max(3, math.Min(bh/2, 6))
			}
			p.Polygon(col, a, cy-rr, a+rr, cy, a, cy+rr, a-rr, cy)
			if on {
				var q Path
				q.Polyline(a, cy-rr-2, a+rr+2, cy, a, cy+rr+2, a-rr-2, cy)
				q.Close()
				p.Stroke(&q, Stroke{Width: -1.5}, d.ink)
			}
			places[r.task] = box{a - rr, a + rr, cy, r.line}
			d.hits = append(d.hits, chartHit{series: s.name, index: r.task, rect: true, x0: a - rr, y0: cy - rr, x1: a + rr, y1: cy + rr,
				text: timeSpan(r.a, r.a, hi-lo), head: head, col: col})
			if labels && !list {
				w := mt(t.Name)
				if a+rr+6+w <= x1 || a-rr-6-w < x0 {
					tx(a+rr+6, cy-llh/2, t.Name, d.ink)
				} else {
					tx(a-rr-6-w, cy-llh/2, t.Name, d.ink)
				}
			}
			continue
		}
		b = math.Max(b, a+2)
		by := math.Round(cy - bh/2)
		rad := math.Min(4, bh/3)
		light := mixed(col, d.surf, 0.42)
		if p.Theme().Dark {
			light = mixed(col, d.surf, 0.6)
		}
		done := math.Max(0, math.Min(1, t.Progress))
		if !(done > 0) {
			done = 0
		}
		if done > 0 {
			p.Rect(a, by, b-a, bh, rad, light)
			p.Save()
			p.Clip(a, by, (b-a)*done, bh)
			p.Rect(a, by, b-a, bh, rad, col)
			p.Restore()
		} else {
			p.Rect(a, by, b-a, bh, rad, col)
		}
		if on {
			p.StrokeRect(a-1.5, by-1.5, b-a+3, bh+3, rad+1.5, -1.5, d.ink)
		}
		places[r.task] = box{a, b, cy, r.line}
		text := timeSpan(r.a, r.b, hi-lo)
		if done > 0 {
			text += " · " + strconv.FormatFloat(math.Round(done*100), 'f', 0, 64) + "%"
		}
		d.hits = append(d.hits, chartHit{series: s.name, index: r.task, rect: true, x0: a, y0: by, x1: b, y1: by + bh,
			text: text, head: head, col: col})
		// its label: inside if it fits, else beside
		label := t.Name
		if list {
			label = ""
			if done > 0 {
				label = strconv.FormatFloat(math.Round(done*100), 'f', 0, 64) + "%"
			}
		}
		if label == "" || !labels {
			continue
		}
		w := mt(label)
		ty := cy - llh/2
		switch {
		case w+12 <= b-a && bh >= llh-6: // inside, in the colours of what is under it
			lx := a + 6
			if list {
				lx = a + (b-a-w)/2
			}
			split := a + (b-a)*done
			if done > 0 {
				p.Save()
				p.Clip(a, by, split-a, bh)
				tx(lx, ty, label, onFill(col))
				p.Restore()
				p.Save()
				p.Clip(split, by, b-split, bh)
				tx(lx, ty, label, onFill(light))
				p.Restore()
			} else {
				tx(lx, ty, label, onFill(col))
			}
		case list: // only inside: the arrows go out at the ends
		case b+6+w <= x1:
			tx(b+6, ty, label, d.ink)
		case a-6-w >= x0:
			tx(a-6-w, ty, label, d.ink)
		default:
			wa, wb := b-a-8, x1-b-6
			if wa > wb && bh < llh-6 { // too thin to write in
				wa = 0
			}
			label = d.fitText(label, math.Max(wa, wb), 0)
			if wa > wb {
				tx(a+4, ty, label, onFill(col))
			} else {
				tx(b+6, ty, label, d.ink)
			}
		}
	}
	// the arrows of what waits for what: out at the right, down where no
	// bar is in the way, along the edge of the row it goes to
	if !o.NoArrows && !packed && rowH >= 8 {
		ac := mixed(d.ink, d.surf, 0.5)
		byName := map[string]int{}
		for i, t := range tasks {
			if _, ok := byName[t.Name]; !ok {
				byName[t.Name] = i
			}
		}
		free := func(x float64, la, lb int) bool { // no bar at x in the rows between
			if la > lb {
				la, lb = lb, la
			}
			for _, q := range places {
				if !math.IsNaN(q.cy) && q.line > la && q.line < lb && x >= q.x0-4 && x <= q.x1+4 {
					return false
				}
			}
			return true
		}
		for i, t := range tasks {
			to := places[i]
			if math.IsNaN(to.cy) {
				continue
			}
			for _, name := range t.After {
				j, ok := byName[name]
				if !ok || j == i || math.IsNaN(places[j].cy) {
					continue
				}
				from := places[j]
				ex, ey, sx, sy := from.x1, from.cy, to.x0, to.cy
				gy := rowY(to.line) // the edge of its row, on the side of where it comes from
				if to.line < from.line {
					gy = rowY(to.line + 1)
				}
				var xy []float64
				switch {
				case sx-ex >= 14 && free(sx-8, from.line, to.line):
					mx := sx - 8
					xy = []float64{ex, ey, mx, ey, mx, sy, sx - 1, sy}
				default: // down beside its end, or past the bars in the way
					vx := ex + 6
					for _, q := range places {
						if free(vx, from.line, to.line) {
							break
						}
						if !math.IsNaN(q.cy) && q.line > min(from.line, to.line) && q.line < max(from.line, to.line) && q.x1+6 > vx {
							vx = math.Max(vx, q.x1+6)
						}
					}
					xy = []float64{ex, ey, vx, ey, vx, gy, sx - 8, gy, sx - 8, sy, sx - 1, sy}
				}
				p.Polyline(-1, ac, xy...)
				p.Polygon(ac, sx, sy, sx-5, sy-3.5, sx-5, sy+3.5)
			}
		}
	}
	// today
	if todayOn {
		x := math.Round(px(tv)) + 0.5
		col := p.Theme().Danger
		p.DashLine(x, y0, x, yEnd, -1.5, 4, col)
		p.Restore()
		p.Save()
		lx := math.Max(todayL[0], math.Min(x-1, todayL[2]-1))
		if o.Bottom {
			p.Line(lx, todayL[3], lx, y0, -1.5, col)
		} else {
			p.Line(lx, yEnd, lx, todayL[1], -1.5, col)
		}
		p.Rect(todayL[0], todayL[1], todayL[2]-todayL[0], todayL[3]-todayL[1], 4, col)
		d.text(todayL[0]+4, todayL[1]+2, todayText, onFill(col), Bold)
	}
	p.Restore()
}

// timeSpan writes a time from a to b, as precisely as the range shown needs
func timeSpan(a, b, shown float64) string {
	f := "Jan 2, 2006"
	if shown < 3*86400 {
		f = "Jan 2 15:04"
	}
	ta, tb := time.Unix(int64(math.Round(a)), 0), time.Unix(int64(math.Round(b)), 0)
	if a == b {
		return localTime(ta, f)
	}
	days := (b - a) / 86400
	var n string
	switch {
	case days < 1:
		n = strconv.FormatFloat(math.Round((b-a)/3600*10)/10, 'f', -1, 64) + " " + texts.Hours
	case days < 100:
		n = strconv.FormatFloat(math.Round(days), 'f', 0, 64) + " " + texts.Days
	case days < 730:
		n = strconv.FormatFloat(math.Round(days/30.44), 'f', 0, 64) + " " + texts.MonthsShort
	default:
		n = strconv.FormatFloat(math.Round(days/365.25*10)/10, 'f', -1, 64) + " " + texts.Years
	}
	return localTime(ta, f) + " – " + localTime(tb, f) + " (" + n + ")"
}
