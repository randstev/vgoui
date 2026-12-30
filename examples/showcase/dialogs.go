package showcase

import (
	"fmt"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

// dialogs is the data of the page Dialogs
type dialogs struct {
	message, confirm, prompt bool
	result                   string // what the last one answered

	nick, typed string // the prompt edits typed: Cancel leaves nick

	form  bool
	edit  order // what the form edits: Cancel leaves saved
	saved order
	lose  bool // the question over the form

	working bool

	inside  bool // no windows of their own
	started time.Time
}

type order struct {
	name, mail string
	size       int
	day        time.Time
	gift       bool
}

var sizes = []string{"Small", "Medium", "Large"}

const workTime = 4 * time.Second

func newDialogs() dialogs {
	return dialogs{nick: "Ann", result: "Nothing is open yet.",
		saved: order{name: "Ann", mail: "ann@example.com", size: 1, day: time.Date(2026, 1, 15, 0, 0, 0, 0, time.Local)}}
}

// wrong is what to correct in the order, "" if nothing
func (o *order) wrong() string {
	switch {
	case strings.TrimSpace(o.name) == "":
		return "The name is needed."
	case !strings.Contains(o.mail, "@"):
		return "The e-mail has no @."
	}
	return ""
}

func (a *app) dialogPage(u *ui.Ctx) {
	d := &a.dlg
	u.Text("While a modal dialog is open the rest gets neither the pointer nor the keys. " +
		"Enter accepts it, Escape closes it, Tab goes round inside.")
	u.Group("Ready-made", func() {
		u.Wrap(func() {
			if u.Button("Message…") {
				d.message = true
			}
			if u.Button("Question…") {
				d.confirm = true
			}
			if u.Button("Line of text…") {
				d.prompt, d.typed = true, d.nick
			}
		})
	})
	u.Group("Of one's own", func() {
		u.Wrap(func() {
			if u.Button("Form…") {
				d.form, d.edit = true, d.saved
			}
			if u.Button("Work…") {
				d.working, d.started = true, time.Now()
			}
		})
	})
	u.Group("The system's", func() {
		u.Wrap(func() {
			filters := []ui.FileFilter{{Name: "Text", Patterns: []string{"*.txt", "*.md"}}, {Name: "All files", Patterns: []string{"*"}}}
			picked := func(path string, err error) {
				switch {
				case err != nil:
					d.result = "Error: " + err.Error()
				case path == "":
					d.result = "No file was picked."
				default:
					d.result = "Picked: " + path
				}
				u.Wake()
			}
			if u.Button("Open a file…") {
				u.OpenFile(ui.FileDialog{Title: "Open", Filters: filters, Multiple: true}, func(paths []string, err error) {
					picked(strings.Join(paths, ", "), err)
				})
			}
			if u.Button("Save a file…") { // only asks for the name
				u.SaveFile(ui.FileDialog{Title: "Save as", Name: "notes.txt", Filters: filters}, picked)
			}
			if u.Button("Choose a folder…") {
				u.SelectFolder(ui.FileDialog{Title: "Folder"}, picked)
			}
		})
	})
	u.Text(d.result)
	u.Spacer()

	if u.Checkbox("Dialogs inside the window", &d.inside) {
		if d.inside {
			u.SetDialogs(ui.DialogsInside)
		} else {
			u.SetDialogs(ui.DialogsAuto)
		}
	}

	// the dialogs: called in every run, shown while open
	if u.Message("message", "Message", "The work is done.\nThere is nothing to choose here.", &d.message) {
		d.result = "The message was read."
	}
	switch u.Confirm("confirm", "Question", "Delete the file “report.txt”? It cannot be brought back.", "Delete", "Cancel", &d.confirm) {
	case ui.DialogAccept:
		d.result = "Delete (nothing was deleted, it is an example)."
	case ui.DialogCancel:
		d.result = "Cancelled."
	}
	switch u.Prompt("prompt", "Line of text", "What is your name?", &d.typed, &d.prompt) {
	case ui.DialogAccept:
		d.nick = d.typed
		d.result = "Hello, " + d.nick + "!"
	case ui.DialogCancel:
		d.result = "Cancelled: the name is still " + d.nick + "."
	}
	d.formDialog(u)
	d.workDialog(u)
}

// formDialog edits a copy of the order; it is kept when Save is pressed
func (d *dialogs) formDialog(u *ui.Ctx) {
	o := &d.edit
	wrong := o.wrong()
	save, cancel := false, false
	res := u.Dialog("form", "Order", &d.form, func() {
		u.Grid(2, []float64{0, 1}, func() {
			u.Label("Name:")
			u.Size(260, 0).TextBox("name", &o.name)
			u.Label("E-mail:")
			u.TextBox("mail", &o.mail)
			u.Label("Size:")
			u.Segments("size", &o.size, sizes)
			u.Label("Day:")
			u.DateButton("day", &o.day)
		})
		u.Checkbox("It is a gift", &o.gift)
		u.Color(u.Theme().DimText).Label(wrong)
		u.Row(func() {
			u.Spacer()
			save = u.Enabled(wrong == "").Primary().Button("Save")
			cancel = u.Button("Cancel")
		})
		// a dialog over the dialog
		if u.Confirm("lose", "Unsaved changes", "Lose what was changed?", "Lose", "Stay", &d.lose) == ui.DialogAccept {
			d.form = false
			d.result = "The order was not changed."
		}
	})
	switch {
	case (save || res == ui.DialogAccept) && wrong == "":
		d.form, d.saved = false, *o
		d.result = fmt.Sprintf("Order: %s, %s, %s, %s.", o.name, o.mail, sizes[o.size], o.day.Format("2006-01-02"))
	case cancel || res == ui.DialogCancel:
		if *o != d.saved {
			d.lose = true
		} else {
			d.form = false
			d.result = "The order was not changed."
		}
	}
}

// workDialog is open while something is done, and can stop it
func (d *dialogs) workDialog(u *ui.Ctx) {
	if !d.working {
		return
	}
	part := float64(time.Since(d.started)) / float64(workTime)
	if part >= 1 {
		d.working = false
		d.result = "The work is done."
		u.Wake() // the result is shown above already
		return
	}
	u.WakeIn(50 * time.Millisecond)
	stop := false
	res := u.Dialog("work", "Work", &d.working, func() {
		u.Labelf("Copying the files: %.0f%%", part*100)
		u.Size(300, 0).Progress(part)
		u.Row(func() {
			u.Spacer()
			stop = u.Button("Stop")
		})
	})
	if stop || res == ui.DialogCancel {
		d.working = false
		d.result = fmt.Sprintf("Stopped at %.0f%%.", part*100)
	}
}
