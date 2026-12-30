package ui

import (
	"image"
	"image/color"
	"math"
	"math/rand"
	"slices"
	"testing"
)

var testBlack = color.NRGBA{0, 0, 0, 255}

func whiteCanvas(w, h int) *canvas {
	cv := &canvas{img: image.NewRGBA(image.Rect(0, 0, w, h))}
	cv.clip = cv.img.Rect
	cv.fill(color.NRGBA{255, 255, 255, 255})
	return cv
}

// ink is how much of the picture is covered, in pixels
func ink(img *image.RGBA) float64 {
	s := 0.0
	for k := 0; k < len(img.Pix); k += 4 {
		s += float64(255-img.Pix[k]) / 255
	}
	return s
}

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s: %.2f, want %.2f", what, got, want)
	}
}

func TestPathAreas(t *testing.T) {
	fill := func(build func(p *Path), evenOdd bool) float64 {
		cv := whiteCanvas(200, 200)
		var p Path
		build(&p)
		cv.fillPath(&p, 1, testBlack, evenOdd)
		return ink(cv.img)
	}
	near(t, "rectangle", fill(func(p *Path) { p.Rect(10.5, 20.25, 50, 30) }, false), 1500, 1)
	near(t, "triangle", fill(func(p *Path) { p.Polyline(10, 10, 110, 10, 10, 90) }, false), 4000, 3)
	near(t, "circle", fill(func(p *Path) { p.Circle(100, 100, 60) }, false), math.Pi*3600, 15)
	ring := func(p *Path) { p.Circle(100, 100, 60); p.Circle(100, 100, 30) }
	near(t, "two discs", fill(ring, false), math.Pi*3600, 15)
	near(t, "ring", fill(ring, true), math.Pi*2700, 15)
	near(t, "half outside", fill(func(p *Path) { p.Rect(-50, 100, 100, 500) }, false), 50*100, 1)
	near(t, "all over", fill(func(p *Path) { p.Rect(-1e5, -1e5, 2e5, 2e5) }, false), 40000, 1)
	near(t, "nowhere", fill(func(p *Path) { p.Rect(300, 0, 20, 20) }, false), 0, 0)
	near(t, "not a number", fill(func(p *Path) { p.Polyline(0, 0, math.NaN(), 10, math.Inf(1), 4) }, false), 0, 40000)

	stroke := func(build func(p *Path), w float64, dash []float64, butt bool) float64 {
		cv := whiteCanvas(200, 200)
		var p Path
		build(&p)
		cv.strokePath(&p, 1, w, dash, 0, butt, testBlack)
		return ink(cv.img)
	}
	line := func(p *Path) { p.Polyline(20, 20, 120, 20) }
	near(t, "butt line", stroke(line, 4, nil, true), 400, 1)
	near(t, "round line", stroke(line, 10, nil, false), 1000+math.Pi*25, 3)
	near(t, "dashes", stroke(line, 4, []float64{10, 10}, true), 200, 2)
	near(t, "thin line", stroke(line, 0.5, nil, true), 50, 2)
	near(t, "square", stroke(func(p *Path) { p.Rect(20, 20, 100, 100) }, 2, nil, false), 800, 4)
	near(t, "circle's line", stroke(func(p *Path) { p.Circle(100, 100, 50) }, 3, nil, false), 2*math.Pi*50*3, 8)
	near(t, "a point", stroke(func(p *Path) { p.MoveTo(50, 50) }, 10, nil, false), math.Pi*25, 2.1)
}

// what is drawn inside a clip does not depend on the clip
func TestPathClip(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for n := range 60 {
		var p Path
		for range 5 {
			f := func() float64 { return rnd.Float64()*300 - 100 }
			switch rnd.Intn(4) {
			case 0:
				p.MoveTo(f(), f())
			case 1:
				p.LineTo(f(), f())
			case 2:
				p.QuadTo(f(), f(), f(), f())
			default:
				p.CubicTo(f(), f(), f(), f(), f(), f())
			}
		}
		draw := func(cv *canvas) {
			if n%2 == 0 {
				cv.fillPath(&p, 1.25, testBlack, n%4 == 0)
			} else {
				cv.strokePath(&p, 1.25, 1+float64(n%7), nil, 0, false, testBlack)
			}
		}
		whole := whiteCanvas(150, 150)
		draw(whole)
		part := whiteCanvas(150, 150)
		clip := image.Rect(20+rnd.Intn(40), 10+rnd.Intn(40), 70+rnd.Intn(60), 80+rnd.Intn(60))
		part.clip = clip
		draw(part)
		for y := range 150 {
			for x := range 150 {
				a, b := int(whole.img.RGBAAt(x, y).R), int(part.img.RGBAAt(x, y).R)
				if !image.Pt(x, y).In(clip) {
					a = 255
				}
				if a-b > 2 || b-a > 2 {
					t.Fatalf("shape %d at %d,%d: %d whole, %d clipped to %v", n, x, y, a, b, clip)
				}
			}
		}
		for k, v := range part.pr.acc {
			if v != 0 {
				t.Fatalf("shape %d left %v in the buffer at %d", n, v, k)
			}
		}
	}
}

// the fast drawing of rounded boxes is the one by the formula
func TestRRectReference(t *testing.T) {
	rnd := rand.New(rand.NewSource(2))
	for range 80 {
		x, y := rnd.Float64()*20, rnd.Float64()*20
		r := rectF{x, y, x + 1 + rnd.Float64()*60, y + 1 + rnd.Float64()*60}
		rad := rnd.Float64() * 20
		cv := whiteCanvas(90, 90)
		cv.fillRRect(r, rad, testBlack)
		m := math.Min(r.x1-r.x0, r.y1-r.y0) / 2
		for py := range 90 {
			for px := range 90 {
				want := 255 - 255*rrectCoverage(r, math.Min(rad, m), float64(px)+0.5, float64(py)+0.5)
				if got := float64(cv.img.RGBAAt(px, py).R); math.Abs(got-want) > 2 {
					t.Fatalf("box %v radius %.2f at %d,%d: %v, want %.1f", r, rad, px, py, got, want)
				}
			}
		}
	}
}

func TestPathText(t *testing.T) {
	cv := whiteCanvas(200, 60)
	var p Path
	p.Text(10, 10, "Word", Bold, 32)
	cv.fillPath(&p, 1, testBlack, false)
	shape := ink(cv.img)
	ref := whiteCanvas(200, 60)
	newGoFace(Bold, 32).draw(ref.img, "Word", testBlack, 10, 10, ref.img.Rect)
	near(t, "letters", shape, ink(ref.img), shape*0.03)
	diff := 0.0
	for k := 0; k < len(cv.img.Pix); k += 4 {
		diff += math.Abs(float64(cv.img.Pix[k])-float64(ref.img.Pix[k])) / 255
	}
	if diff > shape*0.15 {
		t.Errorf("the letters lie elsewhere: %.1f of %.1f", diff, shape)
	}
}

func TestPainterTransform(t *testing.T) {
	var got [4]float64
	tt := NewTester(Options{Width: 220, Height: 220}, func(u *Ctx) {
		p, _ := u.Canvas("c")
		p.Save()
		p.Translate(50, 60)
		p.Rotate(math.Pi / 2)
		p.Scale(2, 2)
		got[0], got[1] = p.ToCanvas(10, 0)
		got[2], got[3] = p.FromCanvas(50, 80)
		p.Rect(0, 0, 10, 20, 0, testBlack) // on the canvas: x 10..50, y 60..80
		p.Text(0, 0, "x", color.NRGBA{255, 0, 0, 255})
		p.Restore()
		p.Clip(100, 100, 20, 20)
		p.Circle(110, 110, 80, testBlack)
	})
	defer tt.Close()
	for k, want := range []float64{50, 80, 10, 0} {
		near(t, "transform", got[k], want, 1e-9)
	}
	r, _ := tt.Find("c")
	img := tt.Render()
	dark := func(x, y int) bool { return img.RGBAAt(r.Min.X+x, r.Min.Y+y).R < 128 }
	for _, c := range []struct {
		x, y int
		want bool
	}{{12, 62, true}, {47, 78, true}, {53, 70, false}, {30, 58, false}, {30, 82, false}, {102, 102, true}, {118, 118, true}, {98, 110, false}, {122, 110, false}} {
		if dark(c.x, c.y) != c.want {
			t.Errorf("at %d,%d dark: %v", c.x, c.y, !c.want)
		}
	}
}

func TestImageChanged(t *testing.T) {
	pic := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for k := range pic.Pix {
		pic.Pix[k] = 255
	}
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		p, _ := u.Canvas("c")
		p.ImagePixels(pic, 0, 0, 200, 200)
	})
	defer tt.Close()
	tt.Render()
	tt.Ctx.pass()
	tt.Render()
	if d := tt.Ctx.Stats().Damage; len(d) != 0 {
		t.Fatalf("drawn again with no change: %v", d)
	}
	pic.SetRGBA(50, 50, color.RGBA{255, 0, 0, 255})
	ImageChanged(pic, image.Rect(50, 50, 51, 51))
	tt.Ctx.pass()
	img := tt.Render()
	d := tt.Ctx.Stats().Damage
	if len(d) != 1 || d[0].Dx() > 12 || d[0].Dy() > 12 {
		t.Fatalf("damage %v", d)
	}
	r, _ := tt.Find("c")
	if at := img.RGBAAt(r.Min.X+101, r.Min.Y+101); at.R != 255 || at.G != 0 {
		t.Fatalf("the changed pixel: %v", at)
	}
}

// Whatever changes, the picture drawn by damage is the one drawn whole
func TestDamageIsExact(t *testing.T) {
	type shape struct {
		kind       int
		x, y, w, h float64
		col        color.NRGBA
	}
	rnd := rand.New(rand.NewSource(3))
	random := func() shape {
		return shape{rnd.Intn(6), rnd.Float64() * 150, rnd.Float64() * 150, 10 + rnd.Float64()*80, 10 + rnd.Float64()*80,
			color.NRGBA{uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(155 + rnd.Intn(101))}}
	}
	var shapes []shape
	for range 8 {
		shapes = append(shapes, random())
	}
	key, dx := 0, 0.0
	tt := NewTester(Options{Width: 260, Height: 260}, func(u *Ctx) {
		p, _ := u.Canvas("c")
		draw := func(list []shape) {
			for _, s := range list {
				switch s.kind {
				case 0:
					p.Rect(s.x, s.y, s.w, s.h, 5, s.col)
				case 1:
					p.Line(s.x, s.y, s.x+s.w, s.y+s.h, 4, s.col)
				case 2:
					p.Text(s.x, s.y, "some text", s.col)
				case 3:
					p.Polygon(s.col, s.x, s.y, s.x+s.w, s.y, s.x, s.y+s.h)
				case 4:
					p.Gradient(s.x, s.y, s.w, s.h, s.col, testBlack, true)
				default:
					var t Path
					t.Ellipse(s.x+s.w/2, s.y+s.h/2, s.w/2, s.h/2)
					p.Stroke(&t, Stroke{Width: 3, Dash: []float64{5, 3}}, s.col)
				}
			}
		}
		n := len(shapes) / 2
		out := p
		p.Layer(key, func(l *Painter) {
			p = l
			draw(shapes[:n])
		})
		p = out
		p.Translate(dx, 0)
		draw(shapes[n:])
	})
	defer tt.Close()
	tt.Render()
	for n := range 150 {
		i, j := rnd.Intn(len(shapes)), rnd.Intn(len(shapes))
		switch n % 4 {
		case 0:
			shapes[i], shapes[j] = shapes[j], shapes[i] // only the order
		case 1:
			shapes[i] = random()
		case 2:
			shapes[i].x += 7
		case 3:
			dx = rnd.Float64() * 20
		}
		key++
		tt.Ctx.pass()
		got := append([]uint8(nil), tt.Render().Pix...)
		tt.Ctx.themeChange = true // all of it
		tt.Ctx.pass()
		img := tt.Render()
		for k := range got {
			if d := int(got[k]) - int(img.Pix[k]); d > 2 || d < -2 {
				p := k / 4
				t.Fatalf("step %d: at %d,%d %d, drawn whole %d", n, p%img.Rect.Dx(), p/img.Rect.Dx(), got[k], img.Pix[k])
			}
		}
	}
}

func TestCanvasLayer(t *testing.T) {
	runs, key := 0, 1
	tt := NewTester(Options{Width: 200, Height: 200}, func(u *Ctx) {
		p, in := u.Canvas("c")
		p.Layer(key, func(p *Painter) {
			runs++
			p.Rect(10, 10, 50, 50, 0, testBlack)
		})
		p.Circle(in.X, in.Y, 3, color.NRGBA{255, 0, 0, 255})
	})
	defer tt.Close()
	tt.Render()
	was := runs
	tt.Move(100, 100)
	tt.Move(120, 120)
	img := tt.Render()
	if runs != was {
		t.Fatalf("the layer ran %d times more", runs-was)
	}
	r, _ := tt.Find("c")
	if img.RGBAAt(r.Min.X+20, r.Min.Y+20).R != 0 {
		t.Fatal("the layer is not drawn")
	}
	key = 2
	tt.Move(130, 130)
	if runs == was {
		t.Fatal("a new key did not run the layer")
	}
}

func benchPass(b *testing.B, f func(p *Painter)) {
	k := 0
	tt := NewTester(Options{Width: 1200, Height: 800}, func(u *Ctx) {
		p, _ := u.Canvas("c")
		f(p)
		p.Circle(float64(k%1000), 300, 5, testBlack)
	})
	defer tt.Close()
	tt.w.Paint()
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		k += 7
		tt.Ctx.pass()
		tt.w.Paint()
	}
}

func cadLines(p *Painter) {
	for i := range 20000 {
		x, y := float64(i%200)*6, float64(i/200)*8
		p.Line(x, y, x+5, y+7, 1, testBlack)
	}
}

func BenchmarkCanvasLines(b *testing.B) { benchPass(b, cadLines) }

func BenchmarkCanvasLayer(b *testing.B) {
	benchPass(b, func(p *Painter) { p.Layer(1, cadLines) })
}

func BenchmarkFillPath(b *testing.B) {
	cv := whiteCanvas(1000, 1000)
	var p Path
	p.Circle(500, 500, 450)
	for b.Loop() {
		cv.fillPath(&p, 1, testBlack, false)
	}
}

func BenchmarkLine(b *testing.B) {
	cv := whiteCanvas(1000, 1000)
	for b.Loop() {
		cv.line(10, 10, 900, 700, 1.5, testBlack)
	}
}

func BenchmarkImageScaled(b *testing.B) {
	cv := whiteCanvas(1000, 1000)
	pic := image.NewRGBA(image.Rect(0, 0, 400, 400))
	for k := range pic.Pix {
		pic.Pix[k] = 255
	}
	for b.Loop() {
		cv.image(pic, nil, rectF{0, 0, 900, 900}, true)
	}
}

func TestDrawOn(t *testing.T) {
	img := image.NewRGBA(image.Rect(10, 20, 110, 120))
	r := DrawOn(img, func(p *Painter) { p.Rect(30, 40, 10, 10, 0, testBlack) })
	if img.RGBAAt(35, 45).A != 255 || img.RGBAAt(29, 45).A != 0 {
		t.Error("drawn elsewhere")
	}
	if !image.Rect(30, 40, 40, 50).In(r) || r.Dx() > 14 {
		t.Errorf("touched %v", r)
	}
}

// mergeRects must cover all it was given, with rectangles that do not
// overlap
func TestMergeRects(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for n := range 400 {
		var rs []image.Rectangle
		for range 1 + n%90 {
			x, y := rnd.Intn(100), rnd.Intn(100)
			rs = append(rs, image.Rect(x, y, x+rnd.Intn(30), y+rnd.Intn(30)))
		}
		in := slices.Clone(rs)
		out := mergeRects(rs)
		for i, a := range out {
			for _, b := range out[:i] {
				if len(in) > 1 && a.Overlaps(b) {
					t.Fatalf("%v and %v overlap", a, b)
				}
			}
		}
		for _, r := range in {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					if !slices.ContainsFunc(out, func(o image.Rectangle) bool { return image.Pt(x, y).In(o) }) {
						t.Fatalf("%d,%d is not covered: %v to %v", x, y, in, out)
					}
				}
			}
		}
	}
	// a thin cross stays thin
	area := 0
	for _, r := range mergeRects([]image.Rectangle{image.Rect(50, 0, 52, 1000), image.Rect(0, 70, 1000, 72)}) {
		area += rectArea(r)
	}
	if area != 2*1000*2-4 {
		t.Fatalf("a cross of %d pixels", area)
	}
}

// TestImageFollows shows pictures made anew that differ in a part.
func TestImageFollows(t *testing.T) {
	pic := image.NewRGBA(image.Rect(0, 0, 120, 100))
	fill := func(m *image.RGBA, r image.Rectangle, c color.RGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				m.SetRGBA(x, y, c)
			}
		}
	}
	fill(pic, pic.Rect, color.RGBA{0, 0, 255, 255})
	tt := NewTester(Options{Width: 200, Height: 160}, func(c *Ctx) {
		p, _ := c.Canvas("c")
		p.Image(pic, 10, 10, 120, 100)
	})
	defer tt.Close()
	next := func(r image.Rectangle, col color.RGBA) *image.RGBA {
		m := image.NewRGBA(pic.Rect)
		copy(m.Pix, pic.Pix)
		fill(m, r, col)
		ImageFollows(m, pic, r)
		return m
	}
	show := func(m *image.RGBA) int {
		pic = m
		tt.Ctx.pass()
		tt.Render()
		n := 0
		for _, d := range tt.Ctx.Stats().Damage {
			n += d.Dx() * d.Dy()
		}
		noDamageMiss(t, tt)
		return n
	}
	tt.Render()
	show(next(image.Rect(5, 5, 6, 6), color.RGBA{0, 255, 0, 255}))
	if n := show(next(image.Rect(50, 50, 60, 60), color.RGBA{255, 0, 0, 255})); n == 0 || n > 1000 {
		t.Errorf("%d pixels were drawn for 10×10", n)
	}
	// one that is not shown between: both parts
	pic = next(image.Rect(0, 0, 4, 4), color.RGBA{255, 255, 0, 255})
	if n := show(next(image.Rect(70, 50, 80, 60), color.RGBA{255, 0, 255, 255})); n == 0 || n > 120*100*4 {
		t.Errorf("%d pixels were drawn", n)
	}
	// two that follow the same are not taken for one another
	a, b := next(image.Rect(0, 90, 10, 100), color.RGBA{1, 2, 3, 255}), next(image.Rect(100, 0, 110, 10), color.RGBA{4, 5, 6, 255})
	show(a)
	show(b)
}
