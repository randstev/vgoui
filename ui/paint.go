package ui

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"
	"unicode/utf8"
)

// The shown tree becomes a display list. It is compared with the list
// the buffer holds: an item in only one of them damages its box; only the
// damaged rectangles are cleared and drawn again.

type op uint8

const (
	opFill op = iota
	opStroke
	opText
	opLine
	opImage
	opPath     // a path filled
	opPathLine // a path stroked
	opGradient
	opLayer    // a list of items kept by a canvas
	opUnderlay // a picture shown under the window's own: the box is made transparent
	opGlyph    // a glyph of a built-in font by its number (rad), at the top-left of its line
)

// item is one thing to draw, in logical pixels; for opLine r holds the
// two ends
type item struct {
	op   op
	font FontStyle
	col  color.NRGBA
	r    rectF
	rad  float64
	w    float64 // stroke width, line width, text size
	text string
	x    *itemMore
	ver  int // the version of an image's pixels
	clip image.Rectangle

	box  image.Rectangle // in device pixels, clipped
	hash uint64
}

// itemMore is what only some items have
type itemMore struct {
	img     image.Image // opImage
	quick   bool        // opImage: from its halvings, the part shown (a zoom)
	shown   *shownImage
	square  bool // the pixels of an enlarged image are squares
	path    *Path
	evenOdd bool
	dash    []float64
	phase   float64
	butt    bool
	col2    color.NRGBA // opGradient: to
	across  bool        // opGradient: to the right
	layer   *canvasLayer
	under   Underlay // opUnderlay
}

type displayList struct {
	items []item
	order []int // indices sorted by hash
}

func rf(r image.Rectangle) rectF {
	return rectF{float64(r.Min.X), float64(r.Min.Y), float64(r.Max.X), float64(r.Max.Y)}
}

// hasher mixes numbers into a hash
type hasher uint64

func (h *hasher) put(v uint64) {
	x := (uint64(*h) ^ v) * 0x9E3779B97F4A7C15
	*h = hasher(x ^ x>>29)
}

func (h *hasher) float(v float64) { h.put(math.Float64bits(v)) }

func (h *hasher) color(c color.NRGBA) {
	h.put(uint64(c.R) | uint64(c.G)<<8 | uint64(c.B)<<16 | uint64(c.A)<<24)
}

func (h *hasher) str(s string) {
	h.put(uint64(len(s)))
	for ; len(s) >= 8; s = s[8:] {
		h.put(uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
			uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56)
	}
	for i := 0; i < len(s); i++ {
		h.put(uint64(s[i]))
	}
}

func (it *item) computeHash() {
	h := hasher(fnvOffset)
	h.put(uint64(it.op) | uint64(it.font)<<8)
	h.float(it.r.x0)
	h.float(it.r.y0)
	h.float(it.r.x1)
	h.float(it.r.y1)
	h.float(it.rad)
	h.float(it.w)
	h.color(it.col)
	h.put(uint64(uint32(it.clip.Min.X)) | uint64(uint32(it.clip.Min.Y))<<32)
	h.put(uint64(uint32(it.clip.Max.X)) | uint64(uint32(it.clip.Max.Y))<<32)
	h.str(it.text)
	if x := it.x; x != nil {
		if x.shown != nil {
			h.put(x.shown.id)
		}
		h.put(uint64(b2i(x.square)) | uint64(b2i(x.evenOdd))<<1 | uint64(b2i(x.butt))<<2 | uint64(b2i(x.across))<<3 |
			uint64(b2i(x.quick))<<4)
		h.color(x.col2)
		h.float(x.phase)
		for _, d := range x.dash {
			h.float(d)
		}
		if x.path != nil {
			h.str(string(x.path.ops))
			for _, v := range x.path.pts {
				h.float(v)
			}
		}
	}
	it.hash = uint64(h)
}

// painter records the items of one display list
type painter struct {
	c     *Ctx
	dl    *displayList
	clip  image.Rectangle
	scale float64
	bound image.Rectangle // the device image
	flip  *rtlFlip        // right to left: what a widget paints is mirrored (rtl.go)
}

func (p *painter) add(it item) {
	it.clip = p.clip
	if p.flip != nil {
		p.flipItem(&it)
	}
	var b rectF
	switch it.op {
	case opLine:
		hw := it.w/2 + 1
		b = rectF{math.Min(it.r.x0, it.r.x1) - hw, math.Min(it.r.y0, it.r.y1) - hw, math.Max(it.r.x0, it.r.x1) + hw, math.Max(it.r.y0, it.r.y1) + hw}
	case opText:
		// glyphs and ClearType reach a little beyond the advances
		f := fontSpec{it.font, it.w}
		_, lh := p.c.lineMetrics(f)
		m := 3 + lh/4
		b = rectF{it.r.x0 - m, it.r.y0 - 1, it.r.x0 + p.c.measure(it.text, f) + m, it.r.y0 + lh + 2}
	case opGlyph: // a ligature reaches back over the signs before it
		b = rectF{it.r.x0 - 3*it.w, it.r.y0 - 1, it.r.x0 + 2*it.w, it.r.y0 + it.w*1.6 + 2}
	case opPath, opPathLine: // r is the box of the path
		hw := it.w/2 + 1
		b = rectF{it.r.x0 - hw, it.r.y0 - hw, it.r.x1 + hw, it.r.y1 + hw}
	default:
		b = it.r
	}
	lb := b.bounds().Intersect(it.clip)
	if lb.Empty() {
		return
	}
	s := p.scale
	it.box = image.Rect(int(math.Floor(float64(lb.Min.X)*s))-1, int(math.Floor(float64(lb.Min.Y)*s))-1,
		int(math.Ceil(float64(lb.Max.X)*s))+1, int(math.Ceil(float64(lb.Max.Y)*s))+1).Intersect(p.bound)
	if it.box.Empty() {
		return
	}
	if it.op == opImage {
		it.x.shown = p.c.imageOf(it.x.img)
		it.ver = imageVersion(it.x.img)
		it.x.quick = it.x.shown.quick(imageBox(rectF{it.r.x0 * s, it.r.y0 * s, it.r.x1 * s, it.r.y1 * s}).Size(), p.c.paints)
	}
	if it.op == opUnderlay {
		p.addUnderlay(&it)
	}
	it.computeHash()
	p.dl.items = append(p.dl.items, it)
}

func (p *painter) fill(r image.Rectangle, rad float64, col color.NRGBA) {
	p.add(item{op: opFill, r: rf(r), rad: rad, col: col})
}

func (p *painter) fillF(r rectF, rad float64, col color.NRGBA) {
	p.add(item{op: opFill, r: r, rad: rad, col: col})
}

func (p *painter) stroke(r image.Rectangle, rad, w float64, col color.NRGBA) {
	p.add(item{op: opStroke, r: rf(r), rad: rad, w: w, col: col})
}

func (p *painter) line(x0, y0, x1, y1, w float64, col color.NRGBA) {
	p.add(item{op: opLine, r: rectF{x0, y0, x1, y1}, w: w, col: col})
}

// textMnem draws a label and, when the cues are on, underlines its mnemonic
func (p *painter) textMnem(x, y float64, s string, mnem int, col color.NRGBA) {
	p.text(x, y, s, col)
	if mnem < 0 || mnem >= len(s) || !(p.c.altDown || p.c.menu.kbd) {
		return
	}
	_, size := utf8.DecodeRuneInString(s[mnem:])
	f := p.c.defaultFont()
	var x0, x1 float64
	for _, v := range p.c.selSpans(s, mnem, mnem+size, f) {
		x0, x1 = x+v[0], x+v[1]
	}
	if p.flip != nil { // the text keeps its order: the line goes where its letter is
		w := p.c.measure(s, f)
		x0, x1 = 2*x+w-x1, 2*x+w-x0
	}
	asc, _ := p.c.lineMetrics(f)
	uy := math.Round(y + asc + 2)
	p.fillF(rectF{x0, uy, x1, uy + 1}, 0, col)
}

func (p *painter) text(x, y float64, s string, col color.NRGBA) {
	p.textF(x, y, s, col, p.c.defaultFont())
}

// textF draws s in the font with the top-left of its line at (x, y)
func (p *painter) textF(x, y float64, s string, col color.NRGBA, f fontSpec) {
	if s == "" {
		return
	}
	// whole device pixels: hinted text stays sharp
	sc := p.scale
	x, y = math.Round(x*sc)/sc, math.Round(y*sc)/sc
	p.add(item{op: opText, r: rectF{x, y, x, y}, w: f.size, font: f.style, col: col, text: s})
}

// keepsRing tells what shows its focus after a click too: where the keys
// go on to type or to choose
func keepsRing(k kind) bool {
	switch k {
	case kTextBox, kEditor: // a list, a tree, a table: by the colour of the selection
		return true
	}
	return false
}

// paint is the window's OnPaint: img keeps the last frame
func (c *Ctx) paint(img *image.RGBA) {
	if len(c.shown.nodes) <= rootOverlay || len(img.Pix) == 0 {
		return
	}
	t0 := clock()
	c.paints++
	scale := c.win.Scale()
	if scale <= 0 {
		scale = 1
	}
	if scale != c.scale {
		// another screen: text is measured anew, so the layout is made again
		c.runView()
	}
	full := c.themeChange || img.Rect.Size() != c.lastSize || &img.Pix[0] != c.lastPix || scale != c.lastScale
	c.themeChange = false
	c.lastSize, c.lastPix, c.lastScale = img.Rect.Size(), &img.Pix[0], scale

	dl := c.building
	dl.items = dl.items[:0]
	p := &painter{c: c, dl: dl, scale: scale, bound: img.Rect}
	p.clip = c.shown.nodes[rootMain].r
	c.paintNode(p, rootMain)
	p.clip = c.shown.nodes[rootMain].r
	c.paintNode(p, rootOverlay)

	if full {
		c.damage = append(c.damage[:0], img.Rect)
	} else {
		c.damage = c.diffLists(c.drawn, dl, c.damage[:0])
		c.damage = mergeRects(c.damage)
	}
	cv := &c.cv
	cv.img = img
	c.drawAllDamage(cv, dl.items, c.damage, scale) // rasterpar.go
	cv.img = nil
	c.win.SetDamage(c.damage)
	c.tellUnderlays()
	c.refreshPopouts()
	c.drawn, c.building = dl, c.drawn
	c.sweepImages()
	c.stats.Items = len(dl.items)
	c.stats.Damage = append(c.stats.Damage[:0], c.damage...)
	if len(c.damage) > 0 {
		c.stats.Frames++
	}
	c.stats.Paint = clock() - t0
	c.schedule()
}

// drawItems draws the items that show in the rectangle d of the buffer
func (c *Ctx) drawItems(cv *canvas, items []item, d image.Rectangle, scale float64) {
	for k := range items {
		it := &items[k]
		if !it.box.Overlaps(d) {
			continue
		}
		if it.op == opLayer {
			c.drawItems(cv, it.x.layer.list.items, d, scale)
			continue
		}
		cl := image.Rect(int(math.Floor(float64(it.clip.Min.X)*scale)), int(math.Floor(float64(it.clip.Min.Y)*scale)),
			int(math.Ceil(float64(it.clip.Max.X)*scale)), int(math.Ceil(float64(it.clip.Max.Y)*scale)))
		cv.clip = d.Intersect(cl)
		c.drawItem(cv, it, scale)
	}
}

func (c *Ctx) drawItem(cv *canvas, it *item, s float64) {
	r := rectF{it.r.x0 * s, it.r.y0 * s, it.r.x1 * s, it.r.y1 * s}
	if c.par.on && (it.op == opText || it.op == opGlyph || it.op == opImage) {
		c.par.lazy.Lock() // their caches: one goroutine at a time (rasterpar.go)
		defer c.par.lazy.Unlock()
	}
	switch it.op {
	case opFill:
		cv.fillRRect(r, it.rad*s, it.col)
	case opStroke:
		cv.strokeRRect(r, it.rad*s, it.w*s, it.col)
	case opLine:
		cv.line(r.x0, r.y0, r.x1, r.y1, it.w*s, it.col)
	case opText:
		c.fonts.face(it.font, it.w*s).draw(cv.img, it.text, it.col, r.x0, r.y0, cv.clip)
	case opGlyph:
		glyphFaceOf(it.font, it.w*s).draw(cv.img, int(it.rad), it.col, r.x0, r.y0, cv.clip)
	case opImage:
		if it.rad > 0 {
			cv.imageRoundQuick(it.x.img, it.x.shown, r, it.x.square, it.x.quick, it.rad*s)
		} else {
			cv.imageQuick(it.x.img, it.x.shown, r, it.x.square, it.x.quick)
		}
	case opUnderlay:
		cv.erase(r)
	case opPath:
		cv.fillPath(it.x.path, s, it.col, it.x.evenOdd)
	case opPathLine:
		cv.strokePath(it.x.path, s, it.w*s, it.x.dash, it.x.phase, it.x.butt, it.col)
	case opGradient:
		cv.gradient(r, it.col, it.x.col2, !it.x.across)
	}
}

// diffLists compares the two lists: the boxes of the items in one of them
// only, of those that changed places with another, and the part of an
// image that changed. The lists are mostly the same from frame to frame:
// what they share at the start and the end is passed over.
func (c *Ctx) diffLists(old, cur *displayList, out []image.Rectangle) []image.Rectangle {
	a, b := old.items, cur.items
	same := func(x, y *item) bool {
		if x.hash != y.hash {
			return false
		}
		if y.op == opImage && x.ver != y.ver {
			out = append(out, y.imageDamage(x.ver, c.lastScale))
		}
		return true
	}
	for len(a) > 0 && len(b) > 0 && same(&a[0], &b[0]) {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && same(&a[len(a)-1], &b[len(b)-1]) {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	if len(a) == 0 && len(b) == 0 {
		return out
	}
	old.order, cur.order = sortItems(old.order, a), sortItems(cur.order, b)
	// was[k] is where the item b[k] was in a, -1 if it was not there
	was := make([]int, len(b))
	for k := range was {
		was[k] = -1
	}
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case j >= len(b) || i < len(a) && a[old.order[i]].hash < b[cur.order[j]].hash:
			out = append(out, a[old.order[i]].box)
			i++
		case i >= len(a) || a[old.order[i]].hash != b[cur.order[j]].hash:
			out = append(out, b[cur.order[j]].box)
			j++
		default:
			same(&a[old.order[i]], &b[cur.order[j]])
			was[cur.order[j]] = old.order[i]
			i++
			j++
		}
	}
	// an item that was under one it now covers
	top := -1
	for k, w := range was {
		if w < 0 {
			continue
		}
		if w < top {
			out = append(out, b[k].box)
		}
		top = max(top, w)
	}
	return out
}

func sortItems(order []int, items []item) []int {
	order = order[:0]
	for i := range items {
		order = append(order, i)
	}
	slices.SortFunc(order, func(x, y int) int {
		if c := cmp.Compare(items[x].hash, items[y].hash); c != 0 {
			return c
		}
		return x - y
	})
	return order
}

// imageDamage is the part of an image's box, in device pixels, changed
// since the version
func (it *item) imageDamage(from int, scale float64) image.Rectangle {
	img := it.x.img
	sb := img.Bounds()
	ch := imageDamage(img, from).Intersect(sb).Sub(sb.Min)
	dr := imageBox(rectF{it.r.x0 * scale, it.r.y0 * scale, it.r.x1 * scale, it.r.y1 * scale})
	if from == 0 && !it.x.square && dr.Size() != sb.Size() {
		return it.box // it was scaled the slow way, as one that does not change
	}
	kx, ky := float64(dr.Dx())/float64(sb.Dx()), float64(dr.Dy())/float64(sb.Dy())
	// the smooth scaling reaches a pixel of the image further
	r := rectF{float64(ch.Min.X-1) * kx, float64(ch.Min.Y-1) * ky, float64(ch.Max.X+1) * kx, float64(ch.Max.Y+1) * ky}
	return r.bounds().Add(dr.Min).Intersect(it.box)
}

// mergeRects makes the rectangles disjoint and few. Two that together
// fill most of what covers both become one; of others that overlap, like
// the lines of a cross, one is cut around the other, so that a thin cross
// over a whole canvas does not become all of the canvas.
func mergeRects(rs []image.Rectangle) []image.Rectangle {
	if len(rs) < 2 {
		return rs
	}
	join := func(i, j int) { // i < j
		rs[i] = rs[i].Union(rs[j])
		rs = append(rs[:j], rs[j+1:]...)
	}
	if len(rs) > 64 {
		// a great many: first what is next to one another in the list
		n := 0
		per := (len(rs) + 63) / 64
		for k := 0; k < len(rs); k += per {
			u := rs[k]
			for _, r := range rs[k:min(k+per, len(rs))] {
				u = u.Union(r)
			}
			rs[n] = u
			n++
		}
		rs = rs[:n]
	}
	for { // the pair that wastes least, till there is none worth it
		bi, bj, least := -1, -1, 0
		for j := range rs {
			for i := range j {
				u, sum := rectArea(rs[i].Union(rs[j])), rectArea(rs[i])+rectArea(rs[j])
				w := u - sum
				if (w <= u/4 || len(rs) > 8) && (bi < 0 || w < least) {
					bi, bj, least = i, j, w
				}
			}
		}
		if bi < 0 {
			break
		}
		join(bi, bj)
	}
	var out []image.Rectangle
	var insert func(r image.Rectangle, k int)
	insert = func(r image.Rectangle, k int) { // what of r none of out[k:] covers
		for ; k < len(out) && !r.Empty(); k++ {
			if x := out[k].Intersect(r); !x.Empty() {
				insert(image.Rect(r.Min.X, r.Min.Y, r.Max.X, x.Min.Y), k+1)
				insert(image.Rect(r.Min.X, x.Max.Y, r.Max.X, r.Max.Y), k+1)
				insert(image.Rect(r.Min.X, x.Min.Y, x.Min.X, x.Max.Y), k+1)
				insert(image.Rect(x.Max.X, x.Min.Y, r.Max.X, x.Max.Y), k+1)
				return
			}
		}
		if !r.Empty() {
			out = append(out, r)
		}
	}
	for _, r := range rs {
		insert(r, 0)
	}
	return append(rs[:0], out...)
}

func rectArea(r image.Rectangle) int { return r.Dx() * r.Dy() }

// --- The widgets' pictures ----------------------------------------------------------

func center(r image.Rectangle, h int) float64 { return float64(r.Min.Y) + float64(r.Dy()-h)/2 }

func (c *Ctx) paintNode(p *painter, i int32) {
	if n := &c.shown.nodes[i]; n.look != nil || c.styled {
		c.inLook(n, func() {
			if n.look != nil && n.look.theme != nil && n.kind == kCol {
				p.fill(n.r, 0, c.theme.Background)
			}
			c.paintNodeIn(p, i)
		})
		return
	}
	c.paintNodeIn(p, i)
}

func (c *Ctx) paintNodeIn(p *painter, i int32) {
	t := c.shown
	n := &t.nodes[i]
	if (n.kind == kTableCell || n.kind == kTableHead) && !n.inner.Empty() { // a part of the table's
		saved := p.clip
		p.clip = p.clip.Intersect(n.inner)
		defer func() { p.clip = saved }()
	}
	if n.out {
		return
	}
	th := &c.theme
	hot := c.hot == n.id && (c.active == 0 || c.active == n.id)
	pressed := c.active == n.id && c.hot == n.id
	focused := c.focus == n.id && (c.focusRing || keepsRing(n.kind) || n.kind == kButton && c.modal != 0)
	lh := c.lineH()
	r := n.r
	cy := float64(r.Min.Y) + float64(r.Dy())/2
	disabled := n.flags&fDisabled != 0
	text := th.Text
	if disabled {
		text = th.DimText
		hot, pressed = false, false
	}

	if n.kind.box() && n.look != nil && n.look.style != nil {
		c.paintBox(p, i, n.look.style)
	}
	unflip := c.rtlPaint(p, i) // rtl.go
	switch n.kind {
	case kLabel:
		f := c.fontOf(n)
		if n.col.A != 0 {
			text = n.col
		}
		s := c.elide(n.text, r.Dx(), f)
		p.textMnemF(float64(r.Min.X), center(r, c.lineHf(f)), s, n.mnemIn(s), text, f)
	case kText:
		f := c.fontOf(n)
		if n.col.A != 0 {
			text = n.col
		}
		lh := c.lineHf(f)
		for k, l := range n.items {
			p.textF(float64(r.Min.X), float64(r.Min.Y+k*lh), l, text, f)
		}
	case kButton:
		c.paintButton(p, n, hot, pressed, focused, text)
	case kCombo:
		bg := th.Control
		if pressed {
			bg = th.ControlPressed
		} else if hot || n.on {
			bg = th.ControlHover
		}
		p.fill(r, th.Radius, bg)
		bc := th.Border
		if focused {
			bc = th.Accent
		}
		p.stroke(r, th.Radius, 1, bc)
		old := p.clip
		p.clip = p.clip.Intersect(image.Rect(r.Min.X, r.Min.Y, r.Max.X-r.Dy()*6/10, r.Max.Y))
		k := c.markK()
		x := float64(r.Max.X) - float64(th.ControlPad) - 4*k
		room := int(x-4*k-6) - (r.Min.X + th.ControlPad) // the text ends before the arrow
		p.text(float64(r.Min.X+th.ControlPad), center(r, lh), c.elide(n.text, room, c.defaultFont()), th.Text)
		p.clip = old
		p.line(x-4*k, cy-2*k, x, cy+2*k, 1.5*k, th.DimText)
		p.line(x, cy+2*k, x+4*k, cy-2*k, 1.5*k, th.DimText)
	case kCheck:
		s, k := c.checkSz(), c.markK()
		in := int(4*k + 0.5)
		b := image.Rect(r.Min.X, int(cy)-s/2, r.Min.X+s, int(cy)+s/2)
		if n.mark&mMixed != 0 { // forms.go
			p.fill(b, 3*k, th.Accent)
			p.fill(image.Rect(b.Min.X+in, b.Min.Y+s/2-1, b.Max.X-in, b.Min.Y+s/2+1), 0, th.AccentText)
		} else if n.on {
			acc := th.Accent
			if disabled {
				acc = th.DimText
			}
			p.fill(b, 3*k, acc)
			x, y := float64(b.Min.X), float64(b.Min.Y)
			keep := p.rtlKeep(b) // rtl.go: a check mark is not mirrored
			p.line(x+4*k, y+8.5*k, x+7*k, y+11.5*k, 2*k, th.AccentText)
			p.line(x+7*k, y+11.5*k, x+12.5*k, y+5*k, 2*k, th.AccentText)
			keep()
		} else {
			p.fill(b, 3*k, th.Field)
			bc := th.Border
			if hot || focused {
				bc = th.Accent
			}
			p.stroke(b, 3*k, 1, bc)
		}
		if focused {
			p.stroke(b.Inset(-2), 5, 1, th.Accent)
		}
		p.textMnemF(float64(b.Max.X+6), center(r, c.lineHf(c.fontOf(n))), n.text, n.mnem, text, c.fontOf(n))
	case kRadio:
		s := c.checkSz()
		b := image.Rect(r.Min.X, int(cy)-s/2, r.Min.X+s, int(cy)+s/2)
		p.fill(b, float64(s/2), th.Field)
		bc := th.Border
		if n.on || hot || focused {
			bc = th.Accent
		}
		p.stroke(b, float64(s/2), 1.5, bc)
		if n.on {
			p.fill(b.Inset(s/4), float64(s/2), th.Accent)
		}
		p.textMnemF(float64(b.Max.X+6), center(r, c.lineHf(c.fontOf(n))), n.text, n.mnem, text, c.fontOf(n))
	case kSlider:
		x0, x1 := float64(r.Min.X)+knob/2, float64(r.Max.X)-knob/2
		kx := x0 + n.val*(x1-x0)
		p.fillF(rectF{x0, cy - 2, x1, cy + 2}, 2, th.Track)
		fill := th.Accent
		if disabled { // dimmed as the rest of a disabled widget
			fill = mixed(th.DimText, th.Track, 0.6)
		}
		p.fillF(rectF{x0, cy - 2, kx, cy + 2}, 2, fill)
		kr := rectF{kx - knob/2, cy - knob/2, kx + knob/2, cy + knob/2}
		p.fillF(kr, knob/2, th.Control)
		bc := th.Border
		if hot || focused || c.active == n.id {
			bc = th.Accent
		}
		p.add(item{op: opStroke, r: kr, rad: knob / 2, w: 1.5, col: bc})
	case kTextBox:
		p.fill(r, th.Radius, th.Field)
		if focused {
			p.stroke(r, th.Radius, 2, th.Accent)
		} else {
			p.stroke(r, th.Radius, 1, th.Border)
		}
		f := c.fontOf(n)
		in := c.textInner(r, f)
		old := p.clip
		p.clip = p.clip.Intersect(image.Rect(in.Min.X-1, r.Min.Y+1, in.Max.X+1, r.Max.Y-1))
		x0 := float64(in.Min.X) - n.val
		a, b := min(n.sel0, n.sel1), max(n.sel0, n.sel1)
		if focused && a != b {
			for _, s := range c.selSpans(n.text, a, b, f) {
				p.fillF(rectF{x0 + s[0], float64(in.Min.Y), x0 + s[1], float64(in.Max.Y)}, 0, th.Selection)
			}
		}
		caret := x0
		if focused {
			caret += c.xAt(n.text, n.sel1, f)
		}
		caret = c.paintComposed(p, focused, caret, float64(in.Min.Y), float64(in.Max.Y), f, func(dx float64) {
			p.textF(x0+dx, float64(in.Min.Y), n.text, text, f)
		})
		if n.text == "" && (!focused || c.compose == "") && n.hint != "" {
			p.textF(c.hintX(x0, in, n.hint, f), float64(in.Min.Y), n.hint, th.DimText, f)
		}
		if focused && c.blinkOn {
			cx := math.Round(caret)
			p.fillF(rectF{cx, float64(in.Min.Y), cx + 1, float64(in.Max.Y)}, 0, th.Text)
		}
		p.clip = old
	case kTabs:
		ring := image.Rectangle{}
		p.fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), 0, th.Border)
		pad := c.tabsPad(r.Dx(), n.items)
		old := p.clip
		for j, s := range n.items {
			tr := c.tabsBox(r, n.items, j)
			if hot && c.ptrIn(r).In(tr) {
				p.fill(tr.Inset(1), th.Radius, th.ControlHover)
			}
			col := th.DimText
			if j == n.ival {
				col = th.Text
				p.fill(image.Rect(tr.Min.X, r.Max.Y-2, tr.Max.X, r.Max.Y), 0, th.Accent)
				ring = tr
			}
			p.clip = old.Intersect(tr)
			p.text(float64(tr.Min.X+pad), center(r, lh), c.elide(s, tr.Dx()-2*pad, c.defaultFont()), col)
			p.clip = old
		}
		if focused {
			p.stroke(ring, th.Radius, 1, th.Accent)
		}
	case kSeparator:
		p.fill(r, 0, th.Border)
	case kSplit:
		var hr image.Rectangle
		if a := n.first; a >= 0 {
			ar := t.nodes[a].r
			if n.on {
				hr = image.Rect(r.Min.X, ar.Max.Y, r.Max.X, ar.Max.Y+splitHandle)
			} else {
				hr = image.Rect(ar.Max.X, r.Min.Y, ar.Max.X+splitHandle, r.Max.Y)
				if c.mirrored() { // the first side is on the right
					hr = hr.Sub(image.Pt(ar.Dx()+splitHandle, 0))
				}
			}
		}
		if hot || c.active == n.id || focused {
			p.fill(hr, 0, th.ControlHover)
		}
		if n.on {
			p.fill(image.Rect(hr.Min.X, hr.Min.Y+splitHandle/2, hr.Max.X, hr.Min.Y+splitHandle/2+1), 0, th.Border)
		} else {
			p.fill(image.Rect(hr.Min.X+splitHandle/2, hr.Min.Y, hr.Min.X+splitHandle/2+1, hr.Max.Y), 0, th.Border)
		}
	case kList:
		p.fill(r, th.Radius, th.Field)
	case kListRow:
		if n.on {
			col := th.Selection
			if n.parent < 0 || c.focus != t.nodes[n.parent].id { // the list has no focus: dimmer
				col.A = col.A * 2 / 3
			}
			p.fill(r, 0, col)
		} else if hot {
			p.fill(r, 0, th.ControlHover)
		}
	case kPopup:
		p.fill(r.Add(image.Pt(0, 2)), th.Radius+1, color.NRGBA{0, 0, 0, 40})
		p.fill(r, th.Radius, th.Popup)
		p.stroke(r, th.Radius, 1, th.Border)
	case kPopupItem:
		if hot || n.on {
			p.fill(r, th.Radius, th.Selection)
		}
		p.text(float64(r.Min.X+th.ControlPad), center(r, lh), n.text, th.Text)
	case kMenuBar:
		p.fill(r, 0, th.Control)
		p.fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), 0, th.Border)
	case kMenuTitle:
		if n.on {
			p.fill(r.Inset(2), th.Radius, th.Selection)
		} else if hot {
			p.fill(r.Inset(2), th.Radius, th.ControlHover)
		}
		p.textMnem(float64(r.Min.X+8), center(r, lh), n.text, n.mnem, text)
	case kMenu, kDialog:
		rad := th.Radius
		if n.kind == kDialog {
			rad += 2
			p.fill(r.Add(image.Pt(0, 4)).Inset(-2), rad+3, color.NRGBA{0, 0, 0, 30})
		}
		p.fill(r.Add(image.Pt(0, 2)), rad+1, color.NRGBA{0, 0, 0, 40})
		p.fill(r, rad, th.Popup)
		p.stroke(r, rad, 1, th.Border)
	case kBackdrop:
		p.fill(r, 0, color.NRGBA{0, 0, 0, 70})
	case kMenuItem:
		if (n.on || hot) && !disabled {
			p.fill(r, th.Radius, th.Selection)
		}
		x := float64(r.Min.X)
		if n.val == 1 { // checked
			p.line(x+7, cy, x+10.5, cy+3.5, 1.8, text)
			p.line(x+10.5, cy+3.5, x+17, cy-4, 1.8, text)
		}
		p.textMnem(x+menuCheckW, center(r, lh), n.text, n.mnem, text)
		if n.short != "" {
			sw := float64(c.textW(n.short))
			p.text(float64(r.Max.X-menuArrowW)-sw, center(r, lh), n.short, th.DimText)
		}
		if n.sub {
			ax := float64(r.Max.X) - 12
			p.line(ax-2, cy-4, ax+2, cy, 1.5, text)
			p.line(ax+2, cy, ax-2, cy+4, 1.5, text)
		}
	case kTooltip:
		p.fill(r.Add(image.Pt(0, 1)), th.Radius+1, color.NRGBA{0, 0, 0, 35})
		p.fill(r, th.Radius, th.Tooltip)
		p.text(float64(r.Min.X+6), center(r, lh), n.text, th.TooltipText)
	case kEditor:
		c.paintEditor(p, n)
	case kTable:
		c.paintTable(p, n)
	case kTree:
		p.fill(r, th.Radius, th.Field)
	case kCanvas:
		c.paintCanvas(p, n)
	case kIconButton:
		filled := n.look != nil && n.look.style != nil && n.look.style.Fill.A > 0 // a round button of its own colour
		if pressed {
			p.fill(r, th.Radius, th.ControlPressed)
		} else if n.on {
			p.fill(r, th.Radius, mixed(th.Accent, th.Background, 0.3))
			p.stroke(r, th.Radius, 1, th.Accent)
		} else if hot {
			p.fill(r, th.Radius, th.ControlHover)
		} else if filled {
			p.fill(r, th.Radius, th.Control)
		}
		if filled && !n.on && n.look.style.Border.A > 0 {
			p.stroke(r, th.Radius, 1, n.look.style.Border)
		}
		if focused {
			p.stroke(r, th.Radius, 1, th.Accent)
		}
		in := r.Inset(max(4, r.Dy()/5))
		drawIcon(p, Icon(n.ival), in, text)
	case kProgress:
		p.fill(r, float64(r.Dy())/2, th.Control)
		p.stroke(r, float64(r.Dy())/2, 1, th.Border)
		if n.on { // nobody knows how much
			old := p.clip
			p.clip = old.Intersect(r)
			w := float64(r.Dx()) * 0.3
			x := float64(r.Min.X) - w + (float64(r.Dx())+w)*n.val
			p.fillF(rectF{x, float64(r.Min.Y), x + w, float64(r.Max.Y)}, float64(r.Dy())/2, th.Accent)
			p.clip = old
		} else if w := float64(r.Dx()) * n.val; w > 0 {
			p.fillF(rectF{float64(r.Min.X), float64(r.Min.Y), float64(r.Min.X) + math.Max(w, float64(r.Dy())), float64(r.Max.Y)}, float64(r.Dy())/2, th.Accent)
		}
	case kImage:
		if img, ok := n.ext.(image.Image); ok && img != nil {
			rad := 0.0
			if n.look != nil && n.look.style != nil && n.look.style.Radius > 0 {
				rad = min(n.look.style.Radius, float64(min(r.Dx(), r.Dy()))/2)
			}
			p.add(item{op: opImage, r: rf(r), rad: rad, x: &itemMore{img: img}})
		}
	case kRich:
		c.paintRich(p, n, text)
	case kAvatar:
		c.paintAvatar(p, n)
	case kBadge:
		c.paintBadge(p, n)
	case kTabStrip:
		c.paintTabStrip(p, n, hot, focused)
	case kGridView, kGridCell, kGridHead, kRating:
		c.paintGridView(p, n)
	case kTreeItem:
		c.paintTreeItem(p, n, hot, c.focus == t.nodes[n.parent].id)
	case kSteps:
		c.paintSteps(p, n, hot, focused)
	case kCustom:
		c.paintCustom(p, n)
	case kTableRow:
		v, _ := t.nodes[n.parent].ext.(*tableView)
		c.paintTableRow(p, n, hot, c.focus == t.nodes[n.parent].id, v)
	case kTableCell:
		var v *tableView
		if n.parent >= 0 {
			if row := &t.nodes[n.parent]; row.kind == kTableRow && row.parent >= 0 {
				v, _ = t.nodes[row.parent].ext.(*tableView)
			} else {
				v, _ = row.ext.(*tableView)
			}
		}
		c.paintTableCell(p, n, v)
	case kTableHead:
		c.paintTableHead(p, n, hot)
	default:
		c.paintMore(p, n, hot, pressed, focused, text)
	case kMenuSep:
		p.fill(image.Rect(r.Min.X+6, r.Min.Y+r.Dy()/2, r.Max.X-6, r.Min.Y+r.Dy()/2+1), 0, th.Border)
	}
	if n.err != "" {
		c.paintInvalid(p, n, focused) // forms.go
	}
	unflip()

	old := p.clip
	if n.flags&fClip != 0 {
		inner := r
		if n.kind == kList {
			inner = r.Inset(1)
		}
		if !n.inner.Empty() {
			inner = n.inner
		}
		p.clip = p.clip.Intersect(inner)
	}
	for ch := n.first; ch >= 0; ch = t.nodes[ch].next {
		c.paintNode(p, ch)
	}
	switch n.kind {
	case kPopup:
		if n.content > n.nh {
			bar := c.barOf(r.Inset(1))
			c.paintBar(p, bar, n.content, n.val)
		}
	case kTree:
		bar := c.barOf(r.Inset(1))
		c.paintBar(p, bar, n.content, n.val)
	case kScroll:
		bar := c.barOf(r)
		if n.sub {
			p.clip = old.Intersect(r)
			bar.Max.Y = n.inner.Max.Y
			if n.cols > n.inner.Dx() {
				c.paintHBar(p, image.Rect(r.Min.X, r.Max.Y-th.ScrollBarSize, n.inner.Max.X, r.Max.Y), n.cols, float64(n.sel0), n.inner.Dx())
			}
		}
		c.paintBar(p, bar, n.content, n.val)
	case kVirtual:
		c.paintVirtualBar(p, n)
	case kList:
		bar := c.barOf(r.Inset(1))
		c.paintBar(p, bar, n.content, n.val)
	}
	p.clip = old
	if n.kind == kGridView || n.kind == kGridCell {
		c.paintGridOver(p, n)
	}
	if n.flags&fDrop != 0 {
		c.paintDropTarget(p, n)
	}
	if n.kind == kTable {
		c.paintTableOver(p, n)
	}
	if n.kind == kList || n.kind == kTree {
		bc := th.Border
		if focused {
			bc = th.Accent
		}
		p.stroke(r, th.Radius, 1, bc)
	}
}

func (c *Ctx) paintBar(p *painter, bar image.Rectangle, content int, off float64) {
	if content <= bar.Dy() {
		return
	}
	y0, y1 := scrollThumb(bar, content, off)
	p.fill(image.Rect(bar.Min.X+2, y0+2, bar.Max.X-2, y1-2), float64(bar.Dx()-4)/2, c.theme.ScrollBar)
}
