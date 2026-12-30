package platform

import "image"

// AccessProvider tells the screen readers what is in a window, see
// Window.SetAccess. All the methods are called on the UI thread. The id 0 is
// the window itself.
type AccessProvider interface {
	// AccessNode returns what the id is; false: it is no more
	AccessNode(id uint64) (AccessNode, bool)
	// AccessChildren are the ids in it, in order
	AccessChildren(id uint64) []uint64
	AccessParent(id uint64) uint64
	// AccessAt is the deepest at the point of the client area, logical
	AccessAt(x, y int) uint64
	AccessFocus() uint64
	// AccessDo does something with it; false: it cannot
	AccessDo(id uint64, a AccessAction, text string) bool
}

// AccessRole is what a thing in the window is
type AccessRole int

const (
	RoleNone AccessRole = iota
	RoleWindow
	RoleGroup
	RoleText
	RoleButton
	RoleCheckBox
	RoleRadio
	RoleSlider
	RoleEdit
	RoleDocument
	RoleComboBox
	RoleList
	RoleListItem
	RoleTab
	RoleTabItem
	RoleMenuBar
	RoleMenu
	RoleMenuItem
	RoleTable
	RoleRow
	RoleCell
	RoleTree
	RoleTreeItem
	RoleProgress
	RoleImage
	RoleLink
	RoleDialog
	RoleToolBar
	RoleStatusBar
	RoleToolTip
	RoleSpinner
	RoleSplitter
	RoleSeparator
	RoleHeader
	RoleCustom
)

// AccessTri is yes, no, or that there is no such thing
type AccessTri int8

const (
	AccessNone AccessTri = iota
	AccessNo
	AccessYes
	AccessMixed // a checkbox neither on nor off
)

// AccessNode is a thing in a window
type AccessNode struct {
	ID        uint64
	Role      AccessRole
	Name      string
	Help      string
	Shortcut  string
	Value     string
	HasValue  bool // there is a Value
	Editable  bool // AccessSetValue changes it
	Password  bool
	Bounds    image.Rectangle // in the client area, logical
	Disabled  bool
	Focusable bool
	Focused   bool
	Invoke    bool // AccessInvoke presses it
	Checked   AccessTri
	Selected  AccessTri
	Expanded  AccessTri
	Range     bool // Num lies in Min..Max
	Num       float64
	Min, Max  float64
	Index     int // in a list: 1..Count; 0 unknown
	Count     int
	Level     int
	Invalid   bool // a field whose value is wrong: Help says why
	Required  bool // a field that must be filled

	// Of what has a text in Value: the caret and the other end of the
	// selection, in bytes
	Caret, Anchor int
}

// AccessAction is what a screen reader asks to do
type AccessAction int

const (
	AccessInvoke AccessAction = iota
	AccessSetFocus
	AccessSetValue
	AccessSelect
	AccessExpand
	AccessCollapse
	AccessScrollTo
	AccessSetCaret // text is the byte, in decimal
)

// AccessEvent is what changed
type AccessEvent int

const (
	AccessFocusChanged AccessEvent = iota
	AccessNameChanged
	AccessValueChanged
	AccessCheckedChanged
	AccessSelectedChanged
	AccessExpandedChanged
	AccessTreeChanged
	AccessUnselected
	AccessEnabledChanged
	AccessCaretChanged
	AccessSaid // a message for the reader to say, text
)
