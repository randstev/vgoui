package photos

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/randstev/vgoui/ui"
)

var at = time.Date(2025, 6, 30, 18, 0, 0, 0, time.UTC)

func tester(t *testing.T, w, h int) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(newLibrary(10000, at))
	tt := ui.NewTester(ui.Options{Width: w, Height: h, Dialogs: ui.DialogsInside}, a.view)
	t.Cleanup(tt.Close)
	return a, tt
}

// loaded waits for the pictures being loaded and shows them
func loaded(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	for range 400 {
		tt.Settle()
		_, _, w, l := a.thumbs.Stats()
		_, _, fw, fl := a.fulls.Stats()
		if w+l+fw+fl == 0 && !a.ed.running && !a.exp.running {
			tt.Settle()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the pictures did not load")
}

// shot saves a picture to $SHOTS, when it is set
func shot(t *testing.T, tt *ui.Tester, name string) {
	if d := os.Getenv("SHOTS"); d != "" {
		if err := tt.SavePNG(filepath.Join(d, name+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestShots(t *testing.T) {
	a, tt := tester(t, 1200, 800)
	loaded(t, tt, a)
	shot(t, tt, "grid")
}

// cellAt is the middle of the grid's cell i as shown
func cellAt(t *testing.T, tt *ui.Tester, a *app, i int) (int, int) {
	t.Helper()
	a.grid.ScrollTo(i)
	tt.Ctx.Wake()
	tt.Settle()
	r, ok := tt.GridCell("grid", i)
	if !ok {
		t.Fatalf("cell %d not shown\n%s", i, tt.Dump())
	}
	return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2
}

func TestFlows(t *testing.T) {
	a, tt := tester(t, 1200, 800)
	loaded(t, tt, a)
	// a click selects, Shift a range, Ctrl one more
	x, y := cellAt(t, tt, a, 2)
	tt.ClickAt(x, y)
	tt.Hold(ui.Mods{Shift: true})
	tt.ClickAt(cellAt(t, tt, a, 5))
	tt.Hold(ui.Mods{Ctrl: true})
	tt.ClickAt(cellAt(t, tt, a, 9))
	tt.Hold(ui.Mods{})
	if n := a.grid.SelectedCount(); n != 5 {
		t.Fatalf("selected %d: %v", n, a.grid.Selection())
	}
	shot(t, tt, "selected")
	// dragged to an album
	before := len(a.lib.albums[3].ids)
	x, y = cellAt(t, tt, a, 9)
	r, _ := tt.Find("To sort")
	tt.Drag(x, y, r.Min.X+5, (r.Min.Y+r.Max.Y)/2)
	if got := len(a.lib.albums[3].ids); got != before+5 {
		t.Fatalf("album has %d, want %d", got, before+5)
	}
	// the keys: Enter opens the viewer
	tt.Key(ui.KeyEnter, ui.Mods{})
	if a.mode != modeViewer {
		t.Fatal("no viewer")
	}
	loaded(t, tt, a)
	shot(t, tt, "viewer")
	tt.Move(500, 400)
	tt.Wheel(3)
	if a.iv.Fitted() || a.iv.Percent() < 10 {
		t.Fatalf("not zoomed: %v", a.iv.Percent())
	}
	tt.Drag(500, 400, 400, 300)
	shot(t, tt, "viewer-zoomed")
	cur := a.cur
	tt.Key(ui.KeyRight, ui.Mods{})
	if a.cur != cur+1 || !a.iv.Fitted() {
		t.Fatalf("next: %d", a.cur)
	}
	tt.Key(ui.KeyF, ui.Mods{})
	loaded(t, tt, a)
	shot(t, tt, "fullscreen")
	tt.Key(ui.KeyEsc, ui.Mods{})
	tt.Key(ui.KeyE, ui.Mods{})
	if a.mode != modeEdit {
		t.Fatal("no editor")
	}
	loaded(t, tt, a)
	ed := &a.ed
	ed.e.exposure, ed.e.saturation, ed.e.temperature = 0.6, 0.5, 0.6
	ed.dirty = true
	tt.Ctx.Wake()
	loaded(t, tt, a)
	if ed.made == 0 || ed.preview == nil {
		t.Fatal("no preview")
	}
	tt.Click("Crop")
	loaded(t, tt, a)
	// the corner at the top left, inwards
	x0, y0 := ed.view.ToView(0, 0)
	r, _ = tt.Find("edit-view")
	tt.Drag(r.Min.X+int(x0)+4, r.Min.Y+int(y0)+4, r.Min.X+int(x0)+150, r.Min.Y+int(y0)+100)
	if ed.e.crop[0] <= 0.05 || ed.e.crop[1] <= 0.05 {
		t.Fatalf("crop: %v", ed.e.crop)
	}
	shot(t, tt, "crop")
	p := ed.p
	ver := p.ver
	tt.Click("Done")
	if p.ver != ver+1 || !p.edit.cropped {
		t.Fatalf("not kept: %v", p.edit)
	}
	tt.Key(ui.KeyEsc, ui.Mods{})
	if a.mode != modeGrid {
		t.Fatal("not back")
	}
	// export the selection
	a.exp.folder = t.TempDir()
	a.exp.size = 2
	tt.Key(ui.KeyE, ui.Mods{Ctrl: true})
	shot(t, tt, "export")
	tt.Key(ui.KeyEnter, ui.Mods{})
	loaded(t, tt, a)
	files, _ := os.ReadDir(a.exp.folder)
	if len(files) != len(a.selected()) || a.exp.err != nil {
		t.Fatalf("exported %d of %d: %v", len(files), len(a.selected()), a.exp.err)
	}
}

func TestLightNarrow(t *testing.T) {
	a, tt := tester(t, 640, 560)
	a.dark = false
	tt.Ctx.Wake()
	loaded(t, tt, a)
	shot(t, tt, "light-narrow")
	tt.Click("Sidebar")
	if a.pane != 1 || !tt.Has("Cape Town") {
		t.Fatal("no sidebar")
	}
	tt.Click("Favourites")
	if a.pane != 0 || a.src.kind != srcFav || len(a.shown) == 0 {
		t.Fatalf("favourites: pane %d, %d shown", a.pane, len(a.shown))
	}
	loaded(t, tt, a)
	shot(t, tt, "light-narrow-fav")
	tt.Click("Info (I)")
	loaded(t, tt, a)
	shot(t, tt, "light-narrow-info")
	tt.Click("Info (I)")
	tt.Key(ui.KeyEnter, ui.Mods{})
	tt.Key(ui.KeyE, ui.Mods{})
	loaded(t, tt, a)
	shot(t, tt, "light-narrow-edit")
	tt.Key(ui.KeyEsc, ui.Mods{})
	tt.Key(ui.KeyEsc, ui.Mods{})
	tt.Resize(1000, 700)
	a.size = 220
	tt.Ctx.Wake()
	loaded(t, tt, a)
	shot(t, tt, "light")
}

// Scrolled through all ten thousand: a pass stays quick and the memory
// of the thumbnails within the cache's budget
func TestScrollAll(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	a, tt := tester(t, 1200, 800)
	loaded(t, tt, a)
	x, y := cellAt(t, tt, a, 0)
	tt.ClickAt(x, y)
	var worst, sum, paint time.Duration
	n := 0
	for a.grid.Cursor < len(a.shown)-1 {
		t0 := time.Now()
		tt.Key(ui.KeyPageDown, ui.Mods{})
		tt.Paint()
		d := time.Since(t0)
		paint = max(paint, tt.Ctx.Stats().Paint)
		sum += d
		worst = max(worst, d)
		n++
		if n%10 == 0 {
			loaded(t, tt, a)
		}
	}
	loaded(t, tt, a)
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	kept, bytes, _, _ := a.thumbs.Stats()
	st := tt.Ctx.Stats()
	t.Logf("%d pages: a key and a paint %v on average, %v at most (paint %v at most; the last: view %v, layout %v, %d nodes); %d thumbnails kept, %.1f MB; heap %.1f MB",
		n, sum/time.Duration(n), worst, paint, st.View, st.Layout, st.Nodes, kept, float64(bytes)/(1<<20), float64(ms.HeapAlloc)/(1<<20))
	if bytes > 96<<20 {
		t.Fatalf("the cache holds %d bytes", bytes)
	}
	if ms.HeapAlloc > 400<<20 {
		t.Fatalf("the heap is %d MB", ms.HeapAlloc>>20)
	}
	shot(t, tt, "end")
}
