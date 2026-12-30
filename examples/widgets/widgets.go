// Package widgets shows the widgets of package widgetkit, made outside
// package ui as a third party would make them, with their values: in the
// light and in the dark, left to right and right to left, enabled or not.
//
//	go run . widgets
package widgets

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/randstev/vgoui/examples/widgetkit"
	"github.com/randstev/vgoui/ui"
)

// app is the data of one window
type app struct {
	dark, rtl, off bool
	started        bool // the first run was

	volume, balance float64
	on              []bool
	colour          int
	from, to        float64
	guests          int
	search, found   string
	done            float64
	busy            bool
	visits          []float64
}

var chips = []string{"Wi-Fi", "Bluetooth", "Location", "Night"}

var colourNames = []string{"Red", "Orange", "Yellow", "Green", "Teal", "Blue", "Indigo", "Pink", "Brown", "Grey", "Black", "White"}

var colours = []color.NRGBA{
	{0xE5, 0x3E, 0x3E, 255}, {0xF2, 0x8C, 0x28, 255}, {0xF5, 0xC5, 0x18, 255}, {0x3F, 0xA3, 0x4D, 255},
	{0x1F, 0x9E, 0x9A, 255}, {0x2F, 0x6F, 0xE4, 255}, {0x5B, 0x4B, 0xC4, 255}, {0xE0, 0x5A, 0x9B, 255},
	{0x8B, 0x5E, 0x3C, 255}, {0x8E, 0x8E, 0x93, 255}, {0x1C, 0x1C, 0x1E, 255}, {0xFA, 0xFA, 0xFA, 255},
}

// New returns the view of one window with its own data
func New() func(u *ui.Ctx) {
	a := &app{volume: 40, balance: 0, on: []bool{true, false, true, false}, colour: 5, from: 20, to: 80,
		guests: 2, done: 0.65}
	for i := range 40 {
		a.visits = append(a.visits, math.Round(50+30*math.Sin(float64(i)/4)+float64(i%7)*4))
	}
	return a.view
}

func (a *app) view(u *ui.Ctx) {
	if !a.started { // as the desktop, at first
		a.started, a.dark = true, ui.SystemDark()
	}
	if a.dark {
		u.SetTheme(ui.DarkTheme())
	} else {
		u.SetTheme(ui.LightTheme())
	}
	u.SetRTL(a.rtl)
	u.Spacing(16).Toolbar(func() {
		u.Switch("Dark", &a.dark)
		u.Switch("Right to left", &a.rtl)
		u.Switch("Disabled", &a.off)
	})
	u.Weight(1).Scroll("page", func() {
		u.Enabled(!a.off).Grid(3, []float64{0, 1, 0}, func() {
			u.Label("Volume")
			u.Row(func() {
				widgetkit.Knob(u, "volume", &a.volume, 0, 100, 1)
				u.Tooltip("Drag, turn the wheel or use the arrows")
				u.Look(ui.WidgetStyle{Accent: color.NRGBA{0xE4, 0x6F, 0x2F, 255}}).AccessName("Balance")
				widgetkit.Knob(u, "balance", &a.balance, -1, 1, 0.1)
			})
			u.Labelf("%.0f %%, balance %+.1f", a.volume, a.balance)

			u.Label("Radios")
			widgetkit.Chips(u, "radios", a.on, chips)
			var on []string
			for i, b := range a.on {
				if b {
					on = append(on, chips[i])
				}
			}
			u.Label(orNone(strings.Join(on, ", ")))

			u.Label("Colour")
			widgetkit.Swatches(u, "colour", &a.colour, colours, colourNames, 6)
			u.Label(colourNames[a.colour])

			u.Label("Price")
			widgetkit.RangeSlider(u, "price", &a.from, &a.to, 0, 200, 5)
			u.Labelf("%.0f – %.0f €", a.from, a.to)

			u.Label("Guests")
			widgetkit.Stepper(u, "guests", &a.guests, 1, 12)
			u.Labelf("%d", a.guests)

			u.Label("Visits")
			at := widgetkit.Sparkline(u, "visits", a.visits, func(v float64) string { return fmt.Sprintf("%.0f", v) })
			if at >= 0 {
				u.Labelf("day %d: %.0f", at+1, a.visits[at])
			} else {
				u.Labelf("%d days", len(a.visits))
			}

			u.Label("Upload")
			u.Row(func() {
				f := a.done
				if a.busy {
					f = -1
				}
				widgetkit.ProgressRing(u, "upload", f)
				u.Weight(1).Align(ui.AlignCenter).Col(func() {
					u.Slider("done", &a.done, 0, 1, 0.05)
					u.Checkbox("Unknown", &a.busy)
				})
			})
			u.Labelf("%.0f %%", a.done*100)

			u.Label("Search")
			if changed, _ := widgetkit.SearchField(u, "search", "Find a colour", &a.search); changed { // as it is typed
				a.found = ""
				for k, n := range colourNames {
					if a.search != "" && strings.HasPrefix(strings.ToLower(n), strings.ToLower(a.search)) {
						a.colour, a.found = k, n
						break
					}
				}
				if a.found == "" {
					a.found = "nothing"
				}
			}
			u.Label(orNone(a.found))
		})
	})
}

func orNone(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
