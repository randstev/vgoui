package charts

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"time"

	"github.com/randstev/vgoui/ui"
)

// The charts of markets: candles, volume, indicators in panes, trading
// time without the nights and the weekends, the depth of a book

// bars are the prices of periods, made up the same every time for a seed
type bars struct {
	t, o, h, l, c, v []float64
}

// tradingDays are n days of a market from Jan 2 2023, Monday to Friday
func tradingDays(n int) []float64 {
	var ts []time.Time
	for d := time.Date(2023, 1, 2, 0, 0, 0, 0, time.Local); len(ts) < n; d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			ts = append(ts, d)
		}
	}
	return ui.Times(ts)
}

// sessions are bars of step minutes from 9:30 to 16:00, on days market days
func sessions(days int, step int) []float64 {
	var ts []time.Time
	d := time.Date(2024, 3, 4, 0, 0, 0, 0, time.Local) // a Monday
	for k := 0; k < days; d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		for m := 9*60 + 30; m < 16*60; m += step {
			ts = append(ts, d.Add(time.Duration(m)*time.Minute))
		}
		k++
	}
	return ui.Times(ts)
}

// prices makes bars at the times: a walk with a trend and calm and wild spells
func prices(seed int64, ts []float64, start, vol float64) bars {
	r := rand.New(rand.NewSource(seed))
	n := len(ts)
	b := bars{t: ts, o: make([]float64, n), h: make([]float64, n), l: make([]float64, n), c: make([]float64, n), v: make([]float64, n)}
	p, base := start, vol
	for i := range n {
		vol = base * p / start // in proportion: the prices stay above 0
		wild := 1 + 0.8*math.Sin(float64(i)/37)
		o := p + r.NormFloat64()*vol*0.3
		c := o + r.NormFloat64()*vol*wild + vol*0.04
		b.o[i], b.c[i] = o, c
		b.h[i] = math.Max(o, c) + math.Abs(r.NormFloat64())*vol*0.6*wild
		b.l[i] = math.Min(o, c) - math.Abs(r.NormFloat64())*vol*0.6*wild
		b.v[i] = math.Round((1.5e6 + r.Float64()*1e6) * (0.6 + wild*0.5) * (1 + math.Abs(c-o)/vol*0.4))
		p = c
	}
	return b
}

func price(v float64) string { return fmt.Sprintf("%.2f", v) }

func init() {
	register("Markets", "Stock chart", func() func(u *ui.Ctx) {
		b := prices(11, tradingDays(260), 120, 1.6)
		sma := ui.SMA(b.c, 20)
		ema := ui.EMA(b.c, 50)
		_, lo, hi := ui.Bollinger(b.c, 20, 2)
		rsi := ui.RSI(b.c, 14)
		macd, sig, hist := ui.MACD(b.c, 12, 26, 9)
		ch := ui.Chart{Title: "ACME Corp", Subtitle: "daily · SMA 20, EMA 50, Bollinger 20 2",
			X: ui.Axis{Time: true, Gapless: true}, Y: ui.Axis{Right: true, Format: price},
			Crosshair: ui.CrosshairSnap, FitY: true}
		ch.X.SetView(b.t[150], b.t[259]+86400)
		return func(u *ui.Ctx) {
			u.Chart("stock", &ch, func(p *ui.Plot) {
				p.Range("Bollinger", b.t, lo, hi).Color(color.NRGBA{0x8E, 0x7C, 0xC3, 255})
				p.Candles("ACME", b.t, b.o, b.h, b.l, b.c).LastValue(true)
				p.Line("SMA 20", b.t, sma).Width(1.5)
				p.Line("EMA 50", b.t, ema).Width(1.5)
				p.Pane(0.14, ui.Axis{Title: "Volume"})
				p.Volume("Volume", b.t, b.v, b.o, b.c)
				p.Pane(0.16, ui.Axis{Title: "RSI 14", Min: 0, Max: 100})
				p.BandY(30, 70, "")
				p.Line("RSI", b.t, rsi).Width(1.5).Color(color.NRGBA{0x7E, 0x57, 0xC2, 255}).LastValue(false)
				p.Pane(0.18, ui.Axis{Title: "MACD 12 26 9"})
				p.Columns("Histogram", b.t, hist)
				p.Line("MACD", b.t, macd).Width(1.5).Color(color.NRGBA{0x29, 0x62, 0xFF, 255})
				p.Line("Signal", b.t, sig).Width(1.5).Color(color.NRGBA{0xFF, 0x6D, 0x00, 255})
			})
		}
	})
	register("Markets", "OHLC and hollow candles", func() func(u *ui.Ctx) {
		b := prices(12, tradingDays(90), 48, 0.9)
		ohlc := ui.Chart{Title: "OHLC bars", X: ui.Axis{Time: true, Gapless: true}, Y: ui.Axis{Right: true}, Legend: ui.LegendNone}
		hollow := ui.Chart{Title: "Hollow candles", Subtitle: "own colours, volume at the foot", X: ui.Axis{Time: true, Gapless: true},
			Y: ui.Axis{Right: true}, Legend: ui.LegendNone, Crosshair: ui.CrosshairFree}
		teal, coral := color.NRGBA{0x12, 0x9C, 0x8E, 255}, color.NRGBA{0xE5, 0x53, 0x4B, 255}
		return func(u *ui.Ctx) {
			quad(u, func() {
				u.Chart("ohlc", &ohlc, func(p *ui.Plot) {
					p.OHLC("Price", b.t, b.o, b.h, b.l, b.c).LastValue(true)
				})
			}, func() {
				u.Chart("hollow", &hollow, func(p *ui.Plot) {
					p.Volume("Volume", b.t, b.v, b.o, b.c).Colors(teal, coral).Overlay(0.22)
					p.Candles("Price", b.t, b.o, b.h, b.l, b.c).Hollow().Colors(teal, coral).LastValue(true)
				})
			})
		}
	})
	register("Markets", "Intraday without gaps", func() func(u *ui.Ctx) {
		ts := sessions(5, 5)
		b := prices(13, ts, 210, 0.35)
		vwap := ui.VWAP(b.t, b.h, b.l, b.c, b.v)
		gapless := ui.Chart{Title: "5 minutes, Gapless", Subtitle: "the nights and the weekend left out", X: ui.Axis{Time: true, Gapless: true},
			Y: ui.Axis{Right: true, Format: price}, Crosshair: ui.CrosshairSnap, FitY: true}
		plain := ui.Chart{Title: "The same on a plain time axis", X: ui.Axis{Time: true}, Y: ui.Axis{Right: true}, Legend: ui.LegendNone}
		return func(u *ui.Ctx) {
			u.Weight(3).Chart("gapless", &gapless, func(p *ui.Plot) {
				p.Candles("Price", b.t, b.o, b.h, b.l, b.c).LastValue(true)
				p.Line("VWAP", b.t, vwap).Width(1.5).Sessions() // broken between the days
				p.Volume("Volume", b.t, b.v, b.o, b.c).Overlay(0.2)
			})
			u.Weight(2).Chart("plain", &plain, func(p *ui.Plot) {
				p.Candles("Price", b.t, b.o, b.h, b.l, b.c)
			})
		}
	})
	register("Markets", "Depth", func() func(u *ui.Ctx) {
		r := rand.New(rand.NewSource(14))
		var bp, bs, ap, as []float64
		for i := range 60 {
			bp = append(bp, 99.95-float64(i)*0.05)
			bs = append(bs, math.Round(20+r.Float64()*60+float64(i)*3+r.ExpFloat64()*40))
			ap = append(ap, 100.05+float64(i)*0.05)
			as = append(as, math.Round(20+r.Float64()*60+float64(i)*2.5+r.ExpFloat64()*40))
		}
		depth := ui.Chart{Title: "Order book", Subtitle: "cumulative size by price", X: ui.Axis{Format: price}}
		return func(u *ui.Ctx) {
			u.Chart("depth", &depth, func(p *ui.Plot) {
				p.Bids("Bids", bp, bs)
				p.Asks("Asks", ap, as)
			})
		}
	})
	register("Markets", "Heikin-Ashi", func() func(u *ui.Ctx) {
		b := prices(15, tradingDays(120), 75, 1.2)
		ho, hh, hl, hc := ui.HeikinAshi(b.o, b.h, b.l, b.c)
		plain := ui.Chart{Title: "Candles", X: ui.Axis{Time: true, Gapless: true}, Y: ui.Axis{Right: true}, Legend: ui.LegendNone}
		ha := ui.Chart{Title: "Heikin-Ashi", Subtitle: "the same days, averaged", X: ui.Axis{Time: true, Gapless: true}, Y: ui.Axis{Right: true}, Legend: ui.LegendNone}
		return func(u *ui.Ctx) {
			u.Weight(1).Chart("plain", &plain, func(p *ui.Plot) { p.Candles("Price", b.t, b.o, b.h, b.l, b.c) })
			u.Weight(1).Chart("ha", &ha, func(p *ui.Plot) { p.Candles("Heikin-Ashi", b.t, ho, hh, hl, hc).LastValue(true) })
		}
	})
	register("Markets", "Long history", func() func(u *ui.Ctx) {
		b := prices(16, tradingDays(5000), 30, 0.6)
		ch := ui.Chart{Title: "20 years, daily", Subtitle: "thousands of candles: wheel to zoom in", X: ui.Axis{Time: true, Gapless: true},
			Y: ui.Axis{Right: true, Log: true}, FitY: true, Crosshair: ui.CrosshairSnap}
		return func(u *ui.Ctx) {
			u.Chart("long", &ch, func(p *ui.Plot) {
				p.Candles("Price", b.t, b.o, b.h, b.l, b.c).LastValue(false)
				p.Line("SMA 200", b.t, ui.SMA(b.c, 200)).Width(1.5)
				p.Pane(0.2, ui.Axis{Title: "Volume"})
				p.Volume("Volume", b.t, b.v, b.o, b.c)
			})
		}
	})
}
