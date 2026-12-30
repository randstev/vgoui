package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
)

// Drawn in bands by several goroutines, a window is what one draws, to the
// byte: shapes, text, a table, charts, pictures; all of it, and a part
func TestPaintBands(t *testing.T) {
	photo := image.NewRGBA(image.Rect(0, 0, 1600, 1200))
	for y := range 1200 {
		for x := range 1600 {
			o := photo.PixOffset(x, y)
			photo.Pix[o], photo.Pix[o+1], photo.Pix[o+2], photo.Pix[o+3] = uint8(x), uint8(y), uint8(x^y), 255
		}
	}
	var chart = Chart{Title: "Sales", X: Axis{Categories: []string{"Q1", "Q2", "Q3", "Q4"}}}
	var line = Chart{Title: "Visits"}
	var table = Table{Columns: []Column{{Title: "Name", Width: 200}, {Title: "Size", Width: 80, Align: AlignEnd}}}
	text := "The quick brown fox jumps over the lazy dog, again and again."
	var box string
	frame := 0
	scenes := map[string]func(u *Ctx){
		"shapes": func(u *Ctx) {
			p, _ := u.Canvas("c")
			w, h := p.Size()
			for i := range 1500 {
				x, y := math.Mod(float64(i*37+frame*3), w), math.Mod(float64(i*53+frame*2), h)
				p.Rect(x, y, 40, 24, 6, color.NRGBA{uint8(i * 7), uint8(i * 13), 200, 200})
			}
			for i := range 200 {
				p.Circle(math.Mod(float64(i*91), w), math.Mod(float64(i*17), h), 14, color.NRGBA{200, uint8(i), 40, 160})
			}
			var pa Path
			pa.MoveTo(10, 10)
			for i := range 200 {
				pa.LineTo(float64(i*6), 300+100*math.Sin(float64(i+frame)/9))
			}
			p.Stroke(&pa, Stroke{Width: 3}, color.NRGBA{0, 0, 0, 180})
			p.TextIn(0, 0, w, h, "Over the shapes", p.Theme().Text, AlignCenter)
		},
		"widgets": func(u *Ctx) {
			for i := range 12 {
				u.ID(i, func() {
					u.Row(func() {
						u.Label(text)
						u.TextBox("box", &box)
						u.Button(fmt.Sprintf("Button %d", i+frame))
						u.Progress(float64(i) / 12)
					})
				})
			}
			u.Table("t", &table, 200, func(row, col int) {
				if col == 0 {
					u.Label(fmt.Sprintf("Row %d", row))
				} else {
					u.Labelf("%d", row*37+frame)
				}
			})
		},
		"charts": func(u *Ctx) {
			u.Weight(1).Row(func() {
				u.Chart("bars", &chart, func(p *Plot) {
					p.Bars("2024", []float64{12, 19, 7, float64(15 + frame)}).Values()
					p.Bars("2025", []float64{15, 21, 9, 18})
				})
				u.Chart("line", &line, func(p *Plot) {
					xs, ys := make([]float64, 300), make([]float64, 300)
					for i := range xs {
						xs[i], ys[i] = float64(i), math.Sin(float64(i+frame)/20)*float64(i)
					}
					p.Line("a", xs, ys).Fill()
				})
			})
		},
		"pictures": func(u *Ctx) {
			p, _ := u.Canvas("c")
			p.Image(photo, 10, 10, 700+float64(frame), 525)
			p.Image(photo, 600, 300, 400, 300)
			u.Label(text)
		},
	}
	defer func(n int) { paintThreads, parForce = n, false }(paintThreads)
	parForce = true // text and pictures too, a part too
	for name, view := range scenes {
		t.Run(name, func(t *testing.T) {
			draw := func(threads int, whole bool) []uint8 {
				paintThreads = threads
				frame = 0
				tt := NewTester(Options{Width: 1280, Height: 800}, view)
				defer tt.Close()
				tt.Render()
				if bands := tt.Ctx.par.runs > 0; bands != (threads > 1) {
					t.Fatalf("%d goroutines: drawn in bands %v", threads, bands)
				}
				frame = 1 // a change: a part drawn again, or all
				tt.Ctx.Wake()
				tt.Settle()
				if whole {
					return tt.Redraw().Pix
				}
				return tt.Render().Pix
			}
			for _, whole := range []bool{true, false} {
				one, many := draw(1, whole), draw(8, whole)
				if string(one) != string(many) {
					for i := range one {
						if one[i] != many[i] {
							t.Fatalf("whole %v: byte %d (pixel %d,%d): %d by one goroutine, %d by several",
								whole, i, i/4%1280, i/4/1280, one[i], many[i])
						}
					}
				}
			}
		})
	}
}
