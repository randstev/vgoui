package charts

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"

	"github.com/randstev/vgoui/ui"
)

// What a chart can be set to: stacking, markers, palettes, formats; and the
// kinds of a plot with axes beyond bars and lines

func init() {
	register("Basic", "Stacking", func() func(u *ui.Ctx) {
		xs := days(90)
		series := make([][]float64, 5)
		for k := range series {
			w := walk(int64(20+k), 90, 3)
			for i := range w {
				w[i] = math.Abs(w[i]-80) + 5 + float64(k*4)
			}
			series[k] = w
		}
		names := []string{"Mobile", "Desktop", "Tablet", "TV", "Other"}
		values := ui.Chart{Title: "Values", X: ui.Axis{Time: true}}
		percent := ui.Chart{Title: "Shares of 100%", X: ui.Axis{Time: true}, Stacking: ui.StackPercent}
		stream := ui.Chart{Title: "Stream graph", Subtitle: "stacked about the middle", X: ui.Axis{Time: true}, Stacking: ui.StackCenter, Y: ui.Axis{Hidden: true, NoGrid: true}}
		bars := ui.Chart{Title: "Bars of 100%", X: ui.Axis{Categories: quarters}, Stacking: ui.StackPercent, Horizontal: true}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("values", &values, func(p *ui.Plot) {
					for k, s := range series {
						p.Area(names[k], xs, s).Stack("a")
					}
				})
			}, func() {
				u.Chart("percent", &percent, func(p *ui.Plot) {
					for k, s := range series {
						p.Area(names[k], xs, s).Stack("a")
					}
				})
			}, func() {
				u.Chart("stream", &stream, func(p *ui.Plot) {
					for k, s := range series {
						p.Area(names[k], xs, s).Stack("a").Smooth().FillOpacity(0.85)
					}
				})
			}, func() {
				u.Chart("bars", &bars, func(p *ui.Plot) {
					p.Bars("Yes", []float64{55, 61, 48, 70}).Stack("a")
					p.Bars("No", []float64{30, 25, 40, 20}).Stack("a")
					p.Bars("Don't know", []float64{15, 14, 12, 10}).Stack("a")
				})
			})
		}
	})
	register("Basic", "Markers, palettes, formats", func() func(u *ui.Ctx) {
		shapes := []ui.MarkerShape{ui.MarkerCircle, ui.MarkerSquare, ui.MarkerDiamond, ui.MarkerTriangle, ui.MarkerTriangleDown, ui.MarkerCross}
		names := []string{"Circle", "Square", "Diamond", "Triangle", "Down", "Cross"}
		marks := ui.Chart{Title: "Markers", Legend: ui.LegendRight}
		pal := ui.Chart{Title: "A palette of its own", X: ui.Axis{Categories: []string{"Mon", "Tue", "Wed", "Thu", "Fri"}},
			Palette: []color.NRGBA{{0x26, 0x46, 0x53, 255}, {0x2A, 0x9D, 0x8F, 255}, {0xE9, 0xC4, 0x6A, 255}, {0xF4, 0xA2, 0x61, 255}, {0xE7, 0x6F, 0x51, 255}}}
		money := ui.Chart{Title: "Formats", Subtitle: "of the axis and of the values", X: ui.Axis{Categories: quarters},
			Y: ui.Axis{Format: func(v float64) string {
				if v == 0 {
					return "$0"
				}
				return fmt.Sprintf("$%.0fK", v/1000)
			}}}
		dots := ui.Chart{Title: "Dots by group", Legend: ui.LegendBottom}
		r := rand.New(rand.NewSource(11))
		gx, gy := make([][]float64, 3), make([][]float64, 3)
		for k := range gx {
			for i := 0; i < 40; i++ {
				gx[k] = append(gx[k], r.NormFloat64()*8+float64(30+k*20))
				gy[k] = append(gy[k], r.NormFloat64()*6+float64(20+k*15))
			}
		}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("marks", &marks, func(p *ui.Plot) {
					for k, sh := range shapes {
						ys := make([]float64, 8)
						for i := range ys {
							ys[i] = float64(k*3) + math.Sin(float64(i)/2+float64(k))*1.2
						}
						p.Line(names[k], nil, ys).Marker(sh, 0)
					}
				})
			}, func() {
				u.Chart("pal", &pal, func(p *ui.Plot) {
					for k := 0; k < 5; k++ {
						vals := make([]float64, 5)
						for i := range vals {
							vals[i] = float64(3 + (k*7+i*3)%9)
						}
						p.Bars(fmt.Sprintf("Team %c", 'A'+k), vals).Stack("a")
					}
				})
			}, func() {
				u.Chart("money", &money, func(p *ui.Plot) {
					usd := func(v float64) string { return fmt.Sprintf("$%.1fK", v/1000) }
					p.Bars("Revenue", []float64{125000, 148500, 131200, 172800}).Format(usd).Values()
					p.Line("Target", nil, []float64{130000, 140000, 150000, 160000}).Format(usd).Dashed().Marker(ui.MarkerDiamond, 5)
				})
			}, func() {
				u.Chart("dots", &dots, func(p *ui.Plot) {
					for k := range gx {
						p.Scatter([]string{"Small", "Medium", "Large"}[k], gx[k], gy[k]).Marker(shapes[k], 4.5)
					}
				})
			})
		}
	})
	register("Statistics", "Lollipop, dumbbell, violin", func() func(u *ui.Ctx) {
		langs := []string{"Go", "Rust", "Python", "Java", "C#", "Kotlin", "Swift", "Ruby", "PHP", "Dart"}
		lolli := ui.Chart{Title: "Lollipop", X: ui.Axis{Categories: langs}}
		dumb := ui.Chart{Title: "Dumbbell", Subtitle: "life expectancy, 1990 and 2020", Horizontal: true,
			X: ui.Axis{Categories: []string{"Japan", "Spain", "France", "Germany", "USA", "China", "Brazil", "India"}}}
		vio := ui.Chart{Title: "Violins", X: ui.Axis{Categories: []string{"A", "B", "C", "D"}}}
		pair := ui.Chart{Title: "Two groups", X: ui.Axis{Categories: []string{"Small", "Medium", "Large"}}}
		r := rand.New(rand.NewSource(4))
		var groups [][]float64
		for k := 0; k < 4; k++ {
			var v []float64
			for i := 0; i < 200; i++ {
				x := r.NormFloat64()*float64(4+k) + 50
				if k == 2 && i%2 == 0 { // two peaks
					x += 22
				}
				if k == 3 {
					x = 35 + r.ExpFloat64()*8
				}
				v = append(v, x)
			}
			groups = append(groups, v)
		}
		var g1, g2 [][]float64
		for k := 0; k < 3; k++ {
			var a, b []float64
			for i := 0; i < 120; i++ {
				a = append(a, r.NormFloat64()*5+float64(20+k*8))
				b = append(b, r.NormFloat64()*7+float64(24+k*9))
			}
			g1, g2 = append(g1, a), append(g2, b)
		}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("lolli", &lolli, func(p *ui.Plot) {
					p.Lollipop("Stars, K", []float64{118, 92, 61, 48, 33, 28, 24, 21, 17, 9}).Values()
				})
			}, func() {
				u.Chart("dumb", &dumb, func(p *ui.Plot) {
					p.Dumbbell("Years", []float64{78.8, 77, 76.6, 75.3, 75.2, 69.1, 66.3, 58.6},
						[]float64{84.6, 82.4, 82.3, 81.1, 77.3, 77.1, 74, 70.2}).Values()
				})
			}, func() {
				u.Chart("vio", &vio, func(p *ui.Plot) { p.Violin("Times", groups) })
			}, func() {
				u.Chart("pair", &pair, func(p *ui.Plot) {
					p.Violin("Before", g1)
					p.Violin("After", g2)
				})
			})
		}
	})
}
