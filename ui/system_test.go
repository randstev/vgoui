package ui

import (
	"image"
	"image/color"
	"math"
	"os"
	"testing"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

func TestTray(t *testing.T) {
	platform.SetHeadless()
	tr, err := NewTray(image.NewRGBA(image.Rect(0, 0, 16, 16)), "tip")
	if err != nil {
		t.Fatal(err)
	}
	clicks, quit := 0, 0
	tr.OnClick(func() { clicks++ })
	tr.SetMenu(TrayItem{Text: "More", Items: []TrayItem{{Text: "Quit", OnClick: func() { quit++ }}}}, TrayItem{})
	h := &platform.Headless
	if tip, _ := h.TrayTooltip(); tip != "tip" {
		t.Errorf("tooltip %q", tip)
	}
	if !h.TrayClick() || clicks != 1 {
		t.Error("no click")
	}
	if !h.TrayPick("Quit") || quit != 1 {
		t.Error("no pick")
	}
	tr.Close()
	if h.TrayClick() {
		t.Error("the icon stayed")
	}
}

func TestDesktop(t *testing.T) {
	platform.SetHeadless()
	h := &platform.Headless
	n := 0
	if Notify("a", "b", func() { n++ }) != nil || h.Notifications[len(h.Notifications)-1] != [2]string{"a", "b"} {
		t.Error("no notification")
	}
	h.ClickNotification()
	stop, err := Hotkey(KeyF9, Mods{Ctrl: true}, func() { n++ })
	if err != nil || !h.PressHotkey(Mods{Ctrl: true}, KeyF9) || n != 2 {
		t.Error("no hotkey")
	}
	stop()
	if h.PressHotkey(Mods{Ctrl: true}, KeyF9) {
		t.Error("the hotkey stayed")
	}
	SetAutostart("x", true)
	if !Autostart("x") {
		t.Error("no autostart")
	}
	SetAutostart("x", false)
	if Autostart("x") {
		t.Error("autostart stayed")
	}
	if len(Screens()) == 0 || !Screens()[0].Primary {
		t.Error("no screens")
	}
}

func TestSystemTheme(t *testing.T) {
	tt := NewTester(Options{SystemTheme: true}, func(u *Ctx) { u.Label("x") })
	defer tt.Close()
	h := &platform.Headless
	defer h.SetDark(false)
	h.SetDark(true)
	tt.Settle()
	if !tt.Ctx.Theme().Dark {
		t.Error("not dark after the desktop")
	}
	tt.Ctx.SetTheme(LightTheme())
	h.SetDark(false)
	h.SetDark(true)
	if tt.Ctx.Theme().Dark {
		t.Error("SetTheme did not stop following")
	}
}

func TestRememberPlace(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", os.Getenv("AppData"))
	t.Setenv("HOME", os.Getenv("AppData"))
	view := func(u *Ctx) {}
	opts := Options{Width: 300, Height: 200, Remember: "ui-test"}
	tt := NewTester(opts, view)
	tt.w.Move(123, 145)
	tt.Resize(420, 333)
	tt.Close()
	tt = NewTester(opts, view)
	x, y := tt.Ctx.WindowPos()
	w, h := tt.Ctx.WindowSize()
	if x != 123 || y != 145 || w != 420 || h != 333 {
		t.Fatalf("opened at %d,%d %dx%d", x, y, w, h)
	}
	tt.Ctx.Maximize()
	tt.Close()
	tt = NewTester(opts, view)
	if !tt.Ctx.Maximized() {
		t.Error("not maximized again")
	}
	tt.Close()
}

// Where nobody tells the place of a window the place saved stays
func TestRememberPlaceless(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", os.Getenv("AppData"))
	t.Setenv("HOME", os.Getenv("AppData"))
	defer func() { platform.Headless.Placeless = false }()
	// run opens the window, as it was left, and leaves it with another size
	run := func(name string, placeless bool, w, h int) (x0, y0, w0, h0 int) {
		platform.Headless.Placeless = placeless
		tt := NewTester(Options{Width: 300, Height: 200, Remember: name}, func(u *Ctx) {})
		x0, y0 = tt.Ctx.WindowPos()
		w0, h0 = tt.Ctx.WindowSize()
		if !placeless && x0 == 0 && y0 == 0 {
			t.Error("in the corner")
		}
		tt.Resize(w, h)
		tt.Close()
		return
	}
	cx, cy, _, _ := run("a", true, 400, 250) // never seen before: no place at all
	if cx != 0 || cy != 0 {
		t.Fatal("the test tells the place")
	}
	if _, _, w, h := run("a", true, 410, 260); w != 400 || h != 250 {
		t.Fatalf("%dx%d", w, h)
	}
	if _, _, w, h := run("a", false, 420, 270); w != 410 || h != 260 { // and not in the corner
		t.Fatalf("%dx%d", w, h)
	}

	platform.Headless.Placeless = false
	tt := NewTester(Options{Width: 300, Height: 200, Remember: "b"}, func(u *Ctx) {})
	tt.w.Move(123, 145)
	tt.Close()
	run("b", true, 500, 350)
	run("b", true, 510, 360)
	if x, y, w, h := run("b", false, 510, 360); x != 123 || y != 145 || w != 510 || h != 360 {
		t.Fatalf("opened at %d,%d %dx%d", x, y, w, h)
	}
}

func TestWindowState(t *testing.T) {
	closes := 0
	var tt *Tester
	tt = NewTester(Options{OnClose: func() bool { closes++; tt.Ctx.Hide(); return false }}, func(u *Ctx) {})
	u := tt.Ctx
	if tt.w.RequestClose() || tt.w.Visible() {
		t.Error("OnClose did not hide the window")
	}
	u.Show()
	u.SetFullscreen(true)
	if !tt.w.Visible() || !u.Fullscreen() {
		t.Error("not shown in full screen")
	}
	u.SetOpacity(0.5)
	u.SetTaskbarProgress(0.25)
	u.SetAlwaysOnTop(true)
	if tt.w.Opacity() != 0.5 || tt.w.Progress() != 0.25 || !tt.w.OnTop() {
		t.Error("the window's state")
	}
	u.DragFiles([]string{"a"}, nil)
	tt.Settle()
	if len(tt.w.Dragged()) != 1 {
		t.Error("no files dragged")
	}
	tt.Close()
	if !tt.w.Closed() {
		t.Error("Close must close whatever OnClose says")
	}
	if closes != 1 {
		t.Errorf("OnClose asked %d times", closes)
	}
}

func TestSingleInstance(t *testing.T) {
	platform.SetHeadless()
	dir, err := os.MkdirTemp("", "one") // short: a socket's path has a limit
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	for _, v := range []string{"LocalAppData", "XDG_CACHE_HOME", "HOME"} {
		t.Setenv(v, dir)
	}
	var got []string
	calls := 0
	if !SingleInstance("test", func(a []string) { got, calls = a, calls+1 }) {
		t.Fatal("the first copy is told to quit")
	}
	old := os.Args
	os.Args = []string{"prog", "file.txt"}
	defer func() { os.Args = old }()
	if SingleInstance("test", nil) {
		t.Fatal("two copies")
	}
	for k := 0; k < 200 && calls == 0; k++ {
		time.Sleep(5 * time.Millisecond)
		platform.RunHeadlessPosted()
	}
	if calls != 1 || len(got) != 1 || got[0] != "file.txt" {
		t.Fatalf("got %v", got)
	}
}

func TestClipboardImage(t *testing.T) {
	platform.SetHeadless()
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.SetRGBA(1, 1, color.RGBA{9, 8, 7, 255})
	if err := SetClipboardImage(img); err != nil {
		t.Fatal(err)
	}
	got, err := ClipboardImage()
	if err != nil || got == nil || got.Bounds() != img.Rect {
		t.Fatal(got, err)
	}
	if r, g, b, _ := got.At(1, 1).RGBA(); r>>8 != 9 || g>>8 != 8 || b>>8 != 7 {
		t.Error("another colour")
	}
	SetClipboard("text")
	if got, _ := ClipboardImage(); got != nil {
		t.Error("an image of a text")
	}
}

func TestDrawImage(t *testing.T) {
	img := DrawImage(100, 50, 2, func(p *Painter) {
		p.Layer(1, func(p *Painter) { p.Rect(10, 10, 20, 20, 0, testBlack) })
		p.Text(40, 10, "Hi", testBlack)
	})
	if img.Rect.Dx() != 200 || img.Rect.Dy() != 100 {
		t.Fatal(img.Rect)
	}
	near(t, "the square", float64(img.RGBAAt(40, 40).A), 255, 0)
	near(t, "around it", float64(img.RGBAAt(10, 40).A), 0, 0)
	a := 0.0
	for x := 80; x < 130; x++ {
		a = math.Max(a, float64(img.RGBAAt(x, 45).A))
	}
	if a < 100 {
		t.Error("no text")
	}
}

// a press of the window's timer is asked only when something is due
func TestQuietTimer(t *testing.T) {
	text, spin := "", false
	tt := NewTester(Options{}, func(u *Ctx) {
		u.TextBox("box", &text)
		u.Button("b")
		u.Tooltip("tip")
		if spin {
			u.Animate()
		}
	})
	defer tt.Close()
	if d := tt.w.Timer(); d >= 0 && d != 0 {
		t.Errorf("a timer of %v with nothing to do", d)
	}
	tt.Click("box")
	if d := tt.w.Timer(); d <= 0 || d > time.Second {
		t.Errorf("the caret's timer: %v", d)
	}
	r, _ := tt.Find("b")
	tt.Click("b")
	tt.Move(r.Max.X+50, r.Max.Y+50)
	if d := tt.w.Timer(); d >= 0 {
		t.Errorf("a timer of %v after the focus left", d)
	}
	tt.Move(r.Min.X+3, r.Min.Y+3)
	if d := tt.w.Timer(); d <= 0 {
		t.Errorf("the tooltip's timer: %v", d)
	}
	tt.Move(r.Max.X+50, r.Max.Y+50)
	spin = true
	tt.Ctx.pass()
	runs := tt.Ctx.Stats().Runs
	time.Sleep(20 * time.Millisecond)
	tt.Tick()
	if tt.Ctx.Stats().Runs == runs {
		t.Error("no frame of an animation")
	}
}

func TestShortcutWhileTyping(t *testing.T) {
	text, fired := "", 0
	tt := NewTester(Options{}, func(u *Ctx) {
		if u.Shortcut(KeyL, Mods{}) || u.Shortcut(KeyDelete, Mods{}) {
			fired++
		}
		u.TextBox("box", &text)
	})
	defer tt.Close()
	tt.Key(KeyL, Mods{})
	if fired != 1 {
		t.Fatal("no shortcut")
	}
	tt.Click("box")
	tt.Key(KeyL, Mods{})
	tt.Key(KeyDelete, Mods{})
	if fired != 1 {
		t.Fatal("a shortcut took a key of the text box")
	}
}
