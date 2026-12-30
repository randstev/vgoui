// Package notes is a small notes keeper: a menu bar with shortcuts and
// disabled items, a context menu on the list, a question before deleting,
// an About box and a question when the window is closed.
//
//	go run . notes
package notes

import (
	"fmt"
	"time"

	"github.com/randstev/vgoui/ui"
)

type note struct {
	key         int
	title, body string
	created     time.Time
}

type app struct {
	notes   []note
	nextKey int
	sel     int
	frac    float64

	dark, applied bool
	started       bool // the first run was
	statusBar     bool

	about, confirmDelete, confirmQuit bool
	deleteAt                          int
}

// New returns the view of one window with its own notes
func New() func(u *ui.Ctx) {
	a := &app{sel: -1, frac: 0.38, statusBar: true}
	a.add("Shopping", "Bread, milk, tea")
	a.add("Ideas", "A library in pure Go")
	a.add("Call", "The plumber, before Friday")
	a.sel = 0
	return a.view
}

func (a *app) add(title, body string) {
	a.notes = append(a.notes, note{key: a.nextKey, title: title, body: body, created: time.Now()})
	a.nextKey++
	a.sel = len(a.notes) - 1
}

func (a *app) has() bool { return a.sel >= 0 && a.sel < len(a.notes) }

func (a *app) askDelete(i int) {
	a.deleteAt = i
	a.confirmDelete = true
}

func (a *app) duplicate(i int) {
	n := a.notes[i]
	a.add(n.title+" (copy)", n.body)
}

func (a *app) view(u *ui.Ctx) {
	if !a.started { // as the desktop, at first
		a.started, a.dark = true, ui.SystemDark()
	}
	if a.dark != a.applied {
		a.applied = a.dark
		if a.dark {
			u.SetTheme(ui.DarkTheme())
		} else {
			u.SetTheme(ui.LightTheme())
		}
	}

	u.MenuBar(func() {
		u.Menu("&File", func() {
			if u.MenuItem("&New note", "Ctrl+N") {
				a.add("New note", "")
			}
			if u.Enabled(a.has()).MenuItem("D&uplicate", "Ctrl+D") {
				a.duplicate(a.sel)
			}
			if u.Enabled(a.has()).MenuItem("&Delete…", "") {
				a.askDelete(a.sel)
			}
			u.MenuSeparator()
			if u.MenuItem("E&xit", "Alt+F4") {
				a.confirmQuit = true
			}
		})
		u.Menu("&View", func() {
			u.MenuCheck("&Dark theme", "", &a.dark)
			u.MenuCheck("&Status bar", "", &a.statusBar)
			u.Menu("S&ort", func() {
				if u.MenuItem("By &title", "") {
					a.sortBy(func(x, y note) bool { return x.title < y.title })
				}
				if u.MenuItem("By &date", "") {
					a.sortBy(func(x, y note) bool { return x.created.Before(y.created) })
				}
			})
		})
		u.Menu("&Help", func() {
			if u.MenuItem("&About", "F1") {
				a.about = true
			}
		})
	})
	if u.Shortcut(ui.KeyN, ui.Mods{Ctrl: true}) {
		a.add("New note", "")
	}
	if u.Shortcut(ui.KeyD, ui.Mods{Ctrl: true}) && a.has() {
		a.duplicate(a.sel)
	}
	if u.Shortcut(ui.KeyF1, ui.Mods{}) {
		a.about = true
	}
	if u.CloseRequested() {
		a.confirmQuit = true
	}

	u.SplitH("split", &a.frac, func() {
		u.List("notes", len(a.notes), &a.sel, func(i int) {
			u.Label(a.notes[i].title)
		})
		u.ContextMenu("notes", func() {
			if u.Enabled(a.has()).MenuItem("&Duplicate", "Ctrl+D") {
				a.duplicate(a.sel)
			}
			if u.Enabled(a.has()).MenuItem("&Delete…", "") {
				a.askDelete(a.sel)
			}
			u.MenuSeparator()
			if u.MenuItem("&New note", "Ctrl+N") {
				a.add("New note", "")
			}
		})
		if u.Button("New note") {
			a.add("New note", "")
		}
	}, func() {
		if !a.has() {
			u.Label("No note selected.")
			return
		}
		n := &a.notes[a.sel]
		u.PushID(n.key) // the boxes follow the note, not the row
		u.Grid(2, []float64{0, 1}, func() {
			u.Label("Title:")
			u.TextBox("title", &n.title)
			u.Label("Text:")
			u.TextBox("body", &n.body)
			u.Label("Created:")
			u.Label(n.created.Format("2006-01-02 15:04:05"))
		})
		u.PopID()
		u.Spacer()
		u.Row(func() {
			u.Spacer()
			if u.Button("Delete…") {
				a.askDelete(a.sel)
			}
		})
	})
	if a.statusBar {
		u.Separator()
		u.Labelf("%d notes", len(a.notes))
	}

	// The dialogs: recorded last, drawn over everything
	u.Message("about", "About Notes", "Notes: an example of menus and dialogs.\nImmediate-mode UI in pure Go.", &a.about)
	if a.deleteAt >= 0 && a.deleteAt < len(a.notes) {
		text := fmt.Sprintf("Delete the note \"%s\"?", a.notes[a.deleteAt].title)
		if u.Confirm("delete", "Delete", text, "Delete", "Cancel", &a.confirmDelete) == ui.DialogAccept {
			a.notes = append(a.notes[:a.deleteAt], a.notes[a.deleteAt+1:]...)
			a.sel = min(a.sel, len(a.notes)-1)
		}
	}
	if u.Confirm("quit", "Quit", "Close the window?", "Close", "Cancel", &a.confirmQuit) == ui.DialogAccept {
		u.Close()
	}
}

func (a *app) sortBy(less func(x, y note) bool) {
	var cur int
	if a.has() {
		cur = a.notes[a.sel].key
	}
	for i := 1; i < len(a.notes); i++ {
		for j := i; j > 0 && less(a.notes[j], a.notes[j-1]); j-- {
			a.notes[j], a.notes[j-1] = a.notes[j-1], a.notes[j]
		}
	}
	for i, n := range a.notes {
		if n.key == cur {
			a.sel = i
		}
	}
}
