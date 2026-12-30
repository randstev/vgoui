package platform

import (
	"fmt"
	"html"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func systemDark() bool {
	dark := false
	runOnMainSync(func() {
		withAutoreleasePool(func() {
			defaults := objc.ID(objc.GetClass("NSUserDefaults")).Send(objc.RegisterName("standardUserDefaults"))
			v := defaults.Send(objc.RegisterName("stringForKey:"), goStringToNS("AppleInterfaceStyle"))
			dark = v != 0 && nsStringToGo(v) == "Dark"
		})
	})
	return dark
}

// watchSystemTheme observes the notification the system sends to all the
// programs when the appearance changes
func watchSystemTheme() {
	sel := objc.RegisterName("xgThemeChanged:")
	class, err := objc.RegisterClass("XGThemeObserver", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		// the setting is written a little after the notification
		{Cmd: sel, Fn: func(objc.ID, objc.SEL, objc.ID) { dispatchAsyncMain(themeChanged) }},
	})
	if err != nil {
		return
	}
	withAutoreleasePool(func() {
		observer := objc.ID(class).Send(selAlloc).Send(selInit)
		center := objc.ID(objc.GetClass("NSDistributedNotificationCenter")).Send(objc.RegisterName("defaultCenter"))
		center.Send(objc.RegisterName("addObserver:selector:name:object:"), observer, sel,
			goStringToNS("AppleInterfaceThemeChangedNotification"), objc.ID(0))
	})
}

func openURL(target string) error {
	if err := checkTarget(target); err != nil {
		return err
	}
	return runTool("/usr/bin/open", target)
}

func revealFile(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	return runTool("/usr/bin/open", "-R", path)
}

// notify: the system takes notifications from signed application bundles
// only; a plain program shows them through osascript, which the click
// doesn't come back from
func notify(title, text string, _ func()) error {
	quote := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	return runTool("/usr/bin/osascript", "-e", "display notification "+quote(text)+" with title "+quote(title))
}

// The hotkeys are Carbon's: the only ones that need no permission from the
// user.

var (
	carbonOnce             sync.Once
	carbonErr              error
	registerEventHotKey    func(code, mods uint32, id uint64, target uintptr, options uint32, ref unsafe.Pointer) int32
	unregisterEventHotKey  func(ref uintptr) int32
	getEventParameter      func(event uintptr, name, typ uint32, actual uintptr, size uintptr, outSize uintptr, data unsafe.Pointer) int32
	carbonHotkeys          = map[int]func(){}
	installEventHandler    func(target, handler uintptr, n uintptr, types unsafe.Pointer, user uintptr, ref uintptr) int32
	getApplicationEvTarget func() uintptr
)

func fourCC(s string) uint32 {
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}

func loadCarbon() {
	lib, err := purego.Dlopen("/System/Library/Frameworks/Carbon.framework/Carbon", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		carbonErr = err
		return
	}
	purego.RegisterLibFunc(&registerEventHotKey, lib, "RegisterEventHotKey")
	purego.RegisterLibFunc(&unregisterEventHotKey, lib, "UnregisterEventHotKey")
	purego.RegisterLibFunc(&getEventParameter, lib, "GetEventParameter")
	purego.RegisterLibFunc(&installEventHandler, lib, "InstallEventHandler")
	purego.RegisterLibFunc(&getApplicationEvTarget, lib, "GetApplicationEventTarget")
	handler := purego.NewCallback(func(next, event, user uintptr) uintptr {
		var id [2]uint32 // EventHotKeyID: the signature, the id
		if getEventParameter(event, fourCC("----"), fourCC("hkid"), 0, 8, 0, unsafe.Pointer(&id)) == 0 {
			if f := carbonHotkeys[int(id[1])]; f != nil {
				f()
			}
		}
		return 0
	})
	pressed := [2]uint32{fourCC("keyb"), 5} // kEventClassKeyboard, kEventHotKeyPressed
	if installEventHandler(getApplicationEvTarget(), handler, 1, unsafe.Pointer(&pressed), 0, 0) != 0 {
		carbonErr = ErrNotSupported
	}
}

func registerHotkey(id int, mods KeyModifiers, key Key, f func()) (func(), error) {
	carbonOnce.Do(loadCarbon)
	if carbonErr != nil {
		return nil, ErrNotSupported
	}
	code := -1
	for c, k := range macToPCScanCode {
		if k == key && (code < 0 || c < code) { // Enter, not the one of the number pad
			code = c
		}
	}
	if key == KeyGrave {
		code = 0x32 // of most keyboards, not 0x0A by the left Shift of European ones
	}
	if code < 0 || code > 0x7F {
		return nil, ErrNotSupported
	}
	const cmdKey, shiftKey, optionKey, controlKey = 1 << 8, 1 << 9, 1 << 11, 1 << 12
	var m uint32
	for _, x := range []struct {
		on  bool
		bit uint32
	}{{mods.Cmd, cmdKey}, {mods.Shift, shiftKey}, {mods.Alt, optionKey}, {mods.Ctrl, controlKey}} {
		if x.on {
			m |= x.bit
		}
	}
	var ref uintptr
	// EventHotKeyID is passed by value: two 32-bit fields in one register
	idValue := uint64(fourCC("vgui")) | uint64(uint32(id))<<32
	if registerEventHotKey(uint32(code), m, idValue, getApplicationEvTarget(), 0, unsafe.Pointer(&ref)) != 0 {
		return nil, ErrHotkeyTaken
	}
	carbonHotkeys[id] = f
	return func() {
		unregisterEventHotKey(ref)
		delete(carbonHotkeys, id)
	}, nil
}

func autostartFile(name string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", strings.ReplaceAll(name, "/", "_")+".plist"), nil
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
	var list strings.Builder
	for _, a := range append([]string{exe}, args...) {
		fmt.Fprintf(&list, "\t\t<string>%s</string>\n", html.EscapeString(a))
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + html.EscapeString(name) + `</string>
	<key>ProgramArguments</key>
	<array>
` + list.String() + `	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(plist), 0o644)
}

func autostart(name string) bool {
	file, err := autostartFile(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(file)
	return err == nil
}

var caffeinate *exec.Cmd

// keepAwake runs caffeinate, which ends with the program
func keepAwake(on bool) error {
	switch {
	case on && caffeinate == nil:
		cmd := exec.Command("/usr/bin/caffeinate", "-di", "-w", strconv.Itoa(os.Getpid()))
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		caffeinate = cmd
	case !on && caffeinate != nil:
		caffeinate.Process.Kill()
		caffeinate = nil
	}
	return nil
}

func screens() []Screen {
	var list []Screen
	all := objc.ID(clsNSScreen).Send(selScreens)
	for i := 0; i < objc.Send[int](all, selCount); i++ {
		s := objc.Send[objc.ID](all, selObjectAtIndex, i)
		box := func(r nsRect) image.Rectangle {
			x, y := int(r.Origin.X), int(cocoaToTopDownY(r.Origin.Y+r.Size.Height))
			return image.Rect(x, y, x+int(r.Size.Width), y+int(r.Size.Height))
		}
		list = append(list, Screen{
			Bounds:  box(objc.Send[nsRect](s, selFrame)),
			Work:    box(objc.Send[nsRect](s, selVisibleFrame)),
			Scale:   objc.Send[float64](s, objc.RegisterName("backingScaleFactor")),
			Primary: i == 0,
		})
	}
	return list
}
