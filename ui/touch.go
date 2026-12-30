package ui

import (
	"image"
	"math"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// Fingers and pens. A pen is a mouse that also tells its pressure. A
// finger taps like the left button, or held like the right one; moved, it
// scrolls what is under it, or drags what is made to be dragged (a canvas,
// a slider). Two fingers on a canvas zoom and move it.

const (
	touchSlop  = 8                      // logical pixels: less is a finger that trembles
	touchHold  = 500 * time.Millisecond // a finger held this long is the right button
	flingDecay = 0.35                   // seconds in which the speed falls e times
	flingStop  = 20                     // logical pixels a second
)

type touchMode uint8

const (
	touchNone  touchMode = iota
	touchWait            // down, not yet known what for
	touchDrag            // the left button
	touchPan             // scrolls
	touchPinch           // two fingers
	touchDone            // the rest of it is for nothing
)

type touches struct {
	mode   touchMode
	ids    []int
	at     map[int][2]float64
	start  [2]float64
	downAt time.Time
	vx, vy float64   // the speed, logical pixels a second
	moved  time.Time // the last move
	tapAt  time.Time // the last tap
	tap    [2]float64
	dist   float64 // between two fingers
	mid    [2]float64

	fling   bool
	flingAt time.Time // when its next step is due

	// of the event going on, for a canvas
	pen, eraser, finger bool
	pressure            float64
}

// setTime is the clock of the gestures, replaced by the tests
var touchNow = time.Now

// onTouch handles what a finger or a pen did
func (c *Ctx) onTouch(ev platform.TouchEvent) {
	if c.closed {
		return
	}
	t := &c.touch
	if ev.Pen {
		c.onPen(ev)
		return
	}
	t.pen, t.eraser, t.finger = false, false, true
	if t.at == nil {
		t.at = map[int][2]float64{}
	}
	p := [2]float64{ev.X, ev.Y}
	switch ev.Kind {
	case platform.TouchDown:
		if t.fling { // a touch stops what still moves
			t.fling = false
		}
		if _, ok := t.at[ev.ID]; !ok {
			t.ids = append(t.ids, ev.ID)
		}
		t.at[ev.ID] = p
		switch len(t.ids) {
		case 1:
			t.mode, t.start, t.downAt = touchWait, p, touchNow()
			t.vx, t.vy, t.moved = 0, 0, t.downAt
		case 2:
			if t.mode == touchDrag {
				c.mouseUp(platform.MouseButtonLeft, int(p[0]), int(p[1]))
			}
			t.mode = touchDone
			if n := c.shown.find(c.hit(int(t.start[0]), int(t.start[1]))); n != nil && n.kind == kCanvas {
				t.mode = touchPinch
				t.dist, t.mid = t.pair()
			}
		default:
			t.mode = touchDone
		}
	case platform.TouchMove:
		old, ok := t.at[ev.ID]
		if !ok || old == p {
			return
		}
		t.at[ev.ID] = p
		c.touchMove(p, old)
	case platform.TouchUp, platform.TouchCancel:
		if _, ok := t.at[ev.ID]; !ok {
			return
		}
		c.touchEnd(p, ev.Kind == platform.TouchCancel)
		delete(t.at, ev.ID)
		for i, id := range t.ids {
			if id == ev.ID {
				t.ids = append(t.ids[:i], t.ids[i+1:]...)
				break
			}
		}
		if len(t.ids) == 0 {
			t.mode = touchNone
		} else {
			t.mode = touchDone
		}
	}
	c.schedule()
}

// pair is the distance of the two fingers and the point between them
func (t *touches) pair() (float64, [2]float64) {
	a, b := t.at[t.ids[0]], t.at[t.ids[1]]
	return math.Hypot(a[0]-b[0], a[1]-b[1]), [2]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2}
}

func (c *Ctx) touchMove(p, old [2]float64) {
	t := &c.touch
	switch t.mode {
	case touchWait:
		dx, dy := p[0]-t.start[0], p[1]-t.start[1]
		if math.Hypot(dx, dy) < touchSlop {
			return
		}
		if c.dragsAt(t.start) {
			t.mode = touchDrag
			c.mouseMove(int(t.start[0]), int(t.start[1]))
			c.mouseDown(platform.MouseButtonLeft, int(t.start[0]), int(t.start[1]), false)
			c.mouseMove(int(p[0]), int(p[1]))
			return
		}
		t.mode = touchPan
		c.ptr = image.Pt(int(t.start[0]), int(t.start[1]))
		c.wheelTarget = c.hitFlag(c.ptr.X, c.ptr.Y, fWheel)
		c.pan(dx, dy)
		t.moved = touchNow()
	case touchDrag:
		c.mouseMove(int(p[0]), int(p[1]))
	case touchPan:
		dx, dy := p[0]-old[0], p[1]-old[1]
		now := touchNow()
		if dt := now.Sub(t.moved).Seconds(); dt > 0 {
			const k = 0.4 // of the new speed in the mean
			t.vx += (dx/dt - t.vx) * k
			t.vy += (dy/dt - t.vy) * k
		}
		t.moved = now
		c.pan(dx, dy)
	case touchPinch:
		dist, mid := t.pair()
		f := 1.0
		if t.dist > 1 && dist > 1 {
			f = dist / t.dist
		}
		c.ptr = image.Pt(int(mid[0]), int(mid[1]))
		c.wheelTarget = c.hitFlag(int(t.start[0]), int(t.start[1]), fWheel)
		c.ev = event{kind: evPinch, wx: mid[0] - t.mid[0], wy: mid[1] - t.mid[1], zoom: f}
		t.dist, t.mid = dist, mid
		c.pass()
	}
}

func (c *Ctx) touchEnd(p [2]float64, cancel bool) {
	t := &c.touch
	switch t.mode {
	case touchWait:
		if cancel {
			return
		}
		x, y := int(t.start[0]), int(t.start[1])
		c.mouseMove(x, y)
		c.mouseDown(platform.MouseButtonLeft, x, y, false)
		now := touchNow()
		if now.Sub(t.tapAt) < 400*time.Millisecond && math.Hypot(t.tap[0]-t.start[0], t.tap[1]-t.start[1]) < 24 {
			c.mouseDown(platform.MouseButtonLeft, x, y, true)
			now = time.Time{}
		}
		t.tapAt, t.tap = now, t.start
		c.mouseUp(platform.MouseButtonLeft, x, y)
		c.touchAway()
	case touchDrag:
		c.mouseUp(platform.MouseButtonLeft, int(p[0]), int(p[1]))
		c.touchAway()
	case touchPan:
		if now := touchNow(); !cancel && now.Sub(t.moved) < 60*time.Millisecond && math.Hypot(t.vx, t.vy) > 100 {
			t.fling, t.moved = true, now
			t.flingAt = now.Add(frameTime)
		}
	}
}

// touchAway: no finger is over anything
func (c *Ctx) touchAway() {
	if c.closed {
		return
	}
	c.mouseLeave()
	c.touch.finger = false
}

// dragsAt tells whether a finger moved from there drags, not scrolls
func (c *Ctx) dragsAt(p [2]float64) bool {
	i, ok := c.shown.byID[c.hit(int(p[0]), int(p[1]))]
	if !ok {
		return false
	}
	switch c.shown.nodes[i].kind {
	case kCanvas, kSlider, kSplit, kColorArea:
		return true
	case kCustom:
		return customDrags(&c.shown.nodes[i])
	}
	return false
}

// pan scrolls what is under the finger by logical pixels
func (c *Ctx) pan(dx, dy float64) {
	c.ev = event{kind: evWheel, wx: dx, wy: dy, pixels: true}
	c.pass()
}

// touchTimer is called with the window's timer
func (c *Ctx) touchTimer(now time.Time) {
	t := &c.touch
	if at := t.due(); at.IsZero() || now.Before(at) {
		return
	}
	if t.fling {
		dt := now.Sub(t.moved).Seconds()
		t.moved = now
		t.flingAt = now.Add(frameTime)
		k := math.Exp(-dt / flingDecay)
		// the way while the speed falls
		d := flingDecay * (1 - k)
		c.pan(t.vx*d, t.vy*d)
		t.vx, t.vy = t.vx*k, t.vy*k
		if math.Hypot(t.vx, t.vy) < flingStop {
			t.fling = false
		}
		return
	}
	t.mode = touchDone // held: the right button
	x, y := int(t.start[0]), int(t.start[1])
	c.mouseMove(x, y)
	c.mouseDown(platform.MouseButtonRight, x, y, false)
	c.mouseUp(platform.MouseButtonRight, x, y)
}

// due is when touchTimer has something to do
func (t *touches) due() time.Time {
	switch {
	case t.fling:
		return t.flingAt
	case t.mode == touchWait:
		return t.downAt.Add(touchHold)
	}
	return time.Time{}
}

// onPen: a pen is a mouse with a pressure
func (c *Ctx) onPen(ev platform.TouchEvent) {
	t := &c.touch
	x, y := int(math.Round(ev.X)), int(math.Round(ev.Y))
	t.pen, t.finger = true, false
	t.eraser, t.pressure = ev.Eraser, ev.Pressure
	btn := platform.MouseButtonLeft
	if c.penRight {
		btn = platform.MouseButtonRight
	}
	switch ev.Kind {
	case platform.TouchDown:
		t.fling = false
		c.penRight, c.penDown = ev.Barrel, true
		if ev.Barrel {
			btn = platform.MouseButtonRight
		} else {
			btn = platform.MouseButtonLeft
		}
		c.mouseMove(x, y)
		c.mouseDown(btn, x, y, false)
		now := touchNow()
		if now.Sub(t.tapAt) < 400*time.Millisecond && math.Hypot(t.tap[0]-ev.X, t.tap[1]-ev.Y) < 6 && btn == platform.MouseButtonLeft {
			c.mouseDown(btn, x, y, true)
			now = time.Time{}
		}
		t.tapAt, t.tap = now, [2]float64{ev.X, ev.Y}
	case platform.TouchMove:
		c.mouseMove(x, y)
	case platform.TouchUp, platform.TouchCancel:
		if c.penDown {
			c.penDown = false
			c.mouseUp(btn, x, y)
		}
		t.pen, t.eraser, t.pressure = false, false, 0
		if ev.Kind == platform.TouchCancel && !c.closed {
			c.mouseLeave()
		}
	}
}
