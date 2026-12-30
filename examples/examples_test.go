package examples

import (
	"bytes"
	"image"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/randstev/vgoui/ui"
)

// Each example opens, is drawn, takes a resize to its least size, the keys
// of the focus and clicks all over it
func TestAll(t *testing.T) {
	for i := range Apps {
		a := &Apps[i]
		t.Run(a.Name, func(t *testing.T) {
			if Find(a.Name) != a {
				t.Fatal("not found")
			}
			tt := ui.NewTester(a.Options, a.New())
			defer tt.Close()
			tt.Render()
			tt.Resize(max(a.Options.MinWidth, 200), max(a.Options.MinHeight, 150))
			tt.Render()
			for range 12 {
				tt.Key(ui.KeyTab, ui.Mods{})
			}
			tt.Move(50, 50)
			tt.Wheel(-2)
			tt.Tick()
			tt.Render()
			if err := Shot(a, filepath.Join(t.TempDir(), "a.png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Clicks, keys, letters and drags at random: nothing breaks, whatever is
// done. VGOUI_MONKEY=n does n steps in each example.
func TestMonkey(t *testing.T) {
	steps := 300
	if n, err := strconv.Atoi(os.Getenv("VGOUI_MONKEY")); err == nil {
		steps = n
	}
	keys := []ui.Key{ui.KeyTab, ui.KeyEnter, ui.KeyEsc, ui.KeySpace, ui.KeyBackspace, ui.KeyDelete, ui.KeyLeft,
		ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown, ui.KeyF10,
		ui.KeyA, ui.KeyC, ui.KeyV, ui.KeyX, ui.KeyZ, ui.KeyY, ui.KeyF, ui.KeyW, ui.KeyN}
	words := []string{"a", "l", "Hello", "10,20", "@5<30", "мир", "e\u0301", "👍🏽", "x x", "-1"}
	for i := range Apps {
		a := &Apps[i]
		if a.Name == "files" { // it works on the disk
			continue
		}
		t.Run(a.Name, func(t *testing.T) {
			rnd := rand.New(rand.NewSource(int64(len(a.Name)) + int64(steps)))
			tt := ui.NewTester(a.Options, a.New())
			defer func() { tt.Close() }()
			defer ui.SetTexts(ui.TextsFor("en")) // the wizard changes the words of all the windows
			w, h := tt.Ctx.WindowSize()
			step := 0
			defer func() {
				if e := recover(); e != nil {
					t.Errorf("step %d", step)
					panic(e)
				}
			}()
			for ; step < steps; step++ {
				x, y := rnd.Intn(w), rnd.Intn(h)
				switch rnd.Intn(16) {
				case 0, 1, 2, 3, 4:
					tt.ClickAt(x, y)
				case 5:
					tt.DoubleClickAt(x, y)
				case 6:
					tt.RightClickAt(x, y)
				case 7, 8:
					tt.Drag(x, y, rnd.Intn(w), rnd.Intn(h))
				case 9:
					tt.Move(x, y)
					tt.Wheel(rnd.Intn(7) - 3)
				case 10:
					tt.Type(words[rnd.Intn(len(words))])
				case 11, 12, 13:
					tt.Key(keys[rnd.Intn(len(keys))], ui.Mods{Ctrl: rnd.Intn(3) == 0, Shift: rnd.Intn(3) == 0})
				case 14:
					w, h = 150+rnd.Intn(900), 100+rnd.Intn(700)
					tt.Resize(w, h)
				case 15:
					tt.Tick()
					tt.Settle()
				}
				if step%4 == 0 {
					tt.Paint()
				}
				if step%10 == 0 { // what was drawn bit by bit is what is drawn at once
					if a, b := tt.Render(), tt.Redraw(); !bytes.Equal(a.Pix, b.Pix) && !differ(a, b).Empty() {
						t.Fatalf("step %d: the picture is not whole: %v, %v there, %v whole", step, differ(a, b),
							a.RGBAAt(differ(a, b).Min.X, differ(a, b).Min.Y), b.RGBAAt(differ(a, b).Min.X, differ(a, b).Min.Y))
					}
				}
				select {
				case <-tt.Ctx.Done(): // it closed its window
					tt = ui.NewTester(a.Options, a.New())
					w, h = tt.Ctx.WindowSize()
				default:
				}
			}
		})
	}
}

// differ is the box of the pixels that differ, by more than the rounding
// of a line cut at the edge of what is drawn
func differ(a, b *image.RGBA) (r image.Rectangle) {
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			if far(p.R, q.R) || far(p.G, q.G) || far(p.B, q.B) {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return
}

func far(a, b uint8) bool { return a > b && a-b > 2 || b > a && b-a > 2 }
