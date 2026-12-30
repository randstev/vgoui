package examples

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/randstev/vgoui/internal/platform"
	"github.com/randstev/vgoui/ui"
)

// The pictures of the examples, as the drawing makes them: VGOUI_GOLDEN=write
// saves them to the folder VGOUI_GOLDEN_DIR, VGOUI_GOLDEN=check compares the
// drawing of now with them, pixel by pixel. A change of the rasterizer that
// should change nothing is checked so. Time is that of synctest: the same
// on every run.

type perfScene struct {
	app  string
	name string
	act  func(tt *ui.Tester) // after the first screen
}

func perfScenes() []perfScene {
	page := func(name string) func(tt *ui.Tester) {
		return func(tt *ui.Tester) {
			tt.Click(name)
			tt.Render()
			tt.Move(700, 400) // a tooltip, a crosshair
		}
	}
	hover := func(tt *ui.Tester) {
		tt.Move(640, 300)
		tt.Wheel(-3)
	}
	var out []perfScene
	for _, a := range []string{"showcase", "notes", "editor", "paint", "cad", "data", "chat", "logs", "kanban", "ide",
		"photos", "mail", "wizard", "tasks"} {
		act := hover
		if d := demos[a]; d != nil {
			act = func(tt *ui.Tester) { d(tt); tt.Render(); hover(tt) }
		}
		out = append(out, perfScene{a, a, act})
	}
	for _, p := range []string{"Bars", "Stock chart", "Treemaps", "Sankey", "Wind roses", "Calendar heat maps",
		"Marimekko and contours", "Dots", "Long history", "Timelines"} {
		out = append(out, perfScene{"charts", "charts " + p, page(p)})
	}
	return out
}

// perfShots runs the scene at the scale and theme: the first screen drawn
// whole, then after act the frame drawn by damage and the same drawn whole
func perfShots(sc perfScene, scale float64, dark bool, f func(first, inc, full *image.RGBA)) {
	a := Find(sc.app)
	platform.SetHeadlessScreen(1920, 1080, scale)
	defer platform.SetHeadlessScreen(1920, 1080, 1)
	o := a.Options
	o.Width, o.Height = 1280, 800
	o.SystemTheme = true
	o.Dialogs = ui.DialogsInside
	if dark {
		t := ui.NewTester(ui.Options{Width: 10, Height: 10}, func(u *ui.Ctx) {})
		t.SystemDark(true)
		t.Close()
	}
	tt := ui.NewTester(o, a.New())
	defer func() { // what goroutines leave is not left to the next bubble
		tt.Close()
		time.Sleep(time.Second)
		tt.Settle()
	}()
	if dark {
		defer tt.SystemDark(false)
	}
	tt.Settle()
	tt.Render()
	first := tt.Redraw()
	sc.act(tt)
	settle(tt, time.Second)
	inc := tt.Render()
	full := tt.Redraw()
	f(first, inc, full)
}

func TestPerfGolden(t *testing.T) {
	mode, dir := os.Getenv("VGOUI_GOLDEN"), os.Getenv("VGOUI_GOLDEN_DIR")
	if mode == "" || dir == "" {
		t.Skip("VGOUI_GOLDEN=write|check, VGOUI_GOLDEN_DIR")
	}
	for _, sc := range perfScenes() {
		for _, scale := range []float64{1, 2} {
			for _, dark := range []bool{false, true} {
				name := fmt.Sprintf("%s s%v d%v", sc.name, scale, dark)
				var shots [3]*image.RGBA
				synctest.Test(t, func(*testing.T) {
					perfShots(sc, scale, dark, func(first, inc, full *image.RGBA) { shots = [3]*image.RGBA{first, inc, full} })
				})
				if d, n := goldenDiff(shots[1], shots[2]); n > 0 {
					t.Errorf("%s: drawn by damage differs from whole: max %d, %d pixels", name, d, n)
				}
				goldenStep(t, mode, dir, name+" first", shots[0])
				goldenStep(t, mode, dir, name+" after", shots[1])
			}
		}
	}
}

// goldenStep writes the picture or compares it with the one written. A
// picture written already is not replaced: the pixels that differ from it
// are marked as unstable (a time shown, pictures loaded in any order), and
// not compared; so write a few times.
func goldenStep(t *testing.T, mode, dir, name string, img *image.RGBA) {
	file := filepath.Join(dir, name+".gz")
	old := goldenRead(file)
	if mode == "write" && old == nil {
		goldenWrite(t, file, img)
		return
	}
	if old == nil {
		t.Errorf("%s: no golden picture", name)
		return
	}
	mask := goldenRead(file + ".mask")
	if mode == "write" {
		if mask == nil {
			mask = image.NewRGBA(old.Rect)
		}
		n := 0
		for i := 0; i+3 < len(old.Pix); i += 4 {
			if [4]uint8(old.Pix[i:i+4]) != [4]uint8(img.Pix[i:i+4]) {
				mask.Pix[i], n = 255, n+1
			}
		}
		if n > 0 {
			t.Logf("%s: %d unstable pixels", name, n)
			goldenWrite(t, file+".mask", mask)
		}
		return
	}
	if mask != nil {
		img = cloneRGBA(img)
		for i := 0; i+3 < len(old.Pix); i += 4 {
			if mask.Pix[i] != 0 {
				copy(img.Pix[i:i+4], old.Pix[i:i+4])
			}
		}
	}
	d, n := goldenDiff(old, img)
	t.Logf("GOLDEN %-50s max %3d pixels %d", name, d, n)
	if n > 0 {
		t.Errorf("%s: max %d, %d pixels differ", name, d, n)
		if out := os.Getenv("VGOUI_GOLDEN_DIFF"); out != "" {
			saveDiff(filepath.Join(out, name+".png"), old, img)
		}
	}
}

func cloneRGBA(m *image.RGBA) *image.RGBA {
	c := *m
	c.Pix = bytes.Clone(m.Pix)
	return &c
}

func goldenWrite(t *testing.T, file string, img *image.RGBA) {
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	fmt.Fprintf(z, "%d %d\n", img.Rect.Dx(), img.Rect.Dy())
	z.Write(img.Pix)
	z.Close()
	if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func goldenRead(file string) *image.RGBA {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	var w, h int
	fmt.Fscanf(z, "%d %d\n", &w, &h)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if _, err := ioReadFull(z, img.Pix); err != nil {
		return nil
	}
	return img
}

func ioReadFull(r interface{ Read([]byte) (int, error) }, b []byte) (int, error) {
	n := 0
	for n < len(b) {
		k, err := r.Read(b[n:])
		n += k
		if err != nil {
			if n == len(b) {
				return n, nil
			}
			return n, err
		}
	}
	return n, nil
}

// goldenDiff is the largest difference of a channel and the number of
// pixels that differ
func goldenDiff(a, b *image.RGBA) (int, int) {
	if a.Rect.Size() != b.Rect.Size() {
		return 255, a.Rect.Dx() * a.Rect.Dy()
	}
	most, n := 0, 0
	for i := 0; i+3 < len(a.Pix); i += 4 {
		px := 0
		for k := range 4 {
			d := int(a.Pix[i+k]) - int(b.Pix[i+k])
			px = max(px, d, -d)
		}
		if px > 0 {
			n++
			most = max(most, px)
		}
	}
	return most, n
}

// saveDiff saves the old, the new and their difference enlarged 32 times,
// around the pixels that differ (up to 64 by 32 of them)
func saveDiff(file string, a, b *image.RGBA) {
	box := image.Rectangle{}
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	box = image.Rect(box.Min.X-4, box.Min.Y-4, box.Min.X+60, box.Min.Y+28).Intersect(a.Rect)
	const k = 12
	out := image.NewRGBA(image.Rect(0, 0, box.Dx()*k, box.Dy()*k*3))
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			ca, cb := a.RGBAAt(x, y), b.RGBAAt(x, y)
			d := func(p, q uint8) uint8 { return uint8(min(255, 32*max(int(p)-int(q), int(q)-int(p)))) }
			cd := color.RGBA{d(ca.R, cb.R), d(ca.G, cb.G), d(ca.B, cb.B), 255}
			for j := range k * k {
				px, py := (x-box.Min.X)*k+j%k, (y-box.Min.Y)*k+j/k
				out.SetRGBA(px, py, ca)
				out.SetRGBA(px, py+box.Dy()*k, cb)
				out.SetRGBA(px, py+2*box.Dy()*k, cd)
			}
		}
	}
	f, err := os.Create(file)
	if err == nil {
		png.Encode(f, out)
		f.Close()
	}
}

// --- Benchmarks of frames ----------------------------------------------------------

func benchApp(b *testing.B, name string, scale float64, act func(tt *ui.Tester), frame func(tt *ui.Tester)) {
	a := Find(name)
	platform.SetHeadlessScreen(1920, 1080, scale)
	defer platform.SetHeadlessScreen(1920, 1080, 1)
	o := a.Options
	o.Width, o.Height = 1280, 800
	o.Dialogs = ui.DialogsInside
	tt := ui.NewTester(o, a.New())
	defer tt.Close()
	tt.Settle()
	if act != nil {
		act(tt)
	}
	tt.Settle()
	tt.Render()
	b.ReportAllocs()
	b.ResetTimer()
	var paint time.Duration // of the library alone, without the tester's copy of the frame
	for b.Loop() {
		frame(tt)
		paint += tt.Ctx.Stats().Paint
	}
	b.ReportMetric(float64(paint.Nanoseconds())/float64(b.N), "paint-ns/op")
}

// full draws the whole window again
func full(tt *ui.Tester) { tt.Redraw() }

func BenchmarkFrames(b *testing.B) {
	type app struct {
		name string
		act  func(tt *ui.Tester)
		page string // of the charts
	}
	page := func(p string) func(tt *ui.Tester) { return func(tt *ui.Tester) { tt.Click(p); tt.Render() } }
	apps := []app{{"data", nil, ""}, {"kanban", nil, ""}, {"chat", demos["chat"], ""}, {"ide", nil, ""}, {"mail", demos["mail"], ""},
		{"photos", func(tt *ui.Tester) { settle(tt, 1500*time.Millisecond) }, ""},
		{"charts", page("Lines and areas"), "lines"}, {"charts", page("Stock chart"), "stock"}, {"charts", page("Treemaps"), "treemaps"},
		{"charts", page("Sankey"), "sankey"}, {"charts", page("Calendar heat maps"), "calendar"}, {"charts", page("Dots"), "dots"}}
	for _, a := range apps {
		name := a.name
		if a.page != "" {
			name += "-" + a.page
		}
		for _, scale := range []float64{1, 2} {
			b.Run(fmt.Sprintf("%s/full/s%v", name, scale), func(b *testing.B) { benchApp(b, a.name, scale, a.act, full) })
			// a small change: the pointer goes over the window and back
			b.Run(fmt.Sprintf("%s/hover/s%v", name, scale), func(b *testing.B) {
				k := 0
				benchApp(b, a.name, scale, a.act, func(tt *ui.Tester) {
					k++
					tt.Move(400+k%2*40, 300)
					tt.Paint()
				})
			})
		}
	}
}
