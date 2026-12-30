// Package paint is a raster graphics editor: brushes, shapes, a fill, a
// selection that moves, undo, zoom, the clipboard, PNG and JPEG files.
//
//	go run . paint
//
// The picture is an *image.RGBA shown by Painter.Image; a tool draws on it
// with ui.DrawOn and tells what changed with ui.ImageChanged, so only that
// is drawn again on the screen. What is not yet in the picture (a line
// being pulled, the frame of the selection) is drawn over it by the canvas.
package paint

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/randstev/vgoui/ui"
)

type tool int

const (
	toolPen tool = iota
	toolEraser
	toolLine
	toolRect
	toolEllipse
	toolFill
	toolDropper
	toolText
	toolSelect
	toolHand
)

var tools = []struct {
	icon ui.Icon
	name string
	key  ui.Key
}{
	{ui.IconPen, "Pen (P)", ui.KeyP},
	{ui.IconEraser, "Eraser (E)", ui.KeyE},
	{ui.IconLine, "Line (L)", ui.KeyL},
	{ui.IconRect, "Rectangle (R)", ui.KeyR},
	{ui.IconEllipse, "Ellipse (O)", ui.KeyO},
	{ui.IconBucket, "Fill (F)", ui.KeyF},
	{ui.IconDropper, "Pick a colour (I)", ui.KeyI},
	{ui.IconText, "Text (T)", ui.KeyT},
	{ui.IconSelect, "Select (S)", ui.KeyS},
	{ui.IconHand, "Move the view (H)", ui.KeyH},
}

// patch is a step of the history: a rectangle of the picture before and
// after it, or (whole) the pictures themselves
type patch struct {
	whole         bool
	r             image.Rectangle
	before, after *image.RGBA
}

type app struct {
	img         *image.RGBA
	path        string
	undo, redo  []patch
	savedAt     int // len(undo) when it was saved; -1: no longer there
	tool        tool
	fg, bg      color.NRGBA
	size        float64
	filled      bool
	zoom        float64
	ox, oy      float64 // where the picture's corner is on the canvas
	placed      bool
	mx, my      float64 // the pointer on the picture
	over        bool
	cw, ch      float64 // the canvas's size
	before      *image.RGBA
	touched     image.Rectangle
	x0, y0      float64 // where the press was
	lx, ly      float64
	drawing     bool
	sel         image.Rectangle
	float       *image.RGBA // the pixels lifted by the selection
	lifted      image.Rectangle
	moving      bool
	grab        image.Point
	textOpen    bool
	text        string
	newOpen     bool
	newW, newH  float64
	askClose    bool
	failed      bool
	failText    string
	dark, theme bool
	started     bool // the first run was
}

// New returns the view of one window with an empty picture
func New() func(u *ui.Ctx) { return newApp().view }

func newApp() *app {
	a := &app{fg: color.NRGBA{0x20, 0x20, 0x20, 255}, bg: color.NRGBA{255, 255, 255, 255}, size: 4, zoom: 1, newW: 800, newH: 600}
	a.setImage(blank(800, 600, a.bg))
	return a
}

func blank(w, h int, col color.NRGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(col), image.Point{}, draw.Src)
	return img
}

func clone(img image.Image, r image.Rectangle) *image.RGBA {
	r = r.Intersect(img.Bounds())
	c := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(c, c.Rect, img, r.Min, draw.Src)
	return c
}

func (a *app) setImage(img *image.RGBA) {
	a.img = img
	a.undo, a.redo, a.savedAt = nil, nil, 0
	a.sel, a.float, a.drawing, a.placed = image.Rectangle{}, nil, false, false
}

func (a *app) modified() bool { return a.savedAt != len(a.undo) || a.float != nil }

// --- The history -----------------------------------------------------------------

// begin starts a change of the picture
func (a *app) begin() {
	a.before = clone(a.img, a.img.Rect)
	a.touched = image.Rectangle{}
}

// changed tells that the rectangle was drawn on
func (a *app) changed(r image.Rectangle) {
	r = r.Intersect(a.img.Rect)
	if !r.Empty() {
		a.touched = a.touched.Union(r)
		ui.ImageChanged(a.img, r)
	}
}

// commit puts the change into the history
func (a *app) commit() {
	if a.before == nil || a.touched.Empty() {
		return
	}
	a.push(patch{r: a.touched, before: clone(a.before, a.touched), after: clone(a.img, a.touched)})
	a.before = nil
}

func (a *app) push(p patch) {
	if a.savedAt > len(a.undo) {
		a.savedAt = -1 // the saved state was among the steps undone
	}
	a.undo = append(a.undo, p)
	if len(a.undo) > 100 {
		a.undo = a.undo[1:]
		a.savedAt--
	}
	a.redo = nil
}

func (a *app) apply(p patch, src *image.RGBA) {
	a.sel, a.float = image.Rectangle{}, nil
	if p.whole {
		a.img = clone(src, src.Rect)
		return
	}
	draw.Draw(a.img, p.r, src, image.Point{}, draw.Src)
	ui.ImageChanged(a.img, p.r)
}

func (a *app) undoStep() {
	if a.float != nil { // the selection being moved goes back first
		a.dropFloat(false)
		return
	}
	if n := len(a.undo); n > 0 {
		p := a.undo[n-1]
		a.undo, a.redo = a.undo[:n-1], append(a.redo, p)
		a.apply(p, p.before)
	}
}

func (a *app) redoStep() {
	if n := len(a.redo); n > 0 {
		p := a.redo[n-1]
		a.redo, a.undo = a.redo[:n-1], append(a.undo, p)
		a.apply(p, p.after)
	}
}

// whole replaces the picture by f of it, a step of the history
func (a *app) whole(f func(src *image.RGBA) *image.RGBA) {
	a.dropFloat(true)
	before := a.img
	a.img = f(before)
	a.push(patch{whole: true, before: clone(before, before.Rect), after: clone(a.img, a.img.Rect)})
	a.sel = image.Rectangle{}
}

// --- The tools ----------------------------------------------------------------------

func (a *app) colour(second bool) color.NRGBA {
	if second || a.tool == toolEraser {
		return a.bg
	}
	return a.fg
}

// shape draws what the line, the rectangle or the ellipse tool pulls from
// (x0, y0) to (x, y): on the screen and, at the end, on the picture
func (a *app) shape(p *ui.Painter, x, y float64) {
	x0, y0 := math.Min(a.x0, x), math.Min(a.y0, y)
	w, h := math.Abs(x-a.x0), math.Abs(y-a.y0)
	switch a.tool {
	case toolLine:
		p.Line(a.x0, a.y0, x, y, a.size, a.fg)
	case toolRect:
		if a.filled {
			p.Rect(x0, y0, w, h, 0, a.fg)
		} else {
			p.StrokeRect(x0, y0, w, h, 0, a.size, a.fg)
		}
	case toolEllipse:
		var t ui.Path
		t.Ellipse(x0+w/2, y0+h/2, w/2, h/2)
		if a.filled {
			p.Fill(&t, a.fg)
		} else {
			p.Stroke(&t, ui.Stroke{Width: a.size}, a.fg)
		}
	}
}

// constrain keeps a pulled shape square, a line at multiples of 45 degrees
func (a *app) constrain(x, y float64, on bool) (float64, float64) {
	if !on {
		return x, y
	}
	dx, dy := x-a.x0, y-a.y0
	if a.tool == toolLine {
		l := math.Hypot(dx, dy)
		g := math.Round(math.Atan2(dy, dx)/(math.Pi/4)) * (math.Pi / 4)
		return a.x0 + l*math.Cos(g), a.y0 + l*math.Sin(g)
	}
	m := math.Max(math.Abs(dx), math.Abs(dy))
	return a.x0 + math.Copysign(m, dx), a.y0 + math.Copysign(m, dy)
}

func (a *app) press(x, y float64, second bool) {
	a.x0, a.y0, a.lx, a.ly = x, y, x, y
	at := image.Pt(int(math.Floor(x)), int(math.Floor(y)))
	switch a.tool {
	case toolPen, toolEraser:
		a.begin()
		a.drawing = true
		a.changed(ui.DrawOn(a.img, func(p *ui.Painter) { p.Circle(x, y, a.size/2, a.colour(second)) }))
	case toolLine, toolRect, toolEllipse:
		a.drawing = true
	case toolFill:
		a.begin()
		a.changed(flood(a.img, at, a.colour(second)))
		a.commit()
	case toolDropper:
		if at.In(a.img.Rect) {
			a.fg = color.NRGBAModel.Convert(a.img.At(at.X, at.Y)).(color.NRGBA)
		}
	case toolText:
		a.textOpen = true
	case toolSelect:
		if at.In(a.sel) {
			a.lift()
			a.moving, a.grab = true, at.Sub(a.sel.Min)
			return
		}
		a.dropFloat(true)
		a.sel = image.Rectangle{}
		a.drawing = true
	}
}

func (a *app) drag(x, y float64, second bool) {
	switch {
	case a.moving:
		at := image.Pt(int(math.Floor(x)), int(math.Floor(y)))
		a.sel = a.sel.Add(at.Sub(a.grab).Sub(a.sel.Min))
	case a.drawing && (a.tool == toolPen || a.tool == toolEraser):
		if x != a.lx || y != a.ly {
			a.changed(ui.DrawOn(a.img, func(p *ui.Painter) { p.Line(a.lx, a.ly, x, y, a.size, a.colour(second)) }))
		}
	case a.drawing && a.tool == toolSelect:
		a.sel = image.Rect(int(math.Round(a.x0)), int(math.Round(a.y0)), int(math.Round(x)), int(math.Round(y))).Intersect(a.img.Rect)
	}
	a.lx, a.ly = x, y
}

func (a *app) release(x, y float64, square bool) {
	if a.drawing {
		switch a.tool {
		case toolPen, toolEraser:
			a.commit()
		case toolLine, toolRect, toolEllipse:
			x, y = a.constrain(x, y, square)
			a.begin()
			a.changed(ui.DrawOn(a.img, func(p *ui.Painter) { a.shape(p, x, y) }))
			a.commit()
		}
	}
	a.drawing, a.moving = false, false
}

// flood fills the area of one colour around at, and returns its box
func flood(img *image.RGBA, at image.Point, col color.NRGBA) image.Rectangle {
	if !at.In(img.Rect) {
		return image.Rectangle{}
	}
	want := img.RGBAAt(at.X, at.Y)
	c := color.RGBAModel.Convert(col).(color.RGBA)
	if want == c {
		return image.Rectangle{}
	}
	box := image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}
	todo := []image.Point{at}
	for len(todo) > 0 {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if img.RGBAAt(p.X, p.Y) != want {
			continue
		}
		x0, x1 := p.X, p.X
		for x0 > img.Rect.Min.X && img.RGBAAt(x0-1, p.Y) == want {
			x0--
		}
		for x1+1 < img.Rect.Max.X && img.RGBAAt(x1+1, p.Y) == want {
			x1++
		}
		for x := x0; x <= x1; x++ {
			img.SetRGBA(x, p.Y, c)
		}
		box = box.Union(image.Rect(x0, p.Y, x1+1, p.Y+1))
		for _, y := range [2]int{p.Y - 1, p.Y + 1} {
			if y < img.Rect.Min.Y || y >= img.Rect.Max.Y {
				continue
			}
			in := false
			for x := x0; x <= x1; x++ {
				is := img.RGBAAt(x, y) == want
				if is && !in {
					todo = append(todo, image.Pt(x, y))
				}
				in = is
			}
		}
	}
	return box
}

// --- The selection ----------------------------------------------------------------------

// lift takes the selected pixels off the picture
func (a *app) lift() {
	if a.float != nil || a.sel.Empty() {
		return
	}
	a.begin()
	a.float, a.lifted = clone(a.img, a.sel), a.sel
	draw.Draw(a.img, a.sel, image.NewUniform(a.bg), image.Point{}, draw.Src)
	a.changed(a.sel)
}

// dropFloat puts the lifted pixels down where they are, or (keep false)
// back where they were
func (a *app) dropFloat(keep bool) {
	if a.float == nil {
		return
	}
	if a.before == nil {
		a.begin()
	}
	if keep {
		draw.Draw(a.img, a.sel, a.float, image.Point{}, draw.Over)
		a.changed(a.sel)
		a.float = nil
		a.commit()
		return
	}
	draw.Draw(a.img, a.img.Rect, a.before, image.Point{}, draw.Src)
	ui.ImageChanged(a.img, a.img.Rect)
	a.float, a.before, a.sel = nil, nil, a.lifted
}

func (a *app) copySel() {
	src := a.float
	if src == nil {
		r := a.sel
		if r.Empty() {
			r = a.img.Rect
		}
		src = clone(a.img, r)
	}
	if err := ui.SetClipboardImage(src); err != nil {
		a.fail(err)
	}
}

func (a *app) deleteSel() {
	if a.float != nil {
		a.float = nil
		a.commit() // what was lifted is gone
		a.sel = image.Rectangle{}
		return
	}
	if a.sel.Empty() {
		return
	}
	a.begin()
	draw.Draw(a.img, a.sel, image.NewUniform(a.bg), image.Point{}, draw.Src)
	a.changed(a.sel)
	a.commit()
	a.sel = image.Rectangle{}
}

func (a *app) paste() {
	img, err := ui.ClipboardImage()
	if err != nil {
		a.fail(err)
		return
	}
	if img == nil {
		return
	}
	a.dropFloat(true)
	a.begin()
	a.tool = toolSelect
	a.float = clone(img, img.Bounds())
	a.sel, a.lifted = a.float.Rect, image.Rectangle{}
}

// --- Files -----------------------------------------------------------------------------------

func (a *app) fail(err error) { a.failText, a.failed = err.Error(), true }

func (a *app) load(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	a.setImage(clone(img, img.Bounds()))
	a.path = path
	return nil
}

func (a *app) saveTo(path string) error {
	a.dropFloat(true)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		err = jpeg.Encode(f, a.img, &jpeg.Options{Quality: 92})
	default:
		err = png.Encode(f, a.img)
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		a.path, a.savedAt = path, len(a.undo)
	}
	return err
}

var filters = []ui.FileFilter{
	{Name: "Pictures", Patterns: []string{"*.png", "*.jpg", "*.jpeg", "*.gif"}},
	{Name: "All files", Patterns: []string{"*"}},
}

func (a *app) open(u *ui.Ctx) {
	u.OpenFile(ui.FileDialog{Title: "Open a picture", Filters: filters}, func(paths []string, err error) {
		if err == nil && len(paths) > 0 {
			err = a.load(paths[0])
		}
		if err != nil {
			a.fail(err)
		}
	})
}

func (a *app) save(u *ui.Ctx, as bool) {
	if a.path != "" && !as {
		if err := a.saveTo(a.path); err != nil {
			a.fail(err)
		} else {
			u.Toast("Saved " + filepath.Base(a.path))
		}
		return
	}
	name := "picture.png"
	if a.path != "" {
		name = filepath.Base(a.path)
	}
	u.SaveFile(ui.FileDialog{Title: "Save the picture", Name: name, Filters: filters}, func(path string, err error) {
		if err == nil && path != "" {
			if filepath.Ext(path) == "" {
				path += ".png"
			}
			err = a.saveTo(path)
		}
		if err != nil {
			a.fail(err)
		}
	})
}

// --- Effects -----------------------------------------------------------------------------------

// remap makes a picture of w x h whose pixel (x, y) is at(x, y) of the old one
func remap(src *image.RGBA, w, h int, at func(x, y int) (int, int)) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			sx, sy := at(x, y)
			dst.SetRGBA(x, y, src.RGBAAt(sx, sy))
		}
	}
	return dst
}

func recolour(src *image.RGBA, f func(c color.RGBA) color.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Rect)
	for k := 0; k+3 < len(src.Pix); k += 4 {
		c := f(color.RGBA{src.Pix[k], src.Pix[k+1], src.Pix[k+2], src.Pix[k+3]})
		dst.Pix[k], dst.Pix[k+1], dst.Pix[k+2], dst.Pix[k+3] = c.R, c.G, c.B, c.A
	}
	return dst
}

func flipH(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	return remap(src, w, h, func(x, y int) (int, int) { return w - 1 - x, y })
}

func flipV(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	return remap(src, w, h, func(x, y int) (int, int) { return x, h - 1 - y })
}

func rotate(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	return remap(src, h, w, func(x, y int) (int, int) { return y, h - 1 - x })
}

func invert(src *image.RGBA) *image.RGBA {
	return recolour(src, func(c color.RGBA) color.RGBA { return color.RGBA{c.A - c.R, c.A - c.G, c.A - c.B, c.A} })
}

func grey(src *image.RGBA) *image.RGBA {
	return recolour(src, func(c color.RGBA) color.RGBA {
		y := uint8((299*int(c.R) + 587*int(c.G) + 114*int(c.B) + 500) / 1000)
		return color.RGBA{y, y, y, c.A}
	})
}

func blur(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	pass := func(src *image.RGBA, dx, dy int) *image.RGBA {
		dst := image.NewRGBA(src.Rect)
		for y := range h {
			for x := range w {
				var s [4]int
				n := 0
				for k := -2; k <= 2; k++ {
					px, py := x+k*dx, y+k*dy
					if px < 0 || py < 0 || px >= w || py >= h {
						continue
					}
					i := py*src.Stride + px*4
					for j := range s {
						s[j] += int(src.Pix[i+j])
					}
					n++
				}
				i := y*dst.Stride + x*4
				for j := range s {
					dst.Pix[i+j] = uint8(s[j] / n)
				}
			}
		}
		return dst
	}
	return pass(pass(src, 1, 0), 0, 1)
}

// --- The view -----------------------------------------------------------------------------------

func (a *app) zoomAt(k, x, y float64) {
	z := math.Max(0.1, math.Min(32, a.zoom*k))
	a.ox = x - (x-a.ox)*z/a.zoom
	a.oy = y - (y-a.oy)*z/a.zoom
	a.zoom = z
}

func (a *app) zoomFit() {
	w, h := float64(a.img.Rect.Dx()), float64(a.img.Rect.Dy())
	if a.cw < 10 || a.ch < 10 {
		return
	}
	a.zoom = math.Max(0.1, math.Min(1, math.Min((a.cw-20)/w, (a.ch-20)/h)))
	a.ox, a.oy = math.Round((a.cw-w*a.zoom)/2), math.Round((a.ch-h*a.zoom)/2)
	a.placed = true
}

func (a *app) view(u *ui.Ctx) {
	if !a.started { // as the desktop, at first
		a.started, a.dark = true, ui.SystemDark()
	}
	if a.dark != a.theme {
		a.theme = a.dark
		if a.dark {
			u.SetTheme(ui.DarkTheme())
		} else {
			u.SetTheme(ui.LightTheme())
		}
	}
	name := "untitled"
	if a.path != "" {
		name = filepath.Base(a.path)
	}
	if a.modified() {
		name = "• " + name
	}
	u.SetTitle(name + " — Paint")
	u.WindowPadding(0)

	a.keys(u)
	a.menu(u)
	a.toolbar(u)
	u.Weight(1).Spacing(0).Row(func() {
		u.Padding(4).Spacing(2).Align(ui.AlignFill).Col(func() {
			for k, t := range tools {
				if u.IconToggle(t.icon, t.name, a.tool == tool(k)) {
					a.setTool(tool(k))
				}
			}
			u.Spacer()
		})
		a.canvas(u)
		u.Size(244, 0).Padding(10).Align(ui.AlignFill).Col(func() { a.side(u) })
	})
	u.StatusBar(func() {
		pos := ""
		if a.over {
			pos = fmt.Sprintf("%d, %d", int(math.Floor(a.mx)), int(math.Floor(a.my)))
		}
		u.Size(90, 0).Label(pos)
		u.Labelf("%d × %d", a.img.Rect.Dx(), a.img.Rect.Dy())
		if !a.sel.Empty() {
			u.Labelf("selected %d × %d", a.sel.Dx(), a.sel.Dy())
		}
		u.Spacer()
		u.Labelf("%.0f%%", a.zoom*100)
	})
	a.dialogs(u)
}

func (a *app) setTool(t tool) {
	if a.tool == toolSelect && t != toolSelect {
		a.dropFloat(true)
		a.sel = image.Rectangle{}
	}
	a.tool, a.drawing = t, false
}

func (a *app) keys(u *ui.Ctx) {
	ctrl := ui.Mods{Ctrl: true}
	switch {
	case u.Shortcut(ui.KeyN, ctrl):
		a.newOpen = true
	case u.Shortcut(ui.KeyO, ctrl):
		a.open(u)
	case u.Shortcut(ui.KeyS, ctrl):
		a.save(u, false)
	case u.Shortcut(ui.KeyZ, ctrl):
		a.undoStep()
	case u.Shortcut(ui.KeyY, ctrl):
		a.redoStep()
	case u.Shortcut(ui.KeyA, ctrl):
		a.setTool(toolSelect)
		a.sel = a.img.Rect
	case u.Shortcut(ui.KeyC, ctrl):
		a.copySel()
	case u.Shortcut(ui.KeyX, ctrl):
		a.copySel()
		a.deleteSel()
	case u.Shortcut(ui.KeyV, ctrl):
		a.paste()
	case u.Shortcut(ui.KeyDelete, ui.Mods{}):
		a.deleteSel()
	case u.Shortcut(ui.KeyEsc, ui.Mods{}):
		a.dropFloat(true)
		a.sel, a.drawing = image.Rectangle{}, false
	case u.Shortcut(ui.Key0, ctrl):
		a.placed = false
	case u.Shortcut(ui.KeyLeftBracket, ui.Mods{}):
		a.size = math.Max(1, a.size-1)
	case u.Shortcut(ui.KeyRightBracket, ui.Mods{}):
		a.size = math.Min(100, a.size+1)
	case u.Shortcut(ui.KeyX, ui.Mods{}):
		a.fg, a.bg = a.bg, a.fg
	}
	for k, t := range tools {
		if u.Shortcut(t.key, ui.Mods{}) {
			a.setTool(tool(k))
		}
	}
	if files, ok := u.Dropped(); ok {
		if err := a.load(files[0]); err != nil {
			a.fail(err)
		}
	}
	if a.modified() {
		u.HoldShutdown("The picture is not saved")
	}
	if u.CloseRequested() {
		if a.modified() {
			a.askClose = true
		} else {
			u.Close()
		}
	}
}

func (a *app) menu(u *ui.Ctx) {
	u.MenuBar(func() {
		u.Menu("&File", func() {
			if u.MenuItem("&New…", "Ctrl+N") {
				a.newOpen = true
			}
			if u.MenuItem("&Open…", "Ctrl+O") {
				a.open(u)
			}
			if u.MenuItem("&Save", "Ctrl+S") {
				a.save(u, false)
			}
			if u.MenuItem("Save &as…", "") {
				a.save(u, true)
			}
			u.MenuSeparator()
			if u.MenuItem("&Print…", "") {
				a.print(u)
			}
		})
		u.Menu("&Edit", func() {
			if u.Enabled(len(a.undo) > 0 || a.float != nil).MenuItem("&Undo", "Ctrl+Z") {
				a.undoStep()
			}
			if u.Enabled(len(a.redo) > 0).MenuItem("&Redo", "Ctrl+Y") {
				a.redoStep()
			}
			u.MenuSeparator()
			if u.Enabled(!a.sel.Empty()).MenuItem("Cu&t", "Ctrl+X") {
				a.copySel()
				a.deleteSel()
			}
			if u.MenuItem("&Copy", "Ctrl+C") {
				a.copySel()
			}
			if u.MenuItem("&Paste", "Ctrl+V") {
				a.paste()
			}
			if u.Enabled(!a.sel.Empty()).MenuItem("&Delete", "Del") {
				a.deleteSel()
			}
		})
		u.Menu("&Image", func() {
			if u.Enabled(!a.sel.Empty() && a.float == nil).MenuItem("&Crop to the selection", "") {
				r := a.sel
				a.whole(func(src *image.RGBA) *image.RGBA { return clone(src, r) })
				a.placed = false
			}
			u.MenuSeparator()
			for _, e := range []struct {
				name string
				f    func(*image.RGBA) *image.RGBA
			}{{"Flip &horizontally", flipH}, {"Flip &vertically", flipV}, {"&Rotate", rotate}, {"&Invert", invert},
				{"&Grey", grey}, {"&Blur", blur}} {
				if u.MenuItem(e.name, "") {
					a.whole(e.f)
				}
			}
		})
		u.Menu("&View", func() {
			if u.MenuItem("Zoom &in", "Wheel") {
				a.zoomAt(1.25, a.cw/2, a.ch/2)
			}
			if u.MenuItem("Zoom &out", "Wheel") {
				a.zoomAt(0.8, a.cw/2, a.ch/2)
			}
			if u.MenuItem("&Fit", "Ctrl+0") {
				a.placed = false
			}
			u.MenuSeparator()
			u.MenuCheck("&Dark theme", "", &a.dark)
		})
	})
}

func (a *app) toolbar(u *ui.Ctx) {
	u.Toolbar(func() {
		if u.IconButton(ui.IconFile, "New (Ctrl+N)") {
			a.newOpen = true
		}
		if u.IconButton(ui.IconFolder, "Open (Ctrl+O)") {
			a.open(u)
		}
		if u.IconButton(ui.IconSave, "Save (Ctrl+S)") {
			a.save(u, false)
		}
		u.Separator()
		if u.Enabled(len(a.undo) > 0 || a.float != nil).IconButton(ui.IconUndo, "Undo (Ctrl+Z)") {
			a.undoStep()
		}
		if u.Enabled(len(a.redo) > 0).IconButton(ui.IconRedo, "Redo (Ctrl+Y)") {
			a.redoStep()
		}
		u.Separator()
		if u.IconButton(ui.IconZoomOut, "Zoom out") {
			a.zoomAt(0.8, a.cw/2, a.ch/2)
		}
		if u.IconButton(ui.IconZoomIn, "Zoom in") {
			a.zoomAt(1.25, a.cw/2, a.ch/2)
		}
		if u.IconButton(ui.IconZoomFit, "The whole picture (Ctrl+0)") {
			a.placed = false
		}
		u.Separator()
		u.Space(6)
		u.Label("Size:")
		u.Space(4)
		u.Size(140, 0).Slider("size", &a.size, 1, 100, 1)
		u.Size(30, 0).Labelf("%.0f", a.size)
		u.Space(8)
		u.Checkbox("Filled shapes", &a.filled)
	})
}

var palette = []color.NRGBA{
	{0, 0, 0, 255}, {127, 127, 127, 255}, {195, 195, 195, 255}, {255, 255, 255, 255},
	{136, 0, 21, 255}, {237, 28, 36, 255}, {255, 127, 39, 255}, {255, 242, 0, 255},
	{34, 177, 76, 255}, {181, 230, 29, 255}, {0, 162, 232, 255}, {153, 217, 234, 255},
	{63, 72, 204, 255}, {163, 73, 164, 255}, {255, 174, 201, 255}, {185, 122, 87, 255},
}

func (a *app) side(u *ui.Ctx) {
	u.Style(ui.Bold).Label("Colour")
	u.ColorPicker("fg", &a.fg)
	u.Spacing(2).Wrap(func() {
		for k, c := range palette {
			p, in := u.Size(24, 24).Canvas(fmt.Sprintf("colour%d", k))
			p.Rect(0, 0, 24, 24, 3, p.Theme().Border)
			p.Rect(1, 1, 22, 22, 2, c)
			if in.Pressed {
				a.fg = c
			}
			if in.RightPress {
				a.bg = c
			}
		}
	})
	u.Row(func() {
		u.Label("Background:")
		u.ColorButton("bg", &a.bg)
		if u.IconButton(ui.IconRefresh, "Swap the colours (X)") {
			a.fg, a.bg = a.bg, a.fg
		}
	})
	u.Color(u.Theme().DimText).Text("The right button draws with the background colour. The wheel zooms, the middle button moves the picture.")
	u.Spacer()
}

func (a *app) canvas(u *ui.Ctx) {
	p, in := u.Weight(1).Canvas("picture")
	a.cw, a.ch = p.Size()
	if !a.placed && a.cw > 10 {
		a.zoomFit()
	}
	if in.WheelFine != 0 {
		a.zoomAt(math.Pow(1.2, in.WheelFine), in.X, in.Y)
	}
	if in.Pinch != 1 || in.PanX != 0 || in.PanY != 0 { // two fingers
		a.ox += in.PanX
		a.oy += in.PanY
		a.zoomAt(in.Pinch, in.X, in.Y)
	}
	if in.MiddleDown || in.Down && a.tool == toolHand {
		a.ox += in.DX
		a.oy += in.DY
	}
	x, y := (in.X-a.ox)/a.zoom, (in.Y-a.oy)/a.zoom
	a.mx, a.my, a.over = x, y, in.Hovered
	second := in.RightDown || in.RightReleased
	switch {
	case in.Pressed || in.RightPress:
		a.press(x, y, in.RightPress)
	case in.Released || in.RightReleased:
		a.drag(x, y, second)
		a.release(x, y, in.Mods.Shift)
	case in.Down || in.RightDown:
		a.drag(x, y, second)
	}
	switch a.tool {
	case toolHand:
		u.SetCursor(ui.CursorMove)
	case toolSelect:
		u.SetCursor(ui.CursorCross)
		if image.Pt(int(x), int(y)).In(a.sel) {
			u.SetCursor(ui.CursorMove)
		}
	default:
		u.SetCursor(ui.CursorCross)
	}

	th := p.Theme()
	p.Rect(0, 0, a.cw, a.ch, 0, th.Track)
	w, h := float64(a.img.Rect.Dx())*a.zoom, float64(a.img.Rect.Dy())*a.zoom
	p.Rect(a.ox+3, a.oy+3, w, h, 0, color.NRGBA{0, 0, 0, 50})
	if a.zoom > 1 {
		p.ImagePixels(a.img, a.ox, a.oy, w, h)
	} else {
		p.Image(a.img, a.ox, a.oy, w, h)
	}

	p.Save()
	p.Translate(a.ox, a.oy)
	p.Scale(a.zoom, a.zoom)
	p.Clip(0, 0, float64(a.img.Rect.Dx()), float64(a.img.Rect.Dy()))
	if a.float != nil {
		p.ImagePixels(a.float, float64(a.sel.Min.X), float64(a.sel.Min.Y), float64(a.sel.Dx()), float64(a.sel.Dy()))
	}
	if a.drawing && (a.tool == toolLine || a.tool == toolRect || a.tool == toolEllipse) {
		sx, sy := a.constrain(x, y, in.Mods.Shift)
		a.shape(p, sx, sy)
	}
	p.Restore()
	if !a.sel.Empty() {
		var t ui.Path
		t.Rect(a.ox+float64(a.sel.Min.X)*a.zoom, a.oy+float64(a.sel.Min.Y)*a.zoom, float64(a.sel.Dx())*a.zoom, float64(a.sel.Dy())*a.zoom)
		p.Stroke(&t, ui.Stroke{Width: 1}, color.NRGBA{255, 255, 255, 255})
		p.Stroke(&t, ui.Stroke{Width: 1, Dash: []float64{4, 4}}, color.NRGBA{0, 0, 0, 255})
	}
	if in.Hovered && (a.tool == toolPen || a.tool == toolEraser) && a.size*a.zoom > 4 {
		p.StrokeCircle(in.X, in.Y, a.size*a.zoom/2, 1, color.NRGBA{128, 128, 128, 200})
	}
}

func (a *app) print(u *ui.Ctx) {
	img := clone(a.img, a.img.Rect)
	u.Print("Picture", func(w, h float64) int { return 1 }, func(_ int, p *ui.Painter) {
		w, h := p.Size()
		iw, ih := float64(img.Rect.Dx()), float64(img.Rect.Dy())
		k := math.Min(1, math.Min(w/iw, h/ih))
		p.Image(img, 0, 0, iw*k, ih*k)
	}, func(err error) {
		if err != nil && err != ui.ErrPrintCanceled {
			a.fail(err)
		}
	})
}

func (a *app) dialogs(u *ui.Ctx) {
	if u.Prompt("text", "Text", "It is written where you clicked:", &a.text, &a.textOpen) == ui.DialogAccept && a.text != "" {
		a.begin()
		a.changed(ui.DrawOn(a.img, func(p *ui.Painter) {
			p.TextStyle(a.x0, a.y0, a.text, a.fg, 0, math.Max(10, a.size*4))
		}))
		a.commit()
	}
	create := false
	res := u.Dialog("new", "New picture", &a.newOpen, func() {
		u.Grid(2, nil, func() {
			u.Label("Width:")
			u.Number("w", &a.newW, 1, 8000, 1)
			u.Label("Height:")
			u.Number("h", &a.newH, 1, 8000, 1)
		})
		if a.modified() {
			u.Label("The changes of this picture will be lost.")
		}
		u.Row(func() {
			u.Spacer()
			create = u.Primary().Button("Create")
			if u.Button("Cancel") {
				a.newOpen = false
			}
		})
	})
	if create || res == ui.DialogAccept {
		a.setImage(blank(int(a.newW), int(a.newH), a.bg))
		a.path, a.newOpen = "", false
	} else if res == ui.DialogCancel {
		a.newOpen = false
	}
	if u.Confirm("close", "Paint", "The picture has changes that are not saved.", "Close without saving", "Stay", &a.askClose) == ui.DialogAccept {
		u.Close()
	}
	u.Message("failed", "Error", a.failText, &a.failed)
}
