package platform

import (
	"context"
	"fmt"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/godbus/dbus/v5"
)

// The theme of the desktop is asked from the settings portal, the rest
// from the desktop's D-Bus services and the X server.

const (
	portalName      = "org.freedesktop.portal.Desktop"
	portalPath      = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	portalSettings  = "org.freedesktop.portal.Settings"
	appearanceGroup = "org.freedesktop.appearance"
)

// desktopBus is the program's connection to the session bus, nil if there
// is none; UI thread
var desktopBus = onceBus()

func onceBus() func() *dbus.Conn {
	var conn *dbus.Conn
	tried := false
	return func() *dbus.Conn {
		if !tried {
			tried = true
			if c, err := dbus.ConnectSessionBus(); err == nil {
				conn = c
				go desktopSignals(c)
			}
		}
		return conn
	}
}

// busTimeout is how long the UI thread waits for an answer of the desktop:
// a service may hang, the windows must not
const busTimeout = 3 * time.Second

// busCall calls a method and waits, but not long
func busCall(obj dbus.BusObject, method string, flags dbus.Flags, args ...any) *dbus.Call {
	ctx, cancel := context.WithTimeout(context.Background(), busTimeout)
	defer cancel()
	return obj.CallWithContext(ctx, method, flags, args...)
}

// desktopSignals hands the signals of the bus to the UI thread
func desktopSignals(conn *dbus.Conn) {
	ch := make(chan *dbus.Signal, 16)
	conn.Signal(ch)
	for s := range ch {
		switch s.Name {
		case portalSettings + ".SettingChanged":
			if len(s.Body) > 0 && s.Body[0] == appearanceGroup {
				Post(themeChanged)
			}
		case notificationsName + ".ActionInvoked":
			if len(s.Body) > 0 {
				if id, ok := s.Body[0].(uint32); ok {
					Post(func() { notificationClicked(id) })
				}
			}
		case notificationsName + ".ActivationToken":
			if len(s.Body) > 1 {
				if token, ok := s.Body[1].(string); ok {
					Post(func() { wlToken(token) })
				}
			}
		case notificationsName + ".NotificationClosed":
			if len(s.Body) > 0 {
				if id, ok := s.Body[0].(uint32); ok {
					Post(func() { delete(notifyClicks, id) })
				}
			}
		}
	}
}

func systemDark() bool {
	dark := false
	RunOnUIThread(func() {
		if conn := desktopBus(); conn != nil {
			var v dbus.Variant
			err := busCall(conn.Object(portalName, portalPath), portalSettings+".Read", 0, appearanceGroup, "color-scheme").Store(&v)
			if err == nil {
				for { // a variant in a variant
					in, ok := v.Value().(dbus.Variant)
					if !ok {
						break
					}
					v = in
				}
				n, _ := v.Value().(uint32)
				dark = n == 1
				return
			}
		}
		dark = strings.Contains(strings.ToLower(os.Getenv("GTK_THEME")), "dark")
	})
	return dark
}

func watchSystemTheme() {
	if conn := desktopBus(); conn != nil {
		_ = conn.AddMatchSignal(dbus.WithMatchInterface(portalSettings), dbus.WithMatchMember("SettingChanged"))
	}
}

func openURL(target string) error {
	if err := checkTarget(target); err != nil {
		return err
	}
	return runTool("xdg-open", target)
}

func revealFile(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	RunOnUIThread(func() {
		err = ErrNotSupported
		if conn := desktopBus(); conn != nil {
			uri := (&url.URL{Scheme: "file", Path: path}).String()
			err = busCall(conn.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1"),
				"org.freedesktop.FileManager1.ShowItems", 0, []string{uri}, "").Err
		}
	})
	if err != nil {
		return runTool("xdg-open", filepath.Dir(path))
	}
	return nil
}

const (
	notificationsName = "org.freedesktop.Notifications"
	notificationsPath = dbus.ObjectPath("/org/freedesktop/Notifications")
)

var (
	notifyClicks  = map[uint32]func(){}
	notifyWatched bool
)

func notificationClicked(id uint32) {
	if f := notifyClicks[id]; f != nil {
		delete(notifyClicks, id)
		f()
	}
}

// notifyMarkup is whether the notifications take the text for markup, as
// HTML: 0 not known yet, 1 yes, -1 no
var notifyMarkup int

// notifyBody is the text of a notification as it is to be given to the
// desktop
func notifyBody(conn *dbus.Conn, text string) string {
	if notifyMarkup == 0 {
		var caps []string
		if busCall(conn.Object(notificationsName, notificationsPath), notificationsName+".GetCapabilities", 0).Store(&caps) != nil {
			return text
		}
		notifyMarkup = -1
		if slices.Contains(caps, "body-markup") {
			notifyMarkup = 1
		}
	}
	if notifyMarkup > 0 {
		return notifyEscaper.Replace(text)
	}
	return text
}

var notifyEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func notify(title, text string, onClick func()) error {
	conn := desktopBus()
	if conn == nil {
		return ErrNotificationsNotSupported
	}
	var actions []string
	if onClick != nil {
		actions = []string{"default", "Open"}
		if !notifyWatched {
			notifyWatched = true
			_ = conn.AddMatchSignal(dbus.WithMatchInterface(notificationsName))
		}
	}
	hints := map[string]dbus.Variant{"image-data": imageHint(appIcon())}
	var id uint32
	err := busCall(conn.Object(notificationsName, notificationsPath), notificationsName+".Notify", 0,
		filepath.Base(os.Args[0]), uint32(0), "", title, notifyBody(conn, text), actions, hints, int32(-1)).Store(&id)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotificationsNotSupported, err)
	}
	if onClick != nil {
		notifyClicks[id] = onClick
	}
	return nil
}

// imageHint is an image as the notifications take it: (iiibiiay) width,
// height, rowstride, has alpha, bits per sample, channels, data
func imageHint(icon *image.RGBA) dbus.Variant {
	icon = fitIcon(icon, 256*256) // they show it small: not megabytes over the bus
	b := icon.Bounds()
	pix := make([]byte, 0, b.Dx()*b.Dy()*4)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		i := icon.PixOffset(b.Min.X, y)
		pix = append(pix, icon.Pix[i:i+b.Dx()*4]...)
	}
	for i := 0; i < len(pix); i += 4 { // theirs are not premultiplied
		if a := int(pix[i+3]); a > 0 && a < 255 {
			for k := range 3 {
				pix[i+k] = uint8(min(255, int(pix[i+k])*255/a))
			}
		}
	}
	return dbus.MakeVariant(struct {
		W, H, Stride   int32
		Alpha          bool
		Bits, Channels int32
		Data           []byte
	}{int32(b.Dx()), int32(b.Dy()), int32(b.Dx() * 4), true, 8, 4, pix})
}

// The hotkeys are grabbed from the root window; the X server tells the
// presses there (see processHotkey).

type grabbedKey struct {
	code int32
	mods uint32
	f    func()
}

var (
	grabbed     = map[int]grabbedKey{}
	xGrabKey    func(display uintptr, keycode int32, modifiers uint32, window uintptr, ownerEvents, pointerMode, keyboardMode int32) int32
	xUngrabKey  func(display uintptr, keycode int32, modifiers uint32, window uintptr) int32
	grabsLoaded bool
)

const (
	xLockMask = 1 << 1
	xMod2Mask = 1 << 4 // Num Lock
	xMod4Mask = 1 << 6 // the Super key
)

// The locks don't change the key: it is grabbed with each of them
var lockMasks = [4]uint32{0, xLockMask, xMod2Mask, xLockMask | xMod2Mask}

func registerHotkey(id int, mods KeyModifiers, key Key, f func()) (func(), error) {
	if onWayland() {
		return nil, ErrNotSupported
	}
	if tryOpenDisplay() != nil {
		return nil, ErrNotSupported
	}
	display := openDisplay()
	if !grabsLoaded {
		lib, err := dlopenFirst("libX11.so.6", "libX11.so")
		if err != nil {
			return nil, ErrNotSupported
		}
		purego.RegisterLibFunc(&xGrabKey, lib, "XGrabKey")
		purego.RegisterLibFunc(&xUngrabKey, lib, "XUngrabKey")
		grabsLoaded = true
	}
	code := int32(0)
	for c, k := range linuxKeyToXgKey {
		if k == key && (code == 0 || int32(c) < code) {
			code = int32(c)
		}
	}
	if code == 0 {
		return nil, ErrNotSupported
	}
	var m uint32
	for _, x := range []struct {
		on  bool
		bit uint32
	}{{mods.Shift, xShiftMask}, {mods.Ctrl, xControlMask}, {mods.Alt, xMod1Mask}, {mods.Cmd, xMod4Mask}} {
		if x.on {
			m |= x.bit
		}
	}
	root := xDefaultRootWindow(display)
	un := func() {
		for _, l := range lockMasks {
			xUngrabKey(display, code, m|l, root)
		}
		xFlush(display)
		delete(grabbed, id)
	}
	ok := trapXErrors(display, func() {
		for _, l := range lockMasks {
			xGrabKey(display, code, m|l, root, xFalse, xGrabModeAsync, xGrabModeAsync)
		}
	})
	if !ok {
		un()
		return nil, ErrHotkeyTaken
	}
	grabbed[id] = grabbedKey{code, m, f}
	return un, nil
}

// processHotkey handles a key press on the root window; whether the event
// was one
func processHotkey(event *xEvent) bool {
	if len(grabbed) == 0 || event.eventType() != xKeyPress && event.eventType() != xKeyRelease {
		return false
	}
	if event.window() != xDefaultRootWindow(xDisplay) {
		return false
	}
	if event.eventType() == xKeyPress {
		e := (*xKeyEvent)(unsafe.Pointer(event))
		state := e.State & (xShiftMask | xControlMask | xMod1Mask | xMod4Mask)
		for _, g := range grabbed {
			if uint32(g.code) == e.Keycode && g.mods == state {
				g.f()
				break
			}
		}
	}
	return true
}

func autostartFile(name string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "autostart", strings.ReplaceAll(name, "/", "_")+".desktop"), nil
}

// desktopEntry is the file that starts the program with the session
func desktopEntry(name, exe string, args []string) string {
	quote := func(s string) string {
		r := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`, "%", "%%", "\n", " ")
		return `"` + r.Replace(s) + `"`
	}
	line := quote(exe)
	for _, a := range args {
		line += " " + quote(a)
	}
	return "[Desktop Entry]\nType=Application\nName=" + strings.ReplaceAll(name, "\n", " ") + "\nExec=" + line + "\nX-GNOME-Autostart-enabled=true\n"
}

func setAutostart(name string, on bool, args []string) error {
	file, err := autostartFile(name)
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(desktopEntry(name, exe, args)), 0o644)
}

func autostart(name string) bool {
	file, err := autostartFile(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(file)
	return err == nil
}

var awakeCookie uint32

func keepAwake(on bool) error {
	conn := desktopBus()
	if conn == nil {
		return ErrNotSupported
	}
	obj := conn.Object("org.freedesktop.ScreenSaver", "/org/freedesktop/ScreenSaver")
	switch {
	case on && awakeCookie == 0:
		return busCall(obj, "org.freedesktop.ScreenSaver.Inhibit", 0, filepath.Base(os.Args[0]), "busy").Store(&awakeCookie)
	case !on && awakeCookie != 0:
		err := busCall(obj, "org.freedesktop.ScreenSaver.UnInhibit", 0, awakeCookie).Err
		awakeCookie = 0
		return err
	}
	return nil
}

func screens() []Screen {
	if onWayland() {
		return wl.screens()
	}
	if tryOpenDisplay() != nil {
		return nil
	}
	display := openDisplay()
	screen := xDefaultScreen(display)
	scale := desktopScale(display)
	logical := func(x, y, w, h int) image.Rectangle {
		l := func(v int) int { return int(float64(v) / scale) }
		return image.Rect(l(x), l(y), l(x+w), l(y+h))
	}
	full := logical(0, 0, int(xDisplayWidth(display, screen)), int(xDisplayHeight(display, screen)))
	work := full
	if x, y, w, h, ok := netWorkAreaX(display, screen); ok {
		work = logical(x, y, w, h)
	}
	if xineramaAvailable && xineramaIsActive(display) != 0 {
		var count int32
		if p := xineramaQueryScreens(display, unsafe.Pointer(&count)); p != nil && count > 0 {
			defer xFree(p)
			var list []Screen
			for i, m := range unsafe.Slice((*xineramaScreenInfo)(p), int(count)) {
				r := logical(int(m.XOrg), int(m.YOrg), int(m.Width), int(m.Height))
				list = append(list, Screen{Bounds: r, Work: r.Intersect(work), Scale: scale, Primary: i == 0})
			}
			return list
		}
	}
	return []Screen{{Bounds: full, Work: work, Scale: scale, Primary: true}}
}
