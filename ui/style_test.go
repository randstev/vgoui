package ui

import (
	"encoding/json"
	"image"
	"image/color"
	"testing"
)

func nearRGB(a color.RGBA, b color.NRGBA, d int) bool {
	abs := func(x int) int { return max(x, -x) }
	return abs(int(a.R)-int(b.R)) <= d && abs(int(a.G)-int(b.G)) <= d && abs(int(a.B)-int(b.B)) <= d
}

func centerOf(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }

func TestZoom(t *testing.T) {
	clicks := 0
	var name string
	tt := NewTester(Options{Width: 400, Height: 300, Zoom: 2}, func(u *Ctx) {
		u.ZoomKeys()
		if u.Button("OK") {
			clicks++
		}
		u.TextBox("name", &name)
	})
	defer tt.Close()
	if w, h := tt.Ctx.WindowSize(); w != 200 || h != 150 {
		t.Fatalf("size %dx%d", w, h)
	}
	r, _ := tt.Find("OK")
	img := tt.Render()
	if img.Rect.Dx() != 400 {
		t.Fatalf("picture %v", img.Rect)
	}
	// the button is twice as large in the picture: its face reaches its zoomed box
	p := image.Pt(r.Max.X*2-5, centerOf(r).Y*2+4)
	if !nearRGB(img.RGBAAt(p.X, p.Y), tt.Ctx.theme.Control, 8) {
		t.Errorf("at %v %v", p, img.RGBAAt(p.X, p.Y))
	}
	if !tt.Click("OK") || clicks != 1 {
		t.Fatal("no click", clicks)
	}
	tt.Click("name")
	tt.Type("ab")
	if name != "ab" {
		t.Fatal(name)
	}
	tt.ClearFocus()
	tt.Key(KeyMinus, Mods{Ctrl: true})
	if z := tt.Ctx.Zoom(); z != 1.75 {
		t.Fatal("zoom", z)
	}
	tt.Key(Key0, Mods{Ctrl: true})
	if w, _ := tt.Ctx.WindowSize(); tt.Ctx.Zoom() != 1 || w != 400 {
		t.Fatal("zoom", tt.Ctx.Zoom(), w)
	}
	if !tt.Click("OK") || clicks != 2 {
		t.Fatal("no click after zoom")
	}
	if img := tt.Render(); !sameImage(img, tt.Redraw()) {
		t.Fatal("the damage misses something after zoom")
	}
}

func sameImage(a, b *image.RGBA) bool {
	if a.Rect != b.Rect {
		return false
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}

// ClearFocus takes the focus, as a click elsewhere would
func (t *Tester) ClearFocus() { t.Ctx.setFocus(0); t.Ctx.pass() }

func TestLookAndThemed(t *testing.T) {
	red := rgb(0xD02020)
	dark := DarkTheme()
	th := LightTheme()
	th.Styles.Button.Radius = -1
	tt := NewTester(Options{Width: 400, Height: 300, Theme: &th}, func(u *Ctx) {
		u.Look(WidgetStyle{Fill: red, Text: rgb(0xFFFFFF), Height: 40}).Button("Delete")
		u.Button("Plain")
		u.Padding(8).Themed(dark, func() {
			u.Label("In the dark")
			u.Button("Dark")
		})
	})
	defer tt.Close()
	img := tt.Render()
	r, _ := tt.Find("Delete")
	if r.Dy() != 40 {
		t.Errorf("height %d", r.Dy())
	}
	if c := img.RGBAAt(r.Min.X+3, r.Min.Y+3); !nearRGB(c, red, 4) {
		t.Errorf("fill %v", c)
	}
	r, _ = tt.Find("Plain")
	if c := img.RGBAAt(r.Min.X, r.Min.Y); !nearRGB(c, th.Border, 2) { // square corners
		t.Errorf("corner %v", c)
	}
	r, _ = tt.Find("In the dark")
	if c := img.RGBAAt(r.Min.X-4, r.Min.Y); !nearRGB(c, dark.Background, 2) {
		t.Errorf("panel %v", c)
	}
	r, _ = tt.Find("Dark")
	if c := img.RGBAAt(r.Min.X+4, r.Min.Y+r.Dy()/2); !nearRGB(c, dark.Control, 6) {
		t.Errorf("dark button %v", c)
	}
	if tt.Ctx.theme != th {
		t.Fatal("the theme leaked")
	}
	tt.Move(centerOf(r).X, centerOf(r).Y) // hovering repaints exactly
	if !sameImage(tt.Render(), tt.Redraw()) {
		t.Fatal("damage")
	}
}

func TestDensity(t *testing.T) {
	h := func(th Theme) int {
		tt := NewTester(Options{Width: 300, Height: 200, Theme: &th}, func(u *Ctx) {
			u.Button("B")
			u.List("l", 3, new(int), func(i int) { u.Label("x") })
		})
		defer tt.Close()
		r, _ := tt.Find("B")
		return r.Dy()
	}
	c, n, w := h(LightTheme().WithDensity(DensityCompact)), h(LightTheme()), h(LightTheme().WithDensity(DensityTouch))
	if !(c < n && n < w) {
		t.Fatal(c, n, w)
	}
}

func TestThemeJSON(t *testing.T) {
	for _, nt := range Themes() {
		th := nt.Theme
		th.Styles.Menu.Fill = rgba(0x102030, 200)
		b, err := json.Marshal(th)
		if err != nil {
			t.Fatal(err)
		}
		var back Theme
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatal(nt.Name, err)
		}
		if back != th {
			t.Fatalf("%s: %s", nt.Name, b)
		}
	}
	th := LightTheme()
	if err := json.Unmarshal([]byte(`{"Accent": "#e46f2f", "FontSize": 15}`), &th); err != nil || th.Accent != rgb(0xE46F2F) || th.FontSize != 15 || th.Text != LightTheme().Text {
		t.Fatal(err, th.Accent)
	}
	if err := json.Unmarshal([]byte(`{"Accent": "red"}`), &th); err == nil {
		t.Fatal("no error")
	}
	if a := LightTheme().WithAccent(rgb(0xF2D000)); a.AccentText != rgb(0x1B1B1B) {
		t.Fatal("dark text on yellow")
	}
}
