package ui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"reflect"
	"strconv"
	"strings"
)

// The look of widgets beyond the theme's common colours: of a kind of
// widgets (Theme.Styles), of one widget (Ctx.Look), of a part of the
// window (Ctx.Themed). A style is laid over the theme while its widget is
// measured and painted: the widgets themselves know only the theme.

// WidgetStyle changes the look of widgets; what is zero in it is as the
// theme has it
type WidgetStyle struct {
	Fill        color.NRGBA // the background
	FillHover   color.NRGBA // under the pointer; zero with a Fill: a shade of it
	FillPressed color.NRGBA
	Text        color.NRGBA
	Border      color.NRGBA
	NoBorder    bool
	Accent      color.NRGBA // of what is chosen, on, in focus
	Radius      float64     // of the corners; below zero: square
	Font        FontStyle   // added to the widget's own
	FontSize    float64
	Height      int // at least so high, of buttons and fields
	PadX        int // inside a button, left and right
}

// Styles are the looks of the kinds of widgets
type Styles struct {
	Button  WidgetStyle // with ToggleButton and IconButton
	Primary WidgetStyle // a button after Primary
	Field   WidgetStyle // TextBox, TextArea, Editor
	Combo   WidgetStyle
	Check   WidgetStyle // Checkbox, Radio, Switch
	Slider  WidgetStyle // with Progress
	Tabs    WidgetStyle // with TabBar and Segments
	List    WidgetStyle // List, Tree, Table
	Menu    WidgetStyle // open menus, a combo's list, Popover
	MenuBar WidgetStyle
	Bar     WidgetStyle // Toolbar, StatusBar
	Group   WidgetStyle
	Dialog  WidgetStyle
	Tooltip WidgetStyle
	Link    WidgetStyle
}

func (s *Styles) of(n *node) *WidgetStyle {
	switch n.kind {
	case kButton, kToggle, kIconButton:
		if n.primary {
			return &s.Primary
		}
		return &s.Button
	case kTextBox, kEditor:
		return &s.Field
	case kCombo:
		return &s.Combo
	case kCheck, kRadio, kSwitch:
		return &s.Check
	case kSlider, kProgress:
		return &s.Slider
	case kTabs, kTabBar, kSegments:
		return &s.Tabs
	case kList, kTree, kTable:
		return &s.List
	case kMenu, kPopup, kPopover:
		return &s.Menu
	case kMenuBar:
		return &s.MenuBar
	case kToolbar, kStatusBar:
		return &s.Bar
	case kGroup:
		return &s.Group
	case kDialog:
		return &s.Dialog
	case kTooltip:
		return &s.Tooltip
	case kLink:
		return &s.Link
	}
	return nil
}

// look is what a node has over the theme
type look struct {
	theme *Theme // of a part of the window
	style *WidgetStyle
}

// Look sets the look of the next widget:
//
//	u.Look(ui.WidgetStyle{Fill: u.Theme().Danger, Text: white}).Button("Delete")
func (c *Ctx) Look(s WidgetStyle) *Ctx { c.nx.look = &s; return c }

// Themed shows what f records in a theme of its own: a dark panel in a
// light window. It is a column; Padding before it is its padding.
func (c *Ctx) Themed(t Theme, f func()) {
	saved, savedIn := c.theme, c.themed
	c.themed = &look{theme: &t}
	i := c.add(kCol, "", 0)
	c.rec.nodes[i].look = c.themed
	if c.rec.nodes[i].gap < 0 {
		c.rec.nodes[i].gap = t.Spacing
	}
	c.setTheme(t)
	old := c.begin(i)
	f()
	c.end(old)
	c.setTheme(saved)
	c.themed = savedIn
	c.last, c.lastIdx = c.rec.nodes[i].id, i
}

// setTheme is the theme in use from now on
func (c *Ctx) setTheme(t Theme) {
	c.theme = t
	c.styled = t.Styles != Styles{}
}

// inLook runs f with the look of the node over the theme
func (c *Ctx) inLook(n *node, f func()) {
	var st *WidgetStyle
	if c.styled {
		if st = c.theme.Styles.of(n); st != nil && *st == (WidgetStyle{}) {
			st = nil
		}
	}
	if n.look == nil && st == nil {
		f()
		return
	}
	saved, styled := c.theme, c.styled
	lk, fs, fz := n.look, n.fstyle, n.fsize
	if lk != nil && lk.theme != nil {
		c.setTheme(*lk.theme)
		st = nil
	}
	if st != nil {
		c.applyStyle(n, st)
	}
	if lk != nil && lk.style != nil {
		c.applyStyle(n, lk.style)
	}
	f()
	n.fstyle, n.fsize = fs, fz
	c.theme, c.styled = saved, styled
}

func shade(a, over color.NRGBA, k float64) color.NRGBA {
	a.A = 255
	m := mixed(a, over, k)
	m.A = over.A
	return m
}

func (c *Ctx) applyStyle(n *node, s *WidgetStyle) {
	t := &c.theme
	set := func(to *color.NRGBA, col color.NRGBA) {
		if col != (color.NRGBA{}) {
			*to = col
		}
	}
	if n.kind.box() { // a panel: its look is its own; the text and accent go to its content
		set(&t.Text, s.Text)
		set(&t.Accent, s.Accent)
		if s.Fill.A > 0 {
			t.Background = s.Fill
			if s.Text != (color.NRGBA{}) {
				t.DimText = shade(s.Text, s.Fill, 0.7)
				t.Selection = color.NRGBA{s.Text.R, s.Text.G, s.Text.B, 90} // seen on the fill
			}
		}
		n.fstyle |= s.Font
		if s.FontSize > 0 && n.fsize == 0 {
			n.fsize = s.FontSize
		}
		return
	}
	hover, pressed := s.FillHover, s.FillPressed
	text := t.Text
	set(&text, s.Text)
	if s.Fill != (color.NRGBA{}) {
		if hover == (color.NRGBA{}) {
			hover = shade(text, s.Fill, 0.08)
		}
		if pressed == (color.NRGBA{}) {
			pressed = shade(text, s.Fill, 0.18)
		}
	}
	set(&t.Text, s.Text)
	set(&t.Accent, s.Accent)
	set(&t.Border, s.Border)
	if s.NoBorder {
		t.Border = color.NRGBA{}
	}
	switch n.kind {
	case kButton, kToggle, kIconButton:
		if n.primary {
			set(&t.Accent, s.Fill)
			set(&t.AccentText, s.Text)
		}
		fill := s.Fill
		if n.flags&fDisabled != 0 && fill.A > 0 { // dimmed as the rest of a disabled widget
			fill = mixed(fill, t.Background, 0.35)
		}
		set(&t.Control, fill)
		set(&t.ControlHover, hover)
		set(&t.ControlPressed, pressed)
	case kTextBox, kEditor, kList, kTree, kTable, kCheck, kRadio, kSwitch:
		set(&t.Field, s.Fill)
		set(&t.ControlHover, hover)
	case kMenu, kPopup, kPopover, kDialog:
		set(&t.Popup, s.Fill)
		set(&t.Selection, s.FillHover)
	case kTooltip:
		set(&t.Tooltip, s.Fill)
		set(&t.TooltipText, s.Text)
	case kToolbar, kStatusBar:
		set(&t.Control, s.Fill)
		set(&t.Background, s.Fill)
	case kSlider, kProgress:
		set(&t.Track, s.Fill)
		set(&t.Control, s.Fill)
	case kLink:
		set(&t.Accent, s.Text)
	case kTabs, kTabBar:
		set(&t.Field, s.Fill)
		set(&t.ControlHover, hover)
		if s.Text != (color.NRGBA{}) {
			t.DimText = shade(t.Background, s.Text, 0.3)
		}
	default:
		set(&t.Control, s.Fill)
		set(&t.ControlHover, hover)
		set(&t.ControlPressed, pressed)
		set(&t.Popup, s.Fill)
	}
	switch {
	case s.Radius < 0:
		t.Radius = 0
	case s.Radius > 0:
		t.Radius = s.Radius
	}
	n.fstyle |= s.Font
	if s.FontSize > 0 && n.fsize == 0 {
		n.fsize = s.FontSize
	}
	if s.Height > 0 {
		t.ControlHeight = s.Height
	}
	if s.PadX > 0 && n.kind != kTabs && n.kind != kTabBar {
		t.ControlPad = s.PadX
	}
}

// --- Themes ---------------------------------------------------------------------------

// Density is how much room widgets take
type Density int

// The densities, from close to wide
const (
	DensityCompact Density = iota - 1 // a lot on the screen
	DensityNormal                     // as LightTheme
	DensityWide                       // more air
	DensityTouch                      // for fingers
)

// WithDensity is the theme with widgets closer together or wider apart
func (t Theme) WithDensity(d Density) Theme {
	m := map[Density][6]int{ // padding, spacing, control's pad and height, row's pad, scroll bar
		DensityCompact: {6, 4, 8, 22, 3, 9},
		DensityNormal:  {10, 6, 10, 26, 8, 10},
		DensityWide:    {14, 9, 14, 32, 14, 12},
		DensityTouch:   {16, 12, 18, 42, 24, 16},
	}
	v, ok := m[d]
	if !ok {
		v = m[DensityNormal]
	}
	t.Padding, t.Spacing, t.ControlPad, t.ControlHeight, t.RowPad, t.ScrollBarSize = v[0], v[1], v[2], v[3], v[4], v[5]
	return t
}

// WithAccent is the theme with another main colour
func (t Theme) WithAccent(col color.NRGBA) Theme {
	col.A = 255
	t.Accent = col
	t.AccentText = rgb(0xFFFFFF)
	if luma(col) > 165 {
		t.AccentText = rgb(0x1B1B1B)
	}
	a := t.Selection.A
	t.Selection = col
	t.Selection.A = a
	return t
}

// WithFontSize is the theme with text of another size, and widgets to fit
func (t Theme) WithFontSize(px float64) Theme {
	px = min(max(px, 6), 72)
	k := px / t.FontSize
	t.FontSize = px
	t.ControlHeight = int(float64(t.ControlHeight)*k + 0.5)
	return t
}

func luma(c color.NRGBA) int { return (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000 }

// NamedTheme is a theme of Themes
type NamedTheme struct {
	Name  string
	Theme Theme
}

// Themes are the themes of the library, for the user to choose from
func Themes() []NamedTheme {
	pal := func(dark bool, bg, field, text, dim, control, border, accent uint32) Theme {
		t := LightTheme()
		if dark {
			t = DarkTheme()
		}
		t.Background, t.Field, t.Text, t.DimText = rgb(bg), rgb(field), rgb(text), rgb(dim)
		t.Control, t.Border, t.Track = rgb(control), rgb(border), rgb(border)
		t.ControlHover = mixed(t.Text, t.Control, 0.08)
		t.ControlPressed = mixed(t.Text, t.Control, 0.18)
		t.Popup = t.Control
		return t.WithAccent(rgb(accent))
	}
	return []NamedTheme{
		{"Light", LightTheme()},
		{"Dark", DarkTheme()},
		{"Paper", pal(false, 0xF4ECDD, 0xFBF6EC, 0x4A3F32, 0x77695A, 0xFBF6EC, 0xD5C7AE, 0x9A5B1E)},
		{"Solarized Light", pal(false, 0xEEE8D5, 0xFDF6E3, 0x073642, 0x5C7079, 0xFDF6E3, 0xCFC8B3, 0x2176B5)},
		{"Solarized Dark", pal(true, 0x002B36, 0x00222B, 0xE3DFCF, 0x8FA3A8, 0x073642, 0x28535F, 0x268BD2)},
		{"Nord", pal(true, 0x2E3440, 0x272C36, 0xECEFF4, 0xA9B4C6, 0x3B4252, 0x4C566A, 0x5E9BC4)},
		{"Dracula", pal(true, 0x282A36, 0x21222C, 0xF8F8F2, 0xA4ACC8, 0x343746, 0x4D5168, 0x9A72E0)},
		{"Gruvbox", pal(true, 0x282828, 0x1D2021, 0xEBDBB2, 0xB0A08C, 0x3C3836, 0x565049, 0xD07A1E)},
		{"High Contrast", HighContrastTheme(true)},
	}
}

// HighContrastTheme is for who sees little: black and white
func HighContrastTheme(dark bool) Theme {
	t := baseTheme()
	t.Dark = dark
	bg, fg, acc := rgb(0xFFFFFF), rgb(0x000000), rgb(0x0000C8)
	if dark {
		bg, fg, acc = fg, bg, rgb(0x1AEBFF)
	}
	t.Background, t.Field, t.Popup, t.Control = bg, bg, bg, bg
	t.Text, t.DimText, t.Border, t.ScrollBar = fg, fg, fg, fg
	t.ControlHover = mixed(fg, bg, 0.2)
	t.ControlPressed = mixed(fg, bg, 0.35)
	t.Track = mixed(fg, bg, 0.5)
	t.Tooltip, t.TooltipText = bg, fg
	t.Success, t.Warning, t.Danger = fg, fg, fg
	t.Selection.A = 130
	return t.WithAccent(acc)
}

// MarshalJSON writes the theme for a settings file: the colours as
// "#rrggbb" or "#rrggbbaa"
func (t Theme) MarshalJSON() ([]byte, error) {
	return json.Marshal(themeOut(reflect.ValueOf(t)))
}

// UnmarshalJSON reads what MarshalJSON wrote, or a part of it over the
// theme there is: {"Accent": "#e46f2f"}
func (t *Theme) UnmarshalJSON(data []byte) error {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	n := *t
	if err := themeIn(reflect.ValueOf(&n).Elem(), m); err != nil {
		return err
	}
	*t = n
	return nil
}

var (
	colorType = reflect.TypeOf(color.NRGBA{})
	themeType = reflect.TypeOf(Theme{})
)

func themeOut(v reflect.Value) any {
	switch {
	case v.Type() == colorType:
		c := v.Interface().(color.NRGBA)
		if c.A == 255 {
			return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
		}
		return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
	case v.Kind() == reflect.Struct:
		m := map[string]any{}
		for i := range v.NumField() {
			f := v.Field(i)
			// a zero of the theme itself may mean something (BlinkMs: no
			// blinking) and is read back over another theme; of a style it
			// is the theme's
			if f.IsZero() && f.Kind() != reflect.Bool && v.Type() != themeType {
				continue
			}
			m[v.Type().Field(i).Name] = themeOut(f)
		}
		return m
	case v.Kind() == reflect.Array:
		var s []any
		for i := range v.Len() {
			s = append(s, themeOut(v.Index(i)))
		}
		return s
	}
	return v.Interface()
}

func themeIn(v reflect.Value, x any) error {
	bad := func() error { return fmt.Errorf("ui: theme: %v is no %v", x, v.Type()) }
	switch {
	case v.Type() == colorType:
		s, ok := x.(string)
		if !ok {
			return bad()
		}
		col, err := ParseColor(s)
		if err != nil {
			return err
		}
		v.Set(reflect.ValueOf(col))
	case v.Kind() == reflect.Struct:
		m, ok := x.(map[string]any)
		if !ok {
			return bad()
		}
		for k, e := range m {
			f := v.FieldByName(k)
			if !f.IsValid() {
				continue // of another version
			}
			if err := themeIn(f, e); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
		}
	case v.Kind() == reflect.Array:
		s, ok := x.([]any)
		if !ok {
			return bad()
		}
		for i := range min(len(s), v.Len()) {
			if err := themeIn(v.Index(i), s[i]); err != nil {
				return err
			}
		}
	case v.Kind() == reflect.Bool:
		b, ok := x.(bool)
		if !ok {
			return bad()
		}
		v.SetBool(b)
	default:
		n, ok := x.(float64)
		if !ok {
			return bad()
		}
		switch {
		case v.CanInt():
			v.SetInt(int64(n))
		case v.CanUint():
			v.SetUint(uint64(max(n, 0)))
		case v.CanFloat():
			v.SetFloat(n)
		default:
			return bad()
		}
	}
	return nil
}

// ParseColor reads "#rgb", "#rrggbb" or "#rrggbbaa"
func ParseColor(s string) (color.NRGBA, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) == 6 {
		h += "ff"
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil || len(h) != 8 {
		return color.NRGBA{}, fmt.Errorf("ui: %q is no colour", s)
	}
	return color.NRGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
}

// rowPad is how much higher than a line a row of a list is
func (c *Ctx) rowPad() int {
	if p := c.theme.RowPad; p > 0 {
		return p
	}
	return 8
}

// Series is the colour of the series k of a chart: they differ from one
// another, for those who see colours badly too
func (t *Theme) Series(k int) color.NRGBA {
	if k < 0 {
		k = -k
	}
	if col := t.Palette[k%len(t.Palette)]; col != (color.NRGBA{}) {
		return col
	}
	return defaultPalette(t.Dark)[k%len(t.Palette)]
}
