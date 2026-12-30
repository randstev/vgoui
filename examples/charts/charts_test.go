package charts

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randstev/vgoui/ui"
)

// TestPages shows every page at two sizes, light and dark, moves the
// pointer over it, turns the wheel; with SHOTS=dir the pictures are saved
// there to be looked at
func TestPages(t *testing.T) {
	dir := os.Getenv("SHOTS")
	only := os.Getenv("PAGE") // a part of a page's name: only those
	for _, pg := range sortedPages() {
		if only != "" && !strings.Contains(strings.ToLower(pg.name), strings.ToLower(only)) {
			continue
		}
		for _, size := range [][2]int{{1000, 640}, {520, 380}, {420, 320}} {
			for _, dark := range []bool{false, true} {
				name := fmt.Sprintf("%s-%dx%d", pg.name, size[0], size[1])
				if dark {
					name += "-dark"
				}
				t.Run(name, func(t *testing.T) {
					view := pg.new()
					tt := ui.NewTester(ui.Options{Width: size[0], Height: size[1]}, func(u *ui.Ctx) {
						if dark {
							u.SetTheme(ui.DarkTheme())
						}
						u.Weight(1).Col(func() { view(u) })
					})
					defer tt.Close()
					tt.Render()
					for _, f := range []float64{0.3, 0.5, 0.72} { // the pointer over it: the tooltips
						tt.Move(int(float64(size[0])*f), int(float64(size[1])*f))
					}
					if dir != "" {
						tt.SavePNG(filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".png"))
					}
					tt.Wheel(1)
					tt.Wheel(-1)
					tt.Move(0, 0)
					tt.Render()
				})
			}
		}
	}
}

// TestGallery opens the gallery and goes through its pages, by a click on
// each in the list
func TestGallery(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(ui.Options{Width: 1100, Height: 900}, a.view)
	defer tt.Close()
	for _, pg := range sortedPages() {
		if !tt.Click(pg.name) {
			t.Fatalf("no %q in the list\n%s", pg.name, tt.Dump())
		}
		tt.Render()
		if got := a.pages[a.sel].name; got != pg.name {
			t.Fatalf("a click on %q shows %q", pg.name, got)
		}
	}
}
