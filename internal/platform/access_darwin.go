package platform

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ebitengine/purego/objc"
)

// VoiceOver and the like. Each thing the window has becomes an object of
// XGAccess, made when somebody asks for it. The objects answer by the
// informal protocol NSAccessibility (accessibilityAttributeValue: and the
// rest): it passes everything as objects, while the methods of the newer one
// return structures (a rectangle, a range), which callbacks of purego can't.
//
// The view of the window is not seen itself: its things are the window's.

// accElement is the thing an object is of
type accElement struct {
	win *nativeWindow
	id  uint64
}

var (
	accClass    objc.Class
	accElements = map[objc.ID]accElement{}
	accObjects  = map[accElement]objc.ID{}

	// accAsked is when a reader asked of anything last
	accAsked time.Time

	nsPostNotification     func(element, name objc.ID)
	nsPostNotificationInfo func(element, name, info objc.ID)
	nsRoleDescription      func(role, subrole objc.ID) objc.ID
	nsActionDescription    func(action objc.ID) objc.ID
)

// accListens is how long a reader that asked is taken for listening
const accListens = time.Minute

var (
	selAccChildren      = objc.RegisterName("accessibilityChildren")
	selAccHitTest       = objc.RegisterName("accessibilityHitTest:")
	selAccFocused       = objc.RegisterName("accessibilityFocusedUIElement")
	selAccIsElement     = objc.RegisterName("isAccessibilityElement")
	selAccIsIgnored     = objc.RegisterName("accessibilityIsIgnored")
	selAccNames         = objc.RegisterName("accessibilityAttributeNames")
	selAccValue         = objc.RegisterName("accessibilityAttributeValue:")
	selAccSettable      = objc.RegisterName("accessibilityIsAttributeSettable:")
	selAccSet           = objc.RegisterName("accessibilitySetValue:forAttribute:")
	selAccParamNames    = objc.RegisterName("accessibilityParameterizedAttributeNames")
	selAccParamValue    = objc.RegisterName("accessibilityAttributeValue:forParameter:")
	selAccActions       = objc.RegisterName("accessibilityActionNames")
	selAccActionText    = objc.RegisterName("accessibilityActionDescription:")
	selAccAct           = objc.RegisterName("accessibilityPerformAction:")
	selNumberWithDouble = objc.RegisterName("numberWithDouble:")
	selNumberWithInt    = objc.RegisterName("numberWithInteger:")
	selNumberWithBool   = objc.RegisterName("numberWithBool:")
	selValueWithPoint   = objc.RegisterName("valueWithPoint:")
	selValueWithSize    = objc.RegisterName("valueWithSize:")
	selValueWithRange   = objc.RegisterName("valueWithRange:")
	selRangeValue       = objc.RegisterName("rangeValue")
	selRespondsTo       = objc.RegisterName("respondsToSelector:")
)

type nsRange struct{ Location, Length uint }

func registerAccessClass() {
	var err error
	accClass, err = objc.RegisterClass("XGAccess", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: selAccIsIgnored, Fn: func(objc.ID, objc.SEL) bool { return false }},
		{Cmd: selAccNames, Fn: xgAccNames},
		{Cmd: selAccValue, Fn: xgAccValue},
		{Cmd: selAccSettable, Fn: xgAccSettable},
		{Cmd: selAccSet, Fn: xgAccSet},
		{Cmd: selAccParamNames, Fn: xgAccParamNames},
		{Cmd: selAccParamValue, Fn: xgAccParamValue},
		{Cmd: selAccActions, Fn: xgAccActions},
		{Cmd: selAccActionText, Fn: func(_ objc.ID, _ objc.SEL, action objc.ID) objc.ID { return nsActionDescription(action) }},
		{Cmd: selAccAct, Fn: xgAccAct},
		{Cmd: selAccHitTest, Fn: xgAccHitTest},
		{Cmd: selAccFocused, Fn: xgAccFocused},
	})
	if err != nil {
		panic(err)
	}
}

// accViewMethods are those of the view of a window
func accViewMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: selAccIsElement, Fn: func(objc.ID, objc.SEL) bool { return false }},
		{Cmd: selAccChildren, Fn: func(self objc.ID, _ objc.SEL) objc.ID {
			if w := accWindowOf(self); w != nil {
				return accArray(w, w.access.AccessChildren(0))
			}
			return nsArray()
		}},
		{Cmd: selAccHitTest, Fn: xgAccHitTest},
		{Cmd: selAccFocused, Fn: xgAccFocused},
	}
}

// accWindowOf is the window a view or an object is of, if it tells the
// readers of itself; for the view of a pop-up it is the one that owns it
func accWindowOf(self objc.ID) *nativeWindow {
	accAsked = time.Now()
	var w *nativeWindow
	if e, ok := accElements[self]; ok {
		w = e.win
	} else if p, ok := popups[self]; ok {
		w = hwnds[p.owner]
	} else if objc.ID(accClass) != objc.Send[objc.ID](self, objc.RegisterName("class")) {
		// a view; an element of ours that was forgotten, which a reader
		// still holds, has no window to ask
		w = hwnds[wndID(objc.Send[objc.ID](self, selWindow))]
	}
	if w == nil || w.access == nil || w.platform.closed {
		return nil
	}
	return w
}

// accNodeOf is what the object is of
func accNodeOf(self objc.ID) (*nativeWindow, AccessNode, bool) {
	e, ok := accElements[self]
	if !ok || accWindowOf(self) == nil {
		return nil, AccessNode{}, false
	}
	n, ok := e.win.access.AccessNode(e.id)
	n.ID = e.id
	return e.win, n, ok
}

// accObject is the object of a thing; of 0, the window itself
func accObject(w *nativeWindow, id uint64) objc.ID {
	if id == 0 {
		return cocoaWindows[int(w.hwnd)]
	}
	e := accElement{w, id}
	o, ok := accObjects[e]
	if !ok {
		o = objc.ID(accClass).Send(selAlloc).Send(selInit)
		accObjects[e], accElements[o] = o, e
	}
	return o
}

// forgetAccess releases the objects of the window that keep tells not to keep
func forgetAccess(w *nativeWindow, keep func(id uint64) bool) {
	for e, o := range accObjects {
		if e.win != w || keep(e.id) {
			continue
		}
		nsPostNotification(o, goStringToNS("AXUIElementDestroyed"))
		delete(accObjects, e)
		delete(accElements, o)
		o.Send(selAutorelease)
	}
}

func nsArray(items ...objc.ID) objc.ID {
	a := objc.ID(clsNSMutableArray).Send(selAlloc).Send(selInit)
	for _, o := range items {
		if o != 0 {
			a.Send(selAddObject, o)
		}
	}
	return a.Send(selAutorelease)
}

func nsStrings(names ...string) objc.ID {
	items := make([]objc.ID, len(names))
	for i, s := range names {
		items[i] = goStringToNS(s)
	}
	return nsArray(items...)
}

func accArray(w *nativeWindow, ids []uint64) objc.ID {
	items := make([]objc.ID, len(ids))
	for i, id := range ids {
		items[i] = accObject(w, id)
	}
	return nsArray(items...)
}

func nsNumber(f float64) objc.ID {
	return objc.ID(objc.GetClass("NSNumber")).Send(selNumberWithDouble, f)
}

func nsInt(i int) objc.ID { return objc.ID(objc.GetClass("NSNumber")).Send(selNumberWithInt, i) }

func nsBool(b bool) objc.ID { return objc.ID(objc.GetClass("NSNumber")).Send(selNumberWithBool, b) }

func nsRangeValue(r nsRange) objc.ID {
	return objc.ID(objc.GetClass("NSValue")).Send(selValueWithRange, r)
}

// accRole is the role and the subrole ("" if there is none)
func accRole(n *AccessNode) (role, subrole string) {
	switch n.Role {
	case RoleText, RoleToolTip:
		return "AXStaticText", ""
	case RoleButton:
		if n.Checked != AccessNone {
			return "AXCheckBox", "AXToggle"
		}
		return "AXButton", ""
	case RoleCheckBox:
		return "AXCheckBox", ""
	case RoleRadio:
		return "AXRadioButton", ""
	case RoleSlider:
		return "AXSlider", ""
	case RoleEdit:
		if n.Password {
			return "AXTextField", "AXSecureTextField"
		}
		return "AXTextField", ""
	case RoleDocument:
		return "AXTextArea", ""
	case RoleComboBox:
		return "AXPopUpButton", ""
	case RoleList:
		return "AXList", ""
	case RoleListItem:
		return "AXStaticText", ""
	case RoleTab:
		return "AXTabGroup", ""
	case RoleTabItem:
		return "AXRadioButton", "AXTabButton"
	case RoleMenuBar:
		return "AXMenuBar", ""
	case RoleMenu:
		return "AXMenu", ""
	case RoleMenuItem:
		return "AXMenuItem", ""
	case RoleTable:
		return "AXTable", ""
	case RoleRow:
		return "AXRow", "AXTableRow"
	case RoleCell:
		return "AXCell", ""
	case RoleTree:
		return "AXOutline", ""
	case RoleTreeItem:
		return "AXRow", "AXOutlineRow"
	case RoleProgress:
		if !n.Range {
			return "AXBusyIndicator", ""
		}
		return "AXProgressIndicator", ""
	case RoleSpinner:
		return "AXBusyIndicator", ""
	case RoleImage:
		return "AXImage", ""
	case RoleLink:
		return "AXLink", ""
	case RoleDialog:
		return "AXGroup", "AXApplicationDialog"
	case RoleToolBar:
		return "AXToolbar", ""
	case RoleSplitter:
		return "AXSplitter", ""
	}
	return "AXGroup", ""
}

// hasText tells whether there is a text with a caret
func (n *AccessNode) hasText() bool {
	return n.HasValue && (n.Role == RoleEdit || n.Role == RoleDocument)
}

// rowsOf tells whether the thing has rows
func (n *AccessNode) hasRows() bool { return n.Role == RoleTable || n.Role == RoleTree }

func xgAccNames(self objc.ID, _ objc.SEL) objc.ID {
	_, n, ok := accNodeOf(self)
	if !ok {
		return nsStrings("AXRole")
	}
	names := []string{"AXRole", "AXRoleDescription", "AXTitle", "AXDescription", "AXHelp", "AXValue", "AXEnabled", "AXFocused",
		"AXParent", "AXChildren", "AXWindow", "AXTopLevelUIElement", "AXPosition", "AXSize"}
	if _, sub := accRole(&n); sub != "" {
		names = append(names, "AXSubrole")
	}
	if n.Range {
		names = append(names, "AXMinValue", "AXMaxValue")
	}
	if n.Selected != AccessNone {
		names = append(names, "AXSelected")
	}
	if n.Expanded != AccessNone {
		names = append(names, "AXExpanded")
	}
	if n.Invalid {
		names = append(names, "AXInvalid")
	}
	if n.Required {
		names = append(names, "AXRequired")
	}
	if n.Role == RoleTreeItem {
		names = append(names, "AXDisclosing", "AXDisclosureLevel")
	}
	if n.Role == RoleTreeItem || n.Role == RoleRow {
		names = append(names, "AXIndex")
	}
	if n.hasRows() {
		names = append(names, "AXRows", "AXVisibleRows", "AXSelectedRows", "AXRowCount")
	}
	if n.hasText() {
		names = append(names, "AXNumberOfCharacters", "AXSelectedText", "AXSelectedTextRange", "AXVisibleCharacterRange",
			"AXInsertionPointLineNumber")
	}
	return nsStrings(names...)
}

func xgAccValue(self objc.ID, _ objc.SEL, attribute objc.ID) objc.ID {
	w, n, ok := accNodeOf(self)
	name := nsStringToGo(attribute)
	if !ok {
		if name == "AXRole" {
			return goStringToNS("AXUnknown")
		}
		return 0
	}
	switch name {
	case "AXRole":
		role, _ := accRole(&n)
		return goStringToNS(role)
	case "AXSubrole":
		if _, sub := accRole(&n); sub != "" {
			return goStringToNS(sub)
		}
	case "AXRoleDescription":
		role, sub := accRole(&n)
		var s objc.ID
		if sub != "" {
			s = goStringToNS(sub)
		}
		return nsRoleDescription(goStringToNS(role), s)
	case "AXTitle":
		if accTitled(&n) {
			return goStringToNS(n.Name)
		}
	case "AXDescription":
		if !accTitled(&n) && n.Role != RoleText && n.Role != RoleToolTip {
			return goStringToNS(n.Name)
		}
	case "AXHelp":
		if n.Help != "" && n.Help != n.Name {
			return goStringToNS(n.Help)
		}
		if n.Shortcut != "" {
			return goStringToNS(n.Shortcut)
		}
	case "AXValue":
		return accValue(&n)
	case "AXEnabled":
		return nsBool(!n.Disabled)
	case "AXInvalid":
		if n.Invalid {
			return goStringToNS("true")
		}
		return goStringToNS("false")
	case "AXRequired":
		return nsBool(n.Required)
	case "AXFocused":
		return nsBool(n.Focused && isKeyWindow(w.hwnd))
	case "AXParent":
		return accParent(w, n.ID)
	case "AXChildren":
		return accArray(w, w.access.AccessChildren(n.ID))
	case "AXWindow", "AXTopLevelUIElement":
		return cocoaWindows[int(w.hwnd)]
	case "AXPosition", "AXSize":
		r := accFrame(w, &n)
		if name == "AXSize" {
			return objc.ID(objc.GetClass("NSValue")).Send(selValueWithSize, r.Size)
		}
		return objc.ID(objc.GetClass("NSValue")).Send(selValueWithPoint, r.Origin)
	case "AXMinValue":
		return nsNumber(n.Min)
	case "AXMaxValue":
		return nsNumber(n.Max)
	case "AXSelected":
		return nsBool(n.Selected == AccessYes)
	case "AXExpanded", "AXDisclosing":
		return nsBool(n.Expanded == AccessYes)
	case "AXDisclosureLevel":
		return nsInt(max(n.Level-1, 0))
	case "AXIndex":
		return nsInt(accIndex(w, &n))
	case "AXRowCount":
		return nsInt(accRowCount(w, n.ID))
	case "AXRows", "AXVisibleRows":
		return accArray(w, accRows(w, n.ID, false))
	case "AXSelectedRows":
		return accArray(w, accRows(w, n.ID, true))
	}
	if n.hasText() {
		return accTextValue(&n, name)
	}
	return 0
}

// accTitled: what the thing is called is written on it
func accTitled(n *AccessNode) bool {
	switch n.Role {
	case RoleButton, RoleCheckBox, RoleRadio, RoleTabItem, RoleMenuItem, RoleLink, RoleDialog:
		return true
	}
	return false
}

func accValue(n *AccessNode) objc.ID {
	switch n.Role {
	case RoleText, RoleToolTip, RoleListItem:
		return goStringToNS(n.Name)
	case RoleCheckBox, RoleButton:
		switch n.Checked {
		case AccessMixed:
			return nsInt(2)
		case AccessYes, AccessNo:
			return nsInt(b2i(n.Checked == AccessYes))
		}
	case RoleRadio, RoleTabItem:
		return nsInt(b2i(n.Selected == AccessYes))
	}
	if n.Range {
		return nsNumber(n.Num)
	}
	if n.Password {
		return goStringToNS("")
	}
	if n.HasValue {
		return goStringToNS(n.Value)
	}
	return 0
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// accParent is the object around the thing
func accParent(w *nativeWindow, id uint64) objc.ID {
	return accObject(w, w.access.AccessParent(id))
}

// accFrame is where the thing is, in the coordinates of Cocoa: y goes up
func accFrame(w *nativeWindow, n *AccessNode) nsRect {
	x, y := getClientOrigin(w.hwnd)
	r := n.Bounds
	return nsRect{nsPoint{float64(x + r.Min.X), cocoaToTopDownY(float64(y + r.Max.Y))}, nsSize{float64(r.Dx()), float64(r.Dy())}}
}

// accRows are the rows in the thing
func accRows(w *nativeWindow, id uint64, selected bool) (rows []uint64) {
	for _, ch := range w.access.AccessChildren(id) {
		n, ok := w.access.AccessNode(ch)
		if ok && (n.Role == RoleRow || n.Role == RoleTreeItem) && (!selected || n.Selected == AccessYes) {
			rows = append(rows, ch)
		}
	}
	return rows
}

func accRowCount(w *nativeWindow, id uint64) int {
	rows := accRows(w, id, false)
	if len(rows) > 0 {
		if n, ok := w.access.AccessNode(rows[0]); ok && n.Count > 0 {
			return n.Count
		}
	}
	return len(rows)
}

func accIndex(w *nativeWindow, n *AccessNode) int {
	if n.Index > 0 {
		return n.Index - 1
	}
	return max(0, slices.Index(accRows(w, w.access.AccessParent(n.ID), false), n.ID))
}

// --- The text of a field: the readers count in UTF-16 ------------------------

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += max(1, utf16.RuneLen(r))
	}
	return n
}

// utf16Byte is the byte of the place n UTF-16 units from the start
func utf16Byte(s string, n int) int {
	for i, r := range s {
		if n <= 0 {
			return i
		}
		n -= max(1, utf16.RuneLen(r))
	}
	return len(s)
}

func clampByte(s string, i int) int {
	i = min(max(i, 0), len(s))
	for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}

// accSelection is the selection in UTF-16 units, and the caret in bytes
func accSelection(n *AccessNode) (r nsRange, from, to int) {
	a, b := clampByte(n.Value, n.Anchor), clampByte(n.Value, n.Caret)
	from, to = min(a, b), max(a, b)
	return nsRange{uint(utf16Len(n.Value[:from])), uint(utf16Len(n.Value[from:to]))}, from, to
}

func accTextValue(n *AccessNode, name string) objc.ID {
	r, from, to := accSelection(n)
	switch name {
	case "AXNumberOfCharacters":
		return nsInt(utf16Len(n.Value))
	case "AXSelectedText":
		return goStringToNS(n.Value[from:to])
	case "AXSelectedTextRange":
		return nsRangeValue(r)
	case "AXVisibleCharacterRange":
		return nsRangeValue(nsRange{0, uint(utf16Len(n.Value))})
	case "AXInsertionPointLineNumber":
		return nsInt(strings.Count(n.Value[:clampByte(n.Value, n.Caret)], "\n"))
	}
	return 0
}

func xgAccParamNames(self objc.ID, _ objc.SEL) objc.ID {
	_, n, ok := accNodeOf(self)
	if !ok || !n.hasText() {
		return nsArray()
	}
	return nsStrings("AXStringForRange", "AXLineForIndex", "AXRangeForLine", "AXRangeForIndex")
}

func xgAccParamValue(self objc.ID, _ objc.SEL, attribute, param objc.ID) objc.ID {
	_, n, ok := accNodeOf(self)
	if !ok || !n.hasText() || param == 0 {
		return 0
	}
	t := n.Value
	number := func() int { return objc.Send[int](param, objc.RegisterName("integerValue")) }
	switch nsStringToGo(attribute) {
	case "AXStringForRange":
		r, ok := rangeOf(param)
		if !ok {
			return 0
		}
		a := utf16Byte(t, int(min(r.Location, math.MaxInt32)))
		b := a + utf16Byte(t[a:], int(min(r.Length, math.MaxInt32)))
		return goStringToNS(t[a:b])
	case "AXLineForIndex":
		return nsInt(strings.Count(t[:utf16Byte(t, number())], "\n"))
	case "AXRangeForLine":
		at := 0
		for range number() {
			k := strings.IndexByte(t[at:], '\n')
			if k < 0 {
				return 0
			}
			at += k + 1
		}
		end := len(t)
		if k := strings.IndexByte(t[at:], '\n'); k >= 0 {
			end = at + k + 1
		}
		return nsRangeValue(nsRange{uint(utf16Len(t[:at])), uint(utf16Len(t[at:end]))})
	case "AXRangeForIndex":
		i := utf16Byte(t, number())
		_, size := utf8.DecodeRuneInString(t[i:])
		return nsRangeValue(nsRange{uint(utf16Len(t[:i])), uint(utf16Len(t[i : i+size]))})
	}
	return 0
}

// rangeOf is the NSRange in an NSValue
func rangeOf(v objc.ID) (nsRange, bool) {
	if !objc.Send[bool](v, selRespondsTo, selRangeValue) {
		return nsRange{}, false
	}
	return objc.Send[nsRange](v, selRangeValue), true
}

// --- What a reader changes -----------------------------------------------------

func xgAccSettable(self objc.ID, _ objc.SEL, attribute objc.ID) bool {
	_, n, ok := accNodeOf(self)
	if !ok || n.Disabled {
		return false
	}
	switch nsStringToGo(attribute) {
	case "AXFocused":
		return n.Focusable
	case "AXValue":
		return n.Editable
	case "AXSelected":
		return n.Selected != AccessNone
	case "AXExpanded", "AXDisclosing":
		return n.Expanded != AccessNone
	case "AXSelectedTextRange":
		return n.hasText() && !n.Password
	}
	return false
}

func xgAccSet(self objc.ID, _ objc.SEL, value, attribute objc.ID) {
	w, n, ok := accNodeOf(self)
	if !ok || value == 0 {
		return
	}
	text := func() string {
		if objc.Send[bool](value, selRespondsTo, objc.RegisterName("stringValue")) {
			value = value.Send(objc.RegisterName("stringValue")) // of a number
		}
		return nsStringToGo(value)
	}
	yes := func() bool { return objc.Send[bool](value, objc.RegisterName("boolValue")) }
	switch nsStringToGo(attribute) {
	case "AXFocused":
		if yes() {
			makeWindowKey(w.hwnd, false)
			w.access.AccessDo(n.ID, AccessSetFocus, "")
		}
	case "AXValue":
		w.access.AccessDo(n.ID, AccessSetValue, text())
	case "AXSelected":
		if yes() && n.Selected == AccessNo {
			w.access.AccessDo(n.ID, AccessSelect, "")
		}
	case "AXExpanded", "AXDisclosing":
		if yes() {
			w.access.AccessDo(n.ID, AccessExpand, "")
		} else {
			w.access.AccessDo(n.ID, AccessCollapse, "")
		}
	case "AXSelectedTextRange":
		if r, ok := rangeOf(value); ok {
			at := utf16Byte(n.Value, int(min(r.Location, math.MaxInt32)))
			w.access.AccessDo(n.ID, AccessSetCaret, strconv.Itoa(at))
		}
	}
}

func accActions(n *AccessNode) (names []string) {
	if n.Disabled {
		return nil
	}
	if n.Invoke || n.Expanded != AccessNone {
		names = append(names, "AXPress")
	}
	if n.Role == RoleSlider && n.Editable {
		names = append(names, "AXIncrement", "AXDecrement")
	}
	return append(names, "AXScrollToVisible")
}

func xgAccActions(self objc.ID, _ objc.SEL) objc.ID {
	_, n, ok := accNodeOf(self)
	if !ok {
		return nsArray()
	}
	return nsStrings(accActions(&n)...)
}

func xgAccAct(self objc.ID, _ objc.SEL, action objc.ID) {
	w, n, ok := accNodeOf(self)
	if !ok {
		return
	}
	step := (n.Max - n.Min) / 20
	switch nsStringToGo(action) {
	case "AXPress":
		switch {
		case n.Invoke:
			w.access.AccessDo(n.ID, AccessInvoke, "")
		case n.Expanded == AccessYes:
			w.access.AccessDo(n.ID, AccessCollapse, "")
		default:
			w.access.AccessDo(n.ID, AccessExpand, "")
		}
	case "AXIncrement":
		w.access.AccessDo(n.ID, AccessSetValue, strconv.FormatFloat(min(n.Num+step, n.Max), 'g', -1, 64))
	case "AXDecrement":
		w.access.AccessDo(n.ID, AccessSetValue, strconv.FormatFloat(max(n.Num-step, n.Min), 'g', -1, 64))
	case "AXScrollToVisible":
		w.access.AccessDo(n.ID, AccessScrollTo, "")
	}
}

// xgAccHitTest is the thing at a point of the screen, in the coordinates of
// Cocoa; an NSPoint comes as its two numbers
func xgAccHitTest(self objc.ID, _ objc.SEL, px, py float64) objc.ID {
	w := accWindowOf(self)
	if w == nil {
		return self
	}
	x, y := getClientOrigin(w.hwnd)
	id := w.access.AccessAt(int(math.Floor(px))-x, int(math.Floor(cocoaToTopDownY(py)))-y)
	return accObject(w, id)
}

func xgAccFocused(self objc.ID, _ objc.SEL) objc.ID {
	w := accWindowOf(self)
	if w == nil {
		return 0
	}
	return accObject(w, w.access.AccessFocus())
}

// --- What changed ---------------------------------------------------------------

// AccessWanted tells whether a screen reader or the like listens
func (c *nativeWindow) AccessWanted() bool {
	return !accAsked.IsZero() && time.Since(accAsked) < accListens || voiceOverOn()
}

var voiceOver struct {
	on bool
	at time.Time
}

// voiceOverOn tells whether VoiceOver is on, asking now and then
func voiceOverOn() bool {
	if now := time.Now(); now.Sub(voiceOver.at) > 5*time.Second {
		voiceOver.at = now
		withAutoreleasePool(func() {
			voiceOver.on = objc.Send[bool](objc.ID(clsNSWorkspace).Send(selSharedWorkspace), objc.RegisterName("isVoiceOverEnabled"))
		})
	}
	return voiceOver.on
}

// AccessChanged tells the readers
func (c *nativeWindow) AccessChanged(ev AccessEvent, id uint64, text string) {
	if c.access == nil || c.platform.closed {
		return
	}
	withAutoreleasePool(func() {
		win := cocoaWindows[int(c.hwnd)]
		post := func(of objc.ID, name string) {
			if of != 0 {
				nsPostNotification(of, goStringToNS(name))
			}
		}
		switch ev {
		case AccessTreeChanged:
			forgetAccess(c, func(id uint64) bool {
				_, ok := c.access.AccessNode(id)
				return ok
			})
			post(win, "AXLayoutChanged")
			return
		case AccessSaid:
			info := objc.ID(objc.GetClass("NSMutableDictionary")).Send(selAlloc).Send(selInit).Send(selAutorelease)
			set := objc.RegisterName("setObject:forKey:")
			info.Send(set, goStringToNS(text), goStringToNS("AXAnnouncementKey"))
			info.Send(set, nsInt(50), goStringToNS("AXPriorityKey")) // medium
			nsPostNotificationInfo(objc.ID(clsNSApplication).Send(selSharedApplication), goStringToNS("AXAnnouncementRequested"), info)
			return
		}
		o := accObject(c, id)
		n, ok := c.access.AccessNode(id)
		if !ok {
			return
		}
		switch ev {
		case AccessFocusChanged:
			post(o, "AXFocusedUIElementChanged")
			if n.Role == RoleMenuItem {
				post(o, "AXMenuItemSelected")
			}
		case AccessNameChanged:
			if n.Role == RoleText {
				post(o, "AXValueChanged")
			} else {
				post(o, "AXTitleChanged")
			}
		case AccessValueChanged, AccessCheckedChanged:
			post(o, "AXValueChanged")
		case AccessSelectedChanged:
			switch n.Role {
			case RoleRow, RoleTreeItem:
				post(accParent(c, id), "AXSelectedRowsChanged")
			case RoleRadio, RoleTabItem:
				post(o, "AXValueChanged")
			default:
				post(accParent(c, id), "AXSelectedChildrenChanged")
			}
		case AccessExpandedChanged:
			switch {
			case n.Role != RoleTreeItem:
				post(o, "AXExpandedChanged")
			case n.Expanded == AccessYes:
				post(o, "AXRowExpanded")
			default:
				post(o, "AXRowCollapsed")
			}
		case AccessCaretChanged:
			post(o, "AXSelectedTextChanged")
		}
	})
}
