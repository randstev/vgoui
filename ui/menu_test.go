package ui

import (
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

type menuApp struct {
	got  []string
	wrap bool
}

func (a *menuApp) view(u *Ctx) {
	u.MenuBar(func() {
		u.Menu("&File", func() {
			if u.MenuItem("&New", "Ctrl+N") {
				a.got = append(a.got, "new")
			}
			if u.MenuItem("&Open", "Ctrl+O") {
				a.got = append(a.got, "open")
			}
			u.Menu("&Recent", func() {
				if u.MenuItem("a.txt", "") {
					a.got = append(a.got, "a")
				}
				if u.MenuItem("b.txt", "") {
					a.got = append(a.got, "b")
				}
			})
			u.MenuCheck("&Wrap", "", &a.wrap)
			u.MenuSeparator()
			if u.Enabled(false).MenuItem("&Print", "") {
				a.got = append(a.got, "print")
			}
			if u.MenuItem("E&xit", "") {
				a.got = append(a.got, "exit")
			}
		})
		u.Menu("&Edit", func() {
			if u.MenuItem("&Undo", "") {
				a.got = append(a.got, "undo")
			}
		})
	})
	u.Label("Body")
	u.ContextMenu("body", func() {
		if u.MenuItem("Copy", "") {
			a.got = append(a.got, "copy")
		}
	})
}

func (a *menuApp) last() string {
	if len(a.got) == 0 {
		return ""
	}
	return a.got[len(a.got)-1]
}

func TestMenuMouse(t *testing.T) {
	a := &menuApp{}
	tt := NewTester(Options{Width: 400, Height: 300}, a.view)
	defer tt.Close()
	tt.Render()

	if r, _ := tt.Find("Body"); r.Min.Y < tt.Ctx.theme.ControlHeight {
		t.Fatalf("the body %v is not below the menu bar", r)
	}
	tt.Click("File")
	if _, ok := tt.Find("New"); !ok {
		t.Fatal("File did not open")
	}
	savePNG(t, tt, "menu-open")
	tt.Click("Open")
	if a.last() != "open" {
		t.Fatalf("got %v", a.got)
	}
	if _, ok := tt.Find("New"); ok {
		t.Fatal("the menu stayed open")
	}

	// a submenu opens on hover
	tt.Click("File")
	r, _ := tt.Find("Recent")
	tt.Move(r.Min.X+10, r.Min.Y+r.Dy()/2)
	if _, ok := tt.Find("b.txt"); !ok {
		t.Fatal("the submenu did not open on hover")
	}
	savePNG(t, tt, "menu-sub")
	tt.Click("b.txt")
	if a.last() != "b" {
		t.Fatalf("got %v", a.got)
	}

	// a disabled item does nothing; the check toggles
	tt.Click("File")
	tt.Click("Print")
	if a.last() == "print" {
		t.Fatal("a disabled item was chosen")
	}
	tt.Click("Wrap")
	if !a.wrap {
		t.Fatal("the check did not toggle")
	}

	// a press elsewhere closes the menu
	tt.Click("Edit")
	tt.ClickAt(200, 250)
	if _, ok := tt.Find("Undo"); ok {
		t.Fatal("a press outside did not close the menu")
	}
}

func TestMenuKeys(t *testing.T) {
	a := &menuApp{}
	tt := NewTester(Options{Width: 400, Height: 300}, a.view)
	defer tt.Close()
	tt.Render()

	tt.Key(platform.KeyF, Mods{Alt: true}) // Alt+F opens File, New highlighted
	if _, ok := tt.Find("New"); !ok {
		t.Fatal("Alt+F did not open File")
	}
	savePNG(t, tt, "menu-keys")
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyEnter, Mods{})
	if a.last() != "open" {
		t.Fatalf("Down, Enter: got %v", a.got)
	}

	tt.Key(KeyF10, Mods{})
	tt.Key(KeyRight, Mods{}) // to Edit
	tt.Key(KeyEnter, Mods{})
	if a.last() != "undo" {
		t.Fatalf("F10, Right, Enter: got %v", a.got)
	}

	tt.Key(platform.KeyF, Mods{Alt: true})
	tt.Key(platform.KeyX, Mods{}) // the mnemonic of Exit
	if a.last() != "exit" {
		t.Fatalf("mnemonic: got %v", a.got)
	}

	tt.Key(platform.KeyF, Mods{Alt: true})
	tt.Key(platform.KeyR, Mods{}) // Recent opens
	tt.Key(KeyDown, Mods{})       // a.txt -> b.txt
	tt.Key(KeyEnter, Mods{})
	if a.last() != "b" {
		t.Fatalf("submenu by keys: got %v", a.got)
	}

	tt.Key(platform.KeyF, Mods{Alt: true})
	tt.Key(KeyEsc, Mods{})
	if _, ok := tt.Find("New"); ok {
		t.Fatal("Escape did not close the menu")
	}
}

func TestContextMenu(t *testing.T) {
	a := &menuApp{}
	tt := NewTester(Options{Width: 400, Height: 300}, a.view)
	defer tt.Close()
	tt.Render()
	r, _ := tt.Find("Body")
	tt.RightClickAt(r.Min.X+5, r.Min.Y+5)
	cr, ok := tt.Find("Copy")
	if !ok {
		t.Fatal("no context menu")
	}
	if cr.Min.Y < r.Min.Y {
		t.Fatalf("the context menu %v is not at the pointer", cr)
	}
	tt.Click("Copy")
	if a.last() != "copy" {
		t.Fatalf("got %v", a.got)
	}
}

func TestDialog(t *testing.T) {
	var ask, inner bool
	var answer DialogResult
	behind, shortcut := 0, 0
	name := ""
	tt := NewTester(Options{Width: 500, Height: 360}, func(u *Ctx) {
		if u.Shortcut(KeyF2, Mods{}) {
			shortcut++
		}
		if u.Button("Ask") {
			ask = true
		}
		if u.Button("Behind") {
			behind++
		}
		switch u.Dialog("ask", "Question", &ask, func() {
			u.Label("Your name?")
			u.TextBox("name", &name)
			if u.Button("More") {
				inner = true
			}
			u.Message("inner", "Inner", "A dialog over a dialog.", &inner)
			u.Row(func() {
				u.Spacer()
				if u.Button("Yes") {
					answer, ask = DialogAccept, false
				}
				if u.Button("No") {
					answer, ask = DialogCancel, false
				}
			})
		}) {
		case DialogAccept:
			answer, ask = DialogAccept, false
		case DialogCancel:
			answer, ask = DialogCancel, false
		}
	})
	defer tt.Close()
	tt.Render()

	r0, _ := tt.Find("Ask")
	askID := tt.Ctx.hitFlag(r0.Min.X+2, r0.Min.Y+2, fFocus)
	tt.Click("Ask")
	if !ask {
		t.Fatal("not open")
	}
	// the focus moved into the dialog: typing goes to its text box
	tt.Type("Ada")
	if name != "Ada" {
		t.Fatalf("name %q: the focus is not in the dialog", name)
	}
	savePNG(t, tt, "dialog")
	// nothing behind it takes input
	r, _ := tt.Find("Behind")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	tt.Key(KeyF2, Mods{})
	if behind != 0 || shortcut != 0 {
		t.Fatalf("behind the dialog: click %d, shortcut %d", behind, shortcut)
	}
	// a dialog over the dialog
	tt.Click("More")
	if _, ok := tt.Find("A dialog over a dialog."); !ok {
		t.Fatal("the inner dialog did not open")
	}
	savePNG(t, tt, "dialog-nested")
	tt.Click("Yes") // under the inner one: nothing
	if !ask {
		t.Fatal("the outer dialog took a click under the inner one")
	}
	tt.Key(KeyEnter, Mods{}) // OK of the inner one
	if inner {
		t.Fatal("Enter did not close the inner dialog")
	}
	// Tab cycles inside the dialog
	for range 10 {
		tt.Key(KeyTab, Mods{})
		if !tt.Ctx.inOverlay(tt.Ctx.focus) {
			t.Fatal("Tab left the dialog")
		}
	}
	tt.Key(KeyEsc, Mods{})
	if ask || answer != DialogCancel {
		t.Fatalf("Escape: open %v, answer %v", ask, answer)
	}
	if tt.Ctx.focus != askID {
		t.Fatal("the focus did not come back to Ask")
	}
	tt.Click("Behind")
	if behind != 1 {
		t.Fatal("the window takes no input after the dialog")
	}
}

func TestEditContextMenu(t *testing.T) {
	s := "hello world"
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) { u.TextBox("t", &s) })
	defer tt.Close()
	r, _ := tt.Find("t")
	tt.Click("t")
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.RightClickAt(r.Min.X+10, r.Min.Y+5)
	if !tt.Click("Delete") {
		t.Fatal("no Delete item")
	}
	if s != "" {
		t.Fatalf("delete: %q", s)
	}
	tt.RightClickAt(r.Min.X+10, r.Min.Y+5)
	tt.Click("Undo")
	if s != "hello world" {
		t.Fatalf("undo: %q", s)
	}
	tt.RightClickAt(r.Min.X+10, r.Min.Y+5)
	tt.Click("Redo")
	if s != "" {
		t.Fatalf("redo: %q", s)
	}
}

func TestPrompt(t *testing.T) {
	open := false
	name := "old.txt"
	var got DialogResult
	tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) {
		if u.Button("Rename") {
			open = true
		}
		if r := u.Prompt("rename", "Rename", "New name:", &name, &open); r != DialogNone {
			got = r
		}
	})
	defer tt.Close()
	tt.Click("Rename")
	// the box has the focus with its text selected: typing replaces it
	tt.Type("new.txt")
	tt.Key(KeyEnter, Mods{})
	if got != DialogAccept || name != "new.txt" || open {
		t.Fatalf("got %v name %q open %v", got, name, open)
	}
}

// One move of the pointer is one event: what it closes must go in the same
// frame, whichever was recorded first
func TestMenuSwitch(t *testing.T) {
	bar := func(u *Ctx) {
		u.MenuBar(func() {
			u.Menu("One", func() {
				u.MenuItem("a1", "")
				u.Menu("a2", func() { u.MenuItem("deep2", "") })
				u.Menu("a3", func() { u.MenuItem("deep3", "") })
			})
			u.Menu("Two", func() { u.MenuItem("b1", "") })
			u.Menu("Three", func() { u.MenuItem("c1", "") })
		})
		u.Label("Body")
	}
	tt := NewTester(Options{Width: 500, Height: 400}, bar)
	defer tt.Close()
	tt.Render()
	move := func(s string) {
		t.Helper()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q\n%s", s, tt.Dump())
		}
		tt.Move(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	}
	check := func(menus, lit int) {
		t.Helper()
		nm, nl, titles := 0, 0, 0
		for i := range tt.Ctx.shown.nodes {
			switch n := &tt.Ctx.shown.nodes[i]; {
			case n.kind == kMenu:
				nm++
			case n.kind == kMenuItem && n.on:
				nl++
			case n.kind == kMenuTitle && n.on:
				titles++
			}
		}
		if nm != menus || nl != lit || titles > 1 {
			t.Fatalf("%d menus, %d lit items, %d lit titles; want %d, %d, 1 at most", nm, nl, titles, menus, lit)
		}
	}
	tt.Click("One")
	check(1, 0)
	for _, s := range []string{"Two", "Three", "Two", "One", "Three", "One"} {
		move(s)
		check(1, 0)
	}
	move("a1")
	check(1, 1)
	move("a2")
	check(2, 1)
	move("a3")
	check(2, 1)
	move("a2")
	check(2, 1)
	move("a1")
	check(1, 1)
	move("a3")
	check(2, 1)
	tt.Key(KeyEsc, Mods{})
	tt.Key(KeyEsc, Mods{})
	check(0, 0)
	tt.Key(KeyF10, Mods{})
	tt.Key(KeyRight, Mods{})
	check(1, 1)
}
