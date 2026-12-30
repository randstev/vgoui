package ui

import (
	"image/color"

	"github.com/randstev/vgoui/internal/platform"
)

// Theme holds the colours and the metrics of the widgets. Sizes are in
// logical pixels.
type Theme struct {
	Dark bool

	Background, Text, DimText                    color.NRGBA
	Control, ControlHover, ControlPressed        color.NRGBA
	Field, Border, Accent, AccentText, Selection color.NRGBA
	Popup, ScrollBar, Track                      color.NRGBA
	Tooltip, TooltipText                         color.NRGBA

	Success, Warning, Danger color.NRGBA
	Palette                  [8]color.NRGBA // of the series of a chart; zero: the library's own
	Syntax                   Syntax         // of the code in an editor; zero: the library's own

	FontSize      float64
	Padding       int // around the window's content
	Spacing       int // between the children of a container
	ControlPad    int // inside buttons and fields, left and right
	ControlHeight int
	RowPad        int // rows of lists, tables, trees and menus are so much higher than a line; 0: 8
	Radius        float64
	ScrollBarSize int
	BlinkMs       int // half a period of the caret; 0: no blinking
	TooltipMs     int // the pointer rests this long before a tooltip shows

	Styles Styles // of the kinds of widgets
}

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}

func rgba(v uint32, a uint8) color.NRGBA {
	c := rgb(v)
	c.A = a
	return c
}

func baseTheme() Theme {
	return Theme{
		FontSize:      13,
		Padding:       10,
		Spacing:       6,
		ControlPad:    10,
		ControlHeight: 26,
		RowPad:        8,
		Radius:        4,
		ScrollBarSize: 10,
		BlinkMs:       530,
		TooltipMs:     600,
	}
}

// LightTheme is the default theme
func LightTheme() Theme {
	t := baseTheme()
	t.Background = rgb(0xF3F3F3)
	t.Text = rgb(0x1B1B1B)
	t.DimText = rgb(0x6E6E6E)
	t.Control = rgb(0xFDFDFD)
	t.ControlHover = rgb(0xEDEDED)
	t.ControlPressed = rgb(0xDCDCDC)
	t.Field = rgb(0xFFFFFF)
	t.Border = rgb(0xC8C8C8)
	t.Accent = rgb(0x2B6FD6)
	t.AccentText = rgb(0xFFFFFF)
	t.Selection = rgba(0x2B6FD6, 70)
	t.Popup = rgb(0xFFFFFF)
	t.ScrollBar = rgba(0x000000, 70)
	t.Track = rgb(0xD0D0D0)
	t.Tooltip = rgb(0x2B2B2B)
	t.TooltipText = rgb(0xF5F5F5)
	t.Success, t.Warning, t.Danger = rgb(0x1F8A43), rgb(0xB26B00), rgb(0xC62F2F)
	return t
}

// DarkTheme is the dark variant
func DarkTheme() Theme {
	t := baseTheme()
	t.Dark = true
	t.Background = rgb(0x202124)
	t.Text = rgb(0xE8E8E8)
	t.DimText = rgb(0x9A9A9A)
	t.Control = rgb(0x2E3034)
	t.ControlHover = rgb(0x3A3D42)
	t.ControlPressed = rgb(0x46494F)
	t.Field = rgb(0x18191B)
	t.Border = rgb(0x4A4D52)
	t.Accent = rgb(0x4C8DF0)
	t.AccentText = rgb(0xFFFFFF)
	t.Selection = rgba(0x4C8DF0, 90)
	t.Popup = rgb(0x2A2C30)
	t.ScrollBar = rgba(0xFFFFFF, 70)
	t.Track = rgb(0x4A4D52)
	t.Tooltip = rgb(0xEDEDED)
	t.TooltipText = rgb(0x1B1B1B)
	t.Success, t.Warning, t.Danger = rgb(0x4CB86F), rgb(0xE0A030), rgb(0xE5605C)
	return t
}

// highContrastTheme is a theme of the colours the user chose for the system
func highContrastTheme(h platform.HighContrast) Theme {
	t := baseTheme()
	w := rgb(h.Window)
	t.Dark = int(w.R)*3+int(w.G)*6+int(w.B) < 1280
	t.Background, t.Field, t.Popup, t.Tooltip = w, w, w, w
	t.Success, t.Warning, t.Danger = rgb(h.Text), rgb(h.Text), rgb(h.Text)
	t.Text, t.TooltipText = rgb(h.Text), rgb(h.Text)
	t.DimText = rgb(h.Gray)
	t.Control, t.ControlHover, t.ControlPressed = rgb(h.Button), rgb(h.Button), rgb(h.Button)
	t.Border, t.ScrollBar, t.Track = rgb(h.ButtonText), rgb(h.Text), rgb(h.Gray)
	t.Accent, t.AccentText = rgb(h.Highlight), rgb(h.HighlightText)
	t.Selection = rgba(h.Highlight, 130) // the text is drawn over it
	return t
}

// defaultPalette are the colours of the series of a chart: an order of
// hues that people who see colours badly tell apart too, next to each other
func defaultPalette(dark bool) [8]color.NRGBA {
	if dark {
		return [8]color.NRGBA{rgb(0x338CED), rgb(0xE76624), rgb(0x00A888), rgb(0xD28E05), rgb(0xE24D8B), rgb(0x0AAC23), rgb(0x9887EF), rgb(0xEB6263)}
	}
	return [8]color.NRGBA{rgb(0x257DE0), rgb(0xF47230), rgb(0x00B894), rgb(0xF2A600), rgb(0xEE7FAC), rgb(0x008A17), rgb(0x6A4CE2), rgb(0xEC4647)}
}

// Syntax are the colours of code, see Language
type Syntax struct {
	Keyword, Type, Func, String, Number, Comment, Operator, Constant, Tag, Meta color.NRGBA
}

func defaultSyntax(dark bool) Syntax {
	if dark {
		return Syntax{Keyword: rgb(0x569CD6), Type: rgb(0x4EC9B0), Func: rgb(0xDCDCAA), String: rgb(0xCE9178), Number: rgb(0xB5CEA8),
			Comment: rgb(0x7CA668), Operator: rgb(0xC8C8C8), Constant: rgb(0x9CDCFE), Tag: rgb(0x569CD6), Meta: rgb(0xC586C0)}
	}
	return Syntax{Keyword: rgb(0x0033B3), Type: rgb(0x1F6F8B), Func: rgb(0x795E26), String: rgb(0xA31515), Number: rgb(0x098658),
		Comment: rgb(0x2E7D32), Operator: rgb(0x444444), Constant: rgb(0x0B62A8), Tag: rgb(0x800000), Meta: rgb(0x8A2AA8)}
}
