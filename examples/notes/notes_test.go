package notes

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/randstev/vgoui/ui"
)

func TestNotes(t *testing.T) {
	view := New()
	tt := ui.NewTester(ui.Options{Width: 640, Height: 420}, view)
	defer tt.Close()
	shot := func(name string) {
		img := tt.Render()
		if dir := os.Getenv("VGOUI_SHOTS"); dir != "" {
			f, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
	shot("notes")
	// a context menu on a row: Delete asks first
	r, _ := tt.Find("Ideas")
	tt.RightClickAt(r.Min.X+10, r.Min.Y+5)
	if _, ok := tt.Find("Duplicate"); !ok {
		t.Fatal("no context menu")
	}
	shot("notes-context")
	tt.Click("Delete…")
	if _, ok := tt.Find(`Delete the note "Ideas"?`); !ok {
		t.Fatal("no question")
	}
	shot("notes-confirm")
	tt.Key(ui.KeyEnter, ui.Mods{}) // Delete is focused
	if _, ok := tt.Find("Ideas"); ok {
		t.Fatal("the note was not deleted")
	}
	// Ctrl+N adds a note; the menu shows the shortcut
	tt.Key(ui.KeyN, ui.Mods{Ctrl: true})
	if _, ok := tt.Find("New note"); !ok {
		t.Fatal("Ctrl+N")
	}
	// Help > About by the mnemonics, closed by Escape
	tt.Key(ui.KeyH, ui.Mods{Alt: true})
	tt.Key(ui.KeyA, ui.Mods{})
	if _, ok := tt.Find("About Notes"); !ok {
		t.Fatal("About did not open")
	}
	tt.Key(ui.KeyEsc, ui.Mods{})
	if _, ok := tt.Find("About Notes"); ok {
		t.Fatal("About did not close")
	}
}
