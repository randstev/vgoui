package ui

import (
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

// The readers know where the caret is, and may move it
func TestAccessCaret(t *testing.T) {
	name := "мир"
	doc := NewTextDoc("one\nдва\nthree")
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.TextBox("name", &name)
		u.Editor("ed", doc, &EditorOptions{})
	})
	defer tt.Close()
	tt.w.Reader = true
	p := accessProvider{tt.Ctx, nil}
	node := func(r platform.AccessRole) platform.AccessNode {
		t.Helper()
		for _, n := range p.tree().nodes {
			if n.Role == r {
				return n.AccessNode
			}
		}
		t.Fatal("none of", r)
		return platform.AccessNode{}
	}
	tt.Click("name")
	tt.Key(KeyEnd, Mods{})
	tt.w.AccessEvents = nil
	tt.Key(KeyLeft, Mods{Shift: true})
	if n := node(platform.RoleEdit); n.Caret != 4 || n.Anchor != 6 {
		t.Fatalf("the caret at %d, the anchor at %d", n.Caret, n.Anchor)
	}
	told := 0
	for _, e := range tt.w.AccessEvents {
		if e.Event == platform.AccessCaretChanged {
			told++
		}
	}
	if told != 1 {
		t.Fatalf("told %d times", told)
	}
	if !p.AccessDo(node(platform.RoleEdit).ID, platform.AccessSetCaret, "2") {
		t.Fatal("the caret did not move")
	}
	if n := node(platform.RoleEdit); n.Caret != 2 || n.Anchor != 2 {
		t.Fatalf("the caret at %d, the anchor at %d", n.Caret, n.Anchor)
	}
	ed := node(platform.RoleDocument).ID
	for _, x := range []struct {
		at   string
		want Pos
	}{{"0", Pos{0, 0}}, {"3", Pos{0, 3}}, {"4", Pos{1, 0}}, {"10", Pos{1, 6}}, {"13", Pos{2, 2}}} {
		if !p.AccessDo(ed, platform.AccessSetCaret, x.at) {
			t.Fatal("the caret did not move")
		}
		if _, at := doc.Selection(); at != x.want {
			t.Errorf("at %s: %v", x.at, at)
		}
		if n := node(platform.RoleDocument); docOffset(n.Value, x.want) != n.Caret {
			t.Errorf("at %s: the caret at %d", x.at, n.Caret)
		}
	}
	if p.AccessDo(ed, platform.AccessSetCaret, "99") || p.AccessDo(ed, platform.AccessSetCaret, "x") {
		t.Error("out of the text")
	}
}
