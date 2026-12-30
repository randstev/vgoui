package ui

import (
	"hash/fnv"
	"image"
	"image/color"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"
)

// avatarColors are the colours of avatars without a picture: white
// letters read on each
var avatarColors = []color.NRGBA{
	{0xC8, 0x50, 0x4B, 255}, {0xC9, 0x6A, 0x12, 255}, {0x93, 0x74, 0x10, 255}, {0x3E, 0x8E, 0x41, 255},
	{0x1F, 0x84, 0x8C, 255}, {0x2F, 0x6F, 0xE4, 255}, {0x7B, 0x4F, 0xD0, 255}, {0xC2, 0x41, 0x8A, 255},
}

// AvatarColor is the colour of the avatar of a name without a picture: the
// same name has the same one
func AvatarColor(name string) color.NRGBA {
	h := fnv.New32a()
	h.Write([]byte(name))
	return avatarColors[h.Sum32()%uint32(len(avatarColors))]
}

// Initials are the letters of an avatar: of the first two words
func Initials(name string) string {
	var b strings.Builder
	k := 0
	for _, w := range strings.Fields(name) {
		r, _ := utf8.DecodeRuneInString(w)
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
		if k++; k == 2 {
			break
		}
	}
	return b.String()
}

// Avatar shows a person or a group: the picture in a circle, or without
// one (img nil) the initials of the name on a colour of its own. Size sets
// it (32 by default); Color before it puts a dot of that colour at its
// corner: online, away.
func (c *Ctx) Avatar(name string, img image.Image) {
	i := c.add(kAvatar, "", 0)
	n := &c.rec.nodes[i]
	n.text = name
	if img != nil && !nilImage(img) {
		n.ext = img
	}
}

// nilImage tells whether the image is a nil pointer of an image type
func nilImage(img image.Image) bool {
	v := reflect.ValueOf(img)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// Badge shows a count or a short word in a pill: unread messages, "new".
// Look sets its colours (the accent by default); "" is a dot.
func (c *Ctx) Badge(text string) {
	i := c.add(kBadge, "", 0)
	c.rec.nodes[i].text = text
}

func (c *Ctx) badgeFont() fontSpec { return fontSpec{Bold, c.theme.FontSize * 0.8} }

func (c *Ctx) measureAvatar(n *node) {
	if n.kind == kAvatar {
		n.nw, n.nh = 32, 32
		if n.fixW > 0 && n.fixH == 0 {
			n.nh = n.fixW
		}
		if n.fixH > 0 && n.fixW == 0 {
			n.nw = n.fixH
		}
		return
	}
	f := c.badgeFont()
	h := c.lineHf(f) + 2
	if n.text == "" {
		n.nw, n.nh = 8, 8
		return
	}
	n.nw, n.nh = max(h, c.textWf(n.text, f)+h*6/10), h
}

func (c *Ctx) paintAvatar(p *painter, n *node) {
	d := min(n.r.Dx(), n.r.Dy())
	if d <= 0 {
		return
	}
	box := image.Rect(0, 0, d, d).Add(n.r.Min).Add(image.Pt((n.r.Dx()-d)/2, (n.r.Dy()-d)/2))
	rad := float64(d) / 2
	if img, ok := n.ext.(image.Image); ok {
		p.add(item{op: opImage, r: rf(box), rad: rad, x: &itemMore{img: img}})
	} else {
		p.fill(box, rad, AvatarColor(n.text))
		if s := Initials(n.text); s != "" {
			f := fontSpec{Bold, float64(d) * 0.4}
			w := c.measure(s, f)
			p.textF(float64(box.Min.X)+(float64(d)-w)/2, center(box, c.lineHf(f)), s, color.NRGBA{255, 255, 255, 255}, f)
		}
	}
	if n.col.A > 0 { // presence
		dot := max(8, d*3/10)
		ring := image.Rect(box.Max.X-dot, box.Max.Y-dot, box.Max.X, box.Max.Y).Add(image.Pt(1, 1))
		p.fill(ring, float64(dot)/2, c.theme.Background)
		p.fill(ring.Inset(2), float64(dot-4)/2, n.col)
	}
}

func (c *Ctx) paintBadge(p *painter, n *node) {
	fill, text := c.theme.Accent, c.theme.AccentText
	if s := n.look; s != nil && s.style != nil {
		if s.style.Fill.A > 0 {
			fill = s.style.Fill
		}
		if s.style.Text.A > 0 {
			text = s.style.Text
		}
	}
	if n.col.A > 0 {
		text = n.col
	}
	r := n.r
	if n.text == "" {
		p.fill(r, float64(min(r.Dx(), r.Dy()))/2, fill)
		return
	}
	p.fill(r, float64(r.Dy())/2, fill)
	f := c.badgeFont()
	w := c.measure(n.text, f)
	p.textF(float64(r.Min.X)+(float64(r.Dx())-w)/2, center(r, c.lineHf(f)), n.text, text, f)
}

// imageRound draws img into r with the corners rounded by rad (device
// pixels): an avatar, a picture in a message
func (cv *canvas) imageRound(img image.Image, si *shownImage, r rectF, square bool, rad float64) {
	cv.imageRoundQuick(img, si, r, square, false, rad)
}

// imageRoundQuick is imageRound; quick as of imageQuick
func (cv *canvas) imageRoundQuick(img image.Image, si *shownImage, r rectF, square, quick bool, rad float64) {
	dr := imageBox(r)
	clip := cv.clip.Intersect(cv.img.Rect).Intersect(dr)
	if clip.Empty() {
		return
	}
	n := dr.Dx() * dr.Dy() * 4
	if cap(cv.tmp) < n {
		cv.tmp = make([]uint8, n)
	}
	tmp := &canvas{img: &image.RGBA{Pix: cv.tmp[:n], Stride: dr.Dx() * 4, Rect: dr}}
	clear(tmp.img.Pix)
	tmp.clip = tmp.img.Rect
	tmp.imageQuick(img, si, r, square, quick)
	// the mask is of the place within the box: the same for each avatar of
	// a size
	o := rectF{r.x0 - float64(dr.Min.X), r.y0 - float64(dr.Min.Y), r.x1 - float64(dr.Min.X), r.y1 - float64(dr.Min.Y)}
	k := roundKey{o, rad, dr.Dx(), dr.Dy()}
	pix := cv.masks[k]
	if pix == nil {
		if len(cv.masks) >= 64 {
			clear(cv.masks)
		}
		if cv.masks == nil {
			cv.masks = map[roundKey][]uint8{}
		}
		m := &canvas{img: image.NewRGBA(image.Rect(0, 0, dr.Dx(), dr.Dy()))}
		m.clip = m.img.Rect
		m.fillRRect(o, rad, color.NRGBA{255, 255, 255, 255})
		pix = make([]uint8, dr.Dx()*dr.Dy()) // its alpha: what DrawMask takes of it, the quick way
		for i := range pix {
			pix[i] = m.img.Pix[i*4+3]
		}
		cv.masks[k] = pix
	}
	mask := &image.Alpha{Pix: pix, Stride: dr.Dx(), Rect: dr}
	maskOver(cv.img, clip, tmp.img, mask)
}

// maskOver is draw.DrawMask(dst, r, src, r.Min, mask, r.Min, draw.Over),
// with its arithmetic, and quick where the mask is all or nothing
func maskOver(dst *image.RGBA, r image.Rectangle, src *image.RGBA, mask *image.Alpha) {
	const m = 1<<16 - 1
	for y := r.Min.Y; y < r.Max.Y; y++ {
		di, si, mi := dst.PixOffset(r.Min.X, y), src.PixOffset(r.Min.X, y), mask.PixOffset(r.Min.X, y)
		d, s, ms := dst.Pix[di:di+r.Dx()*4], src.Pix[si:si+r.Dx()*4], mask.Pix[mi:mi+r.Dx()]
		for k, ma := range ms {
			sp, dp := s[k*4:k*4+4:k*4+4], d[k*4:k*4+4:k*4+4]
			switch {
			case ma == 0:
				continue
			case ma == 255 && sp[3] == 255:
				copy(dp, sp)
				continue
			}
			ma := uint32(ma) * 0x101
			sr, sg, sb, sa := uint32(sp[0])*0x101, uint32(sp[1])*0x101, uint32(sp[2])*0x101, uint32(sp[3])*0x101
			a := (m - (sa * ma / m)) * 0x101
			dp[0] = uint8((uint32(dp[0])*a + sr*ma) / m >> 8)
			dp[1] = uint8((uint32(dp[1])*a + sg*ma) / m >> 8)
			dp[2] = uint8((uint32(dp[2])*a + sb*ma) / m >> 8)
			dp[3] = uint8((uint32(dp[3])*a + sa*ma) / m >> 8)
		}
	}
}

type roundKey struct {
	r    rectF
	rad  float64
	w, h int
}
