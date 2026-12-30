package platform

import (
	"image"
	"image/color"
	"math"
	"os"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// A window shows its frame without drawRect: (VGOUI_PRESENT=drawrect: with
// it, the way before, kept to fall back on). The view asks for
// updateLayer; the frame is painted, as ever, into the window's own buffer
// (only what changed), and what changed is copied from it into one of a
// few IOSurfaces, which becomes the contents of a layer: no CGImage, no
// CFData copy of the whole buffer, no CoreGraphics drawing into a backing
// store; the window server reads the surface itself.
//
// A surface shown may still be read when the next frame comes, so there
// are three, used in turn; each keeps what it lacks (the damage of the
// frames since it was last filled) and gets only that.
//
// Painting into the surface itself would save the copy, but it is slower
// where much is blended: three surfaces in turn are never in the caches,
// as the window's own buffer is (a canvas of 1700 shapes at 2560x1436:
// 16.3 ms to paint against 10.5, while the copy takes 0.8).
//
// What drawRect: cost (2560x1436, a label changed): a copy of all the
// buffer into a CGImage, 1.4 ms, and as much again in CoreAnimation, which
// put the image into a texture of its own: 4.6 ms of CPU a frame, 2.0 so.
var presentIOSurface = os.Getenv("VGOUI_PRESENT") != "drawrect"

const surfaceCount = 3

// ioSurfaceFormat is the pixel format of the surfaces: 'RGBA', the bytes
// in the order of image.RGBA
const ioSurfaceFormat = 0x52474241 // 'RGBA'

var (
	selWantsUpdateLayer    = objc.RegisterName("wantsUpdateLayer")
	selUpdateLayer         = objc.RegisterName("updateLayer")
	selSetWantsLayer       = objc.RegisterName("setWantsLayer:")
	selLayer               = objc.RegisterName("layer")
	selAddSublayer         = objc.RegisterName("addSublayer:")
	selRemoveFromSuper     = objc.RegisterName("removeFromSuperlayer")
	selSetContents         = objc.RegisterName("setContents:")
	selSetContentsScale    = objc.RegisterName("setContentsScale:")
	selBegin               = objc.RegisterName("begin")
	selCommit              = objc.RegisterName("commit")
	selSetDisableActions   = objc.RegisterName("setDisableActions:")
	selInitWithProperties  = objc.RegisterName("initWithProperties:")
	selLockWithOptions     = objc.RegisterName("lockWithOptions:seed:")
	selUnlockWithOptions   = objc.RegisterName("unlockWithOptions:seed:")
	selBaseAddress         = objc.RegisterName("baseAddress")
	selBytesPerRow         = objc.RegisterName("bytesPerRow")
	selIsInUse             = objc.RegisterName("isInUse")
	selSetObjectForKey     = objc.RegisterName("setObject:forKey:")
	selDictionary          = objc.RegisterName("dictionary")
	selColorWithSRGB       = objc.RegisterName("colorWithSRGBRed:green:blue:alpha:")
	selCGColor             = objc.RegisterName("CGColor")
	selSetContentsGravity  = objc.RegisterName("setContentsGravity:")
	selSetContentsRect     = objc.RegisterName("setContentsRect:")
	selSetOpaque           = objc.RegisterName("setOpaque:")
	selInsertSublayerBelow = objc.RegisterName("insertSublayer:below:")
	selSetBackgroundColor  = objc.RegisterName("setBackgroundColor:")
)

// surfaceRing is what a window shows its frames with
type surfaceRing struct {
	w, h  int
	surf  [surfaceCount]objc.ID
	dirty [surfaceCount][]image.Rectangle // what each lacks of the frame shown
	shown int                             // the surface shown; -1: none yet
	layer objc.ID                         // a sublayer of the view's: its contents is a surface
	bg    color.RGBA                      // the view's layer's colour, around the frame
	bgSet bool

	spanX0, spanX1 []int32 // copySpans' spans of the rows

	// under are the layers of the underlays shown, under the frame's, and
	// kept what those of the last frames refer to: the window server may
	// still read them
	under    []underLayer
	kept     [surfaceCount][]any
	keptNext int
}

// underLayer is a layer with the underlay it shows
type underLayer struct {
	layer objc.ID
	shows Underlay
	frame nsRect
}

// Underlays tells that the window shows them: its frame is a layer
func (c *nativeWindow) Underlays() bool { return presentIOSurface }

// SetUnderlays has updateLayer show them
func (c *nativeWindow) SetUnderlays(list []Underlay) {
	c.platform.underlays = append(c.platform.underlays[:0], list...)
}

// showUnderlays has the layers under the frame's show the underlays; dest
// is where the frame is in the view (its y goes up), h its height in pixels.
// It is called in a transaction.
func (r *surfaceRing) showUnderlays(view objc.ID, list []Underlay, dest nsRect, h int, scale float64) {
	if len(list) == 0 && len(r.under) == 0 {
		return
	}
	for len(r.under) > len(list) {
		l := r.under[len(r.under)-1].layer
		l.Send(selRemoveFromSuper)
		l.Send(selRelease)
		r.under[len(r.under)-1] = underLayer{}
		r.under = r.under[:len(r.under)-1]
	}
	changed := false
	for i, u := range list {
		if i == len(r.under) {
			l := objc.ID(objc.GetClass("CALayer")).Send(selAlloc).Send(selInit)
			l.Send(selSetContentsGravity, goStringToNS("resize"))
			l.Send(selSetOpaque, true)
			objc.Send[objc.ID](view, selLayer).Send(selInsertSublayerBelow, l, r.layer)
			r.under = append(r.under, underLayer{layer: l})
		}
		x := &r.under[i]
		frame := nsRect{
			nsPoint{dest.Origin.X + float64(u.Rect.Min.X)/scale, dest.Origin.Y + float64(h-u.Rect.Max.Y)/scale},
			nsSize{float64(u.Rect.Dx()) / scale, float64(u.Rect.Dy()) / scale},
		}
		if frame != x.frame {
			x.layer.Send(selSetFrame, frame)
			x.frame = frame
		}
		if u.Crop != x.shows.Crop {
			// (of the unit square, whose y goes up as the layer's does)
			x.layer.Send(selSetContentsRect, nsRect{nsPoint{u.Crop[0], 1 - u.Crop[1] - u.Crop[3]}, nsSize{u.Crop[2], u.Crop[3]}})
		}
		if u.Surface != x.shows.Surface {
			x.layer.Send(selSetContents, objc.ID(u.Surface))
			changed = true
		}
		x.shows = u
		x.shows.Keep = nil
	}
	if changed || len(list) == 0 {
		var keep []any
		for _, u := range list {
			keep = append(keep, u.Keep)
		}
		r.kept[r.keptNext] = keep
		r.keptNext = (r.keptNext + 1) % len(r.kept)
	}
}

var surfaceRings = map[windowId]*surfaceRing{}

// presentViewMethods are the methods of the view that make AppKit call
// updateLayer in place of drawRect:
func presentViewMethods() []objc.MethodDef {
	if !presentIOSurface {
		return nil
	}
	return []objc.MethodDef{
		{Cmd: selWantsUpdateLayer, Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: selUpdateLayer, Fn: xgViewUpdateLayer},
	}
}

// presentViewCreated makes the view layer-backed
func presentViewCreated(view objc.ID) {
	if presentIOSurface {
		view.Send(selSetWantsLayer, true)
	}
}

// presentWindowClosed lets the surfaces of the window go
func presentWindowClosed(id windowId) {
	r := surfaceRings[id]
	if r == nil {
		return
	}
	r.release()
	for _, u := range r.under {
		u.layer.Send(selRemoveFromSuper)
		u.layer.Send(selRelease)
	}
	if r.layer != 0 {
		r.layer.Send(selRemoveFromSuper)
		r.layer.Send(selRelease)
	}
	delete(surfaceRings, id)
}

func (r *surfaceRing) release() {
	for i, s := range r.surf {
		if s != 0 {
			s.Send(selRelease)
			r.surf[i] = 0
		}
	}
}

// resize makes surfaces of the size: none holds a frame; once one is
// shown, the others lack all of it
func (r *surfaceRing) resize(w, h int) bool {
	r.release()
	r.w, r.h, r.shown = w, h, -1
	props := objc.ID(objc.GetClass("NSMutableDictionary")).Send(selDictionary)
	props.Send(selSetObjectForKey, nsInt(w), goStringToNS("IOSurfaceWidth"))
	props.Send(selSetObjectForKey, nsInt(h), goStringToNS("IOSurfaceHeight"))
	props.Send(selSetObjectForKey, nsInt(4), goStringToNS("IOSurfaceBytesPerElement"))
	props.Send(selSetObjectForKey, nsInt(ioSurfaceFormat), goStringToNS("IOSurfacePixelFormat"))
	for i := range r.surf {
		s := objc.ID(objc.GetClass("IOSurface")).Send(selAlloc).Send(selInitWithProperties, props)
		if s == 0 {
			r.release()
			return false
		}
		r.surf[i] = s
		r.dirty[i] = append(r.dirty[i][:0], image.Rect(0, 0, w, h))
	}
	return true
}

// pick is the surface to paint: not the one shown, one the window server
// no longer reads if there is one
func (r *surfaceRing) pick() int {
	other := -1
	for k := 1; k <= surfaceCount; k++ {
		j := (max(r.shown, 0) + k) % surfaceCount
		if j == r.shown {
			continue
		}
		if !objc.Send[bool](r.surf[j], selIsInUse) {
			return j
		}
		if other < 0 {
			other = j
		}
	}
	return other
}

// pixels are the pixels of a locked surface
func pixels(s objc.ID, h int) ([]byte, int) {
	base := objc.Send[unsafe.Pointer](s, selBaseAddress)
	bpr := objc.Send[int](s, selBytesPerRow)
	return unsafe.Slice((*byte)(base), bpr*h), bpr
}

// copySpans copies rects from src to dst (strides of their own): a row
// gets the span from the least x to the most of the rects on it. The
// rects of several frames overlap; no pixel is copied twice.
func (r *surfaceRing) copySpans(dst []byte, dbpr int, src []byte, sbpr int, rects []image.Rectangle) {
	if cap(r.spanX0) < r.h {
		r.spanX0, r.spanX1 = make([]int32, r.h), make([]int32, r.h)
	}
	x0, x1 := r.spanX0[:r.h], r.spanX1[:r.h]
	for y := range x0 {
		x0[y], x1[y] = int32(r.w), 0
	}
	full := image.Rect(0, 0, r.w, r.h)
	for _, d := range rects {
		d = d.Intersect(full)
		for y := d.Min.Y; y < d.Max.Y; y++ {
			x0[y] = min(x0[y], int32(d.Min.X))
			x1[y] = max(x1[y], int32(d.Max.X))
		}
	}
	for y := range x0 {
		if a, b := int(x0[y])*4, int(x1[y])*4; b > a {
			copy(dst[y*dbpr+a:y*dbpr+b], src[y*sbpr+a:y*sbpr+b])
		}
	}
}

// xgViewUpdateLayer is drawRect:'s place
func xgViewUpdateLayer(self objc.ID, _ objc.SEL) {
	start := time.Now()
	win := objc.Send[objc.ID](self, selWindow)
	if win == 0 {
		return
	}
	id := wndID(win)
	w, ok := hwnds[id]
	if !ok {
		return
	}
	drawable := drawableRectInContentView(win, self)
	width := int(math.Max(1, math.Floor(drawable.Size.Width)))
	height := int(math.Max(1, math.Floor(drawable.Size.Height)))
	scale := backingScale(win)
	pixelW, pixelH := scaledSize(width, height, scale)

	r := surfaceRings[id]
	if r == nil {
		r = &surfaceRing{shown: -1}
		surfaceRings[id] = r
	}
	if r.layer == 0 {
		r.layer = objc.ID(objc.GetClass("CALayer")).Send(selAlloc).Send(selInit)
		objc.Send[objc.ID](self, selLayer).Send(selAddSublayer, r.layer)
	}
	if r.w != pixelW || r.h != pixelH || r.surf[0] == 0 {
		if !r.resize(pixelW, pixelH) {
			return
		}
	}
	// painted into the window's own buffer, which stays in the caches;
	// what the surface lacks is copied from it
	buf := growBuffer(&w.platform.paintBuffer, pixelW*pixelH*4)
	w.scale = scale
	w.damageSet = false
	w.windowPaint(&image.RGBA{Pix: buf, Stride: pixelW * 4, Rect: image.Rect(0, 0, pixelW, pixelH)})
	damage := []image.Rectangle{image.Rect(0, 0, pixelW, pixelH)}
	if w.damageSet {
		damage = w.damage
	}
	dest := nsRect{
		nsPoint{math.Floor(drawable.Origin.X), math.Floor(drawable.Origin.Y)},
		nsSize{float64(width), float64(height)},
	}
	tx := objc.ID(objc.GetClass("CATransaction"))
	if len(damage) == 0 && r.shown >= 0 { // nothing changed, but for the underlays
		if len(w.platform.underlays) > 0 || len(r.under) > 0 {
			tx.Send(selBegin)
			tx.Send(selSetDisableActions, true)
			r.showUnderlays(self, w.platform.underlays, dest, pixelH, scale)
			tx.Send(selCommit)
		}
		clear(w.platform.underlays)
		return
	}
	for j := range r.dirty {
		r.dirty[j] = append(r.dirty[j], damage...)
	}
	i := r.pick()
	s := r.surf[i]
	s.Send(selLockWithOptions, uint32(0), uintptr(0))
	pix, bpr := pixels(s, pixelH)
	r.copySpans(pix, bpr, buf, pixelW*4, r.dirty[i])
	r.dirty[i] = r.dirty[i][:0]
	s.Send(selUnlockWithOptions, uint32(0), uintptr(0))
	r.shown = i

	tx.Send(selBegin)
	tx.Send(selSetDisableActions, true)
	if bg := w.platform.bgColor; !r.bgSet || bg != r.bg {
		// what the frame leaves of the view (drawRect: filled it too)
		r.bg, r.bgSet = bg, true
		ns := objc.ID(objc.GetClass("NSColor")).Send(selColorWithSRGB,
			float64(bg.R)/255, float64(bg.G)/255, float64(bg.B)/255, float64(bg.A)/255)
		objc.Send[objc.ID](self, selLayer).Send(selSetBackgroundColor, objc.Send[uintptr](ns, selCGColor))
	}
	r.layer.Send(selSetFrame, dest)
	r.layer.Send(selSetContentsScale, scale)
	r.layer.Send(selSetContents, s)
	r.showUnderlays(self, w.platform.underlays, dest, pixelH, scale)
	clear(w.platform.underlays)
	tx.Send(selCommit)

	go_on_declare_draw_time(id, int(time.Since(start).Microseconds()))
}
