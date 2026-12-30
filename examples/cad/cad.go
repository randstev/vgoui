// Package cad is a small system for technical drawings: lines, polylines,
// circles, arcs, texts and dimensions on layers, snapping, a command line,
// DXF files, printing.
//
//	go run . cad
//
// The drawing is a model in millimetres (model.go). The canvas shows it
// through the painter's transform inside a Layer: what is drawn is made
// again only when the model or the view changes, so a drawing of tens of
// thousands of lines does not slow the pointer's cross down.
package cad

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/randstev/vgoui/ui"
)

type tool int

const (
	tSelect tool = iota
	tLine
	tPoly
	tRect
	tCircle
	tArc
	tText
	tDim
	tMove
	tCopy
	tRotate
	tScale
)

// tools are the commands: their names on the command line, the points they
// ask for
var tools = []struct {
	icon  ui.Icon
	name  string
	names string // on the command line
	asks  []string
}{
	tSelect: {ui.IconSelect, "Select", "select s", nil},
	tLine:   {ui.IconLine, "Line", "line l", []string{"First point", "Next point (Enter ends)"}},
	tPoly:   {ui.IconPolyline, "Polyline", "polyline pline pl", []string{"First point", "Next point (Enter ends, C closes)"}},
	tRect:   {ui.IconRect, "Rectangle", "rectangle rect rec r", []string{"First corner", "Opposite corner"}},
	tCircle: {ui.IconEllipse, "Circle", "circle c", []string{"Center", "Radius or a point"}},
	tArc:    {ui.IconArc, "Arc", "arc a", []string{"Start", "A point on the arc", "End"}},
	tText:   {ui.IconText, "Text", "text t", []string{"Where"}},
	tDim:    {ui.IconRuler, "Dimension", "dimension dim d", []string{"First point", "Second point", "Where its line goes"}},
	tMove:   {ui.IconMove, "Move", "move m", []string{"From", "To"}},
	tCopy:   {ui.IconCopy, "Copy", "copy co cp", []string{"From", "To (Enter ends)"}},
	tRotate: {ui.IconRotate, "Rotate", "rotate ro", []string{"Center", "Angle or a point"}},
	tScale:  {ui.IconZoomFit, "Scale", "scale sc", []string{"Center", "Factor or a point"}},
}

type app struct {
	m          *model
	path       string
	undo, redo []model // the states before and after
	savedVer   int
	vers       int

	// the view: the point in the middle of the canvas, pixels to a millimetre
	cx, cy, scale float64
	w, h          float64
	fitted        bool
	dark          bool

	tool     tool
	lastTool tool
	pts      []pt
	cur      pt // the pointer in the drawing, snapped
	over     bool
	snapped  snap
	hasSnap  bool
	sel      map[int]bool
	selVer   int
	winFrom  pt
	inWin    bool

	layer                         int
	snapOn, gridOn, gridSnap, ort bool

	command   string
	log       string
	focusLine bool
	textOpen  bool
	textStr   string
	textSize  float64
	failed    bool
	failText  string
	askClose  bool
	passes    int
}

// New returns the view of one window with a sample drawing
func New() func(u *ui.Ctx) { return newApp(sample()).view }

func newApp(m *model) *app {
	return &app{m: m, scale: 1, sel: map[int]bool{}, dark: true, snapOn: true, gridOn: true, textSize: 5}
}

// --- The history ---------------------------------------------------------------------

// edit changes the drawing, a step of the history
func (a *app) edit(f func(m *model)) {
	a.undo = append(a.undo, model{slices.Clone(a.m.ents), slices.Clone(a.m.layers), a.m.ver})
	if len(a.undo) > 200 {
		a.undo = a.undo[1:]
	}
	a.redo = nil
	f(a.m)
	a.vers++
	a.m.ver = a.vers
}

func (a *app) step(from, to *[]model) {
	if n := len(*from); n > 0 {
		*to = append(*to, *a.m)
		m := (*from)[n-1]
		*from = (*from)[:n-1]
		a.m = &m
		clear(a.sel)
		a.selVer++
		a.layer = min(a.layer, len(m.layers)-1)
		a.cancel()
	}
}

func (a *app) add(e entity) {
	e.layer = a.layer
	a.edit(func(m *model) { m.ents = append(m.ents, e) })
}

func (a *app) deleteSel() {
	if len(a.sel) == 0 {
		return
	}
	n := len(a.sel)
	a.edit(func(m *model) {
		kept := make([]entity, 0, len(m.ents))
		for i, e := range m.ents {
			if !a.sel[i] {
				kept = append(kept, e)
			}
		}
		m.ents = kept
	})
	a.selectNone()
	a.log = fmt.Sprintf("%d deleted", n)
}

func (a *app) selectNone() {
	clear(a.sel)
	a.selVer++
}

// --- Commands ----------------------------------------------------------------------------

func (a *app) start(t tool) {
	a.pts = nil
	if (t == tMove || t == tCopy || t == tRotate || t == tScale) && len(a.sel) == 0 {
		a.log = "Select what to " + strings.ToLower(tools[t].name) + " first"
		t = tSelect
	}
	if t != tSelect {
		a.lastTool = t
	}
	a.tool = t
}

// cancel leaves the command; with none, the selection
func (a *app) cancel() {
	a.inWin = false
	if a.tool == tSelect && len(a.pts) == 0 {
		a.selectNone()
	}
	a.tool, a.pts = tSelect, nil
}

// enter ends the command, or starts the last one again
func (a *app) enter() {
	switch {
	case a.tool == tSelect:
		a.start(a.lastTool)
	case a.tool == tPoly && len(a.pts) > 1:
		a.add(entity{kind: poly, p: a.pts})
		a.start(tSelect)
	default:
		a.start(tSelect)
	}
}

// point gives the command its next point
func (a *app) point(p pt) {
	if !(math.Abs(p.x) <= limit && math.Abs(p.y) <= limit) {
		a.log = "Too far"
		return
	}
	a.pts = append(a.pts, p)
	q := a.pts
	n := len(q)
	done := n >= len(tools[a.tool].asks)
	switch a.tool {
	case tLine:
		if n == 2 {
			if q[0] != q[1] {
				a.add(entity{kind: line, p: []pt{q[0], q[1]}})
			}
			a.pts = []pt{q[1]}
		}
		return
	case tPoly:
		return
	case tRect:
		if n == 2 {
			a.add(entity{kind: poly, closed: true, p: []pt{q[0], {q[1].x, q[0].y}, q[1], {q[0].x, q[1].y}}})
		}
	case tCircle:
		if n == 2 && q[0] != q[1] {
			a.add(entity{kind: circle, p: q[:1:1], r: q[0].dist(q[1])})
		}
	case tArc:
		if n == 3 {
			e, err := arc3(q[0], q[1], q[2])
			if err != nil {
				a.log = err.Error()
			} else {
				a.add(e)
			}
		}
	case tText:
		a.textOpen = true
		return
	case tDim:
		if n == 3 {
			a.add(entity{kind: dim, p: slices.Clone(q)})
		}
	case tMove, tCopy, tRotate, tScale:
		if n == 2 {
			a.transform(a.change(q[0], q[1]), a.tool == tCopy)
			if a.tool == tCopy {
				a.pts = q[:1]
				return
			}
		}
	}
	if done {
		a.start(tSelect)
	}
}

// change is what the command being run does to an entity
func (a *app) change(from, to pt) func(e entity) entity {
	switch a.tool {
	case tRotate:
		ang := from.angle(to)
		return func(e entity) entity { return e.rotated(from, ang) }
	case tScale:
		k := math.Max(from.dist(to)/10, 1e-6) // 10 mm is as it was
		return func(e entity) entity { return e.scaled(from, k) }
	}
	return func(e entity) entity { return e.moved(to.sub(from)) }
}

func (a *app) transform(f func(e entity) entity, copies bool) {
	sel := a.sel
	for i := range sel {
		e := f(a.m.ents[i])
		if b := e.bounds(); !(b.x0 >= -limit && b.y0 >= -limit && b.x1 <= limit && b.y1 <= limit) || e.r < 0 || e.r > limit {
			a.log = "Too far, or too large"
			return
		}
	}
	a.edit(func(m *model) {
		m.ents = slices.Clone(m.ents)
		n := len(m.ents)
		for i := range n {
			if !sel[i] {
				continue
			}
			if copies {
				m.ents = append(m.ents, f(m.ents[i]))
			} else {
				m.ents[i] = f(m.ents[i])
			}
		}
	})
	a.selVer++
}

// run does a line of the command line: the name of a command, a point
// ("10,20", "@5,0" from the last one, "@10<45" by an angle) or a number
func (a *app) run(s string) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "":
		a.enter()
		return
	case "u", "undo":
		a.step(&a.undo, &a.redo)
		return
	case "redo":
		a.step(&a.redo, &a.undo)
		return
	case "e", "erase", "delete", "del":
		a.deleteSel()
		return
	case "z", "zoom", "fit":
		a.fitted = false
		return
	case "all":
		a.selectAll()
		return
	}
	if a.tool == tPoly && s == "c" && len(a.pts) > 2 {
		a.add(entity{kind: poly, closed: true, p: a.pts})
		a.start(tSelect)
		return
	}
	for k, t := range tools {
		if slices.Contains(strings.Fields(t.names), s) {
			a.start(tool(k))
			return
		}
	}
	if a.tool == tSelect {
		a.log = "Unknown command: " + s
		return
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil && len(a.pts) > 0 {
		last := a.pts[len(a.pts)-1]
		switch a.tool {
		case tRotate:
			a.point(polar(last, 10, v*math.Pi/180))
		case tScale:
			a.point(last.add(pt{v * 10, 0}))
		default: // so far towards the pointer
			a.point(polar(last, v, last.angle(a.cur)))
		}
		return
	}
	if p, ok := a.parsePoint(s); ok {
		a.point(p)
		return
	}
	a.log = "Not a point: " + s
}

func (a *app) parsePoint(s string) (pt, bool) {
	var base pt
	if strings.HasPrefix(s, "@") {
		s = s[1:]
		if n := len(a.pts); n > 0 {
			base = a.pts[n-1]
		}
	}
	num := func(s string) (float64, bool) {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
	}
	if l, r, ok := strings.Cut(s, "<"); ok {
		d, ok1 := num(l)
		g, ok2 := num(r)
		return polar(base, d, g*math.Pi/180), ok1 && ok2
	}
	l, r, ok := strings.Cut(s, ",")
	if !ok {
		return pt{}, false
	}
	x, ok1 := num(l)
	y, ok2 := num(r)
	return base.add(pt{x, y}), ok1 && ok2
}

func (a *app) selectAll() {
	for i := range a.m.ents {
		if !a.m.layers[a.m.ents[i].layer].hidden {
			a.sel[i] = true
		}
	}
	a.selVer++
}

// --- Files --------------------------------------------------------------------------------

func (a *app) fail(err error) { a.failText, a.failed = err.Error(), true }

func (a *app) load(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	m, err := readDXF(f)
	if err != nil {
		return err
	}
	a.vers++
	m.ver = a.vers
	a.m, a.undo, a.redo, a.path = m, nil, nil, path
	a.savedVer, a.layer, a.fitted = m.ver, 0, false
	a.selectNone()
	a.start(tSelect)
	return nil
}

func (a *app) saveTo(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = a.m.writeDXF(f)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		a.path, a.savedVer = path, a.m.ver
	}
	return err
}

var filters = []ui.FileFilter{{Name: "Drawings", Patterns: []string{"*.dxf"}}, {Name: "All files", Patterns: []string{"*"}}}

func (a *app) open(u *ui.Ctx) {
	u.OpenFile(ui.FileDialog{Title: "Open a drawing", Filters: filters}, func(paths []string, err error) {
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
	u.SaveFile(ui.FileDialog{Title: "Save the drawing", Name: "drawing.dxf", Filters: filters}, func(path string, err error) {
		if err == nil && path != "" {
			if filepath.Ext(path) == "" {
				path += ".dxf"
			}
			err = a.saveTo(path)
		}
		if err != nil {
			a.fail(err)
		}
	})
}

func (a *app) print(u *ui.Ctx) {
	m := model{slices.Clone(a.m.ents), slices.Clone(a.m.layers), 0}
	for i := range m.layers { // black on paper
		m.layers[i].col = color.NRGBA{0, 0, 0, 255}
	}
	u.Print("Drawing", func(w, h float64) int { return 1 }, func(_ int, p *ui.Painter) {
		w, h := p.Size()
		b := m.bounds()
		if b.empty() {
			return
		}
		v := view{(b.x0 + b.x1) / 2, (b.y0 + b.y1) / 2, math.Min(w/math.Max(b.x1-b.x0, 1), h/math.Max(b.y1-b.y0, 1)) * 0.95, w, h}
		v.draw(p, &m, nil)
	}, func(err error) {
		if err != nil && err != ui.ErrPrintCanceled {
			a.fail(err)
		}
	})
}

// sample is the drawing a new window shows: a room with a table
func sample() *model {
	m := newModel()
	add := func(l int, e entity) { e.layer = l; m.ents = append(m.ents, e) }
	rect := func(l int, x0, y0, x1, y1 float64) {
		add(l, entity{kind: poly, closed: true, p: []pt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}})
	}
	rect(1, 0, 0, 200, 140)
	rect(1, 6, 6, 194, 134)
	rect(0, 60, 50, 140, 90)
	for _, c := range []pt{{80, 38}, {120, 38}, {80, 102}, {120, 102}} {
		add(0, entity{kind: circle, p: []pt{c}, r: 9})
	}
	add(0, entity{kind: arc, p: []pt{{40, 6}}, r: 26, a0: math.Pi / 2, a1: math.Pi})
	add(0, entity{kind: line, p: []pt{{40, 6}, {40, 32}}})
	add(2, entity{kind: line, p: []pt{{-12, 70}, {212, 70}}})
	add(2, entity{kind: line, p: []pt{{100, -12}, {100, 152}}})
	add(3, entity{kind: dim, p: []pt{{0, 140}, {200, 140}, {100, 165}}})
	add(3, entity{kind: dim, p: []pt{{200, 0}, {200, 140}, {225, 70}}})
	add(0, entity{kind: text, p: []pt{{82, 66}}, r: 6, s: "Table"})
	return m
}

// stress adds a great many lines
func (a *app) stress() {
	a.edit(func(m *model) {
		for i := range 20000 {
			x, y := float64(i%200)*5, -200-float64(i/200)*5
			ang := float64(i) * 0.1
			m.ents = append(m.ents, entity{kind: line, p: []pt{{x, y}, polar(pt{x, y}, 4, ang)}, layer: i % len(m.layers)})
		}
	})
	a.fitted = false
	a.log = "20 000 lines added"
}
