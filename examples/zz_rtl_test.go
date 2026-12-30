package examples

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/randstev/vgoui/ui"
)

// Every example laid out right to left takes clicks, the wheel and keys
// without a panic; SHOTS=dir saves its pictures
func TestExamplesRTL(t *testing.T) {
	dir := os.Getenv("SHOTS")
	for _, a := range Apps {
		if a.Name == "scene" {
			continue // OpenGL
		}
		t.Run(a.Name, func(t *testing.T) {
			view := a.New()
			o := a.Options
			o.Dialogs = ui.DialogsInside
			tt := ui.NewTester(o, func(u *ui.Ctx) { u.SetRTL(true); view(u) })
			defer tt.Close()
			w, h := o.Width, o.Height
			for k := range 12 {
				x, y := w*(k+1)/14, h*((k*5)%11+1)/12
				tt.Move(x, y)
				tt.ClickAt(x, y)
				tt.Wheel(-2)
				tt.Key(ui.KeyRight, ui.Mods{})
			}
			tt.Key(ui.KeyEsc, ui.Mods{})
			tt.Settle()
			if dir != "" {
				tt.SavePNG(filepath.Join(dir, "rtl-"+a.Name+".png"))
			}
		})
	}
}
