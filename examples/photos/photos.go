// Package photos is a photo library and a light editor: albums, places and
// years in a sidebar; ten thousand photos in a grid by day, loaded in the
// background as they come into view; a viewer that zooms and moves, with a
// filmstrip; an info panel with a histogram, a map, keywords, stars and
// colour labels; an editor whose preview follows the sliders; an export
// with progress. The pictures are made from numbers, as a camera would
// have taken them.
//
//	go run . photos
package photos

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

type mode int

const (
	modeGrid mode = iota
	modeViewer
	modeEdit
)

type app struct {
	lib    *library
	u      *ui.Ctx
	thumbs *ui.ImageCache // the grid's and the filmstrip's
	fulls  *ui.ImageCache // the viewer's and the editor's

	grid     ui.Grid
	size     float64 // of the cells, by the slider
	src      source
	search   string
	shown    []int // the ids of the photos shown, newest first
	sections []int // photos a day
	shownFor string
	version  int // of the albums: what is shown is made again
	hover    int

	mode    mode
	cur     int // the viewer's photo, in shown
	iv      ui.ImageView
	info    bool
	sidebar bool
	pane    int // in a narrow window: 0 the grid, 1 the sidebar, 2 the info
	split   float64
	full    bool
	dark    bool

	ed  editor
	exp exporter

	newAlbum  bool
	albumName string
	keyword   string
	hist      map[[2]int]*[4][]float64
	histChart ui.Chart
}

// New returns the view of a photo library window
func New() func(u *ui.Ctx) {
	a := newApp(newLibrary(10000, time.Now()))
	return a.view
}

func newApp(lib *library) *app {
	a := &app{lib: lib, size: 150, sidebar: true, info: true, split: 0.2, dark: true, hover: -1,
		thumbs: ui.NewImageCache(96<<20, 0), fulls: ui.NewImageCache(160<<20, 2),
		hist: map[[2]int]*[4][]float64{}}
	a.grid = ui.Grid{Multi: true, Lasso: true, ZoomMin: 60, ZoomMax: 400, Gap: 3}
	a.histChart = ui.Chart{Legend: ui.LegendNone, NoZoom: true, Tooltip: ui.TooltipNearest,
		X: ui.Axis{Hidden: true, Min: 0, Max: 63}, Y: ui.Axis{Hidden: true, NoGrid: true, FromZero: true}}
	a.exp = exporter{quality: 90}
	return a
}

// refresh makes the list of the photos shown, when what it depends on changed
func (a *app) refresh() {
	key := fmt.Sprint(a.src, "|", a.search)
	if a.src.kind == srcAlbum || a.src.kind == srcFav { // what they hold changes
		key += fmt.Sprint("|", a.version)
	}
	if key == a.shownFor {
		return
	}
	a.shownFor = key
	var in map[int]bool
	if a.src.kind == srcAlbum && a.src.n < len(a.lib.albums) {
		in = map[int]bool{}
		for _, id := range a.lib.albums[a.src.n].ids {
			in[id] = true
		}
	}
	words := strings.Fields(strings.ToLower(a.search))
	a.shown, a.sections = a.shown[:0], a.sections[:0]
	var day time.Time
	for _, p := range a.lib.photos {
		if !a.lib.matches(p, a.src, in, words) {
			continue
		}
		d := dayOf(p.taken)
		if len(a.sections) == 0 || !d.Equal(day) {
			a.sections = append(a.sections, 0)
			day = d
		}
		a.sections[len(a.sections)-1]++
		a.shown = append(a.shown, p.id)
	}
	a.grid.ClearSelection()
	a.grid.Cursor = 0
	a.grid.ScrollTo(0)
	a.cur = min(a.cur, max(len(a.shown)-1, 0))
}

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func (a *app) photo(i int) *photo {
	if i < 0 || i >= len(a.shown) {
		return nil
	}
	return a.lib.photos[a.shown[i]]
}

// selected are the photos selected in the grid, or the one of the viewer
func (a *app) selected() []*photo {
	if a.mode != modeGrid {
		if p := a.photo(a.cur); p != nil {
			return []*photo{p}
		}
		return nil
	}
	var ps []*photo
	for _, i := range a.grid.Selection() {
		ps = append(ps, a.photo(i))
	}
	if len(ps) == 0 {
		if p := a.photo(a.grid.Cursor); p != nil {
			ps = append(ps, p)
		}
	}
	return ps
}

// focused is the photo the info panel shows
func (a *app) focused() *photo {
	if a.mode != modeGrid {
		return a.photo(a.cur)
	}
	return a.photo(a.grid.Cursor)
}

// --- Pictures -----------------------------------------------------------------------

type thumbKey struct{ id, ver, size int }

type fullKey struct{ id, ver int } // ver -1: as taken, for the editor

// thumbSize is the size of the square thumbnails for cells of w logical
// pixels: steps, so that a zoom does not load them all again at each step
func thumbSize(w, scale float64) int {
	px := w * scale
	for _, s := range []int{96, 160, 256, 384} {
		if float64(s) >= px*0.9 {
			return s
		}
	}
	return 512
}

// thumb is the square thumbnail of the photo, nil while it loads; a
// thumbnail of another size meanwhile, if there is one
func (a *app) thumb(u *ui.Ctx, p *photo, size int) image.Image {
	snap := *p // what the goroutine reads
	img := a.thumbs.Get(u, thumbKey{p.id, p.ver, size}, func(ctx context.Context) (image.Image, error) {
		w, h := snap.size()
		k := float64(size) * 1.5 / float64(min(w, h))
		if !snap.edit.zero() && snap.edit.cropped {
			k *= 2 // the crop keeps a part
		}
		m := render(ctx, &snap, int(float64(w)*k), int(float64(h)*k))
		if m == nil {
			return nil, ctx.Err()
		}
		m = develop(ctx, m, snap.edit, false)
		if m == nil {
			return nil, ctx.Err()
		}
		return ui.ScaleImage(m, size, size, true), nil
	})
	if img != nil {
		return img
	}
	for _, ver := range []int{p.ver, p.ver - 1} { // or as it was before the edit
		for _, s := range []int{96, 160, 256, 384, 512} {
			if m := a.thumbs.Peek(thumbKey{p.id, ver, s}); m != nil {
				return m
			}
		}
	}
	return nil
}

// picture is the photo for the viewer (edits: as edited; else as taken),
// nil while it loads
func (a *app) picture(u *ui.Ctx, p *photo, edited bool) image.Image {
	snap := *p
	ver := -1
	if edited {
		ver = p.ver
	}
	return a.fulls.Get(u, fullKey{p.id, ver}, func(ctx context.Context) (image.Image, error) {
		w, h := snap.size()
		k := 1800 / float64(max(w, h))
		m := render(ctx, &snap, int(float64(w)*k), int(float64(h)*k))
		if m != nil && edited {
			m = develop(ctx, m, snap.edit, false)
		}
		if m == nil {
			return nil, ctx.Err()
		}
		return m, nil
	})
}

// --- The window -------------------------------------------------------------------------

func (a *app) view(u *ui.Ctx) {
	a.u = u
	if a.full {
		u.WindowPadding(0)
	}
	if a.dark {
		u.SetTheme(ui.DarkTheme())
	} else {
		u.SetTheme(ui.LightTheme())
	}
	a.refresh()
	w, _ := u.WindowSize()
	narrow := w < 820
	if !narrow {
		a.pane = 0
	}
	if !a.full {
		a.menus(u)
	}
	a.keys(u)
	switch a.mode {
	case modeGrid:
		a.library(u, narrow)
	case modeViewer:
		a.viewer(u, narrow)
	case modeEdit:
		a.editView(u, narrow)
	}
	a.dialogs(u)
	if !a.full {
		a.status(u)
	}
}

func (a *app) menus(u *ui.Ctx) {
	u.MenuBar(func() {
		u.Menu("&File", func() {
			if u.MenuItem("&New album…", "") {
				a.newAlbum, a.albumName = true, ""
			}
			if u.Enabled(len(a.selected()) > 0).MenuItem("&Export…", "Ctrl+E") {
				a.exp.open = true
			}
		})
		u.Menu("&Edit", func() {
			if u.MenuItem("Select &all", "Ctrl+A") {
				a.grid.SelectAll()
			}
			if u.MenuItem("&Deselect", "Esc") {
				a.grid.ClearSelection()
			}
		})
		u.Menu("&Photo", func() {
			if u.MenuItem("&Favourite", "P") {
				a.toggleFav()
			}
			if u.MenuItem("Rotate &left", "[") {
				a.turn(-1)
			}
			if u.MenuItem("Rotate &right", "]") {
				a.turn(1)
			}
			if u.Enabled(a.focused() != nil).MenuItem("&Edit", "E") {
				a.startEdit()
			}
		})
		u.Menu("&View", func() {
			u.MenuCheck("&Sidebar", "", &a.sidebar)
			u.MenuCheck("&Info", "I", &a.info)
			u.MenuCheck("&Dark", "", &a.dark)
			if u.MenuItem("&Full screen", "F") {
				a.setFull(!a.full)
			}
		})
	})
}

// keys are the shortcuts of the window; the grid and the viewer take theirs
func (a *app) keys(u *ui.Ctx) {
	none := ui.Mods{}
	if u.Shortcut(ui.KeyE, ui.Mods{Ctrl: true}) && len(a.selected()) > 0 {
		a.exp.open = true
	}
	if a.mode == modeEdit {
		return
	}
	if u.Shortcut(ui.KeyI, none) {
		a.info = !a.info
	}
	if u.Shortcut(ui.KeyP, none) {
		a.toggleFav()
	}
	if u.Shortcut(ui.KeyLeftBracket, none) {
		a.turn(-1)
	}
	if u.Shortcut(ui.KeyRightBracket, none) {
		a.turn(1)
	}
	if u.Shortcut(ui.KeyE, none) {
		a.startEdit()
	}
	for k := range 6 {
		if u.Shortcut(ui.Key0+ui.Key(k), none) {
			for _, p := range a.selected() {
				p.rating = k
			}
		}
	}
	if a.mode == modeViewer {
		if u.Shortcut(ui.KeyF, none) {
			a.setFull(!a.full)
		}
		if u.Shortcut(ui.KeyLeft, none) {
			a.go_(-1)
		}
		if u.Shortcut(ui.KeyRight, none) {
			a.go_(1)
		}
		if u.Shortcut(ui.KeyEsc, none) {
			if a.full {
				a.setFull(false)
			} else {
				a.closeViewer()
			}
		}
	}
}

func (a *app) setFull(on bool) {
	if on && a.mode == modeGrid {
		a.openViewer(a.grid.Cursor)
	}
	a.full = on
	a.u.SetFullscreen(on)
}

func (a *app) toggleFav() {
	ps := a.selected()
	on := false
	for _, p := range ps {
		on = on || !p.fav
	}
	for _, p := range ps {
		p.fav = on
	}
	if a.src.kind == srcFav {
		a.version++
	}
}

// turn turns the selected photos a quarter: an edit
func (a *app) turn(d int) {
	for _, p := range a.selected() {
		p.edit.quarter = (p.edit.quarter + d + 4) % 4
		p.ver++
	}
}

func (a *app) openViewer(i int) {
	if a.photo(i) == nil {
		return
	}
	a.mode, a.cur = modeViewer, i
	a.iv = ui.ImageView{}
}

func (a *app) closeViewer() {
	a.mode = modeGrid
	a.grid.SelectOnly(a.cur)
	a.grid.ScrollTo(a.cur)
}

// go_ shows the next (d 1) or the previous photo
func (a *app) go_(d int) {
	if a.photo(a.cur+d) != nil {
		a.cur += d
		a.iv = ui.ImageView{}
	}
}

// --- The library: the sidebar and the grid ----------------------------------------

func (a *app) library(u *ui.Ctx, narrow bool) {
	th := u.Theme()
	u.Toolbar(func() {
		if u.IconToggle(ui.IconMenu, "Sidebar", a.sidebar && !narrow || a.pane == 1) {
			if narrow {
				a.pane = 1 - min(a.pane, 1)
			} else {
				a.sidebar = !a.sidebar
			}
		}
		u.Style(ui.Bold).Label(a.title())
		u.Color(th.DimText).Labelf("%d", len(a.shown))
		u.Spacer()
		u.Size(200, 0).Placeholder("Search places, keywords").TextBox("search", &a.search)
		u.IconLabel(ui.IconZoomOut)
		if u.Size(110, 0).Slider("size", &a.size, 60, 400, 1) {
			a.grid.CellW, a.grid.CellH = int(a.size), int(a.size)
		}
		u.Tooltip("The size of the pictures (Ctrl and the wheel)")
		u.IconLabel(ui.IconZoomIn)
		if u.IconToggle(ui.IconInfo, "Info (I)", a.info && !narrow || a.pane == 2) {
			if narrow {
				a.pane = 2 - a.pane&2
			} else {
				a.info = !a.info
			}
		}
		if u.Enabled(a.focused() != nil).IconButton(ui.IconEdit, "Edit (E)") {
			a.startEdit()
		}
		if u.Enabled(len(a.selected()) > 0).IconButton(ui.IconUpload, "Export (Ctrl+E)") {
			a.exp.open = true
		}
	})
	main := func() {
		u.Weight(1).Row(func() {
			u.Weight(1).Col(func() { a.photoGrid(u) })
			if a.info && !narrow {
				a.infoPanel(u, 290)
			}
		})
	}
	switch {
	case narrow && a.pane == 1: // one at a time
		u.Weight(1).Col(func() { a.sideBar(u) })
	case narrow && a.pane == 2:
		u.Weight(1).Row(func() { u.Weight(1).Col(func() { a.infoPanel(u, 0) }) })
	case a.sidebar && !narrow:
		u.Weight(1).Row(func() {
			u.SplitH("split", &a.split, func() { a.sideBar(u) }, main)
		})
	default:
		main()
	}
}

func (a *app) title() string {
	switch a.src.kind {
	case srcFav:
		return "Favourites"
	case srcRecent:
		return "Recent"
	case srcAlbum:
		return a.lib.albums[a.src.n].name
	case srcPlace:
		return places[a.src.n].name
	case srcYear:
		return fmt.Sprint(a.src.n)
	}
	return "All photos"
}

// navRow is a row of the sidebar; true when it was clicked
func (a *app) navRow(u *ui.Ctx, icon ui.Icon, name string, count int, s source) bool {
	th := u.Theme()
	on := a.src == s
	look := ui.WidgetStyle{Radius: 6, FillHover: th.ControlHover}
	if on {
		look.Fill, look.FillHover = th.Selection, th.Selection
	}
	clicked := false
	u.Look(look).Padding(4).Row(func() {
		u.IconLabel(icon)
		u.Label(name)
		u.Spacer()
		if count >= 0 {
			u.Color(th.DimText).Labelf("%d", count)
		}
	})
	clicked = u.Clicked()
	if clicked {
		a.src, a.pane = s, 0
	}
	return clicked
}

func (a *app) sideBar(u *ui.Ctx) {
	th := u.Theme()
	head := func(s string) {
		u.Space(6)
		u.Color(th.DimText).Style(ui.Bold).FontSize(th.FontSize * 0.85).Label(s)
	}
	u.Scroll("side", func() {
		u.Spacing(2).Col(func() {
			head("LIBRARY")
			a.navRow(u, ui.IconImage, "All photos", len(a.lib.photos), source{srcAll, 0})
			a.navRow(u, ui.IconStar, "Favourites", -1, source{srcFav, 0})
			a.navRow(u, ui.IconCalendar, "Recent", -1, source{srcRecent, 0})
			head("ALBUMS")
			for k, al := range a.lib.albums {
				u.ID(k, func() {
					// the photos dragged from the grid are added
					if _, over := u.DropHovering(); over {
						u.Look(ui.WidgetStyle{Fill: th.Accent, Text: th.AccentText, Radius: 6}).Padding(4).Row(func() {
							u.IconLabel(ui.IconAdd)
							u.Labelf("Add to %s", al.name)
						})
					} else {
						a.navRow(u, ui.IconFolder, al.name, len(al.ids), source{srcAlbum, k})
					}
					if _, ok := u.DropTarget(); ok {
						a.addTo(k, a.selected())
					}
				})
			}
			if u.Link("New album…") {
				a.newAlbum, a.albumName = true, ""
			}
			head("PLACES")
			for k, pl := range places {
				u.ID(100+k, func() { a.navRow(u, ui.IconPin, pl.name, -1, source{srcPlace, k}) })
			}
			head("YEARS")
			for _, y := range a.lib.years() {
				u.ID(1000+y, func() { a.navRow(u, ui.IconCalendar, fmt.Sprint(y), -1, source{srcYear, y}) })
			}
		})
	})
}

// addTo adds photos to an album
func (a *app) addTo(k int, ps []*photo) {
	al := a.lib.albums[k]
	n := 0
	for _, p := range ps {
		if !slices.Contains(al.ids, p.id) {
			al.ids = append(al.ids, p.id)
			n++
		}
	}
	slices.Sort(al.ids)
	a.version++
	a.u.Toast(fmt.Sprintf("%d added to %s", n, al.name))
}

// dragged is what a drag from the grid carries: the selection
type dragged struct{ n int }

func (a *app) photoGrid(u *ui.Ctx) {
	th := u.Theme()
	if len(a.shown) == 0 {
		u.Spacer()
		u.Align(ui.AlignCenter).Color(th.DimText).Label("No photos")
		u.Spacer()
		return
	}
	g := &a.grid
	g.CellW, g.CellH = int(a.size), int(a.size)
	size := thumbSize(a.size, u.PixelScale())
	start := 0
	starts := a.starts()
	res := u.GridSections("grid", g, a.sections, func(s int) {
		start = starts[s]
		p := a.photo(start)
		u.Style(ui.Bold).Label(p.taken.Format("Monday, 2 January 2006"))
		u.Color(th.DimText).Labelf("%s · %d", places[p.place].name, a.sections[s])
		u.Spacer()
		if u.Link("Select") {
			for i := start; i < start+a.sections[s]; i++ {
				g.Select(i, true)
			}
		}
	}, func(i int) {
		p := a.photo(i)
		if img := a.thumb(u, p, size); img != nil {
			u.Image(img)
		} else {
			u.Look(ui.WidgetStyle{Fill: p.tint, Radius: -1}).Col(func() {}) // its colour while it loads
		}
		if p.fav || i == a.hover {
			u.Align(ui.AlignEnd).Padding(4).Col(func() {
				look := ui.WidgetStyle{Fill: color.NRGBA{0, 0, 0, 90}, Text: color.NRGBA{255, 255, 255, 230}, Radius: 12}
				if p.fav {
					look.Text = ui.RatingColor
				}
				if u.Size(24, 24).Look(look).IconButton(ui.IconStar, "Favourite") {
					p.fav = !p.fav
				}
			})
		}
		if p.label > 0 && a.size >= 90 {
			u.Align(ui.AlignStart).Padding(6).Col(func() {
				u.Size(10, 10).Look(ui.WidgetStyle{Fill: labelColors[p.label], Radius: 5}).Col(func() {})
			})
		}
	})
	a.hover = res.Hover
	if res.Zoomed { // Ctrl and the wheel
		a.size = float64(g.CellW)
	}
	if n := g.SelectedCount(); n > 0 {
		u.DragSource(dragged{n}, count(n, "photo"))
	}
	u.ContextMenu("grid-menu", func() {
		if u.MenuItem("&Open", "Enter") {
			a.openViewer(g.Cursor)
		}
		if u.MenuItem("&Edit", "E") {
			a.startEdit()
		}
		if u.MenuItem("&Favourite", "P") {
			a.toggleFav()
		}
		u.Menu("&Add to album", func() {
			for k, al := range a.lib.albums {
				u.ID(k, func() {
					if u.MenuItem(al.name, "") {
						a.addTo(k, a.selected())
					}
				})
			}
		})
		if a.src.kind == srcAlbum && u.MenuItem("&Remove from album", "") {
			al := a.lib.albums[a.src.n]
			for _, p := range a.selected() {
				al.ids = slices.DeleteFunc(al.ids, func(id int) bool { return id == p.id })
			}
			a.version++
		}
		u.MenuSeparator()
		if u.MenuItem("E&xport…", "Ctrl+E") {
			a.exp.open = true
		}
	})
	if res.Activated {
		a.openViewer(g.Cursor)
	}
}

// starts are the first photo of each day
func (a *app) starts() []int {
	s := make([]int, len(a.sections))
	n := 0
	for k, c := range a.sections {
		s[k] = n
		n += c
	}
	return s
}

// --- The viewer --------------------------------------------------------------------------

func (a *app) viewer(u *ui.Ctx, narrow bool) {
	p := a.photo(a.cur)
	if p == nil {
		a.mode = modeGrid
		return
	}
	th := u.Theme()
	if !a.full {
		u.Toolbar(func() {
			if u.IconButton(ui.IconLeft, "Back to the library (Esc)") {
				a.closeViewer()
			}
			u.Style(ui.Bold).Label(p.name)
			u.Color(th.DimText).Label(p.taken.Format("2 Jan 2006 15:04"))
			u.Spacer()
			u.Color(th.DimText).Labelf("%.0f%%", a.iv.Percent())
			if u.IconButton(ui.IconZoomFit, "Fit") {
				a.iv.Fit()
			}
			if u.Button("100%") {
				a.iv.Actual()
			}
			if u.IconToggle(ui.IconInfo, "Info (I)", a.info) {
				a.info = !a.info
			}
			if u.IconButton(ui.IconEdit, "Edit (E)") {
				a.startEdit()
			}
			if u.IconButton(ui.IconMove, "Full screen (F)") {
				a.setFull(true)
			}
		})
	}
	u.Weight(1).Row(func() {
		u.Weight(1).Col(func() {
			img := a.picture(u, p, true)
			if img == nil {
				img = a.thumb(u, p, 384) // the thumbnail, while it loads
			}
			// the next and the one before, ready when the user goes on
			for _, d := range []int{1, -1} {
				if q := a.photo(a.cur + d); q != nil {
					a.picture(u, q, true)
				}
			}
			a.dark0(u, func() {
				pt, _ := u.ImageView("viewer", &a.iv, img)
				if img == nil {
					w, h := pt.Size()
					pt.TextIn(0, 0, w, h, "Loading…", th.DimText, ui.AlignCenter)
				}
			})
			if !a.full {
				a.filmstrip(u)
			}
		})
		if a.info && !narrow && !a.full {
			a.infoPanel(u, 290)
		}
	})
}

// dark0 shows f on a dark ground, as photos are best seen
func (a *app) dark0(u *ui.Ctx, f func()) {
	u.Weight(1).Look(ui.WidgetStyle{Fill: color.NRGBA{0x12, 0x12, 0x14, 255}, Radius: -1}).Col(f)
}

// filmstrip is a row of the photos around the one shown
func (a *app) filmstrip(u *ui.Ctx) {
	th := u.Theme()
	w, _ := u.WindowSize()
	if a.info && w >= 820 {
		w -= 296
	}
	n := max(3, (w-40)/68-1) | 1
	first := max(0, min(a.cur-n/2, len(a.shown)-n))
	u.Align(ui.AlignCenter).Spacing(4).Row(func() {
		for i := first; i < min(first+n, len(a.shown)); i++ {
			u.ID(i, func() {
				look := ui.WidgetStyle{Radius: 4, Border: th.Border}
				if i == a.cur {
					look = ui.WidgetStyle{Radius: 4, Border: th.Accent, Fill: th.Accent}
				}
				u.Look(look).Padding(2).Col(func() {
					p := a.photo(i)
					if img := a.thumb(u, p, 96); img != nil {
						u.Size(60, 60).Image(img)
					} else {
						u.Size(60, 60).Look(ui.WidgetStyle{Fill: p.tint, Radius: -1}).Col(func() {})
					}
				})
				if u.Clicked() {
					a.cur = i
					a.iv = ui.ImageView{}
				}
				u.Tooltip(a.photo(i).name)
			})
		}
	})
}

// --- The info panel ------------------------------------------------------------------------

// infoPanel shows the photo of the cursor, w wide (0: all the room)
func (a *app) infoPanel(u *ui.Ctx, w int) {
	p := a.focused()
	th := u.Theme()
	if w == 0 {
		u.Weight(1)
	}
	u.Size(w, 0).Look(ui.WidgetStyle{Fill: th.Control, Radius: -1}).Padding(10).Col(func() {
		if p == nil {
			u.Color(th.DimText).Label("Nothing selected")
			return
		}
		u.Scroll("info", func() {
			if n := len(a.selected()); n > 1 && a.mode == modeGrid {
				u.Color(th.DimText).Labelf("%d selected; the last clicked:", n)
			}
			u.Style(ui.Bold).Label(p.name)
			u.Color(th.DimText).Label(p.taken.Format("Monday, 2 January 2006, 15:04"))
			u.Row(func() {
				if u.Rating("rating", &p.rating, 5) {
					for _, q := range a.selected() {
						q.rating = p.rating
					}
				}
				u.Tooltip("Rating: 0 to 5")
				u.Spacer()
				if p.fav {
					u.Look(ui.WidgetStyle{Text: ui.RatingColor})
				}
				if u.IconToggle(ui.IconStar, "Favourite (P)", p.fav) {
					a.toggleFav()
				}
			})
			a.labels(u, p)
			u.Separator()
			w, h := p.size()
			cam := cameras[p.camera]
			u.Grid(2, []float64{0, 1}, func() {
				row := func(k, v string) {
					u.Color(th.DimText).Label(k)
					u.Label(v)
				}
				row("Camera", cam.name)
				row("Lens", cam.lens)
				row("Exposure", fmt.Sprintf("%s s  f/%.1f  ISO %d", p.shutter, p.aperture, p.iso))
				row("Focal length", fmt.Sprintf("%d mm", p.focal))
				row("Size", fmt.Sprintf("%d × %d  %.1f MP", w, h, float64(w*h)/1e6))
				row("Place", places[p.place].name)
			})
			u.Separator()
			a.histogram(u, p)
			a.mapView(u, p)
			u.Separator()
			a.keywords(u, p)
		})
	})
}

// labels are the colour labels: one chosen, or none
func (a *app) labels(u *ui.Ctx, p *photo) {
	th := u.Theme()
	u.Spacing(6).Row(func() {
		for k := 1; k < len(labelColors); k++ {
			u.ID(k, func() {
				look := ui.WidgetStyle{Fill: labelColors[k], Radius: 9}
				if p.label == k {
					look.Border = th.Text
				}
				u.Size(18, 18).Look(look).Col(func() {
					if p.label == k {
						u.Align(ui.AlignCenter).Color(color.NRGBA{255, 255, 255, 255}).IconLabel(ui.IconCheck)
					}
				})
				if u.Clicked() {
					if p.label == k {
						k = 0
					}
					for _, q := range a.selected() {
						q.label = k
					}
				}
				u.Tooltip(labelNames[k])
			})
		}
	})
}

// histogram is of the photo's thumbnail
func (a *app) histogram(u *ui.Ctx, p *photo) {
	key := [2]int{p.id, p.ver}
	hs := a.hist[key]
	if hs == nil {
		img, ok := a.thumbs.Peek(thumbKey{p.id, p.ver, 256}).(*image.RGBA)
		if !ok {
			img, ok = a.thumb(u, p, 256).(*image.RGBA)
		}
		if !ok {
			u.Size(0, 100).Col(func() {})
			return
		}
		h := histogram(img)
		hs = &h
		if len(a.hist) > 256 {
			clear(a.hist)
		}
		a.hist[key] = hs
	}
	xs := make([]float64, 64)
	for k := range xs {
		xs[k] = float64(k)
	}
	u.Size(0, 100).Chart("hist", &a.histChart, func(pl *ui.Plot) {
		cols := []color.NRGBA{{0xE5, 0x48, 0x4D, 255}, {0x46, 0xC7, 0x58, 255}, {0x3E, 0x7B, 0xFA, 255}, {0xC8, 0xC8, 0xC8, 255}}
		for k, name := range []string{"Red", "Green", "Blue", "Brightness"} {
			pl.Line(name, xs, hs[k][:]).Fill().FillOpacity(0.3).Color(cols[k]).Width(1)
		}
	})
}

// mapView is a map of where the photo was taken: a sketch of the world,
// standing for tiles from a server
func (a *app) mapView(u *ui.Ctx, p *photo) {
	th := u.Theme()
	pl := places[p.place]
	pt, _ := u.Size(0, 130).Canvas("map")
	w, h := pt.Size()
	water := color.NRGBA{0x9C, 0xC4, 0xE4, 255}
	land := color.NRGBA{0xE8, 0xE2, 0xCF, 255}
	if a.dark {
		water, land = color.NRGBA{0x1F, 0x33, 0x4A, 255}, color.NRGBA{0x3A, 0x3F, 0x38, 255}
	}
	pt.Rect(0, 0, w, h, 6, water)
	// 40 degrees around the place
	toXY := func(lat, lon float64) (float64, float64) {
		return w/2 + (lon-pl.lon)*w/40, h/2 - (lat-pl.lat)*h/24
	}
	pt.Save()
	pt.Clip(0, 0, w, h)
	for _, c := range continents {
		var xy []float64
		for k := 0; k+1 < len(c); k += 2 {
			x, y := toXY(c[k], c[k+1])
			xy = append(xy, x, y)
		}
		pt.Polygon(land, xy...)
	}
	for _, q := range places {
		x, y := toXY(q.lat, q.lon)
		pt.Circle(x, y, 2.5, th.DimText)
	}
	x, y := toXY(pl.lat, pl.lon)
	pt.Circle(x, y-10, 7, th.Danger)
	pt.Polygon(th.Danger, x-6, y-7, x+6, y-7, x, y)
	pt.Circle(x, y-10, 2.5, color.NRGBA{255, 255, 255, 255})
	pt.Restore()
	pt.StrokeRect(0, 0, w, h, 6, 1, th.Border)
	u.Color(th.DimText).Labelf("%s  %.2f°, %.2f°", pl.name, pl.lat, pl.lon)
}

// continents, roughly: lat, lon pairs
var continents = [][]float64{
	{36, -10, 43, -9, 44, -1, 48, -5, 51, 2, 54, 8, 57, 8, 58, 5, 62, 5, 71, 25, 70, 40, 60, 40, 45, 40, 41, 29, 37, 27, 38, 15, 44, 12, 43, 3, 36, -6},
	{36, -6, 37, 10, 33, 12, 31, 32, 12, 44, 11, 51, -10, 40, -26, 33, -34, 26, -34, 18, -17, 12, 5, 9, 4, -8, 15, -17, 28, -13},
	{50, -6, 51, 1, 53, 2, 58, -2, 58, -5, 55, -6, 52, -5},
	{63, -22, 66, -24, 66, -15, 64, -14},
	{49, -125, 60, -140, 70, -160, 70, -100, 60, -80, 47, -53, 41, -70, 30, -81, 25, -97, 32, -117},
	{31, 130, 34, 131, 35, 136, 37, 141, 41, 141, 40, 139, 36, 136, 33, 129},
	{20, 100, 40, 120, 53, 141, 70, 140, 70, 60, 45, 50, 25, 57, 22, 72, 8, 77, 20, 87},
}

// keywords are chips with a cross, and a field to add one
func (a *app) keywords(u *ui.Ctx, p *photo) {
	th := u.Theme()
	u.Color(th.DimText).Label("Keywords")
	u.Wrap(func() {
		for k, w := range p.keywords {
			u.ID(k, func() {
				u.Look(ui.WidgetStyle{Fill: th.Field, Border: th.Border, Radius: 12}).Padding(2).Spacing(2).Row(func() {
					u.Space(6)
					u.Label(w)
					if u.Size(20, 20).Look(ui.WidgetStyle{Radius: 10}).IconButton(ui.IconClose, "Remove "+w) {
						p.keywords = slices.Delete(slices.Clone(p.keywords), k, k+1)
					}
				})
			})
		}
	})
	u.Placeholder("Add a keyword").TextBox("keyword", &a.keyword)
	if u.Submitted() {
		if w := strings.ToLower(strings.TrimSpace(a.keyword)); w != "" && !slices.Contains(p.keywords, w) {
			for _, q := range a.selected() {
				if !slices.Contains(q.keywords, w) {
					q.keywords = append(slices.Clone(q.keywords), w)
				}
			}
		}
		a.keyword = ""
	}
}

// --- The rest ---------------------------------------------------------------------------------

func (a *app) status(u *ui.Ctx) {
	th := u.Theme()
	u.StatusBar(func() {
		n := a.grid.SelectedCount()
		if n > 0 {
			u.Labelf("%d of %d selected", n, len(a.shown))
		} else {
			u.Label(count(len(a.shown), "photo") + ", " + count(len(a.sections), "day"))
		}
		u.Spacer()
		kept, bytes, waiting, loading := a.thumbs.Stats()
		_, fb, _, _ := a.fulls.Stats()
		u.Color(th.DimText).Labelf("thumbnails: %d, %.0f MB · pictures: %.0f MB", kept, float64(bytes)/(1<<20), float64(fb)/(1<<20))
		if waiting+loading > 0 {
			u.Size(14, 14).Spinner()
			u.Color(th.DimText).Labelf("loading %d", waiting+loading)
		}
		if a.exp.running {
			u.Size(100, 0).Progress(float64(a.exp.done) / float64(max(a.exp.total, 1)))
		}
	})
}

func (a *app) dialogs(u *ui.Ctx) {
	if u.Prompt("new-album", "New album", "Name:", &a.albumName, &a.newAlbum) == ui.DialogAccept {
		if name := strings.TrimSpace(a.albumName); name != "" {
			a.lib.albums = append(a.lib.albums, &album{name: name})
			if ps := a.selected(); len(ps) > 0 && a.mode == modeGrid && a.grid.SelectedCount() > 0 {
				a.addTo(len(a.lib.albums)-1, ps)
			}
		}
	}
	a.exportDialog(u)
}

// percent shows a value of a slider
func percent(v float64) string {
	return fmt.Sprintf("%+.0f", math.Round(v*100))
}
