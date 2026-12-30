// Package desktop shows what a program gets from the system besides its
// windows: an icon in the tray, notifications, keys pressed in other
// programs, start with the system, the theme, the screens, the clipboard.
//
//	go run . desktop
package desktop

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"time"

	"github.com/randstev/vgoui/ui"
)

type app struct {
	tray     *ui.Tray
	log      []string
	logSel   int
	title    string
	body     string
	hotkey   bool
	stopKey  func()
	auto     bool
	awake    bool
	follow   bool
	full     bool
	top      bool
	opacity  float64
	progress float64
	hide     bool // closing hides the window
	hideMin  bool // minimizing hides it
	pasted   image.Image
	dropped  []string
	url      string
}

// New returns the view of one window
func New() func(u *ui.Ctx) { return newApp().view }

// appName is the name the system knows the program by, for its autostart
const appName = "vgoui-desktop"

func newApp() *app {
	return &app{title: "Hello", body: "This comes from the program.", opacity: 1,
		auto: ui.Autostart(appName), url: "https://go.dev", logSel: -1}
}

func (a *app) say(format string, args ...any) {
	a.log = append(a.log, time.Now().Format("15:04:05  ")+fmt.Sprintf(format, args...))
	a.logSel = len(a.log) - 1
}

func (a *app) check(what string, err error) {
	if err != nil {
		a.say("%s: %v", what, err)
	}
}

// icon is a picture for the tray
func icon(col color.NRGBA) image.Image {
	return ui.DrawImage(32, 32, 1, func(p *ui.Painter) {
		p.Circle(16, 16, 15, col)
		p.Circle(16, 16, 7, color.NRGBA{255, 255, 255, 255})
	})
}

// setTray puts the icon in the tray, or takes it away
func (a *app) setTray(u *ui.Ctx, on bool) {
	if !on {
		if a.tray != nil {
			a.tray.Close()
			a.tray, a.hide, a.hideMin = nil, false, false
		}
		return
	}
	t, err := ui.NewTray(icon(color.NRGBA{0x2F, 0x6F, 0xE4, 255}), "The desktop example")
	if err != nil {
		a.check("The tray", err)
		return
	}
	a.tray = t
	// what is set here runs on the UI thread, outside the view: it wakes
	// the window to show what it changed
	t.OnClick(func() { u.Show() })
	t.SetMenu(
		ui.TrayItem{Text: "Show", OnClick: u.Show},
		ui.TrayItem{Text: "Say hello", OnClick: func() { a.notify(u) }},
		ui.TrayItem{},
		ui.TrayItem{Text: "Quit", OnClick: func() { a.quit(u) }},
	)
}

func (a *app) notify(u *ui.Ctx) {
	a.check("The notification", ui.Notify(a.title, a.body, func() {
		a.say("The notification was clicked")
		u.Show()
		u.Wake()
	}))
}

func (a *app) setHotkey(u *ui.Ctx, on bool) {
	if a.stopKey != nil {
		a.stopKey()
		a.stopKey = nil
	}
	a.hotkey = false
	if on {
		stop, err := ui.Hotkey(ui.KeyF9, ui.Mods{Ctrl: true, Shift: true}, func() {
			a.say("Ctrl+Shift+F9 pressed")
			u.Show()
			u.Wake()
		})
		if err != nil {
			a.check("The hotkey", err)
			return
		}
		a.stopKey, a.hotkey = stop, true
	}
}

// quit gives back what was taken from the system and closes the window
func (a *app) quit(u *ui.Ctx) {
	a.setTray(u, false)
	a.setHotkey(u, false)
	ui.KeepAwake(false)
	u.Close()
}

func (a *app) view(u *ui.Ctx) {
	if u.CloseRequested() {
		if a.hide && a.tray != nil {
			u.Hide()
		} else {
			a.quit(u)
		}
	}
	// asked only while it matters: otherwise the window is minimized as usual
	if a.hideMin && a.tray != nil && u.MinimizeRequested() {
		u.Hide()
	}
	if files, ok := u.Dropped(); ok {
		a.dropped = files
		a.say("%d files dropped", len(files))
	}
	u.Weight(1).Scroll("page", func() {
		u.Grid(2, []float64{1, 1}, func() {
			u.Align(ui.AlignFill).Group("Tray and notifications", func() { a.trayGroup(u) })
			u.Align(ui.AlignFill).Group("Window", func() { a.windowGroup(u) })
			u.Align(ui.AlignFill).Group("System", func() { a.systemGroup(u) })
			u.Align(ui.AlignFill).Group("Files and the clipboard", func() { a.filesGroup(u) })
		})
	})
	u.Style(ui.Bold).Label("What happened")
	u.Size(0, 110).List("log", len(a.log), &a.logSel, func(i int) { u.Label(a.log[i]) })
}

func (a *app) trayGroup(u *ui.Ctx) {
	on := a.tray != nil
	if u.Switch("An icon in the tray", &on) {
		a.setTray(u, on)
	}
	u.Enabled(on).Checkbox("Closing the window hides it there", &a.hide)
	u.Enabled(on).Checkbox("Minimizing the window hides it there", &a.hideMin)
	u.TextBox("title", &a.title)
	u.TextBox("body", &a.body)
	if u.Icon(ui.IconBell).Button("Notify") {
		a.notify(u)
	}
	hk := a.hotkey
	if u.Switch("Ctrl+Shift+F9 anywhere shows the window", &hk) {
		a.setHotkey(u, hk)
	}
}

func (a *app) windowGroup(u *ui.Ctx) {
	if u.Switch("Full screen", &a.full) {
		u.SetFullscreen(a.full)
	}
	if u.Switch("Above other windows", &a.top) {
		u.SetAlwaysOnTop(a.top)
	}
	u.Row(func() {
		u.Label("Opacity")
		if u.Weight(1).Slider("opacity", &a.opacity, 0.3, 1, 0.05) {
			u.SetOpacity(a.opacity)
		}
	})
	u.Row(func() {
		u.Label("Progress on the taskbar")
		if u.Weight(1).Slider("progress", &a.progress, 0, 1, 0.05) {
			u.SetTaskbarProgress(a.progress)
		}
	})
	u.Wrap(func() {
		if u.Button("Minimize") {
			u.Minimize()
		}
		if u.Button("Attention in 3 s") {
			time.AfterFunc(3*time.Second, func() { ui.Post(u.RequestAttention) })
		}
		if u.Button("Beep") {
			u.Beep()
		}
		if u.Button("Toast") {
			u.Toast("A message inside the window")
		}
	})
}

func (a *app) systemGroup(u *ui.Ctx) {
	if u.Switch("Start with the system", &a.auto) {
		a.check("The autostart", ui.SetAutostart(appName, a.auto, "desktop"))
		a.auto = ui.Autostart(appName)
	}
	if u.Switch("Keep the computer awake", &a.awake) {
		a.check("Keeping awake", ui.KeepAwake(a.awake))
	}
	if u.Switch("The system's theme", &a.follow) {
		u.FollowSystemTheme(a.follow)
		if !a.follow {
			u.SetTheme(ui.LightTheme())
		}
	}
	u.Labelf("Language: %s, dark: %v", ui.SystemLanguage(), ui.SystemDark())
	for i, s := range ui.Screens() {
		u.Labelf("Screen %d: %d × %d, scale %.2f", i+1, s.Bounds.Dx(), s.Bounds.Dy(), s.Scale)
	}
	u.Row(func() {
		u.Weight(1).TextBox("url", &a.url)
		if u.Button("Open") {
			a.check("The browser", ui.OpenURL(a.url))
		}
	})
}

func (a *app) filesGroup(u *ui.Ctx) {
	u.Wrap(func() {
		if u.Button("Copy a picture") {
			a.check("The clipboard", ui.SetClipboardImage(icon(color.NRGBA{0xE4, 0x6F, 0x2F, 255})))
		}
		if u.Button("Paste a picture") {
			img, err := ui.ClipboardImage()
			a.check("The clipboard", err)
			if a.pasted = img; img == nil && err == nil {
				a.say("No picture in the clipboard")
			}
		}
		if u.Button("Show in the file manager") {
			if dir, err := os.Getwd(); err == nil {
				a.check("The file manager", ui.RevealFile(dir))
			}
		}
	})
	if a.pasted != nil {
		u.Size(96, 96).Image(a.pasted)
	}
	if len(a.dropped) == 0 {
		u.Text("Drop files on the window: they can then be dragged out of it.")
		return
	}
	u.Labelf("%d files, first %s", len(a.dropped), filepath.Base(a.dropped[0]))
	if u.Icon(ui.IconUpload).Button("Drag them to another program") {
		u.DragFiles(a.dropped, func(taken bool) {
			a.say("Dragged, taken: %v", taken)
			u.Wake()
		})
	}
}
