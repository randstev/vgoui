package ui

import (
	"strings"
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

// accFind is the thing of the role and the name that a screen reader finds
func accFind(p accessProvider, role platform.AccessRole, name string) platform.AccessNode {
	var res platform.AccessNode
	var walk func(id uint64)
	walk = func(id uint64) {
		for _, ch := range p.AccessChildren(id) {
			n, ok := p.AccessNode(ch)
			if ok && n.Role == role && n.Name == name && res.ID == 0 {
				res = n
			}
			walk(ch)
		}
	}
	walk(0)
	return res
}

func TestAccess(t *testing.T) {
	var (
		clicks, sel, tab int
		on               bool
		vol              = 30.0
		name             = "Ann"
		secret           = "xyz"
		key              string
		table            = Table{Columns: []Column{{Title: "Name", Width: 100}, {Title: "Age", Width: 60}}}
	)
	tt := NewTester(Options{Width: 500, Height: 900, Title: "Window"}, func(u *Ctx) {
		u.MenuBar(func() {
			u.Menu("&File", func() { u.MenuItem("&Open", "Ctrl+O") })
		})
		u.Tabs("tabs", &tab, []string{"One", "Two"})
		u.Grid(2, []float64{0, 1}, func() {
			u.Label("Name:")
			u.TextBox("name", &name)
			u.Label("Secret:")
			u.Password("secret", &secret)
			u.Label("Volume:")
			u.Slider("volume", &vol, 0, 100, 1)
		})
		u.Checkbox("Loud", &on)
		if u.Button("Press") {
			clicks++
		}
		u.Enabled(false).Button("Grey")
		u.Size(0, 120).List("list", 3, &sel, func(i int) { u.Labelf("row %d", i) })
		u.Size(0, 120).Table("table", &table, 2, func(row, col int) { u.Labelf("%d-%d", row, col) })
		u.Size(0, 120).Tree("tree", &key, func() {
			u.TreeItem("a", "Animals", func() { u.TreeItem("cat", "Cat", nil) })
		})
	})
	defer tt.Close()
	tt.w.Reader = true
	tt.Render()
	p := accessProvider{c: tt.Ctx}
	get := func(role platform.AccessRole, name string) platform.AccessNode {
		t.Helper()
		n := accFind(p, role, name)
		if n.ID == 0 {
			t.Fatalf("no %d %q\n%s", role, name, tt.Dump())
		}
		return n
	}
	do := func(n platform.AccessNode, a platform.AccessAction, text string) {
		t.Helper()
		if !p.AccessDo(n.ID, a, text) {
			t.Fatalf("%q does not do %d", n.Name, a)
		}
		tt.Render()
	}

	if r, _ := p.AccessNode(0); r.Role != platform.RoleWindow || r.Name != "Window" {
		t.Fatalf("the window: %+v", r)
	}
	press := get(platform.RoleButton, "Press")
	if !press.Invoke || press.Bounds.Empty() {
		t.Fatalf("the button: %+v", press)
	}
	c := press.Bounds.Min.Add(press.Bounds.Size().Div(2))
	if p.AccessAt(c.X, c.Y) != press.ID {
		t.Fatal("the button is not at its place")
	}
	if p.AccessParent(press.ID) != 0 {
		t.Fatal("the button is not in the window")
	}
	do(press, platform.AccessInvoke, "")
	if clicks != 1 {
		t.Fatalf("pressed %d times", clicks)
	}
	if grey := get(platform.RoleButton, "Grey"); !grey.Disabled || p.AccessDo(grey.ID, platform.AccessInvoke, "") {
		t.Fatal("a disabled button was pressed")
	}

	box := get(platform.RoleCheckBox, "Loud")
	if box.Checked != platform.AccessNo {
		t.Fatalf("the check box: %+v", box)
	}
	tt.w.AccessEvents = nil
	do(box, platform.AccessInvoke, "")
	if !on || get(platform.RoleCheckBox, "Loud").Checked != platform.AccessYes {
		t.Fatal("not checked")
	}
	told := false
	for _, e := range tt.w.AccessEvents {
		told = told || e.Event == platform.AccessCheckedChanged && e.ID == box.ID
	}
	if !told {
		t.Fatalf("the readers were not told: %+v", tt.w.AccessEvents)
	}

	edit := get(platform.RoleEdit, "Name")
	if edit.Value != "Ann" || !edit.Editable {
		t.Fatalf("the text box: %+v", edit)
	}
	do(edit, platform.AccessSetValue, "Bob")
	if name != "Bob" || p.AccessFocus() != edit.ID {
		t.Fatalf("set to %q", name)
	}
	do(edit, platform.AccessSetValue, "")
	if name != "" {
		t.Fatalf("cleared to %q", name)
	}
	if s := get(platform.RoleEdit, "Secret"); !s.Password || strings.Trim(s.Value, "•") != "" {
		t.Fatalf("a password is told: %+v", s)
	}
	s := get(platform.RoleSlider, "Volume")
	if !s.Range || s.Num != 30 || s.Max != 100 {
		t.Fatalf("the slider: %+v", s)
	}
	do(s, platform.AccessSetValue, "55")
	if vol != 55 {
		t.Fatalf("the slider is at %v", vol)
	}
	if p.AccessDo(s.ID, platform.AccessSetValue, "loud") {
		t.Fatal("the slider took a word")
	}

	do(get(platform.RoleTabItem, "Two"), platform.AccessSelect, "")
	if tab != 1 {
		t.Fatalf("the tab %d", tab)
	}
	row := get(platform.RoleListItem, "row 2")
	if row.Index != 3 || row.Count != 3 {
		t.Fatalf("the row: %+v", row)
	}
	do(row, platform.AccessSetFocus, "")
	if sel != 2 || p.AccessFocus() != row.ID {
		t.Fatalf("the row %d", sel)
	}
	if cell := get(platform.RoleCell, "1-0"); cell.Help != "Name" {
		t.Fatalf("the cell: %+v", cell)
	}

	do(get(platform.RoleTreeItem, "Animals"), platform.AccessExpand, "")
	if cat := get(platform.RoleTreeItem, "Cat"); cat.Level != 2 {
		t.Fatalf("the cat: %+v", cat)
	}
	do(get(platform.RoleTreeItem, "Animals"), platform.AccessCollapse, "")
	if accFind(p, platform.RoleTreeItem, "Cat").ID != 0 {
		t.Fatal("not folded")
	}

	menu := get(platform.RoleMenuItem, "File")
	do(menu, platform.AccessExpand, "")
	if it := get(platform.RoleMenuItem, "Open"); it.Shortcut != shownShortcut("Ctrl+O") {
		t.Fatalf("the item: %+v", it)
	}
	do(menu, platform.AccessCollapse, "")
	if accFind(p, platform.RoleMenuItem, "Open").ID != 0 {
		t.Fatal("the menu is still open")
	}

	if _, ok := p.AccessNode(12345); ok || p.AccessDo(12345, platform.AccessInvoke, "") {
		t.Fatal("what is not there answers")
	}
}

// Behind a dialog nothing is pressed, and a toast is said
func TestAccessDialog(t *testing.T) {
	open, clicks := false, 0
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		if u.Button("Behind") {
			clicks++
		}
		if u.Button("Say") {
			u.Toast("Hello")
		}
		u.Message("m", "Title", "Text", &open)
	})
	defer tt.Close()
	tt.w.Reader = true
	tt.Render()
	p := accessProvider{c: tt.Ctx}
	tt.Click("Say")
	said := false
	for _, e := range tt.w.AccessEvents {
		said = said || e.Event == platform.AccessSaid && e.Text == "Hello"
	}
	if !said {
		t.Fatalf("not said: %+v", tt.w.AccessEvents)
	}
	behind := accFind(p, platform.RoleButton, "Behind")
	open = true
	tt.Ctx.Wake()
	tt.Settle()
	tt.Render()
	if accFind(p, platform.RoleDialog, "Title").ID == 0 {
		t.Fatal(tt.Dump())
	}
	if p.AccessDo(behind.ID, platform.AccessInvoke, "") || clicks != 0 {
		t.Fatal("pressed behind the dialog")
	}
	if !p.AccessDo(accFind(p, platform.RoleButton, "OK").ID, platform.AccessInvoke, "") || open {
		t.Fatal("the dialog is still open")
	}
}
