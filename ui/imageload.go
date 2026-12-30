package ui

import (
	"container/list"
	"context"
	"image"
	"image/draw"
	"runtime"
	"sync"

	xdraw "golang.org/x/image/draw"
)

// ImageCache loads pictures in goroutines and keeps the recent ones within
// a budget of memory: the thumbnails of a photo library, the covers of
// albums. view asks for the pictures it shows with Get, on every run; what
// is not loaded yet is nil (the program shows a placeholder) and comes
// with a run of view of its own. What view stops asking for (the cells
// that scrolled away) is not loaded, or its load is cancelled; the
// pictures asked for most recently are loaded first.
//
// One ImageCache serves one window. Make it with NewImageCache, in the
// program's data.
type ImageCache struct {
	maxBytes int64
	workers  int

	mu      sync.Mutex
	entries map[any]*cacheEntry
	lru     list.List // the loaded entries, the most recently used first
	queue   []*cacheEntry
	bytes   int64
	loading int
	cur     int64 // the run of view asking now, and the one before
	prev    int64
	seq     int64
}

type cacheEntry struct {
	key    any
	load   func(ctx context.Context) (image.Image, error)
	img    image.Image
	err    error
	size   int64
	asked  int64 // the run that last asked for it
	seq    int64 // in the order they were asked for
	state  uint8 // waiting, loading, done
	cancel context.CancelFunc
	el     *list.Element
}

const (
	entryWaiting = iota
	entryLoading
	entryDone
)

// NewImageCache makes a cache that keeps maxBytes of pictures (0: 256 MiB)
// and loads with as many goroutines at once (0: as many as processors, at
// most 8)
func NewImageCache(maxBytes int64, workers int) *ImageCache {
	if maxBytes <= 0 {
		maxBytes = 256 << 20
	}
	if workers <= 0 {
		workers = min(runtime.GOMAXPROCS(0), 8)
	}
	return &ImageCache{maxBytes: maxBytes, workers: workers, entries: map[any]*cacheEntry{}}
}

// Get returns the picture of key when it is loaded, else nil: then load
// is run in a goroutine (with a context cancelled when the picture is no
// longer wanted) and the window's view runs again when it is done. key is
// anything comparable that names the picture and its size. A load that
// failed is not tried again until Forget; Err tells why. On the UI thread.
func (ic *ImageCache) Get(u *Ctx, key any, load func(ctx context.Context) (image.Image, error)) image.Image {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	ic.newRun(u.runNo.Load())
	e := ic.entries[key]
	if e == nil {
		ic.seq++
		e = &cacheEntry{key: key, load: load, asked: ic.cur, seq: ic.seq}
		ic.entries[key] = e
		ic.queue = append(ic.queue, e)
		ic.start(u)
		return nil
	}
	if e.asked != ic.cur {
		ic.seq++
		e.asked, e.seq = ic.cur, ic.seq
	}
	if e.state == entryDone {
		if e.el != nil {
			ic.lru.MoveToFront(e.el)
		}
		return e.img
	}
	return nil
}

// Peek returns the picture of key if it is loaded, without asking for it:
// a smaller one to show while a larger one loads
func (ic *ImageCache) Peek(key any) image.Image {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if e := ic.entries[key]; e != nil && e.state == entryDone {
		return e.img
	}
	return nil
}

// Err is why the picture of key could not be loaded, nil if it was or is
// not yet
func (ic *ImageCache) Err(key any) error {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if e := ic.entries[key]; e != nil {
		return e.err
	}
	return nil
}

// Forget drops the picture of key: the next Get loads it again (its source
// changed)
func (ic *ImageCache) Forget(key any) {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if e := ic.entries[key]; e != nil {
		ic.drop(e)
	}
}

// Clear drops all the pictures and cancels the loads
func (ic *ImageCache) Clear() {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	for _, e := range ic.entries {
		ic.drop(e)
	}
}

// Stats tells how many pictures are kept and their bytes, how many wait
// and how many are being loaded
func (ic *ImageCache) Stats() (kept int, bytes int64, waiting, loading int) {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	return ic.lru.Len(), ic.bytes, len(ic.queue), ic.loading
}

// newRun notes the run of view asking; at a new run what the run before
// the last did not ask for is no longer wanted
func (ic *ImageCache) newRun(run int64) {
	if run == ic.cur {
		return
	}
	ic.prev, ic.cur = ic.cur, run
	ic.evict() // what the run before the last showed may go now
	q := ic.queue[:0]
	for _, e := range ic.queue {
		if e.asked >= ic.prev {
			q = append(q, e)
		} else {
			delete(ic.entries, e.key)
		}
	}
	clear(ic.queue[len(q):])
	ic.queue = q
	for _, e := range ic.entries {
		if ic.loading == 0 {
			break
		}
		if e.state == entryLoading && e.asked < ic.prev && e.cancel != nil {
			e.cancel()
			e.cancel = nil
		}
	}
}

// drop forgets the entry; one being loaded is cancelled
func (ic *ImageCache) drop(e *cacheEntry) {
	delete(ic.entries, e.key)
	if e.el != nil {
		ic.lru.Remove(e.el)
		e.el = nil
		ic.bytes -= e.size
	}
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	for k, q := range ic.queue {
		if q == e {
			ic.queue = append(ic.queue[:k], ic.queue[k+1:]...)
			break
		}
	}
}

// start starts loads while there are workers free
func (ic *ImageCache) start(u *Ctx) {
	for ic.loading < ic.workers && len(ic.queue) > 0 {
		// the most recently asked for first; of one run, in the order asked
		best := 0
		for k, e := range ic.queue {
			b := ic.queue[best]
			if e.asked > b.asked || e.asked == b.asked && e.seq < b.seq {
				best = k
			}
		}
		e := ic.queue[best]
		ic.queue = append(ic.queue[:best], ic.queue[best+1:]...)
		ctx, cancel := context.WithCancel(context.Background())
		e.state, e.cancel = entryLoading, cancel
		ic.loading++
		go ic.run(u, e, ctx)
	}
}

func (ic *ImageCache) run(u *Ctx, e *cacheEntry, ctx context.Context) {
	img, err := e.load(ctx)
	if err == nil && img == nil {
		err = context.Canceled
	}
	if ctx.Err() != nil && img == nil {
		err = ctx.Err()
	}
	ic.mu.Lock()
	ic.loading--
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	shown := false
	if ic.entries[e.key] == e {
		switch {
		case err == nil:
			e.state, e.img, e.size = entryDone, img, imageBytes(img)
			e.load = nil
			e.el = ic.lru.PushFront(e)
			ic.bytes += e.size
			ic.evict()
			shown = e.asked >= ic.prev
		case ctx.Err() != nil: // no longer wanted: asked again, it is loaded again
			delete(ic.entries, e.key)
		default:
			e.state, e.err, e.load = entryDone, err, nil
			shown = true
		}
	}
	select {
	case <-u.Done():
	default:
		ic.start(u)
	}
	ic.mu.Unlock()
	if shown {
		u.Wake()
	}
}

// evict drops the pictures used least recently, beyond the budget; not
// those of the last two runs
func (ic *ImageCache) evict() {
	for ic.bytes > ic.maxBytes {
		el := ic.lru.Back()
		if el == nil {
			return
		}
		e := el.Value.(*cacheEntry)
		if e.asked >= ic.prev {
			return // all the rest is in view
		}
		ic.drop(e)
	}
}

// imageBytes is about the memory of the picture
func imageBytes(img image.Image) int64 {
	switch m := img.(type) {
	case *image.RGBA:
		return int64(len(m.Pix))
	case *image.NRGBA:
		return int64(len(m.Pix))
	case *image.Gray:
		return int64(len(m.Pix))
	case *image.YCbCr:
		return int64(len(m.Y) + len(m.Cb) + len(m.Cr))
	}
	b := img.Bounds()
	return int64(b.Dx()) * int64(b.Dy()) * 4
}

// ScaleImage makes a copy of src in w x h pixels at most, keeping its
// proportions: a thumbnail. crop: it fills w x h, its middle cut out. A
// picture much larger is halved first, as many times as it takes: what is
// small stays sharp and does not shimmer. For goroutines.
func ScaleImage(src image.Image, w, h int, crop bool) *image.RGBA {
	b := src.Bounds()
	if b.Empty() || w <= 0 || h <= 0 {
		return image.NewRGBA(image.Rect(0, 0, max(w, 0), max(h, 0)))
	}
	sw, sh := float64(b.Dx()), float64(b.Dy())
	k := min(float64(w)/sw, float64(h)/sh)
	if crop {
		k = max(float64(w)/sw, float64(h)/sh)
	}
	// the part of src shown
	part := b
	dw, dh := max(1, int(sw*k+0.5)), max(1, int(sh*k+0.5))
	if crop {
		cw, ch := min(b.Dx(), int(float64(w)/k+0.5)), min(b.Dy(), int(float64(h)/k+0.5))
		x0, y0 := b.Min.X+(b.Dx()-cw)/2, b.Min.Y+(b.Dy()-ch)/2
		part = image.Rect(x0, y0, x0+cw, y0+ch)
		dw, dh = w, h
	}
	var m *image.RGBA
	if r, ok := src.(*image.RGBA); ok {
		m = r.SubImage(part).(*image.RGBA)
	} else {
		m = image.NewRGBA(image.Rect(0, 0, part.Dx(), part.Dy()))
		draw.Draw(m, m.Rect, src, part.Min, draw.Src)
	}
	for m.Rect.Dx() >= 2*dw && m.Rect.Dy() >= 2*dh {
		m = halve(m)
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.BiLinear.Scale(out, out.Rect, m, m.Rect, draw.Src, nil)
	return out
}

// halve is the picture at half the size, each pixel the mean of four; a
// large one in several goroutines (the first halving of a photo)
func halve(m *image.RGBA) *image.RGBA {
	w, h := m.Rect.Dx()/2, m.Rect.Dy()/2
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	rows := func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			r0 := m.Pix[m.PixOffset(m.Rect.Min.X, m.Rect.Min.Y+2*y):]
			r1 := m.Pix[m.PixOffset(m.Rect.Min.X, m.Rect.Min.Y+2*y+1):]
			d := out.Pix[y*out.Stride : y*out.Stride+4*w]
			for x := range w {
				for c := range 4 {
					s := uint32(r0[8*x+c]) + uint32(r0[8*x+4+c]) + uint32(r1[8*x+c]) + uint32(r1[8*x+4+c])
					d[4*x+c] = uint8((s + 2) / 4)
				}
			}
		}
	}
	const parts = 4
	if w*h < 1<<18 {
		rows(0, h)
		return out
	}
	var wg sync.WaitGroup
	for k := range parts {
		wg.Go(func() { rows(h*k/parts, h*(k+1)/parts) })
	}
	wg.Wait()
	return out
}
