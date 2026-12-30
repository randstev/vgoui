package ui

import (
	"image"
	"image/draw"
	"math"
	"sync"
)

// Mipmaps: a picture drawn much smaller than it is (a photo of 12 million
// pixels in a window) is scaled from a copy halved again and again, the
// smallest not smaller than it is drawn: scaling it reads only some of
// the pixels of the picture, not all of them in every frame of a zoom.

// quick tells, as an image is recorded in a paint in pixels of size, to
// draw it from its halvings, the part shown: its size changed in this
// paint, from another it had (a zoom, which may go on). Once its size
// stays, it is scaled well, once, and drawn from that. In the item's hash:
// the change of the one to the other draws all of it again, so the
// picture is never of both.
func (si *shownImage) quick(size image.Point, paint int) bool {
	if size != si.size {
		si.resized = si.size != (image.Point{})
		si.size, si.sizeAt = size, paint
	}
	return si.resized && si.sizeAt == paint
}

// level is the picture to scale from to draw img (that of si) in w×h: img
// itself (as *image.RGBA), or one of its halvings (halve), made when first
// needed
func (si *shownImage) level(img image.Image, w, h int) *image.RGBA {
	sb := img.Bounds()
	w, h = max(w, 1), max(h, 1)
	k := 0
	for sw, sh := sb.Dx(), sb.Dy(); sw/2 >= w && sh/2 >= h; k++ {
		sw, sh = sw/2, sh/2
	}
	if si.base == nil {
		si.base = asRGBA(img)
	}
	for len(si.mips) < k {
		src := si.base
		if len(si.mips) > 0 {
			src = si.mips[len(si.mips)-1]
		}
		si.mips = append(si.mips, halve(src))
	}
	if k == 0 {
		return si.base
	}
	return si.mips[k-1]
}

// asRGBA is img as *image.RGBA: itself, or a copy
func asRGBA(img image.Image) *image.RGBA {
	if m, ok := img.(*image.RGBA); ok {
		return m
	}
	b := img.Bounds()
	m := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(m, m.Rect, img, b.Min, draw.Src)
	return m
}

// tap is how a pixel of dst takes the pixels of src along one axis: from
// three in a row, at the offsets o (clamped to the edge), weighed by w in
// 1/256 that add up to 256
type tap struct {
	o [3]int32
	w [3]uint64
}

// taps are those of the pixels from..to of dst, its d0..d0+dn shown from
// the sn pixels of src. Smaller (dn < sn, down to a half): each takes the
// pixels of src it covers, by how much it covers them, as a box filter:
// none is skipped. Larger: the two nearest its middle, by its distance to
// them (bilinear). unit is the step of an offset (4: a pixel of a row).
func taps(out []tap, from, to, d0, dn, sn, unit int) []tap {
	out = out[:0]
	k := float64(sn) / float64(dn)
	for d := from; d < to; d++ {
		var t tap
		var i int
		if dn >= sn {
			f := math.Max(0, math.Min((float64(d-d0)+0.5)*k-0.5, float64(sn-1)))
			i = int(f)
			t.w[1] = uint64(math.Round((f - float64(i)) * 256))
			t.w[0] = 256 - t.w[1]
		} else {
			a, b := float64(d-d0)*k, float64(d-d0+1)*k
			i = int(a)
			var sum uint64
			for n := 1; n < 3; n++ {
				lo, hi := math.Max(a, float64(i+n)), math.Min(b, float64(i+n+1))
				if hi > lo {
					t.w[n] = uint64(math.Round((hi - lo) / (b - a) * 256))
					sum += t.w[n]
				}
			}
			t.w[0] = 256 - min(sum, 256)
		}
		for n := range 3 {
			t.o[n] = int32(min(i+n, sn-1) * unit)
		}
		out = append(out, t)
	}
	return out
}

// tapRow is the pixels at the taps of row p, each channel in 16 bits
func tapRow(p []uint8, t *tap) uint64 {
	v := spread(le32(p, int(t.o[0])))*t.w[0] + spread(le32(p, int(t.o[1])))*t.w[1]
	if t.w[2] != 0 {
		v += spread(le32(p, int(t.o[2]))) * t.w[2]
	}
	return (v + 0x0080008000800080) >> 8 & 0x00FF00FF00FF00FF
}

// scaleRows are the buffers of scaleSmooth: rows of src filtered across
var scaleRows sync.Pool

// scaleSmooth draws src (all of its Rect) scaled into dr of dst, only in
// clip, over what is there: by taps along each axis, so for a scale from
// a half up, as from a halving. Each row of src is filtered across once,
// then up to three of those down: the channels of a pixel in one uint64,
// each in 16 bits.
func scaleSmooth(dst *image.RGBA, dr, clip image.Rectangle, src *image.RGBA) {
	cl := clip.Intersect(dr).Intersect(dst.Rect)
	sr := src.Rect
	sw, sh := sr.Dx(), sr.Dy()
	if cl.Empty() || sw == 0 || sh == 0 {
		return
	}
	xt := taps(nil, cl.Min.X, cl.Max.X, dr.Min.X, dr.Dx(), sw, 4)
	yt := taps(nil, cl.Min.Y, cl.Max.Y, dr.Min.Y, dr.Dy(), sh, 1)
	w := cl.Dx()
	rows := func(y0, y1 int) {
		// the last rows of src filtered across, by their numbers: the
		// rows of dst going down take those going down
		var buf *[]uint64
		if b, ok := scaleRows.Get().(*[]uint64); ok && cap(*b) >= 4*w {
			buf = b
		} else {
			b := make([]uint64, 4*w)
			buf = &b
		}
		defer scaleRows.Put(buf)
		var tag [4]int
		for k := range tag {
			tag[k] = -1
		}
		row := func(j int) []uint64 {
			old := 0
			for k := range tag {
				if tag[k] == j {
					return (*buf)[k*w : (k+1)*w]
				}
				if tag[k] < tag[old] {
					old = k
				}
			}
			tag[old] = j
			r := (*buf)[old*w : (old+1)*w]
			p := src.Pix[src.PixOffset(sr.Min.X, sr.Min.Y+j):]
			for k := range r {
				r[k] = tapRow(p, &xt[k])
			}
			return r
		}
		for y := y0; y < y1; y++ {
			t := &yt[y-cl.Min.Y]
			r0, w0 := row(int(t.o[0])), t.w[0]
			r1, w1 := r0, uint64(0)
			if t.w[1] != 0 {
				r1, w1 = row(int(t.o[1])), t.w[1]
			}
			r2, w2 := r0, uint64(0)
			if t.w[2] != 0 {
				r2, w2 = row(int(t.o[2])), t.w[2]
			}
			di := dst.PixOffset(cl.Min.X, y)
			d := dst.Pix[di : di+w*4]
			r0, r1, r2 = r0[:w], r1[:w], r2[:w]
			for k := range w {
				v := (r0[k]*w0 + r1[k]*w1 + r2[k]*w2 + 0x0080008000800080) >> 8 & 0x00FF00FF00FF00FF
				o := d[k*4 : k*4+4 : k*4+4]
				switch al := uint32(v >> 48); al {
				case 255:
					px := pack(v)
					o[0], o[1], o[2], o[3] = uint8(px), uint8(px>>8), uint8(px>>16), uint8(px>>24)
				case 0:
				default: // premultiplied: what shows through is (255-al)/255 of what is there
					na := uint64(255 - al)
					m := spread(le32(o, 0))*na + 0x007F007F007F007F
					// x/255 as (x + x>>8 + 1)>>8, each in its 16 bits
					m = (m + (m >> 8 & 0x00FF00FF00FF00FF) + 0x0001000100010001) >> 8 & 0x00FF00FF00FF00FF
					px := pack(v + m)
					o[0], o[1], o[2], o[3] = uint8(px), uint8(px>>8), uint8(px>>16), uint8(px>>24)
				}
			}
		}
	}
	const parts = 4
	if cl.Dx()*cl.Dy() < 1<<17 {
		rows(cl.Min.Y, cl.Max.Y)
		return
	}
	var wg sync.WaitGroup
	for k := range parts {
		wg.Go(func() { rows(cl.Min.Y+cl.Dy()*k/parts, cl.Min.Y+cl.Dy()*(k+1)/parts) })
	}
	wg.Wait()
}

// le32 is the pixel at i of a row
func le32(p []uint8, i int) uint32 {
	p = p[i : i+4 : i+4]
	return uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 | uint32(p[3])<<24
}

// spread puts the four bytes of a pixel each in 16 bits of its own
func spread(u uint32) uint64 {
	x := uint64(u)
	x = (x | x<<16) & 0x0000FFFF0000FFFF
	return (x | x<<8) & 0x00FF00FF00FF00FF
}

// pack is spread undone
func pack(x uint64) uint32 {
	x &= 0x00FF00FF00FF00FF
	x = (x | x>>8) & 0x0000FFFF0000FFFF
	return uint32(x | x>>16)
}
