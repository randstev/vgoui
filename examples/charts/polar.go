package charts

import (
	"fmt"
	"math"
	"math/rand"

	"github.com/randstev/vgoui/ui"
)

// Charts round a circle: wind roses, bars and lines by angle

var directions = []string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}

// windFreq is how often the wind blew from each of the 16 directions at a
// band of speeds, in % of the hours: mostly from the south-west
func windFreq(band int) []float64 {
	out := make([]float64, 16)
	for i := range out {
		a := float64(i) * 2 * math.Pi / 16
		main := math.Exp(-math.Pow(math.Remainder(a-225*math.Pi/180, 2*math.Pi), 2) / 0.5)
		second := 0.45 * math.Exp(-math.Pow(math.Remainder(a-20*math.Pi/180, 2*math.Pi), 2)/0.3)
		out[i] = math.Round((0.6+3.2*main+2*second)*[]float64{1, 0.8, 0.5, 0.25}[band]*10) / 10
	}
	return out
}

var months = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

func init() {
	register("Polar", "Wind roses", func() func(u *ui.Ctx) {
		speeds := []string{"0–2 m/s", "2–5 m/s", "5–8 m/s", "> 8 m/s"}
		rose := ui.Chart{Title: "Wind rose", Subtitle: "hours by direction and speed, %", X: ui.Axis{Categories: directions},
			Y: ui.Axis{Format: func(v float64) string { return fmt.Sprintf("%g%%", v) }}, Legend: ui.LegendRight}
		night := ui.Chart{Title: "Nightingale rose", Subtitle: "deaths by month, area as the number", X: ui.Axis{Categories: months}}
		bars := ui.Chart{Title: "Polar bars", Subtitle: "a hole in the middle", X: ui.Axis{Categories: directions}, Legend: ui.LegendRight}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("rose", &rose, func(p *ui.Plot) {
					p.Polar(ui.PolarOptions{Compass: true})
					for b, name := range speeds {
						p.Rose(name, windFreq(b)).Stack("wind")
					}
				})
			}, func() {
				u.Chart("night", &night, func(p *ui.Plot) {
					p.Rose("Wounds", []float64{1200, 1500, 2700, 4100, 3600, 2900, 2400, 1900, 1600, 1100, 900, 1000}).Stack("a")
					p.Rose("Other", []float64{300, 350, 420, 380, 300, 280, 250, 230, 210, 200, 190, 220}).Stack("a")
				})
			}, func() {
				u.Chart("bars", &bars, func(p *ui.Plot) {
					p.Polar(ui.PolarOptions{Hole: 0.3})
					p.PolarBars("Calm", windFreq(0))
					p.PolarBars("Strong", windFreq(2))
				})
			})
		}
	})
	register("Polar", "Polar lines", func() func(u *ui.Ctx) {
		r := rand.New(rand.NewSource(7))
		var angles, summer, winter []float64
		for a := 0.0; a < 360; a += 15 {
			angles = append(angles, a)
			summer = append(summer, 4+3*math.Cos((a-200)*math.Pi/180)+r.Float64())
			winter = append(winter, 5+4*math.Cos((a-250)*math.Pi/180)+r.Float64())
		}
		var gustA, gustV []float64
		for range 80 {
			a := math.Mod(225+r.NormFloat64()*50+360, 360)
			gustA = append(gustA, a)
			gustV = append(gustV, 6+r.ExpFloat64()*6)
		}
		hours := make([]string, 24)
		for i := range hours {
			hours[i] = fmt.Sprintf("%02d", i)
		}
		var weekday, weekend []float64
		for h := range 24 {
			x := float64(h)
			weekday = append(weekday, 20+60*math.Exp(-math.Pow(x-9, 2)/4)+70*math.Exp(-math.Pow(x-18, 2)/5))
			weekend = append(weekend, 15+50*math.Exp(-math.Pow(x-14, 2)/12))
		}
		wind := ui.Chart{Title: "Mean wind speed by direction", X: ui.Axis{}, Y: ui.Axis{Title: "m/s"}}
		gusts := ui.Chart{Title: "Gusts", Subtitle: "direction and speed", Legend: ui.LegendNone}
		clock := ui.Chart{Title: "Traffic by hour", X: ui.Axis{Categories: hours}}
		half := ui.Chart{Title: "Half a circle", Subtitle: "a gauge of the months", X: ui.Axis{Categories: months}}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("wind", &wind, func(p *ui.Plot) {
					p.Polar(ui.PolarOptions{Compass: true})
					p.PolarLine("Summer", angles, summer).Fill()
					p.PolarLine("Winter", angles, winter).Fill().Markers()
				})
			}, func() {
				u.Chart("gusts", &gusts, func(p *ui.Plot) {
					p.Polar(ui.PolarOptions{Compass: true})
					p.PolarDots("Gusts", gustA, gustV)
				})
			}, func() {
				u.Chart("clock", &clock, func(p *ui.Plot) {
					p.Polar(ui.PolarOptions{Hole: 0.25})
					p.PolarBars("Weekdays", weekday).Stack("t")
					p.PolarBars("Weekends", weekend).Stack("t")
				})
			}, func() {
				u.Chart("half", &half, func(p *ui.Plot) {
					p.Polar(ui.PolarOptions{Start: 270, Sweep: 180, Hole: 0.35})
					p.PolarBars("Rain, mm", []float64{78, 60, 55, 48, 52, 61, 70, 82, 66, 90, 95, 88}).Values()
				})
			})
		}
	})
}
