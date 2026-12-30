package examples

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"time"

	"github.com/randstev/vgoui/ui"
)

// thumbSize is the shape of the pictures of the gallery's cards
const thumbW, thumbH = 16, 10

// demos make an example show what it is about before its picture is taken:
// a chat opened, a mail read
var demos = map[string]func(tt *ui.Tester){
	"hello": func(tt *ui.Tester) {
		tt.Click("name")
		tt.Type("World")
		tt.Click("Greet")
	},
	"chat": func(tt *ui.Tester) { tt.Click("Design team") },
	"mail": func(tt *ui.Tester) {
		if r, ok := tt.Find("Inbox"); ok { // the first mail of the list, right of the folders
			w, _ := tt.Ctx.WindowSize()
			tt.ClickAt(r.Max.X+(w-r.Max.X)/5, r.Min.Y+70)
		}
	},
	"photos": func(tt *ui.Tester) { settle(tt, 1500*time.Millisecond) },
	"paint": func(tt *ui.Tester) { // a little landscape
		pic, ok := tt.Find("picture")
		if !ok {
			return
		}
		cx, cy := (pic.Min.X+pic.Max.X)/2, (pic.Min.Y+pic.Max.Y)/2
		colour := func(k int) { tt.Click(fmt.Sprintf("colour%d", k)) }
		shape := func(key ui.Key, k, x0, y0, x1, y1 int) {
			tt.Key(key, ui.Mods{})
			colour(k)
			tt.Drag(cx+x0, cy+y0, cx+x1, cy+y1)
		}
		tt.Click("Filled shapes")
		shape(ui.KeyR, 10, -400, -300, 400, 60) // the sky
		shape(ui.KeyR, 8, -400, 60, 400, 300)   // the grass
		shape(ui.KeyO, 7, 170, -240, 290, -120) // the sun
		shape(ui.KeyR, 15, -250, -60, -40, 120) // a house
		shape(ui.KeyR, 5, -170, 20, -110, 120)  // its door
		shape(ui.KeyO, 9, 60, -20, 220, 140)    // a bush
		tt.Click("Filled shapes")
		tt.Key(ui.KeyL, ui.Mods{})
		colour(5)
		tt.Drag(cx-270, cy-60, cx-145, cy-170) // the roof
		tt.Drag(cx-145, cy-170, cx-20, cy-60)
		tt.Key(ui.KeyP, ui.Mods{})
		colour(0)
		for k := range 3 { // birds
			x, y := cx-60+k*70, cy-200+k*18
			tt.Drag(x, y, x+15, y+10)
			tt.Drag(x+15, y+10, x+30, y)
		}
	},
}

// settle runs what goroutines left for the window, for a while: pictures
// loaded in the background
func settle(tt *ui.Tester, d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); {
		tt.Settle()
		time.Sleep(20 * time.Millisecond)
	}
	tt.Settle()
}

// thumbOptions are the example's options for its picture: a window of the
// cards' shape, as wide as the example's own, in the theme asked
func thumbOptions(a *App) ui.Options {
	o := a.Options
	w := max(o.Width, o.MinWidth, 320)
	h := w * thumbH / thumbW
	if h < o.MinHeight { // too low for it: wider instead
		h = o.MinHeight
		w = h * thumbW / thumbH
	}
	o.Width, o.Height = w, h
	o.SystemTheme = true
	o.Dialogs = ui.DialogsInside
	return o
}

// Thumbnail is a picture of the example for the gallery: in a window of
// the cards' shape, light or dark, showing what it is about
func Thumbnail(a *App, dark bool) *image.RGBA {
	if dark { // the desktop's theme, as the examples ask it, before they start
		t := ui.NewTester(ui.Options{Width: 10, Height: 10}, func(u *ui.Ctx) {})
		t.SystemDark(true)
		t.Close()
	}
	tt := ui.NewTester(thumbOptions(a), a.New())
	defer tt.Close()
	if dark {
		defer tt.SystemDark(false) // as it was, for what comes next in this program
	}
	if d := demos[a.Name]; d != nil {
		d(tt)
	}
	tt.Settle()
	return tt.Render()
}

// SaveThumbnail saves the picture of the example of the name for the
// gallery to a PNG file (go run . -thumb file name [-dark])
func SaveThumbnail(file, name string, dark bool) error {
	a := Find(name)
	if a == nil {
		return fmt.Errorf("unknown example %q", name)
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	if err := png.Encode(f, Thumbnail(a, dark)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
