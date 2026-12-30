package showcase

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/randstev/vgoui/ui"
)

// TestPages goes through the pages; VGOUI_SHOTS=dir saves their pictures
func TestPages(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(ui.Options{Width: 720, Height: 520}, a.view)
	defer tt.Close()
	shot := func(name string) {
		img := tt.Render()
		if dir := os.Getenv("VGOUI_SHOTS"); dir != "" {
			f, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
	shot("page-widgets")
	tt.Click("List")
	tt.Click("filter")
	tt.Type("echo")
	if len(a.visible) != 10000 {
		t.Fatalf("filtered %d rows", len(a.visible))
	}
	tt.Click("Row 000014  echo")
	if a.sel != 1 {
		t.Fatalf("sel = %d", a.sel)
	}
	shot("page-list")
	tt.Click("Split")
	tt.Click("Scrolled line 2")
	tt.Wheel(-3)
	shot("page-split")
	tt.Click("Widgets")
	tt.Click("theme")
	tt.Click("Dark")
	if !tt.Ctx.Theme().Dark {
		t.Fatal("theme not dark")
	}
	shot("page-dark")
	tt.Click("Controls")
	tt.Click("Pressed")
	tt.Click("Week")
	tt.Click("city")
	tt.Type("pr")
	if !tt.Has("Prague") || a.more.view != 1 {
		t.Fatal(tt.Dump())
	}
	shot("page-controls")
	tt.Key(ui.KeyEsc, ui.Mods{})
	tt.Click("Layout")
	from, _ := tt.Find("green")
	to, _ := tt.Find("The box: []")
	tt.Drag(from.Min.X+5, from.Min.Y+5, to.Min.X+5, to.Min.Y+5)
	if len(a.more.bin) != 1 || a.more.bin[0] != "green" {
		t.Fatal(a.more.bin)
	}
	tt.Click("A popover")
	shot("page-layout")
	if !tt.Has("Any widgets can be here") {
		t.Fatal("no popover")
	}
}
