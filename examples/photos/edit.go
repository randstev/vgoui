package photos

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/randstev/vgoui/ui"
)

// editor is the edit of one photo: the sliders change e; a goroutine
// makes the preview from the picture as taken, and the latest one made is
// shown while the next is made
type editor struct {
	p        *photo
	e        edits
	base     *image.RGBA // the picture as taken
	preview  *image.RGBA
	dirty    bool // e changed since the preview was asked for
	running  bool
	gen      int // counts the editors: a preview of an old one is dropped
	cancel   context.CancelFunc
	cropping bool
	drag     int // the handle being dragged: 0..3 corners, 4..7 sides, 8 the inside; -1 none
	grabX    float64
	grabY    float64
	crop0    [4]float64
	view     ui.ImageView
	before   bool // the photo as taken, to compare
	made     int  // previews made, for the tests
}

func (a *app) startEdit() {
	p := a.focused()
	if p == nil {
		return
	}
	if a.mode == modeGrid {
		a.cur = a.grid.Cursor
	}
	if a.ed.cancel != nil {
		a.ed.cancel()
	}
	a.ed = editor{p: p, e: p.edit, drag: -1, gen: a.ed.gen + 1, dirty: true}
	if !a.ed.e.cropped {
		a.ed.e.crop = [4]float64{0, 0, 1, 1}
	}
	a.mode = modeEdit
}

func (a *app) endEdit(keep bool) {
	ed := &a.ed
	if ed.cancel != nil {
		ed.cancel()
	}
	if keep {
		e := ed.e
		e.cropped = e.crop != [4]float64{0, 0, 1, 1}
		if !e.cropped {
			e.crop = [4]float64{}
		}
		if e != ed.p.edit {
			ed.p.edit = e
			ed.p.ver++
		}
	}
	a.ed = editor{gen: ed.gen, drag: -1}
	a.mode = modeViewer
	a.iv = ui.ImageView{}
}

// develop makes a preview of the edits in a goroutine
func (a *app) develop(u *ui.Ctx) {
	ed := &a.ed
	ed.dirty, ed.running = false, true
	base, e, noCrop, gen := ed.base, ed.e, ed.cropping, ed.gen
	e.cropped = !noCrop && e.crop != [4]float64{0, 0, 1, 1}
	ctx, cancel := context.WithCancel(context.Background())
	ed.cancel = cancel
	go func() {
		m := develop(ctx, base, e, noCrop)
		ui.Post(func() {
			if a.ed.gen != gen {
				return
			}
			a.ed.running = false
			if m != nil {
				a.ed.preview = m
				a.ed.made++
			}
			u.Wake()
		})
	}()
}

func (a *app) editView(u *ui.Ctx, narrow bool) {
	ed := &a.ed
	p := ed.p
	th := u.Theme()
	if ed.base == nil {
		if m, ok := a.picture(u, p, false).(*image.RGBA); ok {
			ed.base, ed.dirty = m, true
		}
	}
	if ed.dirty && !ed.running && ed.base != nil {
		a.develop(u)
	}
	u.Toolbar(func() {
		if u.Button("Cancel") {
			a.endEdit(false)
		}
		u.Style(ui.Bold).Label("Editing " + p.name)
		u.Spacer()
		if ed.running {
			u.Size(16, 16).Spinner()
		}
		if u.ToggleButton("Before", ed.before) {
			ed.before = !ed.before
		}
		u.Tooltip("The photo as taken")
		if u.Button("Reset") {
			ed.e = edits{crop: [4]float64{0, 0, 1, 1}}
			ed.dirty = true
		}
		if u.Primary().Button("Done") {
			a.endEdit(true)
		}
	})
	if a.mode != modeEdit {
		return
	}
	u.Weight(1).Row(func() {
		a.dark0(u, func() {
			var img image.Image
			switch {
			case ed.before && ed.base != nil:
				img = ed.base
			case ed.preview != nil:
				img = ed.preview
			case ed.base != nil:
				img = ed.base
			}
			ed.view.NoDrag = ed.cropping
			ed.view.Margin = 0
			if ed.cropping {
				ed.view.Margin = 16 // room for the handles
			}
			pt, in := u.ImageView("edit-view", &ed.view, img)
			if img == nil {
				w, h := pt.Size()
				pt.TextIn(0, 0, w, h, "Loading…", th.DimText, ui.AlignCenter)
			} else if ed.cropping && !ed.before {
				a.cropTool(u, pt, in, img.Bounds())
			}
		})
		if !narrow {
			u.Size(280, 0).Look(ui.WidgetStyle{Fill: th.Control, Radius: -1}).Padding(12).Col(func() { a.editPanel(u) })
		}
	})
	if narrow {
		u.Size(0, 220).Scroll("edit-panel", func() { a.editPanel(u) })
	}
	if u.Shortcut(ui.KeyEsc, ui.Mods{}) {
		if ed.cropping {
			ed.cropping, ed.dirty = false, true
		} else {
			a.endEdit(false)
		}
	}
}

func (a *app) editPanel(u *ui.Ctx) {
	ed := &a.ed
	th := u.Theme()
	slider := func(name string, v *float64, lo, hi float64, show func(float64) string) {
		u.Row(func() {
			u.Label(name)
			u.Spacer()
			u.Color(th.DimText).Label(show(*v))
		})
		if u.Slider(name, v, lo, hi, 0) {
			ed.dirty = true
		}
	}
	u.Style(ui.Bold).Label("Light")
	slider("Exposure", &ed.e.exposure, -2, 2, func(v float64) string { return fmt.Sprintf("%+.2f EV", v) })
	slider("Contrast", &ed.e.contrast, -1, 1, percent)
	u.Separator()
	u.Style(ui.Bold).Label("Colour")
	slider("Saturation", &ed.e.saturation, -1, 1, percent)
	slider("Temperature", &ed.e.temperature, -1, 1, percent)
	u.Separator()
	u.Style(ui.Bold).Label("Crop and turn")
	u.Row(func() {
		if u.ToggleButton("Crop", ed.cropping) {
			ed.cropping, ed.dirty = !ed.cropping, true
		}
		if u.Button("Turn left") {
			ed.e.quarter = (ed.e.quarter + 3) % 4
			ed.e.crop, ed.dirty = [4]float64{0, 0, 1, 1}, true
		}
		if u.Button("Turn right") {
			ed.e.quarter = (ed.e.quarter + 1) % 4
			ed.e.crop, ed.dirty = [4]float64{0, 0, 1, 1}, true
		}
	})
	slider("Straighten", &ed.e.rotate, -45, 45, func(v float64) string { return fmt.Sprintf("%+.1f°", v) })
	if ed.cropping {
		u.Color(th.DimText).Text("Drag the corners or the sides; the inside moves the frame. Esc ends.")
	}
}

// cropTool draws the frame of the crop over the picture and lets the
// user move its handles
func (a *app) cropTool(u *ui.Ctx, pt *ui.Painter, in ui.CanvasInput, b image.Rectangle) {
	ed := &a.ed
	v := &ed.view
	c := &ed.e.crop
	iw, ih := float64(b.Dx()), float64(b.Dy())
	// the frame in the view
	x0, y0 := v.ToView(c[0]*iw, c[1]*ih)
	x1, y1 := v.ToView(c[2]*iw, c[3]*ih)
	handles := [8][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1},
		{(x0 + x1) / 2, y0}, {x1, (y0 + y1) / 2}, {(x0 + x1) / 2, y1}, {x0, (y0 + y1) / 2}}
	if in.Pressed {
		ed.drag = -1
		for k, h := range handles {
			if math.Abs(in.X-h[0]) < 12 && math.Abs(in.Y-h[1]) < 12 {
				ed.drag = k
				break
			}
		}
		if ed.drag < 0 && in.X > x0 && in.X < x1 && in.Y > y0 && in.Y < y1 {
			ed.drag = 8
		}
		ed.grabX, ed.grabY, ed.crop0 = in.X, in.Y, *c
	}
	if !in.Down {
		ed.drag = -1
	}
	if ed.drag >= 0 && (in.DX != 0 || in.DY != 0) {
		gx, gy := v.ToImage(ed.grabX, ed.grabY)
		px, py := v.ToImage(in.X, in.Y)
		dx, dy := (px-gx)/iw, (py-gy)/ih
		n := ed.crop0
		const least = 0.05
		moveX0 := func() { n[0] = math.Max(0, math.Min(n[0]+dx, n[2]-least)) }
		moveX1 := func() { n[2] = math.Min(1, math.Max(n[2]+dx, n[0]+least)) }
		moveY0 := func() { n[1] = math.Max(0, math.Min(n[1]+dy, n[3]-least)) }
		moveY1 := func() { n[3] = math.Min(1, math.Max(n[3]+dy, n[1]+least)) }
		switch ed.drag {
		case 0:
			moveX0()
			moveY0()
		case 1:
			moveX1()
			moveY0()
		case 2:
			moveX1()
			moveY1()
		case 3:
			moveX0()
			moveY1()
		case 4:
			moveY0()
		case 5:
			moveX1()
		case 6:
			moveY1()
		case 7:
			moveX0()
		case 8:
			w, h := n[2]-n[0], n[3]-n[1]
			n[0] = math.Max(0, math.Min(n[0]+dx, 1-w))
			n[1] = math.Max(0, math.Min(n[1]+dy, 1-h))
			n[2], n[3] = n[0]+w, n[1]+h
		}
		*c = n
		x0, y0 = v.ToView(c[0]*iw, c[1]*ih)
		x1, y1 = v.ToView(c[2]*iw, c[3]*ih)
	}
	// the rest is dimmed; on whole pixels, that the parts do not overlap
	x0, y0, x1, y1 = math.Round(x0), math.Round(y0), math.Round(x1), math.Round(y1)
	w, h := pt.Size()
	shade := color.NRGBA{0, 0, 0, 150}
	pt.Rect(0, 0, w, y0, 0, shade)
	pt.Rect(0, y1, w, h-y1, 0, shade)
	pt.Rect(0, y0, x0, y1-y0, 0, shade)
	pt.Rect(x1, y0, w-x1, y1-y0, 0, shade)
	white := color.NRGBA{255, 255, 255, 230}
	for k := 1; k < 3; k++ { // the thirds
		fx := x0 + (x1-x0)*float64(k)/3
		fy := y0 + (y1-y0)*float64(k)/3
		pt.Line(fx, y0, fx, y1, -1, color.NRGBA{255, 255, 255, 110})
		pt.Line(x0, fy, x1, fy, -1, color.NRGBA{255, 255, 255, 110})
	}
	pt.StrokeRect(x0, y0, x1-x0, y1-y0, 0, -1.5, white)
	for k := range 4 {
		hx, hy := []float64{x0, x1, x1, x0}[k], []float64{y0, y0, y1, y1}[k]
		pt.Rect(hx-5, hy-5, 10, 10, 2, white)
	}
	for _, hp := range [][2]float64{{(x0 + x1) / 2, y0}, {x1, (y0 + y1) / 2}, {(x0 + x1) / 2, y1}, {x0, (y0 + y1) / 2}} {
		pt.Rect(hp[0]-8, hp[1]-3, 16, 6, 3, white)
	}
	if ed.drag >= 0 {
		u.SetCursor(ui.CursorCross)
	}
}

// --- Export ---------------------------------------------------------------------------------

type exporter struct {
	open    bool
	format  int // JPEG, PNG
	size    int // of exportSizes
	quality float64
	folder  string
	running bool
	done    int
	total   int
	cancel  context.CancelFunc
	err     error
}

var exportSizes = []int{3000, 2048, 1024}

func (a *app) exportDialog(u *ui.Ctx) {
	x := &a.exp
	if !x.open {
		return
	}
	if x.folder == "" {
		x.folder = filepath.Join(os.TempDir(), "photos-export")
	}
	ps := a.selected()
	r := u.Dialog("export", "Export", &x.open, func() {
		u.Size(380, 0).Col(func() {
			if x.running {
				u.Labelf("Exporting %d of %d…", x.done+1, x.total)
				u.Progress(float64(x.done) / float64(max(x.total, 1)))
				u.Row(func() {
					u.Spacer()
					if u.Button("Stop") {
						x.cancel()
					}
				})
				return
			}
			u.Label(count(len(ps), "photo"))
			u.Grid(2, []float64{0, 1}, func() {
				u.Label("Format:")
				u.Segments("format", &x.format, []string{"JPEG", "PNG"})
				u.Label("Size:")
				u.Combo("size", &x.size, []string{"3000 pixels", "2048 pixels", "1024 pixels"})
				if x.format == 0 {
					u.Label("Quality:")
					u.Row(func() {
						u.Weight(1).Slider("quality", &x.quality, 40, 100, 1)
						u.Size(30, 0).Labelf("%.0f", x.quality)
					})
				}
				u.Label("Folder:")
				u.Row(func() {
					u.Weight(1).TextBox("folder", &x.folder)
					if u.Button("Choose…") {
						u.SelectFolder(ui.FileDialog{Title: "Export to"}, func(path string, err error) {
							if err == nil && path != "" {
								x.folder = path
							}
						})
					}
				})
			})
			if x.err != nil {
				u.Color(u.Theme().Danger).Text(x.err.Error())
			}
			u.Row(func() {
				u.Spacer()
				if u.Button("Cancel") {
					x.open = false
				}
				if u.Enabled(len(ps) > 0).Primary().Button("Export") {
					a.export(u, ps)
				}
			})
		})
	})
	switch r {
	case ui.DialogAccept:
		if !x.running && len(ps) > 0 {
			a.export(u, ps)
		}
	case ui.DialogCancel:
		if x.running {
			x.cancel()
		}
		x.open = false
	}
}

// export writes the photos as edited in a goroutine; the dialog shows how
// far it is
func (a *app) export(u *ui.Ctx, ps []*photo) {
	x := &a.exp
	snaps := make([]photo, len(ps))
	for k, p := range ps {
		snaps[k] = *p
	}
	format, long, quality, folder := x.format, exportSizes[x.size], int(x.quality), x.folder
	ctx, cancel := context.WithCancel(context.Background())
	x.running, x.done, x.total, x.cancel, x.err = true, 0, len(ps), cancel, nil
	go func() {
		err := os.MkdirAll(folder, 0o755)
		done := 0
		for k := range snaps {
			if err != nil || ctx.Err() != nil {
				break
			}
			p := &snaps[k]
			w, h := p.size()
			f := float64(long) / float64(max(w, h))
			m := render(ctx, p, int(float64(w)*f), int(float64(h)*f))
			if m != nil {
				m = develop(ctx, m, p.edit, false)
			}
			if m == nil {
				break
			}
			var b bytes.Buffer
			name := strings.TrimSuffix(p.name, filepath.Ext(p.name))
			if format == 0 {
				err = jpeg.Encode(&b, m, &jpeg.Options{Quality: quality})
				name += ".jpg"
			} else {
				err = png.Encode(&b, m)
				name += ".png"
			}
			if err == nil {
				err = os.WriteFile(filepath.Join(folder, name), b.Bytes(), 0o644)
			}
			done = k + 1
			ui.Post(func() {
				x.done = done
				u.Wake()
			})
		}
		ui.Post(func() {
			x.running, x.err = false, err
			if err == nil {
				x.open = false
				if ctx.Err() != nil {
					u.Toast(fmt.Sprintf("Stopped: %d exported", done))
				} else {
					u.Toast(fmt.Sprintf("%d exported to %s", done, folder))
				}
			}
			u.Wake()
		})
	}()
}

// count is n things in words: "1 photo", "3 photos"
func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
