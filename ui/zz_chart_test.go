package ui

import (
	"fmt"
	"github.com/randstev/vgoui/internal/platform"
	"image"
	"image/color"
	"math"
	"math/rand"
	"os"
	"regexp"
	"runtime/debug"
	"runtime/pprof"
	"strings"
	"testing"
	"time"
)

// badChartText: NaN, digits grouped into "+,Inf", a number too long to read, -0, 0K
var badChartText = regexp.MustCompile(`NaN|,Inf|^.{25,}$|^-0(\.0+)?[KMBT]?$|^0(\.0+)?[KMBT]$`)

var (
	nan  = math.NaN()
	pinf = math.Inf(1)
	ninf = math.Inf(-1)
)

// edgeChart renders a chart of f, moves the pointer over it, wheels,
// drags and double-clicks, within a time limit
func edgeChart(t *testing.T, name string, ch Chart, f func(p *Plot)) *Tester {
	t.Helper()
	return edgeChartSized(t, name, 420, 300, ch, f)
}

func edgeChartSized(t *testing.T, name string, w, h int, ch Chart, f func(p *Plot)) *Tester {
	t.Helper()
	done := make(chan *Tester, 1)
	var perr any
	go func() {
		defer func() {
			if r := recover(); r != nil {
				perr = fmt.Sprintf("%v\n%s", r, debug.Stack())
				done <- nil
			}
		}()
		tt := NewTester(Options{Width: w, Height: h}, func(u *Ctx) {
			u.Chart("c", &ch, f)
		})
		tt.Render()
		b := chartBox(tt, 0)
		for _, fx := range []float64{0.01, 0.2, 0.5, 0.8, 0.99} {
			tt.Move(b.Min.X+int(fx*float64(b.Dx())), b.Min.Y+b.Dy()/2)
		}
		cx, cy := b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2
		tt.Move(cx, cy)
		tt.Wheel(3)
		tt.Wheel(-5)
		tt.Drag(cx, cy, cx-80, cy+10)
		tt.Hold(Mods{Shift: true})
		tt.Drag(cx-40, cy-20, cx+40, cy+20)
		tt.Hold(Mods{})
		tt.Move(cx+5, cy)
		tt.DoubleClickAt(cx, cy)
		tt.Move(b.Min.X+1, b.Min.Y+1)
		tt.Move(b.Max.X-1, b.Max.Y-1)
		done <- tt
	}()
	select {
	case tt := <-done:
		if tt == nil {
			t.Fatalf("%s: panic: %v", name, perr)
		}
		return tt
	case <-time.After(slowness(3 * time.Second)):
		if os.Getenv("CHARTSTACK") != "" {
			pprof.Lookup("goroutine").WriteTo(os.Stderr, 2)
		}
		t.Fatalf("%s: hangs", name)
	}
	return nil
}

func TestChartEdgeData(t *testing.T) {
	cases := []struct {
		name string
		ch   Chart
		f    func(p *Plot)
	}{
		{"empty", Chart{}, func(p *Plot) {}},
		{"nil f", Chart{}, nil},
		{"empty line", Chart{}, func(p *Plot) { p.Line("a", nil, nil) }},
		{"one point", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{5}).Markers().Values() }},
		{"equal", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{3, 3, 3}).Smooth() }},
		{"all nan", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{nan, nan}).Values() }},
		{"inf", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{1, pinf, ninf, nan, 2}).Smooth().Markers().Values() }},
		{"inf xs", Chart{}, func(p *Plot) { p.Line("a", []float64{0, pinf, nan, 3}, []float64{1, 2, 3, 4}) }},
		{"short xs", Chart{}, func(p *Plot) { p.Line("a", []float64{0, 1}, []float64{1, 2, 3, 4}) }},
		{"short ys", Chart{}, func(p *Plot) { p.Line("a", []float64{0, 1, 2, 3}, []float64{1}).Step() }},
		{"log neg", Chart{Y: Axis{Log: true}}, func(p *Plot) { p.Line("a", nil, []float64{-1, 0, 10, 100}) }},
		{"log all neg", Chart{Y: Axis{Log: true}, X: Axis{Log: true}}, func(p *Plot) { p.Line("a", []float64{-1, -2}, []float64{-1, -5}) }},
		{"log bars", Chart{Y: Axis{Log: true}}, func(p *Plot) { p.Bars("a", []float64{0, 10, 1000}) }},
		{"min>max", Chart{Y: Axis{Min: 10, Max: 0}, X: Axis{Min: 5, Max: 1}}, func(p *Plot) { p.Line("a", nil, []float64{1, 5, 3}) }},
		{"min only", Chart{Y: Axis{Min: 10}}, func(p *Plot) { p.Line("a", nil, []float64{1, 5, 3}) }},
		{"tiny", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{1e-300, 2e-300, 3e-300}) }},
		{"denormal", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{0, 5e-324}) }},
		{"huge", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{-1e300, 1e300}) }},
		{"max float", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{-math.MaxFloat64, math.MaxFloat64}) }},
		{"huge offset", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{1e15, 1e15 + 1e-3}) }},
		{"huge xs", Chart{}, func(p *Plot) { p.Scatter("a", []float64{1e300, -1e300}, []float64{1, 2}) }},
		{"time secs", Chart{X: Axis{Time: true}}, func(p *Plot) { p.Line("a", []float64{1.7e9, 1.7e9 + 3}, []float64{1, 2}) }},
		{"time sub", Chart{X: Axis{Time: true}}, func(p *Plot) { p.Line("a", []float64{1.7e9, 1.7e9 + 0.001}, []float64{1, 2}) }},
		{"time decades", Chart{X: Axis{Time: true}}, func(p *Plot) { p.Line("a", []float64{-2e9, 4e9}, []float64{1, 2}) }},
		{"time millennia", Chart{X: Axis{Time: true}}, func(p *Plot) { p.Line("a", []float64{-6e10, 6e10}, []float64{1, 2}) }},
		{"time huge", Chart{X: Axis{Time: true}}, func(p *Plot) { p.Line("a", []float64{-1e300, 1e300}, []float64{1, 2}) }},
		{"time one", Chart{X: Axis{Time: true}}, func(p *Plot) { p.Line("a", []float64{1.7e9}, []float64{1}) }},
		{"cats long", Chart{X: Axis{Categories: []string{"a", "b", "c", "d", "e", "f"}}}, func(p *Plot) { p.Bars("a", []float64{1, 2}) }},
		{"cats short", Chart{X: Axis{Categories: []string{"a"}}}, func(p *Plot) { p.Bars("a", []float64{1, 2, 3}).Values() }},
		{"cats short horiz", Chart{Horizontal: true, X: Axis{Categories: []string{"a"}}}, func(p *Plot) { p.Bars("a", []float64{1, 2, 3}).Values() }},
		{"cats empty", Chart{X: Axis{Categories: []string{}}}, func(p *Plot) { p.Bars("a", nil) }},
		{"bars nan", Chart{}, func(p *Plot) { p.Bars("a", []float64{nan, pinf, -3}).Values() }},
		{"stacked bars nan", Chart{}, func(p *Plot) {
			p.Bars("a", []float64{nan, 1, -2}).Stack("s")
			p.Bars("b", []float64{1, pinf}).Stack("s")
		}},
		{"stacked areas", Chart{}, func(p *Plot) {
			p.Area("a", nil, []float64{1, 2, 3, 4}).Stack("s")
			p.Area("b", nil, []float64{1, nan}).Stack("s")
			p.Area("c", []float64{0.5, 7}, []float64{2, 3, 4}).Stack("s")
		}},
		{"area empty", Chart{}, func(p *Plot) { p.Area("a", nil, nil).Stack("s") }},
		{"range short", Chart{}, func(p *Plot) { p.Range("a", nil, []float64{1, 2, 3}, []float64{2}) }},
		{"errors short", Chart{}, func(p *Plot) { p.Line("a", nil, []float64{1, 2, 3}).Errors([]float64{0}, nil) }},
		{"hist none", Chart{}, func(p *Plot) { p.Histogram("a", nil, 0) }},
		{"hist one", Chart{}, func(p *Plot) { p.Histogram("a", []float64{4}, 0) }},
		{"hist nan", Chart{}, func(p *Plot) { p.Histogram("a", []float64{nan, nan}, 5) }},
		{"hist inf", Chart{}, func(p *Plot) { p.Histogram("a", []float64{1, 2, pinf}, 5) }},
		{"hist ninf", Chart{}, func(p *Plot) { p.Histogram("a", []float64{ninf, 1, 2}, 5) }},
		{"hist huge", Chart{}, func(p *Plot) { p.Histogram("a", []float64{-1e308, 1e308}, 3) }},
		{"hist many", Chart{}, func(p *Plot) { p.Histogram("a", []float64{1, 2}, 5000) }},
		{"bubbles", Chart{}, func(p *Plot) { p.Bubbles("a", []float64{1, 2, 3}, []float64{1, 2, 3}, []float64{0, -1, nan}) }},
		{"bubbles short", Chart{}, func(p *Plot) { p.Bubbles("a", []float64{1, 2, 3}, []float64{1, 2}, []float64{5}) }},
		{"scatter short", Chart{}, func(p *Plot) { p.Scatter("a", []float64{1}, []float64{1, 2, 3}) }},
		{"candles short", Chart{}, func(p *Plot) {
			p.Candles("a", nil, []float64{1, 2, 3}, []float64{2}, nil, []float64{1, nan})
		}},
		{"candles nan", Chart{}, func(p *Plot) {
			p.Candles("a", nil, []float64{nan}, []float64{nan}, []float64{nan}, []float64{nan})
		}},
		{"boxes", Chart{}, func(p *Plot) { p.Boxes("a", [][]float64{nil, {1}, {nan, nan}, {1, pinf}, {2, 2, 2}}) }},
		{"boxes none", Chart{}, func(p *Plot) { p.Boxes("a", nil) }},
		{"waterfall", Chart{}, func(p *Plot) { p.Waterfall("a", []float64{nan, 5, -10}).Values() }},
		{"waterfall none", Chart{}, func(p *Plot) { p.Waterfall("a", nil).Values() }},
		{"pie zeros", Chart{}, func(p *Plot) { p.Pie([]string{"a", "b"}, []float64{0, 0}) }},
		{"pie neg", Chart{}, func(p *Plot) { p.Pie([]string{"a", "b", "c"}, []float64{-5, 10, nan}) }},
		{"pie one", Chart{}, func(p *Plot) { p.Pie([]string{"a"}, []float64{3}).Donut(0.5) }},
		{"pie empty", Chart{}, func(p *Plot) { p.Pie(nil, nil) }},
		{"pie labels short", Chart{}, func(p *Plot) { p.Pie([]string{"a"}, []float64{1, 2, 3}) }},
		{"pie inf", Chart{}, func(p *Plot) { p.Pie([]string{"a", "b"}, []float64{pinf, 1}) }},
		{"pie tiny", Chart{}, func(p *Plot) { p.Pie([]string{"a", "b"}, []float64{1e-300, 1e300}) }},
		{"radar", Chart{X: Axis{Categories: []string{"a", "b", "c"}}}, func(p *Plot) { p.Radar("a", []float64{nan, -1, pinf, 3, 4}) }},
		{"radar empty", Chart{}, func(p *Plot) { p.Radar("a", nil) }},
		{"radar one", Chart{}, func(p *Plot) { p.Radar("a", []float64{0}) }},
		{"radar zeros", Chart{}, func(p *Plot) { p.Radar("a", []float64{0, 0, 0}) }},
		{"heat empty", Chart{}, func(p *Plot) { p.HeatMap("a", nil) }},
		{"heat empty rows", Chart{}, func(p *Plot) { p.HeatMap("a", [][]float64{{}, {}, {1}}).Values() }},
		{"heat ragged", Chart{X: Axis{Categories: []string{"a"}}, Y: Axis{Categories: []string{"x"}}}, func(p *Plot) {
			p.HeatMap("a", [][]float64{{1, 2, 3}, {nan}, {pinf, ninf}}).Values()
		}},
		{"heat equal", Chart{}, func(p *Plot) { p.HeatMap("a", [][]float64{{2, 2}, {2, 2}}) }},
		{"gauge above", Chart{}, func(p *Plot) { p.Gauge("a", 500, 0, 100) }},
		{"gauge below", Chart{}, func(p *Plot) { p.Gauge("a", -500, 0, 100) }},
		{"gauge nan", Chart{}, func(p *Plot) { p.Gauge("a", nan, 0, 100) }},
		{"gauge zero range", Chart{}, func(p *Plot) { p.Gauge("a", 3, 5, 5) }},
		{"gauge inverted", Chart{}, func(p *Plot) { p.Gauge("a", 3, 10, 0) }},
		{"y2", Chart{}, func(p *Plot) {
			p.Line("a", nil, []float64{1, 2, 3})
			p.Line("b", nil, []float64{1000, nan, 3000}).OnY2()
		}},
		{"y2 only", Chart{Y2: Axis{Log: true}}, func(p *Plot) { p.Line("b", nil, []float64{1000, 2000}).OnY2() }},
		{"inverse", Chart{X: Axis{Inverse: true}, Y: Axis{Inverse: true}}, func(p *Plot) { p.Line("a", nil, []float64{1, 2, 3}) }},
		{"inverse bars horiz", Chart{Horizontal: true, X: Axis{Inverse: true}, Y: Axis{Inverse: true}}, func(p *Plot) { p.Bars("a", []float64{1, -2, 3}) }},
		{"marks", Chart{}, func(p *Plot) {
			p.LineY(nan, "n")
			p.LineX(pinf, "i")
			p.BandX(5, 1, "b")
			p.BandY(nan, 3, "c")
			p.Note(nan, nan, "note")
		}},
		{"marks huge", Chart{}, func(p *Plot) {
			p.Line("a", nil, []float64{1, 2})
			p.LineY(1e300, "n")
			p.BandY(-1e300, 1e300, "c")
		}},
		{"hidden", Chart{hidden: map[string]bool{"a": true, "b": true}}, func(p *Plot) {
			p.Line("a", nil, []float64{1, 2})
			p.Bars("b", []float64{1, 2}).Stack("s")
		}},
		{"zoom y", Chart{ZoomY: true}, func(p *Plot) { p.Line("a", nil, []float64{1, 2, 3}) }},
		{"zoom y log", Chart{ZoomY: true, Y: Axis{Log: true}, X: Axis{Log: true}}, func(p *Plot) { p.Line("a", []float64{1, 10, 100}, []float64{1, 2, 3}) }},
		{"gauge inf", Chart{}, func(p *Plot) { p.Gauge("a", pinf, ninf, pinf) }},
		{"gauge nan range", Chart{}, func(p *Plot) { p.Gauge("a", 1, nan, nan) }},
		{"bubbles inf", Chart{}, func(p *Plot) { p.Bubbles("a", []float64{1, 2}, []float64{1, 2}, []float64{pinf, 1e300}) }},
		{"candles inf", Chart{}, func(p *Plot) {
			p.Candles("a", nil, []float64{1, pinf}, []float64{pinf, 2}, []float64{ninf, 0}, []float64{1, 1})
		}},
		{"radar inf", Chart{}, func(p *Plot) { p.Radar("a", []float64{pinf, ninf, nan}) }},
		{"horiz log", Chart{Horizontal: true, Y: Axis{Log: true}}, func(p *Plot) { p.Bars("a", []float64{0, -1, 100}).Values() }},
		{"y2 inverse log", Chart{Y: Axis{Inverse: true}, Y2: Axis{Log: true, Inverse: true}}, func(p *Plot) {
			p.Line("a", nil, []float64{1, 2})
			p.Line("b", nil, []float64{-1, 0}).OnY2()
		}},
		{"si", Chart{}, func(p *Plot) { p.Bars("a", []float64{-50000, 100000}).Values() }},
		{"many", Chart{}, func(p *Plot) {
			for i := 0; i < 50; i++ {
				p.Line(string(rune('a'+i%26))+string(rune('a'+i/26)), nil, []float64{float64(i), 1})
			}
		}},
	}
	for _, c := range cases {
		tt := edgeChart(t, c.name, c.ch, c.f)
		tt.Render()
		texts := chartTexts(tt, 0)
		if os.Getenv("CHARTDUMP") != "" {
			t.Logf("%s: %q", c.name, texts)
		}
		for _, s := range texts {
			if badChartText.MatchString(s) {
				t.Errorf("%s: a text %q", c.name, s)
			}
		}
		tt.Close()
	}
}

// chartTexts are the texts drawn on the chart k of the window
func chartTexts(tt *Tester, k int) []string {
	n := 0
	for i := range tt.Ctx.shown.nodes {
		if nd := &tt.Ctx.shown.nodes[i]; nd.kind == kCanvas {
			if n == k {
				p, _ := nd.ext.(*Painter)
				if p == nil {
					return nil
				}
				var out []string
				for _, it := range p.ops {
					if it.op == opText {
						out = append(out, it.text)
					}
				}
				return out
			}
			n++
		}
	}
	return nil
}

// inTime runs f and fails when it panics or takes longer than d
func inTime(t *testing.T, name string, d time.Duration, f func()) {
	t.Helper()
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		f()
	}()
	select {
	case r := <-done:
		if r != nil {
			t.Fatalf("%s: panic: %v", name, r)
		}
	case <-time.After(slowness(d)):
		t.Fatalf("%s: hangs", name)
	}
}

func TestDrawingEdges(t *testing.T) {
	red := color.NRGBA{200, 0, 0, 255}
	cases := []struct {
		name string
		f    func(p *Painter)
	}{
		{"zero segments", func(p *Painter) {
			p.Polyline(3, red, 10, 10, 10, 10, 10, 10)
			var t Path
			t.MoveTo(5, 5)
			t.LineTo(5, 5)
			t.Close()
			p.Stroke(&t, Stroke{Width: 2, Dash: []float64{3, 3}}, red)
			p.Fill(&t, red)
			p.Line(7, 7, 7, 7, 4, red)
		}},
		{"degenerate arcs", func(p *Painter) {
			p.Arc(20, 20, 0, 0, 1, 2, red)
			p.Arc(20, 20, 10, 1, 1, 2, red)
			p.Arc(20, 20, -10, 0, 7, 2, red)
			p.Arc(20, 20, 10, 0, 1e300, 2, red)
			p.Arc(20, 20, 10, nan, 1, 2, red)
			p.Arc(20, 20, 10, 0, pinf, 2, red)
			p.Arc(20, 20, pinf, 0, 1, 2, red)
		}},
		{"huge coords", func(p *Painter) {
			p.Polyline(2, red, -1e300, -1e300, 1e300, 1e300, 30, 1e15)
			p.Line(-1e300, 5, 1e300, 5, 2, red)
			p.Rect(-1e300, -1e300, 2e300, 2e300, 3, red)
			p.Circle(1e300, 1e300, 1e300, red)
			p.StrokeCircle(0, 0, 1e300, 2, red)
			p.DashLine(-1e12, 10, 1e12, 10, 1, 2, red)
			p.DashLine(-1e7, 10, 1e7, 10, 1, 1, red)
		}},
		{"nan coords", func(p *Painter) {
			p.Polyline(2, red, nan, 1, 2, nan, 3, 4)
			p.Line(nan, nan, 1, 1, 2, red)
			p.Rect(nan, 0, 10, 10, nan, red)
			p.Circle(nan, 5, 3, red)
			p.StrokeRect(0, 0, nan, 10, 2, nan, red)
			p.Polygon(red, nan, nan, 1, 1, 5, 0)
			p.DashLine(0, 0, nan, 5, 1, 3, red)
			p.TextStyle(nan, nan, "x", red, 0, 0)
			p.Image(image.NewRGBA(image.Rect(0, 0, 2, 2)), nan, 0, 5, 5)
			p.Gradient(nan, 0, 10, nan, red, red, true)
		}},
		{"inf coords", func(p *Painter) {
			p.Polyline(2, red, pinf, 1, 2, ninf, 3, 4)
			p.Line(ninf, 5, pinf, 5, 2, red)
			p.Rect(0, 0, pinf, pinf, 0, red)
			p.Circle(5, 5, pinf, red)
		}},
		{"nan transform", func(p *Painter) {
			p.Save()
			p.Scale(nan, nan)
			p.Rect(0, 0, 10, 10, 2, red)
			p.Circle(5, 5, 3, red)
			p.Text(0, 0, "nan", red)
			p.Restore()
			p.Save()
			p.Rotate(nan)
			p.Rect(0, 0, 10, 10, 2, red)
			p.Restore()
			p.Save()
			p.Scale(0, 0)
			p.Polyline(2, red, 0, 0, 10, 10)
			p.Text(0, 0, "zero", red)
			p.FromCanvas(1, 1)
			p.Restore()
			p.Save()
			p.Scale(1e200, 1e200)
			p.Text(0, 0, "big", red)
			p.Polyline(2, red, 0, 0, 10, 10)
			p.Restore()
		}},
		{"clip outside", func(p *Painter) {
			p.Save()
			p.Clip(-100, -100, 10, 10)
			p.Rect(0, 0, 50, 50, 0, red)
			p.Restore()
			p.Save()
			p.Clip(10, 10, -20, -20)
			p.Circle(5, 5, 4, red)
			p.Clip(nan, nan, nan, nan)
			p.Circle(5, 5, 4, red)
			p.Restore()
		}},
		{"save restore", func(p *Painter) {
			p.Restore()
			p.Restore()
			for range 100 {
				p.Save()
				p.Translate(1, 1)
			}
			p.Rect(0, 0, 3, 3, 0, red)
		}},
		{"negative sizes", func(p *Painter) {
			p.Rect(40, 40, -20, -20, 5, red)
			p.StrokeRect(40, 40, -20, -20, 5, 2, red)
			p.Circle(20, 20, -5, red)
			p.StrokeCircle(20, 20, -5, -2, red)
			p.Rect(10, 10, 0, 0, 0, red)
			p.Image(image.NewRGBA(image.Rect(0, 0, 2, 2)), 10, 10, -5, -5)
			p.Image(image.NewRGBA(image.Rect(0, 0, 0, 0)), 10, 10, 5, 5)
			p.Gradient(10, 10, -5, -5, red, red, false)
		}},
		{"thin strokes", func(p *Painter) {
			p.Polyline(1e-9, red, 0, 0, 30, 30, 0, 30)
			p.Polyline(-1e-9, red, 0, 0, 30, 30)
			p.Line(0, 0, 30, 30, 1e-300, red)
			p.StrokeRect(0, 0, 30, 30, 2, 1e-12, red)
		}},
		{"wide strokes", func(p *Painter) {
			p.Polyline(1e20, red, 0, 0, 30, 30, 0, 30)
			p.Polyline(1e9, red, 0, 0, 30, 30, 0, 30)
			p.Polyline(pinf, red, 0, 0, 30, 30, 0, 30)
			p.Polyline(nan, red, 0, 0, 30, 30, 0, 30)
			p.Line(0, 0, 30, 30, pinf, red)
			p.Line(0, 0, 30, 30, 1e20, red)
		}},
		{"dashes", func(p *Painter) {
			p.DashLine(0, 0, 50, 50, 1, 0, red)
			p.DashLine(0, 0, 50, 50, 1, -3, red)
			p.DashLine(0, 0, 50, 50, 1, nan, red)
			p.DashLine(0, 0, 50, 50, 1, pinf, red)
			p.DashLine(0, 0, 50, 50, 1, 1e-300, red)
			var t Path
			t.Polyline(0, 0, 50, 0, 50, 50, 0, 50)
			t.Close()
			for _, d := range [][]float64{{}, {0}, {0, 0}, {1, 0}, {0, 1}, {0.6, 0}, {5, -5}, {nan, 1}, {1, nan}, {pinf, 1}, {1}, {1e-300, 1e300}} {
				p.Stroke(&t, Stroke{Width: 2, Dash: d}, red)
				p.Stroke(&t, Stroke{Width: 2, Dash: d, Phase: nan}, red)
				p.Stroke(&t, Stroke{Width: 2, Dash: d, Phase: pinf}, red)
				p.Stroke(&t, Stroke{Width: 2, Dash: d, Phase: -1e300}, red)
			}
		}},
		{"curves", func(p *Painter) {
			var t Path
			t.QuadTo(nan, 1, 5, 5)
			t.CubicTo(1e300, -1e300, pinf, 0, 5, 5)
			t.CubicTo(1, 1, 1, 1, 1, 1)
			t.Ellipse(10, 10, 0, 5)
			t.Ellipse(10, 10, nan, 5)
			t.Close()
			t.Close()
			p.Fill(&t, red)
			p.FillEvenOdd(&t, red)
			p.Stroke(&t, Stroke{Width: 3}, red)
			var e Path
			p.Fill(&e, red)
			p.Stroke(&e, Stroke{Width: 1}, red)
			e.Close()
			p.Fill(&e, red)
		}},
		{"text", func(p *Painter) {
			p.TextStyle(0, 0, "big", red, 0, 1e6)
			p.TextStyle(0, 0, "nan", red, 0, nan)
			p.TextStyle(0, 0, "inf", red, 0, pinf)
			p.TextIn(0, 0, -10, nan, "in", red, AlignCenter)
			p.MeasureText("x", 0, pinf)
		}},
		{"layers", func(p *Painter) {
			p.Layer(nil, func(p *Painter) { p.Restore(); p.Rect(0, 0, 5, 5, 0, red) })
			p.Layer(1, func(p *Painter) { p.Save(); p.Translate(nan, 0) })
			p.Rect(0, 0, 5, 5, 0, red)
		}},
	}
	for _, c := range cases {
		for _, sc := range []float64{1, 2, 0, -1, nan} {
			inTime(t, c.name, 2*time.Second, func() { DrawImage(64, 48, sc, c.f) })
		}
		for _, wh := range [][2]float64{{0, 0}, {-5, -5}, {nan, nan}, {1, 1}} {
			inTime(t, c.name+" size", 2*time.Second, func() { DrawImage(wh[0], wh[1], 1, c.f) })
		}
	}
	// the same in a window, through the display list and the damage
	for _, c := range cases {
		inTime(t, c.name+" window", 3*time.Second, func() {
			tt := NewTester(Options{Width: 120, Height: 90}, func(u *Ctx) {
				p, _ := u.Canvas("c")
				c.f(p)
			})
			tt.Render()
			tt.Move(10, 10)
			tt.Close()
		})
	}
}

func TestChartNumbersEdges(t *testing.T) {
	for _, c := range []struct {
		v, step, big float64
		want         string
	}{
		{0, 25000, 100000, "0"}, // not 0K
		{-25000, 25000, 100000, "-25K"},
		{1e300, 5e299, 1e300, "1e+300"},
		{2.5e-300, 5e-301, 3e-300, "2.5e-300"},
		{1e-9, 1e-9, 1e-9, "1e-09"}, // a log scale
		{0, 5e-301, 3e-300, "0"},
		{0.25, 0.05, 1, "0.25"},
	} {
		if got := numText(c.v, c.step, c.big); got != c.want {
			t.Errorf("numText(%g, %g, %g) = %q, want %q", c.v, c.step, c.big, got, c.want)
		}
	}
	for v, want := range map[float64]string{pinf: "+Inf", ninf: "-Inf", -0.00001: "-1e-05", 1e20: "1e+20", 1234.25: "1,234", -0.0: "0"} {
		if got := valueText(nil, v); got != want {
			t.Errorf("valueText(%g) = %q, want %q", v, got, want)
		}
	}
	if got := valueText(nil, -0.000000001); badChartText.MatchString(got) {
		t.Error(got)
	}
	// ranges finer than the floats, or wider
	for _, r := range [][2]float64{{0, 5e-324}, {-math.MaxFloat64, math.MaxFloat64}, {1e-300, 3e-300}} {
		ts, step := niceTicks(r[0], r[1], 5)
		lo, hi := fitAxis(&Axis{}, r[0], r[1], false, 5)
		if len(ts) == 0 || len(ts) > 20 || math.IsNaN(step) || math.IsNaN(lo) || math.IsNaN(hi) || math.IsInf(lo, 0) || math.IsInf(hi, 0) {
			t.Errorf("%v: ticks %v step %g fit %g %g", r, ts, step, lo, hi)
		}
		g := chartGeom{xlo: lo, xhi: hi, x1: 100}
		if x := g.px(r[1]); !(x > 50 && x <= 100) {
			t.Errorf("%v: the end at %g", r, x)
		}
	}
	// a log scale of nothing above 0
	if lo, hi := fitAxis(&Axis{Log: true}, -5, -1, false, 5); !(lo > 0 && hi > lo) {
		t.Error(lo, hi)
	}
	// years: round ones, a few of them
	ts, _ := timeTicks(-6e10, 6e10, 3)
	if len(ts) < 2 || time.Unix(int64(ts[1]), 0).Year()%500 != 0 {
		t.Error(ts)
	}
}

func TestChartHistogramInf(t *testing.T) {
	var p Plot
	s := p.Histogram("a", []float64{1, 2, pinf, ninf, nan, 2}, 2)
	if s.ys[0] != 1 || s.ys[1] != 2 {
		t.Fatal(s.ys)
	}
	s = p.Histogram("b", []float64{-1e308, 1e308, 0}, 4)
	if n := s.ys[0] + s.ys[1] + s.ys[2] + s.ys[3]; n != 3 || math.IsInf(s.lo0, 0) {
		t.Fatal(s.ys, s.lo0)
	}
	s = p.Histogram("c", []float64{pinf}, 0)
	if len(s.ys) != 1 || s.ys[0] != 0 {
		t.Fatal(s.ys)
	}
}

func TestChartInverseLabels(t *testing.T) {
	ch := Chart{X: Axis{Inverse: true}}
	tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) {
		u.Chart("c", &ch, func(p *Plot) { p.Line("a", nil, []float64{10, 20, 30, 40, 50}) })
	})
	defer tt.Close()
	tt.Render()
	n := 0 // the labels of X: 0..4, from the right
	for _, s := range chartTexts(tt, 0) {
		if len(s) == 1 && s >= "0" && s <= "4" {
			n++
		}
	}
	if n < 3 {
		t.Fatal(chartTexts(tt, 0))
	}
}

func TestChartHistogramSameBig(t *testing.T) {
	ch := Chart{}
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Chart("c", &ch, func(p *Plot) { p.Histogram("h", []float64{1e20, 1e20, 1e20}, 0) })
	})
	tt.Close()
}

// Ticks 2e-7 apart are told apart
func TestChartTicksTinyStep(t *testing.T) {
	if a, b := numText(1.0000002, 2e-7, 1.1), numText(1.0000004, 2e-7, 1.1); a == b {
		t.Fatalf("%q and %q", a, b)
	}
	if s := numText(0.5, 0.25, 1); s != "0.5" && s != "0.50" {
		t.Fatalf("0.5 as %q", s)
	}
}

// The labels of a log scale: each in its own size, 1K not 1,000
func TestChartLogLabels(t *testing.T) {
	want := map[float64]string{0.01: "0.01", 1: "1", 100: "100", 1000: "1K", 1e4: "10K", 1e5: "100K", 1e6: "1M", 1e8: "100M", 1e9: "1B"}
	for v, w := range want {
		if got := logText(v); got != w {
			t.Errorf("%v: %q, want %q", v, got, w)
		}
	}
}

// The ends of a value axis are ticks: its range rounded to the step its
// ticks take
func TestChartAxisEndsAreTicks(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 2000; i++ {
		lo := r.NormFloat64() * math.Pow(10, float64(r.Intn(8)-3))
		hi := lo + math.Abs(r.NormFloat64())*math.Pow(10, float64(r.Intn(8)-3))
		n := 2 + r.Intn(8)
		a, b := fitAxis(&Axis{}, lo, hi, false, n)
		ts := stepTicks(a, b, axisStep(&Axis{}, lo, hi, false, n))
		if len(ts) == 0 || math.Abs(ts[0]-a) > 1e-9*math.Max(1, math.Abs(a)) || math.Abs(ts[len(ts)-1]-b) > 1e-9*math.Max(1, math.Abs(b)) {
			t.Fatalf("%v..%v in %d: %v..%v, ticks %v", lo, hi, n, a, b, ts)
		}
	}
}

// A legend at the right: long names cut short, as many as fit and how
// many more
func TestChartLegendRightFits(t *testing.T) {
	ch := Chart{Legend: LegendRight}
	tt := NewTester(Options{Width: 360, Height: 200}, func(u *Ctx) {
		u.Chart("c", &ch, func(p *Plot) {
			for i := 0; i < 30; i++ {
				p.Line(fmt.Sprintf("A very long name of series number %d", i), nil, []float64{1, 2, float64(i)})
			}
		})
	})
	defer tt.Close()
	tt.Render()
	more := false
	for i := range tt.Ctx.shown.nodes {
		if nd := &tt.Ctx.shown.nodes[i]; nd.kind == kCanvas {
			pt := nd.ext.(*Painter)
			for _, it := range pt.ops {
				if it.op != opText {
					continue
				}
				if it.r.y0 > 200 {
					t.Errorf("%q below the chart", it.text)
				}
				if strings.HasPrefix(it.text, "+") {
					more = true
				}
				if strings.HasPrefix(it.text, "A very") && !strings.HasSuffix(it.text, "…") {
					t.Errorf("%q not cut short", it.text)
				}
			}
		}
	}
	if !more {
		t.Error("no count of the names left out")
	}
}

// The months of a time axis are in the words of the texts
func TestChartTimeInRussian(t *testing.T) {
	SetTexts(TextsFor("ru"))
	defer SetTexts(TextsFor("en"))
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	var ts []time.Time
	for i := range 120 {
		ts = append(ts, start.AddDate(0, 0, i))
	}
	ch := Chart{X: Axis{Time: true}}
	tt := NewTester(Options{Width: 600, Height: 300}, func(u *Ctx) {
		u.Chart("c", &ch, func(p *Plot) { p.Line("a", Times(ts), make([]float64, len(ts))) })
	})
	defer tt.Close()
	tt.Render()
	got := strings.Join(chartTexts(tt, 0), " ")
	if !strings.Contains(got, "Фев") || strings.Contains(got, "Feb") {
		t.Fatalf("%q", got)
	}
}

// Escape and Backspace go a level up out of a group drilled into
func TestChartDrillKeys(t *testing.T) {
	root := &ChartNode{Name: "all", Children: []*ChartNode{
		{Name: "a", Children: []*ChartNode{{Name: "a1", Children: []*ChartNode{{Name: "x", Value: 1}, {Name: "y", Value: 2}}}, {Name: "a2", Value: 3}}},
		{Name: "b", Value: 4}}}
	ch := Chart{}
	ch.DrillTo("a", "a1")
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Chart("c", &ch, func(p *Plot) { p.Treemap("t", root).DrillDown() })
	})
	defer tt.Close()
	tt.Move(200, 150)
	tt.Key(KeyEsc, Mods{})
	if got := ch.DrillPath(); len(got) != 1 || got[0] != "a" {
		t.Fatalf("after Esc: %v", got)
	}
	tt.Key(KeyBackspace, Mods{})
	if len(ch.DrillPath()) != 0 {
		t.Fatalf("after Backspace: %v", ch.DrillPath())
	}
}

// slowness is a time limit as long as the race detector makes things
func slowness(d time.Duration) time.Duration {
	if raceOn {
		return 15 * d
	}
	return d
}

// Zoomed out or moved, the view stays within the data
func TestChartViewStaysIn(t *testing.T) {
	ch := Chart{}
	tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) {
		u.Chart("c", &ch, func(p *Plot) { p.Line("a", []float64{10, 20, 30, 40}, []float64{1, 3, 2, 4}) })
	})
	defer tt.Close()
	tt.Move(250, 150)
	for range 3 {
		tt.Wheel(1) // in
	}
	if !ch.X.viewOn {
		t.Fatal("no zoom")
	}
	tt.Drag(250, 150, 480, 150) // far to the left
	if lo, hi, _ := ch.X.View(); lo < 10-1e-9 || hi > 40+1e-9 {
		t.Fatalf("moved out to %v..%v", lo, hi)
	}
	tt.Move(250, 150)
	for range 10 {
		tt.Wheel(-1) // out, beyond all
	}
	if ch.X.viewOn {
		lo, hi, _ := ch.X.View()
		t.Fatalf("zoomed out beyond the data: %v..%v", lo, hi)
	}
}

// Zoomed into X, the value axis fits what is shown; KeepY keeps it all
func TestChartYFollowsZoom(t *testing.T) {
	ys := make([]float64, 100)
	for i := range ys {
		ys[i] = float64(i) // 0..99
	}
	for _, keep := range []bool{false, true} {
		ch := Chart{KeepY: keep}
		ch.X.SetView(10, 20)
		tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) {
			u.Chart("c", &ch, func(p *Plot) { p.Line("a", nil, ys) })
		})
		tt.Render()
		var st *chartState
		for _, v := range tt.Ctx.states {
			if s, ok := v.v.(*chartState); ok {
				st = s
			}
		}
		tt.Close()
		if st == nil {
			t.Fatal("no chart state")
		}
		span := st.geom.yhi - st.geom.ylo
		if !keep && span > 30 || keep && span < 90 {
			t.Errorf("KeepY %v: Y %v..%v", keep, st.geom.ylo, st.geom.yhi)
		}
	}
}

// A screen reader tells a chart by its title, with its series as help;
// that help is no tooltip
func TestChartAccess(t *testing.T) {
	ch := Chart{Title: "Sales", Subtitle: "by quarter"}
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Chart("sales", &ch, func(p *Plot) {
			p.Bars("2024", []float64{1, 2})
			p.Bars("2025", []float64{2, 3})
		})
	})
	defer tt.Close()
	tt.Render()
	n := accFind(accessProvider{c: tt.Ctx}, platform.RoleImage, "Sales")
	if n.ID == 0 || n.Help != "by quarter. 2024, 2025" {
		t.Fatalf("%+v", n)
	}
	tt.Move(5, 5) // a corner of the chart: no tooltip of the help
	tt.Tick()
	if tt.Has("by quarter. 2024, 2025") {
		t.Fatal("the help shown as a tooltip")
	}
}
