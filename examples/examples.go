// Package examples is a set of small applications built with the ui
// package. Run them all from the launcher (go run .) or one by name
// (go run . showcase).
package examples

import (
	"github.com/randstev/vgoui/examples/cad"
	"github.com/randstev/vgoui/examples/charts"
	"github.com/randstev/vgoui/examples/chat"
	"github.com/randstev/vgoui/examples/data"
	"github.com/randstev/vgoui/examples/desktop"
	"github.com/randstev/vgoui/examples/editor"
	"github.com/randstev/vgoui/examples/files"
	"github.com/randstev/vgoui/examples/hello"
	"github.com/randstev/vgoui/examples/ide"
	"github.com/randstev/vgoui/examples/kanban"
	"github.com/randstev/vgoui/examples/logs"
	"github.com/randstev/vgoui/examples/mail"
	"github.com/randstev/vgoui/examples/notes"
	"github.com/randstev/vgoui/examples/paint"
	"github.com/randstev/vgoui/examples/photos"
	"github.com/randstev/vgoui/examples/scene"
	"github.com/randstev/vgoui/examples/showcase"
	"github.com/randstev/vgoui/examples/tasks"
	"github.com/randstev/vgoui/examples/widgets"
	"github.com/randstev/vgoui/examples/wizard"
	"github.com/randstev/vgoui/ui"
)

// App is one example application
type App struct {
	Name        string // on the command line: go run . <name>
	Title       string
	Description string
	Options     ui.Options
	// New makes the data of one window and returns its view
	New func() func(u *ui.Ctx)
}

// Apps are the examples, in the launcher's order
var Apps = []App{
	{"hello", "Hello", "The smallest program: a text box, a button, a label",
		ui.Options{Title: "Hello", Width: 320, Height: 160, SystemTheme: true}, hello.New},
	{"showcase", "Showcase", "Every widget: tabs, forms, a list of 100 000 rows, splits, themes",
		ui.Options{Title: "Showcase", Width: 720, Height: 520, MinWidth: 420, MinHeight: 320}, showcase.New},
	{"tasks", "Tasks", "A to-do list: rows added, moved and removed, ids by stable keys",
		ui.Options{Title: "Tasks", Width: 480, Height: 420, MinWidth: 320, MinHeight: 240, SystemTheme: true}, tasks.New},
	{"notes", "Notes", "Menus with shortcuts and submenus, a context menu, modal dialogs",
		ui.Options{Title: "Notes", Width: 640, Height: 420, MinWidth: 400, MinHeight: 260}, notes.New},
	{"editor", "Editor", "A text editor: files, find and replace, undo, Go colouring",
		ui.Options{Title: "Editor", Width: 760, Height: 560, MinWidth: 420, MinHeight: 260}, editor.New},
	{"paint", "Paint", "A graphics editor: brushes, shapes, selection, undo, zoom, effects",
		ui.Options{Title: "Paint", Width: 1100, Height: 760, MinWidth: 700, MinHeight: 480}, paint.New},
	{"cad", "CAD", "Technical drawings: layers, snapping, dimensions, a command line, DXF, printing",
		ui.Options{Title: "CAD", Width: 1200, Height: 800, MinWidth: 760, MinHeight: 500}, cad.New},
	{"desktop", "Desktop", "The system: the tray, notifications, hotkeys, autostart, the clipboard",
		ui.Options{Title: "Desktop", Width: 860, Height: 660, MinWidth: 600, MinHeight: 400}, desktop.New},
	{"data", "Data", "Charts, a table that sorts, filters, groups, sums and edits, a tree in columns, themes",
		ui.Options{Title: "Data", Width: 1100, Height: 720, MinWidth: 640, MinHeight: 420}, data.New},
	{"charts", "Charts", "A gallery of charts: lines, bars, markets, statistics, flows, polar, hierarchies",
		ui.Options{Title: "Charts", Width: 1200, Height: 800, MinWidth: 640, MinHeight: 420}, charts.New},
	{"chat", "Messenger", "A messenger: chats with avatars and unread counts, bubbles, replies, reactions, a feed that keeps its place",
		ui.Options{Title: "Messenger", Width: 1100, Height: 760, MinWidth: 560, MinHeight: 400}, chat.New},
	{"logs", "Logs", "A log viewer: a million lines streaming, follow, ANSI colours, filters, search, stack traces that fold, a timeline",
		ui.Options{Title: "Logs", Width: 1200, Height: 760, MinWidth: 560, MinHeight: 360}, logs.New},
	{"kanban", "Board", "A project board: cards dragged between columns, swimlanes, filters, the keyboard, undo",
		ui.Options{Title: "Board", Width: 1200, Height: 780, MinWidth: 480, MinHeight: 360}, kanban.New},
	{"ide", "IDE", "A developer's tool: panels docked by dragging their tabs, many editors, a command palette, shortcuts, REST and SQL",
		ui.Options{Title: "Shop — IDE", Width: 1280, Height: 800, MinWidth: 640, MinHeight: 400}, ide.New},
	{"photos", "Photos", "A photo library: 10 000 photos in a grid by day, a viewer that zooms, an editor, an export",
		ui.Options{Title: "Photos", Width: 1200, Height: 800, MinWidth: 520, MinHeight: 400}, photos.New},
	{"mail", "Mail", "A mail client: folders, 20 000 mails in conversations, search, drag to folders, formatted mails, chips of addresses",
		ui.Options{Title: "Mail", Width: 1280, Height: 800, MinWidth: 420, MinHeight: 400}, mail.New},
	{"files", "Files", "A file browser: a tree read as it opens, a sortable table, multiple selection",
		ui.Options{Title: "Files", Width: 900, Height: 560, MinWidth: 500, MinHeight: 300, SystemTheme: true}, files.New},
	{"wizard", "Setup", "A wizard and settings: fields checked as typed, steps, a tree of checkboxes; English, Russian, Hebrew mirrored",
		ui.Options{Title: "Setup", Width: 860, Height: 640, MinWidth: 560, MinHeight: 420}, wizard.New},
	{"widgets", "Widgets", "Widgets of one's own, made outside the library: a knob, chips, swatches, a range, a stepper, a sparkline, a ring, a search field",
		ui.Options{Title: "Widgets", Width: 720, Height: 640, MinWidth: 360, MinHeight: 320}, widgets.New},
	{"scene", "Scene", "Three dimensions by OpenGL (a trial)",
		ui.Options{Title: "Scene", Width: 900, Height: 640, MinWidth: 480, MinHeight: 320, SystemTheme: true}, scene.New},
}

// Find returns the example of the name, or nil
func Find(name string) *App {
	for i := range Apps {
		if Apps[i].Name == name {
			return &Apps[i]
		}
	}
	return nil
}

// RunApp runs one example until its window closes
func RunApp(a *App) { ui.Run(a.Options, a.New()) }

// Shot saves a picture of the example to a PNG file, without a window: for
// documents, and to look at a change where there is no screen
func Shot(a *App, file string) error {
	tt := ui.NewTester(a.Options, a.New())
	defer tt.Close()
	return tt.SavePNG(file)
}
