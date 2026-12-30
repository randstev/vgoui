package platform

import (
	"errors"
	"image"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var (
	procRegisterHotKey          = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey        = user32.NewProc("UnregisterHotKey")
	procShellExecuteW           = shell32.NewProc("ShellExecuteW")
	procSetThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")
	procEnumDisplayMonitors     = user32.NewProc("EnumDisplayMonitors")
	procGetDpiForMonitor        = shcore.NewProc("GetDpiForMonitor")
)

const (
	c_WM_HOTKEY        = 0x0312
	c_WM_SETTINGCHANGE = 0x001A

	// The events of a notification, in the lParam of the icon's message
	c_NIN_BALLOONHIDE      = 0x0403
	c_NIN_BALLOONTIMEOUT   = 0x0404
	c_NIN_BALLOONUSERCLICK = 0x0405
)

// systemWindow is the hidden window that gets the tray's messages, the
// hotkeys and the news of the settings
func systemWindow() uintptr {
	if trayHwnd == 0 {
		createTrayWindow()
	}
	return trayHwnd
}

// systemMessage handles the messages of systemWindow other than the tray's
func systemMessage(msg uint32, wParam uintptr) bool {
	switch msg {
	case c_WM_HOTKEY:
		if f := hotkeys[int(wParam)]; f != nil {
			f()
		}
		return true
	case c_WM_SETTINGCHANGE, c_WM_SYSCOLORCHANGE, c_WM_THEMECHANGED:
		themeChanged()
	}
	return false
}

func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

func watchSystemTheme() { systemWindow() }

func openURL(target string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	p, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	if ret, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(p)), 0, 0, 1); ret <= 32 {
		return errors.New("platform: can't open " + target)
	}
	return nil
}

func revealFile(path string) error {
	if strings.Contains(path, `"`) {
		return errors.New("platform: bad path")
	}
	cmd := exec.Command("explorer.exe")
	// explorer parses its command line its own way: no escaping of quotes
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	return cmd.Start()
}

// notifyIcon is the tray icon the program's notifications come from when
// it has none of its own; it goes away with the notification
var notifyIcon *trayIcon

func notify(title, text string, onClick func()) error {
	var t *trayIcon
	for _, i := range trayIcons {
		if i != notifyIcon {
			t = i
			break
		}
	}
	if t == nil {
		if notifyIcon == nil {
			ti, err := createTrayIcon()
			if err != nil {
				return err
			}
			notifyIcon = ti.(*trayIcon)
			notifyIcon.SetIcon(appIcon())
		}
		t = notifyIcon
	}
	t.onBalloon = onClick
	err := t.ShowNotification(title, text)
	if t == notifyIcon {
		// The messages of its end may not come: not for ever, a minute
		// after the last notification
		notifyNo++
		shown, no := t, notifyNo
		time.AfterFunc(time.Minute, func() {
			Post(func() {
				if no == notifyNo {
					closeNotifyIcon(shown)
				}
			})
		})
	}
	return err
}

// notifyNo counts the notifications of the icon of their own
var notifyNo int

func closeNotifyIcon(t *trayIcon) {
	if t != nil && t == notifyIcon {
		notifyIcon = nil
		t.Close()
	}
}

// balloonEvent handles what became of a notification
func (t *trayIcon) balloonEvent(event uint32) {
	switch event {
	case c_NIN_BALLOONUSERCLICK:
		if f := t.onBalloon; f != nil {
			t.onBalloon = nil
			f()
		}
		closeNotifyIcon(t)
	case c_NIN_BALLOONTIMEOUT:
		closeNotifyIcon(t)
	}
}

var hotkeys = map[int]func(){}

func registerHotkey(id int, mods KeyModifiers, key Key, f func()) (func(), error) {
	const modAlt, modCtrl, modShift, modWin, noRepeat = 1, 2, 4, 8, 0x4000
	m := uintptr(noRepeat)
	for _, x := range []struct {
		on  bool
		bit uintptr
	}{{mods.Alt, modAlt}, {mods.Ctrl, modCtrl}, {mods.Shift, modShift}, {mods.Cmd, modWin}} {
		if x.on {
			m |= x.bit
		}
	}
	hwnd := systemWindow()
	// the key codes of the library are the virtual keys of Windows
	if ok, _, _ := procRegisterHotKey.Call(hwnd, uintptr(id), m, uintptr(key)); ok == 0 {
		return nil, ErrHotkeyTaken
	}
	hotkeys[id] = f
	return func() {
		procUnregisterHotKey.Call(hwnd, uintptr(id))
		delete(hotkeys, id)
	}, nil
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func setAutostart(name string, on bool, args []string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	line := `"` + exe + `"`
	for _, a := range args {
		line += " " + syscall.EscapeArg(a)
	}
	return k.SetStringValue(name, line)
}

func autostart(name string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(name)
	return err == nil
}

// keepAwake holds for the thread that asks: the UI thread, which lives as
// long as the program
func keepAwake(on bool) error {
	const system, display, continuous = 1, 2, 0x80000000
	flags := uintptr(continuous)
	if on {
		flags |= system | display
	}
	if ret, _, _ := procSetThreadExecutionState.Call(flags); ret == 0 {
		return ErrNotSupported
	}
	return nil
}

var enumMonitors []Screen

var enumMonitorProc = syscall.NewCallback(func(mon, _, _, _ uintptr) uintptr {
	mi := t_MONITORINFO{cbSize: uint32(unsafe.Sizeof(t_MONITORINFO{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return 1
	}
	scale := 1.0
	if procGetDpiForMonitor.Find() == nil {
		var dx, dy uint32
		if hr, _, _ := procGetDpiForMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); hr == 0 {
			scale = dpiScale(uintptr(dx))
		}
	}
	logical := func(r rect) image.Rectangle {
		l := func(v int32) int { return int(float64(v) / scale) }
		return image.Rect(l(r.left), l(r.top), l(r.right), l(r.bottom))
	}
	enumMonitors = append(enumMonitors, Screen{Bounds: logical(mi.rcMonitor), Work: logical(mi.rcWork), Scale: scale, Primary: mi.dwFlags&1 != 0})
	return 1
})

func screens() []Screen {
	enumMonitors = nil
	procEnumDisplayMonitors.Call(0, 0, enumMonitorProc, 0)
	return enumMonitors
}
