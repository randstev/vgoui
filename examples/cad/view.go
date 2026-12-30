package cad

import (
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/randstev/vgoui/ui"
)

// view is where the drawing is on a canvas: its point (cx, cy) in the
// middle, scale pixels to a millimetre
type view struct{ cx, cy, scale, w, h float64 }

func (v view) to(p pt) (float64, float64) {
	return v.w/2 + (p.x-v.cx)*v.scale, v.h/2 - (p.y-v.cy)*v.scale
}

func (v view) from(x, y float64) pt {
	return pt{v.cx + (x-v.w/2)/v.scale, v.cy - (y-v.h/2)/v.scale}
}

// transform makes the painter's units the drawing's
func (v view) transform(p *ui.Painter) {
	p.Translate(v.w/2, v.h/2)
	p.Scale(v.scale, -v.scale)
	p.Translate(-v.cx, -v.cy)
}

// draw draws the model; sel picks the entities drawn as selected
func (v view) draw(p *ui.Painter, m *model, sel map[int]bool) {
	a := v.from(0, v.h)
	b := v.from(v.w, 0)
	seen := box{a.x, a.y, b.x, b.y}
	p.Save()
	v.transform(p)
	for i := range m.ents {
		e := &m.ents[i]
		l := &m.layers[e.layer]
		if l.hidden || !seen.meets(e.bounds()) && e.kind != dim {
			continue
		}
		if sel != nil && !sel[i] {
			continue
		}
		col, w := l.col, -1.2
		if sel != nil {
			col, w = selColor, -2.5
		}
		v.entity(p, e, col, w)
	}
	p.Restore()
}

var selColor = color.NRGBA{0x4C, 0x9D, 0xFF, 255}

// entity draws one, with the transform set; a width below zero is in pixels
func (v view) entity(p *ui.Painter, e *entity, col color.NRGBA, w float64) {
	switch e.kind {
	case line:
		p.Line(e.p[0].x, e.p[0].y, e.p[1].x, e.p[1].y, w, col)
	case poly:
		var t ui.Path
		for _, q := range e.p {
			t.LineTo(q.x, q.y)
		}
		if e.closed {
			t.Close()
		}
		p.Stroke(&t, ui.Stroke{Width: w}, col)
	case circle:
		p.StrokeCircle(e.p[0].x, e.p[0].y, e.r, w, col)
	case arc:
		p.Arc(e.p[0].x, e.p[0].y, e.r, e.a0, e.a0+norm(e.a1-e.a0), w, col)
	case text:
		v.text(p, e.p[0], e.s, e.r, col)
	case dim:
		a, b := e.dimLine()
		p.Line(e.p[0].x, e.p[0].y, a.x, a.y, w, col)
		p.Line(e.p[1].x, e.p[1].y, b.x, b.y, w, col)
		p.Line(a.x, a.y, b.x, b.y, w, col)
		size := 4.0
		if a.dist(b) > 0 {
			ang := a.angle(b)
			for _, end := range []struct {
				at  pt
				ang float64
			}{{a, ang}, {b, ang + math.Pi}} {
				for _, d := range []float64{0.3, -0.3} {
					q := polar(end.at, size, end.ang+d)
					p.Line(end.at.x, end.at.y, q.x, q.y, w, col)
				}
			}
		}
		mid := a.add(b).mul(0.5)
		v.text(p, mid.add(pt{1, 1.5}), dimText(e), 5, col)
	}
}

// text writes s with its feet at the point: the text keeps its own way up
// though the drawing's y axis goes up
func (v view) text(p *ui.Painter, at pt, s string, height float64, col color.NRGBA) {
	size := height * v.scale / 0.72 // the height is of capital letters
	if size < 3 {
		return
	}
	p.Save()
	p.Translate(at.x, at.y)
	p.Scale(1/v.scale, -1/v.scale)
	p.TextStyle(0, -size*1.07, s, col, 0, size)
	p.Restore()
}

func (a *app) vw() view { return view{a.cx, a.cy, a.scale, a.w, a.h} }

func (a *app) fit() {
	b := a.m.bounds()
	if a.w < 20 || a.h < 20 {
		return
	}
	a.fitted = true
	if b.empty() {
		a.cx, a.cy, a.scale = 0, 0, 2
		return
	}
	defer func() { a.scale = math.Max(minScale, math.Min(maxScale, a.scale)) }()
	a.cx, a.cy = (b.x0+b.x1)/2, (b.y0+b.y1)/2
	a.scale = math.Min(a.w/math.Max(b.x1-b.x0, 1), a.h/math.Max(b.y1-b.y0, 1)) * 0.85
}

// What the drawing may be zoomed to: limit, the farthest a point can be,
// still fits
const minScale, maxScale = 1e-8, 1e4

func (a *app) zoomAt(k, x, y float64) {
	v := a.vw()
	at := v.from(x, y)
	a.scale = math.Max(minScale, math.Min(maxScale, a.scale*k))
	v = a.vw()
	q := v.from(x, y)
	a.cx += at.x - q.x
	a.cy += at.y - q.y
}

// gridStep is a round distance of some 25 pixels
func (a *app) gridStep() float64 {
	want := 25 / a.scale
	p := math.Pow(10, math.Floor(math.Log10(want)))
	for _, k := range []float64{1, 2, 5, 10} {
		if p*k >= want {
			return p * k
		}
	}
	return p * 10
}

// --- The window --------------------------------------------------------------------------

func (a *app) view(u *ui.Ctx) {
	a.passes++
	if a.passes == 1 {
		a.theme(u)
	}
	name := "untitled"
	if a.path != "" {
		name = filepath.Base(a.path)
	}
	if a.m.ver != a.savedVer {
		name = "• " + name
	}
	u.SetTitle(name + " — CAD")
	u.WindowPadding(0)
	a.keys(u)
	a.menu(u)
	a.toolbar(u)
	u.Weight(1).Spacing(0).Row(func() {
		u.Padding(4).Spacing(2).Align(ui.AlignFill).Col(func() {
			for k, t := range tools {
				if u.IconToggle(t.icon, t.name+" ("+strings.Fields(t.names)[len(strings.Fields(t.names))-1]+")", a.tool == tool(k)) {
					a.start(tool(k))
				}
			}
			u.Spacer()
		})
		u.Weight(1).Spacing(0).Align(ui.AlignFill).Col(func() {
			a.canvas(u)
			a.commandLine(u)
		})
		u.Size(230, 0).Align(ui.AlignFill).Scroll("side", func() {
			u.Padding(10).Col(func() { a.side(u) })
		})
	})
	u.StatusBar(func() {
		u.Size(170, 0).Labelf("%.2f, %.2f", a.cur.x, a.cur.y)
		for _, t := range []struct {
			name string
			v    *bool
		}{{"Snap", &a.snapOn}, {"Grid", &a.gridOn}, {"Grid snap", &a.gridSnap}, {"Ortho", &a.ort}} {
			if u.ToggleButton(t.name, *t.v) {
				*t.v = !*t.v
			}
		}
		u.Spacer()
		st := u.Stats()
		u.Labelf("%d entities, drawn in %.1f ms", len(a.m.ents), float64(st.Paint.Microseconds())/1000)
	})
	a.dialogs(u)
}

func (a *app) theme(u *ui.Ctx) {
	if a.dark {
		u.SetTheme(ui.DarkTheme())
	} else {
		u.SetTheme(ui.LightTheme())
	}
}

func (a *app) keys(u *ui.Ctx) {
	ctrl := ui.Mods{Ctrl: true}
	switch {
	case u.Shortcut(ui.KeyO, ctrl):
		a.open(u)
	case u.Shortcut(ui.KeyS, ctrl):
		a.save(u, false)
	case u.Shortcut(ui.KeyP, ctrl):
		a.print(u)
	case u.Shortcut(ui.KeyZ, ctrl):
		a.step(&a.undo, &a.redo)
	case u.Shortcut(ui.KeyY, ctrl):
		a.step(&a.redo, &a.undo)
	case u.Shortcut(ui.KeyA, ctrl):
		a.selectAll()
	case u.Shortcut(ui.KeyDelete, ui.Mods{}):
		a.deleteSel()
	case u.Shortcut(ui.KeyF3, ui.Mods{}):
		a.snapOn = !a.snapOn
	case u.Shortcut(ui.KeyF7, ui.Mods{}):
		a.gridOn = !a.gridOn
	case u.Shortcut(ui.KeyF8, ui.Mods{}):
		a.ort = !a.ort
	case u.Shortcut(ui.KeyF9, ui.Mods{}):
		a.gridSnap = !a.gridSnap
	case u.Shortcut(ui.KeyHome, ui.Mods{}):
		a.fitted = false
	}
	if files, ok := u.Dropped(); ok {
		if err := a.load(files[0]); err != nil {
			a.fail(err)
		}
	}
	if a.m.ver != a.savedVer {
		u.HoldShutdown("The drawing is not saved")
	}
	if u.CloseRequested() {
		if a.m.ver != a.savedVer {
			a.askClose = true
		} else {
			u.Close()
		}
	}
}

func (a *app) menu(u *ui.Ctx) {
	u.MenuBar(func() {
		u.Menu("&File", func() {
			if u.MenuItem("&New", "") {
				a.vers++
				a.m = newModel()
				a.m.ver, a.savedVer = a.vers, a.vers
				a.undo, a.redo, a.path, a.fitted, a.layer = nil, nil, "", false, 0
				a.selectNone()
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
			if u.MenuItem("&Print…", "Ctrl+P") {
				a.print(u)
			}
		})
		u.Menu("&Edit", func() {
			if u.Enabled(len(a.undo) > 0).MenuItem("&Undo", "Ctrl+Z") {
				a.step(&a.undo, &a.redo)
			}
			if u.Enabled(len(a.redo) > 0).MenuItem("&Redo", "Ctrl+Y") {
				a.step(&a.redo, &a.undo)
			}
			u.MenuSeparator()
			if u.MenuItem("Select &all", "Ctrl+A") {
				a.selectAll()
			}
			if u.Enabled(len(a.sel) > 0).MenuItem("&Delete", "Del") {
				a.deleteSel()
			}
			u.MenuSeparator()
			for _, t := range []tool{tMove, tCopy, tRotate, tScale} {
				if u.Enabled(len(a.sel) > 0).MenuItem(tools[t].name, "") {
					a.start(t)
				}
			}
		})
		u.Menu("&Draw", func() {
			for t := tLine; t <= tDim; t++ {
				if u.MenuItem(tools[t].name, "") {
					a.start(t)
				}
			}
			u.MenuSeparator()
			if u.MenuItem("20 000 lines", "") {
				a.stress()
			}
		})
		u.Menu("&View", func() {
			if u.MenuItem("The &whole drawing", "Home") {
				a.fitted = false
			}
			u.MenuCheck("&Snap to points", "F3", &a.snapOn)
			u.MenuCheck("&Grid", "F7", &a.gridOn)
			u.MenuCheck("&Ortho", "F8", &a.ort)
			u.MenuCheck("Snap to the g&rid", "F9", &a.gridSnap)
			u.MenuSeparator()
			if u.MenuCheck("&Dark theme", "", &a.dark) {
				a.theme(u)
			}
		})
	})
}

func (a *app) toolbar(u *ui.Ctx) {
	u.Toolbar(func() {
		if u.IconButton(ui.IconFolder, "Open (Ctrl+O)") {
			a.open(u)
		}
		if u.IconButton(ui.IconSave, "Save (Ctrl+S)") {
			a.save(u, false)
		}
		if u.IconButton(ui.IconPrint, "Print (Ctrl+P)") {
			a.print(u)
		}
		u.Separator()
		if u.Enabled(len(a.undo) > 0).IconButton(ui.IconUndo, "Undo (Ctrl+Z)") {
			a.step(&a.undo, &a.redo)
		}
		if u.Enabled(len(a.redo) > 0).IconButton(ui.IconRedo, "Redo (Ctrl+Y)") {
			a.step(&a.redo, &a.undo)
		}
		u.Separator()
		if u.IconButton(ui.IconZoomFit, "The whole drawing (Home)") {
			a.fitted = false
		}
		u.Separator()
		u.Space(6)
		u.Label("Layer:")
		u.Space(4)
		names := make([]string, len(a.m.layers))
		for i, l := range a.m.layers {
			names[i] = l.name
		}
		if u.Combo("layer", &a.layer, names) && len(a.sel) > 0 {
			a.transform(func(e entity) entity { e.layer = a.layer; return e }, false)
		}
	})
}

func (a *app) commandLine(u *ui.Ctx) {
	u.Padding(6).Row(func() {
		ask := "Command:"
		if t := tools[a.tool]; len(t.asks) > 0 {
			ask = t.name + ". " + t.asks[min(len(a.pts), len(t.asks)-1)] + ":"
		}
		u.Label(ask)
		u.Weight(1).Placeholder("line, circle… or 10,20  @5,0  @10<45").TextBox("command", &a.command)
		typing := u.Focused()
		if typing && u.Shortcut(ui.KeyEnter, ui.Mods{}) {
			s := a.command
			a.command, a.log = "", ""
			a.run(s)
			u.ClearFocus() // Del and Ctrl+Z are the drawing's again
		}
		if typing && u.Shortcut(ui.KeyEsc, ui.Mods{}) {
			a.command = ""
			a.cancel()
			u.ClearFocus()
		}
		if a.focusLine {
			a.focusLine = false
			u.Focus()
		}
		u.Color(u.Theme().DimText).Label(a.log)
	})
	if u.Shortcut(ui.KeyEsc, ui.Mods{}) {
		a.cancel()
	}
	if u.Shortcut(ui.KeyEnter, ui.Mods{}) {
		a.enter()
	}
	// letters typed over the drawing go to the command line
	if s, ok := u.Typed(); ok {
		a.command += s
		a.focusLine = true
	}
}

func (a *app) side(u *ui.Ctx) {
	u.Style(ui.Bold).Label("Layers")
	for i := range a.m.layers {
		u.ID(i, func() {
			l := &a.m.layers[i]
			u.Row(func() {
				icon, tip := ui.IconEye, "Hide the layer"
				if l.hidden {
					icon, tip = ui.IconEyeOff, "Show the layer"
				}
				if u.IconButton(icon, tip) {
					a.edit(func(m *model) { m.layers = slices.Clone(m.layers); m.layers[i].hidden = !m.layers[i].hidden })
				}
				col := l.col
				if u.Size(30, 20).ColorButton("color", &col) {
					l.col = col
					a.vers++
					a.m.ver = a.vers
				}
				if u.Weight(1).ToggleButton(l.name, i == a.layer) {
					a.layer = i
				}
			})
		})
	}
	if u.Icon(ui.IconAdd).Button("New layer") {
		a.edit(func(m *model) {
			m.layers = append(slices.Clone(m.layers), layer{name: fmt.Sprintf("Layer %d", len(m.layers)), col: ui.HSV(float64(len(m.layers)*67), 0.6, 1)})
		})
		a.layer = len(a.m.layers) - 1
	}
	u.Space(6)
	u.Style(ui.Bold).Label("Selected")
	switch len(a.sel) {
	case 0:
		u.Color(u.Theme().DimText).Text("Click an entity, or pull a window: to the right takes what is all inside, to the left what it touches.")
	case 1:
		for i := range a.sel {
			if i < len(a.m.ents) {
				a.properties(u, i)
			}
		}
	default:
		total := 0.0
		for i := range a.sel {
			if i < len(a.m.ents) {
				total += a.m.ents[i].length()
			}
		}
		u.Labelf("%d entities", len(a.sel))
		u.Labelf("Length: %.2f", total)
	}
}

// properties are the numbers of an entity, to be edited
func (a *app) properties(u *ui.Ctx, i int) {
	e := a.m.ents[i]
	u.Label(kindNames[e.kind])
	set := func(f func(e *entity)) {
		a.edit(func(m *model) {
			m.ents = slices.Clone(m.ents)
			c := m.ents[i].mapped(func(q pt) pt { return q })
			f(&c)
			m.ents[i] = c
		})
		a.selVer++
	}
	u.PushID(i)
	u.Grid(2, []float64{0, 1}, func() {
		num := func(name string, v, lo float64, f func(e *entity, v float64)) {
			u.Label(name)
			if u.Number(name, &v, lo, 1e6, 0.01) {
				set(func(e *entity) { f(e, v) })
			}
		}
		if len(e.p) <= 4 {
			for k, q := range e.p {
				num(fmt.Sprintf("X%d", k+1), q.x, -1e6, func(e *entity, v float64) { e.p[k].x = v })
				num(fmt.Sprintf("Y%d", k+1), q.y, -1e6, func(e *entity, v float64) { e.p[k].y = v })
			}
		} else {
			u.Label("Points")
			u.Labelf("%d", len(e.p))
		}
		if e.kind == circle || e.kind == arc || e.kind == text {
			name := "Radius"
			if e.kind == text {
				name = "Height"
			}
			num(name, e.r, 0.01, func(e *entity, v float64) { e.r = v })
		}
		if e.kind == text {
			u.Label("Text")
			if s := e.s; u.TextBox("text", &s) {
				set(func(e *entity) { e.s = s })
			}
		}
		u.Label("Length")
		u.Labelf("%.2f", e.length())
		if ar := e.area(); ar > 0 {
			u.Label("Area")
			u.Labelf("%.2f", ar)
		}
	})
	u.PopID()
}

func (a *app) canvas(u *ui.Ctx) {
	p, in := u.Weight(1).Canvas("drawing")
	a.w, a.h = p.Size()
	if !a.fitted {
		a.fit()
	}
	if in.WheelFine != 0 {
		a.zoomAt(math.Pow(1.2, in.WheelFine), in.X, in.Y)
	}
	if in.Pinch != 1 || in.PanX != 0 || in.PanY != 0 { // two fingers
		a.cx -= in.PanX / a.scale
		a.cy += in.PanY / a.scale
		a.zoomAt(in.Pinch, in.X, in.Y)
	}
	if in.MiddleDown {
		a.cx -= in.DX / a.scale
		a.cy += in.DY / a.scale
	}
	v := a.vw()
	a.over = in.Hovered
	a.follow(v.from(in.X, in.Y), in.Mods.Shift)
	if a.tool == tSelect {
		a.selecting(v, in)
	} else {
		a.inWin = false
		if in.Pressed {
			a.log = ""
			a.point(a.cur)
		}
	}
	if in.RightPress {
		a.enter()
	}
	u.SetCursor(ui.CursorCross)

	bg := color.NRGBA{0x1B, 0x1F, 0x24, 255}
	p.Rect(0, 0, a.w, a.h, 0, bg)
	if a.gridOn {
		a.grid(p, v)
	}
	// the drawing: run again when it or the view changes
	p.Layer([2]any{a.m.ver, v}, func(p *ui.Painter) { v.draw(p, a.m, nil) })
	p.Layer([3]any{a.m.ver, a.selVer, v}, func(p *ui.Painter) {
		if len(a.sel) > 0 {
			v.draw(p, a.m, a.sel)
		}
	})
	a.preview(p, v)
	if a.inWin {
		x0, y0 := v.to(a.winFrom)
		x1, y1 := in.X, in.Y
		col := color.NRGBA{0x4C, 0x9D, 0xFF, 255}
		if x1 < x0 {
			col = color.NRGBA{0x50, 0xD0, 0x70, 255}
		}
		fill := col
		fill.A = 40
		var t ui.Path
		t.Rect(x0, y0, x1-x0, y1-y0)
		p.Fill(&t, fill)
		p.Stroke(&t, ui.Stroke{Width: 1}, col)
	}
	if a.hasSnap && in.Hovered && a.tool != tSelect {
		x, y := v.to(a.snapped.at)
		mark := color.NRGBA{0xFF, 0xD0, 0x40, 255}
		p.StrokeRect(x-5, y-5, 10, 10, 0, 1.5, mark)
		p.Text(x+9, y+6, a.snapped.name, mark)
	}
	if in.Hovered {
		c := color.NRGBA{255, 255, 255, 50}
		x, y := v.to(a.cur)
		p.Line(x, 0, x, a.h, 1, c)
		p.Line(0, y, a.w, y, 1, c)
	}
}

// follow puts a.cur at the pointer, or at what it snaps to
func (a *app) follow(p pt, shift bool) {
	a.hasSnap = false
	if a.tool != tSelect && a.snapOn {
		if a.snapped, a.hasSnap = a.m.snapAt(p, 10/a.scale); a.hasSnap {
			a.cur = a.snapped.at
			return
		}
	}
	if n := len(a.pts); n > 0 && a.ort != shift { // along an axis from the last point
		last := a.pts[n-1]
		if math.Abs(p.x-last.x) > math.Abs(p.y-last.y) {
			p.y = last.y
		} else {
			p.x = last.x
		}
	}
	if a.gridSnap {
		g := a.gridStep()
		p = pt{math.Round(p.x/g) * g, math.Round(p.y/g) * g}
	}
	a.cur = p
}

// selecting handles the pointer while no command runs
func (a *app) selecting(v view, in ui.CanvasInput) {
	at := v.from(in.X, in.Y)
	switch {
	case in.Pressed:
		if i := a.m.pick(at, 6/a.scale); i >= 0 {
			if in.Mods.Shift && a.sel[i] {
				delete(a.sel, i)
			} else {
				a.sel[i] = true
			}
			a.selVer++
		} else {
			a.inWin, a.winFrom = true, at
		}
	case in.Released && a.inWin:
		a.inWin = false
		b := noBox.with(a.winFrom).with(at)
		if (b.x1-b.x0)*a.scale < 3 && (b.y1-b.y0)*a.scale < 3 {
			a.selectNone() // a click on nothing
			return
		}
		if !in.Mods.Shift {
			clear(a.sel)
		}
		for i := range a.m.ents {
			e := &a.m.ents[i]
			if a.m.layers[e.layer].hidden {
				continue
			}
			if b.holds(e.bounds()) || at.x < a.winFrom.x && e.crosses(b) {
				a.sel[i] = true
			}
		}
		a.selVer++
	}
}

func (a *app) grid(p *ui.Painter, v view) {
	g := a.gridStep()
	p.Layer(v, func(p *ui.Painter) {
		lo, hi := v.from(0, v.h), v.from(v.w, 0)
		minor, major := color.NRGBA{255, 255, 255, 14}, color.NRGBA{255, 255, 255, 32}
		first := math.Floor(lo.x / g)
		for n := range int((hi.x-lo.x)/g) + 2 {
			k := first + float64(n)
			x, _ := v.to(pt{k * g, 0})
			x = math.Round(x)
			p.Rect(x, 0, 1, v.h, 0, pickColor(math.Mod(k, 5) == 0, major, minor))
		}
		first = math.Floor(lo.y / g)
		for n := range int((hi.y-lo.y)/g) + 2 {
			k := first + float64(n)
			_, y := v.to(pt{0, k * g})
			y = math.Round(y)
			p.Rect(0, y, v.w, 1, 0, pickColor(math.Mod(k, 5) == 0, major, minor))
		}
	})
}

func pickColor(on bool, a, b color.NRGBA) color.NRGBA {
	if on {
		return a
	}
	return b
}

// preview draws what the command would make with the pointer's point
func (a *app) preview(p *ui.Painter, v view) {
	if a.tool == tSelect || len(a.pts) == 0 {
		return
	}
	q := append(slices.Clone(a.pts), a.cur)
	col := color.NRGBA{0xFF, 0xFF, 0xFF, 180}
	p.Save()
	defer p.Restore()
	v.transform(p)
	var e entity
	switch a.tool {
	case tLine, tPoly:
		e = entity{kind: poly, p: q}
	case tRect:
		e = entity{kind: poly, closed: true, p: []pt{q[0], {q[1].x, q[0].y}, q[1], {q[0].x, q[1].y}}}
	case tCircle:
		e = entity{kind: circle, p: q[:1], r: q[0].dist(q[1])}
	case tArc:
		e = entity{kind: poly, p: q}
		if len(q) == 3 {
			if x, err := arc3(q[0], q[1], q[2]); err == nil {
				e = x
			}
		}
	case tDim:
		e = entity{kind: dim, p: q}
		if len(q) == 2 {
			e = entity{kind: line, p: q}
		}
	case tMove, tCopy, tRotate, tScale:
		f := a.change(q[0], q[1])
		n := 0
		for i := range a.sel {
			if n++; n > 500 || i >= len(a.m.ents) {
				break
			}
			x := f(a.m.ents[i])
			v.entity(p, &x, col, -1)
		}
		e = entity{kind: line, p: q[:2]}
	default:
		return
	}
	v.entity(p, &e, col, -1)
}

func (a *app) dialogs(u *ui.Ctx) {
	if a.textOpen {
		switch u.Prompt("text", "Text", "", &a.textStr, &a.textOpen) {
		case ui.DialogAccept:
			if a.textStr != "" && len(a.pts) > 0 {
				a.add(entity{kind: text, p: a.pts[:1:1], r: a.textSize, s: a.textStr})
			}
			a.start(tSelect)
		case ui.DialogCancel:
			a.start(tSelect)
		}
	}
	u.Message("failed", "Error", a.failText, &a.failed)
	if u.Confirm("close", "CAD", "The drawing has changes that are not saved.", "Close without saving", "Stay", &a.askClose) == ui.DialogAccept {
		u.Close()
	}
}
