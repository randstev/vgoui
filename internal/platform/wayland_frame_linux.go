package platform

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// The frame of a window where the compositor draws none (GNOME): a surface
// under that of the window, larger by the title and by the edges it is
// resized by.

const (
	wlTitle  = 32 // logical pixels
	wlEdge   = 8  // around the window
	wlButton = 32 // the width of a button
	wlCorner = 8
)

// The parts of a frame
const (
	wlNowhere = iota
	wlTitleBar
	wlClose
	wlMaximize
	wlMinimize
	wlEdges // and a set of edges: 1 top, 2 bottom, 4 left, 8 right
)

type wlFrame struct {
	w    *wlWindow
	surf wlSurface
	sub  uint32
	dirt bool

	at      int // what the pointer is over
	pressed int
}

// edge is the width of the edges now
func (f *wlFrame) edge() int {
	if f.w.maximized {
		return 0
	}
	return wlEdge
}

func (f *wlFrame) redraw() {
	f.dirt = true
	if f.w.configured {
		f.w.c.Update()
	}
}

func (f *wlFrame) close() {
	if f.sub != 0 {
		f.w.d.req(f.sub, 0)
		f.sub = 0
	}
	f.surf.close()
}

// update shows the frame as it is to be now; true if something changed: it
// is seen with the next picture of the window
func (f *wlFrame) update() bool {
	w := f.w
	if !w.ownFrame() {
		was := f.sub != 0
		f.close()
		return was
	}
	if f.sub != 0 && !f.dirt {
		return false
	}
	f.dirt = false
	d := w.d
	if f.sub == 0 {
		f.surf.open(d, wlTarget{win: w.c, frame: true}, nil)
		f.sub = d.new(nil)
		d.req(d.subcompositor, 1, f.sub, f.surf.id, w.surf.id)
		d.req(f.sub, 3, w.surf.id) // under the window
	}
	e := f.edge()
	d.req(f.sub, 1, -e, -e-wlTitle)
	fw, fh := w.w+2*e, w.h+wlTitle+2*e
	k := w.scale
	img := image.NewRGBA(image.Rect(0, 0, int(math.Round(float64(fw)*k)), int(math.Round(float64(fh)*k))))
	f.draw(img)
	f.surf.fade(w.seeThrough)
	f.surf.show(img, []image.Rectangle{img.Rect}, fw, fh, k, wlARGB, nil)
	return true
}

// buttons are those there are, from the right
func (f *wlFrame) buttons() []int {
	p := &f.w.c.platform
	all := []int{wlClose}
	if p.allowMaximize && !p.dialog {
		all = append(all, wlMaximize)
	}
	if p.allowMinimize && !p.dialog {
		all = append(all, wlMinimize)
	}
	return all
}

func (f *wlFrame) draw(img *image.RGBA) {
	w := f.w
	k := w.scale
	px := func(v float64) float32 { return float32(v * k) }
	dark := w.dark
	bg, text, line := color.RGBA{0xEB, 0xEB, 0xEB, 255}, color.RGBA{0x30, 0x30, 0x30, 255}, color.RGBA{0xB8, 0xB8, 0xB8, 255}
	hover := color.RGBA{0xD4, 0xD4, 0xD4, 255}
	if dark {
		bg, text, line = color.RGBA{0x2B, 0x2D, 0x30, 255}, color.RGBA{0xE6, 0xE6, 0xE6, 255}, color.RGBA{0x15, 0x16, 0x18, 255}
		hover = color.RGBA{0x43, 0x46, 0x4A, 255}
	}
	if !w.c.platform.focused {
		text = color.RGBA{0x88, 0x88, 0x88, 255}
	}
	e := float64(f.edge())
	fw := float64(w.w)
	// the shape of the window: round at the top
	r := float64(wlCorner)
	if w.maximized {
		r = 0
	}
	shape := func(grow float64, col color.RGBA) {
		x0, y0, x1, y1 := e-grow, e-grow, e+fw+grow, e+wlTitle+float64(w.h)+grow
		if w.maximized {
			x0, y0, x1, y1 = 0, 0, fw, wlTitle+float64(w.h)
		}
		z := vector.NewRasterizer(img.Rect.Dx(), img.Rect.Dy())
		z.MoveTo(px(x0), px(y1))
		z.LineTo(px(x0), px(y0+r))
		z.QuadTo(px(x0), px(y0), px(x0+r), px(y0))
		z.LineTo(px(x1-r), px(y0))
		z.QuadTo(px(x1), px(y0), px(x1), px(y0+r))
		z.LineTo(px(x1), px(y1))
		z.ClosePath()
		z.Draw(img, img.Rect, image.NewUniform(col), image.Point{})
	}
	shape(1, line)
	shape(0, bg)
	// nothing under the window itself: it may be see-through
	draw.Draw(img, image.Rect(int(px(e)), int(px(e+wlTitle)), int(px(e+fw)), int(px(e+wlTitle+float64(w.h)))),
		image.Transparent, image.Point{}, draw.Src)
	bar := image.Rect(int(px(e)), int(px(e)), int(px(e+fw)), int(px(e+wlTitle)))
	room := bar
	for n, b := range f.buttons() {
		x1 := e + fw - float64(n*wlButton)
		cell := image.Rect(int(px(x1-wlButton)), bar.Min.Y, int(px(x1)), bar.Max.Y)
		room.Max.X = cell.Min.X
		ink := text
		if f.at == b {
			fill, box := hover, cell.Inset(int(px(4)))
			if b == wlClose {
				fill, ink = color.RGBA{0xD8, 0x3B, 0x3B, 255}, color.RGBA{255, 255, 255, 255}
			}
			draw.Draw(img, box, image.NewUniform(fill), image.Point{}, draw.Src)
		}
		cx, cy := float64(cell.Min.X+cell.Max.X)/2/k, float64(cell.Min.Y+cell.Max.Y)/2/k
		stroke := func(x0, y0, x1, y1 float64) {
			l := math.Hypot(x1-x0, y1-y0)
			nx, ny := -(y1-y0)/l*0.6, (x1-x0)/l*0.6
			z := vector.NewRasterizer(img.Rect.Dx(), img.Rect.Dy())
			z.MoveTo(px(cx+x0+nx), px(cy+y0+ny))
			z.LineTo(px(cx+x1+nx), px(cy+y1+ny))
			z.LineTo(px(cx+x1-nx), px(cy+y1-ny))
			z.LineTo(px(cx+x0-nx), px(cy+y0-ny))
			z.ClosePath()
			z.Draw(img, img.Rect, image.NewUniform(ink), image.Point{})
		}
		switch b {
		case wlClose:
			stroke(-4.5, -4.5, 4.5, 4.5)
			stroke(-4.5, 4.5, 4.5, -4.5)
		case wlMaximize:
			if w.maximized {
				stroke(-4, 2, 0, -2)
				stroke(0, -2, 4, 2)
				stroke(-4, -3, 4, -3)
				break
			}
			stroke(-4.5, -4.5, 4.5, -4.5)
			stroke(4.5, -5, 4.5, 5)
			stroke(4.5, 4.5, -4.5, 4.5)
			stroke(-4.5, 5, -4.5, -5)
		case wlMinimize:
			stroke(-4.5, 3, 4.5, 3)
		}
	}
	if font := wlTitleFont(13 * k); font != nil && w.title != "" && room.Dx() > 0 {
		pos := font.Positions(w.title)
		tw := pos[len(pos)-1]
		asc, desc := font.Metrics()
		x := bar.Min.X + (bar.Dx()-tw)/2
		x = max(min(x, room.Max.X-tw-int(px(6))), bar.Min.X+int(px(10)))
		clip := room
		clip.Max.X -= int(px(4))
		font.Draw(img, w.title, text, x, bar.Min.Y+(bar.Dy()-asc-desc)/2, clip)
	}
}

var wlTitleFonts = map[float64]SystemFont{}

func wlTitleFont(px float64) SystemFont {
	f, ok := wlTitleFonts[px]
	if !ok {
		f, _ = openSystemFont(systemUIFontName(), px, true, false)
		wlTitleFonts[px] = f
	}
	return f
}

// part is what is at a point of the frame
func (f *wlFrame) part(x, y int) int {
	w, e := f.w, f.edge()
	x, y = x-e, y-e // by the corner of the title
	full := w.h + wlTitle
	if !w.maximized && !w.c.platform.dialog {
		edges := 0
		corner := 12
		in := x >= 0 && x < w.w && y >= 0 && y < full
		if !in || y < 3 {
			if y < 3 {
				edges |= 1
			} else if y >= full {
				edges |= 2
			}
			if x < 0 {
				edges |= 4
			} else if x >= w.w {
				edges |= 8
			}
			// near a corner both
			if edges&3 != 0 && x < corner {
				edges |= 4
			} else if edges&3 != 0 && x >= w.w-corner {
				edges |= 8
			}
			if edges&12 != 0 && y < corner {
				edges |= 1
			} else if edges&12 != 0 && y >= full-corner {
				edges |= 2
			}
			if edges != 0 && (!in || x < w.w-len(f.buttons())*wlButton) {
				return wlEdges + edges
			}
		}
	}
	if y < 0 || y >= wlTitle || x < 0 || x >= w.w {
		return wlNowhere
	}
	all := f.buttons()
	if n := (w.w - 1 - x) / wlButton; n < len(all) {
		return all[n]
	}
	return wlTitleBar
}

// onButton tells whether one of the buttons is there
func (f *wlFrame) onButton(x, y int) bool {
	p := f.part(x, y)
	return p == wlClose || p == wlMaximize || p == wlMinimize || p >= wlEdges
}

func (f *wlFrame) moved(x, y int) {
	if at := f.part(x, y); at != f.at {
		f.at = at
		f.redraw()
		f.w.d.seat.setCursor()
	}
}

func (f *wlFrame) leave() {
	if f.at != wlNowhere {
		f.at = wlNowhere
		f.redraw()
	}
}

// wlEdgeCursors are the cursors of the sets of edges
var wlEdgeCursors = map[int]uint32{1: 19, 2: 22, 4: 25, 8: 18, 5: 21, 9: 20, 6: 24, 10: 23}

func (f *wlFrame) cursor() uint32 {
	if f.at >= wlEdges {
		return wlEdgeCursors[f.at-wlEdges]
	}
	return 1
}

func (f *wlFrame) button(b MouseButton, down bool, x, y int) {
	w, d := f.w, f.w.d
	at := f.part(x, y)
	if w.toplevel == 0 {
		return
	}
	if !down {
		was := f.pressed
		f.pressed = wlNowhere
		if b != MouseButtonLeft || was != at {
			return
		}
		switch at {
		case wlClose:
			w.closeAsked()
		case wlMaximize:
			w.toggleMaximized()
		case wlMinimize:
			if f := w.c.onMinimizeRequest; f == nil || f() {
				w.c.MinimizeWindow()
			}
		}
		return
	}
	switch {
	case b == MouseButtonRight && at == wlTitleBar:
		e := f.edge()
		d.req(w.toplevel, 4, d.seat.id, d.seat.serial, x-e, y-e)
	case b != MouseButtonLeft:
	case at >= wlEdges:
		d.req(w.toplevel, 6, d.seat.id, d.seat.serial, at-wlEdges)
	case at == wlTitleBar:
		if w.c.secondClick(b, x-10000, y-10000) && w.c.platform.allowMaximize && !w.c.platform.dialog {
			w.toggleMaximized()
			return
		}
		d.req(w.toplevel, 5, d.seat.id, d.seat.serial)
	default:
		f.pressed = at
	}
}

func (w *wlWindow) toggleMaximized() {
	if w.maximized {
		w.d.req(w.toplevel, 10)
	} else {
		w.d.req(w.toplevel, 9)
	}
}
