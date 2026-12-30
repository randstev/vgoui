package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

func scrollOff(tt *Tester, s string) int {
	r, _ := tt.Find(s)
	return r.Min.Y
}

func longColumn(u *Ctx) {
	u.Scroll("s", func() {
		for i := range 100 {
			u.PushID(i)
			u.Labelf("row %d", i)
			u.PopID()
		}
	})
}

func TestWheelFine(t *testing.T) {
	tt := NewTester(Options{Width: 300, Height: 200}, longColumn)
	defer tt.Close()
	tt.Render()
	tt.Move(50, 50)
	y0 := scrollOff(tt, "row 0")
	tt.Wheel(-1)
	notch := y0 - scrollOff(tt, "row 0")
	tt.Wheel(1)
	if notch <= 0 {
		t.Fatal("the wheel did not scroll")
	}
	last := y0
	for range 8 { // an eighth of a notch moves it at once
		tt.WheelFine(0, -0.125)
		y := scrollOff(tt, "row 0")
		if y >= last {
			t.Fatalf("a part of a notch did not scroll: %d -> %d", last, y)
		}
		last = y
	}
	if d := y0 - last; d < notch-1 || d > notch+1 {
		t.Fatalf("eight eighths scrolled %d, a notch %d", d, notch)
	}
}

func TestWheelFineNotches(t *testing.T) {
	v, whole, fine := 0.0, 0, 0.0
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Number("n", &v, 0, 100, 1)
		_, in := u.Canvas("c")
		whole += in.Wheel
		fine += in.WheelFine
	})
	defer tt.Close()
	tt.Render()
	tt.Move(150, 200)
	for range 10 {
		tt.WheelFine(0, 0.1)
	}
	if whole != 1 || fine < 0.99 || fine > 1.01 {
		t.Fatalf("ten tenths: %d notches, %v", whole, fine)
	}
	tt.WheelFine(0, 0.9)
	tt.WheelFine(0, -0.2) // turned back: the rest is forgotten
	tt.WheelFine(0, 0.2)
	if whole != 1 {
		t.Fatalf("%d notches", whole)
	}
	r, _ := tt.Find("n")
	tt.Move(r.Min.X+10, r.Min.Y+5)
	for range 4 {
		tt.WheelFine(0, 0.25)
	}
	if v != 1 {
		t.Fatalf("the number is %v", v)
	}
}

// touchClock replaces the clock of the gestures
func touchClock(t *testing.T) *time.Time {
	now := time.Now()
	touchNow = func() time.Time { return now }
	t.Cleanup(func() { touchNow = time.Now })
	return &now
}

func TestTouch(t *testing.T) {
	now := touchClock(t)
	clicks, menu, v := 0, 0, 0.0
	tt := NewTester(Options{Width: 300, Height: 260}, func(u *Ctx) {
		if u.Button("Press") {
			clicks++
		}
		u.ContextMenu("m", func() {
			if u.MenuItem("Item", "") {
				menu++
			}
		})
		u.Slider("v", &v, 0, 100, 1)
		longColumn(u)
	})
	defer tt.Close()
	tt.Render()
	mid := func(s string) image.Point {
		t.Helper()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q\n%s", s, tt.Dump())
		}
		return image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	}
	tt.Touch(mid("Press"))
	if clicks != 1 || tt.Ctx.hot != 0 {
		t.Fatalf("a tap: %d clicks, hot %x", clicks, tt.Ctx.hot)
	}
	*now = now.Add(time.Second)

	// held: the context menu, and no click
	p := mid("Press")
	ev := platform.TouchEvent{Kind: platform.TouchDown, ID: 1, X: float64(p.X), Y: float64(p.Y)}
	tt.w.Touch(ev)
	*now = now.Add(touchHold + time.Millisecond)
	tt.Tick()
	ev.Kind = platform.TouchUp
	tt.w.Touch(ev)
	if clicks != 1 || !tt.Has("Item") {
		t.Fatalf("held: %d clicks\n%s", clicks, tt.Dump())
	}
	tt.Touch(mid("Item"))
	if menu != 1 {
		t.Fatal("the item was not chosen")
	}
	*now = now.Add(time.Second)

	// the slider is dragged
	r, _ := tt.Find("v")
	y := r.Min.Y + r.Dy()/2
	tt.Touch(image.Pt(r.Min.X+10, y), image.Pt(r.Min.X+100, y), image.Pt(r.Max.X-2, y))
	if v < 95 {
		t.Fatalf("the slider is at %v", v)
	}

	// the column follows the finger, pixel by pixel, then goes on by itself
	p = mid("row 3")
	y0 := scrollOff(tt, "row 3")
	at := func(k platform.TouchKind, dy int) {
		tt.w.Touch(platform.TouchEvent{Kind: k, ID: 1, X: float64(p.X), Y: float64(p.Y + dy)})
	}
	at(platform.TouchDown, 0)
	for d := 10; d <= 40; d += 5 {
		*now = now.Add(10 * time.Millisecond)
		at(platform.TouchMove, -d)
	}
	if got := y0 - scrollOff(tt, "row 3"); got != 40 {
		t.Fatalf("the column moved by %d, the finger by 40", got)
	}
	at(platform.TouchUp, -40)
	if clicks != 1 {
		t.Fatal("scrolling clicked")
	}
	off := func() float64 {
		for _, e := range tt.Ctx.states {
			if s, ok := e.v.(*scrollState); ok {
				return s.off
			}
		}
		return -1
	}
	o := off()
	for i := 0; tt.Ctx.touch.fling; i++ {
		*now = now.Add(frameTime)
		tt.Tick()
		if i > 1000 {
			t.Fatal("it never stops")
		}
	}
	if off() < o+30 {
		t.Fatalf("it did not go on: %v -> %v", o, off())
	}
}

func TestTouchPinch(t *testing.T) {
	touchClock(t)
	scale, presses := 1.0, 0
	var panX float64
	tt := NewTester(Options{Width: 300, Height: 260}, func(u *Ctx) {
		_, in := u.Canvas("c")
		scale *= in.Pinch
		panX += in.PanX
		if in.Pressed {
			presses++
		}
	})
	defer tt.Close()
	tt.Render()
	f := func(k platform.TouchKind, id int, x float64) {
		tt.w.Touch(platform.TouchEvent{Kind: k, ID: id, X: x, Y: 100})
	}
	f(platform.TouchDown, 1, 100)
	f(platform.TouchDown, 2, 150)
	f(platform.TouchMove, 2, 200)
	f(platform.TouchMove, 1, 110)
	f(platform.TouchMove, 2, 210)
	f(platform.TouchUp, 1, 110)
	f(platform.TouchMove, 2, 250)
	f(platform.TouchUp, 2, 250)
	if scale < 1.99 || scale > 2.01 || panX != 35 || presses != 0 {
		t.Fatalf("scale %v, pan %v, presses %d", scale, panX, presses)
	}
	f(platform.TouchDown, 3, 50)
	f(platform.TouchMove, 3, 90)
	f(platform.TouchUp, 3, 90)
	if presses != 1 {
		t.Fatal("one finger did not draw")
	}
}

func TestPen(t *testing.T) {
	var last CanvasInput
	down := false
	tt := NewTester(Options{Width: 300, Height: 260}, func(u *Ctx) {
		_, in := u.Canvas("c")
		if in.Down {
			last, down = in, true
		}
	})
	defer tt.Close()
	tt.Render()
	ev := platform.TouchEvent{Kind: platform.TouchMove, Pen: true, X: 100, Y: 100}
	tt.w.Touch(ev)
	if down {
		t.Fatal("a pen above the screen draws")
	}
	ev.Kind, ev.Pressure, ev.Contact = platform.TouchDown, 0.25, true
	tt.w.Touch(ev)
	ev.Kind, ev.Pressure, ev.X, ev.Eraser = platform.TouchMove, 0.75, 120, true
	tt.w.Touch(ev)
	if !down || !last.Pen || !last.Eraser || last.Pressure != 0.75 || last.DX != 20 {
		t.Fatalf("%+v", last)
	}
	ev.Kind = platform.TouchUp
	tt.w.Touch(ev)
	tt.Click("c")
	if last.Pen || last.Pressure != 1 {
		t.Fatalf("a mouse after it: %+v", last)
	}
}

func TestSessionEnd(t *testing.T) {
	dirty, saved := true, 0
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		if u.SessionEnding() {
			saved++
		}
		if dirty {
			u.HoldShutdown("Not saved")
		}
		if u.Button("Save") {
			dirty = false
		}
	})
	defer tt.Close()
	if tt.EndSession() || tt.w.ShutdownReason() != "Not saved" || saved != 1 {
		t.Fatalf("not held: %q, saved %d", tt.w.ShutdownReason(), saved)
	}
	tt.Click("Save")
	if tt.w.ShutdownReason() != "" || !tt.EndSession() || saved != 2 {
		t.Fatalf("still held: %q, saved %d", tt.w.ShutdownReason(), saved)
	}
	if tt.Ctx.SessionEnding() {
		t.Fatal("it ends for ever")
	}
}

func TestHighContrast(t *testing.T) {
	tt := NewTester(Options{Width: 300, Height: 200, SystemTheme: true}, func(u *Ctx) { u.Button("b") })
	defer tt.Close()
	defer platform.Headless.SetHighContrast(nil)
	platform.Headless.SetHighContrast(&platform.HighContrast{Text: 0xFFFF00, Highlight: 0x00FFFF, ButtonText: 0xFFFFFF})
	th := tt.Ctx.Theme()
	if !th.Dark || th.Text != rgb(0xFFFF00) || th.Accent != rgb(0x00FFFF) {
		t.Fatalf("%+v", th)
	}
	platform.Headless.SetHighContrast(nil)
	if th := tt.Ctx.Theme(); th != SystemTheme() || th.Text == rgb(0xFFFF00) {
		t.Fatal("the theme did not come back")
	}
}

func TestCompose(t *testing.T) {
	s, d := "ab", NewTextDoc("one two")
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.TextBox("t", &s)
		u.TextBox("other", new(string))
		u.Editor("e", d, nil)
	})
	defer tt.Close()
	tt.Click("t")
	tt.Key(KeyEnd, Mods{})
	tt.Key(KeyLeft, Mods{})
	before := tt.Render()
	tt.Compose("にほん")
	during := tt.Render()
	if s != "ab" {
		t.Fatalf("what is composed is in the text: %q", s)
	}
	if string(before.Pix) == string(during.Pix) {
		t.Fatal("what is composed is not shown")
	}
	if string(during.Pix) != string(tt.Redraw().Pix) {
		t.Fatal("drawn by parts and whole differ")
	}
	tt.Compose("")
	tt.Type("日本")
	if s != "a日本b" {
		t.Fatalf("%q", s)
	}
	tt.Compose("xy")
	tt.Click("other") // what is composed stays where it was begun
	if s != "a日本xyb" || tt.Ctx.compose != "" {
		t.Fatalf("%q, %q", s, tt.Ctx.compose)
	}
	tt.Click("e")
	d.Select(Pos{0, 3}, Pos{0, 3})
	tt.Ctx.pass()
	before = tt.Render()
	tt.Compose("漢")
	if string(before.Pix) == string(tt.Render().Pix) {
		t.Fatal("the editor does not show it")
	}
	tt.Compose("")
	tt.Type("漢")
	if !strings.HasPrefix(d.Text(), "one漢") {
		t.Fatalf("%q", d.Text())
	}
}

// A text of the program on a canvas has the input method (TextInput).
func TestTextInput(t *testing.T) {
	text, composing, typing, open, other := "", "", true, false, ""
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.TextBox("box", &other)
		u.Size(200, 100)
		u.Canvas("c")
		if s, ok := u.Typed(); ok {
			text += s
		}
		composing = ""
		if typing {
			composing, _ = u.TextInput(20, 10, 16)
		}
		u.Dialog("d", "Dialog", &open, func() { u.Label("over it") })
	})
	defer tt.Close()
	tt.Ctx.setFocus(0)
	tt.Ctx.pass()
	c, _ := tt.Find("c")
	if r, on := tt.TextInput(); !on || r != image.Rect(c.Min.X+20, c.Min.Y+10, c.Min.X+21, c.Min.Y+26) {
		t.Fatalf("the caret is told at %v, %v, the canvas is at %v", r, on, c)
	}
	tt.Compose("にほ")
	if composing != "にほ" || text != "" {
		t.Fatalf("composed %q, typed %q", composing, text)
	}
	tt.Compose("")
	tt.Type("日本")
	if composing != "" || text != "日本" {
		t.Fatalf("composed %q, typed %q", composing, text)
	}
	tt.Compose("x")
	tt.ClickAt(c.Min.X+5, c.Min.Y+5) // it stays where it was begun
	if composing != "" || text != "日本x" {
		t.Fatalf("clicked: composed %q, typed %q", composing, text)
	}

	tt.Click("box") // the box has it now
	tt.Compose("y")
	if composing != "" {
		t.Fatalf("the canvas has %q of the text box", composing)
	}
	tt.Compose("")
	tt.Type("z")
	if other != "z" || text != "日本x" {
		t.Fatalf("the box has %q, the canvas %q", other, text)
	}
	tt.Ctx.setFocus(0)
	tt.Ctx.pass()
	if _, on := tt.TextInput(); !on {
		t.Fatal("off after the text box")
	}
	open = true
	tt.Ctx.pass()
	if _, on := tt.TextInput(); on {
		t.Fatal("on behind a dialog")
	}
	open, typing = false, false
	tt.Ctx.pass()
	tt.Ctx.pass()
	if _, on := tt.TextInput(); on {
		t.Fatal("on without the call")
	}
}

func TestCanvasScroll(t *testing.T) {
	var got CanvasInput
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		if _, in := u.Canvas("c"); in.WheelFineX != 0 || in.WheelFine != 0 {
			got = in
		}
	})
	defer tt.Close()
	c, _ := tt.Find("c")
	tt.Move(c.Min.X+20, c.Min.Y+20)
	tt.Scroll(10, -20)
	if got.ScrollX != 10 || got.ScrollY != -20 || got.WheelFineX != 0.25 || got.WheelFine != -0.5 || got.WheelX != 0 {
		t.Errorf("a touchpad: %+v", got)
	}
	tt.WheelFine(0.5, 0)
	if got.ScrollX != 0 || got.WheelFineX != 0.5 {
		t.Errorf("a wheel: %+v", got)
	}
}
