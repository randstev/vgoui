package ui

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// The rasterizer's own pictures: shapes, lines, paths, text and images at
// fractional places, over a background of noise and over a see-through
// one. VGOUI_GOLDEN=write saves them to VGOUI_GOLDEN_DIR, VGOUI_GOLDEN=check
// compares (see examples/zz_perf_test.go for the windows).

// rasterScene draws everything at the scale s into a new picture
func rasterScene(s float64, see bool) *image.RGBA {
	w, h := int(640*s), int(480*s)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rnd := rand.New(rand.NewSource(7))
	for i := 0; i < len(img.Pix); i += 4 {
		v := uint8(160 + rnd.Intn(80))
		a := uint8(255)
		if see && (i/4)%w < w/2 {
			a = uint8(rnd.Intn(256))
			v = min(v, a)
		}
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = v, v-uint8(rnd.Intn(40)), v, a
	}
	cv := &canvas{img: img, clip: img.Rect}
	clips := []image.Rectangle{img.Rect, image.Rect(int(37*s), int(23*s), int(611*s), int(455*s))}
	cols := []color.NRGBA{{0x20, 0x40, 0xE0, 255}, {0xC0, 0x30, 0x20, 128}, {0x10, 0x90, 0x30, 40}, {0, 0, 0, 255}, {255, 255, 255, 200}}
	for ci, clip := range clips {
		cv.clip = clip
		off := float64(ci) * 3.37
		// rounded rectangles
		k := 0
		for _, rad := range []float64{0, 0.5, 3, 7.3, 20} {
			for _, sw := range []float64{0, 1, 1.5, 3.7} {
				col := cols[k%len(cols)]
				x, y := (10+float64(k%10)*62+off)*s, (5+float64(k/10)*40+off)*s
				r := rectF{x + 0.3*float64(k%3), y + 0.25*float64(k%4), x + 50*s + 0.7*float64(k%2), y + 32*s}
				if k%7 == 0 { // whole pixels
					r = rectF{math.Floor(r.x0), math.Floor(r.y0), math.Floor(r.x1), math.Floor(r.y1)}
				}
				if sw == 0 {
					cv.fillRRect(r, rad*s, col)
				} else {
					cv.strokeRRect(r, rad*s, sw*s, col)
				}
				k++
			}
		}
		// lines
		for k := range 24 {
			a := float64(k) * math.Pi / 12
			cx, cy := (100+off)*s, (260+off)*s
			wd := []float64{0.5, 1, 1.5, 3, 8}[k%5] * s
			cv.line(cx+10*s*math.Cos(a), cy+10*s*math.Sin(a), cx+70*s*math.Cos(a)+0.3, cy+70*s*math.Sin(a)+0.6, wd, cols[k%len(cols)])
		}
		// paths: filled and stroked, dashed
		var p Path
		p.MoveTo(200+off, 200)
		p.CubicTo(260, 150, 330, 330, 380+off, 220)
		p.QuadTo(330, 300, 260, 290)
		p.Close()
		p.Circle(300+off, 360, 40.3)
		star := Path{}
		for k := range 11 {
			r := 60.0
			if k%2 == 1 {
				r = 25
			}
			a := float64(k) * math.Pi / 5
			x, y := 480+off+r*math.Sin(a), 330-r*math.Cos(a)
			if k == 0 {
				star.MoveTo(x, y)
			} else {
				star.LineTo(x, y)
			}
		}
		star.MoveTo(470, 300)
		star.LineTo(560, 400)
		star.LineTo(420, 380)
		star.Close()
		cv.fillPath(&p, s, cols[ci], false)
		cv.fillPath(&star, s, cols[ci+1], ci == 0)
		cv.strokePath(&p, s, 2.3*s, nil, 0, false, cols[3])
		cv.strokePath(&star, s, 1*s, []float64{6, 3}, 1.5, true, cols[2+ci])
		cv.strokePath(&p, s, 0.6*s, []float64{2, 2}, 0, false, cols[4])
		wave := Path{}
		wave.MoveTo(20, 420)
		for x := 20.0; x < 620; x += 7 {
			wave.LineTo(x+off, 420+20*math.Sin(x/13))
		}
		cv.strokePath(&wave, s, 9*s, nil, 0, false, cols[1])
		cv.strokePath(&wave, s, 1.5*s, nil, 0, false, cols[0])
		// gradients
		cv.gradient(rectF{400 * s, 100 * s, (520 + off) * s, 190 * s}, cols[0], cols[4], true)
		cv.gradient(rectF{(530 + off) * s, 100 * s, 630 * s, 190.5 * s}, cols[1], cols[2], false)
	}
	// text
	f := sharedFonts()
	for k, px := range []float64{9, 11, 13, 13.5, 16, 22, 40} {
		for st := range 4 {
			cv.clip = clips[k%2]
			col := cols[(k+st)%len(cols)]
			x, y := (10+float64(st)*160)*s+0.25*float64(k), (130+float64(k)*17+float64(st)*0.4)*s
			f.face(FontStyle(st), px*s).draw(img, "Quick brown fox; Ящик №5 ½", col, x, y, cv.clip)
		}
	}
	// images: same size, scaled smooth and as squares, rounded
	src := image.NewRGBA(image.Rect(0, 0, 37, 29))
	for i := 0; i < len(src.Pix); i += 4 {
		x, y := (i/4)%37, (i/4)/37
		a := 255
		if x < 6 {
			a = x * 40
		}
		src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = uint8(x*7*a/255), uint8(y*9*a/255), uint8((x^y)*8%256*a/255), uint8(a)
	}
	cv.clip = clips[1]
	si := &shownImage{id: 1}
	cv.image(src, si, rectF{20 * s, 300 * s, 20*s + 37, 300*s + 29}, false)
	cv.image(src, nil, rectF{70 * s, 300 * s, 70*s + 74*s + 0.4, 300*s + 58*s}, true)
	cv.image(src, &shownImage{id: 2}, rectF{150 * s, 300 * s, 150*s + 60*s, 300*s + 47*s}, false)
	cv.image(src, nil, rectF{220.3 * s, 300 * s, 220*s + 50*s, 300*s + 39.6*s}, false)
	cv.imageRound(src, &shownImage{id: 3}, rectF{20 * s, 380 * s, 20*s + 60*s, 380*s + 60*s}, false, 30*s)
	cv.imageRound(src, &shownImage{id: 4}, rectF{90 * s, 380 * s, 90*s + 80*s, 380*s + 60*s}, true, 8.5*s)
	return img
}

func TestPerfRasterGolden(t *testing.T) {
	mode, dir := os.Getenv("VGOUI_GOLDEN"), os.Getenv("VGOUI_GOLDEN_DIR")
	if mode == "" || dir == "" {
		t.Skip("VGOUI_GOLDEN=write|check, VGOUI_GOLDEN_DIR")
	}
	for _, s := range []float64{1, 1.5, 2} {
		for _, see := range []bool{false, true} {
			name := fmt.Sprintf("raster s%v see%v", s, see)
			img := rasterScene(s, see)
			file := filepath.Join(dir, name+".gz")
			if mode == "write" {
				var b bytes.Buffer
				z, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
				z.Write(img.Pix)
				z.Close()
				if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			z, _ := gzip.NewReader(bytes.NewReader(data))
			var old bytes.Buffer
			old.ReadFrom(z)
			most, n := 0, 0
			for i, v := range old.Bytes() {
				d := int(v) - int(img.Pix[i])
				if d != 0 {
					most = max(most, d, -d)
					n++
				}
			}
			t.Logf("GOLDEN %-30s max %3d channels %d", name, most, n)
			if n > 0 {
				t.Errorf("%s: max %d, %d channels differ", name, most, n)
				if out := os.Getenv("VGOUI_GOLDEN_DIFF"); out != "" {
					o := &image.RGBA{Pix: old.Bytes(), Stride: img.Stride, Rect: img.Rect}
					writeDiffPNG(filepath.Join(out, name+".png"), o, img)
				}
			}
		}
	}
}

// writeDiffPNG saves the old picture, the new and their difference (×32)
// side by side
func writeDiffPNG(file string, a, b *image.RGBA) {
	r := a.Rect
	out := image.NewRGBA(image.Rect(0, 0, r.Dx()*3, r.Dy()))
	for y := range r.Dy() {
		for x := range r.Dx() {
			ca, cb := a.RGBAAt(x, y), b.RGBAAt(x, y)
			d := func(p, q uint8) uint8 { return uint8(min(255, 32*max(int(p)-int(q), int(q)-int(p)))) }
			out.SetRGBA(x, y, ca)
			out.SetRGBA(x+r.Dx(), y, cb)
			out.SetRGBA(x+2*r.Dx(), y, color.RGBA{d(ca.R, cb.R), d(ca.G, cb.G), d(ca.B, cb.B), 255})
		}
	}
	if f, err := os.Create(file); err == nil {
		png.Encode(f, out)
		f.Close()
	}
}

// --- Micro-benchmarks -------------------------------------------------------------

func benchCanvas(w, h int) *canvas {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	return &canvas{img: img, clip: img.Rect}
}

func BenchmarkRasterRRectFill(b *testing.B) {
	cv := benchCanvas(800, 600)
	b.ReportAllocs()
	for b.Loop() {
		for k := range 50 {
			x, y := float64(k%10)*70+0.3, float64(k/10)*100+0.6
			cv.fillRRect(rectF{x, y, x + 64, y + 30}, 6, color.NRGBA{0x20, 0x40, 0xE0, 255})
		}
	}
}

func BenchmarkRasterRRectFillBig(b *testing.B) {
	cv := benchCanvas(1600, 1200)
	b.ReportAllocs()
	for b.Loop() {
		cv.fillRRect(rectF{10.5, 10, 1500, 1100}, 12, color.NRGBA{0x20, 0x40, 0xE0, 200})
	}
}

func BenchmarkRasterRRectStroke(b *testing.B) {
	cv := benchCanvas(800, 600)
	b.ReportAllocs()
	for b.Loop() {
		for k := range 50 {
			x, y := float64(k%10)*70+0.3, float64(k/10)*100+0.6
			cv.strokeRRect(rectF{x, y, x + 64, y + 30}, 6, 1.5, color.NRGBA{0x20, 0x40, 0xE0, 255})
		}
	}
}

func BenchmarkRasterLine(b *testing.B) {
	cv := benchCanvas(800, 600)
	b.ReportAllocs()
	for b.Loop() {
		for k := range 50 {
			a := float64(k) * 0.13
			cv.line(400, 300, 400+250*math.Cos(a), 300+250*math.Sin(a), 1.5, color.NRGBA{0x20, 0x40, 0xE0, 255})
		}
	}
}

func benchPath() *Path {
	var p Path
	p.MoveTo(20, 300)
	for x := 20.0; x < 780; x += 3 {
		p.LineTo(x, 300+200*math.Sin(x/40)*math.Cos(x/170))
	}
	return &p
}

func BenchmarkRasterPathFill(b *testing.B) {
	cv := benchCanvas(800, 600)
	var p Path
	p.Circle(400, 300, 250.3)
	p.Circle(300, 200, 50)
	b.ReportAllocs()
	for b.Loop() {
		cv.fillPath(&p, 1, color.NRGBA{0x20, 0x40, 0xE0, 200}, false)
	}
}

func BenchmarkRasterPathStroke(b *testing.B) {
	cv := benchCanvas(800, 600)
	p := benchPath()
	b.ReportAllocs()
	for b.Loop() {
		cv.strokePath(p, 1, 2, nil, 0, false, color.NRGBA{0x20, 0x40, 0xE0, 255})
	}
}

func BenchmarkRasterPathDash(b *testing.B) {
	cv := benchCanvas(800, 600)
	p := benchPath()
	b.ReportAllocs()
	for b.Loop() {
		cv.strokePath(p, 1, 1.5, []float64{6, 4}, 0, true, color.NRGBA{0x20, 0x40, 0xE0, 255})
	}
}

func BenchmarkRasterText(b *testing.B) {
	cv := benchCanvas(800, 600)
	fc := sharedFonts().face(0, 13)
	b.ReportAllocs()
	for b.Loop() {
		for k := range 30 {
			fc.draw(cv.img, "The quick brown fox jumps over the lazy dog 0123", color.NRGBA{0x20, 0x20, 0x20, 255}, 10.3, float64(k*18), cv.clip)
		}
	}
}

func BenchmarkRasterImageScaled(b *testing.B) {
	cv := benchCanvas(800, 600)
	src := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for i := range src.Pix {
		src.Pix[i] = uint8(i * 7)
	}
	si := &shownImage{id: 1}
	b.ReportAllocs()
	for b.Loop() {
		cv.image(src, si, rectF{10, 10, 330, 250}, false)
	}
}

func BenchmarkRasterImageRound(b *testing.B) {
	cv := benchCanvas(800, 600)
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	si := &shownImage{id: 1}
	b.ReportAllocs()
	for b.Loop() {
		for k := range 20 {
			x := float64(k%10) * 70
			y := float64(k/10) * 70
			cv.imageRound(src, si, rectF{x, y, x + 64, y + 64}, false, 32)
		}
	}
}

func BenchmarkDiffLists(b *testing.B) {
	tt := NewTester(Options{Width: 1000, Height: 700}, func(u *Ctx) {
		for i := range 300 {
			u.ID(i, func() { u.Row(func() { u.Label(fmt.Sprint("row ", i)); u.Button("x") }) })
		}
	})
	defer tt.Close()
	tt.Render()
	tt.Click("x##") // nothing
	tt.Move(5, 5)
	tt.Render()
	tt.Move(15, 25)
	tt.Render()
	c := tt.Ctx
	b.ReportAllocs()
	var out []image.Rectangle
	for b.Loop() {
		out = c.diffLists(c.drawn, c.building, out[:0])
	}
}

// --- The quick ways against the plain ones -----------------------------------------

// fillRun gives what blending each pixel by itself gives
func TestFillRunReference(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for range 2000 {
		n := 1 + rnd.Intn(80)
		row := make([]uint8, n*4)
		for i := 0; i < n; i++ { // runs of one pixel, and others
			if i > 0 && rnd.Intn(3) > 0 {
				copy(row[i*4:i*4+4], row[i*4-4:i*4])
				continue
			}
			for k := range 4 {
				row[i*4+k] = uint8(rnd.Intn(256))
			}
		}
		col := color.NRGBA{uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(rnd.Intn(256))}
		a := uint32(rnd.Intn(257))
		want := bytes.Clone(row)
		for i := 0; i < n; i++ {
			blendA(want[i*4:i*4+4], col, a)
		}
		fillRun(row, col, a)
		if !bytes.Equal(row, want) {
			t.Fatalf("fillRun(%v, %d):\n%v\nwant\n%v", col, a, row, want)
		}
	}
}

// maskOver gives what draw.DrawMask gives
func TestMaskOverReference(t *testing.T) {
	rnd := rand.New(rand.NewSource(2))
	for range 200 {
		r := image.Rect(rnd.Intn(5), rnd.Intn(5), 5+rnd.Intn(20), 5+rnd.Intn(20))
		dst, src := image.NewRGBA(r), image.NewRGBA(r)
		mask := image.NewAlpha(r)
		pick := func() uint8 { // the ends often
			switch rnd.Intn(4) {
			case 0:
				return 0
			case 1:
				return 255
			}
			return uint8(rnd.Intn(256))
		}
		for i := range mask.Pix {
			mask.Pix[i] = pick()
			a := pick()
			src.Pix[i*4+3] = a
			for k := range 3 {
				src.Pix[i*4+k] = uint8(rnd.Intn(int(a) + 1))
				dst.Pix[i*4+k] = uint8(rnd.Intn(256))
			}
			dst.Pix[i*4+3] = uint8(rnd.Intn(256))
		}
		want := image.NewRGBA(r)
		copy(want.Pix, dst.Pix)
		cl := image.Rect(r.Min.X+rnd.Intn(3), r.Min.Y+rnd.Intn(3), r.Max.X-rnd.Intn(3), r.Max.Y-rnd.Intn(3)).Intersect(r)
		if cl.Empty() {
			continue
		}
		draw.DrawMask(want, cl, src, cl.Min, mask, cl.Min, draw.Over)
		maskOver(dst, cl, src, mask)
		if !bytes.Equal(dst.Pix, want.Pix) {
			t.Fatal("maskOver differs from draw.DrawMask")
		}
	}
}

// imageRound, with its masks kept by the place within the box, draws what
// the masks drawn at the place itself give
func TestImageRoundReference(t *testing.T) {
	rnd := rand.New(rand.NewSource(3))
	src := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for i := range src.Pix {
		src.Pix[i] = uint8(rnd.Intn(256)) | 0x80
	}
	cv := benchCanvas(300, 300)
	ref := benchCanvas(300, 300)
	for k := range 300 {
		q := []float64{1, 2, 4, 8, 1 << 20}[k%5] // whole pixels, halves... and any
		at := func(v float64) float64 { return math.Round(v*q) / q }
		x, y := at(rnd.Float64()*250), at(rnd.Float64()*250)
		r := rectF{x, y, x + at(5+rnd.Float64()*45), y + at(5+rnd.Float64()*45)}
		rad := at(rnd.Float64() * 30)
		square := k%7 == 0
		cv.imageRound(src, nil, r, square, rad)
		// the original: a picture and a mask of the box, put together by DrawMask
		dr := imageBox(r)
		clip := ref.clip.Intersect(ref.img.Rect).Intersect(dr)
		if clip.Empty() {
			continue
		}
		tmp := &canvas{img: image.NewRGBA(dr)}
		tmp.clip = tmp.img.Rect
		tmp.image(src, nil, r, square)
		mask := &canvas{img: image.NewRGBA(dr)}
		mask.clip = mask.img.Rect
		mask.fillRRect(r, rad, color.NRGBA{255, 255, 255, 255})
		draw.DrawMask(ref.img, clip, tmp.img, clip.Min, mask.img, clip.Min, draw.Over)
		if !bytes.Equal(cv.img.Pix, ref.img.Pix) {
			t.Fatalf("imageRound %v rad %v differs", r, rad)
		}
	}
}

// What opaqueRect says an opaque fill covers, the fill sets to its colour
func TestOccluderCovers(t *testing.T) {
	rnd := rand.New(rand.NewSource(4))
	for k := range 3000 {
		cv := benchCanvas(120, 120)
		for i := range cv.img.Pix {
			cv.img.Pix[i] = uint8(rnd.Intn(256))
		}
		q := []float64{1, 2, 4, 1 << 20}[k%4]
		at := func(v float64) float64 { return math.Round(v*q) / q }
		s := []float64{1, 1.25, 1.5, 2}[rnd.Intn(4)]
		x, y := at(rnd.Float64()*40), at(rnd.Float64()*40)
		w, h := at(rnd.Float64()*50), at(rnd.Float64()*50)
		if k%6 == 0 { // thin: less than a pixel
			w = rnd.Float64()
		}
		it := item{op: opFill, col: color.NRGBA{9, 99, 199, 255}, r: rectF{x, y, x + w, y + h},
			rad: []float64{0, 0, 0.3, 1, 4, 7.5, 30}[rnd.Intn(7)], clip: image.Rect(0, 0, 200, 200)}
		if k%5 == 0 {
			it.clip = image.Rect(rnd.Intn(30), rnd.Intn(30), 30+rnd.Intn(60), 30+rnd.Intn(60))
		}
		d := cv.img.Rect
		cv.clip = deviceClip(it.clip, s).Intersect(d)
		r := rectF{it.r.x0 * s, it.r.y0 * s, it.r.x1 * s, it.r.y1 * s}
		cv.fillRRect(r, it.rad*s, it.col)
		o, ok := opaqueRect(&it, s)
		if o = o.Intersect(cv.clip); !ok || o.Empty() {
			continue
		}
		for py := o.Min.Y; py < o.Max.Y; py++ {
			for px := o.Min.X; px < o.Max.X; px++ {
				if c := cv.img.RGBAAt(px, py); c != (color.RGBA{9, 99, 199, 255}) {
					t.Fatalf("%v rad %v scale %v: pixel %d,%d of %v is %v", it.r, it.rad, s, px, py, o, c)
				}
			}
		}
	}
}

// drawDamage draws what the background and all the items drawn in order
// give
func TestDrawDamageReference(t *testing.T) {
	rnd := rand.New(rand.NewSource(5))
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {})
	defer tt.Close()
	c := tt.Ctx
	for k := range 300 {
		s := []float64{1, 1.5, 2}[k%3]
		img := image.NewRGBA(image.Rect(0, 0, int(300*s), int(200*s)))
		dl := &displayList{}
		p := &painter{c: c, dl: dl, scale: s, bound: img.Rect, clip: image.Rect(0, 0, 300, 200)}
		at := func(v float64) float64 {
			if rnd.Intn(3) == 0 {
				return v
			}
			return math.Round(v)
		}
		for range 5 + rnd.Intn(30) {
			x, y := at(rnd.Float64()*280-20), at(rnd.Float64()*180-20)
			r := rectF{x, y, x + at(rnd.Float64()*200), y + at(rnd.Float64()*150)}
			col := color.NRGBA{uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), 255}
			if rnd.Intn(4) == 0 {
				col.A = uint8(rnd.Intn(256))
			}
			if rnd.Intn(5) == 0 {
				p.clip = image.Rect(rnd.Intn(150), rnd.Intn(100), 150+rnd.Intn(150), 100+rnd.Intn(100))
			}
			switch rnd.Intn(6) {
			case 0, 1, 2:
				p.fillF(r, []float64{0, 0, 3, 8}[rnd.Intn(4)], col)
			case 3:
				p.add(item{op: opStroke, r: r, rad: 4, w: 1 + float64(rnd.Intn(3)), col: col})
			case 4:
				p.line(r.x0, r.y0, r.x1, r.y1, 2, col)
			case 5:
				p.text(r.x0, r.y0, "Text over and under", col)
			}
		}
		d := image.Rect(rnd.Intn(int(150*s)), rnd.Intn(int(100*s)), int(150*s)+rnd.Intn(int(150*s)), int(100*s)+rnd.Intn(int(100*s)))
		if k%4 == 0 {
			d = img.Rect
		}
		for i := range img.Pix {
			img.Pix[i] = uint8(rnd.Intn(256))
		}
		ref := image.NewRGBA(img.Rect)
		copy(ref.Pix, img.Pix)
		cv := &canvas{img: img}
		c.drawDamage(cv, dl.items, d, s)
		rc := &canvas{img: ref, clip: d}
		rc.fill(c.theme.Background)
		c.drawItems(rc, dl.items, d, s)
		if !bytes.Equal(img.Pix, ref.Pix) {
			t.Fatalf("case %d: drawDamage differs", k)
		}
	}
}

// paintReference is pathRaster.paint as it was, scanning every cell
func (pr *pathRaster) paintReference(c *canvas, col color.NRGBA, evenOdd bool) {
	w := pr.r.Dx()
	stride := w + 2
	alpha := float32(col.A)
	for y := range pr.lo {
		lo, hi := int(pr.lo[y]), int(pr.hi[y])
		if hi < 0 {
			continue
		}
		row := pr.acc[y*stride : (y+1)*stride]
		hi = min(hi, len(row)-1)
		i := c.img.PixOffset(pr.r.Min.X, pr.r.Min.Y+y)
		pix := c.img.Pix[i : i+w*4 : i+w*4]
		var sum float32
		for x := lo; x <= hi; x++ {
			sum += row[x]
			row[x] = 0
			if x < w {
				if a := covAlpha(sum, alpha, evenOdd); a > 0 {
					blendA(pix[x*4:x*4+4:x*4+4], col, a)
				}
			}
		}
		if hi+1 < w && (sum > 0.002 || sum < -0.002) {
			if a := covAlpha(sum, alpha, evenOdd); a > 0 {
				fillRun(pix[(hi+1)*4:], col, a)
			}
		}
	}
	clear(pr.marks)
}

// The cells marked are all that the edges touch: paint, which skips the
// others, draws what looking at every cell draws
func TestPathPaintReference(t *testing.T) {
	rnd := rand.New(rand.NewSource(6))
	for k := range 400 {
		cv, ref := benchCanvas(200, 150), benchCanvas(200, 150)
		for i := range cv.img.Pix {
			cv.img.Pix[i] = uint8(rnd.Intn(256))
		}
		copy(ref.img.Pix, cv.img.Pix)
		if k%3 == 0 {
			cl := image.Rect(rnd.Intn(100), rnd.Intn(70), 100+rnd.Intn(100), 70+rnd.Intn(80))
			cv.clip, ref.clip = cl, cl
		}
		var p Path
		for range 1 + rnd.Intn(3) {
			p.MoveTo(rnd.Float64()*260-30, rnd.Float64()*200-25)
			for range 2 + rnd.Intn(12) {
				if rnd.Intn(3) == 0 {
					p.QuadTo(rnd.Float64()*260-30, rnd.Float64()*200-25, rnd.Float64()*260-30, rnd.Float64()*200-25)
				} else {
					p.LineTo(rnd.Float64()*260-30, rnd.Float64()*200-25)
				}
			}
			p.Close()
		}
		col := color.NRGBA{uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(1 + rnd.Intn(255))}
		evenOdd := k%2 == 0
		s := []float64{1, 1.5, 2}[k%3]
		for _, c := range []*canvas{cv, ref} {
			b := p.bounds()
			r := rectF{b.x0*s - 1, b.y0*s - 1, b.x1*s + 1, b.y1*s + 1}.bounds().Intersect(c.clip).Intersect(c.img.Rect)
			if r.Empty() {
				continue
			}
			pr := &c.pr
			pr.begin(r)
			var sx, sy, x, y float64
			p.flatten(s, func(px, py float64) { sx, sy, x, y = px, py, px, py },
				func(px, py float64) { pr.edge(x, y, px, py); x, y = px, py },
				func(bool) { pr.edge(x, y, sx, sy) })
			if c == cv {
				pr.paint(c, col, evenOdd)
			} else {
				pr.paintReference(c, col, evenOdd)
			}
		}
		if !bytes.Equal(cv.img.Pix, ref.img.Pix) {
			t.Fatalf("case %d: paint differs", k)
		}
		for i, v := range cv.pr.acc {
			if v != 0 {
				t.Fatalf("case %d: acc[%d] = %v left", k, i, v)
			}
		}
		for i, v := range cv.pr.marks {
			if v != 0 {
				t.Fatalf("case %d: marks[%d] left", k, i)
			}
		}
	}
}

// A view that sets the same theme in each run is not drawn whole each time
func TestSetThemeSameNotWhole(t *testing.T) {
	dark := false
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		if dark {
			u.SetTheme(DarkTheme())
		} else {
			u.SetTheme(LightTheme())
		}
		u.Button("One")
		u.Button("Two")
	})
	defer tt.Close()
	tt.Render()
	r, _ := tt.Find("Two")
	tt.Move(r.Min.X+3, r.Min.Y+3)
	tt.Render()
	if d := tt.Ctx.Stats().Damage; len(d) != 1 || d[0].Size().X >= 300 {
		t.Fatalf("a hover drew %v", d)
	}
	dark = true // another theme: all of it
	tt.Move(290, 190)
	img := tt.Render()
	if d := tt.Ctx.Stats().Damage; len(d) != 1 || d[0] != img.Rect {
		t.Fatalf("a new theme drew %v", d)
	}
	if tt.Ctx.Theme() != DarkTheme() {
		t.Fatal("the theme is not set")
	}
}
