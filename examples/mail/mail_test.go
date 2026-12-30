package mail

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/ui"
)

var at = time.Date(2026, 12, 12, 18, 30, 0, 0, time.Local)

func tester(t *testing.T, w, h int) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(at, func() time.Time { return at }, 20000)
	tt := ui.NewTester(ui.Options{Width: w, Height: h, Dialogs: ui.DialogsInside}, a.view)
	t.Cleanup(tt.Close)
	tt.Render()
	return a, tt
}

// shot saves a picture to $SHOTS, when it is set
func shot(t *testing.T, tt *ui.Tester, name string) {
	if d := os.Getenv("SHOTS"); d != "" {
		tt.Render()
		if err := tt.SavePNG(filepath.Join(d, name+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

// find is the middle of the widget with the text, or fails
func find(t *testing.T, tt *ui.Tester, s string) (x, y int) {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q in\n%s", s, tt.Dump())
	}
	return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2
}

// rowAt is the middle of the row i of the list of mails, as shown
func rowAt(t *testing.T, tt *ui.Tester, a *app, i int) (x, y int) {
	t.Helper()
	r, ok := tt.Find(a.rows[i].msg.from.name)
	if !ok {
		t.Fatalf("row %d not shown", i)
	}
	return r.Min.X + 60, (r.Min.Y + r.Max.Y) / 2
}

func TestReadAndThreads(t *testing.T) {
	a, tt := tester(t, 1280, 800)
	if len(a.rows) < 5000 || len(a.msgs) != 20000 {
		t.Fatalf("%d rows of %d mails", len(a.rows), len(a.msgs))
	}
	// the first conversation of more than one mail
	k := -1
	for i, r := range a.rows[:12] {
		if r.count > 1 {
			k = i
			break
		}
	}
	if k < 0 {
		t.Fatal("no conversation at the top")
	}
	unread := a.unread("inbox")
	tt.ClickAt(rowAt(t, tt, a, k))
	m := a.current()
	if m == nil || m.thread != a.rows[k].msg.thread {
		t.Fatal("not read")
	}
	if a.unread("inbox") >= unread && a.rows[k].unread {
		t.Fatal("still unread")
	}
	shot(t, tt, "read")
	// Right opens the conversation in the list, Left closes it
	tt.Key(ui.KeyRight, ui.Mods{})
	if !a.opened[m.thread] || a.rows[k+1].depth != 1 {
		t.Fatal("not opened")
	}
	shot(t, tt, "thread-open")
	tt.Key(ui.KeyLeft, ui.Mods{})
	if a.opened[m.thread] {
		t.Fatal("not closed")
	}
	// the keys go down the list
	tt.Key(ui.KeyDown, ui.Mods{})
	if a.cursor != k+1 || a.current() != a.rows[k+1].msg {
		t.Fatalf("down: %d", a.cursor)
	}
}

func TestMultiSelectAndDrag(t *testing.T) {
	a, tt := tester(t, 1280, 800)
	tt.ClickAt(rowAt(t, tt, a, 0))
	tt.Hold(ui.Mods{Shift: true})
	tt.ClickAt(rowAt(t, tt, a, 3))
	tt.Hold(ui.Mods{Ctrl: true})
	tt.ClickAt(rowAt(t, tt, a, 5))
	tt.Hold(ui.Mods{})
	if a.sel.Len() != 5 || !a.sel.Has(5) || a.sel.Has(4) {
		t.Fatalf("chosen %v", a.sel.Rows())
	}
	shot(t, tt, "multi")
	ms := a.chosenMsgs()
	// drag them to Archive
	x, y := rowAt(t, tt, a, 2)
	fx, fy := find(t, tt, "Archive")
	before := a.unread("archive")
	tt.Drag(x, y, fx, fy)
	for _, m := range ms {
		if m.folder != "archive" {
			t.Fatalf("%d is in %s", m.id, m.folder)
		}
	}
	if a.unread("archive") < before {
		t.Fatal("archive count")
	}
	if a.sel.Len() != 0 {
		t.Fatalf("still chosen %v", a.sel.Rows())
	}
	// drag one to a label: it gets the label, stays in the Inbox
	x, y = rowAt(t, tt, a, 0)
	m := a.rows[0].msg
	fx, fy = find(t, tt, "Travel")
	tt.Drag(x, y, fx, fy)
	if m.folder != "inbox" || !strings.Contains(strings.Join(m.labels, ","), "travel") {
		t.Fatalf("label: %s %v", m.folder, m.labels)
	}
	// Ctrl+A chooses all, Delete moves them to Trash
	tt.ClickAt(rowAt(t, tt, a, 0))
	n := len(a.rows)
	tt.Key(ui.KeyA, ui.Mods{Ctrl: true})
	if a.sel.Len() != n {
		t.Fatalf("all: %d of %d", a.sel.Len(), n)
	}
	tt.Key(ui.KeyDelete, ui.Mods{})
	if len(a.rows) != 0 {
		t.Fatalf("%d left", len(a.rows))
	}
	shot(t, tt, "empty")
}

func TestSearch(t *testing.T) {
	a, tt := tester(t, 1280, 800)
	tt.Click("search")
	tt.Type("from:anna has:attachment")
	if len(a.rows) == 0 {
		t.Fatal("nothing found")
	}
	for _, r := range a.rows {
		if !strings.Contains(strings.ToLower(r.msg.from.name), "anna") {
			t.Fatalf("found %q", r.msg.from.name)
		}
	}
	tt.Click("Unread")
	for _, r := range a.rows {
		if !r.unread {
			t.Fatal("not unread")
		}
	}
	shot(t, tt, "search")
	tt.Click("All")
	// sorted by sender, a to z
	tt.Click("Clear the search")
	a.sortBy, a.asc = 1, true
	tt.Render()
	if len(a.rows) < 2 || strings.ToLower(a.rows[0].msg.from.name) > strings.ToLower(a.rows[1].msg.from.name) {
		t.Fatal("not sorted")
	}
}

func TestCompose(t *testing.T) {
	a, tt := tester(t, 1280, 800)
	now := at
	a.clock = func() time.Time { return now }
	tt.Click("Compose")
	if a.comp == nil {
		t.Fatal("no composer")
	}
	c := a.comp
	tt.Type("anna")
	tt.Key(ui.KeyEnter, ui.Mods{}) // the first suggestion
	tt.Type("bad-address, boris.ivanov@mail.example.org;")
	if len(c.to.Items) != 3 || len(c.to.Invalid()) != 1 {
		t.Fatalf("to: %q", c.to.Items)
	}
	shot(t, tt, "compose-to")
	tt.Click("subject")
	tt.Type("Plans for Friday")
	tt.Click("body")
	tt.Type("Hello ")
	tt.Key(ui.KeyB, ui.Mods{Ctrl: true})
	tt.Type("everyone")
	tt.Key(ui.KeyB, ui.Mods{Ctrl: true})
	tt.Type(",")
	tt.Key(ui.KeyEnter, ui.Mods{})
	tt.Type("- the agenda")
	tt.Key(ui.KeyEnter, ui.Mods{})
	tt.Type("the room")
	tt.Key(ui.KeyEnter, ui.Mods{})
	tt.Key(ui.KeyEnter, ui.Mods{})
	tt.Type("See ")
	c.body.InsertLink("the plan", "https://example.com/plan")
	tt.Render()
	if !c.body.Has(ui.FormatBold) == false {
		t.Fatal("bold goes on after the link")
	}
	// the bold button shows the selection's format
	tt.Key(ui.KeyHome, ui.Mods{Ctrl: true})
	tt.Key(ui.KeyRight, ui.Mods{Ctrl: true})
	tt.Key(ui.KeyRight, ui.Mods{})
	tt.Key(ui.KeyRight, ui.Mods{Ctrl: true, Shift: true})
	if !c.body.Has(ui.FormatBold) {
		t.Fatalf("bold not seen in %q", c.body.SelectedText())
	}
	tt.Click("Italic (Ctrl+I)")
	html := c.body.HTML()
	for _, s := range []string{"<b><i>everyone</i></b>", "<ul><li>the agenda</li><li>the room</li></ul>", `<a href="https://example.com/plan">the plan</a>`} {
		if !strings.Contains(html, s) {
			t.Fatalf("no %q in %s", s, html)
		}
	}
	shot(t, tt, "compose")
	// the draft is saved two seconds after the last edit
	if c.draft != nil {
		t.Fatal("saved too soon")
	}
	now = now.Add(3 * time.Second)
	a.u.Wake()
	tt.Settle()
	if c.draft == nil || c.draft.folder != "drafts" || !strings.Contains(c.draft.body, "the agenda") {
		t.Fatal("no draft")
	}
	// sending fails while an address is wrong
	tt.Click("Send")
	if c.closed || !strings.Contains(c.errText, "bad-address") {
		t.Fatalf("sent with a bad address: %q", c.errText)
	}
	shot(t, tt, "compose-error")
	if !tt.Click("Remove bad-address") {
		t.Fatal("no cross")
	}
	tt.Click("Send")
	if !c.closed || a.comp != nil {
		t.Fatalf("not sent: %q", c.errText)
	}
	sent := a.msgs[len(a.msgs)-1]
	if sent.folder != "sent" || sent.subject != "Plans for Friday" || len(sent.to) != 2 {
		t.Fatalf("sent %+v", sent)
	}
	for _, m := range a.msgs {
		if m.folder == "drafts" && m.draft == c {
			t.Fatal("the draft stayed")
		}
	}
}

func TestReplyAndAttach(t *testing.T) {
	a, tt := tester(t, 1280, 800)
	tt.ClickAt(rowAt(t, tt, a, 0))
	orig := a.current()
	tt.Type("r")
	c := a.comp
	if c == nil || c.to.Items[0] != orig.from.String() || !strings.HasPrefix(c.subject, "Re: ") {
		t.Fatal("no reply")
	}
	if c.body.BlockOf(c.body.Paragraphs()-1) != ui.BlockQuote {
		t.Fatalf("not quoted:\n%s", c.body.Markdown())
	}
	tt.Type("Thanks!")
	if c.body.Paragraph(0) != "Thanks!" {
		t.Fatalf("typed at %q", c.body.Paragraph(0))
	}
	// files dropped on the composer are attached
	dir := t.TempDir()
	f := filepath.Join(dir, "notes.txt")
	os.WriteFile(f, []byte("hello"), 0o644)
	x, y := find(t, tt, "body")
	tt.Drop([]string{f}, x, y)
	if len(c.attach) != 1 || c.attach[0].name != "notes.txt" || c.attach[0].size != 5 {
		t.Fatalf("attached %+v", c.attach)
	}
	// and by the dialog
	tt.Answer(f)
	tt.Click("Attach files")
	tt.Settle()
	if len(c.attach) != 2 {
		t.Fatalf("attached by the dialog %d", len(c.attach))
	}
	shot(t, tt, "reply")
}

func TestNewMail(t *testing.T) {
	a, tt := tester(t, 1280, 800)
	n := a.unread("inbox")
	m := a.arrive()
	a.u.Wake()
	tt.Settle()
	if tt.Badge() != fmt.Sprint(n+1) {
		t.Fatalf("badge %q, want %d", tt.Badge(), n+1)
	}
	title, text := tt.Notification(true)
	if !strings.Contains(title, m.from.name) || text != m.subject {
		t.Fatalf("notification %q %q", title, text)
	}
	tt.Settle()
	tt.Render()
	if a.current() == nil || a.current().id != m.id {
		t.Fatal("the click did not show it")
	}
}

func TestNarrowAndDark(t *testing.T) {
	a, tt := tester(t, 520, 760)
	shot(t, tt, "narrow")
	tt.ClickAt(rowAt(t, tt, a, 1))
	if a.current() == nil {
		t.Fatal("not read")
	}
	shot(t, tt, "narrow-read")
	tt.Click("Back to the list")
	tt.Click("Folders")
	if !a.folders {
		t.Fatal("no folders")
	}
	shot(t, tt, "narrow-folders")
	tt.Click("Sent")
	if a.folder != "sent" || a.folders {
		t.Fatal("not in Sent")
	}
	a.dark = true
	a.applyTheme(a.u)
	tt.Resize(1280, 800)
	tt.Render()
	tt.ClickAt(rowAt(t, tt, a, 0))
	shot(t, tt, "dark")
	tt.Type("f")
	shot(t, tt, "dark-forward")
}

func TestPopOutAndNarrowCompose(t *testing.T) {
	a, tt := tester(t, 560, 700)
	tt.Click("Folders")
	tt.Click("Compose")
	if a.comp == nil {
		t.Fatal("no composer")
	}
	tt.Type("ann")
	tt.Key(ui.KeyEnter, ui.Mods{})
	if len(a.comp.to.Items) != 1 || !strings.HasPrefix(a.comp.to.Items[0], "Anna ") {
		t.Fatalf("to %q", a.comp.to.Items)
	}
	shot(t, tt, "narrow-compose")
	c := a.comp
	tt.Click("Open in a window")
	tt.Settle()
	if a.comp != nil || len(a.windows) != 1 || c.window == nil {
		t.Fatalf("not popped out: %v %d", a.comp != nil, len(a.windows))
	}
	c.subject = "From a window"
	c.window.Wake()
	tt.Settle()
	// closing the window keeps the draft
	c.changed()
	c.window.Close()
	tt.Settle()
	time.Sleep(50 * time.Millisecond)
	tt.Settle()
	if c.draft == nil || c.draft.subject != "From a window" {
		t.Fatal("no draft from the window")
	}
}

// Keys, letters and clicks at random in the composer and around: nothing breaks
func TestComposeMonkey(t *testing.T) {
	a, tt := tester(t, 1100, 700)
	tt.ClickAt(rowAt(t, tt, a, 0))
	tt.Type("r")
	keys := []ui.Key{ui.KeyTab, ui.KeyEnter, ui.KeyEsc, ui.KeyBackspace, ui.KeyDelete, ui.KeyLeft, ui.KeyRight, ui.KeyUp,
		ui.KeyDown, ui.KeyHome, ui.KeyEnd, ui.KeyB, ui.KeyZ, ui.KeyY, ui.KeyV, ui.KeyX, ui.KeyC, ui.KeyA, ui.Key8, ui.Key7}
	words := []string{"a", "ann", "x@y.org,", "- ", "> ", "é", "Hello world", ";"}
	rnd := uint32(5)
	next := func(n int) int { rnd = rnd*1664525 + 1013904223; return int(rnd>>8) % n }
	for step := range 600 {
		if a.comp == nil {
			a.comp = a.compose("new", nil)
		}
		switch next(7) {
		case 0, 1:
			tt.Type(words[next(len(words))])
		case 2, 3:
			tt.Key(keys[next(len(keys))], ui.Mods{Shift: next(3) == 0, Ctrl: next(3) == 0})
		case 4:
			tt.ClickAt(700+next(400), next(700))
		case 5:
			tt.DoubleClickAt(700+next(400), next(700))
		case 6:
			tt.Drag(700+next(400), 150+next(500), 700+next(400), 150+next(500))
		}
		_ = step
	}
}

func TestPictureAndAttachments(t *testing.T) {
	a, tt := tester(t, 1280, 800)
	for i, r := range a.rows {
		if r.count == 1 && len(r.msg.attach) > 0 && strings.Contains(a.bodyOf(r.msg), "cid:chart") {
			a.cursor = i
			a.sel.Only(i)
			a.read(r.msg)
			break
		}
	}
	if a.current() == nil {
		t.Fatal("no mail with a picture and files")
	}
	tt.Ctx.Wake()
	tt.Settle()
	shot(t, tt, "picture")
	if !tt.Has(a.current().attach[0].name) {
		t.Fatal("no attachment shown")
	}
	tt.Answer(filepath.Join(t.TempDir(), "x.pdf"))
	tt.Click("Save " + a.current().attach[0].name)
	tt.Settle()
}
