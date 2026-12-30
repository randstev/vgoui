package ui

import (
	"image"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// A large damage is drawn by several goroutines, each a band of rows of
// its own: what one pixel shows does not depend on the clip it is drawn
// in (the edges are smoothed by the distance of the pixel, paths fill by
// rows), so the bands give the very pixels one goroutine would. The
// damaged rectangles are disjoint (mergeRects), so are the bands. Text and
// pictures keep caches of their own (glyphs, layouts, halvings) that are
// not for goroutines: they are drawn one at a time (paintPar.lazy), so a
// damage that is much of them is drawn by one goroutine: the others would
// wait (a window of text, a picture), and starting them costs.
//
// Bands draw sooner but not for less: on a MacBook Air four goroutines draw
// a canvas of 1700 shapes in 5 ms instead of 10.7, and take 18 ms of the
// CPU instead of 12 (the cores share the memory, and slow down together).
// So they are taken only when one goroutine is slow (parSlow), and left
// when the bands are quick (parQuick).

// paintThreads is how many goroutines draw a large damage; 1: the UI
// thread alone. VGOUI_PAINT_THREADS sets it.
var paintThreads = func() int {
	if n, err := strconv.Atoi(os.Getenv("VGOUI_PAINT_THREADS")); err == nil && n > 0 {
		return n
	}
	return min(runtime.NumCPU(), 4) // more: little sooner, much more CPU (the slower cores)
}()

// parForce draws in bands whatever the damage: for tests
var parForce bool

const (
	parMin   = 1 << 19                 // pixels of damage below which one goroutine draws: starting more costs more
	parBand  = 64                      // rows of a band
	parSlow  = 6 * time.Millisecond    // a large damage drawn by one goroutine this long: bands next time
	parQuick = 2500 * time.Microsecond // drawn in bands this soon: one goroutine next time
)

// paintPar is what the goroutines of a paint share
type paintPar struct {
	on   bool       // a paint in bands goes on
	slow bool       // the large damage of the last paints took long: bands
	lazy sync.Mutex // the caches of text and pictures, while on
	cvs  []canvas   // the canvases of the goroutines but the first
	jobs []image.Rectangle
	runs int // the paints drawn in bands, for tests
}

// drawAllDamage draws the damage into cv.img: in bands by several
// goroutines when it is large
func (c *Ctx) drawAllDamage(cv *canvas, items []item, damage []image.Rectangle, scale float64) {
	area := 0
	for _, d := range damage {
		area += rectArea(d)
	}
	p := &c.par
	large := area >= parMin
	if paintThreads <= 1 || !parForce && (!large || !p.slow || lockedShare(items, damage) > 0.2) {
		t0 := clock()
		for _, d := range damage {
			c.drawDamage(cv, items, d, scale) // occlude.go
		}
		if large && clock()-t0 > parSlow {
			p.slow = true
		}
		return
	}
	t0 := clock()
	defer func() {
		if clock()-t0 < parQuick {
			p.slow = false
		}
	}()
	jobs := p.jobs[:0]
	for _, d := range damage {
		for y := d.Min.Y; y < d.Max.Y; y += parBand {
			jobs = append(jobs, image.Rect(d.Min.X, y, d.Max.X, min(y+parBand, d.Max.Y)))
		}
	}
	p.jobs = jobs
	n := min(paintThreads, len(jobs))
	for len(p.cvs) < n-1 {
		p.cvs = append(p.cvs, canvas{})
	}
	var next atomic.Int32
	work := func(w *canvas) {
		for {
			k := int(next.Add(1)) - 1
			if k >= len(jobs) {
				return
			}
			c.drawDamage(w, items, jobs[k], scale)
		}
	}
	p.on = true
	p.runs++
	var wg sync.WaitGroup
	for i := range n - 1 {
		w := &p.cvs[i]
		w.img = cv.img
		wg.Go(func() { work(w) })
	}
	work(cv) // this goroutine too
	wg.Wait()
	p.on = false
	for i := range n - 1 {
		p.cvs[i].img = nil
	}
}

// lockedShare is about how much of the drawing in the damage is of text and
// pictures, which goroutines draw one at a time: the share of the area of
// their boxes in all the items' (layers: their own items)
func lockedShare(items []item, damage []image.Rectangle) float64 {
	var locked, all int
	var walk func(items []item)
	walk = func(items []item) {
		for k := range items {
			it := &items[k]
			if it.op == opLayer {
				walk(it.x.layer.list.items)
				continue
			}
			for _, d := range damage {
				if a := rectArea(it.box.Intersect(d)); a > 0 {
					all += a
					if it.op == opText || it.op == opGlyph || it.op == opImage {
						locked += a
					}
				}
			}
		}
	}
	walk(items)
	if all == 0 {
		return 0
	}
	return float64(locked) / float64(all)
}
