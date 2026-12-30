package ui

import (
	"encoding/json"
	"fmt"
	"github.com/randstev/vgoui/internal/platform"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// ideShot saves a picture to $SHOTS, when it is set
func ideShot(t *testing.T, tt *Tester, name string) {
	t.Helper()
	if d := os.Getenv("SHOTS"); d != "" {
		if err := tt.SavePNG(filepath.Join(d, name+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFuzzy(t *testing.T) {
	cases := []struct {
		q, text string
		ok      bool
		at      []int
	}{
		{"fsv", "File: Save", true, []int{0, 6, 8}},
		{"", "anything", true, nil},
		{"xyz", "File: Save", false, nil},
		{"sf", "File: Save", false, nil}, // the order counts
		{"main", "cmd/server/main.go", true, []int{11, 12, 13, 14}},
		{"tgl", "toggleLineComment", true, []int{0, 2, 6}},
	}
	for _, c := range cases {
		s, at := Fuzzy(c.q, c.text)
		if (s > 0) != c.ok || c.at != nil && !reflect.DeepEqual(at, c.at) {
			t.Errorf("Fuzzy(%q, %q) = %d %v", c.q, c.text, s, at)
		}
	}
	// starts of words win over letters inside them
	a, _ := Fuzzy("gd", "Go to Definition")
	b, _ := Fuzzy("gd", "Toggle Word Wrap")
	if a <= b {
		t.Errorf("Go to Definition %d, Toggle Word Wrap %d", a, b)
	}
	// a name in a path is better than letters spread over the path
	a, _ = Fuzzy("dock", "ui/dock.go")
	b, _ = Fuzzy("dock", "internal/platform/decode_check.go")
	if a <= b {
		t.Errorf("ui/dock.go %d, decode_check %d", a, b)
	}
	// é and other letters of more than a byte: offsets in bytes
	if s, at := Fuzzy("éb", "café bébé"); s == 0 || !reflect.DeepEqual(at, []int{3, 6}) {
		t.Errorf("café: %d %v", s, at)
	}
	found := FuzzyFind("op", 3, func(i int) string { return []string{"Copy", "Open File", "Stop"}[i] })
	if len(found) != 3 || found[0].Index != 1 {
		t.Errorf("FuzzyFind: %+v", found)
	}
}

func TestChord(t *testing.T) {
	for _, s := range []string{"Ctrl+Shift+P", "Alt+F4", "Ctrl+,", "Ctrl+/", "F5", "Ctrl+Alt+Delete", "Shift+Up", "Ctrl+`"} {
		k, err := ParseChord(s)
		if err != nil || k.String() != s {
			t.Errorf("%q: %v %q", s, err, k.String())
		}
	}
	if k, _ := ParseChord("cmd+k"); k != (Chord{KeyK, Mods{Ctrl: true}}) {
		t.Errorf("cmd+k: %+v", k)
	}
	if _, err := ParseChord("Hyper+K"); err == nil {
		t.Error("Hyper")
	}
	b, _ := json.Marshal(map[string]Chord{"save": {KeyS, Mods{Ctrl: true}}})
	if string(b) != `{"save":"Ctrl+S"}` {
		t.Error(string(b))
	}
	var m map[string]Chord
	if err := json.Unmarshal(b, &m); err != nil || m["save"].Key != KeyS {
		t.Error(err, m)
	}
}

func TestKeyCapture(t *testing.T) {
	var k Chord
	got := 0
	changed := 0
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		if u.Shortcut(KeyP, Mods{Ctrl: true, Shift: true}) {
			got++
		}
		if u.Placeholder("None").KeyCapture("keys", &k) {
			changed++
		}
	})
	defer tt.Close()
	if !tt.Has("None") {
		t.Fatal(tt.Dump())
	}
	tt.Click("None")
	if !tt.Has(texts.PressKeys) {
		t.Fatal(tt.Dump())
	}
	tt.Key(KeyP, Mods{Ctrl: true, Shift: true})
	if got != 0 || changed != 1 || k != (Chord{KeyP, Mods{Ctrl: true, Shift: true}}) {
		t.Fatalf("got %d changed %d %+v", got, changed, k)
	}
	if !tt.Has(k.Shown()) {
		t.Fatal(tt.Dump())
	}
	tt.Key(KeyP, Mods{Ctrl: true, Shift: true}) // the field has let go: the program's
	if got != 1 {
		t.Fatal("the shortcut after the capture", got)
	}
	tt.Click(k.Shown())
	tt.Key(KeyEsc, Mods{})
	if k.IsZero() || changed != 1 {
		t.Fatal("Esc changed it")
	}
	tt.Click(k.Shown())
	tt.Key(KeyBackspace, Mods{})
	if !k.IsZero() || changed != 2 {
		t.Fatal("Backspace", k)
	}
}

func TestTabStrip(t *testing.T) {
	var tabs []Tab
	for i := range 30 {
		tabs = append(tabs, Tab{Title: fmt.Sprintf("file%02d.go", i), Dirty: i == 3})
	}
	tabs[0].Pinned = true
	sel := 0
	var last TabStripResult
	tt := NewTester(Options{Width: 600, Height: 200}, func(u *Ctx) {
		res := u.TabStrip("tabs", &sel, tabs)
		if res.Closed >= 0 {
			tabs = slices.Delete(tabs, res.Closed, res.Closed+1)
			sel = min(sel, len(tabs)-1)
		}
		if res.From >= 0 {
			tb := tabs[res.From]
			tabs = slices.Delete(tabs, res.From, res.From+1)
			tabs = slices.Insert(tabs, res.To, tb)
		}
		if res.Changed || res.Closed >= 0 || res.From >= 0 {
			last = res
		}
		u.Labelf("sel %d", sel)
	})
	defer tt.Close()
	ideShot(t, tt, "strip")
	if _, ok := tt.Find("file29.go"); ok {
		t.Fatal("the last tab is in view")
	}
	tt.Click("file02.go")
	if sel != 2 || !last.Changed {
		t.Fatal(sel, last)
	}
	// the chosen tab comes into view
	sel = 25
	tt.Ctx.Wake()
	tt.Settle()
	if _, ok := tt.Find("file25.go"); !ok {
		t.Fatal("file25 not shown\n" + tt.Dump())
	}
	if r, ok := tt.Find("file00.go"); !ok || r.Min.X != 10 {
		t.Fatal("the pinned tab scrolled away", r)
	}
	ideShot(t, tt, "strip-scrolled")
	// the middle button closes
	r, _ := tt.Find("file25.go")
	tt.Move(r.Min.X+10, r.Min.Y+5)
	tt.mouseDown(platform.MouseButtonMiddle, r.Min.X+10, r.Min.Y+5)
	tt.mouseUp(platform.MouseButtonMiddle, r.Min.X+10, r.Min.Y+5)
	if len(tabs) != 29 || slices.ContainsFunc(tabs, func(t Tab) bool { return t.Title == "file25.go" }) {
		t.Fatal("middle click", len(tabs))
	}
	// a drag moves a tab
	sel = 1
	tt.Ctx.Wake()
	tt.Settle()
	a, ok1 := tt.Find("file01.go")
	b, ok2 := tt.Find("file02.go")
	if !ok1 || !ok2 {
		t.Fatal("not shown\n" + tt.Dump())
	}
	tt.Drag(a.Min.X+20, a.Min.Y+8, b.Max.X-4, b.Min.Y+8)
	if tabs[2].Title != "file01.go" || last.From != 1 || last.To != 2 {
		t.Fatal(last, tabs[1].Title, tabs[2].Title)
	}
	// the list of all the tabs
	tt.Wheel(10)
	tt.Click("tabs") // the strip: then its button
	r, _ = tt.Find("tabs")
	tt.ClickAt(r.Max.X-10, r.Min.Y+10)
	if !tt.Has("file28.go") || !strings.Contains(tt.Dump(), "menu-item") {
		t.Fatal("no list\n" + tt.Dump())
	}
	ideShot(t, tt, "strip-list")
	tt.Click("file28.go")
	if tabs[sel].Title != "file28.go" {
		t.Fatal("picked", sel)
	}
}

func TestQuickPick(t *testing.T) {
	items := []PickItem{{Label: "File: Save", Keys: "Ctrl+S"}, {Label: "File: Open", Keys: "Ctrl+O"},
		{Label: "View: Toggle Terminal"}, {Label: "Go to Line", Detail: "editor"}}
	var p QuickPick
	picked := -1
	tt := NewTester(Options{Width: 700, Height: 400}, func(u *Ctx) {
		if u.Shortcut(KeyP, Mods{Ctrl: true, Shift: true}) {
			p.Open = true
		}
		u.Label("window")
		if k := u.QuickPick("palette", &p, items); k >= 0 {
			picked = k
		}
	})
	defer tt.Close()
	tt.Key(KeyP, Mods{Ctrl: true, Shift: true})
	if !tt.Has("File: Save") || !tt.Has("Go to Line") {
		t.Fatal(tt.Dump())
	}
	tt.Type("tt")
	ideShot(t, tt, "quickpick")
	if p.Query != "tt" || tt.Has("File: Save") || !tt.Has("View: Toggle Terminal") {
		t.Fatal(p.Query + "\n" + tt.Dump())
	}
	tt.Key(KeyEnter, Mods{})
	if picked != 2 || p.Open || p.Recent[0] != "View: Toggle Terminal" {
		t.Fatal(picked, p)
	}
	// recent first
	tt.Key(KeyP, Mods{Ctrl: true, Shift: true})
	if p.Query != "" {
		t.Fatal("the query stays", p.Query)
	}
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyEnter, Mods{})
	if picked != 0 {
		t.Fatal("down from the recent one:", picked)
	}
	// Esc closes; a click picks
	tt.Key(KeyP, Mods{Ctrl: true, Shift: true})
	tt.Key(KeyEsc, Mods{})
	if p.Open {
		t.Fatal("Esc")
	}
	tt.Key(KeyP, Mods{Ctrl: true, Shift: true})
	tt.Click("Go to Line")
	if picked != 3 || p.Open {
		t.Fatal("click", picked, tt.Dump())
	}
	tt.Key(KeyP, Mods{Ctrl: true, Shift: true})
	tt.Type("zzzz")
	if !tt.Has(texts.NoMatches) {
		t.Fatal(tt.Dump())
	}
	tt.Click("window")
	if p.Open {
		t.Fatal("a click outside")
	}
}

func testDock() *Dock {
	return &Dock{Root: &DockNode{Frac: 0.25, A: &DockNode{Tabs: []string{"Explorer", "Search"}},
		B: &DockNode{Vertical: true, Frac: 0.7, A: &DockNode{Tabs: []string{"a.go", "b.go"}, Area: "editors"},
			B: &DockNode{Tabs: []string{"Problems", "Output"}}}}}
}

func TestDock(t *testing.T) {
	d := testDock()
	var closed []string
	tt := NewTester(Options{Width: 900, Height: 600}, func(u *Ctx) {
		res := u.Dock("dock", d, func(name string) {
			if name == "" {
				u.Label("Welcome")
				return
			}
			u.Label("panel " + name)
			u.TextBox("field", new(string))
		})
		if res.Closed != "" {
			closed = append(closed, res.Closed)
			d.Remove(res.Closed)
		}
	})
	defer tt.Close()
	ideShot(t, tt, "dock")
	for _, s := range []string{"panel Explorer", "panel a.go", "panel Problems"} {
		if !tt.Has(s) {
			t.Fatal(s, tt.Dump())
		}
	}
	tt.Click("b.go")
	if !tt.Has("panel b.go") || d.Active != "b.go" || d.Current("editors") != "b.go" {
		t.Fatal(d.Active, tt.Dump())
	}
	// drag Output to the right side of the editors
	o, _ := tt.Find("Output")
	e, _ := tt.Find("panel b.go") // the label at the top left of the body
	tt.mouseMove(o.Min.X+20, o.Min.Y+8)
	tt.mouseDown(platform.MouseButtonLeft, o.Min.X+20, o.Min.Y+8)
	tt.mouseMove(o.Min.X+60, o.Min.Y-40)
	x, y := 860, e.Min.Y+100
	tt.mouseMove(x, y)
	ideShot(t, tt, "dock-drag")
	if !strings.Contains(tt.Dump(), "drag-label") {
		t.Fatal("no label\n" + tt.Dump())
	}
	tt.mouseUp(platform.MouseButtonLeft, x, y)
	g := d.Group("Output")
	if g == nil || len(g.Tabs) != 1 || d.Group("a.go") == g {
		t.Fatalf("Output: %+v", g)
	}
	if _, p := d.byID(g.ID); p == nil || p.Vertical || p.A.Sel != "b.go" {
		t.Fatalf("not right of the editors: %+v", p)
	}
	// Problems below the whole dock
	o, _ = tt.Find("Problems")
	tt.Drag(o.Min.X+20, o.Min.Y+8, 400, 586)
	if d.Root.B == nil || d.Root.B.Sel != "Problems" || !d.Root.Vertical {
		t.Fatalf("not at the bottom: %+v", d.Root)
	}
	ideShot(t, tt, "dock-dropped")
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var d2 Dock
	if err := json.Unmarshal(b, &d2); err != nil || !reflect.DeepEqual(d2.Names(), d.Names()) {
		t.Fatal(err, d2.Names(), d.Names())
	}
	// closing and opening again: in its place
	d.Remove("Output")
	if d.Has("Output") || d.Group("Problems") == nil {
		t.Fatal(d.Names())
	}
	d.Show("Output")
	if g := d.Group("Output"); g == nil || d.Group("a.go") == g || d.Group("Problems") == g {
		t.Fatalf("back: %+v", g)
	}
	// the last editor closed: its area stays, empty
	d.Remove("a.go")
	d.Remove("b.go")
	tt.Ctx.Wake()
	tt.Settle()
	if !tt.Has("Welcome") {
		t.Fatal(tt.Dump())
	}
	d.Add("c.go", "editors")
	if d.Area("c.go") != "editors" {
		t.Fatal(d.Area("c.go"))
	}
	_ = closed
}

func TestDockTree(t *testing.T) {
	d := testDock()
	d.Move("Search", "a.go", DockRight) // beside the editors, of the area of where it came from
	g := d.Group("Search")
	if g == nil || g.Area != "" || d.Group("a.go") == g {
		t.Fatalf("%+v", g)
	}
	d.Move("Search", "", DockBottom) // under all
	if d.Root.B.Sel != "Search" || !d.Root.Vertical {
		t.Fatalf("%+v", d.Root)
	}
	d.Move("Search", "Explorer", DockCenter)
	if d.Group("Search") != d.Group("Explorer") {
		t.Fatal("back")
	}
	// a layout read from a file of another version
	var d2 Dock
	if err := json.Unmarshal([]byte(`{"root":{"id":1,"a":{"id":2,"tabs":["x","old"]},"b":{"id":2,"tabs":["y","x"]}}}`), &d2); err != nil {
		t.Fatal(err)
	}
	d2.Clean(func(name string) bool { return name != "old" })
	if got := d2.Names(); !reflect.DeepEqual(got, []string{"x", "y"}) || d2.Root.Frac != 0.5 {
		t.Fatal(got, d2.Root.Frac)
	}
	d2.Remove("y")
	if d2.Root.IsSplit() || !reflect.DeepEqual(d2.Root.Tabs, []string{"x"}) {
		t.Fatalf("%+v", d2.Root)
	}
	d2.Show("y") // where it was: right of x
	if !d2.Root.IsSplit() || d2.Root.B.Sel != "y" {
		t.Fatalf("%+v", d2.Root)
	}
}

func TestDockKeysAndAccept(t *testing.T) {
	d := testDock()
	d.Accept = func(name, area string) bool { return (area == "editors") == strings.HasSuffix(name, ".go") }
	d.Show("a.go")
	tt := NewTester(Options{Width: 900, Height: 600}, func(u *Ctx) {
		u.Dock("dock", d, func(name string) { u.Label("panel " + name) })
	})
	defer tt.Close()
	tt.Key(KeyPageDown, Mods{Ctrl: true})
	if d.Group("a.go").Sel != "b.go" {
		t.Fatal("Ctrl+PageDown in the active group", d.Group("a.go").Sel)
	}
	// a panel dropped on the editors: refused
	s, _ := tt.Find("Search")
	e, _ := tt.Find("panel b.go")
	tt.Drag(s.Min.X+10, s.Min.Y+8, e.Min.X+150, e.Min.Y+150)
	if d.Area("Search") == "editors" {
		t.Fatal("Search in the editors")
	}
}

func TestEditorLines(t *testing.T) {
	var lines []string
	for i := range 200 {
		lines = append(lines, fmt.Sprint("line ", i))
	}
	doc := NewTextDoc(strings.Join(lines, "\n"))
	first, last := -2, -2
	to := -1
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Editor("ed", doc, &EditorOptions{})
		if to >= 0 {
			u.ScrollTo(to)
			to = -1
		}
		first, last = u.ShownLines()
	})
	defer tt.Close()
	if first != 0 || last < 5 || last > 30 {
		t.Fatal(first, last)
	}
	to = 100
	tt.Ctx.Wake()
	tt.Settle()
	if first != 100 {
		t.Fatal("scrolled to", first, last)
	}
	if a, c := doc.Selection(); a != (Pos{}) || c != (Pos{}) {
		t.Fatal("the caret moved", a, c)
	}
}
