package examples

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/randstev/vgoui/ui"
)

// The gallery shows a card for each example; the search and the sections
// choose; a click and Enter open
func TestLauncher(t *testing.T) {
	l := newLauncher()
	var opened []string
	l.open = func(a *App) { opened = append(opened, a.Name) }
	tt := ui.NewTester(ui.Options{Width: 1100, Height: 760}, l.view)
	defer tt.Close()
	shot := func(name string) {
		if d := os.Getenv("SHOTS"); d != "" {
			tt.SavePNG(filepath.Join(d, name+".png"))
		}
	}
	shot("launcher")
	for _, a := range Apps {
		if _, ok := sectionOf[a.Name]; !ok {
			t.Errorf("%s has no section", a.Name)
		}
	}
	if !tt.Has("Messenger") || !tt.Has("Mail") {
		t.Fatal(tt.Dump())
	}
	tt.Click("Mail") // the first of the apps
	if len(opened) != 1 || opened[0] != "mail" {
		t.Fatalf("opened %v", opened)
	}
	tt.Click("Graphics")
	if tt.Has("Messenger") || !tt.Has("Paint") {
		t.Fatal("the section did not choose")
	}
	shot("launcher-graphics")
	tt.Click("All")
	tt.Key(ui.KeyF, ui.Mods{Ctrl: true})
	tt.Type("kanban")
	if !tt.Has("Board") || tt.Has("Paint") {
		t.Fatal("the search did not choose")
	}
	tt.Key(ui.KeyTab, ui.Mods{})
	tt.Key(ui.KeyEnter, ui.Mods{})
	if opened[len(opened)-1] != "kanban" {
		t.Fatalf("Enter opened %v", opened)
	}
	tt.Resize(480, 600)
	tt.Ctx.SetTheme(ui.DarkTheme())
	tt.Click("search")
	tt.Key(ui.KeyA, ui.Mods{Ctrl: true})
	tt.Key(ui.KeyBackspace, ui.Mods{})
	shot("launcher-narrow-dark")
}

// The pictures of the cards are of their shape, whole, in the theme asked
func TestThumbnails(t *testing.T) {
	for i := range Apps {
		o := thumbOptions(&Apps[i])
		if d := o.Width*thumbH - o.Height*thumbW; d < -thumbW || d > thumbW || o.Height < Apps[i].Options.MinHeight {
			t.Errorf("%s: %dx%d", Apps[i].Name, o.Width, o.Height)
		}
	}
	light := Thumbnail(Find("chat"), false)
	dark := Thumbnail(Find("chat"), true)
	lum := func(img *image.RGBA) int {
		c := img.RGBAAt(img.Rect.Dx()-40, img.Rect.Dy()/2)
		return int(c.R) + int(c.G) + int(c.B)
	}
	if lum(dark) >= lum(light) || lum(dark) > 300 {
		t.Fatalf("the dark picture is not dark: %d, light %d", lum(dark), lum(light))
	}
}
