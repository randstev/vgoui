package editor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/randstev/vgoui/ui"
)

func open(t *testing.T) (*app, *ui.Tester) {
	a := newApp()
	tt := ui.NewTester(ui.Options{Width: 760, Height: 560}, a.view)
	t.Cleanup(tt.Close)
	return a, tt
}

func TestFindReplace(t *testing.T) {
	a, tt := open(t)
	if !tt.Click("text") {
		t.Fatal("no editor")
	}
	tt.Key(ui.KeyH, ui.Mods{Ctrl: true})
	if _, ok := tt.Find("find"); !ok {
		t.Fatal("Ctrl+H did not open the find bar")
	}
	tt.Type("names")
	tt.Key(ui.KeyEnter, ui.Mods{})
	r, _ := tt.Find("replace")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	tt.Type("list")
	if !tt.Click("Replace all") {
		t.Fatal("no Replace all")
	}
	if _, ok := tt.Find("2 replaced"); !ok {
		t.Fatal("status")
	}
	if _, _, ok := a.doc.Find("range list", ui.Pos{}, 0); !ok {
		t.Fatal("not replaced")
	}
}

func TestTabs(t *testing.T) {
	a, tt := open(t)
	ctrl := ui.Mods{Ctrl: true}
	dir := t.TempDir()
	p1, p2 := filepath.Join(dir, "one.txt"), filepath.Join(dir, "two.go")
	os.WriteFile(p1, []byte("first\nsecond\n"), 0o644)
	os.WriteFile(p2, []byte("package two\n"), 0o644)
	tt.Drop([]string{p1, p2}, 300, 300)
	if len(a.files) != 2 || a.path != p2 {
		t.Fatalf("%d files, %s", len(a.files), a.path)
	}
	tt.Drop([]string{p1}, 300, 300) // open already
	if len(a.files) != 2 || a.path != p1 {
		t.Fatal("opened twice")
	}
	tt.Type("X")
	if a.doc.Line(0) != "Xfirst" {
		t.Fatalf("%q", a.doc.Line(0))
	}
	tt.Key(ui.KeyTab, ctrl)
	if a.path != p2 {
		t.Fatal("Ctrl+Tab")
	}
	if dir := os.Getenv("VGOUI_SHOTS"); dir != "" {
		tt.SavePNG(filepath.Join(dir, "editor-tabs.png"))
	}
	tt.Key(ui.KeyTab, ctrl)
	tt.Key(ui.KeyW, ctrl)
	if !tt.Has("Lose changes") {
		t.Fatal("closed without a question")
	}
	tt.Click("Cancel")
	tt.Key(ui.KeyS, ctrl)
	if b, _ := os.ReadFile(p1); string(b) != "Xfirst\nsecond\n" {
		t.Fatalf("saved %q", b)
	}
	tt.Key(ui.KeyG, ctrl)
	tt.Type("2")
	tt.Key(ui.KeyEnter, ui.Mods{})
	tt.Type("Y")
	if a.doc.Line(1) != "Ysecond" {
		t.Fatalf("%q", a.doc.Line(1))
	}
	tt.Key(ui.KeyZ, ctrl)
	tt.Key(ui.KeyW, ctrl)
	if a.doc.Modified() || len(a.files) != 1 {
		t.Fatal("not closed")
	}
	tt.Key(ui.KeyW, ctrl)
	if len(a.files) != 1 || a.path != "" {
		t.Fatal("the last one leaves an empty one")
	}
}
