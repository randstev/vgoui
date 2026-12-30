package ui

import (
	"bytes"
	"testing"
)

// A menu at the edge of the screen lies in a window of its own: the item
// under the pointer is lit there too
func TestMenuAtEdge(t *testing.T) {
	var dark, bar bool
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.MenuBar(func() {
			u.Menu("&File", func() { u.MenuItem("New", "") })
			u.Menu("&View", func() {
				u.MenuCheck("Dark theme", "", &dark)
				u.MenuCheck("Status bar", "", &bar)
				u.Menu("Sort", func() { u.MenuItem("By name", "") })
			})
		})
	})
	defer tt.Close()
	tt.w.Move(1920-110, 300)
	tt.Click("View")
	if !tt.Ctx.anyPopout() {
		t.Fatal("not in its own window\n" + tt.Dump())
	}
	var last []byte
	for _, s := range []string{"Dark theme", "Status bar", "Sort"} {
		r, _ := tt.Find(s)
		tt.Move((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
		n := tt.Ctx.shown.find(tt.Ctx.hot)
		if n == nil || n.text != s || !n.on {
			t.Fatalf("%s is not lit: %+v\n%s", s, n, tt.Dump())
		}
		pix := tt.Render().Pix
		if bytes.Equal(pix, last) {
			t.Fatalf("%s: the same picture", s)
		}
		last = pix
	}
}
