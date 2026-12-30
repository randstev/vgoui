// Package ide is the shell of a developer's tool: an editor of code, a
// client of REST and SQL, panels that the user docks where he likes (by
// dragging their tabs), many editors in tabs, a command palette, a quick
// open of files, keyboard shortcuts the user records, settings in JSON, a
// second window over the same data.
//
//	go run . ide
package ide

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

// Names of the panels; an editor is "file:" and its path
const (
	pExplorer = "explorer"
	pOutline  = "outline"
	pSearch   = "search"
	pProblems = "problems"
	pOutput   = "output"
	pTerminal = "terminal"
	pRequest  = "request"
	pKeys     = "keys" // the shortcuts: an editor's tab
	editors   = "editors"
	filePfx   = "file:"
	settingsP = "settings.json"
)

var panelInfo = map[string]struct {
	title string
	icon  ui.Icon
}{
	pExplorer: {"Explorer", ui.IconFolder},
	pOutline:  {"Outline", ui.IconList},
	pSearch:   {"Search", ui.IconSearch},
	pProblems: {"Problems", ui.IconWarning},
	pOutput:   {"Output", ui.IconText},
	pTerminal: {"Terminal", ui.IconEdit},
	pRequest:  {"Request", ui.IconSend},
	pKeys:     {"Keyboard Shortcuts", ui.IconSettings},
}

// note is a notification with actions, in the corner
type note struct {
	id      int
	text    string
	actions []string
	do      func(action string)
}

type app struct {
	files  map[string]string // the project: path, text on disk
	paths  []string
	root   *folder
	docs   map[string]*ui.TextDoc // the files open
	pinned map[string]bool

	dock     ui.Dock
	store    string // the folder of the layout and the shortcuts, "" none
	palette  ui.QuickPick
	quick    ui.QuickPick
	quickFor []string // the paths quick open shows
	cmds     []command
	keys     map[string]ui.Chord // the shortcuts the user set, by command
	keyQuery string

	settings     settings
	settingsErr  string
	settingsLine int
	settingsVer  int

	explorerSel string
	search      string
	found       []hit
	foundFor    string
	output      []string
	outFeed     ui.Scroller
	term        []string
	termFeed    ui.Scroller
	termLine    string
	problems    []problem
	probVer     int

	req request

	scrollTo  map[string]int // an editor to scroll to a line at the next run
	crumbOpen bool

	notes    []note
	noteID   int
	gotoOpen bool
	gotoText string
	dirty    bool // the layout changed: saved after the run

	// the second window, over the same data
	win2       *ui.Ctx
	dock2      ui.Dock
	main       *ui.Ctx
	openWin    func(opts ui.Options, view func(u *ui.Ctx)) // ui.Open after the run; tests take it
	stamp      [2]int                                      // what each window saw: when it changes the other is woken
	themeSeen  string
	theme2Seen string
}

// settings are what settings.json sets
type settings struct {
	Theme    string  `json:"theme"`    // system, light, dark or a name of ui.Themes
	FontSize float64 `json:"fontSize"` // of the editors
	Minimap  bool    `json:"minimap"`
	WordWrap bool    `json:"wordWrap"`
	TabSize  int     `json:"tabSize"`
}

const defaultSettings = `{
  "theme": "system",
  "fontSize": 13,
  "minimap": true,
  "wordWrap": false,
  "tabSize": 4
}
`

// New returns the view of an IDE window
func New() func(u *ui.Ctx) { return newApp("").view }

// newApp makes the app; store is the folder of its layout ("": none kept)
func newApp(store string) *app {
	a := &app{files: projectFiles(), docs: map[string]*ui.TextDoc{}, pinned: map[string]bool{},
		keys: map[string]ui.Chord{}, scrollTo: map[string]int{}, store: store}
	a.files[settingsP] = defaultSettings
	a.paths = sortedPaths(a.files)
	a.root = tree(a.paths)
	a.cmds = commands()
	a.outFeed = ui.Scroller{End: true}
	a.termFeed = ui.Scroller{End: true}
	a.term = []string{"Type help for the commands."}
	a.palette.Placeholder = "Type the name of a command"
	a.quick.Placeholder = "Search files by name"
	a.req = newRequest()
	a.openWin = func(opts ui.Options, view func(u *ui.Ctx)) { ui.Post(func() { ui.Open(opts, view) }) }
	a.applySettings()
	a.resetLayout()
	a.load()
	a.setupDock(&a.dock)
	a.log("Started")
	return a
}

// resetLayout is the layout of the first start
func (a *app) resetLayout() {
	a.dock = ui.Dock{Root: &ui.DockNode{Frac: 0.22,
		A: &ui.DockNode{Vertical: true, Frac: 0.62,
			A: &ui.DockNode{Tabs: []string{pExplorer, pSearch}},
			B: &ui.DockNode{Tabs: []string{pOutline}}},
		B: &ui.DockNode{Vertical: true, Frac: 0.68,
			A: &ui.DockNode{Area: editors},
			B: &ui.DockNode{Tabs: []string{pProblems, pOutput, pTerminal, pRequest}}}}}
	a.setupDock(&a.dock)
	for _, p := range []string{"cmd/server/main.go", "api/routes.go", "store/store.go", "README.md"} {
		a.openFile(p)
	}
	a.dock.Show(filePfx + "cmd/server/main.go")
}

// setupDock gives a dock what it asks of the program
func (a *app) setupDock(d *ui.Dock) {
	d.Tab = a.tabOf
	d.Accept = func(name, area string) bool {
		return (area == editors) == (strings.HasPrefix(name, filePfx) || name == pKeys)
	}
	d.Menu = func(u *ui.Ctx, name string) { a.tabMenu(u, d, name) }
}

func (a *app) tabOf(name string) ui.Tab {
	if p, ok := strings.CutPrefix(name, filePfx); ok {
		t := ui.Tab{Title: path.Base(p), Tip: p, Icon: ui.IconFile, Pinned: a.pinned[p]}
		if d := a.docs[p]; d != nil {
			t.Dirty = d.Modified()
		}
		return t
	}
	if info, ok := panelInfo[name]; ok {
		return ui.Tab{Title: info.title, Icon: info.icon}
	}
	return ui.Tab{Title: name}
}

// openFile opens the file in the editors (or shows it)
func (a *app) openFile(p string) {
	if _, ok := a.files[p]; !ok {
		return
	}
	if a.docs[p] == nil {
		d := ui.NewTextDoc(a.files[p])
		d.MarkSaved()
		a.docs[p] = d
	}
	d := &a.dock
	if a.win2 != nil && a.dock2.Has(filePfx+p) {
		d = &a.dock2
	}
	near := d.Current(editors)
	if near == "" {
		near = editors // the area: its group left empty
	}
	d.Add(filePfx+p, near)
	a.dirty = true
}

// openAt opens the file with the caret at the line
func (a *app) openAt(p string, line int) {
	a.openFile(p)
	if d := a.docs[p]; d != nil {
		at := ui.Pos{Line: line}
		d.Select(at, at)
		a.scrollTo[p] = max(0, line-5)
	}
}

// current is the path of the editor worked in, "" if none
func (a *app) current() string {
	p, _ := strings.CutPrefix(a.dock.Current(editors), filePfx)
	if a.docs[p] != nil {
		return p
	}
	for _, n := range a.dock.Recent { // the keys or the welcome are in front: the file before
		if p, ok := strings.CutPrefix(n, filePfx); ok && a.docs[p] != nil && a.dock.Has(n) {
			return p
		}
	}
	return ""
}

// closeEditor closes a tab of the editors; a changed file is saved first
// after a question
func (a *app) closeTab(d *ui.Dock, name string) {
	if p, ok := strings.CutPrefix(name, filePfx); ok {
		if doc := a.docs[p]; doc != nil && doc.Modified() {
			a.notify(fmt.Sprintf("Save the changes of %s?", path.Base(p)), []string{"Save", "Discard"}, func(act string) {
				if act == "Save" {
					a.save(p)
				} else {
					doc.SetText(a.files[p])
					doc.MarkSaved()
				}
				d.Remove(name)
				delete(a.docs, p)
			})
			return
		}
		delete(a.docs, p)
	}
	d.Remove(name)
	a.dirty = true
}

func (a *app) save(p string) {
	if d := a.docs[p]; d != nil {
		a.files[p] = d.Text()
		d.MarkSaved()
		a.log("Saved " + p)
		if p == settingsP {
			a.applySettings()
		}
	}
}

// togglePanel shows the panel, or closes it when it is shown and active
func (a *app) togglePanel(name string) {
	if g := a.dock.Group(name); g != nil && g.Sel == name && a.dock.Active == name {
		a.dock.Remove(name)
	} else {
		if a.dock2.Has(name) {
			a.dock2.Show(name)
			return
		}
		a.dock.Show(name)
	}
	a.dirty = true
}

func (a *app) log(s string) {
	a.output = append(a.output, time.Now().Format("15:04:05")+"  "+s)
}

// notify shows a notification with buttons in the corner until one is
// clicked or it is closed
func (a *app) notify(text string, actions []string, do func(action string)) {
	a.noteID++
	a.notes = append(a.notes, note{id: a.noteID, text: text, actions: actions, do: do})
}

// --- The window ------------------------------------------------------------------

func (a *app) view(u *ui.Ctx) {
	a.main = u
	a.theme(u)
	a.checkSettings()
	a.findProblems()
	a.keysOf(u, &a.dock)
	u.WindowPadding(0)
	a.menus(u)
	u.Weight(1).Stack(func() {
		u.Spacing(0).Row(func() {
			a.activityBar(u)
			res := u.Dock("dock", &a.dock, func(name string) { a.panel(u, &a.dock, name) })
			if res.Closed != "" {
				a.closeTab(&a.dock, res.Closed)
			}
			a.dirty = a.dirty || res.Changed
		})
		a.notifications(u)
	})
	a.statusBar(u)
	a.overlays(u)
	if a.dirty {
		a.dirty = false
		a.saveLayout()
	}
	a.wakeOther(u, 0)
}

// theme follows the settings
func (a *app) theme(u *ui.Ctx) {
	if a.settings.Theme == a.themeSeen {
		return
	}
	a.themeSeen = a.settings.Theme
	t := ui.LightTheme()
	switch a.settings.Theme {
	case "dark":
		t = ui.DarkTheme()
	case "system", "":
		if ui.SystemDark() {
			t = ui.DarkTheme()
		}
	case "light":
	default:
		for _, n := range ui.Themes() {
			if strings.EqualFold(n.Name, a.settings.Theme) {
				t = n.Theme
			}
		}
	}
	u.SetTheme(t.WithDensity(ui.DensityCompact))
}

// wakeOther runs the other window again when this one changed what it shows
func (a *app) wakeOther(u *ui.Ctx, me int) {
	s := len(a.output) + len(a.term) + len(a.notes) + len(a.dock.Names()) + len(a.dock2.Names())
	for _, d := range a.docs {
		s += d.Version()
	}
	if s == a.stamp[me] {
		return
	}
	a.stamp[me] = s
	other := a.win2
	if me == 1 {
		other = a.main
	}
	if other != nil && other != u {
		other.Wake()
	}
}

func (a *app) menus(u *ui.Ctx) {
	u.MenuBar(func() {
		u.Menu("&File", func() {
			a.menuCmd(u, "&New File", "newfile")
			a.menuCmd(u, "Go to &File…", "quickopen")
			u.MenuSeparator()
			a.menuCmd(u, "&Save", "save")
			a.menuCmd(u, "Save A&ll", "saveall")
			u.MenuSeparator()
			a.menuCmd(u, "&Close Editor", "close")
			a.menuCmd(u, "Close &All Editors", "closeall")
			a.menuCmd(u, "Open All F&iles", "openall")
		})
		u.Menu("&View", func() {
			a.menuCmd(u, "&Command Palette…", "palette")
			u.MenuSeparator()
			for _, id := range []string{"explorer", "search", "outline", "problems", "output", "terminal", "request"} {
				a.menuCmd(u, "&"+panelInfo[id].title, id)
			}
			u.MenuSeparator()
			a.menuCmd(u, "Split Editor &Right", "split")
			a.menuCmd(u, "New &Window", "window")
			a.menuCmd(u, "Reset &Layout", "resetlayout")
			u.MenuSeparator()
			u.MenuCheck("&Minimap", a.chord("minimap").String(), &a.settings.Minimap)
			u.MenuCheck("&Word Wrap", a.chord("wrap").String(), &a.settings.WordWrap)
		})
		u.Menu("&Preferences", func() {
			a.menuCmd(u, "&Keyboard Shortcuts", "keys")
			a.menuCmd(u, "&Settings (JSON)", "settings")
			a.menuCmd(u, "Toggle &Dark Theme", "theme")
		})
	})
}

func (a *app) menuCmd(u *ui.Ctx, label, id string) {
	if u.MenuItem(label, a.chord(id).String()) {
		a.run(u, id)
	}
}

// shown tells whether the panel is the chosen tab of its group in d
func shown(d *ui.Dock, name string) bool {
	g := d.Group(name)
	return g != nil && g.Sel == name
}

// activityBar is the column of the panels at the left
func (a *app) activityBar(u *ui.Ctx) {
	th := u.Theme()
	u.Look(ui.WidgetStyle{Fill: th.Control, Radius: -1}).Padding(4).Spacing(4).Col(func() {
		for _, id := range []string{pExplorer, pSearch, pOutline, pRequest, pProblems, pTerminal} {
			info := panelInfo[id]
			on := shown(&a.dock, id) || shown(&a.dock2, id) // in sight, not behind another tab
			tip := "Show " + info.title
			if on {
				tip = "Hide " + info.title
			}
			if k := a.chord(id); !k.IsZero() {
				tip += " (" + k.Shown() + ")"
			}
			u.Stack(func() {
				if u.Size(32, 32).IconToggle(info.icon, tip, on) {
					if on { // a lit button hides its panel at once
						a.dock.Remove(id)
						a.dock2.Remove(id)
						a.dirty = true
					} else {
						a.togglePanel(id)
					}
				}
				if id == pProblems && len(a.problems) > 0 { // a count on the button
					u.Align(ui.AlignEnd).FontSize(9).Badge(fmt.Sprint(len(a.problems)))
				}
			})
		}
		u.Spacer()
		if u.Size(32, 32).IconButton(ui.IconSettings, "Keyboard Shortcuts") {
			a.crumbOpen = false
			a.run(u, "keys")
		}
	})
}

// statusBar is the bar at the bottom, its items buttons
func (a *app) statusBar(u *ui.Ctx) {
	th := u.Theme()
	bar := th.Control // as the bar is: a mix of the control and the background
	bar.R, bar.G, bar.B = uint8((int(th.Control.R)*6+int(th.Background.R)*4)/10),
		uint8((int(th.Control.G)*6+int(th.Background.G)*4)/10), uint8((int(th.Control.B)*6+int(th.Background.B)*4)/10)
	flat := ui.WidgetStyle{Fill: bar, FillHover: th.ControlHover, NoBorder: true, Radius: 3, PadX: 6, Height: 20}
	item := func(label string) bool { return u.Look(flat).Button(label) }
	u.StatusBar(func() {
		if u.Look(flat).Icon(ui.IconLink).Button("main") {
			a.notify("You are on the branch main, up to date.", []string{"Fetch"}, func(string) { a.log("Fetched: nothing new") })
		}
		errs, warns := 0, 0
		for _, p := range a.problems {
			if p.err {
				errs++
			} else {
				warns++
			}
		}
		if u.Look(flat).Icon(ui.IconWarning).Button(plural(errs, "error") + ", " + plural(warns, "warning")) {
			a.togglePanel(pProblems)
		}
		u.Spacer()
		if p := a.current(); p != "" {
			d := a.docs[p]
			_, caret := d.Selection()
			if item(fmt.Sprintf("Ln %d, Col %d", caret.Line+1, caret.Col+1)) {
				a.gotoText, a.gotoOpen = "", true
			}
			item(fmt.Sprintf("Spaces: %d", a.settings.TabSize))
			lang := "Plain Text"
			if l := ui.LanguageFor(p); l != nil {
				lang = l.Name
			}
			item(lang)
		}
		if a.settingsErr != "" {
			if u.Look(ui.WidgetStyle{Fill: th.Danger, Text: th.AccentText, NoBorder: true, Radius: 3, PadX: 6, Height: 20}).
				Button("Settings: error") {
				a.openAt(settingsP, a.settingsLine)
			}
		}
		if u.Look(flat).IconButton(ui.IconBell, "Notifications") {
			if len(a.notes) == 0 {
				u.Toast("No new notifications")
			}
		}
	})
}

// notifications are the cards in the bottom right corner
func (a *app) notifications(u *ui.Ctx) {
	if len(a.notes) == 0 {
		return
	}
	th := u.Theme()
	u.Align(ui.AlignEnd).Padding(12).Spacing(8).Col(func() {
		for i := 0; i < len(a.notes); i++ {
			n := a.notes[i]
			u.ID(n.id, func() {
				u.Size(340, 0).Look(ui.WidgetStyle{Fill: th.Popup, Border: th.Border, Radius: 6}).Padding(10).Spacing(8).Col(func() {
					u.Row(func() {
						u.Color(th.Accent).IconLabel(ui.IconInfo)
						u.Weight(1).Text(n.text)
						if u.IconButton(ui.IconClose, "Close") {
							a.notes = slices.DeleteFunc(a.notes, func(x note) bool { return x.id == n.id })
						}
					})
					u.Row(func() {
						u.Spacer()
						for k, act := range n.actions {
							if k == 0 {
								u.Primary()
							}
							if u.Button(act) {
								a.notes = slices.DeleteFunc(a.notes, func(x note) bool { return x.id == n.id })
								if n.do != nil {
									n.do(act)
								}
							}
						}
					})
				})
			})
		}
	})
}

// overlays are the palettes and the dialogs
func (a *app) overlays(u *ui.Ctx) {
	items := make([]ui.PickItem, len(a.cmds))
	for k, c := range a.cmds {
		items[k] = ui.PickItem{Label: c.name, Keys: a.chord(c.id).String()}
	}
	if k := u.QuickPick("palette", &a.palette, items); k >= 0 {
		a.run(u, a.cmds[k].id)
	}
	if a.quick.Open {
		files := make([]ui.PickItem, len(a.paths))
		for k, p := range a.paths {
			dir := path.Dir(p)
			if dir == "." {
				dir = ""
			}
			files[k] = ui.PickItem{Label: path.Base(p), Detail: dir, Icon: ui.IconFile}
		}
		if k := u.QuickPick("quick", &a.quick, files); k >= 0 {
			a.openFile(a.paths[k])
		}
	}
	if u.Prompt("goto", "Go to Line", "Line:", &a.gotoText, &a.gotoOpen) == ui.DialogAccept {
		var n int
		if _, err := fmt.Sscan(a.gotoText, &n); err == nil {
			if p := a.current(); p != "" {
				a.openAt(p, n-1)
			}
		}
	}
}

// keysOf runs the commands of the keys pressed
func (a *app) keysOf(u *ui.Ctx, d *ui.Dock) {
	for _, c := range a.cmds {
		if u.Pressed(a.chord(c.id)) {
			a.run(u, c.id)
		}
	}
}

// --- The panels ---------------------------------------------------------------

// panel records the content of a dock's panel
func (a *app) panel(u *ui.Ctx, d *ui.Dock, name string) {
	switch {
	case name == "":
		a.welcome(u)
	case strings.HasPrefix(name, filePfx):
		a.editor(u, d, strings.TrimPrefix(name, filePfx))
	case name == pExplorer:
		a.explorer(u)
	case name == pOutline:
		a.outline(u)
	case name == pSearch:
		a.searchPanel(u)
	case name == pProblems:
		a.problemsPanel(u)
	case name == pOutput:
		u.Padding(4).Style(ui.Mono).ScrollView("log", &a.outFeed, func() {
			for k, l := range a.output {
				u.ID(k, func() { u.Style(ui.Mono).Label(l) })
			}
		})
	case name == pTerminal:
		a.terminal(u)
	case name == pRequest:
		a.request(u)
	case name == pKeys:
		a.keysPanel(u)
	}
}

func (a *app) welcome(u *ui.Ctx) {
	th := u.Theme()
	u.Weight(1).Align(ui.AlignCenter).Col(func() {
		u.Spacer()
		u.Align(ui.AlignCenter).FontSize(22).Color(th.DimText).Label("Shop")
		for _, id := range []string{"quickopen", "palette", "terminal"} {
			c := a.command(id)
			u.Align(ui.AlignCenter).Row(func() {
				u.Color(th.DimText).Label(c.name)
				u.Style(ui.Mono).Label(a.chord(id).Shown())
			})
		}
		u.Spacer()
	})
}

func (a *app) editor(u *ui.Ctx, d *ui.Dock, p string) {
	doc := a.docs[p]
	if doc == nil {
		doc = ui.NewTextDoc(a.files[p])
		doc.MarkSaved()
		a.docs[p] = doc
	}
	th := u.Theme()
	// breadcrumbs: the folders, the file, the symbol at the caret
	u.Padding(4).Spacing(4).Row(func() {
		parts := strings.Split(p, "/")
		for k, s := range parts {
			if k > 0 {
				u.Color(th.DimText).Label(crumbSep(u))
			}
			u.ID(k, func() {
				if u.Link(s) {
					if k < len(parts)-1 {
						a.explorerSel = strings.Join(parts[:k+1], "/")
						a.dock.Show(pExplorer)
					}
				}
			})
		}
		_, caret := doc.Selection()
		syms := symbols(doc.Line, doc.Lines())
		at := -1
		for k, s := range syms {
			if s.line <= caret.Line {
				at = k
			}
		}
		if at >= 0 {
			u.Color(th.DimText).Label(crumbSep(u))
			if u.Link(syms[at].name) {
				a.crumbOpen = !a.crumbOpen
			}
			u.Popover("symbols", &a.crumbOpen, func() {
				u.Size(220, 240).Scroll("syms", func() {
					for k, s := range syms {
						u.ID(k, func() {
							if u.Look(ui.WidgetStyle{FillHover: th.ControlHover, Radius: 3}).Padding(3).Row(func() {
								u.Color(th.Accent).Label(map[string]string{"func": "ƒ", "method": "m", "type": "T"}[s.kind])
								u.Label(s.name)
							}); u.Clicked() {
								a.crumbOpen = false
								a.openAt(p, s.line)
							}
						})
					}
				})
			})
		}
	})
	opts := ui.EditorOptions{LineNumbers: true, CurrentLine: true, Folding: true, AutoClose: true, MatchBrackets: true,
		Occurrences: true, Language: ui.LanguageFor(p), Wrap: a.settings.WordWrap, TabSize: a.settings.TabSize,
		FontSize: a.settings.FontSize}
	u.Weight(1).Spacing(0).Row(func() {
		if u.Weight(1).Editor("code", doc, &opts) {
			if p == settingsP {
				a.checkSettings()
			}
		}
		if line, ok := a.scrollTo[p]; ok {
			delete(a.scrollTo, p)
			u.ScrollTo(line)
		}
		first, last := u.ShownLines()
		if a.settings.Minimap {
			if line, ok := a.minimap(u, doc, first, last); ok {
				a.scrollTo[p] = line
				u.Wake()
			}
		}
	})
}

// minimap draws the text small, and the part shown; a click or a drag on
// it scrolls there
func (a *app) minimap(u *ui.Ctx, doc *ui.TextDoc, first, last int) (int, bool) {
	p, in := u.Size(70, 0).Canvas("minimap")
	w, h := p.Size()
	th := p.Theme()
	p.Rect(0, 0, w, h, 0, th.Field)
	n := doc.Lines()
	step := 3.0 // a line: 2 pixels and a gap
	if float64(n)*step > h {
		step = h / float64(n)
	}
	ink := th.DimText
	ink.A = 110
	p.Layer(doc.Version()*7+int(h), func(p *ui.Painter) {
		for i := range n {
			l := doc.Line(i)
			t := strings.TrimLeft(l, "\t ")
			if t == "" {
				continue
			}
			x := 4 + float64(len(l)-len(t))*2
			p.Rect(x, float64(i)*step, min(float64(len(t))*1.2, w-x-2), max(step-1, 1), 0, ink)
		}
	})
	if first >= 0 {
		vis := th.Accent
		vis.A = 40
		p.Rect(0, float64(first)*step, w, float64(last-first+1)*step, 0, vis)
	}
	p.Line(0, 0, 0, h, 1, th.Border)
	if in.Pressed || in.Down && in.DY != 0 {
		line := int(in.Y/step) - max(last-first, 0)/2
		return max(0, line), true
	}
	return 0, false
}

func (a *app) explorer(u *ui.Ctx) {
	sel := a.explorerSel
	var walk func(f *folder)
	walk = func(f *folder) {
		for _, sub := range f.folders {
			open := strings.HasPrefix(a.explorerSel+"/", sub.path+"/") || sub.path == "cmd" || sub.path == "api"
			u.Expanded(open).TreeItem(sub.path, sub.name, func() { walk(sub) })
		}
		for _, p := range f.files {
			label := path.Base(p)
			if d := a.docs[p]; d != nil && d.Modified() {
				label += "  •"
			}
			u.TreeItem(p, label, nil)
		}
	}
	if u.Tree("files", &a.explorerSel, func() { walk(a.root) }) && a.explorerSel != sel {
		if _, ok := a.files[a.explorerSel]; ok {
			a.openFile(a.explorerSel)
		}
	}
}

func (a *app) outline(u *ui.Ctx) {
	p := a.current()
	if p == "" {
		u.Padding(8).Col(func() { u.Color(u.Theme().DimText).Text("No editor is open.") })
		return
	}
	doc := a.docs[p]
	syms := symbols(doc.Line, doc.Lines())
	_, caret := doc.Selection()
	sel := ""
	for _, s := range syms {
		if s.line <= caret.Line {
			sel = s.name
		}
	}
	old := sel
	if u.Tree("outline", &sel, func() {
		for _, s := range syms {
			u.TreeItem(s.name, map[string]string{"func": "ƒ ", "method": "m ", "type": "T "}[s.kind]+s.name, nil)
		}
	}) && sel != old {
		for _, s := range syms {
			if s.name == sel {
				a.openAt(p, s.line)
			}
		}
	}
}

// hit is a line found by the search
type hit struct {
	path string
	line int
	text string
	at   []int
}

func (a *app) searchPanel(u *ui.Ctx) {
	th := u.Theme()
	u.Padding(6).Spacing(6).Weight(1).Col(func() {
		u.Placeholder("Search the files").TextBox("query", &a.search)
		if a.search != a.foundFor {
			a.foundFor = a.search
			a.found = a.find(a.search)
		}
		if a.search == "" {
			return
		}
		u.Color(th.DimText).Labelf("%d results", len(a.found))
		u.Weight(1).Scroll("results", func() {
			lastPath := ""
			for k, h := range a.found {
				if h.path != lastPath {
					lastPath = h.path
					u.Style(ui.Bold).Label(h.path)
				}
				u.ID(k, func() {
					u.Look(ui.WidgetStyle{FillHover: th.ControlHover, Radius: 3}).Padding(2).Row(func() {
						u.Color(th.DimText).Size(32, 0).Labelf("%d", h.line+1)
						u.MatchLabel(h.text, h.at)
					})
					if u.Clicked() {
						a.openAt(h.path, h.line)
					}
				})
			}
		})
	})
}

// find finds the text in the files, case aside: at most 300 lines
func (a *app) find(q string) []hit {
	if q == "" {
		return nil
	}
	lq := strings.ToLower(q)
	var out []hit
	for _, p := range a.paths {
		text := a.files[p]
		if d := a.docs[p]; d != nil {
			text = d.Text()
		}
		for i, l := range strings.Split(text, "\n") {
			ll := strings.ToLower(l)
			k := strings.Index(ll, lq)
			if k < 0 {
				continue
			}
			t := strings.TrimLeft(l, "\t ")
			off := k - (len(l) - len(t))
			var at []int
			for j := range len(q) {
				at = append(at, off+j)
			}
			out = append(out, hit{p, i, t, at})
			if len(out) == 300 {
				return out
			}
		}
	}
	return out
}

func (a *app) terminal(u *ui.Ctx) {
	u.Padding(4).Spacing(4).Weight(1).Col(func() {
		u.Weight(1).Style(ui.Mono).ScrollView("term", &a.termFeed, func() {
			for k, l := range a.term {
				u.ID(k, func() { u.Style(ui.Mono).Label(l) })
			}
		})
		u.Row(func() {
			u.Style(ui.Mono).Label("$")
			u.Weight(1).Style(ui.Mono).TextBox("cmdline", &a.termLine)
			if u.Submitted() {
				a.shell(a.termLine)
				a.termLine = ""
				a.termFeed.ToEnd()
			}
		})
	})
}

// shell runs a command of the made-up terminal
func (a *app) shell(line string) {
	a.term = append(a.term, "$ "+line)
	f := strings.Fields(line)
	if len(f) == 0 {
		return
	}
	switch f[0] {
	case "help":
		a.term = append(a.term, "ls, cat <file>, echo <text>, clear, build")
	case "ls":
		a.term = append(a.term, strings.Join(a.paths, "  "))
	case "cat":
		if len(f) > 1 {
			if t, ok := a.files[f[1]]; ok {
				a.term = append(a.term, strings.Split(strings.TrimRight(t, "\n"), "\n")...)
			} else {
				a.term = append(a.term, "cat: "+f[1]+": no such file")
			}
		}
	case "echo":
		a.term = append(a.term, strings.Join(f[1:], " "))
	case "clear":
		a.term = nil
	case "build":
		a.term = append(a.term, "ok  	example.com/shop	0.42s")
		a.log("Build: ok")
	default:
		a.term = append(a.term, f[0]+": command not found")
	}
}

// --- Layout on disk ---------------------------------------------------------------

// saved is what is kept between starts
type saved struct {
	Dock   ui.Dock             `json:"dock"`
	Keys   map[string]ui.Chord `json:"keys,omitempty"`
	Recent []string            `json:"recent,omitempty"`
}

func (a *app) saveLayout() {
	if a.store == "" {
		return
	}
	b, err := json.MarshalIndent(saved{a.dock, a.keys, a.palette.Recent}, "", "  ")
	if err == nil {
		os.MkdirAll(a.store, 0o755)
		os.WriteFile(filepath.Join(a.store, "layout.json"), b, 0o644)
	}
}

func (a *app) load() {
	if a.store == "" {
		return
	}
	b, err := os.ReadFile(filepath.Join(a.store, "layout.json"))
	if err != nil {
		return
	}
	var s saved
	if json.Unmarshal(b, &s) != nil || s.Dock.Root == nil {
		return
	}
	a.dock = s.Dock
	a.dock.Clean(func(name string) bool {
		if p, ok := strings.CutPrefix(name, filePfx); ok {
			_, ok := a.files[p]
			return ok
		}
		_, ok := panelInfo[name]
		return ok
	})
	for _, name := range a.dock.Names() {
		if p, ok := strings.CutPrefix(name, filePfx); ok {
			a.openFile(p)
		}
	}
	if s.Keys != nil {
		a.keys = s.Keys
	}
	a.palette.Recent = s.Recent
}

// plural is "1 error", "2 errors"
func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// crumbSep is the mark between the parts of a path: it points the way they are read
func crumbSep(u *ui.Ctx) string {
	if u.RTL() {
		return "‹"
	}
	return "›"
}
