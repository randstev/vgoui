package ide

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/ui"
)

func tester(t *testing.T, w, h int) (*app, *ui.Tester) {
	t.Helper()
	a := newApp("")
	a.req.fetch = func(method, url, body string) (int, string) { return fakeServer(method, url, body) }
	tt := ui.NewTester(ui.Options{Width: w, Height: h, Dialogs: ui.DialogsInside}, a.view)
	t.Cleanup(tt.Close)
	return a, tt
}

// shot saves a picture to $SHOTS, when it is set
func shot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if d := os.Getenv("SHOTS"); d != "" {
		if err := tt.SavePNG(filepath.Join(d, "ide-"+name+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

var ctrl = ui.Mods{Ctrl: true}
var ctrlShift = ui.Mods{Ctrl: true, Shift: true}

func mid(r image.Rectangle) (int, int) { return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2 }

// tab is the box of the tab of a dock's strip by its title
func tab(t *testing.T, tt *ui.Tester, title string) image.Rectangle {
	t.Helper()
	r, ok := tt.Find(title)
	if !ok {
		t.Fatalf("no tab %q\n%s", title, tt.Dump())
	}
	return r
}

func TestShots(t *testing.T) {
	a, tt := tester(t, 1280, 800)
	shot(t, tt, "start")
	for _, s := range []string{"Explorer", "main.go", "Problems", "Outline"} {
		if !tt.Has(s) && !strings.Contains(tt.Dump(), s) {
			t.Errorf("no %q", s)
		}
	}
	a.run(tt.Ctx, "openall")
	tt.Ctx.Wake()
	tt.Settle()
	if n := len(a.dock.Group(a.dock.Current(editors)).Tabs); n < 30 {
		t.Fatalf("%d editors", n)
	}
	shot(t, tt, "many-tabs")
	a.settings.Theme = "dark"
	tt.Ctx.Wake()
	tt.Settle()
	shot(t, tt, "dark")
	tt.Resize(720, 520)
	tt.Settle()
	shot(t, tt, "narrow")
}

func TestPalette(t *testing.T) {
	a, tt := tester(t, 1100, 700)
	if a.dock.Has(pTerminal) == false {
		t.Fatal("no terminal at first")
	}
	tt.Key(ui.KeyP, ctrlShift)
	if !a.palette.Open || !tt.Has("View: Toggle Terminal") {
		t.Fatal("no palette\n" + tt.Dump())
	}
	tt.Type("tgl term")
	shot(t, tt, "palette")
	tt.Key(ui.KeyEnter, ui.Mods{})
	if a.palette.Open || a.palette.Recent[0] != "View: Toggle Terminal" {
		t.Fatal("not run", a.palette.Recent)
	}
	// recent first, with its shortcut
	tt.Key(ui.KeyP, ctrlShift)
	r1, _ := tt.Find("View: Toggle Terminal")
	r2, _ := tt.Find("View: Command Palette")
	if r1.Min.Y >= r2.Min.Y {
		t.Fatal("the recent command is not first")
	}
	tt.Key(ui.KeyEsc, ui.Mods{})
	// quick open
	tt.Key(ui.KeyP, ctrl)
	tt.Type("ordrs")
	shot(t, tt, "quickopen")
	tt.Key(ui.KeyEnter, ui.Mods{})
	if c := a.dock.Current(editors); !strings.HasSuffix(c, "orders.go") {
		t.Fatal("opened", c)
	}
}

func TestDocking(t *testing.T) {
	a, tt := tester(t, 1280, 800)
	// Outline into the group at the bottom, then beside the whole dock on the right
	o := tab(t, tt, "Outline")
	p := tab(t, tt, "Problems")
	x0, y0 := mid(o)
	tt.Move(x0, y0)
	tt.Ctx.Wake()
	tt.Drag(x0, y0, p.Max.X+4, (p.Min.Y+p.Max.Y)/2)
	if g := a.dock.Group(pOutline); g == nil || !strings.Contains(strings.Join(g.Tabs, ","), pProblems) {
		t.Fatalf("Outline not with Problems: %v", a.dock.Names())
	}
	// an editor to the right of the editors: a split, drawn while dragged
	a.dock.Remove(pExplorer) // its tree has a routes.go too
	tt.Ctx.Wake()
	tt.Settle()
	e := tab(t, tt, "routes.go")
	x0, y0 = mid(e)
	w, h := tt.Ctx.WindowSize()
	_ = h
	tt.Press(x0, y0)
	tt.Move(x0+30, y0+40)
	tt.Move(w-60, y0+200)
	shot(t, tt, "drag-split")
	tt.Release(w-60, y0+200)
	g1, g2 := a.dock.Group(filePfx+"api/routes.go"), a.dock.Group(filePfx+"cmd/server/main.go")
	if g1 == nil || g1 == g2 || g1.Area != editors {
		t.Fatalf("no split: %+v %+v", g1, g2)
	}
	shot(t, tt, "split")
	// a panel is not taken into the editors
	s := tab(t, tt, "Search")
	x0, y0 = mid(s)
	tt.Drag(x0, y0, w/2, 300)
	if a.dock.Area(pSearch) == editors {
		t.Fatal("Search went into the editors")
	}
	// the Request panel beside the whole dock, by its right edge; shown while dragged
	r := tab(t, tt, "Request")
	x0, y0 = mid(r)
	tt.Press(x0, y0)
	tt.Move(x0+20, y0-30)
	tt.Move(w-6, 400)
	shot(t, tt, "drag-edge")
	tt.Release(w-6, 400)
	if a.dock.Root.B == nil || a.dock.Root.B.Sel != pRequest {
		t.Fatalf("Request not on the right: %+v", a.dock.Root.B)
	}
	// the layout as JSON, and back
	b, err := json.Marshal(&a.dock)
	if err != nil {
		t.Fatal(err)
	}
	var d ui.Dock
	if err := json.Unmarshal(b, &d); err != nil || strings.Join(d.Names(), ",") != strings.Join(a.dock.Names(), ",") {
		t.Fatal(err, d.Names())
	}
	// closed and opened again where it was
	a.togglePanel(pRequest)
	a.togglePanel(pRequest)
	if a.dock.Root.B == nil || a.dock.Root.B.Sel != pRequest {
		t.Fatalf("Request not back on the right: %s", b)
	}
}

func TestKeys(t *testing.T) {
	a, tt := tester(t, 1100, 760)
	tt.Key(ui.KeyK, ui.Mods{Ctrl: true, Alt: true})
	if !tt.Has("Keyboard Shortcuts") {
		t.Fatal("no shortcuts\n" + tt.Dump())
	}
	tt.Click("filter")
	tt.Type("outline")
	tt.Click("—") // the shortcut of View: Show Outline, none
	tt.Key(ui.KeyE, ctrlShift)
	if k := a.chord("outline"); k.String() != "Ctrl+Shift+E" {
		t.Fatal("recorded", k)
	}
	if !strings.Contains(tt.Dump(), "also View: Show Explorer") {
		t.Fatal("no conflict\n" + tt.Dump())
	}
	shot(t, tt, "keys")
	// the shortcut works (for both: the first in the list wins)
	a.dock.Remove(pOutline)
	tt.Click("filter")
	tt.Key(ui.KeyEsc, ui.Mods{})
	tt.Click("Keyboard Shortcuts")
	tt.Key(ui.KeyE, ctrlShift)
	if !a.dock.Has(pExplorer) {
		t.Fatal("explorer")
	}
}

func TestSettings(t *testing.T) {
	a, tt := tester(t, 1100, 700)
	tt.Key(ui.KeyComma, ctrl)
	if c := a.dock.Current(editors); c != filePfx+settingsP {
		t.Fatal(c)
	}
	d := a.docs[settingsP]
	d.SetText(strings.Replace(d.Text(), `"tabSize": 4`, `"tabSize": 4,
  "colour": "red"`, 1))
	tt.Ctx.Wake()
	tt.Settle()
	if a.settingsErr == "" || !tt.Has("Settings: error") || !tt.Has("no setting colour") {
		t.Fatal(a.settingsErr, tt.Dump())
	}
	shot(t, tt, "settings-error")
	d.SetText(strings.Replace(defaultSettings, `"system"`, `"dark"`, 1))
	tt.Ctx.Wake()
	tt.Settle()
	if a.settingsErr != "" || a.settings.Theme != "dark" {
		t.Fatal(a.settingsErr, a.settings)
	}
}

func TestRequest(t *testing.T) {
	a, tt := tester(t, 1100, 760)
	tt.Click("Request")
	tt.Click("Send")
	for k := 0; k < 100 && a.req.busy; k++ {
		time.Sleep(5 * time.Millisecond)
		tt.Settle()
	}
	if a.req.status != "200 OK" || !tt.Has("count: 4") {
		t.Fatal(a.req.status, tt.Dump())
	}
	shot(t, tt, "rest")
	tt.Click("SQL")
	tt.Click("Run")
	if len(a.req.rows) != 2 {
		t.Fatal("rows", a.req.rows, a.req.sqlErr)
	}
	shot(t, tt, "sql")
}

func TestSecondWindow(t *testing.T) {
	a, tt := tester(t, 1100, 700)
	var t2 *ui.Tester
	a.openWin = func(opts ui.Options, view func(u *ui.Ctx)) {
		t2 = ui.NewTester(opts, view)
	}
	a.detach(pTerminal)
	if t2 == nil || a.dock.Has(pTerminal) || !a.dock2.Has(pTerminal) {
		t.Fatal("not detached")
	}
	defer t2.Close()
	t2.Click("cmdline")
	t2.Type("echo hi")
	t2.Key(ui.KeyEnter, ui.Mods{})
	if a.term[len(a.term)-1] != "hi" {
		t.Fatal(a.term)
	}
	// the main window sees the same data
	a.dock.Show(pOutput)
	tt.Settle()
	t2.Click("Back to the main window")
	if !a.dock.Has(pTerminal) || a.win2 != nil {
		t.Fatal("not back")
	}
}
