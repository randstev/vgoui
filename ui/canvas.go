package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/randstev/vgoui/internal/platform"
)

// Painter draws on a Canvas, in logical pixels from the canvas's top-left
// corner, or in the program's own units after Translate, Scale and Rotate.
// What is drawn is kept until the next pass; only what changed reaches
// the screen.
//
// A width below zero is in logical pixels whatever the scale: lines that
// stay thin while the drawing is zoomed.
type Painter struct {
	c        *Ctx
	ops      []item
	w, h     float64
	m        affine
	clip     image.Rectangle // of the canvas, in logical pixels
	stack    []paintState
	state    *canvasState
	layerAt  int
	inLayer  bool
	pts      []float64 // the memory of the paths
	pathOps  []uint8
	paths    []Path
	moreList []itemMore
	th       *Theme // of a Widget: with its Look (custom.go)
}

type paintState struct {
	m    affine
	clip image.Rectangle
}

// CanvasInput is what the pointer did to a canvas in this pass
type CanvasInput struct {
	X, Y    float64 // the pointer, from the canvas's top-left corner
	DX, DY  float64 // how far it moved since the last pass
	Hovered bool    // the pointer is over the canvas

	Down        bool // the left button was pressed on the canvas and is held
	Pressed     bool // the left button went down on the canvas in this pass
	Released    bool // ... and up again
	DoubleClick bool

	RightDown     bool // the same of the right button
	RightPress    bool
	RightReleased bool
	MiddleDown    bool // and of the middle one
	MiddlePress   bool

	// The side buttons of a mouse, which go back and forward in a browser,
	// as those of the right button
	BackDown, BackPress, BackReleased          bool
	ForwardDown, ForwardPress, ForwardReleased bool

	Wheel int // the wheel's notches, positive away from the user
	// WheelFine is Wheel with the parts of a notch a touchpad tells
	WheelFine float64
	WheelX    int // of a wheel turned sideways, positive to the left
	// WheelFineX is WheelX with the parts of a notch
	WheelFineX float64
	// ScrollX and ScrollY are how far to scroll, in logical pixels, by a
	// touchpad that tells it (macOS), with the signs of the wheel; 0 of a wheel,
	// which tells notches. (Wheel and the rest are told of a touchpad too.)
	ScrollX, ScrollY float64
	Mods             Mods

	// Two fingers on a touch screen, or on a touchpad of a Mac: how much they moved apart, 1 if they
	// did not (what to multiply the scale by, about X, Y), and how far they
	// moved together
	Pinch      float64
	PanX, PanY float64

	Pen      bool    // it is a pen, or a finger
	Touch    bool    //
	Eraser   bool    // the other end of the pen
	Pressure float64 // of the pen, 0..1; 1 of what tells none
}

type canvasState struct {
	down, right, middle bool
	back, forward       bool
	x, y                float64
	ps                  [2]Painter // in turn: the one shown and the one being recorded
	turn                int
	layers              []*canvasLayer
	overlap             bool
}

// Canvas is a box to draw on: it returns the painter to draw with, after
// the program has handled the pointer's input. Without Size it fills its
// column like an editor.
//
//	p, in := u.Canvas("plot")
//	if in.Pressed {
//		app.points = append(app.points, [2]float64{in.X, in.Y})
//	}
//	w, h := p.Size()
//	p.Rect(0, 0, w, h, 0, white)
func (c *Ctx) Canvas(id string) (*Painter, CanvasInput) {
	i := c.add(kCanvas, id, fHover|fWheel|fTrack)
	nid := c.rec.nodes[i].id
	st := state[canvasState](c, nid)
	in := CanvasInput{Pinch: 1, Pressure: 1}
	if t := &c.touch; t.pen {
		in.Pen, in.Eraser = true, t.eraser
		if t.pressure > 0 {
			in.Pressure = t.pressure
		}
	} else {
		in.Touch = t.finger
	}
	st.turn = 1 - st.turn
	p := &st.ps[st.turn]
	p.reset(c)
	p.state = st
	if pn := c.prev(nid); pn != nil {
		r := pn.r
		p.w, p.h = float64(r.Dx()), float64(r.Dy())
		p.clip = image.Rect(0, 0, r.Dx(), r.Dy())
		in.X, in.Y = float64(c.ptr.X-r.Min.X), float64(c.ptr.Y-r.Min.Y)
		in.Hovered = c.hot == nid
		in.Mods = c.ev.mods
		if c.ev.kind == evMove || c.ev.kind == evUp {
			in.DX, in.DY = in.X-st.x, in.Y-st.y
		}
		st.x, st.y = in.X, in.Y
		switch c.ev.kind {
		case evDown:
			switch c.ev.btn {
			case platform.MouseButtonLeft:
				if c.active == nid {
					st.down, in.Pressed, in.DoubleClick = true, true, c.ev.dbl
				}
			case platform.MouseButtonRight:
				if c.hot == nid {
					st.right, in.RightPress = true, true
				}
			case platform.MouseButtonMiddle:
				if c.hot == nid {
					st.middle, in.MiddlePress = true, true
				}
			case platform.MouseButtonBack, platform.MouseButtonForward:
				sideDown(c, nid, &st.back, &st.forward, &in)
			}
		case evUp:
			switch c.ev.btn {
			case platform.MouseButtonLeft:
				in.Released = st.down
				st.down = false
			case platform.MouseButtonRight:
				in.RightReleased = st.right
				st.right = false
			case platform.MouseButtonMiddle:
				st.middle = false
			case platform.MouseButtonBack, platform.MouseButtonForward:
				sideUp(c, &st.back, &st.forward, &in)
			}
		case evWheel:
			if c.wheelTarget == nid && !c.ev.used {
				in.Wheel, in.WheelX = c.ev.dy, c.ev.dx
				in.fineWheel(&c.ev)
				c.ev.used = true
			}
		case evPinch:
			if c.wheelTarget == nid {
				in.Pinch, in.PanX, in.PanY = c.ev.zoom, c.ev.wx, c.ev.wy
			}
		}
		if c.active != nid {
			st.down = false
		}
		if c.grab != nid {
			st.right, st.middle, st.back, st.forward = false, false, false, false
		}
		in.Down, in.RightDown, in.MiddleDown = st.down, st.right, st.middle
		in.BackDown, in.ForwardDown = st.back, st.forward
	} else {
		c.again = true // the size is known after the layout
	}
	c.rec.nodes[i].ext = p
	c.last, c.lastIdx = nid, i
	return p, in
}

// fineWheel is the wheel with the parts of its notches
func (in *CanvasInput) fineWheel(e *event) {
	in.WheelFineX, in.WheelFine = e.wx, e.wy
	if e.pixels {
		in.ScrollX, in.ScrollY = e.wx, e.wy
		in.WheelFineX, in.WheelFine = e.wx/scrollNotch, e.wy/scrollNotch
	}
}

func (p *Painter) reset(c *Ctx) {
	clear(p.ops)
	clear(p.moreList)
	*p = Painter{c: c, ops: p.ops[:0], m: identity, stack: p.stack[:0],
		pts: p.pts[:0], pathOps: p.pathOps[:0], paths: p.paths[:0], moreList: p.moreList[:0]}
}

// Size is the canvas's size, in logical pixels
func (p *Painter) Size() (w, h float64) { return p.w, p.h }

// Theme is the window's theme, for colours that follow it
func (p *Painter) Theme() *Theme {
	if p.th != nil {
		return p.th
	}
	return &p.c.theme
}

// --- The transform and the clip --------------------------------------------------

// Save remembers the transform and the clip; Restore brings them back
func (p *Painter) Save() { p.stack = append(p.stack, paintState{p.m, p.clip}) }

// Restore brings back what the last Save remembered
func (p *Painter) Restore() {
	if n := len(p.stack); n > 0 {
		p.m, p.clip = p.stack[n-1].m, p.stack[n-1].clip
		p.stack = p.stack[:n-1]
	}
}

// Translate moves the origin of what is drawn next to (x, y)
func (p *Painter) Translate(x, y float64) { p.m = p.m.mul(affine{1, 0, 0, 1, x, y}) }

// Scale makes what is drawn next larger; a negative sy turns the y axis up
func (p *Painter) Scale(sx, sy float64) { p.m = p.m.mul(affine{a: sx, d: sy}) }

// Rotate turns what is drawn next about the origin, clockwise, by an angle
// in radians
func (p *Painter) Rotate(a float64) {
	s, c := math.Sincos(a)
	p.m = p.m.mul(affine{c, s, -s, c, 0, 0})
}

// ToCanvas is where the point (x, y) of the program's units is on the
// canvas, in logical pixels
func (p *Painter) ToCanvas(x, y float64) (float64, float64) { return p.m.apply(x, y) }

// FromCanvas is the point of the program's units at (x, y) of the canvas:
// the pointer's place in the drawing, for example
func (p *Painter) FromCanvas(x, y float64) (float64, float64) {
	m := p.m
	det := m.a*m.d - m.b*m.c
	if det == 0 {
		return 0, 0
	}
	x, y = x-m.e, y-m.f
	return (m.d*x - m.c*y) / det, (m.a*y - m.b*x) / det
}

// Clip keeps what is drawn next inside the rectangle (the box around it,
// if it is rotated), until Restore
func (p *Painter) Clip(x, y, w, h float64) {
	p.clip = p.clip.Intersect(p.box(rectF{x, y, x + w, y + h}).bounds())
}

// box is the box on the canvas around a rectangle of the program's units
func (p *Painter) box(r rectF) rectF {
	x0, y0 := p.m.apply(r.x0, r.y0)
	x1, y1 := p.m.apply(r.x1, r.y1)
	if p.m.b != 0 || p.m.c != 0 {
		x2, y2 := p.m.apply(r.x1, r.y0)
		x3, y3 := p.m.apply(r.x0, r.y1)
		return rectF{math.Min(math.Min(x0, x1), math.Min(x2, x3)), math.Min(math.Min(y0, y1), math.Min(y2, y3)),
			math.Max(math.Max(x0, x1), math.Max(x2, x3)), math.Max(math.Max(y0, y1), math.Max(y2, y3))}
	}
	return rectF{math.Min(x0, x1), math.Min(y0, y1), math.Max(x0, x1), math.Max(y0, y1)}
}

func (p *Painter) width(w float64) float64 {
	if w < 0 {
		return -w
	}
	return w * p.m.scale()
}

func (p *Painter) add(it item) {
	it.clip = p.clip
	p.ops = append(p.ops, it)
}

// more is memory for the rest of an item
func (p *Painter) more(x itemMore) *itemMore {
	p.moreList = append(p.moreList, x)
	return &p.moreList[len(p.moreList)-1]
}

// --- Shapes -----------------------------------------------------------------------

// Rect fills a rectangle with rounded corners (radius 0: square)
func (p *Painter) Rect(x, y, w, h, radius float64, col color.NRGBA) {
	if p.m.b != 0 || p.m.c != 0 {
		var t Path
		roundRect(&t, x, y, w, h, radius)
		p.Fill(&t, col)
		return
	}
	p.add(item{op: opFill, r: p.box(rectF{x, y, x + w, y + h}), rad: radius * p.m.scale(), col: col})
}

// StrokeRect draws the outline of a rectangle, inside it
func (p *Painter) StrokeRect(x, y, w, h, radius, width float64, col color.NRGBA) {
	if p.m.b != 0 || p.m.c != 0 {
		var t Path
		roundRect(&t, x, y, w, h, radius)
		p.Stroke(&t, Stroke{Width: width}, col)
		return
	}
	p.add(item{op: opStroke, r: p.box(rectF{x, y, x + w, y + h}), rad: radius * p.m.scale(), w: p.width(width), col: col})
}

func roundRect(t *Path, x, y, w, h, r float64) {
	r = math.Max(0, math.Min(r, math.Min(math.Abs(w), math.Abs(h))/2))
	if r == 0 {
		t.Rect(x, y, w, h)
		return
	}
	t.Arc(x+w-r, y+r, r, -math.Pi/2, 0)
	t.Arc(x+w-r, y+h-r, r, 0, math.Pi/2)
	t.Arc(x+r, y+h-r, r, math.Pi/2, math.Pi)
	t.Arc(x+r, y+r, r, math.Pi, 3*math.Pi/2)
	t.Close()
}

// Gradient fills a rectangle with colours from one to the other, downwards
// or (across) to the right
func (p *Painter) Gradient(x, y, w, h float64, from, to color.NRGBA, across bool) {
	p.add(item{op: opGradient, r: p.box(rectF{x, y, x + w, y + h}), col: from, x: p.more(itemMore{col2: to, across: across})})
}

// Circle fills a circle
func (p *Painter) Circle(cx, cy, r float64, col color.NRGBA) {
	if p.m.a != p.m.d || p.m.b != 0 || p.m.c != 0 {
		var t Path
		t.Circle(cx, cy, r)
		p.Fill(&t, col)
		return
	}
	p.Rect(cx-r, cy-r, 2*r, 2*r, r, col)
}

// StrokeCircle draws the outline of a circle
func (p *Painter) StrokeCircle(cx, cy, r, width float64, col color.NRGBA) {
	if math.Abs(p.m.a) != math.Abs(p.m.d) || p.m.b != 0 || p.m.c != 0 {
		var t Path
		t.Circle(cx, cy, r)
		p.Stroke(&t, Stroke{Width: width}, col)
		return
	}
	// the line lies on both sides of the circle
	x, y := p.m.apply(cx, cy)
	rr, w := r*p.m.scale(), p.width(width)
	o := rr + w/2
	p.add(item{op: opStroke, r: rectF{x - o, y - o, x + o, y + o}, rad: o, w: w, col: col})
}

// Line draws a line with round ends
func (p *Painter) Line(x0, y0, x1, y1, width float64, col color.NRGBA) {
	x0, y0 = p.m.apply(x0, y0)
	x1, y1 = p.m.apply(x1, y1)
	p.add(item{op: opLine, r: rectF{x0, y0, x1, y1}, w: p.width(width), col: col})
}

// DashLine draws a line of dashes of the length dash with gaps as long
func (p *Painter) DashLine(x0, y0, x1, y1, width, dash float64, col color.NRGBA) {
	var t Path
	t.Polyline(x0, y0, x1, y1)
	p.Stroke(&t, Stroke{Width: width, Dash: []float64{dash, dash}, Butt: true}, col)
}

// Polyline joins the points xy (x0, y0, x1, y1...) with lines
func (p *Painter) Polyline(width float64, col color.NRGBA, xy ...float64) {
	var t Path
	t.Polyline(xy...)
	p.Stroke(&t, Stroke{Width: width}, col)
}

// Polygon fills the shape through the points xy (x0, y0, x1, y1...)
func (p *Painter) Polygon(col color.NRGBA, xy ...float64) {
	var t Path
	t.Polyline(xy...)
	p.Fill(&t, col)
}

// Arc draws a part of a circle from the angle a0 to a1, in radians, 0 to
// the right and growing clockwise
func (p *Painter) Arc(cx, cy, r, a0, a1, width float64, col color.NRGBA) {
	var t Path
	t.Arc(cx, cy, r, a0, a1)
	p.Stroke(&t, Stroke{Width: width, Butt: true}, col)
}

// Fill fills the path
func (p *Painter) Fill(t *Path, col color.NRGBA) {
	if q := p.path(t); q != nil {
		p.add(item{op: opPath, r: q.bounds(), col: col, x: p.more(itemMore{path: q})})
	}
}

// FillEvenOdd fills the path; where its pieces lie one over another, every
// second one is a hole
func (p *Painter) FillEvenOdd(t *Path, col color.NRGBA) {
	if q := p.path(t); q != nil {
		p.add(item{op: opPath, r: q.bounds(), col: col, x: p.more(itemMore{path: q, evenOdd: true})})
	}
}

// Stroke draws the path as a line
func (p *Painter) Stroke(t *Path, s Stroke, col color.NRGBA) {
	if q := p.path(t); q != nil {
		k := 1.0
		if s.Width >= 0 {
			k = p.m.scale()
		}
		dash := s.Dash
		if k != 1 && len(dash) > 0 {
			dash = make([]float64, len(s.Dash))
			for i, d := range s.Dash {
				dash[i] = d * k
			}
		}
		p.add(item{op: opPathLine, r: q.bounds(), w: p.width(s.Width), col: col,
			x: p.more(itemMore{path: q, dash: dash, phase: s.Phase * k, butt: s.Butt})})
	}
}

// path is a copy of the path on the canvas, in the painter's memory
func (p *Painter) path(t *Path) *Path {
	if t.Empty() {
		return nil
	}
	a := len(p.pts)
	if p.m == identity {
		p.pts = append(p.pts, t.pts...)
	} else {
		for k := 0; k+1 < len(t.pts); k += 2 {
			x, y := p.m.apply(t.pts[k], t.pts[k+1])
			p.pts = append(p.pts, x, y)
		}
	}
	o := len(p.pathOps)
	p.pathOps = append(p.pathOps, t.ops...)
	p.paths = append(p.paths, Path{ops: p.pathOps[o:len(p.pathOps):len(p.pathOps)], pts: p.pts[a:len(p.pts):len(p.pts)]})
	return &p.paths[len(p.paths)-1]
}

// --- Images and text ----------------------------------------------------------------

// Image draws a picture scaled to the box. The picture is drawn again when
// another image is given, or when ImageChanged told that its pixels changed.
func (p *Painter) Image(img image.Image, x, y, w, h float64) { p.image(img, x, y, w, h, false) }

// ImagePixels is Image with the pixels of an enlarged picture as squares
func (p *Painter) ImagePixels(img image.Image, x, y, w, h float64) { p.image(img, x, y, w, h, true) }

func (p *Painter) image(img image.Image, x, y, w, h float64, square bool) {
	if img == nil {
		return
	}
	p.add(item{op: opImage, r: p.box(rectF{x, y, x + w, y + h}), x: p.more(itemMore{img: img, square: square})})
}

// Text draws s in the theme's font with the top-left corner of its line
// at (x, y)
func (p *Painter) Text(x, y float64, s string, col color.NRGBA) {
	p.TextStyle(x, y, s, col, 0, 0)
}

// TextStyle draws s in a style and a size (0: the theme's)
func (p *Painter) TextStyle(x, y float64, s string, col color.NRGBA, style FontStyle, size float64) {
	if s == "" {
		return
	}
	if size <= 0 {
		size = p.c.theme.FontSize
	}
	if !p.m.straight() || size*p.m.a*p.c.scale > 160 {
		// turned or very large: the letters as shapes
		var t Path
		t.Text(x, y, s, style, size)
		p.Fill(&t, col)
		return
	}
	x, y = p.m.apply(x, y)
	size *= p.m.scale()
	if size < 0.5 {
		return
	}
	p.add(item{op: opText, r: rectF{x, y, x, y}, w: size, font: style, col: col, text: s})
}

// TextIn draws s inside the box: at its left, its middle or its right by
// the alignment, in the middle of its height
func (p *Painter) TextIn(x, y, w, h float64, s string, col color.NRGBA, align Align) {
	tw, th := p.MeasureText(s, 0, 0)
	switch align {
	case AlignCenter:
		x += (w - tw) / 2
	case AlignEnd:
		x += w - tw
	}
	p.Text(x, y+(h-th)/2, s, col)
}

// MeasureText is the width and the line height of s in a style and a size
// (0: the theme's), before the transform
func (p *Painter) MeasureText(s string, style FontStyle, size float64) (w, h float64) {
	if size <= 0 {
		size = p.c.theme.FontSize
	}
	f := fontSpec{style, size}
	_, lh := p.c.lineMetrics(f)
	return p.c.measure(s, f), lh
}

// --- Layers --------------------------------------------------------------------------

// canvasLayer is a part of a drawing kept from pass to pass
type canvasLayer struct {
	key  layerKey
	p    Painter
	hash uint64
	// what it became in the display list, and for which place
	at   layerPlace
	list displayList
	box  image.Rectangle
}

type layerKey struct {
	key   any
	m     affine
	clip  image.Rectangle
	theme int
	size  [2]float64
}

type layerPlace struct {
	hash  uint64
	off   image.Point
	clip  image.Rectangle
	scale float64
	bound image.Rectangle
}

// Layer draws what f draws, and keeps it: while key stays the same (and
// the transform, the clip, the theme) f is not run again. For drawings of
// thousands of shapes under a few that follow the pointer: key is a number
// (or anything else that can be compared with ==) that grows with each change of the drawing. A layer is known by its
// place among the canvas's layers.
func (p *Painter) Layer(key any, f func(p *Painter)) {
	if p.inLayer {
		f(p)
		return
	}
	st := p.state
	if p.layerAt == len(st.layers) {
		st.layers = append(st.layers, &canvasLayer{})
	}
	l := st.layers[p.layerAt]
	p.layerAt++
	k := layerKey{key, p.m, p.clip, p.c.themeGen, [2]float64{p.w, p.h}}
	if l.key != k || l.p.c == nil {
		l.key = k
		l.p.reset(p.c)
		l.p.w, l.p.h, l.p.m, l.p.clip, l.p.inLayer = p.w, p.h, p.m, p.clip, true
		l.p.th = p.th
		f(&l.p)
		p.c.layerSeq++
		l.hash = p.c.layerSeq
	}
	p.add(item{op: opLayer, x: p.more(itemMore{layer: l})})
}

// paintCanvas puts what was drawn on the canvas into the display list
func (c *Ctx) paintCanvas(p *painter, n *node) {
	cp, ok := n.ext.(*Painter)
	if !ok {
		return
	}
	old := p.clip
	clip := old.Intersect(n.r)
	c.paintOps(p, cp.ops, n.r.Min, clip)
	p.clip = old
}

func (c *Ctx) paintOps(p *painter, ops []item, off image.Point, clip image.Rectangle) {
	dx, dy := float64(off.X), float64(off.Y)
	for k := range ops {
		it := ops[k]
		if it.op == opLayer {
			c.paintLayer(p, it, off, clip)
			continue
		}
		p.clip = it.clip.Add(off).Intersect(clip)
		it.r.x0 += dx
		it.r.x1 += dx
		it.r.y0 += dy
		it.r.y1 += dy
		switch it.op {
		case opText:
			sc := p.scale
			it.r.x0, it.r.y0 = math.Round(it.r.x0*sc)/sc, math.Round(it.r.y0*sc)/sc
			it.r.x1, it.r.y1 = it.r.x0, it.r.y0
		case opPath, opPathLine:
			if it.x.path.off != off { // once: the path is drawn where it is
				d := off.Sub(it.x.path.off)
				it.x.path.off = off
				for j := 0; j+1 < len(it.x.path.pts); j += 2 {
					it.x.path.pts[j] += float64(d.X)
					it.x.path.pts[j+1] += float64(d.Y)
				}
				ops[k].r = it.x.path.bounds()
			}
			it.r = ops[k].r
		}
		p.add(it)
	}
}

// paintLayer adds a layer, as one item: its list is made again only when
// the layer or its place changed
func (c *Ctx) paintLayer(p *painter, it item, off image.Point, clip image.Rectangle) {
	l := it.x.layer
	at := layerPlace{l.hash, off, clip, p.scale, p.bound}
	if l.at != at {
		l.at = at
		l.list.items = l.list.items[:0]
		sub := &painter{c: c, dl: &l.list, scale: p.scale, bound: p.bound}
		c.paintOps(sub, l.p.ops, off, clip)
		l.box = image.Rectangle{}
		for i := range l.list.items {
			l.box = l.box.Union(l.list.items[i].box)
		}
	} else {
		for i := range l.list.items { // its images are still shown
			if x := l.list.items[i].x; x != nil && x.img != nil {
				c.imageOf(x.img)
			}
		}
	}
	h := hasher(l.hash)
	for i := range l.list.items {
		if x := l.list.items[i].x; x != nil && x.img != nil {
			h.put(uint64(imageVersion(x.img)))
		}
	}
	if l.box.Empty() {
		return
	}
	it.clip, it.box = clip, l.box
	h.put(uint64(off.X)<<32 ^ uint64(uint32(off.Y)))
	h.put(uint64(clip.Min.X)<<32 ^ uint64(uint32(clip.Min.Y)))
	h.put(uint64(clip.Max.X)<<32 ^ uint64(uint32(clip.Max.Y)))
	it.hash = uint64(h)
	p.dl.items = append(p.dl.items, it)
}

// sideDown is a press of a side button (c.ev.btn) on the canvas or widget
// nid: back and forward are whether they are held there
func sideDown(c *Ctx, nid uint64, back, forward *bool, in *CanvasInput) {
	if c.hot != nid {
		return
	}
	if c.ev.btn == platform.MouseButtonBack {
		*back, in.BackPress = true, true
	} else {
		*forward, in.ForwardPress = true, true
	}
	c.changed = true
}

// sideUp is the release of a side button pressed on it
func sideUp(c *Ctx, back, forward *bool, in *CanvasInput) {
	if c.ev.btn == platform.MouseButtonBack {
		in.BackReleased, *back = *back, false
	} else {
		in.ForwardReleased, *forward = *forward, false
	}
	if in.BackReleased || in.ForwardReleased {
		c.changed = true
	}
}
