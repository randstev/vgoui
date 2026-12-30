package photos

import (
	"context"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
)

// The pictures are made from the photo's seed, at any size: a landscape,
// a lake, a city at night, a forest, a beach. Making one stands for
// reading and decoding a file; it takes as long, so it is done off the UI
// thread.

type ridge struct {
	base, amp float64
	freq      [3]float64
	phase     [3]float64
	col       color.NRGBA
	spiky     bool // trees
}

type scene struct {
	sky        [2]color.NRGBA // the top, the horizon
	sun        bool
	sunX, sunY float64
	sunCol     color.NRGBA
	horizon    float64 // 0..1 from the top
	ridges     []ridge // from the back
	water      bool
	city       bool
	night      bool
}

func sceneOf(p *photo) scene {
	r := rand.New(rand.NewPCG(p.seed, 3))
	s := scene{horizon: 0.55 + 0.15*r.Float64(), sunX: 0.2 + 0.6*r.Float64(), sunY: 0.15 + 0.3*r.Float64()}
	hour := p.taken.Hour()
	skies := [][2]color.NRGBA{
		{{0x2E, 0x5C, 0xB8, 255}, {0xA9, 0xD3, 0xF0, 255}}, // day
		{{0x3B, 0x2C, 0x6B, 255}, {0xF6, 0x9E, 0x5B, 255}}, // dusk
		{{0x4A, 0x7C, 0xC9, 255}, {0xF2, 0xE6, 0xC9, 255}}, // haze
		{{0x0B, 0x10, 0x2B, 255}, {0x2A, 0x3A, 0x6E, 255}}, // night
		{{0x67, 0x7E, 0x9A, 255}, {0xC9, 0xD2, 0xDC, 255}}, // grey
	}
	k := (r.IntN(len(skies)) + hour) % len(skies)
	switch p.scene {
	case 2:
		k = 3
		if r.IntN(3) == 0 {
			k = 1
		}
	case 4:
		k = 0
	}
	s.sky = skies[k]
	s.night = k == 3
	s.sun = k == 1 || k == 0 && r.IntN(2) == 0
	s.sunCol = color.NRGBA{0xFF, 0xE9, 0xB0, 255}
	if k == 1 {
		s.sunCol = color.NRGBA{0xFF, 0xB0, 0x6A, 255}
	}
	if s.night {
		s.sunCol = color.NRGBA{0xE8, 0xEC, 0xF6, 255} // the moon
		s.sun = true
	}
	ridgeCols := [][]color.NRGBA{
		{{0x6E, 0x7E, 0x9E, 255}, {0x45, 0x55, 0x70, 255}, {0x26, 0x33, 0x40, 255}},
		{{0x7A, 0x8F, 0x9F, 255}, {0x3F, 0x5A, 0x4A, 255}, {0x22, 0x36, 0x28, 255}},
		{{0x22, 0x22, 0x30, 255}},
		{{0x4C, 0x6B, 0x4A, 255}, {0x2C, 0x4A, 0x2E, 255}, {0x16, 0x2C, 0x1A, 255}},
		{{0xD9, 0xC6, 0x9C, 255}},
	}[p.scene]
	for j, col := range ridgeCols {
		rd := ridge{base: s.horizon - 0.25 + 0.1*float64(j) + 0.05*r.Float64(), amp: 0.04 + 0.06*r.Float64(), col: col}
		for q := range 3 {
			rd.freq[q] = (2 + 5*r.Float64()) * float64(q+1)
			rd.phase[q] = 6.3 * r.Float64()
		}
		rd.spiky = p.scene == 3 && j > 0
		if p.scene == 4 { // a beach: low dunes before the sea
			rd.base, rd.amp = s.horizon+0.18, 0.02
		}
		s.ridges = append(s.ridges, rd)
	}
	s.water = p.scene == 1 || p.scene == 4
	if s.water && p.scene == 1 {
		s.ridges = s.ridges[:2]
		for j := range s.ridges {
			s.ridges[j].base = s.horizon - 0.12 + 0.05*float64(j)
		}
	}
	s.city = p.scene == 2
	return s
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	t = math.Max(0, math.Min(1, t))
	return color.NRGBA{
		uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t), 255}
}

// render draws the photo in w x h pixels; nil if ctx was cancelled
func render(ctx context.Context, p *photo, w, h int) *image.RGBA {
	s := sceneOf(p)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fw, fh := float64(w), float64(h)
	// the tops of the ridges, by column
	tops := make([][]float64, len(s.ridges))
	for j, rd := range s.ridges {
		tops[j] = make([]float64, w)
		for x := range w {
			u := float64(x) / fw
			v := rd.base
			for q := range 3 {
				v -= rd.amp / float64(q+1) * math.Sin(u*rd.freq[q]+rd.phase[q])
			}
			if rd.spiky { // the tips of the trees
				t := math.Mod(u*fw/fh*40+rd.phase[0], 1)
				v -= 0.05 * (1 - math.Abs(2*t-1))
			}
			tops[j][x] = v
		}
	}
	// the city: blocks of houses with lit windows
	var city []float64
	if s.city {
		r := rand.New(rand.NewPCG(p.seed, 5))
		city = make([]float64, w)
		for x := 0; x < w; {
			bw := int(fw * (0.03 + 0.06*r.Float64()))
			top := s.horizon - 0.05 - 0.35*r.Float64()
			for k := x; k < min(w, x+bw); k++ {
				city[k] = top
			}
			x += max(bw, 1)
		}
	}
	sky := func(v float64) color.NRGBA { return mix(s.sky[0], s.sky[1], v/s.horizon) }
	sunR := 0.05
	asp := fw / fh
	for y := range h {
		if y%64 == 0 && ctx.Err() != nil {
			return nil
		}
		v := float64(y) / fh
		row := img.Pix[y*img.Stride:]
		for x := range w {
			u := float64(x) / fw
			col := sky(math.Min(v, s.horizon))
			if s.sun {
				dx, dy := (u-s.sunX)*asp, v-s.sunY
				d := math.Sqrt(dx*dx + dy*dy)
				if d < sunR {
					col = s.sunCol
				} else {
					col = mix(col, s.sunCol, 0.6*math.Exp(-(d-sunR)*8))
				}
			}
			if s.night && (x*7919+y*104729)%997 == 0 && v < s.horizon {
				col = color.NRGBA{0xF0, 0xF0, 0xFF, 255} // a star
			}
			if s.water && v > s.horizon {
				m := 2*s.horizon - v // the sky reflected
				ripple := 0.5 + 0.5*math.Sin(v*fh*0.9+math.Sin(u*30)*2)
				col = mix(sky(math.Max(m, 0)), color.NRGBA{0x10, 0x30, 0x50, 255}, 0.25+0.15*ripple+(v-s.horizon))
			}
			for j := range tops {
				if v >= tops[j][x] && (!s.water || v <= s.horizon || p.scene == 4) {
					depth := float64(len(tops)-j) / float64(len(tops)+1)
					col = mix(s.ridges[j].col, s.sky[1], depth*0.35*(1-(v-tops[j][x])*2))
				}
			}
			if city != nil && v >= city[x] && v <= s.horizon+0.5 {
				col = color.NRGBA{0x14, 0x16, 0x22, 255}
				if (x/5)%2 == 0 && (y/7)%2 == 0 && (x*31+y*17)%5 < 2 {
					col = color.NRGBA{0xF5, 0xC8, 0x6A, 255}
				}
			}
			// grain
			hsh := uint32(x)*0x9E3779B1 ^ uint32(y)*0x85EBCA77 ^ uint32(p.seed)
			hsh ^= hsh >> 15
			hsh *= 0x2C1B3C6D
			hsh ^= hsh >> 12
			n := int(hsh%9) - 4
			o := row[4*x : 4*x+4 : 4*x+4]
			o[0] = clamp8(int(col.R) + n)
			o[1] = clamp8(int(col.G) + n)
			o[2] = clamp8(int(col.B) + n)
			o[3] = 255
		}
	}
	return img
}

func clamp8(v int) uint8 { return uint8(max(0, min(255, v))) }

// develop applies the edits to src: the colours, the turns, the crop
// (unless noCrop: while the crop is being set); nil if ctx was cancelled
func develop(ctx context.Context, src *image.RGBA, e edits, noCrop bool) *image.RGBA {
	if e.zero() {
		return src
	}
	// the colours by tables
	var lut [3][256]uint8
	gain := math.Pow(2, e.exposure)
	warm := [3]float64{1 + 0.18*e.temperature, 1 + 0.03*e.temperature, 1 - 0.18*e.temperature}
	for ch := range 3 {
		for v := range 256 {
			f := float64(v) / 255 * gain * warm[ch]
			f = 0.5 + (f-0.5)*(1+e.contrast)
			lut[ch][v] = uint8(math.Max(0, math.Min(1, f))*255 + 0.5)
		}
	}
	b := src.Rect
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	sat := 1 + e.saturation
	for y := range b.Dy() {
		if y%64 == 0 && ctx.Err() != nil {
			return nil
		}
		s := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):]
		d := out.Pix[y*out.Stride:]
		for x := range b.Dx() {
			r, g, bl := float64(lut[0][s[4*x]]), float64(lut[1][s[4*x+1]]), float64(lut[2][s[4*x+2]])
			if sat != 1 {
				l := 0.299*r + 0.587*g + 0.114*bl
				r, g, bl = l+(r-l)*sat, l+(g-l)*sat, l+(bl-l)*sat
			}
			d[4*x] = clamp8(int(r + 0.5))
			d[4*x+1] = clamp8(int(g + 0.5))
			d[4*x+2] = clamp8(int(bl + 0.5))
			d[4*x+3] = 255
		}
	}
	for range (e.quarter%4 + 4) % 4 {
		out = turn(out)
	}
	if e.rotate != 0 {
		out = rotate(out, e.rotate)
	}
	if e.cropped && !noCrop {
		c := e.crop
		w, h := float64(out.Rect.Dx()), float64(out.Rect.Dy())
		r := image.Rect(int(c[0]*w), int(c[1]*h), int(c[2]*w), int(c[3]*h)).Intersect(out.Rect)
		if !r.Empty() {
			out = out.SubImage(r).(*image.RGBA)
		}
	}
	return out
}

// turn turns the picture a quarter clockwise
func turn(m *image.RGBA) *image.RGBA {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			s := m.PixOffset(m.Rect.Min.X+x, m.Rect.Min.Y+y)
			d := out.PixOffset(h-1-y, x)
			copy(out.Pix[d:d+4], m.Pix[s:s+4])
		}
	}
	return out
}

// rotate turns the picture by deg degrees about its middle, enlarged to
// leave no empty corners
func rotate(m *image.RGBA, deg float64) *image.RGBA {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	a := deg * math.Pi / 180
	sin, cos := math.Abs(math.Sin(a)), math.Abs(math.Cos(a))
	fw, fh := float64(w), float64(h)
	k := math.Max((fw*cos+fh*sin)/fw, (fw*sin+fh*cos)/fh) // to cover the frame
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	sa, ca := math.Sincos(-a)
	cx, cy := fw/2, fh/2
	for y := range h {
		for x := range w {
			dx, dy := (float64(x)+0.5-cx)/k, (float64(y)+0.5-cy)/k
			sx, sy := dx*ca-dy*sa+cx-0.5, dx*sa+dy*ca+cy-0.5
			x0, y0 := int(math.Floor(sx)), int(math.Floor(sy))
			tx, ty := sx-float64(x0), sy-float64(y0)
			d := out.PixOffset(x, y)
			for ch := range 4 {
				get := func(px, py int) float64 {
					px, py = max(0, min(w-1, px)), max(0, min(h-1, py))
					return float64(m.Pix[m.PixOffset(m.Rect.Min.X+px, m.Rect.Min.Y+py)+ch])
				}
				v := (get(x0, y0)*(1-tx)+get(x0+1, y0)*tx)*(1-ty) + (get(x0, y0+1)*(1-tx)+get(x0+1, y0+1)*tx)*ty
				out.Pix[d+ch] = uint8(v + 0.5)
			}
		}
	}
	return out
}

// histogram counts the pixels by red, green, blue and brightness
func histogram(m *image.RGBA) [4][]float64 {
	var hs [4][]float64
	for k := range hs {
		hs[k] = make([]float64, 64)
	}
	b := m.Rect
	n := 0.0
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		s := m.Pix[m.PixOffset(b.Min.X, y):]
		for x := 0; x < b.Dx(); x += 2 {
			r, g, bl := s[4*x], s[4*x+1], s[4*x+2]
			hs[0][r/4]++
			hs[1][g/4]++
			hs[2][bl/4]++
			hs[3][int(0.299*float64(r)+0.587*float64(g)+0.114*float64(bl))/4]++
			n++
		}
	}
	for k := range hs {
		for j := range hs[k] {
			hs[k][j] = hs[k][j] / n * 100
		}
	}
	return hs
}
