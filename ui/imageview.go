package ui

import (
	"image"
	"math"
)

// ImageView is a picture that the user zooms and moves: a photo viewer.
// It lives in the program's data and is given to Ctx.ImageView. The zero
// value fits the picture in the view.
type ImageView struct {
	// Zoom is how many logical pixels of the view a pixel of the picture
	// takes; 0: the picture fits the view, and follows its size
	Zoom float64
	// X, Y: the point of the picture in the middle of the view
	X, Y float64
	// MaxZoom is the most screen pixels for a pixel of the picture; 0: 16
	MaxZoom float64
	// NoDrag leaves the left button to the program (the handles of a
	// crop); the wheel, two fingers and the middle button still zoom and
	// move
	NoDrag bool
	// Margin is room kept around the picture when it fits, and at its
	// edges when it is moved: for the handles of a crop, a frame
	Margin float64

	fitNext, actualNext bool
	w, h                float64 // the view, of the last run
	iw, ih              float64 // the picture
	scale               float64 // of the screen
	fit                 float64 // the zoom that fits
}

// Fit fits the picture in the view at the next run
func (v *ImageView) Fit() { v.Zoom, v.fitNext = 0, true }

// Actual shows the picture at 100% at the next run: a pixel of it on a
// pixel of the screen, about the middle
func (v *ImageView) Actual() { v.actualNext = true }

// Fitted tells whether the picture fits the view
func (v *ImageView) Fitted() bool { return v.Zoom == 0 }

// Percent is the zoom as it is shown: 100 when a pixel of the picture is a
// pixel of the screen
func (v *ImageView) Percent() float64 { return v.zoom() * v.scaleOr1() * 100 }

// ZoomAt multiplies the zoom by f keeping the point (x, y) of the view
// where it is
func (v *ImageView) ZoomAt(f, x, y float64) {
	z := v.zoom()
	ix, iy := v.ToImage(x, y)
	nz := v.clampZoom(z * f)
	v.Zoom = nz
	// the same point of the picture under (x, y)
	v.X, v.Y = ix-(x-v.w/2)/nz, iy-(y-v.h/2)/nz
	v.clampPan()
}

// ToView is where the point (x, y) of the picture is in the view
func (v *ImageView) ToView(x, y float64) (float64, float64) {
	z := v.zoom()
	return (x-v.X)*z + v.w/2, (y-v.Y)*z + v.h/2
}

// ToImage is the point of the picture at (x, y) of the view
func (v *ImageView) ToImage(x, y float64) (float64, float64) {
	z := v.zoom()
	if z == 0 {
		return 0, 0
	}
	return (x-v.w/2)/z + v.X, (y-v.h/2)/z + v.Y
}

func (v *ImageView) scaleOr1() float64 {
	if v.scale > 0 {
		return v.scale
	}
	return 1
}

// zoom is the zoom shown
func (v *ImageView) zoom() float64 {
	if v.Zoom > 0 {
		return v.Zoom
	}
	if v.fit > 0 {
		return v.fit
	}
	return 1
}

func (v *ImageView) clampZoom(z float64) float64 {
	most := v.MaxZoom
	if most <= 0 {
		most = 16
	}
	least := math.Min(v.fit, 1/v.scaleOr1())
	if least <= 0 {
		least = 0.01
	}
	return math.Max(least, math.Min(z, most/v.scaleOr1()))
}

// clampPan keeps the picture in the view: a side smaller than the view in
// the middle, a larger one with no room at its edges
func (v *ImageView) clampPan() {
	z := v.zoom()
	m := math.Max(v.Margin, 0)
	keep := func(c *float64, view, size float64) {
		half := (view/2 - m) / z
		if size*z <= view-2*m {
			*c = size / 2
			return
		}
		*c = math.Max(half, math.Min(*c, size-half))
	}
	keep(&v.X, v.w, v.iw)
	keep(&v.Y, v.h, v.ih)
}

type imageViewState struct {
	src  image.Image
	part image.Rectangle
	sub  image.Image // the visible part of src, kept while it is the same
	pan  bool        // the left button moves the picture
}

// ImageView shows img in a box that fills its column, as a Canvas does,
// and lets the user zoom it (the wheel about the pointer, Ctrl and the
// wheel, two fingers, a double click between fitting and 100%) and move it
// (a drag, the middle button, two fingers on a touchpad). It returns the
// canvas's painter, to draw over the picture (v.ToView turns points of
// the picture into the view's), and the input of the canvas.
func (c *Ctx) ImageView(id string, v *ImageView, img image.Image) (*Painter, CanvasInput) {
	p, in := c.Canvas(id)
	i := c.lastIdx
	nid := c.rec.nodes[i].id
	st := state[imageViewState](c, mix(nid, 0x1a9e)) // the canvas keeps its own under nid
	v.scale = c.scale
	if v.scale <= 0 {
		v.scale = 1
	}
	if img == nil || nilImage(img) {
		return p, in
	}
	b := img.Bounds()
	v.iw, v.ih = float64(b.Dx()), float64(b.Dy())
	v.w, v.h = p.Size()
	if v.w <= 0 || v.h <= 0 || v.iw <= 0 || v.ih <= 0 {
		return p, in
	}
	m := math.Min(math.Max(v.Margin, 0), math.Min(v.w, v.h)/4)
	v.fit = math.Min((v.w-2*m)/v.iw, (v.h-2*m)/v.ih)
	if v.fitNext {
		v.Zoom, v.fitNext = 0, false
	}
	if v.actualNext {
		v.actualNext = false
		v.ZoomAt(1/v.scale/v.zoom(), v.w/2, v.h/2)
	}
	// the input
	switch {
	case in.DoubleClick && !v.NoDrag:
		if v.Zoom == 0 || math.Abs(v.Zoom-v.fit) < 1e-9 {
			to := 1 / v.scale // 100%; a small picture that fits larger: twice that
			if to <= v.fit*1.01 {
				to = 2 * v.fit
			}
			v.ZoomAt(to/v.zoom(), in.X, in.Y)
		} else {
			v.Zoom = 0
		}
		st.pan = false
	case in.Pinch != 1 || in.PanX != 0 || in.PanY != 0:
		if in.Pinch != 1 {
			v.ZoomAt(in.Pinch, in.X, in.Y)
		}
		v.X, v.Y = v.X-in.PanX/v.zoom(), v.Y-in.PanY/v.zoom()
		if v.Zoom == 0 {
			v.Zoom = v.zoom()
		}
	case c.ev.kind == evWheel && c.wheelTarget == nid && (in.WheelFine != 0 || in.WheelX != 0):
		if c.ev.pixels && !isMod(in.Mods) { // a touchpad moves it
			if v.Zoom == 0 {
				v.Zoom = v.zoom()
			}
			v.X, v.Y = v.X-c.ev.wx/v.zoom(), v.Y-c.ev.wy/v.zoom()
		} else {
			v.ZoomAt(math.Pow(1.2, in.WheelFine), in.X, in.Y)
		}
	case in.Pressed && !v.NoDrag:
		st.pan = true
	}
	if !in.Down {
		st.pan = false
	}
	if (st.pan || in.MiddleDown) && (in.DX != 0 || in.DY != 0) && v.Zoom > 0 {
		v.X, v.Y = v.X-in.DX/v.Zoom, v.Y-in.DY/v.Zoom
	}
	if v.Zoom > 0 {
		v.Zoom = v.clampZoom(v.Zoom)
		if math.Abs(v.Zoom-v.fit) < 1e-9 {
			v.Zoom = 0 // back at the fit: it follows the size again
		}
	}
	v.clampPan()
	if st.pan && v.Zoom > 0 {
		c.SetCursor(CursorHand)
	}

	// the picture: the whole of it when it is not much larger than the
	// view (scaled once, then only moved); else the part seen
	z := v.zoom()
	x0, y0 := v.ToView(0, 0)
	dw, dh := v.iw*z, v.ih*z
	square := z*v.scale >= 3
	if dw*dh <= 4*v.w*v.h || square || z*v.scale < 1 { // smaller: from its halvings, the part seen
		st.src, st.sub = nil, nil
		if square {
			p.ImagePixels(img, x0, y0, dw, dh)
		} else {
			p.Image(img, x0, y0, dw, dh)
		}
		return p, in
	}
	ix0, iy0 := v.ToImage(0, 0)
	ix1, iy1 := v.ToImage(v.w, v.h)
	part := image.Rect(int(math.Floor(ix0)), int(math.Floor(iy0)), int(math.Ceil(ix1)), int(math.Ceil(iy1))).
		Add(b.Min).Intersect(b)
	sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok || part.Empty() {
		p.Image(img, x0, y0, dw, dh)
		return p, in
	}
	if st.src != img || st.part != part || st.sub == nil {
		st.src, st.part, st.sub = img, part, sub.SubImage(part)
	}
	px, py := v.ToView(float64(part.Min.X-b.Min.X), float64(part.Min.Y-b.Min.Y))
	p.Image(st.sub, px, py, float64(part.Dx())*z, float64(part.Dy())*z)
	return p, in
}

// PixelScale is how many pixels of the screen a logical pixel takes (the
// screen's scale and the zoom): the size to make a picture in, to be
// sharp
func (c *Ctx) PixelScale() float64 {
	if c.scale <= 0 {
		return 1
	}
	return c.scale
}
