package ui

import (
	"image"

	"github.com/randstev/vgoui/gl"
)

type glState struct {
	target *gl.Target
	img    *image.RGBA
	key    any
	err    error
}

// GLView is a Canvas with a picture drawn by OpenGL (a trial; without a
// driver it returns an error and a Canvas to draw on). draw is called when
// key or the size changed; w and h are in the screen's pixels. The painter
// draws over the picture.
//
//	var key any = app.angle
//	if app.spins {
//		key = u.Animate()
//	}
//	p, in, err := u.GLView("scene", key, func(g *gl.GL, w, h int) {
//		g.ClearColor(0, 0, 0, 1)
//		g.Clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)
//		...
//	})
func (c *Ctx) GLView(id string, key any, draw func(g *gl.GL, w, h int)) (*Painter, CanvasInput, error) {
	p, in := c.Canvas(id)
	nid := c.last
	st := state[glState](c, nid^0x9E3779B97F4A7C15)
	pn := c.prev(nid)
	if pn == nil || pn.r.Empty() || st.err != nil {
		return p, in, st.err
	}
	s := c.scale
	box := imageBox(rectF{float64(pn.r.Min.X) * s, float64(pn.r.Min.Y) * s, float64(pn.r.Max.X) * s, float64(pn.r.Max.Y) * s})
	if box.Empty() {
		return p, in, nil
	}
	if st.target == nil {
		var ctx *gl.Context
		if ctx, st.err = gl.Default(); st.err != nil {
			return p, in, st.err
		}
		st.target = ctx.NewTarget()
	}
	made := st.img == nil || st.img.Rect.Size() != box.Size()
	if made {
		st.img = image.NewRGBA(image.Rectangle{Max: box.Size()})
	}
	if made || st.key != key {
		st.key = key
		if st.err = st.target.Draw(st.img, draw); st.err != nil {
			return p, in, st.err
		}
		ImageChanged(st.img, image.Rectangle{})
	}
	p.Image(st.img, 0, 0, p.w, p.h)
	return p, in, nil
}
