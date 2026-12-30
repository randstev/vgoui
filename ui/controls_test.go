package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"
)

func wantPass(t *testing.T, what string, ok bool) {
	t.Helper()
	if !ok {
		t.Error(what)
	}
}

func TestToggles(t *testing.T) {
	sw, tog, icon, seg, links, open := false, false, false, 0, 0, false
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) {
		u.Switch("Wi-Fi", &sw)
		if u.ToggleButton("Bold", tog) {
			tog = !tog
		}
		if u.IconToggle(IconPen, "Pen", icon) {
			icon = !icon
		}
		u.Segments("seg", &seg, []string{"Day", "Week", "Month"})
		if u.Link("more") {
			links++
		}
		u.Foldout("Details", &open, func() { u.Label("inside") })
		u.Spinner()
		u.Progress(-1)
	})
	defer tt.Close()
	tt.Click("Wi-Fi")
	tt.Click("Bold")
	tt.Click("Pen")
	tt.Click("more")
	r, _ := tt.Find("seg")
	tt.ClickAt(r.Max.X-5, r.Min.Y+5)
	wantPass(t, "switch", sw)
	wantPass(t, "toggle", tog)
	wantPass(t, "icon toggle", icon)
	wantPass(t, "link", links == 1)
	wantPass(t, "segments", seg == 2)
	tt.Key(KeyLeft, Mods{})
	wantPass(t, "segments by the keys", seg == 1)
	wantPass(t, "folded", !tt.Has("inside"))
	tt.Click("Details")
	wantPass(t, "unfolded", tt.Has("inside"))
	tt.Key(KeyLeft, Mods{})
	wantPass(t, "folded by the key", !tt.Has("inside"))
	wantPass(t, "the icon is on in the dump", strings.Contains(tt.Dump(), `icon-button "Pen"`) && strings.Contains(tt.Dump(), " on"))
	tt.Render()
}

func TestBarsAcross(t *testing.T) {
	tt := NewTester(Options{Width: 500, Height: 400}, func(u *Ctx) {
		u.MenuBar(func() { u.Menu("File", func() {}) })
		u.Toolbar(func() { u.IconButton(IconSave, "Save") })
		u.Weight(1).Canvas("c")
		u.StatusBar(func() { u.Label("Ready") })
	})
	defer tt.Close()
	var tb, st, cv *node
	for i := range tt.Ctx.shown.nodes {
		switch n := &tt.Ctx.shown.nodes[i]; n.kind {
		case kToolbar:
			tb = n
		case kStatusBar:
			st = n
		case kCanvas:
			cv = n
		}
	}
	if tb.r.Min.X != 0 || tb.r.Max.X != 500 || st.r.Min.X != 0 || st.r.Max.Y != 400 {
		t.Errorf("bars at %v and %v", tb.r, st.r)
	}
	if cv.r.Min.Y != tb.r.Max.Y+10 || cv.r.Max.Y != st.r.Min.Y-10 || cv.r.Min.X != 10 {
		t.Errorf("the rest at %v", cv.r)
	}
}

func TestWrap(t *testing.T) {
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Wrap(func() {
			for _, s := range strings.Fields("alpha bravo charlie delta echo foxtrot golf") {
				u.Button(s)
			}
		})
		u.Label("below")
	})
	defer tt.Close()
	a, _ := tt.Find("alpha")
	g, _ := tt.Find("golf")
	b, _ := tt.Find("below")
	if g.Min.Y <= a.Min.Y || g.Max.X > 300 || b.Min.Y < g.Max.Y {
		t.Errorf("alpha %v golf %v below %v", a, g, b)
	}
	tt.Resize(900, 300)
	a, _ = tt.Find("alpha")
	g, _ = tt.Find("golf")
	if a.Min.Y != g.Min.Y {
		t.Error("not one row in a wide window")
	}
}

func TestScrollXY(t *testing.T) {
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.ScrollXY("s", func() {
			for range 30 {
				u.Label(strings.Repeat("wide ", 40))
			}
			u.Button("end")
		})
	})
	defer tt.Close()
	tt.Move(100, 100)
	tt.Wheel(-100)
	r, _ := tt.Find("end")
	if r.Max.Y > 190 {
		t.Errorf("not at the end: %v", r)
	}
	tt.Hold(Mods{Shift: true})
	tt.Wheel(-100)
	tt.Hold(Mods{})
	r, _ = tt.Find("end")
	if r.Min.X >= 0 {
		t.Errorf("not scrolled aside: %v", r)
	}
	tt.Drag(20, 186, 5, 186) // the bar below, from where it is not: nothing breaks
	tt.Render()
}

func TestPasswordAndHint(t *testing.T) {
	pw, name := "", ""
	tt := NewTester(Options{}, func(u *Ctx) {
		u.Placeholder("type here").Password("pw", &pw)
		u.Placeholder("your name").TextBox("name", &name)
	})
	defer tt.Close()
	empty := ink(tt.Render())
	tt.Click("pw")
	tt.Type("пароль1")
	if pw != "пароль1" {
		t.Fatalf("%q", pw)
	}
	d := tt.Dump()
	if strings.Contains(d, "пароль") || !strings.Contains(d, "•••••••") {
		t.Errorf("the dump shows it:\n%s", d)
	}
	SetClipboard("old")
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Key(KeyC, Mods{Ctrl: true})
	tt.Key(KeyX, Mods{Ctrl: true})
	if s, _ := Clipboard(); s != "old" || pw != "пароль1" {
		t.Error("a password was copied")
	}
	tt.Key(KeyEnd, Mods{})
	tt.Key(KeyBackspace, Mods{})
	r, _ := tt.Find("pw")
	tt.ClickAt(r.Min.X+3, r.Min.Y+10)
	tt.Type("X")
	if pw != "Xпароль" {
		t.Errorf("%q", pw)
	}
	if empty == 0 {
		t.Error("nothing drawn")
	}
}

func TestTextArea(t *testing.T) {
	text := "one\ntwo"
	other := ""
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.TextArea("notes", &text)
		u.TextBox("other", &other)
	})
	defer tt.Close()
	tt.Click("notes")
	tt.Key(KeyEnd, Mods{Ctrl: true})
	tt.Key(KeyEnter, Mods{})
	tt.Type("three")
	if text != "one\ntwo\nthree" {
		t.Errorf("%q", text)
	}
	tt.Key(KeyTab, Mods{})
	tt.Type("z")
	if other != "z" || text != "one\ntwo\nthree" {
		t.Error("Tab did not move the focus")
	}
	text = "new"
	tt.Click("notes")
	tt.Key(KeyEnd, Mods{Ctrl: true})
	tt.Type("!")
	if text != "new!" {
		t.Errorf("%q", text)
	}
}

func TestSuggest(t *testing.T) {
	city := ""
	tt := NewTester(Options{}, func(u *Ctx) {
		u.Suggest("city", &city, []string{"London", "Lisbon", "Paris", "Berlin"})
	})
	defer tt.Close()
	tt.Click("city")
	tt.Type("l")
	if !tt.Has("Lisbon") || tt.Has("Paris") {
		t.Fatalf("the list:\n%s", tt.Dump())
	}
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyEnter, Mods{})
	if city != "Lisbon" || tt.Has("London") {
		t.Errorf("%q\n%s", city, tt.Dump())
	}
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Type("par")
	r, _ := tt.Find("Paris")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	if city != "Paris" {
		t.Errorf("%q", city)
	}
}

func TestTabBar(t *testing.T) {
	names := []string{"a.txt", "b.txt", "c.txt"}
	sel := 0
	tt := NewTester(Options{Width: 500}, func(u *Ctx) {
		if _, closed := u.TabBar("docs", &sel, names); closed >= 0 {
			names = append(names[:closed:closed], names[closed+1:]...)
			sel = min(sel, len(names)-1)
		}
	})
	defer tt.Close()
	r, _ := tt.Find("docs")
	tab := func(j int) (int, int) { b := tt.Ctx.tabBox(r, names, j); return b.Min.X + 10, b.Min.Y + 10 }
	x, y := tab(1)
	tt.ClickAt(x, y)
	if sel != 1 {
		t.Fatal("not chosen")
	}
	cb := tabCrossBox(tt.Ctx.tabBox(r, names, 0))
	tt.ClickAt(cb.Min.X+5, cb.Min.Y+5)
	if len(names) != 2 || names[0] != "b.txt" {
		t.Fatalf("after the cross: %v", names)
	}
	x, y = tab(1)
	tt.MiddleClickAt(x, y)
	if len(names) != 1 {
		t.Fatalf("after the middle button: %v", names)
	}
	for k := range 40 {
		names = append(names, strings.Repeat("long", k%4+1))
	}
	tt.Move(1, 100)
	tt.Render() // more than fit
}

func TestPopover(t *testing.T) {
	open, opt, pick := false, false, 0
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		if u.Button("Options") {
			open = !open
		}
		u.Popover("p", &open, func() {
			u.Checkbox("Option", &opt)
			u.Combo("list", &pick, []string{"first", "second"})
		})
	})
	defer tt.Close()
	tt.Click("Options")
	if !open || !tt.Has("Option") {
		t.Fatalf("not open\n%s", tt.Dump())
	}
	tt.Click("Option")
	if !open || !opt {
		t.Fatal("a click inside")
	}
	tt.Click("list")
	tt.Click("second")
	if !open || pick != 1 {
		t.Fatalf("a list inside: open %v pick %d", open, pick)
	}
	tt.Key(KeyEsc, Mods{})
	if open {
		t.Fatal("Escape does not close it")
	}
	tt.Click("Options")
	tt.Click("Options")
	if open {
		t.Fatal("its button does not close it")
	}
	tt.Click("Options")
	tt.ClickAt(390, 290)
	if open {
		t.Fatal("a press outside does not close it")
	}
}

func TestColorPicker(t *testing.T) {
	col := color.NRGBA{255, 0, 0, 255}
	tt := NewTester(Options{Width: 400, Height: 400}, func(u *Ctx) { u.ColorButton("col", &col) })
	defer tt.Close()
	tt.Click("col")
	r, ok := tt.Find("hue")
	if !ok {
		t.Fatalf("no picker\n%s", tt.Dump())
	}
	tt.ClickAt(r.Min.X+r.Dx()/3, r.Min.Y+5) // green
	if col.G < 250 || col.R > 10 {
		t.Errorf("hue: %v", col)
	}
	r, _ = tt.Find("shade")
	tt.ClickAt(r.Min.X, r.Max.Y-1) // black
	if col.G > 5 {
		t.Errorf("black: %v", col)
	}
	tt.ClickAt(r.Max.X-1, r.Min.Y) // the hue is remembered
	if col.G < 250 || col.R > 10 {
		t.Errorf("green again: %v", col)
	}
	tt.Click("hex")
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Type("12345678")
	if col != (color.NRGBA{0x12, 0x34, 0x56, 0x78}) {
		t.Errorf("hex: %v", col)
	}
	for _, c := range []color.NRGBA{{1, 2, 3, 255}, {200, 100, 50, 255}, {7, 200, 9, 255}, {90, 90, 90, 255}} {
		if got := HSV(ToHSV(c)); got != c {
			t.Errorf("HSV of %v: %v", c, got)
		}
	}
	tt.Render()
}

func TestCalendar(t *testing.T) {
	d := time.Date(2026, 12, 9, 10, 30, 0, 0, time.UTC)
	tt := NewTester(Options{Width: 400, Height: 400}, func(u *Ctx) { u.DateButton("due", &d) })
	defer tt.Close()
	tt.Click("2026-12-09")
	if !tt.Has("December 2026") {
		t.Fatalf("no calendar\n%s", tt.Dump())
	}
	tt.Click("Next month")
	if !tt.Has("January 2027") {
		t.Fatal("the month did not turn")
	}
	tt.Click("15")
	if d != time.Date(2027, 1, 15, 10, 30, 0, 0, time.UTC) {
		t.Errorf("picked %v", d)
	}
	if tt.Has("January 2027") {
		t.Error("it stayed open")
	}
}

func TestDragBetween(t *testing.T) {
	left, right := []string{"a", "b", "c"}, []string{}
	sel := -1
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Weight(1).Row(func() {
			u.Weight(1).List("left", len(left), &sel, func(i int) {
				u.Label(left[i])
				u.DragSource(i, left[i])
			})
			s2 := -1
			u.Weight(1).List("right", len(right), &s2, func(i int) { u.Label(right[i] + "!") })
			if v, ok := u.DropTarget(); ok {
				i := v.(int)
				right = append(right, left[i])
				left = append(left[:i:i], left[i+1:]...)
			}
		})
	})
	defer tt.Close()
	b, _ := tt.Find("b")
	r, _ := tt.Find("right")
	to := r.Min.Add(r.Size().Div(2))
	tt.Press(b.Min.X+2, b.Min.Y+2)
	tt.Move(b.Min.X+30, b.Min.Y+2)
	tt.Move(to.X, to.Y)
	if tt.Ctx.Dragging() != 1 || !strings.Contains(tt.Dump(), "drag-label") {
		t.Fatalf("not dragging\n%s", tt.Dump())
	}
	tt.Release(to.X, to.Y)
	if len(left) != 2 || len(right) != 1 || right[0] != "b" {
		t.Fatalf("%v %v", left, right)
	}
	if tt.Ctx.Dragging() != nil {
		t.Error("still dragging")
	}
	a, _ := tt.Find("a")
	tt.Drag(a.Min.X+2, a.Min.Y+2, 399, 299) // on nothing
	if len(left) != 2 {
		t.Error("dropped on nothing")
	}
}

func TestToast(t *testing.T) {
	tt := NewTester(Options{}, func(u *Ctx) {
		if u.Button("Save") {
			u.Toast("Saved")
		}
	})
	defer tt.Close()
	tt.Click("Save")
	if !tt.Has("Saved") {
		t.Fatal("no toast")
	}
	if d := tt.w.Timer(); d <= 0 || d > 3*time.Second {
		t.Errorf("its timer: %v", d)
	}
	tt.Ctx.toasts[0].until = time.Now()
	tt.Ctx.wakeAt = time.Now()
	tt.Tick()
	if tt.Has("Saved") {
		t.Error("the toast stayed")
	}
}

func TestLongLabelIsCut(t *testing.T) {
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		u.Size(80, 0).Button("a very very long label")
	})
	defer tt.Close()
	if s := tt.Ctx.elide("a very very long label", 60, tt.Ctx.defaultFont()); !strings.HasSuffix(s, "…") || tt.Ctx.textW(s) > 60 {
		t.Errorf("%q", s)
	}
	tt.Render()
}

// every icon draws something inside its box
func TestIcons(t *testing.T) {
	for ic := IconAdd; ic < iconCount; ic++ {
		img := DrawImage(32, 32, 1, func(p *Painter) { p.Icon(ic, 8, 8, 16, testBlack) })
		in, out := 0, 0
		for y := range 32 {
			for x := range 32 {
				if a := img.RGBAAt(x, y).A; a > 40 {
					if x >= 6 && x < 26 && y >= 6 && y < 26 {
						in++
					} else {
						out++
					}
				}
			}
		}
		if in < 12 || out > 0 {
			t.Errorf("icon %d: %d pixels inside, %d outside", ic, in, out)
		}
	}
}

func TestGridGap(t *testing.T) {
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		u.Grid(2, []float64{1, 1}, func() {
			a, b := "a", "b"
			u.TextBox("one", &a)
			u.TextBox("two", &b)
		})
	})
	defer tt.Close()
	a, _ := tt.Find("one")
	b, _ := tt.Find("two")
	if b.Min.X-a.Max.X != tt.Ctx.Theme().Spacing {
		t.Fatalf("%v and %v", a, b)
	}
}

// A size given along a row or a column is kept: the widgets that take the
// free space by default take none
func TestSizeOfScroll(t *testing.T) {
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		u.Weight(1).Row(func() {
			u.Canvas("c")
			u.Size(120, 0).Scroll("s", func() { u.Label("x") })
		})
	})
	defer tt.Close()
	if r, _ := tt.Find("s"); r.Dx() != 120 {
		t.Fatal(r)
	}
}

func TestTypedAndFocus(t *testing.T) {
	line, focus := "", false
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		u.TextBox("line", &line)
		if focus {
			u.Focus()
			focus = false
		}
		if u.Focused() && u.Shortcut(KeyEnter, Mods{}) {
			line = ""
			u.ClearFocus()
		}
		if s, ok := u.Typed(); ok {
			line += s
			focus = true
		}
	})
	defer tt.Close()
	tt.Type("hello")
	if line != "hello" {
		t.Fatalf("%q", line)
	}
	tt.Key(KeyEnter, Mods{})
	tt.Type("again")
	if line != "again" {
		t.Fatalf("%q", line)
	}
}

// A cell may hold widgets: a text box edits the program's value, its id
// goes with the row, and the row is still selected by a click elsewhere
func TestTableEditing(t *testing.T) {
	vals := []string{"one", "two", "three"}
	on := make([]bool, 3)
	table := Table{Columns: []Column{{Title: "Text", Width: 150}, {Title: "On", Width: 60}, {Title: "Note", Width: 100}}}
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		u.Table("t", &table, len(vals), func(row, col int) {
			switch col {
			case 0:
				u.TextBox("v", &vals[row])
			case 1:
				u.Checkbox("##on", &on[row])
			case 2:
				u.Labelf("note %d", row)
			}
		})
	})
	defer tt.Close()
	var boxes []image.Rectangle
	tr := tt.Ctx.shown
	for i := range tr.nodes {
		if tr.nodes[i].kind == kTextBox || tr.nodes[i].kind == kCheck {
			boxes = append(boxes, tr.nodes[i].r)
		}
	}
	if len(boxes) != 6 {
		t.Fatal(tt.Dump())
	}
	tt.ClickAt(boxes[2].Max.X-4, boxes[2].Min.Y+8)
	tt.Type("X")
	if vals[1] != "twoX" {
		t.Fatalf("%q\n%s", vals, tt.Dump())
	}
	tt.ClickAt(boxes[5].Min.X+8, boxes[5].Min.Y+boxes[5].Dy()/2)
	if !on[2] {
		t.Fatal("not checked")
	}
	tt.Click("note 0")
	if !table.IsSelected(0) {
		t.Fatal("not selected")
	}
}
