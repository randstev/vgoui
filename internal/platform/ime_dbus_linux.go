package platform

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/godbus/dbus/v5"
)

// The input methods of Chinese, Japanese, Korean and others are servers,
// IBus or Fcitx 5, talked to by D-Bus. Each key of a window with a text box
// in focus goes to the server first; it answers whether it took the key,
// and sends signals with the text being composed, which the window shows
// where the caret is, and with the text that is ready. The list of
// candidates is a window of the server.
//
// The answer is waited for, so that the keys stay in order, but not for long:
// a server that does not answer is left alone for a while and the keys
// go on without it. VGOUI_IM=none turns all this off, VGOUI_IM=ibus or fcitx tells
// the server; else it is as the variables of the desktop tell.
//
// UI thread only, but for what says otherwise.

const (
	imeAnswerTime = 300 * time.Millisecond // for a key
	imeRestTime   = 10 * time.Second       // of a server that does not answer
	imeRetryTime  = 30 * time.Second       // between the tries to connect

	imeReleaseMask = 1 << 30 // of IBus, in the state of a key
)

// imeServer is a connection to an input method
type imeServer struct {
	fcitx   bool
	wayland bool // the compositor, see wayland_input_linux.go
	// call calls a method of the input context: with wait, returns its
	// answer, else does not wait for it
	call  func(wait time.Duration, method string, args ...any) (bool, error)
	alive func() bool
	close func()

	// Guarded by mu: the signals not handled yet
	mu      sync.Mutex
	path    dbus.ObjectPath // of the input context, "" at first
	signals []*dbus.Signal
}

// ime is the input method of the program: one, for the window that has
// the keyboard
var ime struct {
	server     *imeServer
	connecting bool
	tried      time.Time // when it was connected to the last time
	rest       time.Time // it is left alone until then
	misses     int       // keys without an answer, one after another

	target  *nativeWindow // whose text it composes, nil: none
	preedit string        // what is being composed
	caret   int           // in preedit, bytes
	hidden  bool          // preedit is not to be shown
	keep    bool          // left unfinished it becomes text
	rect    [4]int32      // of the caret, as told to the server
}

// --- the connection -------------------------------------------------------

// imeKinds are the servers to look for, in order
func imeKinds(getenv func(string) string) []string {
	want := getenv("VGOUI_IM")
	if want == "" {
		if getenv("XMODIFIERS") == "@im=none" {
			return nil
		}
		want = getenv("XMODIFIERS") + " " + getenv("GTK_IM_MODULE") + " " + getenv("QT_IM_MODULE")
	}
	switch {
	case want == "none":
		return nil
	case strings.Contains(want, "ibus") && !strings.Contains(want, "fcitx"):
		return []string{"ibus", "fcitx"}
	}
	return []string{"fcitx", "ibus"}
}

// imeConnect looks for a server, off the UI thread
func imeConnect() {
	if ime.connecting || !ime.tried.IsZero() && time.Since(ime.tried) < imeRetryTime {
		return
	}
	kinds := imeKinds(os.Getenv)
	if len(kinds) == 0 {
		return
	}
	ime.connecting = true
	go func() {
		var s *imeServer
		for _, kind := range kinds {
			var err error
			if kind == "fcitx" {
				s, err = openFcitx()
			} else {
				s, err = openIBus()
			}
			if err == nil {
				break
			}
			s = nil
		}
		Post(func() {
			ime.connecting, ime.tried = false, time.Now()
			if s != nil {
				ime.server, ime.misses, ime.rest = s, 0, time.Time{}
				ime.target = nil // it is told anew
				imeSync()
			}
		})
	}()
}

// DeliverSignal keeps a signal for the UI thread. It is called by the
// reader of the connection itself, so the signals sent before the answer to
// a call are here when the call returns.
func (s *imeServer) DeliverSignal(_, _ string, sig *dbus.Signal) {
	s.mu.Lock()
	ok := sig.Path == s.path && s.path != ""
	if ok {
		s.signals = append(s.signals, sig)
	}
	s.mu.Unlock()
	if ok {
		Post(func() { imeDrain(s) })
	}
}

// use makes the input context of the connection the server's
func (s *imeServer) use(conn *dbus.Conn, dest string, path dbus.ObjectPath, iface string) {
	s.mu.Lock()
	s.path = path
	s.mu.Unlock()
	obj := conn.Object(dest, path)
	s.alive = conn.Connected
	s.close = func() { conn.Close() }
	s.call = func(wait time.Duration, method string, args ...any) (bool, error) {
		if wait == 0 {
			return false, obj.Go(iface+"."+method, dbus.FlagNoReplyExpected|dbus.FlagNoAutoStart, nil, args...).Err
		}
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		call := obj.CallWithContext(ctx, iface+"."+method, dbus.FlagNoAutoStart, args...)
		if call.Err != nil {
			return false, call.Err
		}
		var took bool
		err := call.Store(&took)
		return took, err
	}
}

const imeOpenTime = 5 * time.Second

func openFcitx() (*imeServer, error) {
	s := &imeServer{fcitx: true}
	conn, err := dbus.ConnectSessionBus(dbus.WithSignalHandler(s))
	if err != nil {
		return nil, err
	}
	const name, iface = "org.fcitx.Fcitx5", "org.fcitx.Fcitx.InputContext1"
	ctx, cancel := context.WithTimeout(context.Background(), imeOpenTime)
	defer cancel()
	type pair struct{ Key, Value string }
	args := []pair{{"program", filepath.Base(os.Args[0])}, {"display", "x11:"}}
	var path dbus.ObjectPath
	var id []byte
	err = conn.Object(name, "/org/freedesktop/portal/inputmethod").CallWithContext(ctx,
		"org.fcitx.Fcitx.InputMethod1.CreateInputContext", dbus.FlagNoAutoStart, args).Store(&path, &id)
	if err != nil {
		conn.Close()
		return nil, err
	}
	s.use(conn, name, path, iface)
	// The composed text is shown here, and is left as text with the focus
	const preedit, formatted, unfocusCommit = 1 << 1, 1 << 4, 1 << 5
	if _, err = s.call(0, "SetCapability", uint64(preedit|formatted|unfocusCommit)); err != nil {
		conn.Close()
		return nil, err
	}
	return s, nil
}

func openIBus() (*imeServer, error) {
	err := errors.New("platform: no IBus")
	for _, address := range ibusAddresses() {
		s := &imeServer{}
		var conn *dbus.Conn
		if conn, err = dbus.Connect(address, dbus.WithSignalHandler(s)); err != nil {
			continue
		}
		const name, iface = "org.freedesktop.IBus", "org.freedesktop.IBus.InputContext"
		ctx, cancel := context.WithTimeout(context.Background(), imeOpenTime)
		var path dbus.ObjectPath
		err = conn.Object(name, "/org/freedesktop/IBus").CallWithContext(ctx,
			"org.freedesktop.IBus.CreateInputContext", 0, filepath.Base(os.Args[0])).Store(&path)
		cancel()
		if err != nil {
			conn.Close()
			continue
		}
		s.use(conn, name, path, iface)
		// What is being composed is left as text by this side, where the
		// engine wants that: it is told with the text
		conn.Object(name, path).Go("org.freedesktop.DBus.Properties.Set", dbus.FlagNoReplyExpected, nil,
			iface, "ClientCommitPreedit", dbus.MakeVariant(struct{ On bool }{true}))
		const preedit, focus = 1 << 0, 1 << 3
		if _, err = s.call(0, "SetCapabilities", uint32(preedit|focus)); err != nil {
			conn.Close()
			continue
		}
		return s, nil
	}
	return nil, err
}

// ibusAddresses are where the daemon of IBus may listen
func ibusAddresses() []string {
	if a := os.Getenv("IBUS_ADDRESS"); a != "" {
		return []string{a}
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	var id []byte
	for _, name := range []string{"/var/lib/dbus/machine-id", "/etc/machine-id"} {
		if id, err = os.ReadFile(name); err == nil {
			break
		}
	}
	var all []string
	for _, display := range ibusDisplays(os.Getenv("DISPLAY"), os.Getenv("WAYLAND_DISPLAY")) {
		data, err := os.ReadFile(filepath.Join(dir, "ibus", "bus", string(bytes.TrimSpace(id))+"-"+display))
		if err != nil {
			continue
		}
		for line := range strings.Lines(string(data)) {
			if a, ok := strings.CutPrefix(strings.TrimSpace(line), "IBUS_ADDRESS="); ok {
				all = append(all, a)
			}
		}
	}
	return all
}

// ibusDisplays are the displays as the files with the addresses are named
func ibusDisplays(x11, wayland string) []string {
	var all []string
	if wayland != "" {
		all = append(all, "unix-"+filepath.Base(wayland))
	}
	if host, number, ok := strings.Cut(x11, ":"); ok {
		if host == "" {
			host = "unix"
		}
		number, _, _ = strings.Cut(number, ".")
		all = append(all, host+"-"+number)
	}
	return all
}

// --- the focus ------------------------------------------------------------

// imeSyncSoon is imeSync after the callback going on
func imeSyncSoon() {
	if !IsHeadless() {
		Post(imeSync)
	}
}

// imeSync tells the server which window the keys go to
func imeSync() {
	var w *nativeWindow
	for _, c := range openWindows() {
		p := &c.platform
		if p.focused && p.textActive && !p.imeBypass && !p.closed && !c.inputBlocked() {
			w = c
		}
	}
	imeSetTarget(w)
}

func imeSetTarget(w *nativeWindow) {
	s := ime.server
	if s != nil && !s.alive() {
		imeLost()
		s = nil
	}
	if s == nil {
		if w != nil {
			imeConnect()
		}
		return
	}
	old := ime.target
	if old == w {
		return
	}
	if old != nil {
		imeFinish()
		s.call(0, "FocusOut")
	}
	ime.target = w
	if w != nil {
		ime.rect = [4]int32{}
		s.call(0, "FocusIn")
		w.imeTellRect()
	}
}

// imeLost forgets the server; another is looked for when a key comes
func imeLost() {
	imeShow("", 0)
	ime.server.close()
	ime.server, ime.target = nil, nil
}

// imeTellRect tells the server where the caret is, for its windows
func (c *nativeWindow) imeTellRect() {
	if ime.server == nil || ime.target != c || c.platform.closed {
		return
	}
	r := c.platform.textRect
	var x, y int32
	var child uintptr
	if c.platform.wl != nil {
		x, y = int32(c.toPhysical(r[0])), int32(c.toPhysical(r[1]))
		if ime.server.wayland { // logical, by the corner of the window
			to := [4]int32{int32(r[0]), int32(r[1]), int32(r[2]), int32(r[3])}
			if to != ime.rect {
				ime.rect = to
				ime.server.call(0, "SetCursorLocation", to[0], to[1], to[2], to[3])
			}
			return
		}
	} else if xTranslateCoordinates(c.platform.display, c.platform.window, xRootWindow(c.platform.display, c.platform.screen),
		int32(c.toPhysical(r[0])), int32(c.toPhysical(r[1])), unsafe.Pointer(&x), unsafe.Pointer(&y), unsafe.Pointer(&child)) == 0 {
		return
	}
	to := [4]int32{x, y, int32(c.toPhysical(r[2])), int32(c.toPhysical(r[3]))}
	if to == ime.rect {
		return
	}
	ime.rect = to
	method := "SetCursorLocation"
	if ime.server.fcitx {
		method = "SetCursorRect"
	}
	ime.server.call(0, method, to[0], to[1], to[2], to[3])
}

// SetTextInputRect tells where the caret is, for the windows of the input
// method
func (c *nativeWindow) SetTextInputRect(x, y, width, height int) {
	c.platform.textRect = [4]int{x, y, width, height}
	c.imeTellRect()
}

func (c *nativeWindow) SetTextInputActive(active bool) {
	c.platform.textActive = active
	imeSyncSoon()
}

// SetTextInputBypass keeps the keys from the input method though a text
// has the focus: it is a password, or a menu is open
func (c *nativeWindow) SetTextInputBypass(bypass bool) {
	if c.platform.imeBypass != bypass {
		c.platform.imeBypass = bypass
		imeSyncSoon()
	}
}

// FinishComposition ends the composition: where its text is to be kept it
// is typed
func (c *nativeWindow) FinishComposition() {
	if ime.target == c && ime.preedit != "" {
		imeFinish()
		if ime.server != nil {
			ime.server.call(0, "Reset")
		}
	}
}

// --- keys and text --------------------------------------------------------

// imeKey gives a key event to the input method; true if it took it
func imeKey(event *xEvent) bool {
	kind := event.eventType()
	if kind != xKeyPress && kind != xKeyRelease {
		return false
	}
	c := GetNativeWindowByHandle(event.window())
	if c == nil || c.platform.closed || !c.platform.textActive {
		return false
	}
	key := (*xKeyEvent)(unsafe.Pointer(event))
	var buf [32]byte
	var sym uintptr
	xLookupString(unsafe.Pointer(event), unsafe.Pointer(&buf[0]), int32(len(buf)), unsafe.Pointer(&sym), 0)
	return c.imeKeyOf(uint32(sym), key.Keycode, key.State, kind == xKeyRelease, uint32(key.Time))
}

// imeKeyOf is imeKey for a key with what it means, its number and the
// modifiers as X11 has them
func (c *nativeWindow) imeKeyOf(sym, keycode, state uint32, release bool, at uint32) bool {
	if !c.platform.textActive {
		return false
	}
	imeSync()
	s := ime.server
	if s == nil || s.wayland || ime.target != c || time.Now().Before(ime.rest) {
		return false
	}
	if keycode < 8 { // not of a keyboard
		return false
	}
	c.imeTellRect()
	return imeAsk(s, sym, keycode, state, release, at)
}

// imeAsk asks the server about a key, and does what it sent before its
// answer
func imeAsk(s *imeServer, sym, keycode, state uint32, release bool, at uint32) bool {
	var took bool
	var err error
	if s.fcitx {
		took, err = s.call(imeAnswerTime, "ProcessKeyEvent", sym, keycode, state, release, at)
	} else {
		if release {
			state |= imeReleaseMask
		}
		took, err = s.call(imeAnswerTime, "ProcessKeyEvent", sym, keycode-8, state)
	}
	imeDrain(s)
	switch {
	case err == nil:
		ime.misses = 0
	case !s.alive() || !errors.Is(err, context.DeadlineExceeded):
		imeLost() // it is gone, or was started anew
	default:
		// the key is typed without it: not again when it wakes up
		s.call(0, "Reset")
		if ime.misses++; ime.misses >= 2 {
			ime.misses, ime.rest = 0, time.Now().Add(imeRestTime)
			imeShow("", 0)
		}
	}
	return took && err == nil
}

// imeDrain does what the signals tell
func imeDrain(s *imeServer) {
	for s == ime.server {
		s.mu.Lock()
		if len(s.signals) == 0 {
			s.mu.Unlock()
			return
		}
		sig := s.signals[0]
		s.signals = s.signals[1:]
		s.mu.Unlock()
		if !time.Now().Before(ime.rest) { // else of keys typed without it
			imeSignal(sig)
		}
	}
}

func imeSignal(sig *dbus.Signal) {
	arg := func(k int) any {
		if k < len(sig.Body) {
			return sig.Body[k]
		}
		return nil
	}
	num := func(k int) uint32 { n, _ := arg(k).(uint32); return n }
	switch sig.Name[strings.LastIndexByte(sig.Name, '.')+1:] {

	// IBus
	case "CommitText":
		imeType(ibusText(arg(0)))
	case "UpdatePreeditText", "UpdatePreeditTextWithMode":
		text := ibusText(arg(0))
		visible, _ := arg(2).(bool)
		ime.keep = num(3) == 1 // IBUS_ENGINE_PREEDIT_COMMIT
		ime.hidden = !visible
		imeShow(text, runeOffset(text, int(num(1))))
	case "HidePreeditText":
		ime.hidden = true
		imeShow(ime.preedit, ime.caret)
	case "ShowPreeditText":
		ime.hidden = false
		imeShow(ime.preedit, ime.caret)
	case "ForwardKeyEvent":
		imeForward(num(0), num(1)+8, num(2)&^imeReleaseMask, num(2)&imeReleaseMask != 0)

	// Fcitx
	case "CommitString":
		text, _ := arg(0).(string)
		imeType(text)
	case "UpdateFormattedPreedit":
		text := fcitxText(arg(0))
		caret, _ := arg(1).(int32)
		if caret < 0 || int(caret) > len(text) {
			caret = int32(len(text))
		}
		ime.keep, ime.hidden = true, false
		imeShow(text, int(caret))
	case "ForwardKey":
		release, _ := arg(2).(bool)
		imeForward(num(0), 0, num(1), release)
	}
}

// ibusText is the text of a serialized IBusText: (sa{sv}sv), the name of
// the type, what is attached, the text and its looks
func ibusText(v any) string {
	if w, ok := v.(dbus.Variant); ok {
		v = w.Value()
	}
	if f, ok := v.([]any); ok && len(f) >= 3 && f[0] == "IBusText" {
		s, _ := f[2].(string)
		return s
	}
	return ""
}

// fcitxText is the text of a(si), pieces with their looks
func fcitxText(v any) string {
	var b strings.Builder
	pieces, _ := v.([][]any)
	for _, p := range pieces {
		if len(p) > 0 {
			s, _ := p[0].(string)
			b.WriteString(s)
		}
	}
	return b.String()
}

// runeOffset is the byte the rune k of the text starts at
func runeOffset(s string, k int) int {
	for i := range s {
		if k == 0 {
			return i
		}
		k--
	}
	return len(s)
}

// imeShow shows what is being composed
func imeShow(text string, caret int) {
	if !utf8.ValidString(text) {
		text, caret = strings.ToValidUTF8(text, ""), 0
	}
	ime.preedit, ime.caret = text, caret
	c := ime.target
	if c == nil || c.platform.closed || c.onCompose == nil {
		return
	}
	if ime.hidden || text == "" {
		c.onCompose("", 0)
	} else {
		c.onCompose(text, caret)
	}
}

// imeType types the text that is ready
func imeType(text string) {
	c := ime.target
	for _, r := range text {
		if c == nil || c.platform.closed || c.onChar == nil || !c.platform.textActive {
			return
		}
		if r > 0 && r != 127 && r != utf8.RuneError {
			c.onChar(r)
		}
	}
}

// imeFinish ends the composition on this side
func imeFinish() {
	text := ime.preedit
	if ime.hidden || !ime.keep {
		text = ""
	}
	ime.hidden = false
	imeShow("", 0)
	imeType(text)
}

// imeForward presses a key the server gives back
func imeForward(sym, keycode, state uint32, release bool) {
	c := ime.target
	if c == nil || c.platform.closed {
		return
	}
	if c.platform.wl != nil {
		if keycode > 8 {
			c.wlKey(keycode, state, !release)
		}
		return
	}
	if keycode <= 8 {
		if keycode = uint32(xKeysymToKeycode(c.platform.display, uintptr(sym))); keycode == 0 {
			return
		}
	}
	var event xEvent
	k := (*xKeyEvent)(unsafe.Pointer(&event))
	k.Type = xKeyPress
	if release {
		k.Type = xKeyRelease
	}
	k.Display, k.Window = c.platform.display, c.platform.window
	k.Root = xRootWindow(c.platform.display, c.platform.screen)
	k.State, k.Keycode, k.SameScreen = state&0xFFFF, keycode, 1
	c.processEvent(&event)
}
