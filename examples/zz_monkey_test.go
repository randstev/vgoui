package examples

import (
	"image"
	"math/rand"
	"testing"

	"github.com/randstev/vgoui/ui"
)

// The monkey of TestMonkey in other places: windows squeezed to nothing,
// the zoom at its ends, dialogs inside the window, mnemonics, fingers
func TestMonkeyEdges(t *testing.T) {
	keys := []ui.Key{ui.KeyTab, ui.KeyEnter, ui.KeyEsc, ui.KeySpace, ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown,
		ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown, ui.KeyF10, ui.KeyF, ui.KeyE, ui.KeyV, ui.KeyH, ui.KeyEqual,
		ui.KeyMinus, ui.Key0}
	for i := range Apps {
		a := &Apps[i]
		if a.Name == "files" { // it works on the disk
			continue
		}
		t.Run(a.Name, func(t *testing.T) {
			rnd := rand.New(rand.NewSource(int64(7 * (i + 1))))
			opts := a.Options
			opts.Dialogs = ui.DialogsInside
			opts.Menus = ui.MenuInWindow
			tt := ui.NewTester(opts, a.New())
			defer func() { tt.Close() }()
			w, h := tt.Ctx.WindowSize()
			step, reopened := 0, 0
			defer func() { t.Logf("reopened %d times", reopened) }()
			defer func() {
				if e := recover(); e != nil {
					t.Errorf("step %d", step)
					panic(e)
				}
			}()
			for ; step < 400; step++ {
				x, y := rnd.Intn(max(w, 1)), rnd.Intn(max(h, 1))
				switch rnd.Intn(12) {
				case 0, 1, 2:
					tt.ClickAt(x, y)
				case 3:
					tt.RightClickAt(x, y)
				case 4:
					tt.Key(keys[rnd.Intn(len(keys))], ui.Mods{Alt: rnd.Intn(3) == 0, Shift: rnd.Intn(4) == 0})
				case 5:
					tt.Key(keys[rnd.Intn(len(keys))], ui.Mods{Ctrl: true})
				case 6: // squeezed, then back
					tt.Resize(rnd.Intn(60), rnd.Intn(60))
					tt.Render()
					tt.ClickAt(rnd.Intn(30), rnd.Intn(30))
					tt.Resize(w, h)
				case 7:
					w, h = 200+rnd.Intn(800), 150+rnd.Intn(600)
					tt.Resize(w, h)
				case 8:
					tt.Ctx.SetZoom([]float64{0, 0.5, 3, 100, -1}[rnd.Intn(5)])
					tt.Move(x, y)
				case 9:
					tt.Touch(image.Pt(x, y), image.Pt(x+30, y+10))
					tt.Touch()
				case 10:
					tt.Drag(x, y, rnd.Intn(max(w, 1)), rnd.Intn(max(h, 1)))
				case 11:
					tt.Tick()
					tt.Settle()
				}
				if step%5 == 0 {
					tt.Render()
				}
				select {
				case <-tt.Ctx.Done():
					reopened++
					tt = ui.NewTester(opts, a.New())
					w, h = tt.Ctx.WindowSize()
				default:
				}
			}
		})
	}
}
