//go:build amd64 || arm64

package platform

import (
	"math"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// The screen readers of Windows (Narrator, NVDA) and the tools of
// automatic tests ask a window by UI Automation: WM_GETOBJECT gets a COM
// object that answers for the window, and each thing in it has one of its
// own. The objects are made in Go here: their first words point to tables of
// functions, as COM has it. All the calls come on the UI thread
// (UseComThreading).

var (
	uiaCore  = systemDLL("UIAutomationCore.dll")
	oleaut32 = syscall.NewLazyDLL("oleaut32.dll")

	procUiaReturnRawElementProvider = uiaCore.NewProc("UiaReturnRawElementProvider")
	procUiaHostProviderFromHwnd     = uiaCore.NewProc("UiaHostProviderFromHwnd")
	procUiaClientsAreListening      = uiaCore.NewProc("UiaClientsAreListening")
	procUiaRaiseAutomationEvent     = uiaCore.NewProc("UiaRaiseAutomationEvent")
	procUiaRaisePropertyChanged     = uiaCore.NewProc("UiaRaiseAutomationPropertyChangedEvent")
	procUiaRaiseStructureChanged    = uiaCore.NewProc("UiaRaiseStructureChangedEvent")
	procUiaRaiseNotification        = uiaCore.NewProc("UiaRaiseNotificationEvent")

	procSysAllocStringLen     = oleaut32.NewProc("SysAllocStringLen")
	procSysFreeString         = oleaut32.NewProc("SysFreeString")
	procSafeArrayCreateVector = oleaut32.NewProc("SafeArrayCreateVector")
	procSafeArrayPutElement   = oleaut32.NewProc("SafeArrayPutElement")
)

const (
	c_WM_GETOBJECT = 0x003D

	hrNoInterface  = 0x80004002
	hrInvalidArg   = 0x80070057
	hrNoElement    = 0x80040201 // UIA_E_ELEMENTNOTAVAILABLE
	hrNotEnabled   = 0x80040200 // UIA_E_ELEMENTNOTENABLED
	hrInvalidOp    = 0x80131509 // UIA_E_INVALIDOPERATION
	uiaRootObject  = -25
	uiaAppendRtID  = 3
	variantBool    = 11
	variantI4      = 3
	variantR8      = 5
	variantBSTR    = 8
	variantUnknown = 13
)

// The interfaces of an element; its object has a word for each
const (
	ifSimple = iota
	ifFragment
	ifRoot
	ifInvoke
	ifToggle
	ifValue
	ifRange
	ifSelItem
	ifSelection
	ifExpand
	ifScrollItem
	ifCount
)

type uiaElement struct {
	vtbls [ifCount]uintptr // what COM sees: must be first
	win   *nativeWindow
	id    uint64
	refs  int
}

type uiaKey struct {
	win *nativeWindow
	id  uint64
}

// The elements somebody holds; UI thread
var (
	uiaElements = map[uiaKey]*uiaElement{}
	uiaByPtr    = map[uintptr]*uiaElement{}
	uiaTables   [ifCount][]uintptr
	uiaIIDs     = map[syscall.GUID]int{}
	uiaReady    bool
)

func guidOf(s string) syscall.GUID {
	h := func(a, b int) uint64 { v, _ := strconv.ParseUint(s[a:b], 16, 64); return v }
	g := syscall.GUID{Data1: uint32(h(0, 8)), Data2: uint16(h(9, 13)), Data3: uint16(h(14, 18))}
	for k, at := range []int{19, 21, 24, 26, 28, 30, 32, 34} {
		g.Data4[k] = byte(h(at, at+2))
	}
	return g
}

func put[T any](p uintptr, v T) {
	if p != 0 {
		*(*T)(unsafe.Pointer(p)) = v
	}
}

// uiaGet finds the element of an interface pointer
func uiaGet(this uintptr) *uiaElement { return uiaByPtr[this] }

// uiaRef is an interface of the element, with a reference for the caller
func uiaRef(win *nativeWindow, id uint64, iface int) uintptr {
	k := uiaKey{win, id}
	e := uiaElements[k]
	if e == nil {
		e = &uiaElement{win: win, id: id}
		for i := range e.vtbls {
			e.vtbls[i] = uintptr(unsafe.Pointer(&uiaTables[i][0]))
			uiaByPtr[uintptr(unsafe.Pointer(&e.vtbls[i]))] = e
		}
		uiaElements[k] = e
	}
	e.refs++
	return e.ptr(iface)
}

func (e *uiaElement) ptr(iface int) uintptr { return uintptr(unsafe.Pointer(&e.vtbls[iface])) }

func (e *uiaElement) release() int {
	e.refs--
	if e.refs <= 0 {
		delete(uiaElements, uiaKey{e.win, e.id})
		for i := range e.vtbls {
			delete(uiaByPtr, e.ptr(i))
		}
		return 0
	}
	return e.refs
}

// node is what the element is now
func (e *uiaElement) node() (AccessNode, bool) {
	if e == nil || e.win.access == nil || e.win.platform.closed {
		return AccessNode{}, false
	}
	return e.win.access.AccessNode(e.id)
}

// do does the action after the caller has its answer: a press may open a
// dialog that waits
func (e *uiaElement) do(a AccessAction, text string) uintptr {
	n, ok := e.node()
	if !ok {
		return hrNoElement
	}
	if n.Disabled && a != AccessScrollTo {
		return hrNotEnabled
	}
	win, id := e.win, e.id
	Post(func() {
		if !win.platform.closed && win.access != nil {
			win.access.AccessDo(id, a, text)
		}
	})
	return 0
}

func bstr(s string) uintptr {
	u := utf16.Encode([]rune(s))
	if len(u) == 0 {
		u = []uint16{0}
		p, _, _ := procSysAllocStringLen.Call(uintptr(unsafe.Pointer(&u[0])), 0)
		return p
	}
	p, _, _ := procSysAllocStringLen.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)))
	return p
}

type uiaVariant struct {
	vt  uint16
	_   [3]uint16
	val uintptr
	_   uintptr
}

func vBool(on bool) uiaVariant {
	v := uiaVariant{vt: variantBool}
	if on {
		v.val = 0xFFFF
	}
	return v
}
func vInt(i int) uiaVariant       { return uiaVariant{vt: variantI4, val: uintptr(uint32(int32(i)))} }
func vString(s string) uiaVariant { return uiaVariant{vt: variantBSTR, val: bstr(s)} }
func vFloat(f float64) uiaVariant {
	return uiaVariant{vt: variantR8, val: uintptr(math.Float64bits(f))}
}

func triInt(t AccessTri) int {
	switch t {
	case AccessYes:
		return 1
	case AccessMixed:
		return 2 // ToggleState_Indeterminate
	}
	return 0
}

var uiaControlType = map[AccessRole]int{
	RoleWindow: 50032, RoleGroup: 50026, RoleText: 50020, RoleButton: 50000, RoleCheckBox: 50002, RoleRadio: 50013,
	RoleSlider: 50015, RoleEdit: 50004, RoleDocument: 50030, RoleComboBox: 50003, RoleList: 50008, RoleListItem: 50007,
	RoleTab: 50018, RoleTabItem: 50019, RoleMenuBar: 50010, RoleMenu: 50009, RoleMenuItem: 50011, RoleTable: 50028,
	RoleRow: 50029, RoleCell: 50020, RoleTree: 50023, RoleTreeItem: 50024, RoleProgress: 50012, RoleImage: 50006,
	RoleLink: 50005, RoleDialog: 50032, RoleToolBar: 50021, RoleStatusBar: 50017, RoleToolTip: 50022,
	RoleSpinner: 50016, RoleSplitter: 50038, RoleSeparator: 50038, RoleHeader: 50034, RoleCustom: 50025,
}

// uiaPatterns are the interfaces that stand for what can be done with it
var uiaPatterns = map[uintptr]int{
	10000: ifInvoke, 10001: ifSelection, 10002: ifValue, 10003: ifRange, 10005: ifExpand,
	10010: ifSelItem, 10015: ifToggle, 10017: ifScrollItem,
}

func (n *AccessNode) hasPattern(iface int) bool {
	switch iface {
	case ifInvoke:
		return n.Invoke && n.Checked == AccessNone && n.Role != RoleRadio
	case ifToggle:
		return n.Checked != AccessNone
	case ifValue:
		return n.HasValue
	case ifRange:
		return n.Range
	case ifSelItem:
		return n.Selected != AccessNone
	case ifSelection:
		return n.Role == RoleList || n.Role == RoleTable || n.Role == RoleTree || n.Role == RoleTab
	case ifExpand:
		return n.Expanded != AccessNone
	case ifScrollItem:
		return n.Role != RoleWindow
	}
	return false
}

// uiaInit makes the tables of the interfaces
func uiaInit() {
	if uiaReady {
		return
	}
	uiaReady = true
	procCoInitializeEx.Call(0, 2) // apartment-threaded
	for s, i := range map[string]int{
		"00000000-0000-0000-c000-000000000046": ifSimple,
		"d6dd68d1-86fd-4332-8666-9abedea2d24c": ifSimple,
		"f7063da8-8359-439c-9297-bbc5299a7d87": ifFragment,
		"620ce2a5-ab8f-40a9-86cb-de3c75599b58": ifRoot,
		"54fcb24b-e18e-47a2-b4d3-eccbe77599a2": ifInvoke,
		"56d00bd0-c4f4-433c-a836-1a52a57e0892": ifToggle,
		"c7935180-6fb3-4201-b174-7df73adbf64a": ifValue,
		"36dc7aef-33e6-4691-afe1-2be7274b3d33": ifRange,
		"2acad808-b2d4-452d-a407-91ff1ad167b2": ifSelItem,
		"fb8b03af-3bdf-48d4-bd36-1a65793be168": ifSelection,
		"d847d3a5-cab0-4a98-8c32-ecb45c59ad24": ifExpand,
		"2360c714-4bf1-4b26-ba65-9b21316127eb": ifScrollItem,
	} {
		uiaIIDs[guidOf(s)] = i
	}
	base := []uintptr{
		syscall.NewCallback(func(this, iid, out uintptr) uintptr { // QueryInterface
			put(out, uintptr(0))
			e := uiaGet(this)
			i, ok := uiaIIDs[*(*syscall.GUID)(unsafe.Pointer(iid))]
			if e == nil || !ok || i == ifRoot && e.id != 0 {
				return hrNoInterface
			}
			e.refs++
			put(out, e.ptr(i))
			return 0
		}),
		syscall.NewCallback(func(this uintptr) uintptr { // AddRef
			e := uiaGet(this)
			if e == nil {
				return 1
			}
			e.refs++
			return uintptr(e.refs)
		}),
		syscall.NewCallback(func(this uintptr) uintptr { // Release
			e := uiaGet(this)
			if e == nil {
				return 0
			}
			return uintptr(e.release())
		}),
	}
	// get makes a function that answers one question about the node
	get := func(f func(e *uiaElement, n *AccessNode, out uintptr) uintptr) uintptr {
		return syscall.NewCallback(func(this, out uintptr) uintptr {
			e := uiaGet(this)
			n, ok := e.node()
			if !ok || out == 0 {
				return hrNoElement
			}
			return f(e, &n, out)
		})
	}
	act := func(a AccessAction) uintptr {
		return syscall.NewCallback(func(this uintptr) uintptr {
			e := uiaGet(this)
			if e == nil {
				return hrNoElement
			}
			return e.do(a, "")
		})
	}
	no := syscall.NewCallback(func(this uintptr) uintptr { return hrInvalidOp })

	uiaTables[ifSimple] = append(base[:3:3],
		syscall.NewCallback(func(this, out uintptr) uintptr { // ProviderOptions
			put(out, int32(1|0x20)) // ServerSideProvider, UseComThreading
			return 0
		}),
		syscall.NewCallback(func(this, pattern, out uintptr) uintptr {
			put(out, uintptr(0))
			e := uiaGet(this)
			n, ok := e.node()
			if !ok {
				return hrNoElement
			}
			if i, ok := uiaPatterns[pattern&0xFFFFFFFF]; ok && n.hasPattern(i) {
				e.refs++
				put(out, e.ptr(i))
			}
			return 0
		}),
		syscall.NewCallback(func(this, prop, out uintptr) uintptr {
			put(out, uiaVariant{})
			e := uiaGet(this)
			n, ok := e.node()
			if !ok {
				return hrNoElement
			}
			put(out, e.property(&n, int(prop&0xFFFFFFFF)))
			return 0
		}),
		syscall.NewCallback(func(this, out uintptr) uintptr { // the window's own provider
			put(out, uintptr(0))
			if e := uiaGet(this); e != nil && e.id == 0 {
				hr, _, _ := procUiaHostProviderFromHwnd.Call(uintptr(e.win.hwnd), out)
				return hr
			}
			return 0
		}))

	uiaTables[ifFragment] = append(base[:3:3],
		syscall.NewCallback(func(this, dir, out uintptr) uintptr { // Navigate
			put(out, uintptr(0))
			e := uiaGet(this)
			if _, ok := e.node(); !ok {
				return hrNoElement
			}
			if id, ok := e.navigate(int(dir & 0xFFFFFFFF)); ok {
				put(out, uiaRef(e.win, id, ifFragment))
			}
			return 0
		}),
		syscall.NewCallback(func(this, out uintptr) uintptr { // GetRuntimeId
			put(out, uintptr(0))
			e := uiaGet(this)
			if e == nil {
				return hrNoElement
			}
			if e.id == 0 {
				return 0 // the window's
			}
			put(out, int32Array(uiaAppendRtID, int32(e.id), int32(e.id>>32)))
			return 0
		}),
		get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr { // BoundingRectangle
			var b [4]float64
			if e.id != 0 {
				s := e.win.Scale()
				p := point{int32(float64(n.Bounds.Min.X) * s), int32(float64(n.Bounds.Min.Y) * s)}
				procClientToScreen.Call(uintptr(e.win.hwnd), uintptr(unsafe.Pointer(&p)))
				b = [4]float64{float64(p.x), float64(p.y), float64(n.Bounds.Dx()) * s, float64(n.Bounds.Dy()) * s}
			}
			put(out, b)
			return 0
		}),
		syscall.NewCallback(func(this, out uintptr) uintptr { // GetEmbeddedFragmentRoots
			put(out, uintptr(0))
			return 0
		}),
		act(AccessSetFocus),
		syscall.NewCallback(func(this, out uintptr) uintptr { // FragmentRoot
			put(out, uintptr(0))
			e := uiaGet(this)
			if _, ok := e.node(); !ok {
				return hrNoElement
			}
			put(out, uiaRef(e.win, 0, ifRoot))
			return 0
		}))

	uiaFromPointCB = syscall.NewCallback(func(this, xBits, yBits, out uintptr) uintptr {
		put(out, uintptr(0))
		e := uiaGet(this)
		if _, ok := e.node(); !ok {
			return hrNoElement
		}
		x, y := math.Float64frombits(uint64(xBits)), math.Float64frombits(uint64(yBits))
		p := point{int32(x), int32(y)}
		procScreenToClient.Call(uintptr(e.win.hwnd), uintptr(unsafe.Pointer(&p)))
		id := e.win.access.AccessAt(e.win.toLogical(int(p.x)), e.win.toLogical(int(p.y)))
		put(out, uiaRef(e.win, id, ifFragment))
		return 0
	})
	uiaTables[ifRoot] = append(base[:3:3], uiaFromPointThunk,
		syscall.NewCallback(func(this, out uintptr) uintptr { // GetFocus
			put(out, uintptr(0))
			e := uiaGet(this)
			if _, ok := e.node(); !ok {
				return hrNoElement
			}
			if id := e.win.access.AccessFocus(); id != 0 {
				put(out, uiaRef(e.win, id, ifFragment))
			}
			return 0
		}))

	uiaTables[ifInvoke] = append(base[:3:3], act(AccessInvoke))
	uiaTables[ifToggle] = append(base[:3:3], act(AccessInvoke),
		get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr { put(out, int32(triInt(n.Checked))); return 0 }))
	setValue := syscall.NewCallback(func(this, text uintptr) uintptr {
		e := uiaGet(this)
		n, ok := e.node()
		if !ok {
			return hrNoElement
		}
		if !n.Editable {
			return hrInvalidOp
		}
		return e.do(AccessSetValue, utf16At(text))
	})
	readOnly := get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr {
		put(out, int32(1-boolInt(n.Editable)))
		return 0
	})
	uiaTables[ifValue] = append(base[:3:3], setValue,
		get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr { put(out, bstr(n.Value)); return 0 }),
		readOnly)
	uiaSetRangeCB = syscall.NewCallback(func(this, bits uintptr) uintptr {
		e := uiaGet(this)
		n, ok := e.node()
		if !ok {
			return hrNoElement
		}
		v := math.Float64frombits(uint64(bits))
		if !n.Editable || math.IsNaN(v) {
			return hrInvalidOp
		}
		if v < n.Min || v > n.Max {
			return hrInvalidArg
		}
		return e.do(AccessSetValue, strconv.FormatFloat(v, 'g', -1, 64))
	})
	num := func(f func(n *AccessNode) float64) uintptr {
		return get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr { put(out, f(n)); return 0 })
	}
	step := num(func(n *AccessNode) float64 { return (n.Max - n.Min) / 100 })
	uiaTables[ifRange] = append(base[:3:3], uiaSetRangeThunk,
		num(func(n *AccessNode) float64 { return n.Num }), readOnly,
		num(func(n *AccessNode) float64 { return n.Max }), num(func(n *AccessNode) float64 { return n.Min }), step, step)

	uiaTables[ifSelItem] = append(base[:3:3], act(AccessSelect), act(AccessSelect), no,
		get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr { put(out, int32(triInt(n.Selected))); return 0 }),
		get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr { // SelectionContainer
			put(out, uintptr(0))
			id := e.win.access.AccessParent(e.id)
			if p, ok := e.win.access.AccessNode(id); ok && p.hasPattern(ifSelection) {
				put(out, uiaRef(e.win, id, ifSimple))
			}
			return 0
		}))
	uiaTables[ifSelection] = append(base[:3:3],
		get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr {
			var sel []uintptr
			for _, id := range e.win.access.AccessChildren(e.id) {
				if k, ok := e.win.access.AccessNode(id); ok && k.Selected == AccessYes {
					sel = append(sel, uiaRef(e.win, id, ifSimple))
				}
			}
			arr, _, _ := procSafeArrayCreateVector.Call(variantUnknown, 0, uintptr(len(sel)))
			for i, p := range sel {
				at := int32(i)
				procSafeArrayPutElement.Call(arr, uintptr(unsafe.Pointer(&at)), p) // takes a reference
				uiaGet(p).release()
			}
			put(out, arr)
			return 0
		}),
		get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr { put(out, int32(0)); return 0 }),
		get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr { put(out, int32(0)); return 0 }))
	uiaTables[ifExpand] = append(base[:3:3], act(AccessExpand), act(AccessCollapse),
		get(func(e *uiaElement, n *AccessNode, out uintptr) uintptr { put(out, int32(triInt(n.Expanded))); return 0 }))
	uiaTables[ifScrollItem] = append(base[:3:3], act(AccessScrollTo))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func utf16At(p uintptr) string {
	if p == 0 {
		return ""
	}
	var u []uint16
	for {
		c := *(*uint16)(unsafe.Pointer(p))
		if c == 0 || len(u) > 1<<20 {
			return string(utf16.Decode(u))
		}
		u = append(u, c)
		p += 2
	}
}

func int32Array(vals ...int32) uintptr {
	arr, _, _ := procSafeArrayCreateVector.Call(variantI4, 0, uintptr(len(vals)))
	for i := range vals {
		at := int32(i)
		procSafeArrayPutElement.Call(arr, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&vals[i])))
	}
	return arr
}

// navigate is the neighbour: 0 the parent, 1 the next, 2 the previous, 3
// the first child, 4 the last
func (e *uiaElement) navigate(dir int) (uint64, bool) {
	a := e.win.access
	switch dir {
	case 3, 4:
		kids := a.AccessChildren(e.id)
		if len(kids) == 0 {
			return 0, false
		}
		if dir == 3 {
			return kids[0], true
		}
		return kids[len(kids)-1], true
	}
	if e.id == 0 {
		return 0, false // the window's are the system's
	}
	parent := a.AccessParent(e.id)
	if dir == 0 {
		return parent, true
	}
	kids := a.AccessChildren(parent)
	for i, id := range kids {
		if id == e.id {
			if dir == 1 {
				i++
			} else {
				i--
			}
			if i >= 0 && i < len(kids) {
				return kids[i], true
			}
		}
	}
	return 0, false
}

func (e *uiaElement) property(n *AccessNode, prop int) uiaVariant {
	none := uiaVariant{}
	if e.id == 0 { // the rest is what the system knows of the window
		switch prop {
		case 30003:
			return vInt(uiaControlType[RoleWindow])
		case 30005:
			return vString(n.Name)
		case 30024:
			return vString("vgoui")
		}
		return none
	}
	str := func(s string) uiaVariant {
		if s == "" {
			return none
		}
		return vString(s)
	}
	switch prop {
	case 30003:
		return vInt(uiaControlType[n.Role])
	case 30005:
		return vString(n.Name)
	case 30006:
		return str(n.Shortcut)
	case 30008:
		return vBool(n.Focused && e.win.foreground())
	case 30009:
		return vBool(n.Focusable || n.Focused)
	case 30010:
		return vBool(!n.Disabled)
	case 30011:
		return vString(strconv.FormatUint(e.id, 16))
	case 30013:
		return str(n.Help)
	case 30016, 30017:
		return vBool(true)
	case 30019:
		return vBool(n.Password)
	case 30025: // IsRequiredForForm
		return vBool(n.Required)
	case 30103: // IsDataValidForForm
		return vBool(!n.Invalid)
	case 30102: // AriaProperties
		if n.Invalid || n.Required {
			var p []string
			if n.Invalid {
				p = append(p, "invalid=true")
			}
			if n.Required {
				p = append(p, "required=true")
			}
			return vString(strings.Join(p, ";"))
		}
	case 30022:
		w, h := e.win.Size()
		b := n.Bounds
		return vBool(b.Empty() || (b.Max.X <= 0 || b.Max.Y <= 0 || b.Min.X >= w || b.Min.Y >= h) && n.Role != RoleMenuItem && n.Role != RoleListItem)
	case 30024:
		return vString("vgoui")
	case 30045:
		if n.HasValue {
			return vString(n.Value)
		}
	case 30047:
		if n.Range {
			return vFloat(n.Num)
		}
	case 30086:
		if n.Checked != AccessNone {
			return vInt(triInt(n.Checked))
		}
	case 30079:
		if n.Selected != AccessNone {
			return vBool(n.Selected == AccessYes)
		}
	case 30070:
		if n.Expanded != AccessNone {
			return vInt(triInt(n.Expanded))
		}
	case 30152:
		if n.Index > 0 {
			return vInt(n.Index)
		}
	case 30153:
		if n.Count > 0 {
			return vInt(n.Count)
		}
	case 30154:
		if n.Level > 0 {
			return vInt(n.Level)
		}
	case 30174:
		return vBool(n.Role == RoleDialog)
	}
	return none
}

func (c *nativeWindow) foreground() bool {
	h, _, _ := procGetForegroundWindow.Call()
	return h == uintptr(c.hwnd)
}

// getObject answers WM_GETOBJECT
func (c *nativeWindow) getObject(wParam, lParam uintptr) (uintptr, bool) {
	if int32(lParam) != uiaRootObject || c.access == nil || c.platform.closed || procUiaReturnRawElementProvider.Find() != nil {
		return 0, false
	}
	uiaInit()
	c.platform.uia = true
	p := uiaRef(c, 0, ifSimple)
	ret, _, _ := procUiaReturnRawElementProvider.Call(uintptr(c.hwnd), wParam, lParam, p)
	if e := uiaGet(p); e != nil {
		e.release()
	}
	return ret, true
}

// closeAccess: the window goes
func (c *nativeWindow) closeAccess() {
	if c.platform.uia {
		c.platform.uia = false
		procUiaReturnRawElementProvider.Call(uintptr(c.hwnd), 0, 0, 0)
	}
}

// AccessWanted tells whether a screen reader or the like listens
func (c *nativeWindow) AccessWanted() bool {
	if !c.platform.uia || procUiaClientsAreListening.Find() != nil {
		return false
	}
	on, _, _ := procUiaClientsAreListening.Call()
	return on&0xFFFFFFFF != 0
}

// AccessChanged tells the readers
func (c *nativeWindow) AccessChanged(ev AccessEvent, id uint64, text string) {
	if !c.platform.uia || c.access == nil {
		return
	}
	n, ok := c.access.AccessNode(id)
	if !ok {
		return
	}
	p := uiaRef(c, id, ifSimple)
	defer func() {
		if e := uiaGet(p); e != nil {
			e.release()
		}
	}()
	changed := func(prop uintptr, v uiaVariant) {
		var old uiaVariant
		procUiaRaisePropertyChanged.Call(p, prop, uintptr(unsafe.Pointer(&old)), uintptr(unsafe.Pointer(&v)))
		if v.vt == variantBSTR {
			procSysFreeString.Call(v.val)
		}
	}
	switch ev {
	case AccessFocusChanged:
		if id != 0 {
			procUiaRaiseAutomationEvent.Call(p, 20005)
		}
	case AccessNameChanged:
		changed(30005, vString(n.Name))
	case AccessValueChanged:
		if n.HasValue {
			changed(30045, vString(n.Value))
		}
		if n.Range {
			changed(30047, vFloat(n.Num))
		}
	case AccessCheckedChanged:
		changed(30086, vInt(triInt(n.Checked)))
	case AccessSelectedChanged:
		procUiaRaiseAutomationEvent.Call(p, 20012)
	case AccessExpandedChanged:
		changed(30070, vInt(triInt(n.Expanded)))
	case AccessTreeChanged:
		procUiaRaiseStructureChanged.Call(p, 2, 0, 0)
	case AccessSaid:
		if procUiaRaiseNotification.Find() == nil {
			s, id := bstr(text), bstr("vgoui")
			procUiaRaiseNotification.Call(p, 4, 3, s, id)
			procSysFreeString.Call(s)
			procSysFreeString.Call(id)
		}
	}
}

// The functions that take doubles come through a piece of assembler: a
// callback of Go gets only what is in the registers of integers.
var (
	uiaFromPointCB    uintptr
	uiaSetRangeCB     uintptr
	uiaFromPointThunk uintptr = uiaThunkAddr(0)
	uiaSetRangeThunk  uintptr = uiaThunkAddr(1)
)

func uiaFromPointAddr() uintptr
func uiaSetRangeAddr() uintptr

func uiaThunkAddr(k int) uintptr {
	if k == 0 {
		return uiaFromPointAddr()
	}
	return uiaSetRangeAddr()
}
