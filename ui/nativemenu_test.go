package ui

import (
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

func TestNativeMenuBar(t *testing.T) {
	var bar []*platform.NativeMenu
	nativeMenus, setNativeBar = true, func(_ string, m []*platform.NativeMenu) bool { bar = m; return true }
	defer func() { nativeMenus, setNativeBar = false, platform.SetNativeMenuBar }()
	opened, wrap, recent, dialog := 0, false, "", false
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.MenuBar(func() {
			u.Menu("&File", func() {
				if u.MenuItem("&Open…", "Ctrl+O") {
					opened++
				}
				u.Menu("Recent", func() {
					for _, f := range []string{"a.txt", "b.txt"} {
						if u.MenuItem(f, "") {
							recent = f
						}
					}
				})
				u.MenuSeparator()
				u.MenuCheck("&Wrap", "Ctrl+Shift+W", &wrap)
				u.MenuSeparator()
			})
			u.Enabled(false).Menu("&Edit", func() { u.MenuItem("Undo", "Ctrl+Z") })
		})
		u.Button("First")
		u.Message("msg", "Note", "Hi", &dialog)
	})
	defer tt.Close()
	if len(bar) != 2 || bar[0].Title != "File" || bar[1].Title != "Edit" {
		t.Fatal(bar)
	}
	if r, _ := tt.Find("First"); r.Min.Y != tt.Ctx.theme.Padding {
		t.Fatal("the bar takes room in the window", r)
	}
	items := bar[0].Items()
	if len(items) != 4 || items[0].Title != "Open…" || items[0].KeyEquivalent != "o" || !(items[0].Cmd || items[0].Ctrl) ||
		items[1].Submenu == nil || !items[2].Separator || items[3].KeyEquivalent != "w" || !items[3].Shift {
		t.Fatalf("%+v", items)
	}
	if bar[1].Items() != nil {
		t.Fatal("a disabled menu has items")
	}
	items[0].OnClick()
	tt.Settle()
	if opened != 1 {
		t.Fatal("not picked", opened)
	}
	items[3].OnClick()
	tt.Settle()
	if !wrap || !bar[0].Items()[3].Checked {
		t.Fatal("not checked")
	}
	sub := bar[0].Items()[1].Submenu.Items()
	sub[1].OnClick()
	tt.Settle()
	if recent != "b.txt" {
		t.Fatal(recent)
	}
	// behind a dialog nothing is picked
	dialog = true
	tt.Ctx.Wake()
	tt.Settle()
	if it := bar[0].Items(); !it[0].Disabled {
		t.Fatal("enabled behind a dialog")
	}
	if k, _, _, _, _ := macKeyEquivalent("Del"); k != "" {
		t.Fatal("a key without Cmd in the bar")
	}
	if k, _, _, _, _ := macKeyEquivalent("F5"); k != string(rune(0xF708)) {
		t.Fatal("F5")
	}
	if k, _, _, _, cmd := macKeyEquivalent("Cmd++"); k != "+" || !cmd {
		t.Fatal("plus")
	}
}
