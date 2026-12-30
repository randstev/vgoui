package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"
)

// two columns of items moved by dragging: DropIndex says where they go
type board struct {
	cols  [2][]int
	drops [2]Drop
	hide  bool // the item dragged leaves its place
}

func (b *board) view(u *Ctx) {
	u.Weight(1).Row(func() {
		for k := range b.cols {
			u.ID(k, func() {
				u.Weight(1).Col(func() {
					u.Label(fmt.Sprintf("Column %d", k))
					u.Scroll("items", func() {
						d, n := b.drops[k], 0 // n counts the items but the one dragged
						gap := func() {
							if d.Payload != nil && d.At == n {
								u.Size(0, d.Size.Y).Label("gap")
							}
						}
						for _, it := range b.cols[k] {
							dragged := u.Dragging() == it
							if !dragged {
								gap()
								n++
							} else if b.hide {
								continue
							}
							u.ID(it, func() {
								u.Glide(it).Size(0, 40).Col(func() { u.Label(fmt.Sprintf("item %d", it)) })
								u.DragSource(it, "")
							})
						}
						gap()
					})
				})
				d := u.DropIndex()
				b.drops[k] = d
				if d.Dropped {
					it := d.Payload.(int)
					for m := range b.cols {
						b.cols[m] = slices.DeleteFunc(b.cols[m], func(x int) bool { return x == it })
					}
					b.cols[k] = slices.Insert(b.cols[k], d.At, it)
					b.drops[k] = Drop{}
				}
			})
		}
	})
	u.DragPreview(func() {
		if it, ok := u.Dragging().(int); ok {
			u.Label(fmt.Sprintf("moving %d", it))
		}
	})
}

// settle waits for what glides to come to its place
func settle(tt *Tester) {
	time.Sleep(glideTime + 20*time.Millisecond)
	tt.Tick()
}

func boxOf(t *testing.T, tt *Tester, s string) image.Rectangle {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q\n%s", s, tt.Dump())
	}
	return r
}

func TestDropIndex(t *testing.T) {
	b := &board{cols: [2][]int{{1, 2, 3}, {4, 5}}}
	tt := NewTester(Options{Width: 400, Height: 400}, b.view)
	defer tt.Close()
	r1 := boxOf(t, tt, "item 1")
	tt.Press(r1.Min.X+5, r1.Min.Y+5)
	tt.Move(r1.Min.X+5, r1.Min.Y+30)
	if tt.Ctx.Dragging() != 1 {
		t.Fatal("not dragging")
	}
	settle(tt) // the items make room
	// between 2 and 3 in its own column: after removing 1, at 1
	r3 := boxOf(t, tt, "item 3")
	tt.Move(r3.Min.X+5, r3.Min.Y+3)
	if b.drops[0].Payload != 1 || b.drops[0].At != 1 || b.drops[0].Size.Y != 40 {
		t.Fatalf("drop %+v", b.drops[0])
	}
	if !tt.Has("moving 1") || !tt.Has("gap") {
		t.Fatalf("no preview or gap\n%s", tt.Dump())
	}
	if p := boxOf(t, tt, "moving 1"); p.Min.X != r3.Min.X || p.Min.Y != r3.Min.Y-2 {
		t.Errorf("the preview at %v, the pointer took it at 5,5 of it: %v", p, r3.Min)
	}
	// in the other column after its last
	r5 := boxOf(t, tt, "item 5")
	tt.Move(r5.Min.X+5, r5.Max.Y+20)
	if b.drops[1].At != 2 || b.drops[0].Payload != nil {
		t.Fatalf("drops %+v", b.drops)
	}
	tt.Release(r5.Min.X+5, r5.Max.Y+20)
	if fmt.Sprint(b.cols) != "[[2 3] [4 5 1]]" {
		t.Fatalf("cols %v", b.cols)
	}
	if tt.Has("gap") || tt.Has("moving 1") {
		t.Errorf("left after the drop\n%s", tt.Dump())
	}
	// it glides from where it was let go to its place
	r := boxOf(t, tt, "item 1")
	settle(tt)
	r2 := boxOf(t, tt, "item 1")
	if r == r2 || r2.Min.Y <= r5.Max.Y-2 {
		t.Errorf("no glide: %v then %v", r, r2)
	}
	if tt.Ctx.animating {
		t.Error("still animating")
	}
}

func TestDropHidden(t *testing.T) {
	// the item dragged leaves its place: the drag goes on without it
	b := &board{cols: [2][]int{{1, 2, 3}, {4}}, hide: true}
	tt := NewTester(Options{Width: 400, Height: 400}, b.view)
	defer tt.Close()
	r2 := boxOf(t, tt, "item 2")
	tt.Press(r2.Min.X+5, r2.Min.Y+5)
	tt.Move(r2.Min.X+5, r2.Min.Y+40)
	if tt.Has("item 2") {
		t.Fatal("not hidden")
	}
	r4 := boxOf(t, tt, "item 4")
	tt.Move(r4.Min.X+5, r4.Min.Y+2)
	if tt.Ctx.Dragging() != 2 || b.drops[1].At != 0 {
		t.Fatalf("dragging %v, drop %+v", tt.Ctx.Dragging(), b.drops[1])
	}
	tt.Release(r4.Min.X+5, r4.Min.Y+2)
	if fmt.Sprint(b.cols) != "[[1 3] [2 4]]" {
		t.Fatalf("cols %v", b.cols)
	}
}

func TestDropAcross(t *testing.T) {
	items := []int{1, 2, 3, 4}
	var drop Drop
	tt := NewTester(Options{Width: 500, Height: 200}, func(u *Ctx) {
		u.Row(func() {
			for _, it := range items {
				u.ID(it, func() {
					u.Size(80, 40).Col(func() { u.Label(fmt.Sprint("tile ", it)) })
					u.DragSource(it, fmt.Sprint(it))
				})
			}
		})
		drop = u.DropIndex()
		if drop.Dropped {
			it := drop.Payload.(int)
			items = slices.DeleteFunc(items, func(x int) bool { return x == it })
			items = slices.Insert(items, drop.At, it)
		}
	})
	defer tt.Close()
	a, c := boxOf(t, tt, "tile 1"), boxOf(t, tt, "tile 4")
	tt.Drag(a.Min.X+5, a.Min.Y+5, c.Min.X+75, c.Min.Y+5) // the label is at the left of its tile
	if fmt.Sprint(items) != "[2 3 4 1]" {
		t.Fatalf("items %v", items)
	}
}

func TestDragScroll(t *testing.T) {
	n := 40
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Scroll("list", func() {
			for i := range n {
				u.ID(i, func() {
					u.Size(0, 30).Col(func() { u.Label(fmt.Sprint("row ", i)) })
					u.DragSource(i, "")
				})
			}
		})
	})
	defer tt.Close()
	r := boxOf(t, tt, "row 1")
	tt.Press(r.Min.X+5, r.Min.Y+5)
	tt.Move(r.Min.X+5, 282) // near the bottom
	for range 10 {
		time.Sleep(20 * time.Millisecond)
		tt.Tick()
	}
	st := scrollOf(tt.Ctx.states[tt.Ctx.shown.nodes[firstOf(tt.Ctx.shown, kScroll)].id].v)
	if st.off <= 0 {
		t.Fatal("it did not scroll")
	}
	tt.Move(r.Min.X+5, 150) // in the middle: it stops
	off := st.off
	time.Sleep(30 * time.Millisecond)
	tt.Tick()
	if st.off != off || tt.Ctx.animating {
		t.Errorf("it went on: %v then %v", off, st.off)
	}
	tt.Release(r.Min.X+5, 150)
}

func firstOf(t *tree, k kind) int32 {
	for i := range t.nodes {
		if t.nodes[i].kind == k {
			return int32(i)
		}
	}
	return -1
}

func TestScrollX(t *testing.T) {
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.ScrollX("board", func() {
			for i := range 6 {
				u.ID(i, func() {
					u.Size(150, 0).Col(func() {
						u.Label(fmt.Sprint("col ", i))
						u.Scroll("cards", func() {
							for k := range 30 {
								u.Label(fmt.Sprint("card ", k))
							}
						})
						u.Button(fmt.Sprint("add ", i))
					})
				})
			}
		})
	})
	defer tt.Close()
	sc := tt.Ctx.shown.nodes[firstOf(tt.Ctx.shown, kScroll)]
	if sc.r.Dy() < 280 || sc.cols < 6*150 {
		t.Fatalf("scroll %v content %d", sc.r, sc.cols)
	}
	// the columns are as high as the view: their buttons at the bottom
	a := boxOf(t, tt, "add 0")
	if a.Max.Y < 250 || a.Max.Y > sc.inner.Max.Y {
		t.Errorf("the button at %v in %v", a, sc.inner)
	}
	// the wheel on its background goes sideways; Shift+wheel on a column too
	tt.Move(5, sc.inner.Max.Y-2)
	before := boxOf(t, tt, "col 0")
	tt.Hold(Mods{Shift: true})
	tt.Move(a.Min.X+20, 120)
	tt.Wheel(-1)
	tt.Hold(Mods{})
	after := boxOf(t, tt, "col 0")
	if after.Min.X >= before.Min.X {
		t.Errorf("no sideways scroll: %v then %v", before, after)
	}
	// Tab to a button out of view shows it
	for range 12 {
		tt.Key(KeyTab, Mods{})
	}
	f := tt.Ctx.shown.find(tt.Ctx.focus)
	if f == nil || !f.r.In(sc.inner) && f.r.Max.X > sc.inner.Max.X {
		t.Errorf("the focus out of view: %v in %v\n%s", f, sc.inner, tt.Dump())
	}
}

func TestToastAction(t *testing.T) {
	undone := 0
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		if u.Button("Delete") {
			u.ToastAction("Card deleted", "Undo", func() { undone++ })
		}
	})
	defer tt.Close()
	tt.Click("Delete")
	if !tt.Has("Card deleted") {
		t.Fatal("no toast")
	}
	ui := boxOf(t, tt, "Card deleted")
	if !tt.Click("Undo") {
		t.Fatal("no Undo")
	}
	if undone != 1 || tt.Has("Card deleted") {
		t.Fatalf("undone %d, %v", undone, tt.Has("Card deleted"))
	}
	// a click on its text does nothing
	tt.Click("Delete")
	tt.ClickAt(ui.Min.X+10, ui.Min.Y+5)
	if undone != 1 || !tt.Has("Card deleted") {
		t.Fatal("the text undid")
	}
	if !strings.Contains(tt.Dump(), "toast") {
		t.Fatal("no toast in the dump")
	}
}

func TestDoubleClickedFocusable(t *testing.T) {
	dbl, box := 0, 0
	keys := 0
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Look(WidgetStyle{Fill: u.Theme().Field}).Padding(8).Col(func() {
			u.Label("Title")
			if u.DoubleClicked() {
				dbl++
			}
			u.Button("Edit")
		})
		u.Focusable()
		if u.DoubleClicked() {
			box++
		}
		if u.Focused() && u.Shortcut(KeyDown, Mods{}) {
			keys++
		}
	})
	defer tt.Close()
	r := boxOf(t, tt, "Title")
	tt.DoubleClickAt(r.Min.X+5, r.Min.Y+5)
	if dbl != 1 || box != 1 {
		t.Fatalf("double clicks %d %d", dbl, box)
	}
	tt.Key(KeyDown, Mods{})
	if keys != 1 {
		t.Fatal("the box has not the focus")
	}
	e := boxOf(t, tt, "Edit")
	tt.DoubleClickAt(e.Min.X+5, e.Min.Y+5)
	if dbl != 1 || box != 1 {
		t.Fatalf("a double click on the button: %d %d", dbl, box)
	}
}
