package ui

import (
	"bytes"
	"image"
	"image/draw"
	"math/rand"
	"testing"
)

// A picture of its own size is drawn by rows, with the same pixels as by
// the general way, whatever lies outside
func TestImageOverlay(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for range 200 {
		w, h := 1+rnd.Intn(40), 1+rnd.Intn(20)
		src := image.NewRGBA(image.Rect(3, 5, 3+w, 5+h))
		clearTo := -1 // a run of transparent pixels
		for k := 0; k < len(src.Pix); k += 4 {
			if rnd.Intn(90) == 0 {
				clearTo = k + 4*rnd.Intn(60)
			}
			if k < clearTo {
				continue
			}
			a := 255
			if rnd.Intn(60) == 0 {
				a = rnd.Intn(256)
			}
			for j := range 3 {
				src.Pix[k+j] = uint8(rnd.Intn(a + 1))
			}
			src.Pix[k+3] = uint8(a)
		}
		one := image.NewRGBA(image.Rect(0, 0, 50, 30))
		rnd.Read(one.Pix)
		for k := 3; k < len(one.Pix); k += 4 {
			one.Pix[k] = 255
		}
		two := image.NewRGBA(one.Rect)
		copy(two.Pix, one.Pix)
		at := image.Pt(rnd.Intn(60)-10, rnd.Intn(40)-10)
		dr := image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}
		clip := image.Rect(rnd.Intn(20), rnd.Intn(10), 20+rnd.Intn(40), 10+rnd.Intn(30))
		cv := &canvas{img: one, clip: clip}
		cv.image(src, nil, rectF{float64(dr.Min.X), float64(dr.Min.Y), float64(dr.Max.X), float64(dr.Max.Y)}, false)
		r := dr.Intersect(clip).Intersect(two.Rect)
		draw.Draw(two, r, src, src.Rect.Min.Add(r.Min.Sub(dr.Min)), draw.Over)
		if !bytes.Equal(one.Pix, two.Pix) {
			t.Fatal("the pixels differ", dr, clip)
		}
	}
}

func BenchmarkImageFullHD(b *testing.B) {
	src, dst := image.NewRGBA(image.Rect(0, 0, 1920, 1080)), image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for k := range src.Pix {
		src.Pix[k] = 255
	}
	b.Run("rows", func(b *testing.B) {
		cv := &canvas{img: dst, clip: dst.Rect}
		for b.Loop() {
			cv.overlay(src, dst.Rect)
		}
	})
	b.Run("before", func(b *testing.B) {
		for b.Loop() {
			draw.Draw(dst, dst.Rect, src, image.Point{}, draw.Over)
		}
	})
}
