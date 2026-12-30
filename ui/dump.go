package ui

import (
	"fmt"
	"image/png"
	"os"
	"strconv"
	"strings"

	"github.com/randstev/vgoui/internal/platform"
)

var kindNames = map[kind]string{
	kRoot: "window", kCol: "col", kRow: "row", kGrid: "grid", kScroll: "scroll", kSplit: "split", kPane: "pane",
	kLabel: "label", kButton: "button", kCheck: "checkbox", kRadio: "radio", kSlider: "slider", kTextBox: "textbox",
	kCombo: "combo", kTabs: "tabs", kSeparator: "separator", kSpacer: "spacer", kList: "list", kListRow: "list-row",
	kPopup: "popup", kPopupItem: "popup-item", kMenuBar: "menubar", kMenuTitle: "menu-title", kMenu: "menu",
	kMenuItem: "menu-item", kMenuSep: "menu-separator", kBackdrop: "modal", kDialog: "dialog", kTooltip: "tooltip",
	kEditor: "editor", kTable: "table", kTableRow: "table-row", kTableCell: "cell", kTree: "tree", kTreeItem: "tree-item",
	kCanvas: "canvas", kText: "text", kProgress: "progress", kImage: "image", kIconButton: "icon-button",
	kSwitch: "switch", kToggle: "toggle-button", kSegments: "segments", kLink: "link", kIcon: "icon", kGroup: "group",
	kFoldout: "foldout", kToolbar: "toolbar", kStatusBar: "statusbar", kWrap: "wrap", kSpinner: "spinner",
	kPopover: "popover", kToast: "toast", kDragLabel: "drag-label", kTabBar: "tabbar", kSwatch: "color-button", kDay: "day", kTableHead: "column",
	kAvatar: "avatar", kBadge: "badge", kRich: "rich-text", kStack: "stack", kVirtual: "virtual", kTabStrip: "tabstrip", kSteps: "steps",
}

// Dump is the window as text, a line for each widget: its kind, its text
// or its id, its box "x,y wxh", its state. For tests and for whoever cannot
// see the picture.
//
//	window 0,0 320x160
//	  textbox "name" 10,10 300x26 text="World" focused
//	  button "Greet" 10,42 58x26
func (t *Tester) Dump() string {
	c := t.Ctx
	tr := c.shown
	var b strings.Builder
	var walk func(i int32, depth int)
	walk = func(i int32, depth int) {
		n := &tr.nodes[i]
		b.WriteString(strings.Repeat("  ", depth))
		name := kindNames[n.kind]
		if i == rootOverlay {
			name = "overlay"
		}
		b.WriteString(name)
		label := n.key
		if label == "" || strings.HasPrefix(label, "#") || n.kind == kPopupItem {
			label = n.text
		}
		if label != "" {
			fmt.Fprintf(&b, " %q", label)
		}
		fmt.Fprintf(&b, " %d,%d %dx%d", n.r.Min.X, n.r.Min.Y, n.r.Dx(), n.r.Dy())
		if n.text != label && n.text != splitLabel(label) {
			fmt.Fprintf(&b, " text=%q", n.text)
		}
		switch n.kind {
		case kCheck, kRadio, kSwitch, kToggle, kListRow, kTableRow, kDay, kPopupItem, kFoldout:
			if n.on {
				b.WriteString(" on")
			}
		case kIconButton:
			if n.on {
				b.WriteString(" on")
			}
		case kSlider, kProgress:
			b.WriteString(" value=" + strconv.FormatFloat(n.val, 'g', 4, 64))
		case kTabs, kSegments, kTabBar, kCombo, kTabStrip, kSteps:
			fmt.Fprintf(&b, " items=%q selected=%d", n.items, n.ival)
		case kEditor:
			if v, ok := n.ext.(*editorView); ok {
				fmt.Fprintf(&b, " lines=%d caret=%d:%d", v.total, v.caret.Line, v.caret.Col)
			}
			if v, ok := n.ext.(*richEditView); ok {
				fmt.Fprintf(&b, " rich paragraphs=%d caret=%d:%d", len(v.doc.paras), v.doc.caret.Line, v.doc.caret.Col)
			}
		case kTable:
			if v, ok := n.ext.(*tableView); ok {
				fmt.Fprintf(&b, " rows=%d cursor=%d", v.rows, v.cursor)
			}
		case kCanvas:
			if p, ok := n.ext.(*Painter); ok {
				fmt.Fprintf(&b, " drawn=%d", len(p.ops))
			}
		case kCustom:
			b.WriteString(dumpCustom(n))
		}
		if n.flags&fDisabled != 0 {
			b.WriteString(" disabled")
		}
		if n.mark&mMixed != 0 {
			b.WriteString(" mixed")
		}
		if n.err != "" {
			fmt.Fprintf(&b, " invalid=%q", n.err)
		}
		if c.focus == n.id {
			b.WriteString(" focused")
		}
		if n.tip != "" && n.tip != label {
			fmt.Fprintf(&b, " tip=%q", n.tip)
		}
		b.WriteByte('\n')
		tr.children(i, func(ch int32) { walk(ch, depth+1) })
	}
	walk(rootMain, 0)
	if tr.nodes[rootOverlay].first >= 0 {
		walk(rootOverlay, 0)
	}
	return b.String()
}

// SavePNG writes the picture of the window to a file
func (t *Tester) SavePNG(name string) error {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	if err := png.Encode(f, t.Render()); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// MiddleClickAt clicks the middle button at (x, y)
func (t *Tester) MiddleClickAt(x, y int) {
	t.mouseMove(x, y)
	t.mouseDown(platform.MouseButtonMiddle, x, y)
	t.mouseUp(platform.MouseButtonMiddle, x, y)
}

// Press presses the left button at (x, y) and keeps it; see Move, Release
func (t *Tester) Press(x, y int) {
	t.mouseMove(x, y)
	t.mouseDown(platform.MouseButtonLeft, x, y)
}

// Release releases the left button at (x, y)
func (t *Tester) Release(x, y int) { t.mouseUp(platform.MouseButtonLeft, x, y) }

// Has tells whether a widget with the text, the label or the id is shown
func (t *Tester) Has(s string) bool {
	_, ok := t.Find(s)
	return ok
}
