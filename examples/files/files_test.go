package files

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/randstev/vgoui/ui"
)

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "folder"), 0o755)
	os.WriteFile(filepath.Join(dir, "small.txt"), make([]byte, 10), 0o644)
	os.WriteFile(filepath.Join(dir, "big.bin"), make([]byte, 5000), 0o644)
	a := newApp()
	a.open(dir)
	tt := ui.NewTester(ui.Options{Width: 900, Height: 560}, a.view)
	defer tt.Close()
	names := func() (s string) {
		for _, e := range a.shown {
			s += e.name + " "
		}
		return
	}
	if names() != "folder big.bin small.txt " {
		t.Fatal(names())
	}
	tt.Click("Size")
	if names() != "folder small.txt big.bin " {
		t.Fatal("by size: ", names())
	}
	tt.Click("filter")
	tt.Type("sma")
	if names() != "small.txt " || tt.Has("big.bin") {
		t.Fatal("filtered: ", names())
	}
	a.filter = ""
	a.refresh()
	tt.Ctx.Wake()
	tt.Settle()
	r, ok := tt.Find("folder")
	if !ok {
		t.Fatal(tt.Dump())
	}
	tt.DoubleClickAt(r.Min.X+4, r.Min.Y+4)
	if a.folder != filepath.Join(dir, "folder") {
		t.Fatal("not entered: ", a.folder)
	}
	tt.Click("The parent folder (Backspace)")
	if a.folder != dir {
		t.Fatal("not back")
	}
	a.open(filepath.Join(dir, "none"))
	if a.status == "" || a.folder != dir {
		t.Fatal("no error told")
	}
}
