package showcase

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/ui"
)

func TestDialogs(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(ui.Options{Width: 720, Height: 520}, a.view)
	defer tt.Close()
	d := &a.dlg
	shot := func(name string) {
		img := tt.Render()
		if dir := os.Getenv("VGOUI_SHOTS"); dir != "" {
			f, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
	result := func(want string) {
		t.Helper()
		if !strings.Contains(d.result, want) || !tt.Has(d.result) {
			t.Fatalf("%q, not %q\n%s", d.result, want, tt.Dump())
		}
	}
	esc, enter := ui.KeyEsc, ui.KeyEnter
	tt.Click("Dialogs")
	shot("page-dialogs")

	tt.Click("Message…")
	shot("dialog-message")
	tt.Click("Question…") // behind it: nothing
	if d.confirm || !d.message {
		t.Fatal("a button behind the dialog was pressed")
	}
	tt.Click("OK")
	result("was read")

	tt.Click("Question…")
	shot("dialog-question")
	tt.Key(esc, ui.Mods{})
	result("Cancelled")
	tt.Click("Question…")
	tt.Click("Delete")
	result("Delete")

	tt.Click("Line of text…")
	tt.Type("Bob") // the text in it is selected
	shot("dialog-prompt")
	tt.Key(enter, ui.Mods{})
	result("Hello, Bob!")
	tt.Click("Line of text…")
	tt.Type("Eve")
	tt.Key(esc, ui.Mods{})
	result("still Bob")

	// the form: Escape asks when something was changed
	tt.Click("Form…")
	tt.Key(esc, ui.Mods{})
	if d.form || d.lose {
		t.Fatal("asked though nothing was changed")
	}
	tt.Click("Form…")
	tt.Type("Dan")
	tt.Click("Large")
	tt.Key(esc, ui.Mods{})
	shot("dialog-form-lose")
	if !d.form || !d.lose {
		t.Fatal("not asked")
	}
	tt.Key(esc, ui.Mods{}) // stay
	if !d.form || d.lose {
		t.Fatal("the form is closed")
	}
	tt.Click("mail")
	tt.Key(ui.KeyA, ui.Mods{Ctrl: true})
	tt.Type("nowhere")
	tt.Key(enter, ui.Mods{})
	if !d.form || !tt.Has("The e-mail has no @.") {
		t.Fatal("a wrong order was taken")
	}
	tt.Type("@example.com")
	shot("dialog-form")
	tt.Click("Save")
	result("Dan, nowhere@example.com, Large")
	tt.Click("Form…")
	tt.Type("Zoe")
	tt.Click("Cancel")
	tt.Click("Lose")
	result("not changed")
	if d.form || d.saved.name != "Dan" {
		t.Fatalf("%v %q", d.form, d.saved.name)
	}

	tt.Click("Work…")
	d.started = time.Now().Add(-workTime / 2)
	tt.Ctx.Wake()
	tt.Settle()
	shot("dialog-work")
	tt.Click("Stop")
	result("Stopped at 5")
	tt.Click("Work…")
	d.started = time.Now().Add(-workTime)
	tt.Ctx.Wake()
	tt.Settle()
	result("is done")

	tt.Answer("a.txt", "b.txt")
	tt.Click("Open a file…")
	tt.Settle()
	result("a.txt, b.txt")
	tt.Answer()
	tt.Click("Choose a folder…")
	tt.Settle()
	result("No file")
}
