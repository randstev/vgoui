package ui

import (
	"image"
	"math"
	"math/rand/v2"
	"testing"
)

// scaleSmooth against the same filters in floats: the colours of the
// pixels within 2 of 255, see-through ones over what was there too, only
// in the clip; smaller and larger, along each axis
func TestScaleSmooth(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	for _, opaque := range []bool{true, false} {
		src := image.NewRGBA(image.Rect(3, 5, 3+61, 5+47)) // a Min not at 0
		for i := 0; i < len(src.Pix); i += 4 {
			a := uint8(255)
			if !opaque {
				a = uint8(rnd.IntN(256))
			}
			for c := range 3 { // premultiplied: no more than the alpha
				src.Pix[i+c] = uint8(rnd.IntN(int(a) + 1))
			}
			src.Pix[i+3] = a
		}
		for _, size := range []image.Point{{61, 47}, {40, 30}, {31, 24}, {50, 47}, {61, 40}, {90, 60}, {45, 70}} {
			dst := image.NewRGBA(image.Rect(0, 0, 100, 80))
			for i := range dst.Pix {
				dst.Pix[i] = uint8(100 + i%50)
			}
			old := append([]uint8(nil), dst.Pix...)
			dr := image.Rectangle{image.Pt(7, 9), image.Pt(7, 9).Add(size)}
			clip := image.Rect(10, 0, 60, 50)
			scaleSmooth(dst, dr, clip, src)
			for y := range dst.Rect.Dy() {
				for x := range dst.Rect.Dx() {
					o := dst.PixOffset(x, y)
					if !image.Pt(x, y).In(dr.Intersect(clip)) {
						for c := range 4 {
							if dst.Pix[o+c] != old[o+c] {
								t.Fatalf("pixel %d,%d outside the clip changed", x, y)
							}
						}
						continue
					}
					want := refSmooth(src, dr, x, y)
					na := 1 - want[3]/255
					for c := range 4 {
						w := want[c] + float64(old[o+c])*na
						if d := math.Abs(float64(dst.Pix[o+c]) - w); d > 2 {
							t.Fatalf("opaque %v, size %v: pixel %d,%d channel %d is %d, want %.1f",
								opaque, size, x, y, c, dst.Pix[o+c], w)
						}
					}
				}
			}
		}
	}
}

// refSmooth is pixel x, y of src drawn into dr, in floats: a box filter
// along an axis where it is smaller, bilinear where larger
func refSmooth(src *image.RGBA, dr image.Rectangle, x, y int) [4]float64 {
	wx := refWeights(x-dr.Min.X, dr.Dx(), src.Rect.Dx())
	wy := refWeights(y-dr.Min.Y, dr.Dy(), src.Rect.Dy())
	var v [4]float64
	for j, ky := range wy {
		for i, kx := range wx {
			o := src.PixOffset(src.Rect.Min.X+i, src.Rect.Min.Y+j)
			for c := range 4 {
				v[c] += float64(src.Pix[o+c]) * kx * ky
			}
		}
	}
	return v
}

// refWeights are the weights of the pixels of src for pixel d of dst
func refWeights(d, dn, sn int) map[int]float64 {
	w := map[int]float64{}
	k := float64(sn) / float64(dn)
	if dn >= sn {
		f := math.Max(0, math.Min((float64(d)+0.5)*k-0.5, float64(sn-1)))
		i := int(f)
		w[i] += 1 - (f - float64(i))
		w[min(i+1, sn-1)] += f - float64(i)
		return w
	}
	a, b := float64(d)*k, float64(d+1)*k
	for i := int(a); float64(i) < b && i < sn; i++ {
		if lo, hi := math.Max(a, float64(i)), math.Min(b, float64(i+1)); hi > lo {
			w[i] += (hi - lo) / (b - a)
		}
	}
	return w
}

// the halvings drawn: what a zoom out of a photo costs in a frame
func BenchmarkScaleSmooth(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 2000, 1500))
	for i := range src.Pix {
		src.Pix[i] = uint8(i * 7)
	}
	for i := 3; i < len(src.Pix); i += 4 {
		src.Pix[i] = 255
	}
	dst := image.NewRGBA(image.Rect(0, 0, 2560, 1436))
	dr := image.Rect(0, 0, 1500, 1125)
	for b.Loop() {
		scaleSmooth(dst, dr, dst.Rect, src)
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(dr.Dx()*dr.Dy()), "ns/pixel")
}

// A picture zoomed is drawn quickly while its size changes, well once it
// stays: drawn bit by bit, it is what is drawn at once, at every step
// (the change of the way draws all of it again), within 2 a channel
func TestImageZoomWhole(t *testing.T) {
	opaque := image.NewRGBA(image.Rect(0, 0, 1600, 1200))
	clear := image.NewNRGBA(image.Rect(0, 0, 900, 700)) // not RGBA, see-through
	for y := range 1200 {
		for x := range 1600 {
			dx, dy := float64(x-800), float64(y-600)
			v := uint8(127.5 + 127.5*math.Cos((dx*dx+dy*dy)/900)) // rings, finer outwards
			o := opaque.PixOffset(x, y)
			opaque.Pix[o], opaque.Pix[o+1], opaque.Pix[o+2], opaque.Pix[o+3] = v, 255-v, uint8(x), 255
			if x < 900 && y < 700 {
				o = clear.PixOffset(x, y)
				clear.Pix[o], clear.Pix[o+1], clear.Pix[o+2], clear.Pix[o+3] = 255-v, v, uint8(y), uint8(x/4)
			}
		}
	}
	size := 300.0
	tt := NewTester(Options{Width: 600, Height: 450}, func(u *Ctx) {
		p, _ := u.Canvas("c")
		p.Image(opaque, 10, 10, size, size*0.75)
		p.Image(clear, 60, 40, size*0.9, size*0.7)
	})
	defer tt.Close()
	var last []uint8
	for step, s := range []float64{300, 310, 337, 337, 337, 200, 451, 451, 120, 121, 121, 121, 500} {
		size = s
		tt.Ctx.Wake() // view runs, with the new size
		tt.Settle()
		a, b := tt.Render(), tt.Redraw()
		if step > 0 && s != 337 && s != 451 && s != 121 && string(a.Pix) == string(last) {
			t.Fatalf("step %d: the size did not change the picture", step)
		}
		last = a.Pix
		for i := range a.Pix {
			if d := int(a.Pix[i]) - int(b.Pix[i]); d > 2 || d < -2 {
				x, y := i/4%a.Rect.Dx(), i/4/a.Rect.Dx()
				t.Fatalf("step %d (size %v): pixel %d,%d is %v bit by bit, %v at once", step, s, x, y,
					a.RGBAAt(x, y), b.RGBAAt(x, y))
			}
		}
	}
}
