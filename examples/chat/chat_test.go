package chat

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
	a := newApp(at, func() time.Time { return at })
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

func TestShots(t *testing.T) {
	a, tt := tester(t, 1100, 760)
	shot(t, tt, "empty")
	if !tt.Click("Design team") {
		t.Fatal("no Design team")
	}
	shot(t, tt, "design")
	tt.Click("Anna Petrova")
	shot(t, tt, "anna")
	tt.Click("compose")
	tt.Type("Hello **there**, see https://go.dev")
	shot(t, tt, "typed")
	tt.Key(ui.KeyEnter, ui.Mods{})
	t.Logf("draft=%q last=%q has=%v", a.cur.draft, last(a.cur).text, tt.Has("Hello there, see https://go.dev"))
	tt.Render()
	shot(t, tt, "sent")
}

// lastOf is the middle of the last widget of the kind in the dump
func lastOf(t *testing.T, tt *ui.Tester, kind string) (x, y int) {
	t.Helper()
	var w, h int
	found := false
	for _, l := range strings.Split(tt.Dump(), "\n") {
		f := strings.Fields(l)
		if len(f) >= 3 && f[0] == kind {
			fmt.Sscanf(f[1], "%d,%d", &x, &y)
			fmt.Sscanf(f[2], "%dx%d", &w, &h)
			found = true
		}
	}
	if !found {
		t.Fatalf("no %s", kind)
	}
	return x + w/2, y + h/2
}

// inFeed is the middle of the paragraph of the feed with the text
func inFeed(t *testing.T, tt *ui.Tester, text string) (x, y int) {
	t.Helper()
	return lastWith(t, tt, "rich-text", text)
}

// lastWith is the middle of the last widget of the kind with the text
func lastWith(t *testing.T, tt *ui.Tester, kind, text string) (x, y int) {
	t.Helper()
	var w, h int
	found := false
	q := fmt.Sprintf("%s %q ", kind, text)
	for _, l := range strings.Split(tt.Dump(), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, q) {
			fmt.Sscanf(l[len(q):], "%d,%d %dx%d", &x, &y, &w, &h)
			found = true
		}
	}
	if !found {
		t.Fatalf("no %s %q", kind, text)
	}
	return x + w/2, y + h/2
}

// find is the box of the widget with the text, or fails
func find(t *testing.T, tt *ui.Tester, s string) (x, y int) {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q in\n%s", s, tt.Dump())
	}
	return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2
}

func TestMore(t *testing.T) {
	a, tt := tester(t, 1100, 760)
	tt.Click("Design team")
	// the history loads above while the user reads: what he reads stays
	c := a.cur
	for range 40 {
		tt.Move(700, 400)
		tt.Wheel(5)
	}
	if !c.feed.AtStart() {
		t.Fatal("not at the start")
	}
	before := len(c.msgs)
	top := c.msgs[0].id
	tt.Settle()
	time.Sleep(500 * time.Millisecond)
	tt.Settle()
	if len(c.msgs) == before {
		t.Fatal("no older messages loaded")
	}
	shot(t, tt, "older")
	// the message that was first is where it was: the page loaded is above
	if a.index(top) < 30 {
		t.Fatalf("the first message is at %d", a.index(top))
	}
	if above, _ := c.feed.Hidden(); above < 1000 {
		t.Fatalf("the view went with the new page: %d above", above)
	}
	// the pointer on a message shows its buttons
	tt.Move(700, 420)
	tt.Render()
	shot(t, tt, "hover")
	// dark, narrow, the info
	a.dark = true
	a.applyTheme(a.u)
	tt.Click("Info")
	tt.Resize(900, 600)
	shot(t, tt, "dark-info")
	tt.Click("Emoji")
	shot(t, tt, "emoji")
}

func TestFlows(t *testing.T) {
	a, tt := tester(t, 1100, 760)
	if tt.Title() != "Messenger (19)" || tt.Badge() != "19" {
		t.Fatalf("title %q, badge %q", tt.Title(), tt.Badge())
	}
	tt.Click("Anna Petrova")
	c := a.cur
	// the two unread are seen at once: read
	if c.unread != 0 || tt.Badge() != "17" {
		t.Fatalf("unread %d, badge %q", c.unread, tt.Badge())
	}
	// reply to the last message by its menu, send, and go to the quote
	a.arrive(c, message{id: a.id(), from: 1, at: at, text: "Are we still on for today?"})
	tt.Ctx.Wake()
	tt.Settle()
	x, y := inFeed(t, tt, "Are we still on for today?")
	tt.RightClickAt(x, y)
	if !tt.Click("Reply") {
		t.Fatal("no Reply in the menu\n" + tt.Dump())
	}
	if a.replyTo != last(c).id || !tt.Has("Reply to Anna Petrova") {
		t.Fatalf("reply to %d", a.replyTo)
	}
	tt.Type("Yes!")
	tt.Key(ui.KeyEnter, ui.Mods{})
	m := last(c)
	if m.text != "Yes!" || m.reply == 0 || a.replyTo != 0 {
		t.Fatalf("sent %+v", m)
	}
	shot(t, tt, "replied")
	// Up in the empty field edits it
	tt.Key(ui.KeyUp, ui.Mods{})
	if a.editing != m.id || c.draft != "Yes!" {
		t.Fatalf("editing %d, draft %q", a.editing, c.draft)
	}
	tt.Type(" Sure.")
	tt.Key(ui.KeyEnter, ui.Mods{})
	if k := a.index(m.id); c.msgs[k].text != "Yes! Sure." || !c.msgs[k].edited {
		t.Fatalf("edited %+v", c.msgs[k])
	}
	// the quote in the bubble goes to the message it answers
	qx, qy := lastWith(t, tt, "label", preview(c.msgs[a.index(m.reply)]))
	tt.ClickAt(qx, qy)
	if a.flash != m.reply {
		t.Fatalf("flash %d, want %d", a.flash, m.reply)
	}
	// a reaction by the menu, at the end again
	c.feed.ToEnd()
	tt.Ctx.Wake()
	tt.Settle()
	x, y = inFeed(t, tt, "Yes! Sure.")
	tt.RightClickAt(x, y)
	if !tt.Click("React") {
		t.Fatalf("no React at %d,%d\n%s", x, y, tt.Dump())
	}
	if !tt.Click(emojis[0]) {
		t.Fatal("no emoji in the menu\n" + tt.Dump())
	}
	if k := a.index(m.id); len(c.msgs[k].reactions) != 1 || !c.msgs[k].reactions[0].mine {
		t.Fatalf("reactions %+v", c.msgs[k].reactions)
	}
	// find in the chat
	tt.Key(ui.KeyF, ui.Mods{Ctrl: true})
	tt.Type("sure")
	if !a.finding || !tt.Has("1 of 1") {
		t.Fatal("find: " + tt.Dump())
	}
	shot(t, tt, "find")
	tt.Key(ui.KeyEsc, ui.Mods{})
	tt.Key(ui.KeyEsc, ui.Mods{})
	if a.finding {
		t.Fatal("Esc did not close the search")
	}
	// delete it
	x, y = inFeed(t, tt, "Yes! Sure.")
	tt.RightClickAt(x, y)
	tt.Click("Delete")
	tt.Click("Delete")
	if a.index(m.id) >= 0 {
		t.Fatal("not deleted")
	}
	// files dropped on the feed are sent
	tt.Drop([]string{"/tmp/a.pdf", "/tmp/b.png"}, 700, 300)
	if len(a.pending) != 2 || !tt.Has("a.pdf") {
		t.Fatalf("pending %v", a.pending)
	}
	tt.Click("Send (Enter)")
	if len(a.pending) != 0 || last(c).file == nil || last(c).file.name != "b.png" {
		t.Fatalf("sent %+v", last(c))
	}
	// the emoji go into the field
	tt.Click("Emoji")
	tt.Click(emojis[3])
	if c.draft != emojis[3] {
		t.Fatalf("draft %q", c.draft)
	}
	// a message in another chat: unread there, a notification
	fam := a.chats[3]
	a.arrive(fam, message{id: a.id(), from: 4, at: at, text: "Dinner at 7?"})
	tt.Ctx.Wake()
	tt.Settle()
	if title, text := tt.Notification(false); title != "Dmitri Volkov in Family" || text != "Dinner at 7?" {
		t.Fatalf("notification %q %q", title, text)
	}
	if fam.unread != 13 {
		t.Fatalf("unread %d", fam.unread)
	}
	// forward a message
	tt.Click("Family")
	fam.feed.ToEnd() // it opens at the first unread: the last is below
	tt.Ctx.Wake()
	tt.Settle()
	x, y = inFeed(t, tt, "Dinner at 7?")
	tt.RightClickAt(x, y)
	if !tt.Click("Forward…") || !a.forward {
		t.Fatal("no Forward…\n" + tt.Dump())
	}
	tt.Key(ui.KeyEnd, ui.Mods{}) // the last chat of the list in the dialog
	if a.fwdSel != 10 {
		t.Fatalf("picked %d\n%s", a.fwdSel, tt.Dump())
	}
	tt.Click("Forward")
	if s := a.chats[10]; last(s).text != "Dinner at 7?" || last(s).forwarded != "Dmitri Volkov" {
		t.Fatalf("forwarded %+v", last(s))
	}
	// the folders and the search
	tt.Click("Unread")
	if tt.Has("Clara Diaz") {
		t.Fatal("Unread shows a read chat")
	}
	tt.Click("All")
	tt.Click("search")
	tt.Type("gra")
	if !tt.Has("Grace Lin") || tt.Has("Hugo Martin") {
		t.Fatal("the search")
	}
}

// A voice message plays, a file downloads, the photo opens
func TestMedia(t *testing.T) {
	a, tt := tester(t, 1100, 760)
	tt.Click("Anna Petrova")
	c := a.cur
	v := &voice{secs: 3, wave: []float64{0.5, 1, 0.3, 0.8}}
	f := &attachment{name: "notes.txt", size: 2500}
	c.msgs = append(c.msgs,
		message{id: a.id(), from: 1, at: at, voice: v},
		message{id: a.id(), from: 1, at: at, file: f},
		message{id: a.id(), from: 1, at: at, img: picture(1, 320, 200)})
	c.feed.ToEnd()
	tt.Ctx.Wake()
	tt.Settle()
	shot(t, tt, "media")
	if !tt.Has("0:03") || !tt.Has("2 KB · TXT") {
		t.Fatal(tt.Dump())
	}
	x, y := find(t, tt, "notes.txt")
	tt.ClickAt(x-40, y+8) // the round button
	if !f.busy {
		t.Fatal("no download")
	}
	// the picture: the last thing in the feed
	x, y = lastOf(t, tt, "image")
	tt.ClickAt(x, y)
	if !a.viewer {
		t.Fatal("the photo did not open\n" + tt.Dump())
	}
	shot(t, tt, "viewer")
	tt.Click("Close")
	if a.viewer {
		t.Fatal("the viewer did not close")
	}
}

// A narrow window still reads: bubbles narrower, the list shorter
func TestNarrow(t *testing.T) {
	a, tt := tester(t, 560, 400)
	if !tt.Click("Design team") || a.cur != a.chats[0] {
		t.Fatal("did not open\n" + tt.Dump())
	}
	shot(t, tt, "narrow")
	a.info = true
	tt.Ctx.Wake()
	tt.Settle()
	shot(t, tt, "narrow-info")
}
