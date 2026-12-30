package kanban

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/ui"
)

var at = time.Date(2026, 12, 12, 10, 0, 0, 0, time.Local)

func tester(t *testing.T, w, h int) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(func() time.Time { return at })
	tt := ui.NewTester(ui.Options{Width: w, Height: h, Dialogs: ui.DialogsInside}, a.view)
	t.Cleanup(tt.Close)
	return a, tt
}

// shot saves a picture to $SHOTS, when it is set
func shot(t *testing.T, tt *ui.Tester, name string) {
	if d := os.Getenv("SHOTS"); d != "" {
		if err := tt.SavePNG(filepath.Join(d, name+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

// refresh runs view again after a change from outside
func refresh(tt *ui.Tester) {
	tt.Ctx.Wake()
	tt.Settle()
}

// settle waits for what glides and scrolls to come to rest
func settle(tt *ui.Tester) {
	for range 3 {
		time.Sleep(90 * time.Millisecond)
		tt.Tick()
	}
}

// find is the box of the widget with the text, or fails
func find(t *testing.T, tt *ui.Tester, s string) image.Rectangle {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q in\n%s", s, tt.Dump())
	}
	return r
}

func titles(c *column) string {
	var s []string
	for _, cd := range c.cards {
		s = append(s, cd.title)
	}
	return strings.Join(s, " | ")
}

func TestShots(t *testing.T) {
	a, tt := tester(t, 1200, 780)
	shot(t, tt, "board")
	// a card in the hand over another column
	r := find(t, tt, "Pricing page copy")
	tt.Press(r.Min.X+10, r.Min.Y+4)
	tt.Move(r.Min.X+30, r.Min.Y+30)
	rv := find(t, tt, "New icons for labels")
	tt.Move(rv.Min.X+60, rv.Min.Y+12)
	settle(tt)
	shot(t, tt, "drag-card")
	tt.Release(rv.Min.X+60, rv.Min.Y+12)
	settle(tt)
	shot(t, tt, "dropped")
	// the detail
	a.openDetail(a.board().cols[1].cards[0].id)
	refresh(tt)
	shot(t, tt, "detail")
	a.closeDetail()
	// dark, narrow, swimlanes
	a.dark = true
	a.applyTheme(tt.Ctx)
	tt.Resize(560, 640)
	tt.Render()
	shot(t, tt, "dark-narrow")
	// in the hand in the dark, in a narrow window
	r = find(t, tt, "Launch blog post")
	tt.Press(r.Min.X+10, r.Min.Y+4)
	tt.Move(r.Min.X+40, r.Min.Y+40)
	tt.Move(r.Min.X+40, r.Min.Y-120)
	settle(tt)
	shot(t, tt, "dark-narrow-drag")
	tt.Release(r.Min.X+40, r.Min.Y-120)
	a.group = 1
	tt.Resize(1200, 780)
	refresh(tt)
	shot(t, tt, "lanes-dark")
}

func TestDragCard(t *testing.T) {
	a, tt := tester(t, 1200, 780)
	b := a.board()
	todo, review := b.cols[0], b.cols[2]
	r := find(t, tt, "Pricing page copy")
	rv := find(t, tt, "New icons for labels") // the second card of Review
	tt.Press(r.Min.X+10, r.Min.Y+4)
	tt.Move(r.Min.X+30, r.Min.Y+30)
	if tt.Has("Pricing page copy") && !strings.Contains(tt.Dump(), "overlay") {
		t.Fatal("not in the hand")
	}
	tt.Move(rv.Min.X+20, rv.Min.Y+4)
	settle(tt)
	if d := a.drops[review.id]; d.Payload == nil || d.At != 1 {
		t.Fatalf("drop %+v", d)
	}
	tt.Release(rv.Min.X+20, rv.Min.Y+4)
	if titles(review) != "Billing: proration on plan change | Pricing page copy | New icons for labels" {
		t.Fatalf("review: %s", titles(review))
	}
	if len(todo.cards) != 6 {
		t.Fatalf("to do: %s", titles(todo))
	}
	if !strings.Contains(review.cards[1].comments[len(review.cards[1].comments)-1].text, "from To do to Review") {
		t.Error("no activity")
	}
	// over its limit of 2: the column says so
	if !tt.Has("Over the limit of 2") {
		t.Error("no warning of the limit")
	}
	// undo puts it back
	tt.Key(ui.KeyZ, ui.Mods{Ctrl: true})
	if len(a.board().cols[2].cards) != 2 || a.board().cols[0].cards[0].title != "Pricing page copy" {
		t.Fatalf("undo: %s", titles(a.board().cols[2]))
	}
	tt.Key(ui.KeyZ, ui.Mods{Ctrl: true, Shift: true})
	if len(a.board().cols[2].cards) != 3 {
		t.Fatal("redo")
	}
}

func TestDragColumn(t *testing.T) {
	a, tt := tester(t, 1200, 780)
	h := find(t, tt, "Review")
	d := find(t, tt, "Done")
	tt.Press(h.Min.X+5, h.Min.Y+5)
	tt.Move(h.Min.X+40, h.Min.Y+5)
	tt.Move(d.Min.X+200, d.Min.Y+5) // after the middle of Done
	settle(tt)
	shot(t, tt, "drag-column")
	tt.Release(d.Min.X+200, d.Min.Y+5)
	var names []string
	for _, c := range a.board().cols {
		names = append(names, c.title)
	}
	if strings.Join(names, ",") != "To do,In progress,Done,Review" {
		t.Fatalf("columns %v", names)
	}
}

func TestAutoScroll(t *testing.T) {
	a, tt := tester(t, 700, 500) // the board is wider than the window
	r := find(t, tt, "Pricing page copy")
	tt.Press(r.Min.X+10, r.Min.Y+4)
	tt.Move(r.Min.X+30, r.Min.Y+30)
	tt.Move(690, 300) // at the right edge
	for range 20 {
		time.Sleep(25 * time.Millisecond)
		tt.Tick()
	}
	if r := find(t, tt, "Done"); r.Max.X > 700 {
		t.Fatalf("the board did not scroll: Done at %v", r)
	}
	shot(t, tt, "auto-scroll")
	tt.Move(400, 300)
	tt.Release(400, 300)
	_ = a
}

func TestKeyboard(t *testing.T) {
	a, tt := tester(t, 1200, 780)
	b := a.board()
	r := find(t, tt, "Pricing page copy")
	tt.ClickAt(r.Min.X+5, r.Min.Y+5)
	if a.focused != b.cols[0].cards[0].id {
		t.Fatalf("focus %d", a.focused)
	}
	tt.Key(ui.KeyDown, ui.Mods{})
	tt.Key(ui.KeyRight, ui.Mods{})
	if a.focused != b.cols[1].cards[1].id {
		t.Fatalf("focus %d, want %d", a.focused, b.cols[1].cards[1].id)
	}
	// Space picks it up, arrows move it, Space drops
	tt.Key(ui.KeySpace, ui.Mods{})
	moving := a.lifted
	tt.Key(ui.KeyRight, ui.Mods{})
	tt.Key(ui.KeyUp, ui.Mods{})
	settle(tt)
	shot(t, tt, "lifted")
	tt.Key(ui.KeySpace, ui.Mods{})
	b = a.board()
	if a.lifted != 0 || b.cols[2].cards[0].id != moving {
		t.Fatalf("lifted %d; review: %s", a.lifted, titles(b.cols[2]))
	}
	if !strings.Contains(a.status, "Review, 1 of 3") {
		t.Errorf("status %q", a.status)
	}
	if a.focused != moving {
		t.Errorf("the focus did not follow: %d", a.focused)
	}
	// Del deletes, the toast undoes
	tt.Key(ui.KeyDelete, ui.Mods{})
	if a.board().card(moving) != nil {
		t.Fatal("not deleted")
	}
	shot(t, tt, "deleted")
	if !tt.Click("Undo") {
		t.Fatalf("no Undo\n%s", tt.Dump())
	}
	if a.board().card(moving) == nil {
		t.Fatal("not undone")
	}
	// Enter opens; Esc closes
	tt.Render()
	tt.Key(ui.KeyEnter, ui.Mods{})
	if !a.detailOpen {
		t.Fatal("Enter did not open")
	}
	tt.Key(ui.KeyEsc, ui.Mods{})
	if a.detailOpen {
		t.Fatal("Esc did not close")
	}
}

func TestRename(t *testing.T) {
	a, tt := tester(t, 1200, 780)
	r := find(t, tt, "Logo refresh")
	tt.DoubleClickAt(r.Min.X+5, r.Min.Y+5)
	if a.editing == 0 {
		t.Fatal("no editing")
	}
	tt.Key(ui.KeyA, ui.Mods{Ctrl: true})
	tt.Type("New logo")
	tt.Key(ui.KeyEnter, ui.Mods{})
	if !tt.Has("New logo") || a.editing != 0 {
		t.Fatalf("not renamed\n%s", tt.Dump())
	}
	// Esc cancels
	r = find(t, tt, "New logo")
	tt.DoubleClickAt(r.Min.X+5, r.Min.Y+5)
	tt.Type("xyz")
	tt.Key(ui.KeyEsc, ui.Mods{})
	if !tt.Has("New logo") || a.editing != 0 {
		t.Fatal("Esc did not cancel")
	}
	// a column
	r = find(t, tt, "Review")
	tt.DoubleClickAt(r.Min.X+5, r.Min.Y+5)
	tt.Key(ui.KeyA, ui.Mods{Ctrl: true})
	tt.Type("QA")
	tt.Key(ui.KeyEnter, ui.Mods{})
	if a.board().cols[2].title != "QA" {
		t.Fatalf("column %q", a.board().cols[2].title)
	}
}

func TestAddAndFilter(t *testing.T) {
	a, tt := tester(t, 1200, 780)
	adds := 0
	for _, l := range strings.Split(tt.Dump(), "\n") {
		if strings.Contains(l, `"Add a card"`) {
			adds++
		}
	}
	if adds != 4 {
		t.Fatalf("%d add buttons", adds)
	}
	tt.Click("Add a card")
	tt.Type("Write tests")
	tt.Key(ui.KeyEnter, ui.Mods{})
	tt.Type("Ship it")
	tt.Key(ui.KeyEnter, ui.Mods{})
	tt.Key(ui.KeyEsc, ui.Mods{})
	todo := a.board().cols[0]
	if n := len(todo.cards); n != 9 || todo.cards[8].title != "Ship it" {
		t.Fatalf("to do: %s", titles(todo))
	}
	tt.Click("search")
	tt.Type("ship")
	if tt.Has("Pricing page copy") || !tt.Has("Ship it") {
		t.Fatal("not filtered")
	}
	if !tt.Has("1 of 9") {
		t.Errorf("no count of the shown\n%s", tt.Dump())
	}
	shot(t, tt, "filtered")
}

func TestDetail(t *testing.T) {
	a, tt := tester(t, 1200, 780)
	c := a.board().cols[1].cards[0] // Drag and drop between columns
	a.openDetail(c.id)
	refresh(tt)
	if !tt.Has("Checklist") || !tt.Has("Insertion line") {
		t.Fatalf("no detail\n%s", tt.Dump())
	}
	// reorder the checklist by dragging the last item to the top
	last := find(t, tt, "Screen reader")
	first := find(t, tt, "Insertion line")
	tt.Press(last.Min.X-10, last.Min.Y+5)
	tt.Move(last.Min.X-10, last.Min.Y-20)
	tt.Move(first.Min.X-10, first.Min.Y+2)
	if d := a.checkDrop; d.Payload == nil || d.At != 0 {
		t.Fatalf("check drop %+v", d)
	}
	shot(t, tt, "detail-drag")
	tt.Release(first.Min.X-10, first.Min.Y+2)
	cur := a.board().card(c.id)
	if cur.check[0].text != "Screen reader" {
		t.Fatalf("checklist %v", cur.check)
	}
	tt.Click("Design")
	if !slices.Contains(cur.labels, 2) {
		t.Error("no label added")
	}
	tt.Click("Close")
	if a.detailOpen || len(a.hist.undo) != 1 || a.hist.undo[0].what != "Edit card" {
		t.Fatalf("history %v", a.hist.undo)
	}
}

func TestLanes(t *testing.T) {
	a, tt := tester(t, 1200, 780)
	a.group = 2
	refresh(tt)
	settle(tt) // the cards glide to their lanes
	// a card of no priority dragged to the lane of Urgent in Review
	pricing := a.board().cols[0].cards[0].id
	r := find(t, tt, "Pricing page copy")
	rv := find(t, tt, "Billing: proration on plan change")
	tt.Press(r.Min.X+10, r.Min.Y+4)
	tt.Move(r.Min.X+30, r.Min.Y+30)
	_ = rv
	// the cell of Review in the Urgent lane: right of the High lane's Billing card, up
	urgent := find(t, tt, "Investigate slow board loading on large workspaces")
	x := rv.Min.X + 20
	y := urgent.Min.Y + 4
	tt.Move(x, y)
	settle(tt)
	shot(t, tt, "lanes-drag")
	tt.Release(x, y)
	col, k := a.board().find(pricing)
	if c := col.cards[k]; col.title != "Review" || c.prio != 4 {
		t.Fatalf("in %s, priority %d", col.title, c.prio)
	}
}

func TestNarrowAndDark(t *testing.T) {
	a, tt := tester(t, 480, 600)
	shot(t, tt, "narrow")
	a.dark = true
	a.applyTheme(tt.Ctx)
	refresh(tt)
	shot(t, tt, "narrow-dark")
	if tt.Ctx.Stats().DupIDs != 0 {
		t.Errorf("%d ids twice", tt.Ctx.Stats().DupIDs)
	}
	_ = fmt.Sprint
}
