package ui

import "github.com/randstev/vgoui/internal/platform"

// The system's file dialogs. A system dialog runs a loop of its own until
// the user answers, so it is not shown inside a pass: the call asks for it,
// it opens after the pass, and done gets the answer on the UI thread
// (view runs again after it).

// FileFilter is a named group of patterns, e.g. {"Text files", "*.txt;*.md"}
type FileFilter struct {
	Name     string
	Patterns []string
}

// FileDialog sets up an open or save dialog
type FileDialog struct {
	Title    string
	Dir      string // the folder it starts in; "" for the system's choice
	Name     string // save: the proposed file name
	Filters  []FileFilter
	Multiple bool // open: more than one file
}

func filters(fs []FileFilter) []platform.FileDialogFilter {
	out := make([]platform.FileDialogFilter, len(fs))
	for i, f := range fs {
		out[i] = platform.FileDialogFilter{DisplayName: f.Name, Patterns: f.Patterns}
	}
	return out
}

// after runs f after the current pass, then runs view again
func (c *Ctx) after(f func()) {
	platform.Post(func() {
		if c.closed {
			return
		}
		f()
		c.pass()
	})
}

// OpenFile shows the system's dialog to open files; done gets the paths
// chosen, or none when the user cancelled
func (c *Ctx) OpenFile(d FileDialog, done func(paths []string, err error)) {
	c.after(func() {
		paths, err := platform.OpenFileDialog(rawWin(c.inputWin()), platform.OpenFileDialogOptions{
			Title: d.Title, DefaultDirectory: d.Dir, Filters: filters(d.Filters), AllowMultiple: d.Multiple,
		})
		done(paths, err)
	})
}

// SaveFile shows the system's dialog to save a file; done gets the path,
// "" when the user cancelled
func (c *Ctx) SaveFile(d FileDialog, done func(path string, err error)) {
	c.after(func() {
		path, err := platform.SaveFileDialog(rawWin(c.inputWin()), platform.SaveFileDialogOptions{
			Title: d.Title, DefaultDirectory: d.Dir, DefaultFileName: d.Name, Filters: filters(d.Filters),
		})
		done(path, err)
	})
}

// SelectFolder shows the system's dialog to choose a folder
func (c *Ctx) SelectFolder(d FileDialog, done func(path string, err error)) {
	c.after(func() {
		path, err := platform.SelectDirectoryDialog(rawWin(c.inputWin()), platform.SelectDirectoryDialogOptions{
			Title: d.Title, DefaultDirectory: d.Dir,
		})
		done(path, err)
	})
}

// Clipboard: text in and out, on any thread

// SetClipboard puts text on the clipboard
func SetClipboard(text string) error { return platform.ClipboardSetText(text) }

// Clipboard returns the text on the clipboard
func Clipboard() (string, error) { return platform.ClipboardGetText() }
