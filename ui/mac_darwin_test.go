package ui

import (
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

// Cmd with an arrow goes to the ends of the line and of the text, Option
// with one by words; Cmd+Backspace erases to the start of the line
func TestMacTextKeys(t *testing.T) {
	s := "one two three"
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) { u.TextBox("s", &s) })
	defer tt.Close()
	tt.Click("s")
	cmd, opt := Mods{Cmd: true}, Mods{Alt: true}
	tt.Key(KeyLeft, cmd)
	tt.Type("<")
	tt.Key(KeyRight, cmd)
	tt.Key(KeyLeft, opt)
	tt.Type("|")
	tt.Key(KeyRight, cmd)
	tt.Type(">")
	if s != "<one two |three>" {
		t.Fatalf("%q", s)
	}
	tt.Key(KeyLeft, opt)
	tt.Key(KeyBackspace, cmd)
	if s != "three>" {
		t.Fatalf("%q", s)
	}
	tt.Key(KeyLeft, Mods{Cmd: true, Shift: true})
	tt.Key(KeyRight, Mods{Cmd: true, Shift: true})
	tt.Type("x")
	if s != "x" {
		t.Fatalf("%q", s)
	}

	d := NewTextDoc("one\ntwo three\nfour")
	ed := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) { u.Editor("e", d, nil) })
	defer ed.Close()
	ed.Click("e")
	ed.Key(KeyUp, cmd)
	ed.Type("<")
	ed.Key(KeyDown, cmd)
	ed.Type(">")
	if d.Text() != "<one\ntwo three\nfour>" {
		t.Fatalf("%q", d.Text())
	}
	ed.Key(KeyUp, Mods{})
	ed.Key(KeyRight, cmd)
	ed.Key(KeyBackspace, cmd)
	if d.Text() != "<one\n\nfour>" {
		t.Fatalf("%q", d.Text())
	}
}

// A shortcut with Ctrl is of Cmd on a Mac, and of Ctrl too
func TestMacShortcut(t *testing.T) {
	n := 0
	tt := NewTester(Options{}, func(u *Ctx) {
		if u.Shortcut(KeyS, Mods{Ctrl: true, Shift: true}) {
			n++
		}
	})
	defer tt.Close()
	for _, m := range []Mods{{Cmd: true, Shift: true}, {Ctrl: true, Shift: true}, {Cmd: true}, {Ctrl: true, Cmd: true, Shift: true}} {
		tt.Key(KeyS, m)
	}
	if n != 2 {
		t.Fatalf("%d times", n)
	}
	if a, b := shownShortcut("Ctrl+Shift+S"), shownShortcut("Ctrl+Tab"); a != "Cmd+Shift+S" || b != "Ctrl+Tab" {
		t.Fatal(a, b)
	}
}

// Option with a letter types a character in a text, and opens a menu elsewhere
func TestMacOption(t *testing.T) {
	s, opened := "", false
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.MenuBar(func() { opened = u.Menu("&File", func() { u.MenuItem("Open", "") }) })
		u.TextBox("s", &s)
	})
	defer tt.Close()
	tt.Click("s")
	tt.Key(platform.KeyF, Mods{Alt: true})
	if opened {
		t.Fatal("a menu in place of a character")
	}
	tt.Ctx.ClearFocus()
	tt.Ctx.pass()
	tt.Key(platform.KeyF, Mods{Alt: true})
	if !opened {
		t.Fatal("no menu")
	}
}
