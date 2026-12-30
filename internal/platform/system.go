package platform

import (
	"errors"
	"image"
	"sync"
)

// What the desktop gives a program besides windows: its theme, the browser,
// notifications, keys pressed in other programs, the start with the session.
// Each has a system_<os>.go half; the headless mode keeps what was asked
// for the tests.

// ErrNotSupported is returned where the system has no such thing
var ErrNotSupported = errors.New("platform: not supported on this system")

// ErrHotkeyTaken is returned by RegisterHotkey when another program has the key
var ErrHotkeyTaken = errors.New("platform: the hotkey is taken")

// Screen is a monitor; the sizes are logical pixels of its scale
type Screen struct {
	Bounds, Work image.Rectangle // Work: without the taskbar, the dock
	Scale        float64
	Primary      bool
}

// HeadlessSystem is what the headless mode was asked, for the tests
type HeadlessSystem struct {
	Dark          bool
	HighContrast  *HighContrast
	Opened        []string // OpenURL
	Revealed      []string
	Notifications [][2]string
	Awake         bool
	Placeless     bool // nobody tells where the windows are, as with Wayland
	Autostart     map[string][]string
	Files         [][]string // what the next file dialogs answer; none: cancelled
	hotkeys       map[int]headlessHotkey
	notifyClick   func()
	trays         []*headlessTray
}

type headlessHotkey struct {
	mods KeyModifiers
	key  Key
	f    func()
}

// Headless is the state of the headless desktop
var Headless = HeadlessSystem{Autostart: map[string][]string{}, hotkeys: map[int]headlessHotkey{}}

// PressHotkey presses a key as if in another program; whether it was registered
func (h *HeadlessSystem) PressHotkey(mods KeyModifiers, key Key) bool {
	for _, k := range h.hotkeys {
		if k.mods == mods && k.key == key {
			k.f()
			return true
		}
	}
	return false
}

func (h *HeadlessSystem) nextFiles() []string {
	if len(h.Files) == 0 {
		return nil
	}
	files := h.Files[0]
	h.Files = h.Files[1:]
	return files
}

func (h *HeadlessSystem) nextFile() string {
	if files := h.nextFiles(); len(files) > 0 {
		return files[0]
	}
	return ""
}

// ClickNotification clicks the last notification
func (h *HeadlessSystem) ClickNotification() {
	if h.notifyClick != nil {
		h.notifyClick()
	}
}

// SetDark changes the theme of the desktop
func (h *HeadlessSystem) SetDark(dark bool) {
	h.Dark = dark
	themeChanged()
}

var (
	themeMu        sync.Mutex
	themeWatchers  = map[int]func(){}
	themeNext      int
	themeWatchOnce sync.Once
)

// SystemDark tells whether the desktop's theme is dark
func SystemDark() bool {
	if IsHeadless() {
		return Headless.Dark
	}
	return systemDark()
}

// OnSystemTheme has f called on the UI thread when the desktop's theme may
// have changed, until stop is called
func OnSystemTheme(f func()) (stop func()) {
	themeMu.Lock()
	themeNext++
	id := themeNext
	themeWatchers[id] = f
	themeMu.Unlock()
	if !IsHeadless() {
		themeWatchOnce.Do(func() { RunOnUIThread(watchSystemTheme) })
	}
	return func() {
		themeMu.Lock()
		delete(themeWatchers, id)
		themeMu.Unlock()
	}
}

// themeChanged tells the watchers; UI thread
func themeChanged() {
	themeMu.Lock()
	fs := make([]func(), 0, len(themeWatchers))
	for _, f := range themeWatchers {
		fs = append(fs, f)
	}
	themeMu.Unlock()
	for _, f := range fs {
		f()
	}
}

// OpenURL opens an address or a file in the program the user has for it
func OpenURL(target string) error {
	if IsHeadless() {
		Headless.Opened = append(Headless.Opened, target)
		return nil
	}
	return openURL(target)
}

// RevealFile shows the file in the system's file manager
func RevealFile(path string) error {
	if IsHeadless() {
		Headless.Revealed = append(Headless.Revealed, path)
		return nil
	}
	return revealFile(path)
}

// Notify shows a notification of the system; onClick (may be nil) is called
// on the UI thread when the user clicks it, where the system tells that
func Notify(title, text string, onClick func()) error {
	if IsHeadless() {
		Headless.Notifications = append(Headless.Notifications, [2]string{title, text})
		Headless.notifyClick = onClick
		return nil
	}
	var err error
	RunOnUIThread(func() { err = notify(title, text, onClick) })
	return err
}

var hotkeyNext int // UI thread

// RegisterHotkey has f called on the UI thread when the key is pressed with
// the modifiers, in any program, until stop is called
func RegisterHotkey(mods KeyModifiers, key Key, f func()) (stop func(), err error) {
	RunOnUIThread(func() {
		hotkeyNext++
		id := hotkeyNext
		if IsHeadless() {
			Headless.hotkeys[id] = headlessHotkey{mods, key, f}
			stop = func() { delete(Headless.hotkeys, id) }
			return
		}
		var un func()
		if un, err = registerHotkey(id, mods, key, f); err == nil {
			stop = func() { RunOnUIThread(un) }
		}
	})
	return stop, err
}

// SetAutostart starts the program with the user's session, with the
// arguments, or no more; name tells it from the other programs
func SetAutostart(name string, on bool, args ...string) error {
	if IsHeadless() {
		delete(Headless.Autostart, name)
		if on {
			Headless.Autostart[name] = args
		}
		return nil
	}
	return setAutostart(name, on, args)
}

// Autostart tells whether the program starts with the session
func Autostart(name string) bool {
	if IsHeadless() {
		_, ok := Headless.Autostart[name]
		return ok
	}
	return autostart(name)
}

// KeepAwake keeps the computer and its screen from sleeping
func KeepAwake(on bool) error {
	if IsHeadless() {
		Headless.Awake = on
		return nil
	}
	var err error
	RunOnUIThread(func() { err = keepAwake(on) })
	return err
}

// Screens returns the monitors, the primary one first
func Screens() []Screen {
	if IsHeadless() {
		r := image.Rect(0, 0, headlessScreenW, headlessScreenH)
		return []Screen{{Bounds: r, Work: r, Scale: headlessScale, Primary: true}}
	}
	var list []Screen
	RunOnUIThread(func() { list = screens() })
	for i := range list {
		if list[i].Primary {
			list[0], list[i] = list[i], list[0]
		}
	}
	return list
}
