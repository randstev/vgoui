package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"
)

// cellBox is the box of the grid's cell i as shown, or fails
func cellBox(t *testing.T, tt *Tester, i int) image.Rectangle {
	t.Helper()
	r, ok := tt.Find(fmt.Sprintf("c%d", i))
	if !ok {
		t.Fatalf("no cell %d in\n%s", i, tt.Dump())
	}
	return r
}

func mid(r image.Rectangle) (int, int) { return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2 }

func TestGridViewRecordsVisible(t *testing.T) {
	g := Grid{CellW: 100, CellH: 100, Multi: true, Lasso: true}
	recorded := 0
	var res GridResult
	tt := NewTester(Options{Width: 440, Height: 300}, func(u *Ctx) {
		recorded = 0
		res = u.GridView("grid", &g, 10000, func(i int) {
			recorded++
			u.Labelf("c%d", i)
		})
	})
	defer tt.Close()
	if recorded == 0 || recorded > 40 {
		t.Fatalf("recorded %d cells", recorded)
	}
	if res.First != 0 || res.Last != recorded {
		t.Fatalf("shown %d..%d of %d", res.First, res.Last, recorded)
	}
	// a click selects one; Ctrl adds; Shift a range
	tt.ClickAt(mid(cellBox(t, tt, 1)))
	if !g.IsSelected(1) || g.SelectedCount() != 1 || g.Cursor != 1 {
		t.Fatalf("click: %v cursor %d", g.Selection(), g.Cursor)
	}
	tt.Hold(Mods{Ctrl: true})
	tt.ClickAt(mid(cellBox(t, tt, 3)))
	tt.Hold(Mods{Shift: true})
	tt.ClickAt(mid(cellBox(t, tt, 5)))
	tt.Hold(Mods{})
	if got := fmt.Sprint(g.Selection()); got != "[3 4 5]" {
		t.Fatalf("shift: %s", got)
	}
	// the keys: down a row, Shift+Right
	tt.Key(KeyDown, Mods{})
	if g.Cursor <= 6 || g.SelectedCount() != 1 {
		t.Fatalf("down: cursor %d %v", g.Cursor, g.Selection())
	}
	c0 := g.Cursor
	tt.Key(KeyRight, Mods{Shift: true})
	if g.Cursor != c0+1 || g.SelectedCount() != 2 {
		t.Fatalf("shift+right: %d %v", g.Cursor, g.Selection())
	}
	tt.Key(KeyA, Mods{Ctrl: true})
	if g.SelectedCount() != 10000 {
		t.Fatalf("ctrl+a: %d", g.SelectedCount())
	}
	tt.Key(KeyEsc, Mods{})
	if g.SelectedCount() != 0 {
		t.Fatal("esc")
	}
	// End scrolls to the last
	tt.Key(KeyEnd, Mods{})
	if g.Cursor != 9999 || !tt.Has("c9999") || tt.Has("c0") {
		t.Fatalf("end: %d\n%s", g.Cursor, tt.Dump())
	}
	tt.Key(KeyHome, Mods{})
	if !tt.Has("c0") {
		t.Fatal("home")
	}
	// a lasso from the gap between two rows, across cells
	a, b := cellBox(t, tt, 0), cellBox(t, tt, 5)
	tt.Drag(a.Min.X+10, a.Max.Y+2, b.Max.X-10, b.Max.Y-10)
	if got := fmt.Sprint(g.Selection()); got != "[3 4 5]" {
		t.Fatalf("lasso: %s", got)
	}
	// with Ctrl it adds to what is selected
	tt.Hold(Mods{Ctrl: true})
	tt.Drag(a.Min.X+10, a.Min.Y+2, a.Min.X+20, a.Min.Y+20)
	tt.Hold(Mods{})
	if got := fmt.Sprint(g.Selection()); got != "[0 3 4 5]" {
		t.Fatalf("lasso with ctrl: %s", got)
	}
	// a double click activates
	tt.DoubleClickAt(mid(cellBox(t, tt, 2)))
	if g.Cursor != 2 {
		t.Fatalf("double click: %d", g.Cursor)
	}
}

func TestGridSectionsSticky(t *testing.T) {
	g := Grid{CellW: 80, CellH: 80, Multi: true}
	secs := []int{7, 3, 12, 30, 5}
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.GridSections("grid", &g, secs, func(s int) {
			u.Labelf("day %d", s)
		}, func(i int) { u.Labelf("c%d", i) })
	})
	defer tt.Close()
	h0, ok := tt.Find("day 0")
	if !ok {
		t.Fatal(tt.Dump())
	}
	// the first cell of section 1 is below its header
	h1, _ := tt.Find("day 1")
	if c := cellBox(t, tt, 7); c.Min.Y < h1.Max.Y {
		t.Fatalf("cell 7 %v over its header %v", c, h1)
	}
	// scrolled: the header of the section at the top stays at the top
	tt.Move(200, 200)
	for range 6 {
		tt.Wheel(-1)
	}
	var top string
	for _, l := range strings.Split(tt.Dump(), "\n") {
		if strings.Contains(l, "\"day ") {
			top = l
			break
		}
	}
	if !strings.Contains(top, fmt.Sprintf(",%d ", h0.Min.Y)) {
		t.Fatalf("no header pinned at %d: %s\n%s", h0.Min.Y, top, tt.Dump())
	}
	// down from the last row of a section goes into the next
	g.ScrollTo(0)
	tt.Ctx.Wake()
	tt.Settle()
	tt.ClickAt(mid(cellBox(t, tt, 0))) // the focus
	g.SelectOnly(5)
	g.ScrollTo(5)
	tt.Ctx.Wake()
	tt.Settle()
	tt.Key(KeyDown, Mods{})
	if g.Cursor < 7 || g.Cursor > 9 {
		t.Fatalf("down into the next section: %d", g.Cursor)
	}
}

func TestGridZoomAndDrag(t *testing.T) {
	g := Grid{CellW: 100, CellH: 100, Multi: true, Lasso: true, ZoomMin: 50, ZoomMax: 300}
	var dropped any
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) {
		u.Weight(1).Row(func() {
			u.Size(80, 0).Label("album")
			if p, ok := u.DropTarget(); ok {
				dropped = p
			}
			u.GridView("grid", &g, 500, func(i int) { u.Labelf("c%d", i) })
			u.DragSource(g.Selection(), "photos")
		})
	})
	defer tt.Close()
	w0 := cellBox(t, tt, 0).Dx()
	x, y := mid(cellBox(t, tt, 0))
	tt.Move(x, y)
	tt.Hold(Mods{Ctrl: true})
	tt.Wheel(3)
	tt.Hold(Mods{})
	if w1 := cellBox(t, tt, 0).Dx(); w1 <= w0 || g.CellW <= 100 {
		t.Fatalf("zoom: %d -> %d (%d)", w0, w1, g.CellW)
	}
	// a drag from a cell is the DragSource's, not a lasso
	tt.ClickAt(x, y)
	ax, ay := mid(func() image.Rectangle { r, _ := tt.Find("album"); return r }())
	tt.Drag(x, y, ax, ay)
	if fmt.Sprint(dropped) != "[0]" {
		t.Fatalf("dropped %v", dropped)
	}
}

func TestImageViewZoomPan(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	var v ImageView
	tt := NewTester(Options{Width: 420, Height: 320}, func(u *Ctx) {
		u.WindowPadding(0)
		u.ImageView("view", &v, img)
	})
	defer tt.Close()
	if !v.Fitted() || math.Abs(v.Percent()-52.5) > 0.1 { // 420/800 < 320/600
		t.Fatalf("fit %v", v.Percent())
	}
	fit := v.Percent()
	// the wheel zooms about the pointer: the point under it stays
	tt.Move(100, 100)
	ix, iy := v.ToImage(100, 100)
	tt.Wheel(2)
	if v.Fitted() || v.Percent() <= fit {
		t.Fatalf("not zoomed: %v", v.Percent())
	}
	if x, y := v.ToView(ix, iy); math.Abs(x-100) > 1 || math.Abs(y-100) > 1 {
		t.Fatalf("the point moved to %v,%v", x, y)
	}
	// a drag moves it
	cx := v.X
	tt.Drag(200, 200, 150, 200)
	if v.X <= cx {
		t.Fatalf("not moved: %v -> %v", cx, v.X)
	}
	// a double click fits; another goes to 100%
	tt.DoubleClickAt(200, 150)
	if !v.Fitted() {
		t.Fatal("not fitted")
	}
	tt.DoubleClickAt(200, 150)
	if math.Abs(v.Percent()-100) > 1 {
		t.Fatalf("not 100%%: %v", v.Percent())
	}
	// it does not leave the view
	for range 20 {
		tt.Drag(100, 100, 400, 300)
	}
	if x, y := v.ToView(0, 0); x > 0.5 || y > 0.5 {
		t.Fatalf("the corner is at %v,%v", x, y)
	}
	v.Fit()
	tt.Ctx.Wake()
	tt.Settle()
	if !v.Fitted() {
		t.Fatal("Fit")
	}
	// two fingers
	tt.Move(210, 160)
	tt.Ctx.magnify(2)
	if v.Fitted() || v.Percent() < 1.9*fit {
		t.Fatalf("pinch: %v", v.Percent())
	}
}

func TestImageCacheLoads(t *testing.T) {
	ic := NewImageCache(3*64*64*4, 2) // three pictures
	want := 0
	var shown []bool
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		shown = shown[:0]
		for k := want; k < want+3; k++ {
			img := ic.Get(u, k, func(ctx context.Context) (image.Image, error) {
				return image.NewRGBA(image.Rect(0, 0, 64, 64)), nil
			})
			shown = append(shown, img != nil)
		}
	})
	defer tt.Close()
	for range 100 {
		tt.Settle()
		if _, _, w, l := ic.Stats(); w+l == 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	tt.Settle()
	if fmt.Sprint(shown) != "[true true true]" {
		t.Fatalf("shown %v", shown)
	}
	// the next three: the first ones are let go, within the budget
	want = 3
	tt.Ctx.Wake()
	for range 100 {
		tt.Settle()
		if _, _, w, l := ic.Stats(); w+l == 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	tt.Settle()
	kept, bytes, _, _ := ic.Stats()
	if kept != 3 || bytes != 3*64*64*4 || ic.Peek(0) != nil || ic.Peek(4) == nil {
		t.Fatalf("kept %d, %d bytes", kept, bytes)
	}
	// what is asked no more is not loaded
	slow := make(chan struct{})
	started := make(chan int, 10)
	ic2 := NewImageCache(0, 1)
	first := 100
	tt2 := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		for k := first; k < first+3; k++ {
			ic2.Get(u, k, func(ctx context.Context) (image.Image, error) {
				started <- k
				select {
				case <-slow:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				return image.NewRGBA(image.Rect(0, 0, 8, 8)), nil
			})
		}
	})
	defer tt2.Close()
	first = 200
	tt2.Ctx.Wake()
	tt2.Settle()
	tt2.Ctx.Wake()
	tt2.Settle() // the run before the last asked for 200..202 only
	close(slow)
	got := map[int]bool{}
	timeout := time.After(2 * time.Second)
	for len(got) < 4 {
		select {
		case k := <-started:
			got[k] = true
		case <-timeout:
			t.Fatalf("started %v", got)
		}
		if got[200] && got[201] && got[202] {
			break
		}
	}
	if got[101] || got[102] {
		t.Fatalf("loaded what scrolled away: %v", got)
	}
}

func TestScaleImage(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1000, 500))
	for x := range 1000 {
		for y := range 500 {
			src.Set(x, y, color.RGBA{uint8(x / 4), 0, 0, 255})
		}
	}
	if m := ScaleImage(src, 100, 100, false); m.Rect.Dx() != 100 || m.Rect.Dy() != 50 {
		t.Fatalf("fit: %v", m.Rect)
	}
	m := ScaleImage(src, 100, 100, true)
	if m.Rect.Dx() != 100 || m.Rect.Dy() != 100 {
		t.Fatalf("crop: %v", m.Rect)
	}
	// the middle is kept: the red of x 250..750
	if r := m.RGBAAt(0, 50).R; r < 55 || r > 70 {
		t.Fatalf("left edge %d", r)
	}
}

func TestRating(t *testing.T) {
	stars := 2
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) {
		u.Rating("stars", &stars, 5)
	})
	defer tt.Close()
	r, ok := tt.Find("stars")
	if !ok || r.Dx() < 90 {
		t.Fatalf("no stars: %v\n%s", r, tt.Dump())
	}
	tt.ClickAt(r.Min.X+4*(ratingStar+ratingGap)+5, r.Min.Y+r.Dy()/2)
	if stars != 5 {
		t.Fatalf("clicked the fifth: %d", stars)
	}
	tt.ClickAt(r.Min.X+4*(ratingStar+ratingGap)+5, r.Min.Y+r.Dy()/2)
	if stars != 0 {
		t.Fatalf("the same again clears: %d", stars)
	}
	tt.Key(KeyRight, Mods{})
	tt.Key(KeyRight, Mods{})
	tt.Key(Key4, Mods{})
	if stars != 4 {
		t.Fatalf("keys: %d", stars)
	}
}

// A button shown in the cell under the pointer stays while the pointer is
// on it, and takes the click
func TestGridHoverButton(t *testing.T) {
	g := Grid{CellW: 100, CellH: 100}
	hover, clicked := -1, -1
	tt := NewTester(Options{Width: 440, Height: 300}, func(u *Ctx) {
		res := u.GridView("grid", &g, 50, func(i int) {
			u.Labelf("c%d", i)
			if i == hover {
				if u.Align(AlignEnd).IconButton(IconStar, "Favourite") {
					clicked = i
				}
			}
		})
		hover = res.Hover
	})
	defer tt.Close()
	r := cellBox(t, tt, 4)
	tt.Move(r.Min.X+10, r.Min.Y+10)
	tt.Move(r.Min.X+12, r.Min.Y+10)
	b, ok := tt.Find("Favourite")
	if !ok || hover != 4 {
		t.Fatalf("no button: hover %d", hover)
	}
	tt.ClickAt(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2)
	if clicked != 4 || hover != 4 || g.IsSelected(4) {
		t.Fatalf("clicked %d, hover %d, selected %v", clicked, hover, g.Selection())
	}
}
