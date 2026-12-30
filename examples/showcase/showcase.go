// Package showcase shows every widget of the prototype on a few pages.
//
//	go run . showcase
//
// The whole interface is the view function below, run again on every
// event; the program's data is this struct and nothing else.
package showcase

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/randstev/vgoui/ui"
)

type app struct {
	page int

	// Widgets page
	name, greeting string
	notify, sounds bool
	port           int
	portNum        float64
	volume         float64
	theme          int
	appliedTheme   int

	// List page
	filter   string
	rows     []string
	visible  []int // indices of rows that pass the filter
	shownFor string
	sel      int

	// Split page
	frac, fracV float64
	clicks      int

	// Canvas page
	strokes [][]float64 // x, y, x, y...
	penCol  int
	penW    float64

	more more // the pages Controls and Layout
	dlg  dialogs

	ticks atomic.Int64 // counted by a goroutine
}

var pages = []string{"Widgets", "List", "Split", "Canvas", "Controls", "Layout", "Dialogs", "About"}
var themes = []string{"Light", "Dark"}

func newApp() *app {
	a := &app{more: newMore(), dlg: newDialogs(), name: "World", volume: 60, sounds: true, frac: 0.35, fracV: 0.5, sel: -1, penW: 3, portNum: 8080, appliedTheme: -1, shownFor: "\x00"}
	for i := range 100000 {
		a.rows = append(a.rows, fmt.Sprintf("Row %06d  %s", i, words[i%len(words)]))
	}
	return a
}

var words = []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india", "juliet"}

func (a *app) view(u *ui.Ctx) {
	if a.theme != a.appliedTheme {
		a.appliedTheme = a.theme
		if a.theme == 1 {
			u.SetTheme(ui.DarkTheme())
		} else {
			u.SetTheme(ui.LightTheme())
		}
	}
	if u.Shortcut(ui.KeyF1, ui.Mods{}) {
		a.page = len(pages) - 1
	}

	u.Tabs("pages", &a.page, pages)
	switch a.page {
	case 0:
		a.widgets(u)
	case 1:
		a.list(u)
	case 2:
		a.split(u)
	case 3:
		a.canvas(u)
	case 4:
		a.controls(u)
	case 5:
		a.layout(u)
	case 6:
		a.dialogPage(u)
	default:
		a.about(u)
	}
	u.Separator()
	u.Row(func() {
		st := u.Stats()
		u.Labelf("ticks: %d", a.ticks.Load())
		u.Spacer()
		u.Labelf("nodes %d, items %d, view %v, paint %v", st.Nodes, st.Items, st.View.Round(time.Microsecond), st.Paint.Round(time.Microsecond))
	})
}

func (a *app) widgets(u *ui.Ctx) {
	u.Grid(2, []float64{0, 1}, func() {
		u.Label("Name:")
		u.TextBox("name", &a.name)
		u.Label("Theme:")
		u.Combo("theme", &a.theme, themes)
		u.Label("Volume:")
		u.Row(func() {
			u.Weight(1).Slider("volume", &a.volume, 0, 100, 1)
			u.Size(40, 0).Labelf("%.0f%%", a.volume)
		})
		u.Label("Port:")
		u.Row(func() {
			u.Radio("Default", &a.port, 0)
			u.Radio("Custom", &a.port, 1)
			u.Enabled(a.port == 1).Number("portnum", &a.portNum, 1, 65535, 1)
		})
		u.Label("Progress:")
		u.Row(func() {
			u.Weight(1).Progress(a.volume / 100)
		})
	})
	u.Checkbox("Notify me", &a.notify)
	u.Checkbox("Play sounds", &a.sounds)
	u.Row(func() {
		if u.Button("Greet") {
			a.greeting = "Hello, " + a.name + "!"
		}
		if u.Button("Clear") {
			a.greeting, a.name = "", ""
		}
		u.Label(a.greeting)
	})
	if a.notify {
		u.Text("Notifications are on: this paragraph exists only while the box is checked, " +
			"and it wraps to the width of the window when the window is narrow.")
	}
	u.Spacer()
}

func (a *app) list(u *ui.Ctx) {
	u.Row(func() {
		u.Label("Filter:")
		u.Weight(1).TextBox("filter", &a.filter)
	})
	if a.shownFor != a.filter {
		a.shownFor = a.filter
		a.visible = a.visible[:0]
		for i, r := range a.rows {
			if a.filter == "" || strings.Contains(r, a.filter) {
				a.visible = append(a.visible, i)
			}
		}
		a.sel = -1
	}
	u.List("rows", len(a.visible), &a.sel, func(i int) {
		u.Label(a.rows[a.visible[i]])
	})
	if a.sel >= 0 && a.sel < len(a.visible) {
		u.Labelf("%d rows, selected: %s", len(a.visible), a.rows[a.visible[a.sel]])
	} else {
		u.Labelf("%d rows", len(a.visible))
	}
}

func (a *app) split(u *ui.Ctx) {
	u.SplitH("h", &a.frac, func() {
		u.Label("Left pane")
		for i := range 5 {
			u.ID(i, func() {
				if u.Button("Click") { // the same label in a loop: PushID keeps ids apart
					a.clicks++
				}
			})
		}
		u.Labelf("clicks: %d", a.clicks)
	}, func() {
		u.SplitV("v", &a.fracV, func() {
			u.Label("Top right: a scroll area below")
			u.Scroll("scroll", func() {
				for i := range 40 {
					u.Labelf("Scrolled line %d", i+1)
				}
			})
		}, func() {
			u.Label("Bottom right")
			u.Labelf("split %.2f / %.2f", a.frac, a.fracV)
		})
	})
}

var penColors = []color.NRGBA{{0x20, 0x20, 0x20, 0xff}, {0xd0, 0x30, 0x30, 0xff}, {0x20, 0x80, 0x30, 0xff}, {0x20, 0x60, 0xd0, 0xff}}
var penNames = []string{"Black", "Red", "Green", "Blue"}

// canvas is a drawing pad and a plot that follows the pointer
func (a *app) canvas(u *ui.Ctx) {
	u.Row(func() {
		u.Label("Pen:")
		for i, n := range penNames {
			u.Radio(n, &a.penCol, i)
		}
		u.Label("Width:")
		u.Size(120, 0).Slider("pen", &a.penW, 1, 12, 1)
		if u.Button("Clear") {
			a.strokes = nil
		}
	})
	u.Weight(1).Row(func() {
		// the pad: a press starts a stroke, a drag extends it
		p, in := u.Canvas("pad")
		if in.Pressed {
			a.strokes = append(a.strokes, []float64{float64(a.penCol), a.penW, in.X, in.Y})
		} else if in.Down && len(a.strokes) > 0 {
			s := a.strokes[len(a.strokes)-1]
			if dx, dy := in.X-s[len(s)-2], in.Y-s[len(s)-1]; dx*dx+dy*dy >= 4 {
				a.strokes[len(a.strokes)-1] = append(s, in.X, in.Y)
			}
		}
		th := p.Theme()
		w, h := p.Size()
		p.Rect(0, 0, w, h, th.Radius, th.Field)
		p.StrokeRect(0.5, 0.5, w-1, h-1, th.Radius, 1, th.Border)
		if len(a.strokes) == 0 {
			p.Text(12, 10, "Draw here with the mouse", th.DimText)
		}
		for _, s := range a.strokes {
			col, pw := penColors[int(s[0])], s[1]
			if len(s) == 4 {
				p.Circle(s[2], s[3], pw/2, col)
			}
			p.Polyline(pw, col, s[2:]...)
		}

		// the plot: sin and cos, with a cursor where the pointer is
		p, in = u.Canvas("plot")
		w, h = p.Size()
		p.Rect(0, 0, w, h, th.Radius, th.Field)
		p.StrokeRect(0.5, 0.5, w-1, h-1, th.Radius, 1, th.Border)
		m := 30.0
		x0, x1, ym := m, w-10, h/2
		amp := (h - 2*m) / 2
		p.Line(x0, ym, x1, ym, 1, th.Border)
		p.Line(x0, m/2, x0, h-m/2, 1, th.Border)
		ticks := []string{"0", "π/2", "π", "3π/2", "2π"}
		for k := 0; k <= 4; k++ {
			x := x0 + (x1-x0)*float64(k)/4
			p.Line(x, ym-3, x, ym+3, 1, th.DimText)
			lw, _ := p.MeasureText(ticks[k], 0, 11)
			p.TextStyle(x-lw/2, ym+6, ticks[k], th.DimText, 0, 11)
		}
		var sinPts, cosPts []float64
		for k := 0; k <= 120; k++ {
			t := 2 * math.Pi * float64(k) / 120
			x := x0 + (x1-x0)*float64(k)/120
			sinPts = append(sinPts, x, ym-amp*math.Sin(t))
			cosPts = append(cosPts, x, ym-amp*math.Cos(t))
		}
		p.Polyline(2, penColors[3], sinPts...)
		p.Polyline(2, penColors[1], cosPts...)
		p.TextStyle(x1-60, m/2, "sin", penColors[3], ui.Bold, 0)
		p.TextStyle(x1-30, m/2, "cos", penColors[1], ui.Bold, 0)
		if in.Hovered && in.X >= x0 && in.X <= x1 {
			t := 2 * math.Pi * (in.X - x0) / (x1 - x0)
			p.Line(in.X, m/2, in.X, h-m/2, 1, th.DimText)
			p.Circle(in.X, ym-amp*math.Sin(t), 4, penColors[3])
			p.Circle(in.X, ym-amp*math.Cos(t), 4, penColors[1])
			p.Text(in.X+6, h-m, fmt.Sprintf("t=%.2f sin=%.2f cos=%.2f", t, math.Sin(t), math.Cos(t)), th.Text)
		}
	})
}

func (a *app) about(u *ui.Ctx) {
	u.Label("An immediate-mode UI over a retained frame, in pure Go.")
	u.Label("view runs on every event; the library keeps the tree, the layout,")
	u.Label("the display list and the widgets' small state. Only damaged")
	u.Label("rectangles are drawn again. F1 opens this page.")
	u.Spacer()
}

// New makes the state of one window and returns its view. A goroutine
// counts seconds and wakes the window, until it closes.
func New() func(u *ui.Ctx) {
	a := newApp()
	started := false
	return func(u *ui.Ctx) {
		if !started {
			started = true
			if ui.SystemDark() { // as the desktop, at first
				a.theme = 1
			}
			go func() {
				t := time.NewTicker(time.Second)
				defer t.Stop()
				for {
					select {
					case <-u.Done():
						return
					case <-t.C:
						a.ticks.Add(1)
						u.Wake()
					}
				}
			}()
		}
		a.view(u)
	}
}
