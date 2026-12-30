package platform

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/godbus/dbus/v5"
)

// The screen readers of Linux (Orca) and the tools of automatic tests ask
// a program by AT-SPI: over a bus of D-Bus of its own the program
// answers about its objects, the things in its windows, and tells what
// changes. An object is a path with the window and the id of the thing.
//
// Nothing of this runs until the desktop says that somebody listens
// (org.a11y.Status). VGOUI_ACCESS=1 runs it always, VGOUI_ACCESS=0 never.
//
// What asks comes in goroutines of the connection, and is answered on
// the UI thread; all here is of that thread, but for what says otherwise.

const (
	atspiPath   = "/org/a11y/atspi/accessible/"
	atspiRoot   = dbus.ObjectPath(atspiPath + "root")
	atspiNull   = dbus.ObjectPath("/org/a11y/atspi/null")
	atspiCache  = dbus.ObjectPath("/org/a11y/atspi/cache")
	atspiPrefix = "org.a11y.atspi."

	atspiAnswerTime = 3 * time.Second // of the UI thread
	atspiMaxEvents  = 200             // of one change of the tree
)

// atspiRef is an object of some program
type atspiRef struct {
	Name string
	Path dbus.ObjectPath
}

// atspiCached is an object as Cache.GetItems tells it
type atspiCached struct {
	Object, App, Parent atspiRef
	Index, Count        int32
	Interfaces          []string
	Name                string
	Role                uint32
	Description         string
	States              []uint32
}

// atspiApp is the program on the bus of AT-SPI
type atspiApp struct {
	conn   *dbus.Conn
	name   string // on the bus
	parent atspiRef
	id     int32

	windows []*nativeWindow // those told of
	active  *nativeWindow
	focus   atspiKey
	kids    map[*nativeWindow]map[uint64][]uint64
	text    string // of what has the focus, as told
}

type atspiKey struct {
	win *nativeWindow
	id  uint64
}

// atspi is the connection there is
var atspi struct {
	started bool
	wanted  bool
	app     *atspiApp
}

// --- the connection -------------------------------------------------------

// atspiStart begins to watch whether anybody listens
func atspiStart() {
	if atspi.started || IsHeadless() {
		return
	}
	atspi.started = true
	if os.Getenv("VGOUI_ACCESS") != "0" {
		go atspiWatch()
	}
}

// atspiWatch runs in a goroutine of its own
func atspiWatch() {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	const (
		name   = "org.a11y.Bus"
		status = "org.a11y.Status"
		props  = "org.freedesktop.DBus.Properties"
	)
	ch := make(chan *dbus.Signal, 16)
	bus.Signal(ch)
	// The service may start after the program, with somebody listening at once
	if bus.AddMatchSignal(dbus.WithMatchObjectPath("/org/a11y/bus"), dbus.WithMatchInterface(props)) != nil ||
		bus.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"),
			dbus.WithMatchArg(0, name)) != nil {
		bus.Close()
		return
	}
	obj := bus.Object(name, "/org/a11y/bus")
	wanted := func() bool {
		if os.Getenv("VGOUI_ACCESS") == "1" {
			return true
		}
		for _, p := range []string{"IsEnabled", "ScreenReaderEnabled"} {
			var v dbus.Variant
			if obj.Call(props+".Get", dbus.FlagNoAutoStart, status, p).Store(&v) == nil && v.Value() == true {
				return true
			}
		}
		return false
	}
	var app *atspiApp
	look := func() {
		on := wanted()
		if on && (app == nil || !app.conn.Connected()) {
			var address string
			if obj.Call("org.a11y.Bus.GetAddress", 0).Store(&address) == nil {
				app, _ = atspiConnect(address)
			}
		}
		a := app
		Post(func() {
			if atspi.app != a && a != nil {
				atspi.app = a
			}
			atspi.wanted = on
			atspiSync()
		})
	}
	look()
	for s := range ch {
		if s.Path == "/org/a11y/bus" || s.Name == "org.freedesktop.DBus.NameOwnerChanged" {
			look()
		}
	}
}

// atspiConnect makes the program known; in the goroutine of atspiWatch
func atspiConnect(address string) (*atspiApp, error) {
	a := &atspiApp{kids: map[*nativeWindow]map[uint64][]uint64{}}
	conn, err := dbus.Connect(address, dbus.WithHandler(a))
	if err != nil {
		return nil, err
	}
	a.conn, a.name = conn, conn.Names()[0]
	err = conn.Object(atspiPrefix+"Registry", atspiRoot).
		Call(atspiPrefix+"Socket.Embed", 0, atspiRef{a.name, atspiRoot}).Store(&a.parent)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return a, nil
}

// AccessWanted tells whether a screen reader or the like listens
func (c *nativeWindow) AccessWanted() bool {
	return atspi.wanted && atspi.app != nil && atspi.app.conn.Connected()
}

// LookupObject and the rest up to Call are the calls of the bus; they come
// in goroutines
func (a *atspiApp) LookupObject(path dbus.ObjectPath) (dbus.ServerObject, bool) {
	return atspiObject{a, path}, strings.HasPrefix(string(path), atspiPath) || path == atspiCache
}

type atspiObject struct {
	app  *atspiApp
	path dbus.ObjectPath
}

func (o atspiObject) LookupInterface(name string) (dbus.Interface, bool) {
	return atspiInterface{o, name}, true
}

type atspiInterface struct {
	atspiObject
	iface string
}

func (i atspiInterface) LookupMethod(name string) (dbus.Method, bool) {
	return atspiMethod{i, name}, true
}

type atspiMethod struct {
	atspiInterface
	method string
}

func (m atspiMethod) NumArguments() int     { return 0 }
func (m atspiMethod) NumReturns() int       { return 0 }
func (m atspiMethod) ArgumentValue(int) any { return nil }
func (m atspiMethod) ReturnValue(int) any   { return nil }

func (m atspiMethod) DecodeArguments(_ *dbus.Conn, _ string, _ *dbus.Message, args []any) ([]any, error) {
	return args, nil
}

var errAtspiSlow = errors.New("the program does not answer")

func (m atspiMethod) Call(args ...any) ([]any, error) {
	type answer struct {
		ret []any
		err error
	}
	ch := make(chan answer, 1)
	Post(func() {
		ret, err := m.app.answer(m.path, m.iface, m.method, args)
		ch <- answer{ret, err}
	})
	select {
	case r := <-ch:
		return r.ret, r.err
	case <-time.After(atspiAnswerTime):
		return nil, errAtspiSlow
	}
}

// --- the objects ----------------------------------------------------------

func (a *atspiApp) ref(w *nativeWindow, id uint64) atspiRef {
	if w == nil {
		return atspiRef{a.name, atspiRoot}
	}
	return atspiRef{a.name, atspiPathOf(uintptr(w.platform.window), id)}
}

func atspiPathOf(window uintptr, id uint64) dbus.ObjectPath {
	return dbus.ObjectPath(fmt.Sprintf("%sw%x_%x", atspiPath, window, id))
}

func atspiParse(path dbus.ObjectPath) (window uintptr, id uint64, ok bool) {
	s, ok := strings.CutPrefix(string(path), atspiPath+"w")
	if !ok {
		return 0, 0, false
	}
	win, node, _ := strings.Cut(s, "_")
	v, err := strconv.ParseUint(win, 16, 64)
	id, err2 := strconv.ParseUint(node, 16, 64)
	return uintptr(v), id, err == nil && err2 == nil
}

var atspiNone = atspiRef{"", atspiNull}

// atspiWindows are the windows to tell of
func atspiWindows() []*nativeWindow {
	var all []*nativeWindow
	for _, w := range openWindows() {
		if p := &w.platform; p.shown && !p.closed && w.access != nil && atomic.LoadInt32(&p.closeRequested) == 0 {
			all = append(all, w)
		}
	}
	slices.SortFunc(all, func(x, y *nativeWindow) int { return cmp.Compare(x.platform.window, y.platform.window) })
	return all
}

// atspiThing is an object looked up: the program (no window) or a thing in
// a window
type atspiThing struct {
	app *atspiApp
	win *nativeWindow
	id  uint64
	n   AccessNode
}

// answer answers a call
func (a *atspiApp) answer(path dbus.ObjectPath, iface, method string, args []any) ([]any, error) {
	if path == atspiCache {
		if method != "GetItems" {
			return nil, dbus.MakeUnknownMethodError(method)
		}
		return []any{[]atspiCached{}}, nil // all is to be asked for
	}
	t, ok := a.thing(path)
	if !ok {
		return nil, dbus.MakeNoObjectError(path)
	}
	ret, ok := t.answer(iface, method, args)
	if !ok {
		return nil, dbus.MakeUnknownMethodError(method)
	}
	return ret, nil
}

// thing looks an object up
func (a *atspiApp) thing(path dbus.ObjectPath) (t atspiThing, ok bool) {
	t = atspiThing{app: a}
	if path != atspiRoot {
		window, id, ok := atspiParse(path)
		if !ok {
			return t, false
		}
		w := GetNativeWindowByHandle(window)
		if w == nil || w.platform.closed || w.access == nil {
			return t, false
		}
		n, ok := w.access.AccessNode(id)
		if !ok {
			return t, false
		}
		t.win, t.id, t.n = w, id, n
	}
	return t, true
}

// answer answers a call; false: there is no such method
func (t *atspiThing) answer(iface, method string, args []any) ([]any, bool) {
	x := atspiArgs(args)
	switch iface {
	case "org.freedesktop.DBus.Properties":
		of := strings.TrimPrefix(x.str(0), atspiPrefix)
		switch method {
		case "Get":
			v, ok := t.property(of, x.str(1))
			return []any{dbus.MakeVariant(v)}, ok
		case "GetAll":
			all := map[string]dbus.Variant{}
			for _, name := range atspiProperties[of] {
				if v, ok := t.property(of, name); ok {
					all[name] = dbus.MakeVariant(v)
				}
			}
			return []any{all}, true
		case "Set":
			return nil, t.setProperty(of, x.str(1), x.at(2))
		}
		return nil, false
	case "org.freedesktop.DBus.Introspectable":
		return []any{"<node/>"}, method == "Introspect"
	}
	switch of := strings.TrimPrefix(iface, atspiPrefix); {
	case of == "Accessible":
		return t.accessible(method, x)
	case t.win == nil:
		if of == "Application" && method == "GetLocale" {
			return []any{os.Getenv("LANG")}, true
		}
	case !slices.Contains(t.interfaces(), iface):
	case of == "Component":
		return t.component(method, x)
	case of == "Action":
		return t.action(method, x)
	case of == "Text":
		return t.text(method, x)
	case of == "EditableText":
		return t.editableText(method, x)
	case of == "Selection":
		return t.selection(method, x)
	}
	return nil, false
}

// atspiArgs are the arguments of a call, of any types
type atspiArgs []any

func (x atspiArgs) at(k int) any {
	if k < len(x) {
		return x[k]
	}
	return nil
}

func (x atspiArgs) str(k int) string { s, _ := x.at(k).(string); return s }

func (x atspiArgs) num(k int) int {
	switch v := x.at(k).(type) {
	case int32:
		return int(v)
	case uint32:
		return int(v)
	}
	return 0
}

var atspiProperties = map[string][]string{
	"Accessible":  {"Name", "Description", "Parent", "ChildCount", "Locale", "AccessibleId", "HelpText"},
	"Application": {"ToolkitName", "Version", "ToolkitVersion", "AtspiVersion", "Id"},
	"Action":      {"NActions"},
	"Value":       {"MinimumValue", "MaximumValue", "MinimumIncrement", "CurrentValue", "Text"},
	"Text":        {"CharacterCount", "CaretOffset"},
	"Selection":   {"NSelectedChildren"},
}

func (t *atspiThing) property(iface, name string) (any, bool) {
	switch iface + "." + name {
	case "Accessible.Name":
		if t.win == nil {
			return filepath.Base(os.Args[0]), true
		}
		return t.n.Name, true
	case "Accessible.Description", "Accessible.HelpText":
		s := t.n.Help
		if t.n.HasValue && !t.hasText() && !t.n.Range && t.n.Value != "" {
			s = strings.TrimSpace(s + " " + t.n.Value)
		}
		return s, true
	case "Accessible.Parent":
		return t.parent(), true
	case "Accessible.ChildCount":
		return int32(len(t.children())), true
	case "Accessible.Locale":
		return os.Getenv("LANG"), true
	case "Accessible.AccessibleId":
		return "", true
	}
	if t.win == nil {
		switch iface + "." + name {
		case "Application.ToolkitName":
			return "vgoui", true
		case "Application.Version", "Application.ToolkitVersion":
			return "1.0", true
		case "Application.AtspiVersion":
			return "2.1", true
		case "Application.Id":
			return t.app.id, true
		}
		return int32(0), false
	}
	switch iface + "." + name {
	case "Action.NActions":
		return int32(len(t.actions())), true
	case "Value.MinimumValue":
		return t.n.Min, t.n.Range
	case "Value.MaximumValue":
		return t.n.Max, t.n.Range
	case "Value.MinimumIncrement":
		return 0.0, t.n.Range
	case "Value.CurrentValue":
		return t.n.Num, t.n.Range
	case "Value.Text":
		return t.n.Value, t.n.Range
	case "Text.CharacterCount":
		return int32(len([]rune(t.n.Value))), t.hasText()
	case "Text.CaretOffset":
		return int32(t.n.runeAt(t.n.Caret)), t.hasText()
	case "Selection.NSelectedChildren":
		return int32(len(t.selected())), true
	}
	return int32(0), false
}

func (t *atspiThing) setProperty(iface, name string, v any) bool {
	if w, ok := v.(dbus.Variant); ok {
		v = w.Value()
	}
	switch iface + "." + name {
	case "Application.Id":
		t.app.id, _ = v.(int32)
		return t.win == nil
	case "Value.CurrentValue":
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || !t.n.Editable {
			return false
		}
		return t.do(AccessSetValue, strconv.FormatFloat(f, 'g', -1, 64))
	}
	return false
}

// do does the action after the caller has its answer: a press may open a
// dialog that waits
func (t *atspiThing) do(a AccessAction, text string) bool {
	if t.win == nil || t.n.Disabled && a != AccessScrollTo {
		return false
	}
	win, id := t.win, t.id
	Post(func() {
		if !win.platform.closed && !win.inputBlocked() && win.access != nil {
			win.access.AccessDo(id, a, text)
		}
	})
	return true
}

func (t *atspiThing) parent() atspiRef {
	switch {
	case t.win == nil:
		return t.app.parent
	case t.id == 0:
		return t.app.ref(nil, 0)
	}
	return t.app.ref(t.win, t.win.access.AccessParent(t.id))
}

func (t *atspiThing) children() []atspiRef {
	var all []atspiRef
	if t.win == nil {
		for _, w := range atspiWindows() {
			all = append(all, t.app.ref(w, 0))
		}
		return all
	}
	for _, id := range t.win.access.AccessChildren(t.id) {
		all = append(all, t.app.ref(t.win, id))
	}
	return all
}

func (t *atspiThing) index() int {
	switch {
	case t.win == nil:
		return -1
	case t.id == 0:
		return slices.Index(atspiWindows(), t.win)
	}
	return slices.Index(t.win.access.AccessChildren(t.win.access.AccessParent(t.id)), t.id)
}

func (t *atspiThing) hasText() bool {
	switch t.n.Role {
	case RoleEdit, RoleDocument, RoleComboBox:
		return t.win != nil && t.n.HasValue
	}
	return false
}

func (t *atspiThing) interfaces() []string {
	if t.win == nil {
		return []string{atspiPrefix + "Accessible", atspiPrefix + "Application"}
	}
	all := []string{atspiPrefix + "Accessible", atspiPrefix + "Component"}
	if len(t.actions()) > 0 {
		all = append(all, atspiPrefix+"Action")
	}
	if t.n.Range {
		all = append(all, atspiPrefix+"Value")
	}
	if t.hasText() {
		all = append(all, atspiPrefix+"Text")
		if t.n.Editable {
			all = append(all, atspiPrefix+"EditableText")
		}
	}
	switch t.n.Role {
	case RoleList, RoleTable, RoleTree, RoleTab:
		all = append(all, atspiPrefix+"Selection")
	}
	return all
}

func (t *atspiThing) accessible(method string, x atspiArgs) ([]any, bool) {
	switch method {
	case "GetChildAtIndex":
		all := t.children()
		if k := x.num(0); k >= 0 && k < len(all) {
			return []any{all[k]}, true
		}
		return []any{atspiNone}, true
	case "GetChildren":
		return []any{append([]atspiRef{}, t.children()...)}, true
	case "GetIndexInParent":
		return []any{int32(t.index())}, true
	case "GetRelationSet":
		return []any{[]struct {
			Kind uint32
			To   []atspiRef
		}{}}, true
	case "GetRole":
		return []any{t.role()}, true
	case "GetRoleName", "GetLocalizedRoleName":
		return []any{atspiRoleNames[t.role()]}, true
	case "GetState":
		s := t.states()
		return []any{[]uint32{uint32(s), uint32(s >> 32)}}, true
	case "GetAttributes":
		attrs := map[string]string{"toolkit": "vgoui"}
		if t.n.Index > 0 {
			attrs["posinset"] = strconv.Itoa(t.n.Index)
			attrs["setsize"] = strconv.Itoa(t.n.Count)
		}
		if t.n.Level > 0 {
			attrs["level"] = strconv.Itoa(t.n.Level)
		}
		if t.n.Role == RoleComboBox && t.n.Value != "" {
			attrs["valuetext"] = t.n.Value // Orca says it as the value
		}
		return []any{attrs}, true
	case "GetApplication":
		return []any{t.app.ref(nil, 0)}, true
	case "GetInterfaces":
		return []any{t.interfaces()}, true
	}
	return nil, false
}

// The roles of AT-SPI
const (
	atspiCheckBox      = 7
	atspiCheckMenuItem = 8
	atspiComboBox      = 11
	atspiDialog        = 16
	atspiFrame         = 23
	atspiImage         = 27
	atspiLabel         = 29
	atspiList          = 31
	atspiListItem      = 32
	atspiMenu          = 33
	atspiMenuBar       = 34
	atspiMenuItem      = 35
	atspiPageTab       = 37
	atspiPageTabList   = 38
	atspiPanel         = 39
	atspiPasswordText  = 40
	atspiProgressBar   = 42
	atspiPushButton    = 43
	atspiRadioButton   = 44
	atspiSeparator     = 50
	atspiSlider        = 51
	atspiSpinButton    = 52
	atspiSplitPane     = 53
	atspiStatusBar     = 54
	atspiTable         = 55
	atspiTableCell     = 56
	atspiText          = 61
	atspiToggleButton  = 62
	atspiToolBar       = 63
	atspiToolTip       = 64
	atspiTree          = 65
	atspiUnknown       = 67
	atspiHeader        = 71
	atspiApplication   = 75
	atspiEntry         = 79
	atspiLink          = 88
	atspiTableRow      = 90
	atspiTreeItem      = 91
)

var atspiRoles = map[AccessRole]uint32{
	RoleWindow: atspiFrame, RoleGroup: atspiPanel, RoleText: atspiLabel, RoleButton: atspiPushButton,
	RoleCheckBox: atspiCheckBox, RoleRadio: atspiRadioButton, RoleSlider: atspiSlider, RoleEdit: atspiEntry,
	RoleDocument: atspiText, RoleComboBox: atspiComboBox, RoleList: atspiList, RoleListItem: atspiListItem,
	RoleTab: atspiPageTabList, RoleTabItem: atspiPageTab, RoleMenuBar: atspiMenuBar, RoleMenu: atspiMenu,
	RoleMenuItem: atspiMenuItem, RoleTable: atspiTable, RoleRow: atspiTableRow, RoleCell: atspiTableCell,
	RoleTree: atspiTree, RoleTreeItem: atspiTreeItem, RoleProgress: atspiProgressBar, RoleImage: atspiImage,
	RoleLink: atspiLink, RoleDialog: atspiDialog, RoleToolBar: atspiToolBar, RoleStatusBar: atspiStatusBar,
	RoleToolTip: atspiToolTip, RoleSpinner: atspiSpinButton, RoleSplitter: atspiSplitPane,
	RoleSeparator: atspiSeparator, RoleHeader: atspiHeader,
}

var atspiRoleNames = map[uint32]string{
	atspiCheckBox: "check box", atspiCheckMenuItem: "check menu item", atspiComboBox: "combo box",
	atspiDialog: "dialog", atspiFrame: "frame", atspiImage: "image", atspiLabel: "label", atspiList: "list",
	atspiListItem: "list item", atspiMenu: "menu", atspiMenuBar: "menu bar", atspiMenuItem: "menu item",
	atspiPageTab: "page tab", atspiPageTabList: "page tab list", atspiPanel: "panel",
	atspiPasswordText: "password text", atspiProgressBar: "progress bar", atspiPushButton: "button",
	atspiRadioButton: "radio button", atspiSeparator: "separator", atspiSlider: "slider",
	atspiSpinButton: "spin button", atspiSplitPane: "split pane", atspiStatusBar: "status bar",
	atspiTable: "table", atspiTableCell: "table cell", atspiText: "text", atspiToggleButton: "toggle button",
	atspiToolBar: "tool bar", atspiToolTip: "tool tip", atspiTree: "tree", atspiUnknown: "unknown",
	atspiHeader: "header", atspiApplication: "application", atspiEntry: "entry", atspiLink: "link",
	atspiTableRow: "table row", atspiTreeItem: "tree item",
}

func (t *atspiThing) role() uint32 {
	if t.win == nil {
		return atspiApplication
	}
	return atspiRoleOf(&t.n, t.win.platform.dialog)
}

func atspiRoleOf(n *AccessNode, dialog bool) uint32 {
	switch {
	case n.Role == RoleWindow && dialog:
		return atspiDialog
	case n.Role == RoleEdit && n.Password:
		return atspiPasswordText
	case n.Role == RoleButton && n.Checked != AccessNone:
		return atspiToggleButton
	case n.Role == RoleMenuItem && n.Checked != AccessNone:
		return atspiCheckMenuItem
	case n.Role == RoleMenuItem && n.Expanded != AccessNone:
		return atspiMenu
	}
	if r, ok := atspiRoles[n.Role]; ok {
		return r
	}
	return atspiUnknown
}

// The states of AT-SPI: numbers of bits
const (
	atspiActive         = 1
	atspiChecked        = 4
	atspiCollapsed      = 5
	atspiEditable       = 7
	atspiEnabled        = 8
	atspiExpandable     = 9
	atspiExpanded       = 10
	atspiFocusable      = 11
	atspiFocused        = 12
	atspiModal          = 16
	atspiMultiLine      = 17
	atspiPressed        = 20
	atspiSelectable     = 22
	atspiSelected       = 23
	atspiSensitive      = 24
	atspiShowing        = 25
	atspiSingleLine     = 26
	atspiVisible        = 30
	atspiIndeterminate  = 32
	atspiRequired       = 33
	atspiInvalidEntry   = 36
	atspiSelectableText = 38
	atspiCheckable      = 41
	atspiReadOnly       = 43
)

func atspiStateOf(n *AccessNode) uint64 {
	var s uint64
	set := func(on bool, bits ...int) {
		for _, b := range bits {
			if on {
				s |= 1 << b
			}
		}
	}
	set(true, atspiVisible)
	set(!n.Disabled, atspiEnabled, atspiSensitive)
	set(n.Focusable, atspiFocusable)
	set(n.Checked != AccessNone, atspiCheckable)
	set(n.Checked == AccessYes, atspiChecked)
	set(n.Checked == AccessMixed, atspiIndeterminate)
	set(n.Checked == AccessYes && n.Role == RoleButton, atspiPressed)
	set(n.Required, atspiRequired)
	set(n.Invalid, atspiInvalidEntry)
	if n.Role == RoleRadio {
		set(n.Selected != AccessNone, atspiCheckable)
		set(n.Selected == AccessYes, atspiChecked)
	} else {
		set(n.Selected != AccessNone, atspiSelectable)
		set(n.Selected == AccessYes, atspiSelected)
	}
	set(n.Expanded != AccessNone, atspiExpandable)
	set(n.Expanded == AccessYes, atspiExpanded)
	set(n.Expanded == AccessNo, atspiCollapsed)
	switch n.Role {
	case RoleEdit, RoleDocument:
		set(true, atspiSelectableText)
		set(n.Editable, atspiEditable)
		set(!n.Editable, atspiReadOnly)
		set(n.Role == RoleEdit, atspiSingleLine)
		set(n.Role == RoleDocument, atspiMultiLine)
	case RoleProgress:
		set(!n.Range, atspiIndeterminate)
	}
	return s
}

func (t *atspiThing) states() uint64 {
	if t.win == nil {
		return 1<<atspiEnabled | 1<<atspiSensitive | 1<<atspiVisible | 1<<atspiShowing
	}
	s := atspiStateOf(&t.n)
	if t.id == 0 {
		s |= 1 << atspiShowing
		if t.app.active == t.win {
			s |= 1 << atspiActive
		}
		if t.win.platform.dialog {
			s |= 1 << atspiModal
		}
		return s
	}
	if t.app.focus == (atspiKey{t.win, t.id}) || t.app.active == t.win && t.win.access.AccessFocus() == t.id {
		s |= 1<<atspiFocused | 1<<atspiFocusable
	}
	// what is scrolled out of a list is not seen
	p := t.win.access.AccessParent(t.id)
	if m, ok := t.win.access.AccessNode(p); p == 0 || ok && t.n.Bounds.Overlaps(m.Bounds) || t.n.Role == RoleMenu {
		s |= 1 << atspiShowing
	}
	return s
}

// --- the place ------------------------------------------------------------

// bounds is a rectangle of the window in the pixels of the screen,
// by the kind of coordinates: 0 of the screen, 1 of the window, 2 of the parent
func (t *atspiThing) bounds(r image.Rectangle, kind int) image.Rectangle {
	c := t.win
	out := image.Rect(c.toPhysical(r.Min.X), c.toPhysical(r.Min.Y), c.toPhysical(r.Max.X), c.toPhysical(r.Max.Y))
	switch kind {
	case 0:
		return out.Add(t.origin())
	case 2:
		if t.id == 0 {
			return out.Add(t.origin())
		}
		if m, ok := c.access.AccessNode(c.access.AccessParent(t.id)); ok {
			return out.Sub(image.Pt(c.toPhysical(m.Bounds.Min.X), c.toPhysical(m.Bounds.Min.Y)))
		}
	}
	return out
}

// origin is where the window is on the screen
func (t *atspiThing) origin() image.Point {
	if t.win.platform.wl != nil {
		return image.Point{}
	}
	p := &t.win.platform
	var x, y int32
	var child uintptr
	xTranslateCoordinates(p.display, p.window, xRootWindow(p.display, p.screen), 0, 0,
		unsafe.Pointer(&x), unsafe.Pointer(&y), unsafe.Pointer(&child))
	return image.Pt(int(x), int(y))
}

// point is a point of a call in the pixels of the window
func (t *atspiThing) point(x, y, kind int) image.Point {
	pt := image.Pt(x, y)
	switch kind {
	case 0:
		pt = pt.Sub(t.origin())
	case 2:
		pt = pt.Add(t.bounds(t.n.Bounds, 1).Min).Sub(t.bounds(t.n.Bounds, 2).Min)
	}
	return pt
}

type atspiBox struct{ X, Y, W, H int32 }

func boxOf(r image.Rectangle) atspiBox {
	return atspiBox{int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy())}
}

func (t *atspiThing) component(method string, x atspiArgs) ([]any, bool) {
	switch method {
	case "Contains":
		pt := t.point(x.num(0), x.num(1), x.num(2))
		return []any{pt.In(t.bounds(t.n.Bounds, 1))}, true
	case "GetAccessibleAtPoint":
		pt := t.point(x.num(0), x.num(1), x.num(2))
		c := t.win
		if !pt.In(t.bounds(t.n.Bounds, 1)) && t.id == 0 {
			return []any{atspiNone}, true
		}
		return []any{t.app.ref(c, c.access.AccessAt(c.toLogical(pt.X), c.toLogical(pt.Y)))}, true
	case "GetExtents":
		return []any{boxOf(t.bounds(t.n.Bounds, x.num(0)))}, true
	case "GetPosition":
		b := boxOf(t.bounds(t.n.Bounds, x.num(0)))
		return []any{b.X, b.Y}, true
	case "GetSize":
		b := boxOf(t.bounds(t.n.Bounds, 1))
		return []any{b.W, b.H}, true
	case "GetLayer":
		if t.id == 0 {
			return []any{uint32(7)}, true // of windows
		}
		return []any{uint32(3)}, true // of widgets
	case "GetMDIZOrder":
		return []any{int16(0)}, true
	case "GetAlpha":
		return []any{1.0}, true
	case "GrabFocus":
		return []any{t.id != 0 && t.do(AccessSetFocus, "")}, true
	case "ScrollTo", "ScrollToPoint":
		return []any{t.id != 0 && t.do(AccessScrollTo, "")}, true
	}
	return nil, false
}

// --- what can be done -----------------------------------------------------

type atspiAct struct {
	name string
	do   AccessAction
}

func (t *atspiThing) actions() []atspiAct {
	if t.win == nil {
		return nil
	}
	return atspiActions(&t.n)
}

func atspiActions(n *AccessNode) []atspiAct {
	var all []atspiAct
	switch {
	case !n.Invoke:
	case n.Checked != AccessNone:
		all = append(all, atspiAct{"toggle", AccessInvoke})
	case n.Role == RoleLink:
		all = append(all, atspiAct{"jump", AccessInvoke})
	case n.Role == RoleListItem, n.Role == RoleRow, n.Role == RoleTreeItem:
		all = append(all, atspiAct{"activate", AccessInvoke}, atspiAct{"select", AccessSelect})
	default:
		all = append(all, atspiAct{"click", AccessInvoke})
	}
	switch {
	case n.Expanded == AccessYes:
		all = append(all, atspiAct{"collapse", AccessCollapse})
	case n.Expanded == AccessNo:
		all = append(all, atspiAct{"expand", AccessExpand})
	}
	return all
}

func (t *atspiThing) action(method string, x atspiArgs) ([]any, bool) {
	all := t.actions()
	if method == "GetActions" {
		type act struct{ Name, About, Key string }
		out := []act{}
		for _, a := range all {
			out = append(out, act{a.name, "", t.n.Shortcut})
		}
		return []any{out}, true
	}
	k := x.num(0)
	has := k >= 0 && k < len(all)
	switch method {
	case "GetName", "GetLocalizedName":
		if !has {
			return []any{""}, true
		}
		return []any{all[k].name}, true
	case "GetDescription":
		return []any{""}, true
	case "GetKeyBinding":
		return []any{t.n.Shortcut}, true
	case "DoAction":
		return []any{has && t.do(all[k].do, "")}, true
	}
	return nil, false
}

// selected are the children that are selected
func (t *atspiThing) selected() []uint64 {
	var all []uint64
	for _, id := range t.win.access.AccessChildren(t.id) {
		if n, ok := t.win.access.AccessNode(id); ok && n.Selected == AccessYes {
			all = append(all, id)
		}
	}
	return all
}

func (t *atspiThing) selection(method string, x atspiArgs) ([]any, bool) {
	kids := t.win.access.AccessChildren(t.id)
	k := x.num(0)
	has := k >= 0 && k < len(kids)
	switch method {
	case "GetSelectedChild":
		all := t.selected()
		if k < 0 || k >= len(all) {
			return []any{atspiNone}, true
		}
		return []any{t.app.ref(t.win, all[k])}, true
	case "IsChildSelected":
		return []any{has && slices.Contains(t.selected(), kids[k])}, true
	case "SelectChild":
		if !has {
			return []any{false}, true
		}
		child := *t
		child.id = kids[k]
		child.n, _ = t.win.access.AccessNode(child.id)
		return []any{child.do(AccessSelect, "")}, true
	case "DeselectChild", "DeselectSelectedChild", "SelectAll", "ClearSelection":
		return []any{false}, true
	}
	return nil, false
}

// --- text -----------------------------------------------------------------

// runeAt is the number of the character at a byte of the text
func (n *AccessNode) runeAt(b int) int {
	return len([]rune(n.Value[:min(max(b, 0), len(n.Value))]))
}

// byteAt is the byte of a character of the text
func (n *AccessNode) byteAt(k int) int { return runeOffset(n.Value, max(k, 0)) }

func (t *atspiThing) text(method string, x atspiArgs) ([]any, bool) {
	rs := []rune(t.n.Value)
	piece := func(a, b int) []any { return []any{string(rs[a:b]), int32(a), int32(b)} }
	at := min(max(x.num(0), 0), len(rs))
	switch method {
	case "GetText":
		b := x.num(1)
		if b < 0 || b > len(rs) {
			b = len(rs)
		}
		return []any{string(rs[min(at, b):b])}, true
	case "GetStringAtOffset":
		return piece(textPiece(rs, at, x.num(1))), true
	case "GetTextAtOffset", "GetTextBeforeOffset", "GetTextAfterOffset":
		// of each pair of the kinds one is enough
		unit := (x.num(1) + 1) / 2
		a, b := textPiece(rs, at, unit)
		switch {
		case method == "GetTextBeforeOffset" && a == 0, method == "GetTextAfterOffset" && b == len(rs):
			return []any{"", int32(0), int32(0)}, true
		case method == "GetTextBeforeOffset":
			a, b = textPiece(rs, a-1, unit)
		case method == "GetTextAfterOffset":
			a, b = textPiece(rs, b, unit)
		}
		return piece(a, b), true
	case "GetCharacterAtOffset":
		if at < len(rs) {
			return []any{int32(rs[at])}, true
		}
		return []any{int32(0)}, true
	case "GetNSelections":
		return []any{int32(b2int(t.n.Caret != t.n.Anchor))}, true
	case "GetSelection":
		a, b := t.n.runeAt(min(t.n.Caret, t.n.Anchor)), t.n.runeAt(max(t.n.Caret, t.n.Anchor))
		return []any{int32(a), int32(b)}, true
	case "SetCaretOffset":
		return []any{t.do(AccessSetCaret, strconv.Itoa(t.n.byteAt(x.num(0))))}, true
	case "AddSelection", "SetSelection", "RemoveSelection", "ScrollSubstringTo", "ScrollSubstringToPoint":
		return []any{false}, true
	case "GetCharacterExtents":
		b := boxOf(t.bounds(t.textBox(x.num(0), x.num(0)), x.num(1)))
		return []any{b.X, b.Y, b.W, b.H}, true
	case "GetRangeExtents":
		b := boxOf(t.bounds(t.textBox(x.num(0), x.num(1)), x.num(2)))
		return []any{b.X, b.Y, b.W, b.H}, true
	case "GetOffsetAtPoint":
		return []any{int32(-1)}, true
	case "GetAttributes", "GetAttributeRun":
		return []any{map[string]string{}, int32(0), int32(len(rs))}, true
	case "GetDefaultAttributes", "GetDefaultAttributeSet":
		return []any{map[string]string{}}, true
	case "GetAttributeValue":
		return []any{""}, true
	}
	return nil, false
}

// textBox is where the characters from a to b are: at the caret that is
// known, and a magnifier goes after it; elsewhere it is all the field
func (t *atspiThing) textBox(a, b int) image.Rectangle {
	caret := t.n.runeAt(t.n.Caret)
	r := t.win.platform.textRect
	if t.app.focus == (atspiKey{t.win, t.id}) && a <= caret && caret <= b && a >= caret-1 && b <= caret+1 && r[3] > 0 {
		return image.Rect(r[0], r[1], r[0]+max(r[2], r[3]/2), r[1]+r[3])
	}
	return t.n.Bounds
}

func b2int(on bool) int {
	if on {
		return 1
	}
	return 0
}

// textPiece is the piece of the text there: 0 a character, 1 a word with
// what is after it, 2 and more a line with its end
func textPiece(rs []rune, at, unit int) (a, b int) {
	at = min(max(at, 0), len(rs))
	switch unit {
	case 0:
		return at, min(at+1, len(rs))
	case 1:
		starts := func(i int) bool { return i == 0 || inWord(rs[i]) && !inWord(rs[i-1]) }
		if len(rs) == 0 {
			return 0, 0
		}
		a = min(at, len(rs)-1)
		for !starts(a) {
			a--
		}
		b = a + 1
		for b < len(rs) && !starts(b) {
			b++
		}
		return a, b
	}
	a, b = at, at
	for a > 0 && rs[a-1] != '\n' {
		a--
	}
	for b < len(rs) && rs[b] != '\n' {
		b++
	}
	return a, min(b+1, len(rs))
}

func inWord(r rune) bool { return r > ' ' && r != 0xA0 }

func (t *atspiThing) editableText(method string, x atspiArgs) ([]any, bool) {
	s := t.n.Value
	switch method {
	case "SetTextContents":
		return []any{t.do(AccessSetValue, x.str(0))}, true
	case "InsertText":
		at := t.n.byteAt(x.num(0))
		return []any{!t.n.Password && t.do(AccessSetValue, s[:at]+x.str(1)+s[at:])}, true
	case "DeleteText":
		a, b := t.n.byteAt(x.num(0)), len(s)
		if k := x.num(1); k >= 0 {
			b = t.n.byteAt(k)
		}
		return []any{!t.n.Password && a <= b && t.do(AccessSetValue, s[:a]+s[b:])}, true
	case "CutText", "PasteText":
		return []any{false}, true
	case "CopyText":
		return []any{}, true
	}
	return nil, false
}

// --- what happens ---------------------------------------------------------

// emit tells an event of "Object" or "Window"
func (a *atspiApp) emit(w *nativeWindow, id uint64, kind, name, detail string, d1, d2 int, v any) {
	a.conn.Emit(a.ref(w, id).Path, atspiPrefix+"Event."+kind+"."+name,
		detail, int32(d1), int32(d2), dbus.MakeVariant(v), map[string]dbus.Variant{})
}

func (a *atspiApp) state(w *nativeWindow, id uint64, name string, on bool) {
	a.emit(w, id, "Object", "StateChanged", name, b2int(on), 0, int32(0))
}

func atspiTitle(w *nativeWindow) string {
	if w.platform.closed || w.access == nil {
		return ""
	}
	n, _ := w.access.AccessNode(0)
	return n.Name
}

// atspiSyncSoon is atspiSync after the callback going on
func atspiSyncSoon() {
	if !IsHeadless() {
		Post(atspiSync)
	}
}

// atspiSync tells of the windows that came and went, and of the active one
func atspiSync() {
	a := atspi.app
	if a == nil {
		return
	}
	if !a.conn.Connected() {
		atspi.app = nil
		return
	}
	if !atspi.wanted {
		return
	}
	now := atspiWindows()
	for k, w := range a.windows {
		if !slices.Contains(now, w) {
			a.emit(nil, 0, "Object", "ChildrenChanged", "remove", k, 0, a.ref(w, 0))
			delete(a.kids, w)
		}
	}
	for k, w := range now {
		if !slices.Contains(a.windows, w) {
			a.emit(nil, 0, "Object", "ChildrenChanged", "add", k, 0, a.ref(w, 0))
			a.emit(w, 0, "Window", "Create", "", 0, 0, atspiTitle(w))
		}
	}
	a.windows = now
	var active *nativeWindow
	for _, w := range now {
		if w.platform.focused && !w.inputBlocked() {
			active = w
		}
	}
	if active == a.active {
		return
	}
	if old := a.active; old != nil {
		a.setFocus(old, 0)
	}
	if old := a.active; a.has(old, 0) {
		a.emit(old, 0, "Window", "Deactivate", "", 0, 0, atspiTitle(old))
		a.state(old, 0, "active", false)
	}
	a.active = active
	if active != nil {
		a.emit(active, 0, "Window", "Activate", "", 0, 0, atspiTitle(active))
		a.state(active, 0, "active", true)
		a.setFocus(active, active.access.AccessFocus())
	}
}

// has tells whether the thing is there: of what is gone nothing is told,
// the readers would ask about it
func (a *atspiApp) has(w *nativeWindow, id uint64) bool {
	if w == nil || w.platform.closed || w.access == nil {
		return false
	}
	_, ok := w.access.AccessNode(id)
	return ok
}

func (a *atspiApp) setFocus(w *nativeWindow, id uint64) {
	k := atspiKey{w, id}
	if id == 0 {
		k = atspiKey{}
	}
	if k == a.focus {
		return
	}
	if f := a.focus; a.has(f.win, f.id) {
		a.state(f.win, f.id, "focused", false)
	}
	a.focus, a.text = k, ""
	if id == 0 {
		return
	}
	if n, ok := w.access.AccessNode(id); ok {
		a.text = n.Value
	}
	a.state(w, id, "focused", true)
}

// AccessChanged tells the readers
func (c *nativeWindow) AccessChanged(ev AccessEvent, id uint64, text string) {
	a := atspi.app
	if !c.AccessWanted() || c.access == nil || c.platform.closed {
		return
	}
	n, ok := c.access.AccessNode(id)
	if !ok {
		return
	}
	switch ev {
	case AccessFocusChanged:
		if a.active == c {
			a.setFocus(c, id)
		}
	case AccessNameChanged:
		a.emit(c, id, "Object", "PropertyChange", "accessible-name", 0, 0, text)
	case AccessValueChanged:
		if n.Range {
			a.emit(c, id, "Object", "PropertyChange", "accessible-value", 0, 0, n.Num)
		}
		if t := (atspiThing{a, c, id, n}); t.hasText() && a.focus == (atspiKey{c, id}) {
			at, gone, come := textChange(a.text, n.Value)
			a.text = n.Value
			if gone != "" {
				a.emit(c, id, "Object", "TextChanged", "delete", at, len([]rune(gone)), gone)
			}
			if come != "" {
				a.emit(c, id, "Object", "TextChanged", "insert", at, len([]rune(come)), come)
			}
		}
	case AccessCaretChanged:
		a.emit(c, id, "Object", "TextCaretMoved", "", n.runeAt(n.Caret), 0, int32(0))
		a.emit(c, id, "Object", "TextSelectionChanged", "", 0, 0, int32(0))
	case AccessCheckedChanged:
		a.state(c, id, "checked", n.Checked == AccessYes)
		a.state(c, id, "indeterminate", n.Checked == AccessMixed)
		if n.Role == RoleButton {
			a.state(c, id, "pressed", n.Checked == AccessYes)
		}
	case AccessSelectedChanged, AccessUnselected:
		name := "selected"
		if n.Role == RoleRadio {
			name = "checked"
		}
		a.state(c, id, name, ev == AccessSelectedChanged)
		if ev == AccessSelectedChanged && n.Role != RoleRadio {
			a.emit(c, c.access.AccessParent(id), "Object", "SelectionChanged", "", 0, 0, int32(0))
		}
	case AccessExpandedChanged:
		a.state(c, id, "expanded", n.Expanded == AccessYes)
		a.state(c, id, "collapsed", n.Expanded == AccessNo)
	case AccessEnabledChanged:
		a.state(c, id, "enabled", !n.Disabled)
		a.state(c, id, "sensitive", !n.Disabled)
	case AccessTreeChanged:
		a.treeChanged(c)
	case AccessSaid:
		a.emit(c, 0, "Object", "Announcement", "", 1, 0, text)
	}
}

// treeChanged tells which children came and went
func (a *atspiApp) treeChanged(c *nativeWindow) {
	now := map[uint64][]uint64{}
	var walk func(id uint64)
	walk = func(id uint64) {
		now[id] = c.access.AccessChildren(id)
		for _, k := range now[id] {
			walk(k)
		}
	}
	walk(0)
	old := a.kids[c]
	a.kids[c] = now
	if old == nil {
		return
	}
	count := 0
	tell := func(parent uint64, what string, from, other []uint64) {
		in := map[uint64]bool{}
		for _, id := range other {
			in[id] = true
		}
		for k, id := range from {
			if !in[id] && count < atspiMaxEvents {
				count++
				a.emit(c, parent, "Object", "ChildrenChanged", what, k, 0, a.ref(c, id))
			}
		}
	}
	for id, was := range old {
		if kids, ok := now[id]; ok {
			tell(id, "remove", was, kids)
			tell(id, "add", kids, was)
		}
	}
}

// textChange is how a text became another: where, what went, what came
func textChange(old, now string) (at int, gone, come string) {
	x, y := []rune(old), []rune(now)
	for at < len(x) && at < len(y) && x[at] == y[at] {
		at++
	}
	end := 0
	for end < len(x)-at && end < len(y)-at && x[len(x)-1-end] == y[len(y)-1-end] {
		end++
	}
	return at, string(x[at : len(x)-end]), string(y[at : len(y)-end])
}
