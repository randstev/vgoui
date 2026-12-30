package ui

import (
	"fmt"
	"strings"
	"testing"
)

// a wrapping editor given another document of the same version and size
func TestEditorSwapDocs(t *testing.T) {
	a := NewTextDoc(strings.Repeat("long words here ", 20) + "\nx")
	b := NewTextDoc("ab\ncd")
	cur := a
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Editor("ed", cur, &EditorOptions{Wrap: true})
	})
	defer tt.Close()
	tt.Ctx.Wake()
	tt.Settle()
	cur = b
	r, _ := tt.Find("ed")
	tt.ClickAt(r.Min.X+40, r.Min.Y+30) // hung before
	tt.Type("z")
	if !strings.Contains(b.Text(), "z") {
		t.Fatal(b.Text())
	}
}

func TestTableRightPressOwnRows(t *testing.T) {
	ta, tb := &Table{Columns: []Column{{Title: "A"}}}, &Table{Columns: []Column{{Title: "B"}}}
	tt := NewTester(Options{Width: 600, Height: 300}, func(u *Ctx) {
		u.Row(func() {
			u.Table("a", ta, 10, func(r, c int) { u.Labelf("a%d", r) })
			u.Table("b", tb, 10, func(r, c int) { u.Labelf("b%d", r) })
		})
	})
	defer tt.Close()
	r, _ := tt.Find("b3")
	tt.RightClickAt(r.Min.X+2, r.Min.Y+2)
	if !tb.IsSelected(3) || len(ta.SelectedRows()) != 0 {
		t.Fatalf("a %v b %v", ta.SelectedRows(), tb.SelectedRows())
	}
}

func TestTreeSameKeysInFolders(t *testing.T) {
	sel := ""
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Tree("t", &sel, func() {
			for _, top := range []string{"a", "b"} {
				u.Expanded(true).TreeItem(top, top, func() {
					u.TreeItem("src", "src", func() { u.TreeItem("f", "f", nil) })
				})
			}
		})
	})
	defer tt.Close()
	if d := tt.Ctx.Stats().DupIDs; d != 0 {
		t.Fatalf("%d duplicate ids", d)
	}
}

func TestComboInShortWindow(t *testing.T) {
	items := make([]string, 10)
	for i := range items {
		items[i] = fmt.Sprintf("item%d", i)
	}
	sel := 0
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) { u.Combo("c", &sel, items) })
	defer tt.Close()
	tt.Click("c")
	tt.Key(KeyEnd, Mods{})
	var pop *node
	for k := range tt.Ctx.shown.nodes {
		if tt.Ctx.shown.nodes[k].kind == kPopup {
			pop = &tt.Ctx.shown.nodes[k]
		}
	}
	r, ok := tt.Find("item9")
	if pop == nil || !ok || !r.In(pop.r) {
		t.Fatalf("item9 %v not in %v", r, pop)
	}
}

func TestNumberShowsValue(t *testing.T) {
	v := 1.0
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) {
		u.Number("n", &v, 0, 10, 1)
		u.Button("other")
	})
	defer tt.Close()
	tt.Click("value")
	tt.Key(KeyA, Mods{Ctrl: true})
	tt.Type("2.4")
	tt.Click("other")
	n := tt.Ctx.shown.find(tt.Ctx.shown.nodes[0].id)
	_ = n
	if v != 2 {
		t.Fatalf("v %v", v)
	}
	if _, ok := tt.Find("value"); !ok {
		t.Fatal()
	}
	for _, m := range tt.Ctx.shown.nodes {
		if m.kind == kTextBox && m.text != "2" {
			t.Fatalf("text %q for %v", m.text, v)
		}
	}
}

// a list and a table record their visible rows and columns for the size they
// are placed at, from the first frame on and when the window grows: they
// took a size of their own while they had none
func TestVirtualFirstFrame(t *testing.T) {
	sel := -1
	tb := &Table{Columns: []Column{
		{Title: "A", Width: 260}, {Title: "B", Width: 90}, {Title: "C", Width: 80}, {Title: "D", Width: 140},
	}}
	tt := NewTester(Options{Width: 900, Height: 500}, func(u *Ctx) {
		u.Weight(1).Row(func() {
			u.Size(200, 0).List("list", 100, &sel, func(i int) { u.Labelf("item %d", i) })
			u.Weight(1).Table("table", tb, 100, func(r, c int) { u.Labelf("%c%d", 'a'+c, r) })
		})
	})
	defer tt.Close()
	for _, s := range []string{"item 12", "d0", "a14", "d14"} {
		if _, ok := tt.Find(s); !ok {
			t.Errorf("first frame: no %q", s)
		}
	}
	tt.Resize(900, 800)
	for _, s := range []string{"item 25", "d25"} {
		if _, ok := tt.Find(s); !ok {
			t.Errorf("after growing: no %q", s)
		}
	}
}
