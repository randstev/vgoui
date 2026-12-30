package gl

import (
	"errors"
	"image"
	"runtime"
	"sync"
	"unsafe"
)

// Context is the OpenGL of the program
type Context struct {
	GL     GL
	sys    sysContext
	mu     sync.Mutex // one thread at a time draws
	closed bool
	left   struct {
		sync.Mutex
		fbs, rbs []uint32 // of targets that are gone, to be deleted
	}
}

var (
	once    sync.Once
	shared  *Context
	openErr error
)

// Default is the context of the program, made by the first call
func Default() (*Context, error) {
	once.Do(func() { shared, openErr = open() })
	return shared, openErr
}

// New makes a context of its own, that shares nothing with the others. It
// is to be closed.
func New() (*Context, error) { return open() }

// Close frees the context and all that was made in it. No other function of
// it may be called then.
func (c *Context) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		c.sys.close()
	}
}

// Bind makes the context that of the goroutine, which keeps its thread, until
// Release: for many calls of GL one after another, which Do would make
// slower. Do, Target.Draw and Bind of other goroutines wait meanwhile.
func (c *Context) Bind() error {
	c.mu.Lock()
	runtime.LockOSThread()
	err := ErrNotSupported
	if !c.closed {
		err = c.sys.current()
	}
	if err != nil {
		runtime.UnlockOSThread()
		c.mu.Unlock()
	}
	return err
}

// Release ends what Bind began, in the same goroutine
func (c *Context) Release() {
	c.sys.release()
	runtime.UnlockOSThread()
	c.mu.Unlock()
}

func open() (*Context, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c := &Context{}
	if err := c.sys.open(&c.GL.procs); err != nil {
		return nil, err
	}
	c.GL.byValue.register(&c.GL.procs)
	c.sys.release()
	return c, nil
}

// do runs f with the context current
func (c *Context) do(f func()) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if c.closed {
		return ErrNotSupported
	}
	if err := c.sys.current(); err != nil {
		return err
	}
	defer c.sys.release()
	c.left.Lock()
	fbs, rbs := c.left.fbs, c.left.rbs
	c.left.fbs, c.left.rbs = nil, nil
	c.left.Unlock()
	for _, n := range fbs {
		c.GL.del(fDeleteFramebuffers, n)
	}
	for _, n := range rbs {
		c.GL.del(fDeleteRenderbuffers, n)
	}
	f()
	return nil
}

// Do runs f with the context current, outside a picture: to make or
// delete what the pictures use
func (c *Context) Do(f func(g *GL)) error { return c.do(func() { f(&c.GL) }) }

// samples of the antialiasing
const wantSamples = 4

// Target is a picture drawn by OpenGL in the memory of the video card and
// copied into an image
type Target struct {
	ctx     *Context
	w, h    int
	names   *targetNames
	samples int
}

// targetNames is what a target has in the context: what is drawn to, what
// its samples are put together in, and that upside down, as an image is
type targetNames struct {
	fb, rb [3]uint32
	depth  uint32
}

// NewTarget makes a target; its size is that of the images it draws
func (c *Context) NewTarget() *Target {
	t := &Target{ctx: c, names: &targetNames{}}
	runtime.AddCleanup(t, func(n *targetNames) {
		c.left.Lock()
		defer c.left.Unlock()
		c.left.fbs = append(c.left.fbs, n.fb[:]...)
		c.left.rbs = append(c.left.rbs, n.rb[0], n.rb[1], n.rb[2], n.depth)
	}, t.names)
	return t
}

func (t *Target) ensure(w, h int) bool {
	g, n := &t.ctx.GL, t.names
	if t.w == w && t.h == h {
		return true
	}
	t.w, t.h = 0, 0
	if n.fb[0] == 0 {
		for k := range n.fb {
			n.fb[k], n.rb[k] = g.gen(fGenFramebuffers), g.gen(fGenRenderbuffers)
		}
		n.depth = g.gen(fGenRenderbuffers)
		t.samples = min(wantSamples, g.getInt(maxSamples))
	}
	storage := func(rb uint32, samples int, format uintptr) {
		call(g.procs[fBindRenderbuffer], renderbuffer, uintptr(rb))
		call(g.procs[fRenderbufferStorageMultisample], renderbuffer, i(samples), format, i(w), i(h))
	}
	for k := range n.fb {
		samples := 0
		if k == 0 {
			samples = t.samples
		}
		storage(n.rb[k], samples, RGBA8)
		call(g.procs[fBindFramebuffer], framebuffer, uintptr(n.fb[k]))
		call(g.procs[fFramebufferRenderbuffer], framebuffer, colorAttachment0, renderbuffer, uintptr(n.rb[k]))
		if k == 0 {
			storage(n.depth, samples, depth24Stencil8)
			call(g.procs[fFramebufferRenderbuffer], framebuffer, depthStencilAtt, renderbuffer, uintptr(n.depth))
		}
		if call(g.procs[fCheckFramebufferStatus], framebuffer)&0xFFFFFFFF != fbComplete {
			return false
		}
	}
	t.w, t.h = w, h
	return true
}

// Draw draws a picture of img's size by f and copies it into img. The view
// is all of it, with antialiasing and a depth buffer, not cleared; the rest
// of the state is as the last f left it.
func (t *Target) Draw(img *image.RGBA, f func(g *GL, w, h int)) error {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	// the driver writes the rows at Stride: not past the end of Pix
	if img.Stride < w*4 || len(img.Pix) < (h-1)*img.Stride+w*4 {
		return errors.New("gl: the image is smaller than its rectangle")
	}
	var err error
	e := t.ctx.do(func() {
		g, n := &t.ctx.GL, t.names
		if w > g.getInt(maxRenderbuffer) || h > g.getInt(maxRenderbuffer) || !t.ensure(w, h) {
			err = ErrNotSupported
			return
		}
		call(g.procs[fBindFramebuffer], framebuffer, uintptr(n.fb[0]))
		g.Viewport(0, 0, w, h)
		f(g, w, h)
		g.Disable(SCISSOR_TEST)
		g.ColorMask(true, true, true, true)
		g.DepthMask(true)
		blit := func(from, to uint32, y0, y1 int) {
			call(g.procs[fBindFramebuffer], readFramebuffer, uintptr(from))
			call(g.procs[fBindFramebuffer], drawFramebuffer, uintptr(to))
			if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
				// Apple packs the arguments past the eighth by their own
				// size, of 4 bytes here; call gives each 8
				filter := uintptr(nearestFilter)
				call(g.procs[fBlitFramebuffer], 0, 0, i(w), i(h), 0, i(y0), i(w), i(y1), COLOR_BUFFER_BIT|filter<<32)
				return
			}
			call(g.procs[fBlitFramebuffer], 0, 0, i(w), i(h), 0, i(y0), i(w), i(y1), COLOR_BUFFER_BIT, nearestFilter)
		}
		blit(n.fb[0], n.fb[1], 0, h)
		blit(n.fb[1], n.fb[2], h, 0)
		call(g.procs[fBindFramebuffer], readFramebuffer, uintptr(n.fb[2]))
		g.BindBuffer(pixelPackBuffer, 0)
		call(g.procs[fPixelStorei], packAlignment, 4)
		call(g.procs[fPixelStorei], packRowLength, i(img.Stride/4))
		call(g.procs[fReadPixels], 0, 0, i(w), i(h), RGBA, UNSIGNED_BYTE, uintptr(unsafe.Pointer(&img.Pix[0])))
		call(g.procs[fBindFramebuffer], framebuffer, 0)
	})
	if e != nil {
		return e
	}
	runtime.KeepAlive(t)
	return err
}
