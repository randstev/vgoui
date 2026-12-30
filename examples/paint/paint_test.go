package paint

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/randstev/vgoui/ui"
)

func open(t *testing.T) (*app, *ui.Tester, func(x, y int) (int, int)) {
	a := newApp()
	a.setImage(blank(200, 150, a.bg))
	tt := ui.NewTester(ui.Options{Width: 1000, Height: 700}, a.view)
	t.Cleanup(tt.Close)
	r, ok := tt.Find("picture")
	if !ok {
		t.Fatal("no canvas")
	}
	tt.Render()
	return a, tt, func(x, y int) (int, int) {
		return r.Min.X + int(a.ox+(float64(x)+0.5)*a.zoom), r.Min.Y + int(a.oy+(float64(y)+0.5)*a.zoom)
	}
}

func shot(tt *ui.Tester, name string) {
	if dir := os.Getenv("VGOUI_SHOTS"); dir != "" {
		tt.SavePNG(filepath.Join(dir, name+".png"))
	}
}

func dark(a *app, x, y int) bool { return a.img.RGBAAt(x, y).R < 100 }

func TestPenAndUndo(t *testing.T) {
	a, tt, at := open(t)
	x0, y0 := at(20, 20)
	x1, y1 := at(80, 60)
	tt.Drag(x0, y0, x1, y1)
	if !dark(a, 50, 40) || dark(a, 50, 60) {
		t.Fatal("no line")
	}
	img := tt.Render()
	mx, my := at(50, 40)
	if c := img.RGBAAt(mx, my); c.R > 100 {
		t.Fatalf("the line is not on the screen: %v", c)
	}
	tt.Key(ui.KeyZ, ui.Mods{Ctrl: true})
	if dark(a, 50, 40) || a.modified() {
		t.Fatal("not undone")
	}
	if c := tt.Render().RGBAAt(mx, my); c.R < 200 {
		t.Fatalf("the screen still shows it: %v", c)
	}
	tt.Key(ui.KeyY, ui.Mods{Ctrl: true})
	if !dark(a, 50, 40) {
		t.Fatal("not redone")
	}
}

func TestShapesAndFill(t *testing.T) {
	a, tt, at := open(t)
	tt.Click("Rectangle (R)")
	x0, y0 := at(20, 20)
	x1, y1 := at(120, 100)
	tt.Drag(x0, y0, x1, y1)
	if !dark(a, 21, 50) || dark(a, 60, 60) {
		t.Fatal("no frame")
	}
	tt.Key(ui.KeyF, ui.Mods{})
	a.fg = color.NRGBA{200, 0, 0, 255}
	tt.ClickAt(at(60, 60))
	if c := a.img.RGBAAt(60, 60); c.R != 200 || c.G != 0 {
		t.Fatalf("inside: %v", c)
	}
	if c := a.img.RGBAAt(5, 5); c.R != 255 || c.G != 255 {
		t.Fatalf("outside: %v", c)
	}
	tt.Key(ui.KeyO, ui.Mods{})
	a.filled = true
	tt.Drag(x0, y0, x1, y1)
	shot(tt, "paint")
	tt.Key(ui.KeyI, ui.Mods{})
	tt.ClickAt(at(5, 5))
	if a.fg != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("picked %v", a.fg)
	}
}

func TestSelection(t *testing.T) {
	a, tt, at := open(t)
	a.begin()
	a.img.SetRGBA(30, 30, color.RGBA{0, 0, 0, 255})
	a.changed(image.Rect(30, 30, 31, 31))
	a.commit()
	tt.Key(ui.KeyS, ui.Mods{})
	x0, y0 := at(20, 20)
	x1, y1 := at(40, 40)
	tt.Drag(x0, y0, x1, y1)
	if a.sel.Dx() < 19 {
		t.Fatalf("selected %v", a.sel)
	}
	x2, y2 := at(130, 30)
	x3, y3 := at(30, 30)
	tt.Drag(x3, y3, x2, y2)
	tt.Key(ui.KeyEsc, ui.Mods{})
	if dark(a, 30, 30) || !dark(a, 130, 30) {
		t.Fatal("not moved")
	}
	tt.Key(ui.KeyZ, ui.Mods{Ctrl: true})
	if !dark(a, 30, 30) || dark(a, 130, 30) {
		t.Fatal("the move is not undone")
	}
	// copy and paste
	tt.Drag(x0, y0, x1, y1)
	tt.Key(ui.KeyC, ui.Mods{Ctrl: true})
	tt.Key(ui.KeyV, ui.Mods{Ctrl: true})
	tt.Key(ui.KeyEsc, ui.Mods{})
	if !dark(a, 10, 10) {
		t.Error("not pasted into the corner")
	}
}

func TestEffectsAndFiles(t *testing.T) {
	a, tt, _ := open(t)
	a.img.SetRGBA(0, 0, color.RGBA{0, 0, 0, 255})
	a.whole(flipH)
	if !dark(a, 199, 0) {
		t.Error("flip")
	}
	a.whole(rotate)
	if a.img.Rect.Dx() != 150 || !dark(a, 149, 199) {
		t.Error("rotate")
	}
	a.whole(invert)
	a.whole(grey)
	a.whole(blur)
	for range 5 {
		a.undoStep()
	}
	if a.img.Rect.Dx() != 200 || !dark(a, 0, 0) {
		t.Error("not undone to the start")
	}
	name := filepath.Join(t.TempDir(), "x.png")
	if err := a.saveTo(name); err != nil {
		t.Fatal(err)
	}
	if a.modified() {
		t.Error("modified after saving")
	}
	a.setImage(blank(10, 10, a.bg))
	if err := a.load(name); err != nil || a.img.Rect.Dx() != 200 || !dark(a, 0, 0) {
		t.Error("not read back", err)
	}
	if a.load("nothing") == nil {
		t.Error("no error")
	}
	tt.Key(ui.KeyN, ui.Mods{Ctrl: true})
	if !tt.Has("Create") {
		t.Fatal("no dialog")
	}
	tt.Click("Create")
	if a.img.Rect.Dx() != 800 || tt.Has("Create") {
		t.Error("no new picture")
	}
	tt.Render()
}

func TestZoom(t *testing.T) {
	a, tt, at := open(t)
	x, y := at(100, 75)
	tt.Move(x, y)
	mx, my := a.mx, a.my
	tt.Wheel(5)
	if a.zoom < 2 || a.mx < mx-0.6 || a.mx > mx+0.6 || a.my < my-0.6 || a.my > my+0.6 {
		t.Fatalf("zoom %v, the pointer moved from %v,%v to %v,%v", a.zoom, mx, my, a.mx, a.my)
	}
	tt.Render()
}

// a stroke on a large picture costs what it touches
func BenchmarkStroke(b *testing.B) {
	a := newApp()
	a.setImage(blank(4000, 3000, a.bg))
	tt := ui.NewTester(ui.Options{Width: 1600, Height: 1000}, a.view)
	defer tt.Close()
	tt.Render()
	tt.Press(600, 400)
	k := 0
	for b.Loop() {
		k++
		tt.Move(600+k%300, 400+k%200)
		tt.Render()
	}
}
