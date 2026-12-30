// Package editor is a small text editor: documents of any size in tabs,
// files opened and saved through the system's dialogs, find and replace, Go
// colouring, undo, and a question before the changes are lost.
//
//	go run . editor
package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/randstev/vgoui/ui"
)

// file is a document in a tab
type file struct {
	doc  *ui.TextDoc
	path string // "" for a new document
	id   int
}

type app struct {
	*file   // the one shown
	files   []*file
	tab     int
	ids     int
	opts    ui.EditorOptions
	colours bool

	gotoOpen bool
	gotoText string

	findOpen, replaceOpen  bool
	findText, replaceText  string
	matchCase, wholeWord   bool
	focusFind, focusEditor bool
	status                 string

	dark, applied bool
	started       bool // the first run was
	fontSize      float64

	confirmLose bool
	lose        string // the name of a changed document
	then        func() // what waits for the answer to confirmLose
	errOpen     bool
	errText     string
	about       bool
}

// New returns the view of one editor window with a sample text
func New() func(u *ui.Ctx) { return newApp().view }

func newApp() *app {
	a := &app{fontSize: 13}
	a.colours = true
	a.opts = ui.EditorOptions{LineNumbers: true, CurrentLine: true, Folding: true, AutoClose: true, MatchBrackets: true,
		Occurrences: true, Ligatures: true}
	a.add("", sample)
	return a
}

// add opens a document in a new tab
func (a *app) add(path, text string) {
	a.ids++
	f := &file{doc: ui.NewTextDoc(text), path: path, id: a.ids}
	f.doc.MarkSaved()
	a.files = append(a.files, f)
	a.show(len(a.files) - 1)
}

func (a *app) show(tab int) {
	a.tab, a.file = tab, a.files[tab]
	a.focusEditor = true
}

// closeTab closes a document; the last one leaves an empty one
func (a *app) closeTab(u *ui.Ctx, tab int) {
	f := a.files[tab]
	a.guard([]*file{f}, func() {
		k := slices.Index(a.files, f)
		if k < 0 {
			return
		}
		a.files = slices.Delete(a.files, k, k+1)
		if len(a.files) == 0 {
			a.add("", "")
			return
		}
		t := a.tab
		if t > k || t == len(a.files) {
			t--
		}
		a.show(t)
		u.Wake()
	})
}

func (f *file) name() string {
	if f.path == "" {
		return "untitled"
	}
	return filepath.Base(f.path)
}

// guard runs f now, or after the user agrees to lose the changes of the
// documents
func (a *app) guard(files []*file, f func()) {
	a.lose = ""
	for _, x := range files {
		if x.doc.Modified() {
			a.lose = x.name()
		}
	}
	if a.lose == "" {
		f()
		return
	}
	a.then, a.confirmLose = f, true
}

func (a *app) fail(err error) {
	a.errText, a.errOpen = err.Error(), true
}

func (a *app) open(u *ui.Ctx) {
	u.OpenFile(ui.FileDialog{Title: "Open", Multiple: true, Filters: fileFilters}, func(paths []string, err error) {
		if err != nil || len(paths) == 0 {
			return
		}
		for _, p := range paths {
			a.load(p)
		}
	})
}

func (a *app) load(path string) {
	for k, f := range a.files {
		if f.path == path {
			a.show(k)
			return
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		a.fail(err)
		return
	}
	if !utf8.Valid(b) {
		a.fail(fmt.Errorf("%s is not a UTF-8 text", filepath.Base(path)))
		return
	}
	if len(a.files) == 1 && a.path == "" && !a.doc.Modified() {
		a.files = a.files[:0] // the empty one it started with
	}
	a.add(path, string(b))
	a.status = fmt.Sprintf("Opened %s: %d lines", a.name(), a.doc.Lines())
}

func (a *app) save(u *ui.Ctx, as bool) {
	if a.path == "" || as {
		u.SaveFile(ui.FileDialog{Title: "Save as", Name: a.name() + ".txt", Filters: fileFilters}, func(path string, err error) {
			if err != nil || path == "" {
				return
			}
			a.path = path
			a.save(u, false)
		})
		return
	}
	if err := os.WriteFile(a.path, []byte(a.doc.Text()), 0o644); err != nil {
		a.fail(err)
		return
	}
	a.doc.MarkSaved()
	a.status = "Saved " + a.path
}

var fileFilters = []ui.FileFilter{
	{Name: "Text files", Patterns: []string{"*.txt", "*.md", "*.go", "*.json", "*.xml", "*.ini"}},
	{Name: "All files", Patterns: []string{"*"}},
}

func (a *app) flags(back bool) ui.FindFlags {
	var f ui.FindFlags
	if a.matchCase {
		f |= ui.FindCase
	}
	if a.wholeWord {
		f |= ui.FindWord
	}
	if back {
		f |= ui.FindBackwards
	}
	return f
}

func (a *app) findNext(back bool) {
	if a.findText == "" {
		return
	}
	s, c := a.doc.Selection()
	from := c
	if back && s.Less(c) {
		from = s
	} else if !back && c.Less(s) {
		from = s
	}
	if x, y, ok := a.doc.Find(a.findText, from, a.flags(back)); ok {
		a.doc.Select(x, y)
		a.status = fmt.Sprintf("Found at line %d", x.Line+1)
	} else {
		a.status = fmt.Sprintf("%q not found", a.findText)
	}
}

func (a *app) replaceOne() {
	if a.doc.SelectedText() != "" && strings.EqualFold(a.doc.SelectedText(), a.findText) {
		a.doc.ReplaceSelection(a.replaceText)
	}
	a.findNext(false)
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
	d := a.doc
	ctrl := ui.Mods{Ctrl: true}
	ctrlShift := ui.Mods{Ctrl: true, Shift: true}

	u.MenuBar(func() {
		u.Menu("&File", func() {
			if u.MenuItem("&New", "Ctrl+N") {
				a.newDoc()
			}
			if u.MenuItem("&Open…", "Ctrl+O") {
				a.open(u)
			}
			if u.MenuItem("&Save", "Ctrl+S") {
				a.save(u, false)
			}
			if u.MenuItem("Save &as…", "Ctrl+Shift+S") {
				a.save(u, true)
			}
			if u.MenuItem("&Close", "Ctrl+W") {
				a.closeTab(u, a.tab)
			}
			u.MenuSeparator()
			if u.MenuItem("E&xit", "Alt+F4") {
				a.guard(a.files, u.Close)
			}
		})
		u.Menu("&Edit", func() {
			if u.Enabled(d.CanUndo()).MenuItem("&Undo", "Ctrl+Z") {
				d.Undo()
			}
			if u.Enabled(d.CanRedo()).MenuItem("&Redo", "Ctrl+Y") {
				d.Redo()
			}
			u.MenuSeparator()
			sel := d.SelectedText() != ""
			if u.Enabled(sel).MenuItem("Cu&t", "Ctrl+X") {
				ui.SetClipboard(d.SelectedText())
				d.ReplaceSelection("")
			}
			if u.Enabled(sel).MenuItem("&Copy", "Ctrl+C") {
				ui.SetClipboard(d.SelectedText())
			}
			if u.MenuItem("&Paste", "Ctrl+V") {
				if s, err := ui.Clipboard(); err == nil {
					d.ReplaceSelection(s)
				}
			}
			if u.MenuItem("Select &all", "Ctrl+A") {
				d.Select(ui.Pos{}, d.End())
			}
			u.MenuSeparator()
			if u.MenuItem("&Find…", "Ctrl+F") {
				a.openFind(false)
			}
			if u.MenuItem("R&eplace…", "Ctrl+H") {
				a.openFind(true)
			}
			if u.Enabled(a.findText != "").MenuItem("Find &next", "F3") {
				a.findNext(false)
			}
			if u.MenuItem("&Go to line…", "Ctrl+G") {
				a.gotoOpen, a.gotoText = true, ""
			}
		})
		u.Menu("&View", func() {
			u.MenuCheck("&Line numbers", "", &a.opts.LineNumbers)
			u.MenuCheck("&Current line", "", &a.opts.CurrentLine)
			u.MenuCheck("&Word wrap", "Alt+Z", &a.opts.Wrap)
			u.MenuCheck("C&olours of code", "", &a.colours)
			u.MenuCheck("&Folding", "", &a.opts.Folding)
			u.MenuCheck("&Brackets in pairs", "", &a.opts.AutoClose)
			u.MenuCheck("L&igatures", "", &a.opts.Ligatures)
			u.MenuSeparator()
			if u.MenuItem("&Bigger text", "Ctrl+=") {
				a.fontSize = min(32, a.fontSize+1)
			}
			if u.MenuItem("&Smaller text", "Ctrl+-") {
				a.fontSize = max(8, a.fontSize-1)
			}
			u.MenuSeparator()
			u.MenuCheck("&Dark theme", "", &a.dark)
		})
		u.Menu("&Help", func() {
			if u.MenuItem("&About", "F1") {
				a.about = true
			}
		})
	})

	// the shortcuts the menus show
	switch {
	case u.Shortcut(ui.KeyN, ctrl):
		a.newDoc()
	case u.Shortcut(ui.KeyO, ctrl):
		a.open(u)
	case u.Shortcut(ui.KeyW, ctrl):
		a.closeTab(u, a.tab)
	case u.Shortcut(ui.KeyG, ctrl):
		a.gotoOpen, a.gotoText = true, ""
	case u.Shortcut(ui.KeyTab, ctrl):
		a.show((a.tab + 1) % len(a.files))
	case u.Shortcut(ui.KeyTab, ctrlShift):
		a.show((a.tab + len(a.files) - 1) % len(a.files))
	case u.Shortcut(ui.KeyS, ctrlShift):
		a.save(u, true)
	case u.Shortcut(ui.KeyS, ctrl):
		a.save(u, false)
	case u.Shortcut(ui.KeyF, ctrl):
		a.openFind(false)
	case u.Shortcut(ui.KeyH, ctrl):
		a.openFind(true)
	case u.Shortcut(ui.KeyF3, ui.Mods{}):
		a.findNext(false)
	case u.Shortcut(ui.KeyF3, ui.Mods{Shift: true}):
		a.findNext(true)
	case u.Shortcut(ui.KeyF1, ui.Mods{}):
		a.about = true
	case u.Shortcut(ui.KeyZ, ui.Mods{Alt: true}):
		a.opts.Wrap = !a.opts.Wrap
	case u.Shortcut(ui.KeyEqual, ctrl):
		a.fontSize = min(32, a.fontSize+1)
	case u.Shortcut(ui.KeyMinus, ctrl):
		a.fontSize = max(8, a.fontSize-1)
	}
	if slices.ContainsFunc(a.files, func(f *file) bool { return f.doc.Modified() }) {
		u.HoldShutdown("There are unsaved files")
	}
	if u.CloseRequested() {
		a.guard(a.files, u.Close)
	}
	if files, ok := u.Dropped(); ok { // files dropped from the file manager
		for _, f := range files {
			a.load(f)
		}
	}
	d = a.doc // the keys may have shown another

	// the tool bar
	u.Spacing(2).Row(func() {
		if u.IconButton(ui.IconFile, "New (Ctrl+N)") {
			a.newDoc()
		}
		if u.IconButton(ui.IconFolder, "Open (Ctrl+O)") {
			a.open(u)
		}
		if u.IconButton(ui.IconSave, "Save (Ctrl+S)") {
			a.save(u, false)
		}
		u.Weight(0).Size(8, 0).Spacer()
		if u.Enabled(d.CanUndo()).IconButton(ui.IconUndo, "Undo (Ctrl+Z)") {
			d.Undo()
		}
		if u.Enabled(d.CanRedo()).IconButton(ui.IconRedo, "Redo (Ctrl+Y)") {
			d.Redo()
		}
		u.Weight(0).Size(8, 0).Spacer()
		if u.IconButton(ui.IconSearch, "Find (Ctrl+F)") {
			a.openFind(false)
		}
	})
	if a.findOpen {
		a.findBar(u)
	}
	names := make([]string, len(a.files))
	for k, f := range a.files {
		names[k] = f.name()
		if f.doc.Modified() {
			names[k] = "• " + names[k]
		}
	}
	tab := a.tab
	if changed, closed := u.TabBar("tabs", &tab, names); closed >= 0 {
		a.closeTab(u, closed)
	} else if changed {
		a.show(tab)
	}
	d = a.doc
	if d.Modified() || a.path != "" {
		u.SetTitle(fmt.Sprintf("%s%s — Editor", map[bool]string{true: "• "}[d.Modified()], a.name()))
	}
	opts := a.opts
	opts.MatchBrackets = opts.AutoClose
	if a.colours { // by the file's name; a new one is Go
		opts.Language = ui.LanguageNamed("Go")
		if a.path != "" {
			opts.Language = ui.LanguageFor(a.path)
		}
	}
	u.PushID(a.id) // each document has its own place and selection
	if u.Weight(1).FontSize(a.fontSize).Editor("text", d, &opts) {
		a.status = ""
	}
	if a.focusEditor {
		u.Focus()
		a.focusEditor = false
	}
	u.PopID()

	// the status bar
	_, car := d.Selection()
	u.Row(func() {
		u.Weight(1).Label(a.status)
		if n := len(d.SelectedText()); n > 0 {
			u.Labelf("%d selected", utf8.RuneCountInString(d.SelectedText()))
		}
		u.Labelf("Ln %d, Col %d", car.Line+1, utf8.RuneCountInString(d.Line(car.Line)[:car.Col])+1)
		u.Labelf("%d lines", d.Lines())
	})

	u.Message("about", "About", "A text editor made with the ui package.\n"+
		"Ctrl+F finds, Ctrl+H replaces, F3 finds the next one.", &a.about)
	if u.Prompt("goto", "Go to line", fmt.Sprintf("The line, 1 to %d:", d.Lines()), &a.gotoText, &a.gotoOpen) == ui.DialogAccept {
		if n, err := strconv.Atoi(strings.TrimSpace(a.gotoText)); err == nil {
			p := ui.Pos{Line: max(0, min(n, d.Lines())-1)}
			d.Select(p, p)
			a.focusEditor = true
		}
	}
	u.Message("error", "Error", a.errText, &a.errOpen)
	switch u.Confirm("lose", "Unsaved changes", a.lose+" has changes that are not saved.\nLose them?", "Lose changes", "Cancel", &a.confirmLose) {
	case ui.DialogAccept:
		if f := a.then; f != nil {
			a.then = nil
			ui.Post(f)
		}
	case ui.DialogCancel:
		a.then = nil
	}
}

func (a *app) newDoc() { a.add("", "") }

func (a *app) openFind(replace bool) {
	a.findOpen, a.replaceOpen, a.focusFind = true, replace, true
	if s := a.doc.SelectedText(); s != "" && !strings.Contains(s, "\n") {
		a.findText = s
	}
}

func (a *app) findBar(u *ui.Ctx) {
	u.Grid(2, []float64{0, 1}, func() {
		u.Label("Find:")
		u.Row(func() {
			if u.Weight(1).TextBox("find", &a.findText) {
				a.status = ""
			}
			inFind := u.Focused()
			if a.focusFind {
				u.Focus()
				a.focusFind = false
			}
			if inFind && u.Shortcut(ui.KeyEnter, ui.Mods{}) {
				a.findNext(false)
			}
			if u.Button("Next") {
				a.findNext(false)
			}
			if u.Button("Previous") {
				a.findNext(true)
			}
			u.Checkbox("Match case", &a.matchCase)
			u.Checkbox("Whole word", &a.wholeWord)
			if u.IconButton(ui.IconClose, "Close (Esc)") {
				a.findOpen, a.focusEditor = false, true
			}
		})
		if a.replaceOpen {
			u.Label("Replace:")
			u.Row(func() {
				u.Weight(1).TextBox("replace", &a.replaceText)
				if u.Button("Replace") {
					a.replaceOne()
				}
				if u.Button("Replace all") {
					n := a.doc.ReplaceAll(a.findText, a.replaceText, a.flags(false))
					a.status = fmt.Sprintf("%d replaced", n)
				}
			})
		}
	})
	if u.Shortcut(ui.KeyEsc, ui.Mods{}) {
		a.findOpen, a.focusEditor = false, true
	}
}

// --- Go colouring, a line at a time -----------------------------------------

const sample = `// A sample to edit. Open a file with Ctrl+O, find with Ctrl+F.
package main

import (
	"fmt"
	"strings"
)

// greet says hello to each name
func greet(names []string) string {
	var b strings.Builder
	for i, n := range names {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "hello, %s", n)
	}
	return b.String()
}

func main() {
	fmt.Println(greet([]string{"world", "мир", "κόσμος", "世界"}))
	const answer = 42
	fmt.Println(answer * 2.5)
}
`
