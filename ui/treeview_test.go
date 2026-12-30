package ui

import (
	"fmt"
	"testing"
)

func TestTreeView(t *testing.T) {
	sel := ""
	reads := 0
	activated := ""
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Tree("files", &sel, func() {
			u.Expanded(true).TreeItem("src", "src", func() {
				reads++
				for i := range 3 {
					k := fmt.Sprintf("src/f%d.go", i)
					if u.TreeItem(k, fmt.Sprintf("f%d.go", i), nil) {
						activated = k
					}
				}
			})
			u.TreeItem("docs", "docs", func() {
				u.TreeItem("docs/a.md", "a.md", nil)
			})
			u.TreeItem("README", "README", nil)
		})
	})
	defer tt.Close()
	items := func() []string {
		var ks []string
		for _, n := range tt.Ctx.shown.nodes {
			if n.kind == kTreeItem {
				ks = append(ks, n.key)
			}
		}
		return ks
	}
	if got := fmt.Sprint(items()); got != "[src src/f0.go src/f1.go src/f2.go docs README]" {
		t.Fatalf("items %s", got)
	}
	if !tt.Click("docs") || sel != "docs" {
		t.Fatalf("click: sel %q", sel)
	}
	tt.Key(KeyRight, Mods{})
	if got := fmt.Sprint(items()); got != "[src src/f0.go src/f1.go src/f2.go docs docs/a.md README]" {
		t.Fatalf("right opens: %s", got)
	}
	tt.Key(KeyRight, Mods{})
	if sel != "docs/a.md" {
		t.Fatalf("right goes in: %q", sel)
	}
	tt.Key(KeyLeft, Mods{})
	if sel != "docs" {
		t.Fatalf("left goes out: %q", sel)
	}
	tt.Key(KeyHome, Mods{})
	tt.Key(KeyLeft, Mods{}) // closes src
	if got := fmt.Sprint(items()); got != "[src docs docs/a.md README]" {
		t.Fatalf("left closes: %s", got)
	}
	r0 := reads
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyDown, Mods{})
	if reads != r0 {
		t.Fatal("closed children were read")
	}
	if sel != "docs/a.md" {
		t.Fatalf("down: %q", sel)
	}
	// a click on the arrow opens; a double click activates
	r, _ := tt.Find("src")
	tt.ClickAt(r.Min.X+4+treeIndent/2, r.Min.Y+r.Dy()/2)
	if len(items()) != 7 {
		t.Fatalf("arrow: %v", items())
	}
	r, _ = tt.Find("src/f1.go")
	tt.DoubleClickAt(r.Min.X+60, r.Min.Y+5)
	if activated != "src/f1.go" || sel != "src/f1.go" {
		t.Fatalf("double click: %q %q", activated, sel)
	}
}
