package platform

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

// With VGOUI_NATIVE=1 the tests open real windows: the main thread runs the
// event loop of AppKit, the tests a goroutine.

var nativeTests = os.Getenv("VGOUI_NATIVE") != ""

func TestMain(m *testing.M) {
	if !nativeTests {
		os.Exit(m.Run())
	}
	go func() { os.Exit(m.Run()) }()
	runLoopUntil(func() bool { return false })
}

func native(t *testing.T) {
	if !nativeTests {
		t.Skip("VGOUI_NATIVE=1 opens windows")
	}
}

func nativeWin(t *testing.T) Window {
	native(t)
	w := CreateWindow("Test", -1, -1, 300, 200, true, false)
	t.Cleanup(func() { RunOnUIThread(func() { w.Close() }) })
	RunOnUIThread(w.Show)
	return w
}

// What is posted runs while something posted before runs a loop of its own,
// as a panel of the system does
func TestNativePostInside(t *testing.T) {
	native(t)
	ok := make(chan bool, 1)
	Post(func() {
		ran := false
		go Post(func() { ran = true; wakeEventLoop() })
		end := time.Now().Add(3 * time.Second)
		runLoopUntil(func() bool { return ran || time.Now().After(end) })
		ok <- ran
	})
	select {
	case ran := <-ok:
		if !ran {
			t.Fatal("not run inside")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("stuck")
	}
}

func TestNativePostOrder(t *testing.T) {
	native(t)
	var got []int
	done := make(chan bool)
	for i := range 100 {
		Post(func() { got = append(got, i) })
	}
	Post(func() { close(done) })
	<-done
	for i, k := range got {
		if i != k {
			t.Fatal(got)
		}
	}
}

func TestNativePlace(t *testing.T) {
	w := nativeWin(t)
	RunOnUIThread(func() {
		w.Move(120, 140)
		if x, y := w.(*nativeWindow).requestWindowPosition(); x != 120 || y != 140 {
			t.Errorf("at %d, %d", x, y)
		}
		w.MoveClient(150, 190)
		if x, y := w.ClientToScreen(0, 0); x != 150 || y != 190 {
			t.Errorf("the client area at %d, %d", x, y)
		}
		w.MoveToCenterOfScreen()
		x, y := w.(*nativeWindow).requestWindowPosition()
		ax, ay, aw, ah := w.ScreenWorkArea(x, y)
		if l, r := x-ax, ax+aw-x-300; l-r > 1 || r-l > 1 || y < ay || y > ay+ah/2 {
			t.Errorf("in the middle: %d, %d of %d %d %d %d", x, y, ax, ay, aw, ah)
		}
	})
}

// A window closed by its own event
func TestNativeCloseInside(t *testing.T) {
	native(t)
	for range 5 {
		closed := make(chan bool)
		RunOnUIThread(func() {
			w := CreateWindow("Closes", -1, -1, 200, 100, true, false).(*nativeWindow)
			w.OnMouseButtonDown(func(MouseButton, int, int) {
				w.Close()
				close(closed)
			})
			w.Show()
			win := cocoaWindows[int(w.hwnd)]
			e := objc.ID(clsNSEvent).Send(objc.RegisterName("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
				uint(1), nsPoint{50, 50}, uint(0), float64(0), objc.Send[int](win, selWindowNumber), objc.ID(0), 0, 1, float32(1))
			objc.ID(clsNSApplication).Send(selSharedApplication).Send(selPostEventAtStart, e, false)
		})
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			t.Fatal("no press")
		}
	}
	time.Sleep(300 * time.Millisecond)
}

func TestNativePrint(t *testing.T) {
	native(t)
	out := filepath.Join(t.TempDir(), "out.pdf")
	req := PrintRequest{Title: "Test", MaxDPI: 72,
		PageCount: func(w, h int, dpi float64) int { return 2 },
		Render: func(page, w, h int, dpi float64) *image.RGBA {
			img := image.NewRGBA(image.Rect(0, 0, w, h))
			fillRGBA(img, color.RGBA{200, 220, 255, 255})
			return img
		}}
	var err error
	RunOnUIThread(func() {
		withAutoreleasePool(func() {
			info := objc.ID(objc.GetClass("NSPrintInfo")).Send(selSharedPrintInfo).Send(selCopy)
			info.Send(objc.RegisterName("setJobDisposition:"), goStringToNS("NSPrintSaveJob"))
			url := objc.ID(clsNSURL).Send(selFileURLWithPath, goStringToNS(out))
			info.Send(objc.RegisterName("dictionary")).Send(objc.RegisterName("setObject:forKey:"), url, goStringToNS("NSJobSavingURL"))
			err = printByInfo(info, req)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(b, -1)); n != 2 {
		t.Errorf("%d pages in %d bytes", n, len(b))
	}
}

func TestNativeTextInput(t *testing.T) {
	w := nativeWin(t).(*nativeWindow)
	var typed []rune
	var composed []string
	RunOnUIThread(func() {
		w.OnChar(func(r rune) { typed = append(typed, r) })
		w.OnCompose(func(s string, caret int) {
			if caret != len(s) {
				t.Errorf("the caret of %q at %d", s, caret)
			}
			composed = append(composed, s)
		})
		w.SetTextInputActive(true)
		tv := textInputViews[int(w.hwnd)]
		mark := func(s string) {
			tv.Send(selSetMarkedText, markArgs(goStringToNS(s), nsRange{uint(utf16Len(s)), 0})...)
		}
		insert := func(s string) {
			tv.Send(objc.RegisterName("insertText:replacementRange:"), goStringToNS(s), nsRange{1<<63 - 1, 0})
		}
		insert("a")
		mark("に")
		mark("にほ")
		insert("日本")
		mark("か")
		w.FinishComposition()
		insert("🙂")
	})
	if string(typed) != "a日本か🙂" {
		t.Errorf("typed %q", string(typed))
	}
	if s := composed; len(s) != 5 || s[0] != "に" || s[1] != "にほ" || s[2] != "" || s[3] != "か" || s[4] != "" {
		t.Errorf("composed %q", s)
	}
}

func TestLayoutKey(t *testing.T) {
	for _, x := range []struct {
		at   Key
		ch   rune
		want Key
	}{
		{KeyQ, 'a', KeyA},           // AZERTY
		{KeyQ, '\'', KeyApostrophe}, // Dvorak
		{KeyS, 'o', KeyO},           //
		{KeySemicolon, 'm', KeyM},   // AZERTY
		{KeyC, 'с', KeyC},           // Russian
		{KeySlash, '.', KeySlash},   // Russian
		{Key4, '\'', Key4},          // AZERTY
		{KeyArrowLeft, 0xF702, KeyArrowLeft},
		{KeyEnter, '\r', KeyEnter},
	} {
		if got := layoutKey(x.at, x.ch); got != x.want {
			t.Errorf("%v %q: %v", x.at, x.ch, got)
		}
	}
}

func TestExtensions(t *testing.T) {
	f := func(p ...string) FileDialogFilter { return FileDialogFilter{Patterns: p} }
	if got := extensionsList([]FileDialogFilter{f("*.txt", "*.md"), f("*.txt")}); len(got) != 2 {
		t.Error(got)
	}
	if got := extensionsList([]FileDialogFilter{f("*.txt"), f("*.*")}); got != nil {
		t.Error(got)
	}
}

// A key with Cmd goes to the window first, then to the menu bar: what the
// window takes (a text box's Cmd+C) does not reach the menus
func TestNativeMenuKeys(t *testing.T) {
	w := nativeWin(t).(*nativeWindow)
	saved, copied := 0, 0
	var keys []Key
	RunOnUIThread(func() {
		w.OnKeyDown(func(k Key, m KeyModifiers) bool {
			if k == KeyCommand {
				return false // the modifier itself
			}
			keys = append(keys, k)
			return k == KeyC // a text box copies
		})
		item := func(title, key string, n *int) NativeMenuItem {
			return NativeMenuItem{Title: title, KeyEquivalent: key, Cmd: true, OnClick: func() { *n++ }}
		}
		setNativeMenuBar("", []*NativeMenu{{Title: "File", Items: func() []NativeMenuItem {
			return []NativeMenuItem{item("Save", "s", &saved), item("Copy", "c", &copied)}
		}}})
		app := objc.ID(clsNSApplication).Send(selSharedApplication)
		app.Send(objc.RegisterName("activateIgnoringOtherApps:"), true)
		win := cocoaWindows[int(w.hwnd)]
		win.Send(objc.RegisterName("makeKeyAndOrderFront:"), objc.ID(0))
	})
	time.Sleep(300 * time.Millisecond)
	send := func(ch string, code uint16) {
		RunOnUIThread(func() {
			win := cocoaWindows[int(w.hwnd)]
			e := objc.ID(clsNSEvent).Send(objc.RegisterName("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
				uint(10), nsPoint{10, 10}, uint(nsEventModifierFlagCommand), float64(0), objc.Send[int](win, selWindowNumber), objc.ID(0),
				goStringToNS(ch), goStringToNS(ch), false, code)
			objc.ID(clsNSApplication).Send(selSharedApplication).Send(objc.RegisterName("sendEvent:"), e)
		})
	}
	if !objc.Send[bool](cocoaWindows[int(w.hwnd)], selIsKeyWindowName) {
		t.Skip("the window does not get the keyboard here")
	}
	send("c", 8)
	send("s", 1)
	if copied != 0 || saved != 1 {
		t.Fatalf("copied %d saved %d", copied, saved)
	}
	if len(keys) != 2 || keys[0] != KeyC || keys[1] != KeyS {
		t.Fatalf("the window got %v", keys)
	}
}
