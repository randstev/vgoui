package platform

import (
	"image"
	"image/color"
	"sync"
)

// ColorEmoji tells whether the system draws emoji in colour here
func ColorEmoji() bool {
	emojiMu.Lock()
	defer emojiMu.Unlock()
	return !IsHeadless() && colorEmoji()
}

// EmojiWidth is the advance of an emoji, in pixels
func EmojiWidth(s string, px float64) float64 {
	return float64(emojiOf(s, px, color.NRGBA{0, 0, 0, 255}).adv)
}

// DrawEmoji draws an emoji of the size with its left side at x and its
// baseline at y. col is for what of it has no colours.
func DrawEmoji(dst *image.RGBA, s string, px float64, col color.NRGBA, x, y int, clip image.Rectangle) {
	e := emojiOf(s, px, color.NRGBA{col.R, col.G, col.B, 255})
	if e.pix == nil {
		return
	}
	at := e.pix.Rect.Add(image.Pt(x-e.ox, y-e.base))
	r := at.Intersect(clip).Intersect(dst.Rect)
	a := uint32(col.A)
	for py := r.Min.Y; py < r.Max.Y; py++ {
		for px := r.Min.X; px < r.Max.X; px++ {
			s := e.pix.Pix[e.pix.PixOffset(px-at.Min.X, py-at.Min.Y):]
			if s[3] == 0 {
				continue
			}
			d := dst.Pix[dst.PixOffset(px, py):]
			na := 255 - uint32(s[3])*a/255
			for k := range 4 {
				d[k] = uint8(min(255, uint32(s[k])*a/255+(uint32(d[k])*na+127)/255))
			}
		}
	}
}

// emojiPic is a drawn emoji, premultiplied
type emojiPic struct {
	pix  *image.RGBA
	adv  int
	base int // the baseline from the top
	ox   int // the left side in the picture
}

type emojiKey struct {
	s   string
	px  float64
	col color.NRGBA
}

var (
	emojiMu   sync.Mutex // pictures are drawn off the UI thread too
	emojiPics = map[emojiKey]*emojiPic{}
)

func emojiOf(s string, px float64, col color.NRGBA) *emojiPic {
	emojiMu.Lock()
	defer emojiMu.Unlock()
	k := emojiKey{s, px, col}
	if e := emojiPics[k]; e != nil {
		return e
	}
	if len(emojiPics) > 512 {
		clear(emojiPics)
	}
	e := drawEmojiPic(s, px, col)
	emojiPics[k] = e
	return e
}
