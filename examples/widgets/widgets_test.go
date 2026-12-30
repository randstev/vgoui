package widgets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randstev/vgoui/ui"
)

// The window in the light, in the dark, right to left, narrow and
// disabled: it lays out, takes input and is told to readers. SHOTS=dir
// saves the pictures.
func TestWidgetsShots(t *testing.T) {
	dir := os.Getenv("SHOTS")
	for _, c := range []struct {
		name          string
		w, h          int
		dark, rtl, of bool
	}{
		{"light", 720, 640, false, false, false},
		{"dark", 720, 640, true, false, false},
		{"rtl", 720, 640, false, true, false},
		{"narrow", 380, 640, false, false, false},
		{"disabled", 720, 640, true, false, true},
		{"search", 720, 640, false, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			view := New()
			tt := ui.NewTester(ui.Options{Width: c.w, Height: c.h}, view)
			defer tt.Close()
			if c.dark {
				tt.Click("Dark")
			}
			if c.rtl {
				tt.Click("Right to left")
			}
			if c.of {
				tt.Click("Disabled")
			}
			tt.Key(ui.KeyTab, ui.Mods{}) // the first knob has the focus, ringed
			for range 3 {
				tt.Key(ui.KeyTab, ui.Mods{})
			}
			if r, ok := tt.Find("visits"); ok { // the pointer on the sparkline
				tt.Move(r.Min.X+r.Dx()/3, r.Min.Y+r.Dy()/2)
			}
			if c.name == "search" { // the frame lit, the button to clear
				tt.Click("text")
				tt.Type("bl")
			}
			if !c.of {
				if !tt.Has("Wi-Fi") || !tt.Has("Blue") {
					t.Fatal(tt.Dump())
				}
			}
			acc := tt.AccessTree()
			for _, want := range []string{`slider "Volume" value="40"`, `slider "Balance"`, `spinner "Guests"`, `progressbar "Upload"`,
				`checkbox "Wi-Fi" checked`, `listitem "Blue" selected`, `edit "Find a colour"`} {
				if !strings.Contains(acc, want) {
					t.Errorf("no %s in\n%s", want, acc)
				}
			}
			if dir != "" {
				if err := tt.SavePNG(filepath.Join(dir, "widgets-"+c.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// The values follow what is done to the widgets, and the labels beside
// them show it at once
func TestWidgetsValues(t *testing.T) {
	tt := ui.NewTester(ui.Options{Width: 720, Height: 640}, New())
	defer tt.Close()
	tt.Click("volume")
	tt.Key(ui.KeyUp, ui.Mods{})
	tt.Key(ui.KeyUp, ui.Mods{})
	if !tt.Has("42 %, balance +0.0") {
		t.Fatal(tt.Dump())
	}
	tt.Click("Bluetooth")
	if !tt.Has("Wi-Fi, Bluetooth, Location") {
		t.Fatal(tt.Dump())
	}
	tt.Click("Pink")
	if !tt.Has("Pink") {
		t.Fatal(tt.Dump())
	}
	tt.Click("guests")
	tt.Key(ui.KeyEnd, ui.Mods{})
	if !tt.Has("12") {
		t.Fatal(tt.Dump())
	}
	tt.Click("text") // the field of the search
	tt.Type("gre")
	if !strings.Contains(tt.AccessTree(), `listitem "Green" selected`) || !tt.Has("Clear") {
		t.Fatal(tt.Dump())
	}
	tt.Click("Clear")
	if tt.Has("Clear") {
		t.Fatal(tt.Dump())
	}
}
