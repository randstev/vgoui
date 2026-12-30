package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randstev/vgoui/ui"
)

func TestDesktop(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(ui.Options{Width: 860, Height: 660}, a.view)
	defer tt.Close()
	click := func(s string) {
		t.Helper()
		if !tt.Click(s) {
			t.Fatalf("no %q:\n%s", s, tt.Dump())
		}
	}

	click("An icon in the tray")
	if a.tray == nil {
		t.Fatal("no tray")
	}
	click("Notify")
	if title, _ := tt.Notification(false); title != "Hello" {
		t.Fatal("no notification")
	}
	tt.Notification(true)
	tt.Settle()
	if !strings.Contains(tt.Dump(), "clicked") {
		t.Fatal("the click was not told")
	}
	click("Ctrl+Shift+F9 anywhere shows the window")
	if !tt.Hotkey(ui.KeyF9, ui.Mods{Ctrl: true, Shift: true}) {
		t.Fatal("no hotkey")
	}
	click("Start with the system")
	if !ui.Autostart(appName) {
		t.Fatal("no autostart")
	}
	click("Start with the system")
	click("Copy a picture")
	click("Paste a picture")
	if a.pasted == nil {
		t.Fatal("no picture")
	}
	tt.Drop([]string{"a.txt", "b.txt"}, 200, 200)
	click("Drag them to another program")
	tt.Settle()
	if dir := os.Getenv("VGOUI_SHOTS"); dir != "" {
		tt.SavePNG(filepath.Join(dir, "desktop.png"))
	}
	click("Minimizing the window hides it there")
	if tt.RequestMinimize() {
		t.Fatal("minimized, not hidden")
	}
	tt.TrayClick()
	click("Minimizing the window hides it there")
	if !tt.RequestMinimize() {
		t.Fatal("not minimized as usual")
	}
	tt.TrayPick("Quit")
	if a.tray != nil || a.hotkey {
		t.Fatal("not given back")
	}
}
