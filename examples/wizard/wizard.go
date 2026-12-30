// Package wizard is the setup of a program: a wizard of steps (a licence
// to accept, an account whose fields are checked as they are filled,
// components in a tree of checkboxes, a folder, the installation with its
// log) and a window of settings (pages, a search across them, many kinds of
// fields, what was changed marked, Apply with a guard against losing
// changes). All of it in English, Russian or Hebrew, chosen at run time:
// in Hebrew the windows are mirrored. It all works with the keyboard alone
// and tells screen readers what it is.
//
//	go run . wizard
package wizard

import (
	"fmt"
	"image/color"
	"strings"
	"time"
	"unicode"

	"github.com/randstev/vgoui/ui"
)

// the pages of the wizard
const (
	pWelcome = iota
	pLicence
	pAccount
	pComponents
	pFolder
	pInstall
	pFinish
)

var stepKeys = []string{"step.welcome", "step.licence", "step.account", "step.components", "step.folder", "step.install", "step.finish"}

// component is one of what can be installed: a leaf has a size, a group
// the sum of its kids
type component struct {
	key      string
	size     int // MB
	kids     []int
	on       bool
	required bool
}

// looks are the theme the settings choose, for all the windows
type looks struct {
	theme   int // light, dark, as the system
	accent  color.NRGBA
	size    float64
	density int // compact, normal, comfortable
}

type app struct {
	lang     int
	looks    looks
	looksGen int // counts the changes of looks: each window applies the new ones
	seen     int // the looks this window has
	page     int
	shown    int  // the page shown at the last run: a new one is announced
	focusNew bool // the first field of the page takes the focus
	leaving  bool // Cancel asks first
	closed   bool // the wizard was left or finished

	accepted bool

	name, email, pw, pw2 string
	showPw               bool

	comps []component

	folder        string
	startMenu     bool
	allUsers      bool
	browsedFolder string // what the folder dialog answered last

	// the installation, timed by now: the tests move the clock
	now        func() time.Time
	started    time.Time
	progress   float64
	logLines   []string
	stopAsk    bool
	installing bool

	launch bool
	set    *settings
}

// New makes the wizard: its view
func New() func(u *ui.Ctx) { return newApp(time.Now).view }

func newApp(now func() time.Time) *app {
	a := &app{now: now, folder: defaultFolder(), startMenu: true, launch: true}
	a.looks = looks{accent: ui.LightTheme().Accent, size: 13, density: 1, theme: 2} // as the system
	a.comps = []component{
		{key: "c.app", size: 120, on: true, required: true},
		{key: "c.docs", kids: []int{2, 3, 4}},
		{key: "c.guide", size: 18, on: true},
		{key: "c.api", size: 42},
		{key: "c.examples", size: 25, on: true},
		{key: "c.langs", kids: []int{6, 7, 8}},
		{key: "c.ru", size: 4},
		{key: "c.he", size: 4},
		{key: "c.ar", size: 5},
		{key: "c.shortcut", size: 0, on: true},
	}
	a.set = newSettings(a)
	a.looksGen = 1 // not seen yet: the first run gives the window its looks
	return a
}

func defaultFolder() string { return "/opt/aurora-notes" }

func (a *app) tr(key string) string { return tr(a.lang, key) }

// setLanguage changes the words of the program and of the library; Hebrew
// mirrors the windows by itself (Texts.RightToLeft)
func (a *app) setLanguage(l int) {
	a.lang = l
	ui.SetTexts(ui.TextsFor(languages[l].code))
}

func (a *app) dark() bool {
	return a.looks.theme == 1 || a.looks.theme == 2 && ui.SystemDark()
}

// setDark is the switch of the wizard: the setting of the theme follows
func (a *app) setDark(dark bool) {
	a.looks.theme = 0
	if dark {
		a.looks.theme = 1
	}
	a.set.saved["a.theme"], a.set.work["a.theme"] = value{N: a.looks.theme}, value{N: a.looks.theme}
	a.looksGen++
}

// applyLooks gives the window the looks, when they changed since *seen
func (a *app) applyLooks(u *ui.Ctx, seen *int) {
	if *seen == a.looksGen {
		return
	}
	*seen = a.looksGen
	t := ui.LightTheme()
	if a.dark() {
		t = ui.DarkTheme()
	}
	l := a.looks
	t = t.WithDensity([]ui.Density{ui.DensityCompact, ui.DensityNormal, ui.DensityWide}[l.density]).WithFontSize(l.size)
	if l.accent != ui.LightTheme().Accent {
		t = t.WithAccent(l.accent)
	}
	u.SetTheme(t)
}

func (a *app) view(u *ui.Ctx) {
	u.SetTitle(a.tr("app"))
	a.applyLooks(u, &a.seen)
	th := u.Theme()
	if u.CloseRequested() {
		a.ask(u)
	}
	// the bar on top: the language, the theme, the settings
	u.Look(ui.WidgetStyle{Fill: th.Control, Radius: -1}).Padding(8).Row(func() {
		u.IconLabel(ui.IconDownload)
		u.Style(ui.Bold).Label(a.tr("app"))
		u.Spacer()
		u.FieldLabel(a.tr("language"))
		names := make([]string, len(languages))
		for i, l := range languages {
			names[i] = l.name
		}
		lang := a.lang
		if u.Combo("language", &lang, names) {
			a.setLanguage(lang)
		}
		dark := a.dark()
		if u.Switch(a.tr("dark"), &dark) {
			a.setDark(dark)
		}
		if u.Icon(ui.IconSettings).Button(a.tr("settings")) {
			a.openSettings(u)
		}
	})
	u.Separator()
	u.WindowPadding(0)
	u.Padding(16).Spacing(14).Weight(1).Col(func() {
		names := make([]string, len(stepKeys))
		for i, k := range stepKeys {
			names[i] = a.tr(k)
		}
		was := a.page
		if u.Enabled(a.page < pInstall).AccessName(a.tr("steps")).Steps("steps", &a.page, names) && a.page > was {
			// a step ahead is taken only through the checks of those between
			for p := was; p < a.page; p++ {
				if !a.valid(p) {
					a.page = p
					break
				}
			}
		}
		if a.page != a.shown {
			a.shown = a.page
			u.Announce(fmt.Sprintf(a.tr("step.of"), a.page+1, len(stepKeys), names[a.page]))
		}
		u.Weight(1).Col(func() { a.pageView(u) })
	})
	a.buttons(u)
	if u.Confirm("leave", a.tr("leave.title"), a.tr("leave.text"), a.tr("leave"), a.tr("stay"), &a.leaving) == ui.DialogAccept {
		a.closed = true
		u.Close()
	}
	if u.Confirm("stop", a.tr("stop.title"), a.tr("stop.text"), a.tr("stop"), a.tr("go.on"), &a.stopAsk) == ui.DialogAccept {
		a.installing, a.progress, a.logLines = false, 0, nil
		a.page = pFolder
		u.Toast(a.tr("stopped"))
	}
}

// ask whether to leave, unless it is all done
func (a *app) ask(u *ui.Ctx) {
	switch a.page {
	case pFinish:
		a.closed = true
		u.Close()
	case pInstall:
		if a.installing {
			a.stopAsk = true
		}
	default:
		a.leaving = true
	}
}

// first makes the widget just added take the focus when its page comes
func (a *app) first(u *ui.Ctx) {
	if a.focusNew {
		a.focusNew = false
		u.Focus()
	}
}

func (a *app) buttons(u *ui.Ctx) {
	u.Separator()
	u.Padding(12).Row(func() {
		if a.page > pWelcome && a.page < pInstall {
			if u.Icon(ui.IconLeft).Button(a.tr("back")) {
				a.page--
				a.focusNew = true
			}
		}
		u.Spacer()
		if a.page != pFinish {
			if u.OnEscape().Enabled(a.page != pInstall || a.installing).Button(a.tr("cancel")) {
				a.ask(u)
			}
		}
		label := a.tr("next")
		switch a.page {
		case pFolder:
			label = a.tr("install")
		case pFinish:
			label = a.tr("finish")
		}
		can := true
		switch a.page {
		case pLicence:
			can = a.accepted
		case pInstall:
			can = !a.installing && a.progress >= 1
		}
		if u.OnEnter().Primary().Enabled(can).Button(label) {
			a.next(u)
		}
	})
}

// next goes on, when the page is right; else to the first field that is not
func (a *app) next(u *ui.Ctx) {
	if u.FocusInvalid() { // the fields of this page, recorded before
		return
	}
	a.focusNew = true
	switch a.page {
	case pFolder:
		a.page = pInstall
		a.startInstall()
	case pFinish:
		a.closed = true
		u.Close()
	default:
		a.page++
	}
}

func (a *app) pageView(u *ui.Ctx) {
	switch a.page {
	case pWelcome:
		a.welcome(u)
	case pLicence:
		a.licence(u)
	case pAccount:
		a.account(u)
	case pComponents:
		a.components(u)
	case pFolder:
		a.folderPage(u)
	case pInstall:
		a.install(u)
	case pFinish:
		a.finish(u)
	}
}

func (a *app) title(u *ui.Ctx, key string) {
	u.FontSize(20).Style(ui.Bold).Label(a.tr(key))
}

func (a *app) welcome(u *ui.Ctx) {
	a.title(u, "welcome.title")
	u.MaxWidth(560).Text(a.tr("welcome.text"))
	u.Space(8)
	u.Row(func() {
		u.Color(u.Theme().DimText).IconLabel(ui.IconInfo)
		u.Color(u.Theme().DimText).MaxWidth(520).Text(a.tr("welcome.keys"))
	})
}

func (a *app) licence(u *ui.Ctx) {
	a.title(u, "licence.title")
	u.Label(a.tr("licence.read"))
	u.Weight(1).Look(ui.WidgetStyle{Fill: u.Theme().Field, Border: u.Theme().Border}).Padding(1).Col(func() {
		u.Padding(10).Scroll("licence", func() {
			u.Text(a.tr("licence.text"))
		})
	})
	u.Checkbox(a.tr("licence.accept"), &a.accepted)
	a.first(u)
}

// the errors of the fields: "" is right
func (a *app) nameError() string {
	if strings.TrimSpace(a.name) == "" {
		return a.tr("err.name")
	}
	return ""
}

func (a *app) emailError() string {
	e := strings.TrimSpace(a.email)
	if e == "" {
		return a.tr("err.email")
	}
	at := strings.Index(e, "@")
	if at < 1 || strings.ContainsAny(e, " ,;") || !strings.Contains(e[at+1:], ".") || strings.HasSuffix(e, ".") {
		return a.tr("err.email.form")
	}
	return ""
}

func (a *app) pwError() string {
	switch {
	case len([]rune(a.pw)) < 8:
		return a.tr("err.pw.short")
	case ui.PasswordStrength(a.pw) < 2:
		return a.tr("err.pw.weak")
	}
	return ""
}

func (a *app) pw2Error() string {
	if a.pw2 != a.pw {
		return a.tr("err.pw.differ")
	}
	return ""
}

func (a *app) folderError() string {
	f := strings.TrimSpace(a.folder)
	switch {
	case f == "":
		return a.tr("err.folder")
	case !strings.HasPrefix(f, "/") && !(len(f) >= 3 && unicode.IsLetter(rune(f[0])) && f[1] == ':' && (f[2] == '\\' || f[2] == '/')):
		return a.tr("err.folder.abs")
	}
	return ""
}

// valid tells whether the page may be left forward
func (a *app) valid(p int) bool {
	switch p {
	case pLicence:
		return a.accepted
	case pAccount:
		return a.nameError()+a.emailError()+a.pwError()+a.pw2Error() == ""
	case pFolder:
		return a.folderError() == ""
	case pInstall:
		return a.progress >= 1
	}
	return true
}

func (a *app) account(u *ui.Ctx) {
	a.title(u, "account.title")
	u.Color(u.Theme().DimText).Label(a.tr("account.required"))
	u.MaxWidth(460).Spacing(4).Col(func() {
		u.FieldLabel(a.tr("account.name") + " *")
		u.Required().Invalid(a.nameError()).TextBox("name", &a.name)
		a.first(u)
		u.Space(6)
		u.FieldLabel(a.tr("account.email") + " *")
		u.Required().Placeholder("name@example.com").Invalid(a.emailError()).TextBox("email", &a.email)
		u.Space(6)
		u.FieldLabel(a.tr("account.password") + " *")
		u.Row(func() {
			u.Weight(1).Required().Invalid(a.pwError())
			if a.showPw { // the same id: the focus and the caret stay
				u.TextBox("password", &a.pw)
			} else {
				u.Password("password", &a.pw)
			}
			icon, tip := ui.IconEye, a.tr("account.show")
			if a.showPw {
				icon, tip = ui.IconEyeOff, a.tr("account.hide")
			}
			if u.Align(ui.AlignStart).IconToggle(icon, tip, a.showPw) {
				a.showPw = !a.showPw
			}
		})
		a.strength(u)
		u.Space(6)
		u.FieldLabel(a.tr("account.confirm") + " *")
		u.Required().Invalid(a.pw2Error())
		if a.showPw {
			u.TextBox("password2", &a.pw2)
		} else {
			u.Password("password2", &a.pw2)
		}
	})
}

// strength is a meter of the password under it
func (a *app) strength(u *ui.Ctx) {
	if a.pw == "" {
		return
	}
	th := u.Theme()
	s := ui.PasswordStrength(a.pw)
	cols := []color.NRGBA{th.Danger, th.Danger, th.Warning, th.Success, th.Success}
	u.Spacing(8).Row(func() {
		u.Weight(1).Look(ui.WidgetStyle{Accent: cols[s]}).Progress(float64(s+1) / 5)
		u.Color(cols[s]).Labelf(a.tr("strength"), a.tr(fmt.Sprintf("strength.%d", s)))
	})
}

// state of a component: on, and whether only some of its kids are
func (a *app) compState(i int) (on, mixed bool) {
	c := &a.comps[i]
	if len(c.kids) == 0 {
		return c.on, false
	}
	n := 0
	for _, k := range c.kids {
		if on, mixed := a.compState(k); on {
			n++
		} else if mixed {
			return false, true
		}
	}
	return n == len(c.kids), n > 0 && n < len(c.kids)
}

func (a *app) setComp(i int, on bool) {
	c := &a.comps[i]
	if c.required {
		return
	}
	c.on = on
	for _, k := range c.kids {
		a.setComp(k, on)
	}
}

func (a *app) compSize(i int) int {
	c := &a.comps[i]
	if len(c.kids) == 0 {
		if c.on {
			return c.size
		}
		return 0
	}
	n := 0
	for _, k := range c.kids {
		n += a.compSize(k)
	}
	return n
}

func (a *app) needed() int {
	n := 0
	for _, i := range []int{0, 1, 5, 9} {
		n += a.compSize(i)
	}
	return n
}

func (a *app) components(u *ui.Ctx) {
	a.title(u, "components.title")
	u.Grid(2, []float64{1, 0}, func() {
		var row func(i, depth int)
		row = func(i, depth int) {
			c := &a.comps[i]
			on, mixed := a.compState(i)
			u.ID(i, func() {
				u.Row(func() {
					u.Space(depth * 24)
					if u.Enabled(!c.required).Mixed(mixed).Checkbox(a.tr(c.key), &on) {
						a.setComp(i, on)
					}
					if i == 0 {
						a.first(u)
					}
				})
				size := a.compSize(i)
				if len(c.kids) == 0 && !c.on {
					size = c.size
				}
				u.Color(u.Theme().DimText).Labelf(a.tr("mb"), size)
			})
			if len(c.kids) > 0 {
				for _, k := range c.kids {
					row(k, depth+1)
				}
			}
		}
		for _, i := range []int{0, 1, 5, 9} {
			row(i, 0)
		}
	})
	u.Separator()
	a.space(u)
}

// space is what the components take and what there is
func (a *app) space(u *ui.Ctx) {
	u.Grid(2, []float64{0, 1}, func() {
		u.Label(a.tr("space.needed"))
		u.Style(ui.Bold).Labelf(a.tr("mb"), a.needed())
		u.Label(a.tr("space.free"))
		u.Labelf(a.tr("gb"), 12.4)
	})
}

func (a *app) folderPage(u *ui.Ctx) {
	a.title(u, "folder.title")
	u.FieldLabel(a.tr("folder.to"))
	u.MaxWidth(560).Row(func() {
		u.Weight(1).Required().Invalid(a.folderError()).TextBox("folder", &a.folder)
		a.first(u)
		if u.Icon(ui.IconFolder).Button(a.tr("folder.browse")) {
			u.SelectFolder(ui.FileDialog{Title: a.tr("folder.choose"), Dir: a.folder}, func(path string, err error) {
				if err == nil && path != "" {
					a.folder, a.browsedFolder = path, path
				}
			})
		}
	})
	u.Checkbox(a.tr("folder.menu"), &a.startMenu)
	u.Checkbox(a.tr("folder.all"), &a.allUsers)
	u.Separator()
	a.space(u)
}

// the files the installation copies, by when they are done (0..1)
var installFiles = []string{"aurora-notes", "libaurora.so", "fonts/NotoSans.ttf", "fonts/NotoSansHebrew.ttf",
	"help/index.html", "help/search.json", "examples/Recipes.notes", "examples/Travel.notes", "locale/ru.json",
	"locale/he.json", "share/icons/aurora.png", "uninstall"}

const installTime = 4 * time.Second

func (a *app) startInstall() {
	a.started, a.progress, a.logLines, a.installing = a.now(), 0, nil, true
}

func (a *app) install(u *ui.Ctx) {
	if a.installing {
		a.progress = min(1, float64(a.now().Sub(a.started))/float64(installTime))
		n := int(a.progress * float64(len(installFiles)))
		for len(a.logLines) < n {
			a.logLines = append(a.logLines, fmt.Sprintf(a.tr("copying"), installFiles[len(a.logLines)]))
		}
		if a.progress >= 1 {
			a.installing = false
			u.Announce(a.tr("installed"))
		} else {
			u.WakeIn(100 * time.Millisecond)
		}
	}
	if a.progress >= 1 {
		a.title(u, "installed")
	} else {
		u.Row(func() {
			u.Spinner()
			a.title(u, "installing")
		})
	}
	cur := ""
	if n := len(a.logLines); n > 0 && a.installing {
		cur = installFiles[min(n, len(installFiles)-1)]
	}
	u.Color(u.Theme().DimText).Label(cur)
	u.Progress(a.progress)
	u.Label(a.tr("log"))
	u.Weight(1).Look(ui.WidgetStyle{Fill: u.Theme().Field, Border: u.Theme().Border}).Padding(1).Col(func() {
		u.Padding(8).Scroll("log", func() {
			for i, l := range a.logLines {
				u.ID(i, func() { u.Style(ui.Mono).Label(l) })
			}
		})
	})
}

func (a *app) finish(u *ui.Ctx) {
	u.Row(func() {
		u.Color(u.Theme().Success).Size(32, 32).IconLabel(ui.IconCheck)
		a.title(u, "finish.title")
	})
	u.MaxWidth(560).Text(fmt.Sprintf(a.tr("finish.text"), a.folder))
	u.Checkbox(a.tr("finish.launch"), &a.launch)
	a.first(u)
	if u.Link(a.tr("finish.settings")) {
		a.openSettings(u)
	}
}

// openSettings opens the window of the settings, after this event
func (a *app) openSettings(u *ui.Ctx) {
	if a.set.open {
		return
	}
	a.set.open = true
	ui.Post(func() {
		ui.Open(ui.Options{Title: a.tr("s.title"), Width: 860, Height: 600, MinWidth: 560, MinHeight: 380}, a.set.view)
	})
}
