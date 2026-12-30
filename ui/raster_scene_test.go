package ui

import (
	"image/color"
	"math"
	"math/rand/v2"
	"testing"
)

// canvasScene draws what the canvas of shapes draws in a frame: 1500
// rounded rectangles and 200 circles, see-through, over a light ground, in
// a window of 2560x1436 pixels (1280x718 at 2x). t moves them.
func canvasScene(cv *canvas, t float64) {
	const s = 2
	w, h := float64(cv.img.Rect.Dx())/s, float64(cv.img.Rect.Dy())/s
	cv.fill(color.NRGBA{250, 250, 250, 255})
	for i := range 1500 {
		x := math.Mod(float64(i*37)+t*40, w)
		y := math.Mod(float64(i*53)+t*25, h)
		cv.fillRRect(rectF{x * s, y * s, (x + 40) * s, (y + 24) * s}, 6*s, color.NRGBA{uint8(i * 7), uint8(i * 13), 200, 200})
	}
	for i := range 200 {
		x, y := math.Mod(float64(i*91)+t*60, w), math.Mod(float64(i*17)+t*30, h)
		cv.fillRRect(rectF{(x - 14) * s, (y - 14) * s, (x + 14) * s, (y + 14) * s}, 14*s, color.NRGBA{200, uint8(i), 40, 160})
	}
}

func BenchmarkRasterCanvasScene(b *testing.B) {
	cv := benchCanvas(2560, 1436)
	t := 0.0
	for b.Loop() {
		canvasScene(cv, t)
		t += 1.0 / 30
	}
}

// blendA one channel at a time, as it is: what a quicker blendA and
// fillRun (packed, SIMD) must give, to the byte
func oldBlendA(d []uint8, col color.NRGBA, a uint32) {
	if a >= 255 {
		d[0], d[1], d[2], d[3] = col.R, col.G, col.B, 255
		return
	}
	na := 255 - a
	d[0] = uint8(div255(uint32(col.R)*a + uint32(d[0])*na))
	d[1] = uint8(div255(uint32(col.G)*a + uint32(d[1])*na))
	d[2] = uint8(div255(uint32(col.B)*a + uint32(d[2])*na))
	d[3] = uint8(a + div255(uint32(d[3])*na))
}

func TestBlendExact(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 4))
	edge := []uint8{0, 1, 127, 128, 254, 255}
	for a := uint32(0); a <= 255; a++ {
		for n := range 3000 {
			var col color.NRGBA
			var d [4]uint8
			if n < len(edge)*len(edge) { // the edges: every pair of a colour and what is under it
				c, u := edge[n/len(edge)], edge[n%len(edge)]
				col, d = color.NRGBA{c, c, c, c}, [4]uint8{u, u, u, u}
			} else {
				col = color.NRGBA{uint8(rnd.IntN(256)), uint8(rnd.IntN(256)), uint8(rnd.IntN(256)), 255}
				for k := range d {
					d[k] = uint8(rnd.IntN(256))
				}
			}
			want, got := d, d
			oldBlendA(want[:], col, a)
			blendA(got[:], col, a)
			if want != got {
				t.Fatalf("a %d, %v over %v: %v, want %v", a, col, d, got, want)
			}
		}
	}
	// a run: pixels of one colour and changing ones, odd lengths
	for n := range 2000 {
		row := make([]uint8, 4*(1+rnd.IntN(40)))
		for k := range row {
			if rnd.IntN(3) == 0 {
				row[k] = uint8(rnd.IntN(256))
			} else {
				row[k] = 77
			}
		}
		col := color.NRGBA{uint8(rnd.IntN(256)), uint8(rnd.IntN(256)), uint8(rnd.IntN(256)), 255}
		a := uint32(rnd.IntN(255))
		want := append([]uint8(nil), row...)
		for k := 0; k < len(want); k += 4 {
			oldBlendA(want[k:k+4], col, a)
		}
		fillRun(row, col, a)
		if string(row) != string(want) {
			t.Fatalf("run %d: %v, want %v", n, row, want)
		}
	}
}
