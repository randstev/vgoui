package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func savePNG(t *testing.T, tt *Tester, name string) {
	dir := os.Getenv("VGOUI_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Render())
}

func TestHello(t *testing.T) {
	var name, greeting string
	tt := NewTester(Options{Title: "Hello", Width: 320, Height: 160}, func(u *Ctx) {
		u.Label("Name:")
		u.TextBox("name", &name)
		if u.Button("Greet") {
			greeting = "Hello, " + name + "!"
		}
		u.Label(greeting)
	})
	defer tt.Close()
	tt.Render()

	if !tt.Click("name") {
		t.Fatal("no text box")
	}
	tt.Type("Ada")
	if name != "Ada" {
		t.Fatalf("name = %q", name)
	}
	tt.Key(KeyLeft, Mods{Shift: true})
	tt.Type("am")
	if name != "Adam" {
		t.Fatalf("after replacing the selection: %q", name)
	}
	tt.Click("Greet")
	if greeting != "Hello, Adam!" {
		t.Fatalf("greeting = %q", greeting)
	}
	// the label shows the new greeting in the same pass (the re-run)
	if _, ok := tt.Find("Hello, Adam!"); !ok {
		t.Fatal("the greeting is not in the shown tree")
	}
	savePNG(t, tt, "hello")
}

func TestWidgets(t *testing.T) {
	var on bool
	var port, sel, tab int
	var vol float64 = 50
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Tabs("tabs", &tab, []string{"One", "Two"})
		u.Checkbox("Check", &on)
		u.Row(func() {
			u.Radio("A", &port, 0)
			u.Radio("B", &port, 1)
		})
		u.Slider("vol", &vol, 0, 100, 1)
		u.Combo("combo", &sel, []string{"Red", "Green", "Blue"})
	})
	defer tt.Close()
	tt.Render()

	tt.Click("Check")
	if !on {
		t.Fatal("checkbox not toggled")
	}
	tt.Click("B")
	if port != 1 {
		t.Fatal("radio")
	}
	r, _ := tt.Find("vol")
	tt.Drag(r.Min.X+knob/2, r.Min.Y+r.Dy()/2, r.Max.X+20, r.Min.Y+r.Dy()/2)
	if vol != 100 {
		t.Fatalf("slider = %v", vol)
	}
	tt.Key(KeyLeft, Mods{})
	if vol != 99 {
		t.Fatalf("slider key = %v", vol)
	}
	tt.Click("combo")
	if _, ok := tt.Find("Blue"); !ok {
		t.Fatal("the pop-up is not open")
	}
	savePNG(t, tt, "combo-open")
	tt.Click("Blue")
	if sel != 2 {
		t.Fatalf("combo = %d", sel)
	}
	if _, ok := tt.Find("Green"); ok {
		t.Fatal("the pop-up stayed open")
	}
	tr, _ := tt.Find("tabs")
	tt.ClickAt(tr.Min.X+tt.Ctx.textW("One")+2*tt.Ctx.theme.ControlPad+5, tr.Min.Y+5)
	if tab != 1 {
		t.Fatalf("tab = %d", tab)
	}
	// Tab moves the focus through the widgets
	tt.Key(KeyTab, Mods{})
	if tt.Ctx.shown.find(tt.Ctx.focus) == nil {
		t.Fatal("no focus after Tab")
	}
	savePNG(t, tt, "widgets")
}

func TestBigList(t *testing.T) {
	sel := -1
	tt := NewTester(Options{Width: 340, Height: 260}, func(u *Ctx) {
		u.List("list", 1_000_000, &sel, func(i int) {
			u.Labelf("row %d", i)
		})
	})
	defer tt.Close()
	tt.Render()
	if n := tt.Ctx.Stats().Nodes; n > 60 {
		t.Fatalf("%d nodes for a million rows", n)
	}
	tt.Click("row 3")
	if sel != 3 {
		t.Fatalf("sel = %d", sel)
	}
	tt.Key(KeyEnd, Mods{})
	if sel != 999_999 {
		t.Fatalf("End: sel = %d", sel)
	}
	if _, ok := tt.Find("row 999999"); !ok {
		t.Fatal("the last row is not in view")
	}
	savePNG(t, tt, "list")
}

func TestDamage(t *testing.T) {
	var a, b bool
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Checkbox("First", &a)
		u.Checkbox("Second", &b)
	})
	defer tt.Close()
	tt.Render()
	tt.Click("Second")
	tt.Render()
	d := tt.Ctx.Stats().Damage
	if len(d) == 0 {
		t.Fatal("no damage after a click")
	}
	area := 0
	for _, r := range d {
		area += r.Dx() * r.Dy()
	}
	if area > 400*300/4 {
		t.Fatalf("damage %v is too large for one check box", d)
	}
	tt.Render()
	if d := tt.Ctx.Stats().Damage; len(d) != 0 {
		t.Fatalf("a frame without changes damaged %v", d)
	}
}

func TestIDsInLoop(t *testing.T) {
	clicks := make([]int, 3)
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		for i := range clicks {
			u.ID(i, func() {
				if u.Button("Same") {
					clicks[i]++
				}
			})
		}
	})
	defer tt.Close()
	tt.Render()
	if tt.Ctx.Stats().DupIDs != 0 {
		t.Fatal("PushID did not keep the ids apart")
	}
	r, _ := tt.Find("Same")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5+2*(r.Dy()+tt.Ctx.theme.Spacing))
	if clicks[2] != 1 || clicks[0] != 0 {
		t.Fatalf("clicks %v", clicks)
	}
}

func BenchmarkPass(b *testing.B) {
	vals := make([]bool, 250)
	tt := NewTester(Options{Width: 800, Height: 600}, func(u *Ctx) {
		u.Scroll("s", func() {
			u.Grid(4, nil, func() {
				for i := range vals {
					u.ID(i, func() {
						u.Labelf("item %d", i)
						u.Button("Press")
						u.Checkbox("A", &vals[i])
						u.Checkbox("B", &vals[i])
					})
				}
			})
		})
	})
	defer tt.Close()
	b.ReportAllocs()
	for b.Loop() {
		tt.Ctx.runView()
	}
}

func TestTooltip(t *testing.T) {
	th := LightTheme()
	th.TooltipMs = 0
	tt := NewTester(Options{Width: 300, Height: 200, Theme: &th}, func(u *Ctx) {
		u.Button("Save")
		u.Tooltip("Write the file to disk")
		u.Label("Plain")
		u.Tooltip("A label's tooltip")
	})
	defer tt.Close()
	tt.Render()
	r, _ := tt.Find("Save")
	tt.Move(r.Min.X+5, r.Min.Y+5)
	tt.Tick()
	if _, ok := tt.Find("Write the file to disk"); !ok {
		t.Fatal("no tooltip")
	}
	savePNG(t, tt, "tooltip")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5) // a press hides it
	tt.Tick()
	if _, ok := tt.Find("Write the file to disk"); ok {
		t.Fatal("the tooltip stayed after a press")
	}
	l, _ := tt.Find("Plain")
	tt.Move(l.Min.X+3, l.Min.Y+3)
	tt.Tick()
	if _, ok := tt.Find("A label's tooltip"); !ok {
		t.Fatal("no tooltip on a label")
	}
}

func TestFontStyles(t *testing.T) {
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Label("Regular")
		u.Style(Bold).Label("Bold")
		u.Style(Italic).Label("Italic")
		u.Style(Mono).Label("Mono 0123")
		u.FontSize(24).Label("Big")
	})
	defer tt.Close()
	tt.Render()
	small, _ := tt.Find("Regular")
	big, _ := tt.Find("Big")
	if big.Dy() <= small.Dy() {
		t.Fatalf("FontSize: %v vs %v", big, small)
	}
	savePNG(t, tt, "fonts")
}

func TestTextWraps(t *testing.T) {
	long := "The quick brown fox jumps over the lazy dog and keeps running far beyond the edge of the window."
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Text(long)
		u.Button("After")
	})
	defer tt.Close()
	var para *node
	for k := range tt.Ctx.shown.nodes {
		if tt.Ctx.shown.nodes[k].kind == kText {
			para = &tt.Ctx.shown.nodes[k]
		}
	}
	if para == nil || len(para.items) < 3 {
		t.Fatalf("not wrapped: %v", para)
	}
	for _, l := range para.items {
		if w := tt.Ctx.measure(l, tt.Ctx.defaultFont()); w > float64(para.r.Dx()) {
			t.Fatalf("line %q is %v wide in %d", l, w, para.r.Dx())
		}
	}
	b, _ := tt.Find("After")
	if b.Min.Y < para.r.Max.Y {
		t.Fatal("the button overlaps the paragraph")
	}
	// narrower: more lines, the button moves down
	n0 := len(para.items)
	tt.Resize(180, 300)
	for k := range tt.Ctx.shown.nodes {
		if tt.Ctx.shown.nodes[k].kind == kText {
			para = &tt.Ctx.shown.nodes[k]
		}
	}
	if len(para.items) <= n0 {
		t.Fatalf("resize: %d lines, was %d", len(para.items), n0)
	}
	b2, _ := tt.Find("After")
	if b2.Min.Y <= b.Min.Y || b2.Min.Y < para.r.Max.Y {
		t.Fatal("the button did not move down")
	}
}

func TestDisabledContainer(t *testing.T) {
	clicked := false
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Enabled(false).Row(func() {
			if u.Button("Inside") {
				clicked = true
			}
		})
	})
	defer tt.Close()
	tt.Click("Inside")
	if clicked {
		t.Fatal("a button in a disabled row was clicked")
	}
}

func TestImageAndProgress(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	for y := range 4 {
		for x := range 2 {
			src.SetRGBA(x, y, color.RGBA{200, 0, 0, 255})
		}
	}
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Size(40, 40).Image(src)
		u.Progress(0.5)
	})
	defer tt.Close()
	img := tt.Render()
	var box image.Rectangle
	for _, n := range tt.Ctx.shown.nodes {
		if n.kind == kImage {
			box = n.r
		}
	}
	if box.Dx() != 40 {
		t.Fatalf("image box %v", box)
	}
	if l := img.RGBAAt(box.Min.X+5, box.Min.Y+20); l.R < 150 || l.G > 50 {
		t.Fatalf("left half %v", l)
	}
	if r := img.RGBAAt(box.Max.X-5, box.Min.Y+20); r.G < 200 {
		t.Fatalf("right half %v", r)
	}
}

func TestTabScrollsIntoView(t *testing.T) {
	names := make([]string, 30)
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Weight(1).Scroll("form", func() {
			for i := range names {
				u.PushID(i)
				u.TextBox("name", &names[i])
				u.PopID()
			}
		})
	})
	defer tt.Close()
	for range 20 {
		tt.Key(KeyTab, Mods{})
	}
	n := tt.Ctx.shown.find(tt.Ctx.focus)
	var sc *node
	for k := range tt.Ctx.shown.nodes {
		if tt.Ctx.shown.nodes[k].kind == kScroll {
			sc = &tt.Ctx.shown.nodes[k]
		}
	}
	if n == nil || sc == nil || !n.r.In(sc.r) {
		t.Fatalf("focused %v not in the view %v", n.r, sc.r)
	}
}

func TestTextBoxUndo(t *testing.T) {
	s := ""
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) { u.TextBox("t", &s) })
	defer tt.Close()
	tt.Click("t")
	tt.Type("hello world")
	tt.Key(KeyBackspace, Mods{})
	tt.Key(KeyBackspace, Mods{})
	if s != "hello wor" {
		t.Fatal(s)
	}
	tt.Key(KeyZ, Mods{Ctrl: true}) // the deletions
	if s != "hello world" {
		t.Fatalf("undo deletions: %q", s)
	}
	tt.Key(KeyZ, Mods{Ctrl: true}) // "world"
	if s != "hello " {
		t.Fatalf("undo a word: %q", s)
	}
	tt.Key(KeyZ, Mods{Ctrl: true})
	tt.Key(KeyZ, Mods{Ctrl: true})
	if s != "" {
		t.Fatalf("undo all: %q", s)
	}
	tt.Key(KeyY, Mods{Ctrl: true})
	if s != "hello " {
		t.Fatalf("redo: %q", s)
	}
}

// SelectAll focuses a text box with its text selected: typing replaces it.
func TestSelectAll(t *testing.T) {
	s := "https://example.com/"
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) {
		chosen := u.Shortcut(KeyL, Mods{Ctrl: true})
		u.TextBox("t", &s)
		if chosen {
			u.SelectAll()
		}
	})
	defer tt.Close()
	tt.Key(KeyL, Mods{Ctrl: true})
	tt.Type("go.dev")
	if s != "go.dev" {
		t.Fatalf("typed over the selection: %q", s)
	}
	tt.Type("/doc")
	if s != "go.dev/doc" {
		t.Fatalf("typed after: %q", s)
	}
}

func TestNumber(t *testing.T) {
	v := 5.0
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) { u.Number("n", &v, 0, 10, 0.5) })
	defer tt.Close()
	tt.Click("+##inc")
	if v != 5.5 {
		t.Fatalf("+: %v", v)
	}
	tt.Click("value")
	tt.Key(KeyUp, Mods{})
	if v != 6 {
		t.Fatalf("up: %v", v)
	}
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Type("7.5")
	if v != 7.5 {
		t.Fatalf("typed: %v", v)
	}
	tt.Type("9") // 7.59 is a number in range
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Type("42") // "4" is taken, "42" is out of range: kept as text only
	if v != 4 {
		t.Fatalf("out of range taken: %v", v)
	}
	tt.Key(KeyTab, Mods{})
	r, _ := tt.Find("value")
	tt.Move(r.Min.X+5, r.Min.Y+5)
	tt.Wheel(-1)
	if v != 3.5 {
		t.Fatalf("wheel: %v", v)
	}
}

func TestDrop(t *testing.T) {
	var onBox, onWindow []string
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Size(0, 60).Col(func() { u.Label("Drop here") })
		if f, ok := u.DroppedHere(); ok {
			onBox = f
		}
		u.Label("elsewhere")
		if f, ok := u.Dropped(); ok {
			onWindow = f
		}
	})
	defer tt.Close()
	r, _ := tt.Find("Drop here")
	tt.Drop([]string{"a.txt"}, r.Min.X+2, r.Min.Y+2)
	if len(onBox) != 1 || onWindow != nil {
		t.Fatalf("box %v window %v", onBox, onWindow)
	}
	tt.Drop([]string{"b.txt"}, 150, 190)
	if len(onWindow) != 1 || onWindow[0] != "b.txt" {
		t.Fatalf("window %v", onWindow)
	}
}

func TestComboScrolls(t *testing.T) {
	items := make([]string, 100)
	for i := range items {
		items[i] = fmt.Sprintf("item %d", i)
	}
	sel := 0
	tt := NewTester(Options{Width: 300, Height: 500}, func(u *Ctx) { u.Combo("c", &sel, items) })
	defer tt.Close()
	tt.Click("c")
	var pop *node
	find := func() {
		pop = nil
		for k := range tt.Ctx.shown.nodes {
			if tt.Ctx.shown.nodes[k].kind == kPopup {
				pop = &tt.Ctx.shown.nodes[k]
			}
		}
	}
	find()
	if pop == nil || pop.r.Dy() > comboRows*tt.Ctx.theme.ControlHeight+8 {
		t.Fatalf("popup %v", pop)
	}
	tt.Key(KeyEnd, Mods{})
	find()
	r, ok := tt.Find("item 99")
	if !ok || !r.In(pop.r) {
		t.Fatalf("the last item %v is not in the list %v", r, pop.r)
	}
	tt.Key(KeyEnter, Mods{})
	if sel != 99 {
		t.Fatalf("sel %d", sel)
	}
	// the wheel scrolls the open list
	tt.Click("c")
	find()
	tt.Move(pop.r.Min.X+10, pop.r.Min.Y+10)
	tt.Wheel(5)
	find()
	if pop.val >= float64(90*tt.Ctx.theme.ControlHeight) {
		t.Fatalf("wheel did not scroll: %v", pop.val)
	}
}
