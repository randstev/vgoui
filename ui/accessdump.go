package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

var roleNames = map[platform.AccessRole]string{
	platform.RoleWindow: "window", platform.RoleGroup: "group", platform.RoleText: "text", platform.RoleButton: "button",
	platform.RoleCheckBox: "checkbox", platform.RoleRadio: "radio", platform.RoleSlider: "slider", platform.RoleEdit: "edit",
	platform.RoleDocument: "document", platform.RoleComboBox: "combobox", platform.RoleList: "list",
	platform.RoleListItem: "listitem", platform.RoleTab: "tablist", platform.RoleTabItem: "tab", platform.RoleMenuBar: "menubar",
	platform.RoleMenu: "menu", platform.RoleMenuItem: "menuitem", platform.RoleTable: "table", platform.RoleRow: "row",
	platform.RoleCell: "cell", platform.RoleTree: "tree", platform.RoleTreeItem: "treeitem", platform.RoleProgress: "progressbar",
	platform.RoleImage: "image", platform.RoleLink: "link", platform.RoleDialog: "dialog", platform.RoleToolBar: "toolbar",
	platform.RoleStatusBar: "statusbar", platform.RoleToolTip: "tooltip", platform.RoleSpinner: "spinner",
	platform.RoleSplitter: "splitter", platform.RoleSeparator: "separator", platform.RoleHeader: "header",
}

// AccessTree is the window as screen readers are told it: a line for each
// thing, its role, its name, its value and its states, indented by depth.
// For tests of what a blind user hears:
//
//	edit "E-mail" value="ann@" invalid required help="Enter an address like name@example.com"
//	checkbox "Tools" mixed
func (t *Tester) AccessTree() string {
	c := t.Ctx
	p := accessProvider{c: c}
	var b strings.Builder
	var walk func(id uint64, depth int)
	walk = func(id uint64, depth int) {
		n, ok := p.AccessNode(id)
		if !ok {
			return
		}
		b.WriteString(strings.Repeat("  ", depth))
		b.WriteString(roleNames[n.Role])
		if n.Name != "" {
			fmt.Fprintf(&b, " %q", n.Name)
		}
		if n.HasValue && n.Value != "" && n.Value != n.Name && !n.Password {
			fmt.Fprintf(&b, " value=%q", n.Value)
		}
		if n.Range {
			b.WriteString(" num=" + strconv.FormatFloat(n.Num, 'g', 6, 64))
		}
		tri := func(v platform.AccessTri, yes, no string) {
			switch v {
			case platform.AccessYes:
				b.WriteString(" " + yes)
			case platform.AccessNo:
				if no != "" {
					b.WriteString(" " + no)
				}
			case platform.AccessMixed:
				b.WriteString(" mixed")
			}
		}
		tri(n.Checked, "checked", "unchecked")
		tri(n.Selected, "selected", "")
		tri(n.Expanded, "expanded", "collapsed")
		if n.Index > 0 {
			fmt.Fprintf(&b, " %d/%d", n.Index, n.Count)
		}
		for _, s := range []struct {
			on   bool
			name string
		}{{n.Disabled, "disabled"}, {n.Focused, "focused"}, {n.Invalid, "invalid"}, {n.Required, "required"}, {n.Password, "password"}} {
			if s.on {
				b.WriteString(" " + s.name)
			}
		}
		if n.Shortcut != "" {
			fmt.Fprintf(&b, " key=%q", n.Shortcut)
		}
		if n.Help != "" && n.Help != n.Name {
			fmt.Fprintf(&b, " help=%q", n.Help)
		}
		b.WriteByte('\n')
		for _, ch := range p.AccessChildren(id) {
			walk(ch, depth+1)
		}
	}
	walk(0, 0)
	return b.String()
}

// Said returns what screen readers were told to say by Announce (and by
// FocusInvalid, and as an error shows) since the last call
func (t *Tester) Said() []string {
	f := &t.Ctx.forms
	s := f.said
	f.said = nil
	return s
}
