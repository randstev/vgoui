package ui

import (
	"image"
	"image/color"
	"math"
)

// The layout and the painting of the widgets of controls.go, overlay.go
// and pickers.go

const switchW = 30

// switchSz is the size of a switch's track
func (c *Ctx) switchSz() image.Point {
	k := c.markK()
	return image.Pt(int(switchW*k+0.5), int(8*k+0.5)*2)
}

// measureMore is measureNode for them
func (c *Ctx) measureMore(t *tree, n *node) {
	th := &c.theme
	ch := th.ControlHeight
	f := c.fontOf(n)
	switch n.kind {
	case kSwitch:
		n.nw, n.nh = c.switchSz().X+8+c.textWf(n.text, f), max(ch, c.lineHf(f)+c.rowPad()/2, c.switchSz().Y+4)
	case kToggle:
		n.nw, n.nh = c.textWf(n.text, f)+2*th.ControlPad+c.iconRoom(n), max(ch, c.lineHf(f)+c.rowPad())
	case kSegments:
		w := 0
		for _, s := range n.items {
			w = max(w, c.textW(s)+2*th.ControlPad)
		}
		n.nw, n.nh = w*len(n.items), ch
	case kLink:
		n.nw, n.nh = c.textWf(n.text, f), c.lineHf(f)
	case kIcon, kSpinner:
		n.nw, n.nh = c.lineH(), c.lineH()
	case kFoldout:
		n.nw, n.nh = 18+c.textWf(n.text, fontSpec{f.style | Bold, f.size}), max(ch, c.lineHf(f)+c.rowPad()/2)
	case kGroup, kPopover:
		c.measureStack(t, n, true)
		if n.text != "" {
			n.nw = max(n.nw, c.textWf(n.text, fontSpec{Bold, th.FontSize})+2*n.padding())
			n.nh += c.lineH() + 4
		}
	case kToolbar, kStatusBar:
		c.measureStack(t, n, false)
	case kWrap:
		w, ok := c.wrapW[n.id]
		if !ok {
			w = 360
		}
		n.nw, n.nh = c.flow(t, n, image.Rect(0, 0, w, 0), false)
	case kToast, kDragLabel:
		n.nw, n.nh = c.textW(n.text)+24, c.lineH()+14
		if n.short != "" { // ToastAction
			n.nw += c.textWf(n.short, fontSpec{Bold, c.theme.FontSize}) + 2*toastActPad
		}
	case kTabBar:
		n.nw, n.nh = 0, ch+4
		for _, s := range n.items {
			n.nw += c.tabWidth(s)
		}
	case kSwatch:
		n.nw, n.nh = 2*ch, ch
	case kDay:
		n.nw, n.nh = 30, 26
	}
}

// iconRoom is the width of the icon of a button with its gap
func (c *Ctx) iconRoom(n *node) int {
	switch {
	case n.icon == IconNone:
		return 0
	case n.text == "":
		return c.iconSz()
	}
	return c.iconSz() + 6
}

// iconSz is the side of an icon by a text: larger with larger text
func (c *Ctx) iconSz() int { return max(16, int(16*c.theme.FontSize/13+0.5)) }

// flow puts the children of a Wrap into the box, row by row (if place),
// and returns the size it takes
func (c *Ctx) flow(t *tree, n *node, r image.Rectangle, place bool) (w, h int) {
	gap := c.gapOf(n)
	p := n.padding()
	x0, x1 := r.Min.X+p, r.Max.X-p
	y := r.Min.Y + p
	for ch := n.first; ch >= 0; {
		// what fits in the row
		x, rowH, end := x0, 0, ch
		for ; end >= 0; end = t.nodes[end].next {
			m := &t.nodes[end]
			if end != ch && x+m.nw > x1 {
				break
			}
			x += m.nw + gap
			rowH = max(rowH, m.nh)
		}
		w = max(w, x-gap-x0+2*p)
		// a Spacer takes what is left of its line; a Separator stands across it
		spacers, left := 0, x1-(x-gap)
		for k := ch; k != end; k = t.nodes[k].next {
			if m := &t.nodes[k]; m.kind == kSpacer && m.fixW == 0 {
				spacers++
			}
		}
		x = x0
		for ; ch != end; ch = t.nodes[ch].next {
			m := &t.nodes[ch]
			mw := m.nw
			if m.kind == kSpacer && m.fixW == 0 && spacers > 0 && left > 0 {
				mw += left / spacers
			}
			if place {
				top, mh := y, m.nh
				switch {
				case m.kind == kSeparator || m.align == AlignFill:
					mh = rowH
				case m.align == AlignStart:
				case m.align == AlignEnd:
					top += rowH - m.nh
				default:
					top += (rowH - m.nh) / 2
				}
				c.place(t, ch, image.Rect(x, top, min(x+mw, max(x1, x)), top+mh))
			}
			x += mw + gap
		}
		y += rowH
		if ch >= 0 {
			y += gap
		}
	}
	return w, y + p - r.Min.Y
}

// placeMore is place for them; in is the box without the padding
func (c *Ctx) placeMore(t *tree, n *node, r, in image.Rectangle) {
	switch n.kind {
	case kGroup:
		if n.text != "" {
			in.Min.Y += c.lineH() + 4
		}
		c.placeStack(t, n, in, true, 0)
	case kPopover:
		c.placeStack(t, n, in, true, 0)
	case kToolbar, kStatusBar:
		c.placeStack(t, n, in, false, 0)
	case kWrap:
		if w, ok := c.wrapW[n.id]; !ok || w != r.Dx() {
			c.wrapW[n.id] = r.Dx()
			c.relayout = true
		}
		c.flow(t, n, r, true)
	}
}

// placeRoot puts the bars of the window across it, without its padding,
// and the rest between them
func (c *Ctx) placeRoot(t *tree, n *node, r, in image.Rectangle) {
	first, last := n.first, n.last
	for n.first >= 0 {
		m := &t.nodes[n.first]
		if m.kind != kMenuBar && m.kind != kToolbar {
			break
		}
		c.place(t, n.first, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+m.nh))
		r.Min.Y += m.nh
		in.Min.Y += m.nh
		n.first = m.next
	}
	if last >= 0 && n.first >= 0 && t.nodes[last].kind == kStatusBar {
		m := &t.nodes[last]
		c.place(t, last, image.Rect(r.Min.X, r.Max.Y-m.nh, r.Max.X, r.Max.Y))
		in.Max.Y -= m.nh
		// the one before it ends the rest
		if n.first == last {
			n.first = first
			return
		}
		prev := n.first
		for t.nodes[prev].next != last {
			prev = t.nodes[prev].next
		}
		t.nodes[prev].next = -1
		c.placeStack(t, n, in, true, 0)
		t.nodes[prev].next = last
	} else if n.first >= 0 {
		c.placeStack(t, n, in, true, 0)
	}
	n.first = first
}

// mixed is k of a over b
// alike tells whether two colours are too alike to tell one on the other
func alike(a, b color.NRGBA) bool {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return d(a.R, b.R)+d(a.G, b.G)+d(a.B, b.B) < 90
}

func mixed(a, b color.NRGBA, k float64) color.NRGBA { return mixColor(b, a, k) }

// paintMore is paintNode for them
func (c *Ctx) paintMore(p *painter, n *node, hot, pressed, focused bool, text color.NRGBA) {
	th := &c.theme
	r := n.r
	f := c.fontOf(n)
	lh := c.lineHf(f)
	cy := float64(r.Min.Y) + float64(r.Dy())/2
	switch n.kind {
	case kSwitch:
		sz, k := c.switchSz(), c.markK()
		h := float64(sz.Y) / 2
		b := rectF{float64(r.Min.X), cy - h, float64(r.Min.X + sz.X), cy + h}
		kx := b.x0 + h
		if n.on {
			p.fillF(b, h, th.Accent)
			kx = b.x1 - h
			p.fillF(rectF{kx - 5*k, cy - 5*k, kx + 5*k, cy + 5*k}, 5*k, th.AccentText)
		} else {
			p.fillF(b, h, th.Field)
			p.add(item{op: opStroke, r: b, rad: h, w: 1, col: th.DimText})
			p.fillF(rectF{kx - 4*k, cy - 4*k, kx + 4*k, cy + 4*k}, 4*k, th.DimText)
		}
		if focused {
			p.add(item{op: opStroke, r: rectF{b.x0 - 2, b.y0 - 2, b.x1 + 2, b.y1 + 2}, rad: h + 2, w: 1, col: th.Accent})
		}
		p.textMnemF(b.x1+8, center(r, lh), n.text, n.mnem, text, f)
	case kToggle:
		c.paintButton(p, n, hot, pressed, focused, text)
	case kSegments:
		c.paintSegments(p, n, hot, focused, text)
	case kLink:
		col := th.Accent
		if n.col.A != 0 {
			col = n.col
		}
		if n.flags&fDisabled != 0 {
			col = th.DimText
		}
		p.textF(float64(r.Min.X), center(r, lh), n.text, col, f)
		if hot || focused {
			asc, _ := c.lineMetrics(f)
			y := math.Round(center(r, lh) + asc + 2)
			p.fillF(rectF{float64(r.Min.X), y, float64(r.Max.X), y + 1}, 0, col)
		}
	case kIcon:
		if n.col.A != 0 {
			text = n.col
		}
		drawIcon(p, Icon(n.ival), r, text)
	case kSpinner:
		rad := float64(min(r.Dx(), r.Dy()))/2 - 2
		cx := float64(r.Min.X) + float64(r.Dx())/2
		for k := range 8 {
			s, co := math.Sincos(float64(k) * math.Pi / 4)
			col := th.Accent
			col.A = uint8(40 + 215*((k-n.ival+15)%8)/7)
			d := rad / 4
			p.fillF(rectF{cx + co*rad - d, cy + s*rad - d, cx + co*rad + d, cy + s*rad + d}, d, col)
		}
	case kFoldout:
		if hot {
			p.fill(r, th.Radius, th.ControlHover)
		}
		x := float64(r.Min.X) + 8
		if n.on {
			p.line(x-4, cy-2, x, cy+2, 1.5, text)
			p.line(x, cy+2, x+4, cy-2, 1.5, text)
		} else {
			p.line(x-2, cy-4, x+2, cy, 1.5, text)
			p.line(x+2, cy, x-2, cy+4, 1.5, text)
		}
		f.style |= Bold
		p.textF(float64(r.Min.X)+18, center(r, lh), n.text, text, f)
		if focused {
			p.stroke(r, th.Radius, 1, th.Accent)
		}
	case kGroup:
		if st := c.theme.Styles.Group.Fill; st.A != 0 || n.look != nil && n.look.style != nil && n.look.style.Fill.A != 0 {
			p.fill(r, th.Radius+2, th.Control)
		}
		p.stroke(r, th.Radius+2, 1, th.Border)
		if n.text != "" {
			p.textF(float64(r.Min.X+n.padding()), float64(r.Min.Y+n.padding()-2), n.text, th.Text, fontSpec{Bold, th.FontSize})
		}
	case kToolbar:
		p.fill(r, 0, mixed(th.Control, th.Background, 0.6))
		p.fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), 0, th.Border)
	case kStatusBar:
		p.fill(r, 0, mixed(th.Control, th.Background, 0.6))
		p.fill(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), 0, th.Border)
	case kPopover:
		p.fill(r.Add(image.Pt(0, 2)), th.Radius+1, color.NRGBA{0, 0, 0, 40})
		p.fill(r, th.Radius, th.Popup)
		p.stroke(r, th.Radius, 1, th.Border)
	case kToast, kDragLabel:
		p.fill(r.Add(image.Pt(0, 2)), th.Radius+3, color.NRGBA{0, 0, 0, 40})
		p.fill(r, th.Radius+2, th.Tooltip)
		p.text(float64(r.Min.X+12), center(r, c.lineH()), n.text, th.TooltipText)
		if n.short != "" {
			c.paintToastAction(p, n, hot)
		}
	case kTabBar:
		c.paintTabBar(p, n, hot, focused)
	case kSwatch:
		p.fill(r, th.Radius, rgb(0xFFFFFF))
		if n.col.A != 255 {
			checker(p, r.Inset(1))
		}
		p.fill(r, th.Radius, n.col)
		bc := th.Border
		if focused || hot {
			bc = th.Accent
		}
		p.stroke(r, th.Radius, 1, bc)
	case kDay:
		col := text
		if n.sub { // another month's
			col = th.DimText
		}
		if n.on {
			p.fill(r, th.Radius, th.Accent)
			col = th.AccentText
		} else if hot {
			p.fill(r, th.Radius, th.ControlHover)
		}
		if n.val == 1 || focused { // today
			p.stroke(r, th.Radius, 1, th.Accent)
		}
		p.text(float64(r.Min.X)+(float64(r.Dx())-c.measure(n.text, c.defaultFont()))/2, center(r, c.lineH()), n.text, col)
	}
}

func (c *Ctx) paintSegments(p *painter, n *node, hot, focused bool, text color.NRGBA) {
	th := &c.theme
	r := n.r
	lh := c.lineH()
	p.fill(r, th.Radius, th.Control)
	k := len(n.items)
	old := p.clip
	for j, s := range n.items {
		sr := image.Rect(r.Min.X+r.Dx()*j/k, r.Min.Y, r.Min.X+r.Dx()*(j+1)/k, r.Max.Y)
		col := text
		switch {
		case j == n.ival:
			p.fill(sr, th.Radius, th.Accent)
			col = th.AccentText
		case hot && c.ptrIn(n.r).In(sr):
			p.fill(sr, th.Radius, th.ControlHover)
		}
		if j > 0 && j != n.ival && j-1 != n.ival {
			p.fill(image.Rect(sr.Min.X, sr.Min.Y+5, sr.Min.X+1, sr.Max.Y-5), 0, th.Border)
		}
		p.clip = old.Intersect(sr)
		s = c.elide(s, sr.Dx()-8, c.defaultFont()) // squeezed: cut, not run into the next
		p.text(float64(sr.Min.X)+(float64(sr.Dx())-c.measure(s, c.defaultFont()))/2, center(sr, lh), s, col)
		p.clip = old
	}
	bc := th.Border
	if focused {
		bc = th.Accent
	}
	p.stroke(r, th.Radius, 1, bc)
}

func (c *Ctx) paintTabBar(p *painter, n *node, hot, focused bool) {
	th := &c.theme
	r := n.r
	p.fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), 0, th.Border)
	old := p.clip
	for j, s := range n.items {
		tb := c.tabBox(r, n.items, j)
		over := hot && c.ptrIn(n.r).In(tb)
		col := th.DimText
		switch {
		case j == n.ival:
			p.fill(tb, 0, th.Field)
			p.fill(image.Rect(tb.Min.X, tb.Min.Y, tb.Max.X, tb.Min.Y+2), 0, th.Accent)
			col = th.Text
		case over:
			p.fill(tb, 0, th.ControlHover)
		}
		p.fill(image.Rect(tb.Max.X-1, tb.Min.Y+4, tb.Max.X, tb.Max.Y-4), 0, th.Border)
		cb := tabCrossBox(tb)
		tr := image.Rect(tb.Min.X+th.ControlPad, tb.Min.Y, cb.Min.X-2, tb.Max.Y)
		p.clip = old.Intersect(tr)
		p.text(float64(tr.Min.X), center(tr, c.lineH()), c.elide(s, tr.Dx(), c.defaultFont()), col)
		p.clip = old
		if (over || j == n.ival) && tb.Dx() > 40 {
			if over && c.ptrIn(n.r).In(cb) {
				p.fill(cb, th.Radius, th.ControlPressed)
			}
			drawIcon(p, IconClose, cb.Inset(2), col)
		}
	}
	if focused && n.ival >= 0 && n.ival < len(n.items) {
		p.stroke(c.tabBox(r, n.items, n.ival), 0, 1, th.Accent)
	}
}

// checker is the pattern under a see-through colour
func checker(p *painter, r image.Rectangle) {
	for y := r.Min.Y; y < r.Max.Y; y += 5 {
		for x := r.Min.X + (y-r.Min.Y)/5%2*5; x < r.Max.X; x += 10 {
			p.fill(image.Rect(x, y, x+5, y+5).Intersect(r), 0, rgb(0xC8C8C8))
		}
	}
}

// paintButton draws a button: its icon, its text, pressed while on
func (c *Ctx) paintButton(p *painter, n *node, hot, pressed, focused bool, text color.NRGBA) {
	th := &c.theme
	r := n.r
	bg, bc := th.Control, th.Border
	switch {
	case n.primary && n.flags&fDisabled == 0:
		bg, text = th.Accent, th.AccentText
		if pressed {
			bg = mixed(color.NRGBA{0, 0, 0, 255}, bg, 0.2)
		} else if hot {
			bg = mixed(color.NRGBA{255, 255, 255, 255}, bg, 0.12)
		}
		bc = bg
	case pressed:
		bg = th.ControlPressed
	case n.on:
		bg = mixed(th.Accent, th.Control, 0.25)
		bc = th.Accent
	case hot:
		bg = th.ControlHover
	}
	p.fill(r, th.Radius, bg)
	if focused {
		bc = th.Accent
	}
	p.stroke(r, th.Radius, 1, bc)
	if focused && n.primary {
		p.stroke(r.Inset(2), th.Radius-1, 1, th.AccentText)
	} else if focused && alike(bg, th.Accent) { // a ring of the accent on a fill of it: one inside in the text's colour
		p.stroke(r.Inset(2), th.Radius-1, 1, text)
	}
	f := c.fontOf(n)
	room := c.iconRoom(n)
	s := c.elide(n.text, r.Dx()-room-4, f)
	x := float64(r.Min.X) + (float64(r.Dx()-room)-c.measure(s, f))/2
	if n.icon != IconNone {
		is := c.iconSz()
		y := r.Min.Y + (r.Dy()-is)/2
		drawIcon(p, n.icon, image.Rect(int(x), y, int(x)+is, y+is), text)
	}
	p.textMnemF(x+float64(room), center(r, c.lineHf(f)), s, n.mnemIn(s), text, f)
}

// elide cuts s to fit the width w, with an ellipsis
func (c *Ctx) elide(s string, w int, f fontSpec) string {
	if s == "" || c.measure(s, f) <= float64(w)+1 {
		return s
	}
	offs, xs := c.logicalX(s, f)
	room := float64(w) - c.measure("…", f)
	for k := len(offs) - 1; k > 0; k-- {
		if xs[k] <= room {
			return s[:offs[k]] + "…"
		}
	}
	return "…"
}
