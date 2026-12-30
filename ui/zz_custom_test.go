package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

// dial is a widget of one's own for the tests: a value moved by the keys,
// the wheel and a drag; it remembers what it saw
type dial struct {
	v    float64
	in   WidgetInput
	w    *Widget
	spec WidgetSpec
	th   Theme
}

func (d *dial) view(u *Ctx, id string) {
	spec := d.spec
	if spec == (WidgetSpec{}) {
		spec = WidgetSpec{Width: 40, Height: 30, Focusable: true, Wheel: true}
	}
	w := u.Widget(id, spec)
	d.w, d.in, d.th = w, w.In, *w.Theme()
	switch {
	case w.Key(KeyRight), w.Key(KeyUp):
		d.v++
	case w.Key(KeyLeft), w.Key(KeyDown):
		d.v--
	}
	d.v += float64(w.In.Wheel)
	if x, ok := w.AccessSet(); ok {
		d.v = x
	}
	sw, sh := w.Size()
	w.Rect(0, 0, sw/4, sh, 0, w.Theme().Accent) // a bar on its left
	w.Access(Access{Role: RoleSlider, Min: 0, Max: 10, Num: d.v})
}

func TestCustomStateLifetime(t *testing.T) {
	show := true
	var got *int
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		if show {
			got = StateOf[int](u, "count")
			*got++
		}
		u.Button("x")
	})
	defer tt.Close()
	first := got
	if *got < 1 {
		t.Fatal(*got)
	}
	tt.Click("x")
	if got != first || *got < 2 {
		t.Fatal("not kept", *got)
	}
	show = false
	tt.Click("x")
	show = true
	tt.Click("x")
	if got == first || *got > 3 {
		t.Fatal("not dropped", *got)
	}
	// a state of a key is not the widget's own state of the same id
	tt2 := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		u.Widget("same", WidgetSpec{})
		*StateOf[string](u, "same") = "mine"
		u.Widget("same##2", WidgetSpec{})
	})
	defer tt2.Close()
	tt2.Move(5, 5)
	id := tt2.Ctx.shown.nodes[customFirst(tt2, kCustom)].id
	if _, ok := tt2.Ctx.states[id].v.(*customState); !ok {
		t.Fatal("the widget lost its state")
	}
	if s, ok := tt2.Ctx.states[mix(id, 0x57A7E0F)].v.(*string); !ok || *s != "mine" {
		t.Fatal("no state by the key")
	}
}

func customFirst(tt *Tester, k kind) int32 {
	for i := range tt.Ctx.shown.nodes {
		if tt.Ctx.shown.nodes[i].kind == k {
			return int32(i)
		}
	}
	return -1
}

func TestCustomFocusAndKeys(t *testing.T) {
	var a, b, c dial
	c.spec = WidgetSpec{Width: 40, Height: 30} // takes no focus
	shortcut := 0
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Button("first")
		a.view(u, "a")
		c.view(u, "c")
		b.view(u, "b")
		if u.Shortcut(KeyUp, Mods{}) {
			shortcut++
		}
	})
	defer tt.Close()
	tt.Key(KeyTab, Mods{})
	tt.Key(KeyTab, Mods{})
	if !a.w.Focused() || !strings.Contains(tt.Dump(), `widget "a"`) {
		t.Fatal(tt.Dump())
	}
	if !strings.Contains(lineOf(tt.Dump(), `widget "a"`), "focused") {
		t.Fatal(tt.Dump())
	}
	tt.Key(KeyUp, Mods{})
	tt.Key(KeyUp, Mods{})
	if a.v != 2 || b.v != 0 || shortcut != 0 {
		t.Fatal(a.v, b.v, shortcut)
	}
	tt.Key(KeyUp, Mods{Ctrl: true}) // not its own
	if a.v != 2 {
		t.Fatal(a.v)
	}
	tt.Key(KeyTab, Mods{}) // c takes no focus: b
	if !b.w.Focused() {
		t.Fatal(tt.Dump())
	}
	tt.Key(KeyTab, Mods{Shift: true})
	if !a.w.Focused() {
		t.Fatal(tt.Dump())
	}
	// the keyboard's focus is ringed
	img := tt.Render()
	r, _ := tt.Find("a")
	if px := img.RGBAAt(r.Max.X+1, r.Min.Y+r.Dy()/2); px.B < 150 || px.R > 150 {
		t.Fatal("no ring", px)
	}
	// the focus goes away from it when nothing is focusable under a click
	tt.ClickAt(250, 250)
	if a.w.Focused() {
		t.Fatal("still focused")
	}
	// a click focuses it
	tt.Click("b")
	if !b.w.Focused() {
		t.Fatal(tt.Dump())
	}
	tt.Key(KeyDown, Mods{})
	if b.v != -1 {
		t.Fatal(b.v)
	}
	if shortcut != 0 {
		t.Fatal(shortcut)
	}
	tt.ClickAt(250, 250)
	tt.Key(KeyUp, Mods{}) // nothing has the focus: the program's
	if shortcut != 1 {
		t.Fatal(shortcut)
	}
}

func lineOf(s, has string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, has) {
			return l
		}
	}
	return ""
}

func TestCustomPointer(t *testing.T) {
	var d dial
	var ins []WidgetInput
	clicked, hovered := 0, false
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		d.view(u, "d")
		ins = append(ins, d.in)
		if u.Clicked() {
			clicked++
		}
		hovered = u.Hovered()
	})
	defer tt.Close()
	r, _ := tt.Find("d")
	ins = nil
	tt.Move(r.Min.X+5, r.Min.Y+6)
	if !hovered || !ins[0].Hovered || ins[0].X != 5 || ins[0].Y != 6 {
		t.Fatal(hovered, ins)
	}
	// a press, a drag out of it: it keeps the pointer
	some := func(f func(in WidgetInput) bool) bool {
		for _, in := range ins {
			if f(in) {
				return true
			}
		}
		return false
	}
	ins = nil
	tt.Press(r.Min.X+5, r.Min.Y+6)
	if !some(func(in WidgetInput) bool { return in.Pressed && in.Down && in.PressX == 5 }) {
		t.Fatal(ins)
	}
	ins = nil
	tt.Move(r.Max.X+50, r.Min.Y+6)
	if !some(func(in WidgetInput) bool {
		return in.Down && in.Dragging && in.X == float64(r.Dx()+50) && in.DX == float64(r.Dx()+45) && !in.Hovered
	}) {
		t.Fatal(ins)
	}
	ins = nil
	tt.Release(r.Min.X+5, r.Min.Y+6)
	if !some(func(in WidgetInput) bool { return in.Released && !in.Down }) || some(func(in WidgetInput) bool { return in.Clicked }) {
		t.Fatal("a drag is no click", ins)
	}
	// a click
	ins = nil
	tt.Click("d")
	clickedIn := false
	for _, in := range ins {
		clickedIn = clickedIn || in.Clicked
	}
	if !clickedIn || clicked == 0 {
		t.Fatal(ins, clicked)
	}
	// a double click and the right button
	ins = nil
	tt.DoubleClickAt(r.Min.X+3, r.Min.Y+3)
	dbl := false
	for _, in := range ins {
		dbl = dbl || in.DoubleClick
	}
	ins = nil
	tt.RightClickAt(r.Min.X+3, r.Min.Y+3)
	right := [2]bool{}
	for _, in := range ins {
		right[0] = right[0] || in.RightPress
		right[1] = right[1] || in.RightReleased
	}
	if !dbl || !right[0] || !right[1] {
		t.Fatal(dbl, right)
	}
	// the wheel
	tt.Move(r.Min.X+3, r.Min.Y+3)
	tt.Wheel(2)
	if d.v != 2 {
		t.Fatal(d.v)
	}
}

func TestCustomMeasure(t *testing.T) {
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Widget("natural", WidgetSpec{Width: 50, Height: 20})
		u.Widget("default", WidgetSpec{})
		u.Widget("fillx", WidgetSpec{Width: 50, Height: 20, FillX: true})
		u.Size(70, 0).Widget("sized", WidgetSpec{Width: 50, Height: 20, FillX: true})
		u.Row(func() {
			u.Widget("rowgrow", WidgetSpec{Width: 30, Height: 20, Grow: 1})
			u.Widget("rowfill", WidgetSpec{Width: 30, Height: 10, FillY: true})
			u.Button("tall")
		})
		u.Widget("colgrow", WidgetSpec{Width: 30, Height: 20, Grow: 1})
	})
	defer tt.Close()
	box := func(id string) image.Rectangle {
		r, ok := tt.Find(id)
		if !ok {
			t.Fatal(id)
		}
		return r
	}
	inner := 400 - 2*tt.Ctx.theme.Padding
	for _, c := range []struct {
		id   string
		w, h int
	}{
		{"natural", 50, 20}, {"default", tt.Ctx.theme.ControlHeight, tt.Ctx.theme.ControlHeight}, {"fillx", inner, 20},
		{"sized", 70, 20}, {"rowfill", 30, box("tall").Dy()},
	} {
		if r := box(c.id); r.Dx() != c.w || r.Dy() != c.h {
			t.Errorf("%s: %v, want %dx%d", c.id, r, c.w, c.h)
		}
	}
	if r := box("rowgrow"); r.Dx() <= 200 {
		t.Error("rowgrow", r)
	}
	if r := box("colgrow"); r.Max.Y != 300-tt.Ctx.theme.Padding {
		t.Error("colgrow", r)
	}
	// the painter has the size of the box
	var size [2]float64
	tt2 := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		w := u.Size(120, 0).Widget("w", WidgetSpec{Height: 33})
		size[0], size[1] = w.Size()
	})
	defer tt2.Close()
	if size != [2]float64{120, 33} {
		t.Fatal(size)
	}
	tt2.Resize(250, 150)
	if size != [2]float64{120, 33} {
		t.Fatal(size)
	}
}

func TestCustomAccess(t *testing.T) {
	var d dial
	pick := 1
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Label("Volume:")
		d.view(u, "volume")
		u.Tooltip("Louder or softer")
		u.Widget("plain", WidgetSpec{Width: 10, Height: 10})
		w := u.Widget("colours", WidgetSpec{Width: 60, Height: 20, Focusable: true})
		if w.In.Clicked {
			pick = int(w.In.X / 20)
		}
		for k, name := range []string{"Red", "Green", "Blue"} {
			w.AccessPart(Access{Role: RoleListItem, Name: name, Selected: TriOf(k == pick), Current: w.Focused() && k == pick},
				float64(k*20), 0, 20, 20)
		}
		w.Access(Access{Role: RoleList, Name: "Colours"})
	})
	defer tt.Close()
	acc := tt.AccessTree()
	for _, want := range []string{`slider "Volume" value="0" num=0 help="Louder or softer"`, `image "plain"`,
		`list "Colours"`, `listitem "Green" selected 2/3`} {
		if !strings.Contains(acc, want) {
			t.Fatalf("no %s in\n%s", want, acc)
		}
	}
	// by its parts' names
	if !tt.Click("Blue") || pick != 2 {
		t.Fatal(pick, tt.Dump())
	}
	tt.Key(KeyTab, Mods{})
	tt.Key(KeyTab, Mods{})
	if !strings.Contains(tt.AccessTree(), `listitem "Blue" selected 3/3 focused`) {
		t.Fatal(tt.AccessTree())
	}
	// a reader sets the value, and presses a part
	p := accessProvider{c: tt.Ctx}
	id := tt.Ctx.shown.nodes[customFirst(tt, kCustom)].id
	if !p.AccessDo(id, platform.AccessSetValue, "7") || d.v != 7 {
		t.Fatal(d.v)
	}
	if !strings.Contains(tt.AccessTree(), `slider "Volume" value="7" num=7`) {
		t.Fatal(tt.AccessTree())
	}
	var red uint64
	for k, n := range p.tree().nodes {
		if n.Name == "Red" {
			red = k
		}
	}
	if !p.AccessDo(red, platform.AccessInvoke, "") || pick != 0 {
		t.Fatal(pick)
	}
}

func TestCustomRTL(t *testing.T) {
	var d dial
	rtl := false
	keep := false
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		u.SetRTL(rtl)
		u.SetTheme(LightTheme())
		d.spec = WidgetSpec{Width: 80, Height: 40, Focusable: true, KeepLTR: keep}
		d.view(u, "d")
	})
	defer tt.Close()
	r, _ := tt.Find("d")
	accent := tt.Ctx.theme.Accent
	is := func(px color.RGBA) bool { return px.R == accent.R && px.G == accent.G && px.B == accent.B }
	img := tt.Render()
	if !is(img.RGBAAt(r.Min.X+3, r.Min.Y+20)) || is(img.RGBAAt(r.Max.X-3, r.Min.Y+20)) {
		t.Fatal("the bar is not on the left")
	}
	rtl = true
	tt.Resize(201, 100) // a pass
	r, _ = tt.Find("d")
	img = tt.Render()
	if is(img.RGBAAt(r.Min.X+3, r.Min.Y+20)) || !is(img.RGBAAt(r.Max.X-3, r.Min.Y+20)) {
		t.Fatal("the bar is not mirrored")
	}
	tt.Move(r.Max.X-10, r.Min.Y+5) // the pointer from the right
	if d.in.X != 10 {
		t.Fatal(d.in.X)
	}
	tt.Click("d")
	tt.Key(KeyLeft, Mods{}) // toward the end
	if d.v != 1 {
		t.Fatal(d.v)
	}
	keep = true
	tt.Move(r.Max.X-10, r.Min.Y+5)
	img = tt.Render()
	if !is(img.RGBAAt(r.Min.X+3, r.Min.Y+20)) || d.in.X != 70 {
		t.Fatal("KeepLTR is mirrored", d.in.X)
	}
	tt.Key(KeyLeft, Mods{})
	if d.v != 0 {
		t.Fatal(d.v)
	}
}

func TestCustomUnmirrored(t *testing.T) {
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		u.SetRTL(true)
		w := u.Widget("w", WidgetSpec{Width: 100, Height: 40})
		red := color.NRGBA{255, 0, 0, 255}
		w.Unmirrored(0, 0, 40, 40, func() {
			w.Polygon(red, 0, 0, 10, 0, 0, 40) // a wedge whose wide end is left
		})
	})
	defer tt.Close()
	r, _ := tt.Find("w")
	img := tt.Render()
	// the box moved to the right end, its drawing as it was: wide at its left
	if px := img.RGBAAt(r.Max.X-40+2, r.Min.Y+2); px.R != 255 || px.G != 0 {
		t.Fatal("not kept", px)
	}
	if px := img.RGBAAt(r.Max.X-2, r.Min.Y+2); px.G == 0 {
		t.Fatal("mirrored", px)
	}
}

func TestCustomLookAndDisabled(t *testing.T) {
	var a, b, dark dial
	off := true
	pink := color.NRGBA{0xE0, 0x5A, 0x9B, 255}
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Look(WidgetStyle{Accent: pink}).Widget("look", WidgetSpec{})
		a.view(u, "a")
		u.Enabled(!off)
		b.view(u, "b")
		u.Themed(DarkTheme(), func() { dark.view(u, "dark") })
	})
	defer tt.Close()
	w := tt.Ctx.shown.nodes[customFirst(tt, kCustom)].ext.(*customView)
	if w.th.Accent != pink {
		t.Fatal(w.th.Accent)
	}
	if a.th.Accent != LightTheme().Accent || b.th.Text != LightTheme().DimText || !b.w.Disabled() || !dark.th.Dark {
		t.Fatal(a.th.Accent, b.th.Text, dark.th.Dark)
	}
	for range 4 {
		tt.Key(KeyTab, Mods{})
		if b.w.Focused() {
			t.Fatal("a disabled widget took the focus")
		}
	}
	r, _ := tt.Find("b")
	tt.Move(r.Min.X+2, r.Min.Y+2)
	tt.Wheel(3)
	tt.Click("b")
	if b.v != 0 || b.in.Hovered || b.in.Clicked {
		t.Fatal(b.v, b.in)
	}
	if !strings.Contains(tt.AccessTree(), `slider "b" value="0" num=0 disabled`) {
		t.Fatal(tt.AccessTree())
	}
	off = false
	tt.Resize(301, 300) // a pass
	tt.Click("b")
	tt.Key(KeyUp, Mods{})
	if b.v != 1 {
		t.Fatal(b.v)
	}
}

func TestCustomQuestionsAfter(t *testing.T) {
	open, menu, focused, inside := false, 0, false, false
	var text string
	tt := NewTester(Options{Width: 300, Height: 300, Dialogs: DialogsInside}, func(u *Ctx) {
		w := u.Widget("w", WidgetSpec{Width: 60, Height: 30, Focusable: true})
		if w.Activated() {
			open = !open
		}
		focused = u.Focused()
		u.ContextMenu("menu", func() {
			if u.MenuItem("Reset", "") {
				menu++
			}
		})
		u.Popover("pop", &open, func() { u.Label("Popped") })
		u.Row(func() {
			u.TextBox("text", &text)
			u.Button("go")
		})
		inside = u.FocusInside()
	})
	defer tt.Close()
	tt.Click("w")
	if !open || !focused || !tt.Has("Popped") {
		t.Fatal(tt.Dump())
	}
	r, _ := tt.Find("w")
	if pop, ok := tt.Find("pop"); !ok || pop.Min.Y < r.Max.Y {
		t.Fatal("the popover is not under it", pop, r)
	}
	tt.Key(KeyEsc, Mods{})
	if open {
		t.Fatal("open")
	}
	tt.Key(KeySpace, Mods{}) // as a button
	if !open {
		t.Fatal("not open")
	}
	tt.Key(KeyEsc, Mods{})
	tt.RightClickAt(r.Min.X+5, r.Min.Y+5)
	if !tt.Click("Reset") || menu != 1 {
		t.Fatal(menu, tt.Dump())
	}
	if inside {
		t.Fatal("inside")
	}
	tt.Click("text")
	if !inside {
		t.Fatal("not inside")
	}
}

func TestCustomMeasureText(t *testing.T) {
	var w1, h1 float64
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) {
		w1, h1 = u.MeasureText("Hello", 0, 0)
		u.Label("Hello")
	})
	defer tt.Close()
	r, _ := tt.Find("Hello")
	if int(w1+0.99) != r.Dx() || int(h1) != r.Dy() {
		t.Fatal(w1, h1, r)
	}
}
