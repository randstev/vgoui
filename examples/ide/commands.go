package ide

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/randstev/vgoui/ui"
)

// command is what the palette, the menus and the shortcuts run
type command struct {
	id, name string
	keys     string // the shortcut it has at first
}

func commands() []command {
	return []command{
		{"palette", "View: Command Palette", "Ctrl+Shift+P"},
		{"quickopen", "Go to File…", "Ctrl+P"},
		{"save", "File: Save", "Ctrl+S"},
		{"saveall", "File: Save All", "Ctrl+Alt+S"},
		{"newfile", "File: New File", "Ctrl+N"},
		{"close", "View: Close Editor", "Ctrl+W"},
		{"closeall", "View: Close All Editors", ""},
		{"openall", "File: Open All Files", ""},
		{"pin", "View: Pin or Unpin Editor", ""},
		{"split", "View: Split Editor Right", "Ctrl+\\"},
		{"explorer", "View: Show Explorer", "Ctrl+Shift+E"},
		{"search", "View: Show Search", "Ctrl+Shift+F"},
		{"outline", "View: Show Outline", ""},
		{"problems", "View: Show Problems", "Ctrl+Shift+M"},
		{"output", "View: Show Output", "Ctrl+Shift+U"},
		{"terminal", "View: Toggle Terminal", "Ctrl+`"},
		{"request", "View: Show Request", "Ctrl+Shift+R"},
		{"window", "View: New Window", "Ctrl+Shift+N"},
		{"resetlayout", "View: Reset Layout", ""},
		{"minimap", "View: Toggle Minimap", ""},
		{"wrap", "View: Toggle Word Wrap", "Alt+Z"},
		{"gotoline", "Go to Line…", "Ctrl+G"},
		{"keys", "Preferences: Keyboard Shortcuts", "Ctrl+Alt+K"},
		{"settings", "Preferences: Open Settings (JSON)", "Ctrl+,"},
		{"theme", "Preferences: Toggle Dark Theme", ""},
		{"notify", "Help: Show a Notification", ""},
	}
}

func (a *app) command(id string) command {
	for _, c := range a.cmds {
		if c.id == id {
			return c
		}
	}
	return command{}
}

// chord is the shortcut of the command: the user's, else its own
func (a *app) chord(id string) ui.Chord {
	if k, ok := a.keys[id]; ok {
		return k
	}
	k, _ := ui.ParseChord(a.command(id).keys)
	return k
}

// run runs a command
func (a *app) run(u *ui.Ctx, id string) {
	switch id {
	case "palette":
		a.quick.Open, a.palette.Open = false, true
	case "quickopen":
		a.palette.Open, a.quick.Open = false, true
	case "save":
		if p := a.current(); p != "" {
			a.save(p)
		}
	case "saveall":
		for p, d := range a.docs {
			if d.Modified() {
				a.save(p)
			}
		}
	case "newfile":
		n := 1
		for {
			p := fmt.Sprintf("untitled-%d.txt", n)
			if _, ok := a.files[p]; !ok {
				a.files[p] = ""
				a.paths = sortedPaths(a.files)
				a.root = tree(a.paths)
				a.openFile(p)
				break
			}
			n++
		}
	case "close":
		if c := a.dock.Current(editors); c != "" {
			a.closeTab(&a.dock, c)
		}
	case "closeall":
		for _, n := range a.dock.Names() {
			if strings.HasPrefix(n, filePfx) {
				a.closeTab(&a.dock, n)
			}
		}
	case "openall":
		for _, p := range a.paths {
			a.openFile(p)
		}
	case "pin":
		if p := a.current(); p != "" {
			a.pinned[p] = !a.pinned[p]
		}
	case "split":
		if c := a.dock.Current(editors); c != "" {
			g := a.dock.Group(c)
			if len(g.Tabs) > 1 {
				a.dock.Move(c, c, ui.DockRight)
			}
		}
	case pExplorer, pSearch, pOutline, pProblems, pOutput, pRequest:
		if a.dock2.Has(id) {
			a.dock2.Show(id)
		} else {
			a.dock.Show(id)
		}
	case pTerminal:
		a.togglePanel(pTerminal)
	case "window":
		a.openSecond()
	case "resetlayout":
		a.dock2 = ui.Dock{}
		a.resetLayout()
	case "minimap":
		a.settings.Minimap = !a.settings.Minimap
	case "wrap":
		a.settings.WordWrap = !a.settings.WordWrap
	case "gotoline":
		a.gotoText, a.gotoOpen = "", true
	case "keys":
		a.dock.Add(pKeys, editors)
	case "settings":
		a.openFile(settingsP)
	case "theme":
		if a.settings.Theme == "dark" || a.settings.Theme == "system" && ui.SystemDark() { // dark now
			a.settings.Theme = "light"
		} else {
			a.settings.Theme = "dark"
		}
	case "notify":
		a.notify("A new version of the tools is ready.", []string{"Install", "Later"}, func(act string) {
			a.log("Notification: " + act)
		})
	}
	a.dirty = true
}

// tabMenu is the context menu of a tab of the dock d
func (a *app) tabMenu(u *ui.Ctx, d *ui.Dock, name string) {
	if u.MenuItem("&Close", "") {
		a.closeTab(d, name)
	}
	if g := d.Group(name); g != nil && u.MenuItem("Close &Others", "") {
		for _, t := range slices.Clone(g.Tabs) {
			if t != name && !a.tabOf(t).Pinned {
				a.closeTab(d, t)
			}
		}
	}
	if p, ok := strings.CutPrefix(name, filePfx); ok {
		label := "&Pin"
		if a.pinned[p] {
			label = "Un&pin"
		}
		if u.MenuItem(label, "") {
			a.pinned[p] = !a.pinned[p]
		}
		if u.MenuItem("Split &Right", "") {
			d.Move(name, name, ui.DockRight)
		}
		if u.MenuItem("Copy P&ath", "") {
			ui.SetClipboard(p)
		}
	} else {
		u.MenuSeparator()
		for _, z := range []struct {
			label string
			zone  ui.DockZone
		}{{"Dock &Left", ui.DockLeft}, {"Dock &Right", ui.DockRight}, {"Dock &Bottom", ui.DockBottom}} {
			if u.MenuItem(z.label, "") {
				d.Move(name, "", z.zone)
			}
		}
	}
	u.MenuSeparator()
	if d == &a.dock {
		if u.MenuItem("Move to New &Window", "") {
			a.detach(name)
		}
	} else if u.MenuItem("Move to the Main &Window", "") {
		a.dock2.Remove(name)
		a.dock.Add(name, "")
	}
	a.dirty = true
}

// --- The second window -------------------------------------------------------------

// detach moves the panel to the second window, which opens if it is not
func (a *app) detach(name string) {
	a.dock.Remove(name)
	if a.dock2.Root == nil {
		a.dock2 = ui.Dock{}
		a.setupDock(&a.dock2)
		a.dock2.Root = &ui.DockNode{}
		if strings.HasPrefix(name, filePfx) {
			a.dock2.Root.Area = editors
		}
	}
	a.dock2.Add(name, "")
	a.openSecond()
}

// openSecond opens the second window, over the same data
func (a *app) openSecond() {
	if a.win2 != nil {
		a.win2.Show()
		return
	}
	if a.dock2.Root == nil {
		a.setupDock(&a.dock2)
		a.dock2.Root = &ui.DockNode{Area: editors}
	}
	a.win2 = nil
	a.openWin(ui.Options{Title: "Shop — window 2", Width: 760, Height: 520, MinWidth: 360, MinHeight: 240}, a.view2)
}

func (a *app) view2(u *ui.Ctx) {
	if a.dock2.Root == nil { // its panels went back
		u.Close()
		return
	}
	a.win2 = u
	a.theme2(u)
	a.keysOf(u, &a.dock2)
	u.WindowPadding(0)
	res := u.Dock("dock2", &a.dock2, func(name string) { a.panel(u, &a.dock2, name) })
	if res.Closed != "" {
		a.closeTab(&a.dock2, res.Closed)
	}
	u.StatusBar(func() {
		u.Labelf("%d panels", len(a.dock2.Names()))
		u.Spacer()
		if u.Button("Back to the main window") {
			a.backToMain()
			u.Close()
		}
	})
	a.overlays(u)
	if u.CloseRequested() {
		a.backToMain()
		u.Close()
	}
	a.wakeOther(u, 1)
}

// theme2 gives the second window the theme of the first
func (a *app) theme2(u *ui.Ctx) {
	if a.main != nil && a.theme2Seen != a.themeSeen {
		a.theme2Seen = a.themeSeen
		u.SetTheme(a.main.Theme())
	}
}

// backToMain moves the panels of the second window back
func (a *app) backToMain() {
	for _, n := range a.dock2.Names() {
		a.dock.Add(n, "")
	}
	a.dock2 = ui.Dock{}
	a.win2 = nil
	if a.main != nil {
		a.main.Wake()
	}
}

// --- Settings ----------------------------------------------------------------------

// checkSettings checks settings.json when its text changed, and applies it
// when it is right
func (a *app) checkSettings() {
	text := a.files[settingsP]
	ver := -1
	if d := a.docs[settingsP]; d != nil {
		text, ver = d.Text(), d.Version()
	}
	if ver == a.settingsVer && ver != -1 {
		return
	}
	a.settingsVer = ver
	s, line, err := parseSettings(text)
	a.settingsErr, a.settingsLine = "", 0
	if err != nil {
		a.settingsErr, a.settingsLine = err.Error(), line
		return
	}
	a.settings = s
}

// applySettings applies the saved settings.json
func (a *app) applySettings() {
	if s, _, err := parseSettings(a.files[settingsP]); err == nil {
		a.settings = s
	}
}

// parseSettings reads and checks the settings; line is where the error is
func parseSettings(text string) (s settings, line int, err error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	s = settings{Theme: "system", FontSize: 13, TabSize: 4}
	if err := dec.Decode(&s); err != nil {
		off := int(dec.InputOffset())
		var se *json.SyntaxError
		var te *json.UnmarshalTypeError
		switch {
		case errors.As(err, &se):
			off = int(se.Offset)
		case errors.As(err, &te):
			off = int(te.Offset)
		}
		msg := err.Error()
		if k := strings.Index(msg, "unknown field "); k >= 0 {
			name := strings.Trim(msg[k+len("unknown field "):], `"`)
			if i := strings.Index(text, `"`+name+`"`); i >= 0 {
				off = i
			}
			msg = "no setting " + name
		}
		return s, strings.Count(text[:min(off, len(text))], "\n"), errors.New(msg)
	}
	at := func(key string) int {
		if i := strings.Index(text, `"`+key+`"`); i >= 0 {
			return strings.Count(text[:i], "\n")
		}
		return 0
	}
	switch {
	case s.FontSize < 8 || s.FontSize > 32:
		return s, at("fontSize"), fmt.Errorf("fontSize %g: from 8 to 32", s.FontSize)
	case s.TabSize < 1 || s.TabSize > 16:
		return s, at("tabSize"), fmt.Errorf("tabSize %d: from 1 to 16", s.TabSize)
	case !themeKnown(s.Theme):
		return s, at("theme"), fmt.Errorf("no theme %q", s.Theme)
	}
	return s, 0, nil
}

func themeKnown(name string) bool {
	if name == "light" || name == "dark" || name == "system" {
		return true
	}
	for _, t := range ui.Themes() {
		if strings.EqualFold(t.Name, name) {
			return true
		}
	}
	return false
}

// --- Problems ----------------------------------------------------------------------

type problem struct {
	path string
	line int
	text string
	err  bool
}

// findProblems lists the TODOs of the files and the error of the settings,
// again when a file changed
func (a *app) findProblems() {
	ver := len(a.files)*1000 + len(a.docs)
	for _, d := range a.docs {
		ver += d.Version()
	}
	if a.settingsErr != "" {
		ver += 7 + a.settingsLine*13
	}
	if ver == a.probVer && a.problems != nil {
		return
	}
	a.probVer = ver
	a.problems = a.problems[:0]
	if a.settingsErr != "" {
		a.problems = append(a.problems, problem{settingsP, a.settingsLine, a.settingsErr, true})
	}
	for _, p := range a.paths {
		text := a.files[p]
		if d := a.docs[p]; d != nil {
			text = d.Text()
		}
		for i, l := range strings.Split(text, "\n") {
			if k := strings.Index(l, "TODO"); k >= 0 {
				a.problems = append(a.problems, problem{p, i, strings.TrimSpace(l[k:]), false})
			}
		}
	}
}

func (a *app) problemsPanel(u *ui.Ctx) {
	th := u.Theme()
	if len(a.problems) == 0 {
		u.Padding(8).Col(func() { u.Color(th.DimText).Label("No problems.") })
		return
	}
	u.Padding(4).Weight(1).Scroll("problems", func() {
		for k, p := range a.problems {
			u.ID(k, func() {
				u.Look(ui.WidgetStyle{FillHover: th.ControlHover, Radius: 3}).Padding(3).Spacing(6).Row(func() {
					if p.err {
						u.Color(th.Danger).IconLabel(ui.IconWarning)
					} else {
						u.Color(th.Warning).IconLabel(ui.IconInfo)
					}
					u.Label(p.text)
					u.Color(th.DimText).Labelf("%s:%d", path.Base(p.path), p.line+1)
				})
				if u.Clicked() {
					a.openAt(p.path, p.line)
				}
			})
		}
	})
}

// --- Keyboard shortcuts --------------------------------------------------------------

func (a *app) keysPanel(u *ui.Ctx) {
	th := u.Theme()
	u.Padding(10).Spacing(8).Weight(1).Col(func() {
		u.Style(ui.Bold).FontSize(16).Label("Keyboard Shortcuts")
		u.Color(th.DimText).Text("Click a shortcut and press the keys; Backspace clears it, Esc leaves it.")
		u.Placeholder("Search the commands").TextBox("filter", &a.keyQuery)
		// who has which chord: two commands of one chord are a conflict
		users := map[ui.Chord][]string{}
		for _, c := range a.cmds {
			if k := a.chord(c.id); !k.IsZero() {
				users[k] = append(users[k], c.name)
			}
		}
		found := ui.FuzzyFind(a.keyQuery, len(a.cmds), func(i int) string { return a.cmds[i].name })
		u.Weight(1).Scroll("keys", func() {
			u.Grid(4, []float64{1, 0, 0, 0}, func() {
				u.Style(ui.Bold).Label("Command")
				u.Style(ui.Bold).Label("Keys")
				u.Label("")
				u.Label("")
				for _, f := range found {
					c := a.cmds[f.Index]
					u.ID(f.Index, func() {
						u.MatchLabel(c.name, f.At)
						k := a.chord(c.id)
						if u.Size(170, 0).Placeholder("—").KeyCapture("keys", &k) {
							a.keys[c.id] = k
							a.dirty = true
						}
						if others := users[k]; len(others) > 1 && !k.IsZero() {
							u.Align(ui.AlignCenter).Color(th.Danger).Label("⚠ also " + otherThan(others, c.name))
						} else {
							u.Label("")
						}
						_, set := a.keys[c.id]
						if u.Enabled(set).IconButton(ui.IconUndo, "Reset to "+orNone(c.keys)) {
							delete(a.keys, c.id)
							a.dirty = true
						}
					})
				}
			})
		})
	})
}

func otherThan(names []string, me string) string {
	var out []string
	for _, n := range names {
		if n != me {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	k, _ := ui.ParseChord(s)
	return k.Shown()
}
