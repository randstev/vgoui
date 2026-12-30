package cad

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randstev/vgoui/ui"
)

// open is the program with the drawing on a tester; at is where a point of
// the drawing is in the window
func open(t testing.TB, m *model) (*app, *ui.Tester, func(x, y float64) (int, int)) {
	a := newApp(m)
	tt := ui.NewTester(ui.Options{Width: 1200, Height: 800}, a.view)
	t.Cleanup(tt.Close)
	r, ok := tt.Find("drawing")
	if !ok {
		t.Fatal("no canvas")
	}
	tt.Render()
	return a, tt, func(x, y float64) (int, int) {
		px, py := a.vw().to(pt{x, y})
		return r.Min.X + int(math.Round(px)), r.Min.Y + int(math.Round(py))
	}
}

func shot(tt *ui.Tester, name string) {
	if dir := os.Getenv("VGOUI_SHOTS"); dir != "" {
		tt.SavePNG(filepath.Join(dir, name+".png"))
	}
}

// command types a line over the drawing
func command(tt *ui.Tester, lines ...string) {
	for _, s := range lines {
		tt.Type(s)
		tt.Key(ui.KeyEnter, ui.Mods{})
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestCommandLine(t *testing.T) {
	a, tt, _ := open(t, newModel())
	command(tt, "line", "10,20", "@30,0", "@10<90", "")
	if len(a.m.ents) != 2 {
		t.Fatalf("%d entities, log %q\n%s", len(a.m.ents), a.log, tt.Dump())
	}
	if e := a.m.ents[1]; e.p[0] != (pt{40, 20}) || !near(e.p[1].x, 40) || !near(e.p[1].y, 30) {
		t.Fatalf("%v", e)
	}
	if a.tool != tSelect {
		t.Fatal("the command did not end")
	}
	command(tt, "c", "0,0", "@5,0")
	if e := a.m.ents[2]; e.kind != circle || e.r != 5 {
		t.Fatalf("%v", e)
	}
	command(tt, "pl", "0,0", "10,0", "10,10", "c")
	if e := a.m.ents[3]; e.kind != poly || !e.closed || !near(e.area(), 50) {
		t.Fatalf("%v", e)
	}
	command(tt, "a", "10,0", "0,10", "-10,0")
	if e := a.m.ents[4]; e.kind != arc || !near(e.r, 10) || !near(e.length(), 10*math.Pi) {
		t.Fatalf("%v", e)
	}
	command(tt, "u")
	if len(a.m.ents) != 4 {
		t.Fatal("not undone")
	}
	command(tt, "nonsense")
	if !strings.Contains(a.log, "nonsense") {
		t.Fatal("no complaint")
	}
	command(tt, "line", "nan,1")
	if len(a.pts) != 0 {
		t.Fatal("took a point that is none")
	}
}

// Coordinates too large for the numbers must not hang the view
func TestFar(t *testing.T) {
	a, tt, _ := open(t, newModel())
	command(tt, "c", "1e30,0")
	if len(a.pts) != 0 || a.log == "" {
		t.Fatal("took a point too far")
	}
	tt.Key(ui.KeyEsc, ui.Mods{})
	command(tt, "line", "9e8,9e8", "@1,1", "")
	for range 30 {
		command(tt, "all", "sc", "0,0", "10")
	}
	if b := a.m.bounds(); len(a.m.ents) != 1 || b.x1 > 2*limit {
		t.Fatal(b)
	}
	command(tt, "z")
	tt.Render()
	command(tt, "line", "0,0", "0.001,0", "")
	tt.Move(500, 400)
	for range 100 {
		tt.Wheel(1)
	}
	tt.Render()
}

func TestMouse(t *testing.T) {
	m := newModel()
	m.ents = []entity{{kind: line, p: []pt{{0, 0}, {100, 0}}}, {kind: line, p: []pt{{50, -40}, {50, 60}}}}
	a, tt, at := open(t, m)
	shot(tt, "cad-empty")
	tt.Click("Line (l)")
	x, y := at(0, 0)
	tt.ClickAt(x+4, y-4) // snaps to the end
	x, y = at(50, 0)
	tt.ClickAt(x+3, y+3) // and to the crossing
	tt.Key(ui.KeyEsc, ui.Mods{})
	if len(a.m.ents) != 3 || a.m.ents[2].p[0] != (pt{0, 0}) || !near(a.m.ents[2].p[1].x, 50) || !near(a.m.ents[2].p[1].y, 0) {
		t.Fatalf("%+v", a.m.ents)
	}
	tt.Key(ui.KeyZ, ui.Mods{Ctrl: true})
	if len(a.m.ents) != 2 {
		t.Fatal("not undone")
	}
	// a window to the right takes what is inside, to the left what it touches
	x0, y0 := at(40, 66)
	x1, y1 := at(60, -46)
	tt.Drag(x0, y0, x1, y1)
	if len(a.sel) != 1 || !a.sel[1] {
		t.Fatal(a.sel)
	}
	tt.Drag(x1, y1, x0, y0)
	if len(a.sel) != 2 {
		t.Fatal(a.sel)
	}
	tt.Key(ui.KeyEsc, ui.Mods{})
	if len(a.sel) != 0 {
		t.Fatal("still selected")
	}
	// moving
	x, y = at(20, 0)
	tt.ClickAt(x, y)
	if len(a.sel) != 1 {
		t.Fatal("not picked")
	}
	command(tt, "m", "0,0", "0,25")
	if a.m.ents[0].p[1] != (pt{100, 25}) {
		t.Fatalf("%v", a.m.ents[0])
	}
	tt.Key(ui.KeyDelete, ui.Mods{})
	if len(a.m.ents) != 1 {
		t.Fatal("not deleted")
	}
}

func TestZoomAndPan(t *testing.T) {
	a, tt, at := open(t, sample())
	x, y := at(60, 50)
	before := a.scale
	tt.Move(x, y)
	tt.Wheel(1)
	if a.scale <= before {
		t.Fatal("no zoom")
	}
	if x1, y1 := at(60, 50); x1 != x || y1 != y {
		t.Fatalf("the point under the pointer moved: %d,%d to %d,%d", x, y, x1, y1)
	}
	tt.Key(ui.KeyHome, ui.Mods{})
	tt.Render()
	if math.Abs(a.scale-before) > 1e-9 {
		t.Fatal("not fitted")
	}
	shot(tt, "cad")
}

func TestLayersAndProperties(t *testing.T) {
	a, tt, at := open(t, sample())
	n := a.m.pick(pt{89, 38}, 1)
	if n < 0 || a.m.ents[n].kind != circle {
		t.Fatal("no circle there")
	}
	x, y := at(89, 38)
	tt.ClickAt(x, y)
	if !tt.Has("Radius") {
		t.Fatal(tt.Dump())
	}
	shot(tt, "cad-selected")
	tt.Click("New layer")
	if len(a.m.layers) != 5 || a.layer != 4 {
		t.Fatal("no layer")
	}
	tt.Click("Hide the layer")
	if !a.m.layers[0].hidden || a.m.pick(pt{89, 38}, 1) >= 0 {
		t.Fatal("the layer is not hidden")
	}
}

func TestDXF(t *testing.T) {
	m := sample()
	m.layers[1].hidden = true
	var b bytes.Buffer
	if err := m.writeDXF(&b); err != nil {
		t.Fatal(err)
	}
	back, err := readDXF(bytes.NewReader(b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(back.layers) != 4 || back.layers[1] != m.layers[1] {
		t.Fatalf("%v", back.layers)
	}
	for i, e := range m.ents {
		if e.kind == dim {
			break
		}
		g := back.ents[i]
		if g.kind != e.kind || g.layer != e.layer || len(g.p) != len(e.p) || !near(g.r, e.r) || g.closed != e.closed {
			t.Fatalf("%d: %v, want %v", i, g, e)
		}
	}
	light := "0\nSECTION\n2\nENTITIES\n0\nLWPOLYLINE\n8\nx\n70\n1\n10\n0\n20\n0\n10\n5\n20\n0\n10\n5\n20\n5\n0\nENDSEC\n0\nEOF\n"
	back, err = readDXF(strings.NewReader(light))
	if err != nil || len(back.ents) != 1 || len(back.ents[0].p) != 3 || !back.ents[0].closed {
		t.Fatal(back, err)
	}
	for _, bad := range []string{"", "hello", "0\n"} {
		if _, err := readDXF(strings.NewReader(bad)); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

func TestFiles(t *testing.T) {
	a, tt, _ := open(t, sample())
	path := filepath.Join(t.TempDir(), "a.dxf")
	if err := a.saveTo(path); err != nil {
		t.Fatal(err)
	}
	n := len(a.m.ents)
	tt.Drop([]string{path}, 500, 300)
	if len(a.m.ents) < n || len(a.undo) != 0 {
		t.Fatal("not loaded")
	}
	command(tt, "c", "0,0", "@5,0")
	tt.Key(ui.KeyS, ui.Mods{Ctrl: true})
	if a.m.ver != a.savedVer {
		t.Fatal("not saved")
	}
	tt.Drop([]string{path + "x"}, 500, 300)
	if !a.failed {
		t.Fatal("no error")
	}
}

func FuzzDXF(f *testing.F) {
	var b bytes.Buffer
	sample().writeDXF(&b)
	f.Add(b.String())
	f.Add("0\nSECTION\n2\nTABLES\n0\nLAYER\n2\nq\n62\n-3\n0\nEOF\n")
	f.Fuzz(func(t *testing.T, s string) {
		if m, err := readDXF(strings.NewReader(s)); err == nil {
			m.bounds()
			m.snapAt(pt{}, 10)
		}
	})
}

// The pointer moving over a drawing of 20 000 lines
func BenchmarkPointer(b *testing.B) {
	a, tt, _ := open(b, sample())
	a.stress()
	a.start(tLine)
	tt.Render()
	for i := 0; b.Loop(); i++ {
		tt.Move(300+i%300, 300+i%200)
		tt.Paint()
	}
}

// Zooming it: all is drawn again
func BenchmarkZoom(b *testing.B) {
	a, tt, _ := open(b, sample())
	a.stress()
	tt.Move(400, 400)
	tt.Render()
	for i := 0; b.Loop(); i++ {
		tt.Wheel(1 - 2*(i&1))
		tt.Paint()
	}
}
