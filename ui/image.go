package ui

import (
	"encoding/binary"
	"image"
	"image/draw"
	"math"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"weak"

	xdraw "golang.org/x/image/draw"
)

// Images in the display list are known by their identity: the same image
// is not drawn again. An image whose pixels the program changes is
// announced with ImageChanged, and only the rectangle that changed is
// drawn.

// imageChanges are the changes of one image
type imageChanges struct {
	ver   int
	rects [32]image.Rectangle // of the last versions, rects[ver%32]
	// family is what the image and those that follow it (ImageFollows) are known
	// by in the display list, 0 for an image alone; followed is set when there is
	// one that follows it
	family   uint64
	followed bool
}

var (
	changedMu     sync.Mutex
	changedImages = map[weak.Pointer[image.RGBA]]*imageChanges{}
)

// ImageChanged tells that the program changed the pixels of an image shown
// by Image or Painter.Image: the part in r (an empty one: all of it) is
// drawn again by the next pass. Any goroutine.
func ImageChanged(img *image.RGBA, r image.Rectangle) {
	if img == nil {
		return
	}
	if r.Empty() {
		r = img.Rect
	}
	changedMu.Lock()
	defer changedMu.Unlock()
	ch := changesOf(img)
	ch.ver++
	ch.rects[ch.ver%len(ch.rects)] = r
}

// changesOf makes the record of an image, if there is none; with changedMu
func changesOf(img *image.RGBA) *imageChanges {
	k := weak.Make(img)
	ch := changedImages[k]
	if ch == nil {
		ch = &imageChanges{}
		changedImages[k] = ch
		runtime.AddCleanup(img, func(k weak.Pointer[image.RGBA]) {
			changedMu.Lock()
			delete(changedImages, k)
			changedMu.Unlock()
		}, k)
	}
	return ch
}

// ImageFollows tells that an image is one shown before with other pixels only in
// r (an empty one: none): drawn in its place by Image or Painter.Image, only that
// part is drawn again. It is for a program that makes each picture anew, as it
// cannot change one that the window may be drawing (ImageChanged). It is to be
// called before img is shown, and prev is not to be changed any more. Any
// goroutine.
func ImageFollows(img, prev *image.RGBA, r image.Rectangle) {
	if img == nil || prev == nil || img == prev || img.Rect != prev.Rect {
		return
	}
	changedMu.Lock()
	defer changedMu.Unlock()
	p := changesOf(prev)
	if p.followed {
		return // (two that differ from it are not told apart by the versions)
	}
	p.followed = true
	if p.family == 0 {
		p.family = imageNext.Add(1)
	}
	ch := changesOf(img)
	*ch = imageChanges{ver: p.ver + 1, rects: p.rects, family: p.family}
	ch.rects[ch.ver%len(ch.rects)] = r
}

// imageFamily is what the image is known by with those it follows, 0 for none
func imageFamily(img image.Image) uint64 {
	rgba, ok := img.(*image.RGBA)
	if !ok || rgba == nil {
		return 0
	}
	changedMu.Lock()
	defer changedMu.Unlock()
	if ch := changedImages[weak.Make(rgba)]; ch != nil {
		return ch.family
	}
	return 0
}

// imageVersion counts the changes of the image; 0: never changed
func imageVersion(img image.Image) int {
	rgba, ok := img.(*image.RGBA)
	if !ok || rgba == nil {
		return 0
	}
	changedMu.Lock()
	defer changedMu.Unlock()
	if ch := changedImages[weak.Make(rgba)]; ch != nil {
		return ch.ver
	}
	return 0
}

// imageDamage is what changed in the image since the version from
func imageDamage(img image.Image, from int) image.Rectangle {
	rgba, ok := img.(*image.RGBA)
	if !ok {
		return img.Bounds()
	}
	changedMu.Lock()
	defer changedMu.Unlock()
	ch := changedImages[weak.Make(rgba)]
	if ch == nil || from > ch.ver || ch.ver-from >= len(ch.rects) {
		return rgba.Rect
	}
	var r image.Rectangle
	for v := from + 1; v <= ch.ver; v++ {
		r = r.Union(ch.rects[v%len(ch.rects)])
	}
	return r
}

// shownImage is what a window keeps of an image it draws
type shownImage struct {
	id     uint64
	frame  int         // the last paint that drew it
	scaled *image.RGBA // in the size it is drawn, for one that does not change

	size    image.Point   // the size it was recorded in last
	sizeAt  int           // the paint that recorded it in that size first
	resized bool          // recorded in another size before: a zoom, it may go on
	base    *image.RGBA   // the picture as *image.RGBA (itself, or a copy)
	mips    []*image.RGBA // the picture halved, again and again (mipmap.go)
}

var imageNext atomic.Uint64

// imageOf is the window's record of the image
func (c *Ctx) imageOf(img image.Image) *shownImage {
	if !reflect.TypeOf(img).Comparable() { // no key of a map: not kept, drawn anew
		return &shownImage{id: imageNext.Add(1), frame: c.paints}
	}
	s := c.images[img]
	if s == nil {
		if c.images == nil {
			c.images = map[image.Image]*shownImage{}
		}
		s = &shownImage{id: imageFamily(img)}
		if s.id == 0 {
			s.id = imageNext.Add(1)
		}
		c.images[img] = s
	}
	s.frame = c.paints
	return s
}

// sweepImages forgets the images no longer drawn
func (c *Ctx) sweepImages() {
	for img, s := range c.images {
		if s.frame != c.paints {
			delete(c.images, img)
		}
	}
}

// imageBox is the pixels of an image drawn in r
func imageBox(r rectF) image.Rectangle {
	return rectF{math.Round(r.x0), math.Round(r.y0), math.Round(r.x1), math.Round(r.y1)}.bounds()
}

// image draws img scaled into r (device pixels), over what is there.
// square: an enlarged image shows its pixels as squares.
func (c *canvas) image(img image.Image, si *shownImage, r rectF, square bool) {
	c.imageQuick(img, si, r, square, false)
}

// imageQuick is image; quick: one that stays the same, drawn in another
// size than before (see shownImage.quick)
func (c *canvas) imageQuick(img image.Image, si *shownImage, r rectF, square, quick bool) {
	dr := imageBox(r)
	clip := c.clip.Intersect(c.img.Rect)
	sb := img.Bounds()
	if sb.Empty() || !dr.Overlaps(clip) {
		return
	}
	dst := c.img.SubImage(clip).(*image.RGBA)
	src, isRGBA := img.(*image.RGBA)
	switch {
	case dr.Size() == sb.Size() && isRGBA:
		c.overlay(src, dr)
	case dr.Size() == sb.Size():
		draw.Draw(dst, dr, img, sb.Min, draw.Over)
	case square && isRGBA:
		c.pixels(src, dr)
	case square:
		xdraw.NearestNeighbor.Scale(dst, dr, img, sb, draw.Over, nil)
	case si != nil && imageVersion(img) == 0:
		// one that stays the same: scaled well, once, from the halving
		// nearest in size; while its size changes from paint to paint (a
		// zoom), only the part shown, from that halving
		// (the same filter both ways: a picture drawn quickly in part and
		// well in part is whole)
		lvl := si.level(img, dr.Dx(), dr.Dy())
		if dr.Dx() > 4096 || dr.Dy() > 4096 || quick {
			scaleSmooth(c.img, dr, clip, lvl)
			return
		}
		if si.scaled == nil || si.scaled.Rect.Size() != dr.Size() {
			si.scaled = image.NewRGBA(image.Rect(0, 0, dr.Dx(), dr.Dy()))
			scaleSmooth(si.scaled, si.scaled.Rect, si.scaled.Rect, lvl)
		}
		c.overlay(si.scaled, dr)
	default:
		xdraw.ApproxBiLinear.Scale(dst, dr, img, sb, draw.Over, nil)
	}
}

// overlay draws src over dr, of the same size. The rows without a
// see-through pixel, which are most, are copied.
func (c *canvas) overlay(src *image.RGBA, dr image.Rectangle) {
	r := dr.Intersect(c.clip).Intersect(c.img.Rect)
	if r.Empty() {
		return
	}
	off := src.Rect.Min.Sub(dr.Min)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		si, di := src.PixOffset(r.Min.X+off.X, y+off.Y), c.img.PixOffset(r.Min.X, y)
		s, d := src.Pix[si:si+r.Dx()*4], c.img.Pix[di:di+r.Dx()*4]
		if opaqueRow(s) {
			copy(d, s)
			continue
		}
		overlayRow(d, s)
	}
}

// overlayRow draws pixels over others: it copies the opaque ones, and passes
// over the transparent ones, which mostly come in runs
func overlayRow(d, s []uint8) {
	d = d[:len(s)]
	for i := 0; i+4 <= len(s); {
		if i+32 <= len(s) {
			a, b := binary.LittleEndian.Uint64(s[i:]), binary.LittleEndian.Uint64(s[i+8:])
			x, y := binary.LittleEndian.Uint64(s[i+16:]), binary.LittleEndian.Uint64(s[i+24:])
			const alpha = 0xFF000000_FF000000
			if a|b|x|y == 0 {
				i += 32
				continue
			}
			if a&b&x&y&alpha == alpha {
				copy(d[i:i+32], s[i:i+32])
				i += 32
				continue
			}
		}
		for end := min(i+32, len(s)); i < end; i += 4 {
			sp, dp := s[i:i+4:i+4], d[i:i+4:i+4]
			switch a := uint32(sp[3]); a {
			case 255:
				copy(dp, sp)
			case 0:
				if sp[0]|sp[1]|sp[2] == 0 {
					continue
				}
				fallthrough
			default:
				// (as image/draw does it)
				m := (65535 - a*0x101) * 0x101
				dp[0] = uint8((uint32(dp[0])*m/65535 + uint32(sp[0])*0x101) >> 8)
				dp[1] = uint8((uint32(dp[1])*m/65535 + uint32(sp[1])*0x101) >> 8)
				dp[2] = uint8((uint32(dp[2])*m/65535 + uint32(sp[2])*0x101) >> 8)
				dp[3] = uint8((uint32(dp[3])*m/65535 + a*0x101) >> 8)
			}
		}
	}
}

// opaqueRow tells whether the alpha of all the pixels is 255
func opaqueRow(s []uint8) bool {
	const alpha = 0xFF000000_FF000000
	for len(s) >= 32 {
		v := binary.LittleEndian.Uint64(s) & binary.LittleEndian.Uint64(s[8:]) &
			binary.LittleEndian.Uint64(s[16:]) & binary.LittleEndian.Uint64(s[24:])
		if v&alpha != alpha {
			return false
		}
		s = s[32:]
	}
	for k := 3; k < len(s); k += 4 {
		if s[k] != 255 {
			return false
		}
	}
	return true
}

// pixels draws src into dr with its pixels as squares
func (c *canvas) pixels(src *image.RGBA, dr image.Rectangle) {
	r := dr.Intersect(c.clip).Intersect(c.img.Rect)
	if r.Empty() {
		return
	}
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if cap(c.sx) < r.Dx() {
		c.sx = make([]int, r.Dx())
	}
	sx := c.sx[:r.Dx()]
	for k := range sx {
		sx[k] = (r.Min.X + k - dr.Min.X) * sw / dr.Dx() * 4
	}
	lastY, opaque := -1, false
	for y := r.Min.Y; y < r.Max.Y; y++ {
		sy := (y - dr.Min.Y) * sh / dr.Dy()
		di := c.img.PixOffset(r.Min.X, y)
		d := c.img.Pix[di : di+r.Dx()*4]
		if sy == lastY && opaque { // the row above again
			copy(d, c.img.Pix[di-c.img.Stride:di-c.img.Stride+len(d)])
			continue
		}
		s := src.Pix[src.PixOffset(src.Rect.Min.X, src.Rect.Min.Y+sy):]
		lastY, opaque = sy, true
		for k, x := range sx {
			sp := s[x : x+4 : x+4]
			dp := d[k*4 : k*4+4 : k*4+4]
			switch a := uint32(sp[3]); a {
			case 255:
				copy(dp, sp)
			case 0:
				opaque = false
			default:
				opaque = false
				na := 255 - a
				dp[0] = uint8(uint32(sp[0]) + div255(uint32(dp[0])*na))
				dp[1] = uint8(uint32(sp[1]) + div255(uint32(dp[1])*na))
				dp[2] = uint8(uint32(sp[2]) + div255(uint32(dp[2])*na))
				dp[3] = uint8(a + div255(uint32(dp[3])*na))
			}
		}
	}
}
