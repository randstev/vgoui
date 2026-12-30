// Package mail is a mail client in three panes: a tree of folders and
// labels with unread counts; a list of 20 000 mails in conversations that
// sorts, searches with filters (from:, has:attachment, is:unread...),
// chooses several (Ctrl, Shift) and drags them to a folder; a reading pane
// with formatted mails, pictures and attachments; a composer with fields
// of addresses as chips and a formatted text editor, drafts saved as they
// are written, in the pane or in a window of its own. New mail comes by
// itself, with a notification and the count on the icon.
//
//	go run . mail
package mail

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

type app struct {
	*model
	u       *ui.Ctx
	folder  string
	search  string
	quick   int // 0 all, 1 unread, 2 starred, 3 with files
	sortBy  int // 0 date, 1 sender, 2 subject
	asc     bool
	threads bool
	opened  map[int]bool // conversations opened in the list

	rows      []row
	rowsKey   rowsKey
	cursor    int
	sel       ui.ListSelection
	focusList bool

	reading  int // the mail of the reading pane (its conversation is shown)
	expanded map[int]bool
	docs     map[int]*ui.RichDoc
	thread   ui.Scroller

	split1, split2 float64
	dark, compact  bool
	settings       bool
	folders        bool // shown on a narrow window
	comp           *composer
	windows        []*composer
	sentCount      int
	notify         bool
	newLabelOpen   bool
	newLabel       string
	emptyAsk       bool
	focusSearch    bool
	unreadCache    map[string]int
	unreadVer      int
	lastBadge      int
	live           bool

	labels []folder
	titled bool

	clock func() time.Time
}

// row is a line of the list: a mail, or a conversation by its newest mail
type row struct {
	msg     *message
	count   int // the mails of the conversation shown
	depth   int // 1: a mail of an opened conversation
	unread  bool
	starred bool
	attach  bool
}

type rowsKey struct {
	folder, search string
	quick, sortBy  int
	asc, threads   bool
	ver, opened    int
}

// New returns the view of a mail window
func New() func(u *ui.Ctx) {
	a := newApp(time.Now(), time.Now, 20000)
	a.live = true
	return a.view
}

func newApp(now time.Time, clock func() time.Time, n int) *app {
	a := &app{model: newModel(now, n), folder: "inbox", threads: true, opened: map[int]bool{}, cursor: -1,
		expanded: map[int]bool{}, docs: map[int]*ui.RichDoc{}, split1: 0.2, split2: 0.42, notify: true, clock: clock, labels: slices.Clone(labelFolders)}
	return a
}

func (a *app) now() time.Time { return a.clock() }

func (a *app) toast(u *ui.Ctx, s string) { u.Toast(s) }

// --- The rows of the list ---------------------------------------------------------------------

// inFolder tells whether a mail is shown in the folder
func inFolder(m *message, f string) bool {
	switch f {
	case "starred":
		return m.starred && m.folder != "trash" && m.folder != "spam"
	case "inbox", "sent", "drafts", "archive", "spam", "trash":
		return m.folder == f
	}
	if m.folder == "trash" || m.folder == "spam" {
		return false
	}
	for _, l := range m.labels {
		if l == f || strings.HasPrefix(l, f+"/") {
			return true
		}
	}
	return false
}

// query is a search: words and filters
type query struct {
	words                 []string
	from, to, subject     string
	label                 string
	unread, starred, file bool
	after, before         time.Time
}

func parseQuery(s string) query {
	var q query
	for _, w := range strings.Fields(strings.ToLower(s)) {
		k, v, ok := strings.Cut(w, ":")
		if !ok || v == "" {
			q.words = append(q.words, w)
			continue
		}
		switch k {
		case "from":
			q.from = v
		case "to":
			q.to = v
		case "subject":
			q.subject = v
		case "label":
			q.label = v
		case "is":
			q.unread = q.unread || v == "unread"
			q.starred = q.starred || v == "starred"
		case "has":
			q.file = q.file || v == "attachment" || v == "file"
		case "after", "before":
			if t, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
				if k == "after" {
					q.after = t
				} else {
					q.before = t
				}
			}
		default:
			q.words = append(q.words, w)
		}
	}
	return q
}

func (q *query) match(m *message) bool {
	has := func(s, sub string) bool { return sub == "" || strings.Contains(strings.ToLower(s), sub) }
	switch {
	case q.unread && !m.unread, q.starred && !m.starred, q.file && len(m.attach) == 0,
		!has(m.from.String(), q.from), !has(strings.Join(m.to, " "), q.to), !has(m.subject, q.subject),
		!q.after.IsZero() && m.date.Before(q.after), !q.before.IsZero() && !m.date.Before(q.before):
		return false
	}
	if q.label != "" && !slices.ContainsFunc(m.labels, func(l string) bool { return strings.Contains(l, q.label) }) {
		return false
	}
	for _, w := range q.words {
		if !has(m.from.name, w) && !has(m.subject, w) && !has(m.snippet, w) && !has(m.from.addr, w) {
			return false
		}
	}
	return true
}

// update makes the rows again when what they show changed, keeping the
// mails chosen
func (a *app) update() {
	k := rowsKey{a.folder, a.search, a.quick, a.sortBy, a.asc, a.threads, a.ver, len(a.opened)}
	if k == a.rowsKey && a.rows != nil {
		return
	}
	a.rowsKey = k
	// what is chosen, by mail
	// a conversation by its thread (below 0), a mail in an opened one by its id
	keyOf := func(r row) int {
		if r.depth == 0 && a.threads {
			return -r.msg.thread
		}
		return r.msg.id
	}
	chosen := map[int]bool{}
	for _, r := range a.sel.Rows() {
		if r < len(a.rows) {
			chosen[keyOf(a.rows[r])] = true
		}
	}
	cur := 0
	if a.cursor >= 0 && a.cursor < len(a.rows) {
		cur = keyOf(a.rows[a.cursor])
	}
	q := parseQuery(a.search)
	switch a.quick {
	case 1:
		q.unread = true
	case 2:
		q.starred = true
	case 3:
		q.file = true
	}
	var found []*message
	for _, m := range a.msgs {
		if inFolder(m, a.folder) && q.match(m) {
			found = append(found, m)
		}
	}
	less := func(x, y *message) int {
		d := 0
		switch a.sortBy {
		case 1:
			d = strings.Compare(strings.ToLower(x.from.name), strings.ToLower(y.from.name))
		case 2:
			d = strings.Compare(strings.ToLower(strings.TrimPrefix(x.subject, "Re: ")), strings.ToLower(strings.TrimPrefix(y.subject, "Re: ")))
		}
		if d == 0 {
			d = y.date.Compare(x.date) // the newest first
			if a.sortBy == 0 && a.asc {
				d = -d
			}
			return d
		}
		if a.asc {
			return d
		}
		return -d
	}
	a.rows = a.rows[:0]
	if a.threads {
		byThread := map[int][]*message{}
		var heads []*message
		for _, m := range found {
			if byThread[m.thread] == nil {
				heads = append(heads, m)
			}
			byThread[m.thread] = append(byThread[m.thread], m)
		}
		for i, h := range heads { // the newest of each
			for _, m := range byThread[h.thread] {
				if m.date.After(heads[i].date) {
					heads[i] = m
				}
			}
		}
		slices.SortStableFunc(heads, less)
		for _, h := range heads {
			ms := byThread[h.thread]
			r := row{msg: h, count: len(ms)}
			for _, m := range ms {
				r.unread = r.unread || m.unread
				r.starred = r.starred || m.starred
				r.attach = r.attach || len(m.attach) > 0
			}
			a.rows = append(a.rows, r)
			if a.opened[h.thread] && len(ms) > 1 {
				slices.SortFunc(ms, func(x, y *message) int { return x.date.Compare(y.date) })
				for _, m := range ms {
					a.rows = append(a.rows, row{msg: m, count: 1, depth: 1, unread: m.unread, starred: m.starred, attach: len(m.attach) > 0})
				}
			}
		}
	} else {
		slices.SortStableFunc(found, less)
		for _, m := range found {
			a.rows = append(a.rows, row{msg: m, count: 1, unread: m.unread, starred: m.starred, attach: len(m.attach) > 0})
		}
	}
	// the mails chosen are chosen again where they are now
	a.sel.Clear()
	a.cursor = -1
	for i, r := range a.rows {
		if chosen[keyOf(r)] {
			a.sel.Set(i, true)
		}
		if keyOf(r) == cur {
			a.cursor = i
		}
	}
}

// chosenMsgs are the mails the actions act on: those chosen, the whole of
// their conversations
func (a *app) chosenMsgs() []*message {
	rows := a.sel.Rows()
	if len(rows) == 0 && a.cursor >= 0 && a.cursor < len(a.rows) {
		rows = []int{a.cursor}
	}
	return a.msgsOf(rows)
}

// msgsOf are the mails of the rows: of a conversation, all of it in the folder
func (a *app) msgsOf(rows []int) []*message {
	threads := map[int]bool{}
	ids := map[int]bool{}
	for _, r := range rows {
		if r < 0 || r >= len(a.rows) {
			continue
		}
		if rw := a.rows[r]; rw.depth == 0 && a.threads {
			threads[rw.msg.thread] = true
		} else {
			ids[rw.msg.id] = true
		}
	}
	var out []*message
	for _, m := range a.msgs {
		if ids[m.id] || threads[m.thread] && inFolder(m, a.folder) {
			out = append(out, m)
		}
	}
	return out
}

// dragRow is what a row of the list gives when it is dragged: the row,
// with those chosen with it
type dragRow int

// --- Actions -------------------------------------------------------------------------------------------

func (a *app) moveTo(ms []*message, dest string) {
	for _, m := range ms {
		if slices.ContainsFunc(a.labels, func(f folder) bool { return f.key == dest }) {
			if !slices.Contains(m.labels, dest) {
				m.labels = append(m.labels, dest)
			}
			continue
		}
		if dest == "starred" {
			m.starred = true
			continue
		}
		m.folder = dest
	}
	a.ver++
}

func (a *app) remove(m *message) {
	a.msgs = slices.DeleteFunc(a.msgs, func(x *message) bool { return x == m })
	delete(a.byID, m.id)
	a.ver++
}

func (a *app) markRead(ms []*message, read bool) {
	for _, m := range ms {
		m.unread = !read
	}
	a.ver++
}

func (a *app) star(ms []*message) {
	on := !slices.ContainsFunc(ms, func(m *message) bool { return m.starred })
	for _, m := range ms {
		m.starred = on
	}
	a.ver++
}

func (a *app) trash(u *ui.Ctx, ms []*message) {
	if len(ms) == 0 {
		return
	}
	to := "trash"
	if a.folder == "trash" {
		for _, m := range ms {
			a.remove(m)
		}
		a.toast(u, fmt.Sprintf("%d deleted for ever", len(ms)))
		return
	}
	a.moveTo(ms, to)
	a.toast(u, fmt.Sprintf("%d moved to Trash", len(ms)))
}

// arrive brings a new mail to the Inbox
func (a *app) arrive() *message {
	r := a.rnd
	tp := topics[r.Intn(len(topics))]
	c := a.contacts[r.Intn(len(a.contacts))]
	a.nextID++
	m := &message{id: a.nextID, thread: a.nextID, from: c, to: []string{me}, subject: tp.subject, snippet: snippet(tp.text, r),
		seed: r.Int63(), date: a.now(), unread: true, folder: "inbox"}
	if tp.label != "" {
		m.labels = []string{tp.label}
	}
	a.add(m)
	if a.notify {
		id := m.id
		ui.Notify("New mail from "+c.name, m.subject, func() {
			ui.Post(func() {
				a.folder, a.search, a.quick = "inbox", "", 0
				a.update()
				a.show(id)
				a.u.Show()
				a.u.Wake()
			})
		})
	}
	return m
}

// show chooses the mail in the list and shows it
func (a *app) show(id int) {
	for i, r := range a.rows {
		if r.msg.id == id || r.msg.thread == a.byID[id].thread && r.depth == 0 {
			a.cursor = i
			a.sel.Only(i)
			a.read(r.msg)
			return
		}
	}
}

// read shows a mail in the reading pane, its conversation around it
func (a *app) read(m *message) {
	if m == nil {
		a.reading = 0
		return
	}
	if a.reading != m.id {
		a.reading = m.id
		a.expanded = map[int]bool{m.id: true}
		a.thread.ToStart()
	}
	if m.folder == "drafts" && m.draft != nil {
		a.comp = m.draft
		return
	}
	for _, x := range a.conversation(m) {
		if x.unread {
			x.unread = false
			a.expanded[x.id] = true
			a.ver++
		}
	}
}

// conversation is the mails of the conversation of m, the oldest first
func (a *app) conversation(m *message) []*message {
	var out []*message
	if !a.threads {
		return []*message{m}
	}
	for id := m.thread; id <= a.nextID; id++ { // a conversation's mails follow each other
		x := a.byID[id]
		if x == nil {
			if id > m.id+50 {
				break
			}
			continue
		}
		if x.thread != m.thread {
			if id > m.id {
				break
			}
			continue
		}
		if (x.folder == "trash") == (m.folder == "trash") {
			out = append(out, x)
		}
	}
	slices.SortFunc(out, func(x, y *message) int { return x.date.Compare(y.date) })
	return out
}

// docOf is the formatted text of a mail
func (a *app) docOf(m *message) *ui.RichDoc {
	if d := a.docs[m.id]; d != nil {
		return d
	}
	d := &ui.RichDoc{ImageFor: chartImage}
	d.SetHTML(a.bodyOf(m))
	a.docs[m.id] = d
	return d
}

// unread counts the unread mails of each folder
func (a *app) unread(f string) int {
	if a.unreadCache == nil || a.unreadVer != a.ver {
		a.unreadCache, a.unreadVer = map[string]int{}, a.ver
		for _, m := range a.msgs {
			if !m.unread && m.folder != "drafts" {
				continue
			}
			if m.folder == "drafts" {
				a.unreadCache["drafts"]++
				continue
			}
			a.unreadCache[m.folder]++
			for _, l := range m.labels {
				if m.folder != "trash" && m.folder != "spam" {
					a.unreadCache[l]++
					if i := strings.IndexByte(l, '/'); i > 0 {
						a.unreadCache[l[:i]]++
					}
				}
			}
		}
	}
	return a.unreadCache[f]
}

// --- The view ----------------------------------------------------------------------------------------------

func (a *app) applyTheme(u *ui.Ctx) { a.applyThemeTo(u) }

func (a *app) applyThemeTo(u *ui.Ctx) {
	t := ui.LightTheme()
	if a.dark {
		t = ui.DarkTheme()
	}
	if a.dark { // lighter: links and blue words readable on the dark
		t = t.WithAccent(color.NRGBA{0x5E, 0x9B, 0xF5, 255})
	} else {
		t = t.WithAccent(color.NRGBA{0x1A, 0x73, 0xE8, 255})
	}
	if a.compact {
		t = t.WithDensity(ui.DensityCompact)
	}
	u.SetTheme(t)
}

func (a *app) view(u *ui.Ctx) {
	if a.u == nil {
		a.u = u
		a.dark = ui.SystemDark()
		a.applyTheme(u)
		if a.live {
			go a.life(u)
		}
	}
	u.WindowPadding(0)
	a.update()
	if n := a.unread("inbox"); n != a.lastBadge || !a.titled {
		a.titled = true
		a.lastBadge = n
		if n > 0 {
			u.SetBadge(strconv.Itoa(n))
			u.SetTitle(fmt.Sprintf("Inbox (%d) – Mail", n))
		} else {
			u.SetBadge("")
			u.SetTitle("Mail")
		}
	}
	a.keys(u)
	w, _ := u.WindowSize()
	switch {
	case w < 640: // one pane at a time
		switch {
		case a.comp != nil:
			a.composerPane(u)
		case a.folders:
			a.folderPane(u)
		case a.reading != 0:
			a.readingPane(u, true)
		default:
			a.listPane(u)
		}
	case w < 980: // the folders on demand
		if a.folders {
			u.Spacing(0).SplitH("main", &a.split1, func() { a.folderPane(u) }, func() { a.listAndReader(u) })
		} else {
			a.listAndReader(u)
		}
	default:
		u.Spacing(0).SplitH("main", &a.split1, func() { a.folderPane(u) }, func() { a.listAndReader(u) })
	}
	if a.comp != nil && a.comp.closed {
		a.comp = nil
	}
	if a.comp != nil {
		a.comp.autosave(u)
	}
	a.dialogs(u)
}

func (a *app) listAndReader(u *ui.Ctx) {
	u.Spacing(0).SplitH("panes", &a.split2, func() { a.listPane(u) }, func() {
		if a.comp != nil {
			a.composerPane(u)
		} else {
			a.readingPane(u, false)
		}
	})
}

func (a *app) life(u *ui.Ctx) {
	t := time.NewTicker(45 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-u.Done():
			return
		case <-t.C:
			ui.Post(func() {
				a.arrive()
				u.Wake()
			})
		}
	}
}

func (a *app) keys(u *ui.Ctx) {
	if u.Shortcut(ui.KeyN, ui.Mods{Ctrl: true}) {
		a.comp = a.compose("new", nil)
	}
	if u.Shortcut(ui.KeyF, ui.Mods{Ctrl: true}) {
		a.focusSearch = true
	}
	if s, ok := u.Typed(); ok && a.comp == nil {
		cur := a.current()
		switch s {
		case "c":
			a.comp = a.compose("new", nil)
		case "r", "a", "f":
			if cur != nil {
				a.comp = a.compose(map[string]string{"r": "reply", "a": "all", "f": "forward"}[s], cur)
			}
		case "e":
			a.moveTo(a.chosenMsgs(), "archive")
		case "s":
			a.star(a.chosenMsgs())
		case "#":
			a.trash(u, a.chosenMsgs())
		case "u":
			a.markRead(a.chosenMsgs(), false)
		case "/":
			a.focusSearch = true
		case "j", "k":
			if n := len(a.rows); n > 0 {
				d := map[string]int{"j": 1, "k": -1}[s]
				a.cursor = max(0, min(n-1, a.cursor+d))
				a.sel.Only(a.cursor)
				a.read(a.rows[a.cursor].msg)
				a.focusList = true
			}
		}
	}
}

// current is the mail of the reading pane
func (a *app) current() *message {
	if a.reading == 0 {
		return nil
	}
	return a.byID[a.reading]
}

// --- The folders ------------------------------------------------------------------------------------------

func (a *app) folderPane(u *ui.Ctx) {
	th := u.Theme()
	u.Spacing(8).Padding(10).Col(func() {
		u.Row(func() {
			if u.Primary().Icon(ui.IconEdit).Button("Compose") {
				a.comp = a.compose("new", nil)
				a.folders = false
			}
			u.Spacer()
			if u.IconButton(ui.IconSettings, "Settings") {
				a.settings = !a.settings
			}
			u.Popover("settings", &a.settings, func() {
				u.Style(ui.Bold).Label("Settings")
				if u.Switch("Dark theme", &a.dark) {
					a.applyTheme(u)
				}
				if u.Switch("Compact", &a.compact) {
					a.applyTheme(u)
				}
				u.Switch("Conversations", &a.threads)
				u.Switch("Notifications", &a.notify)
				u.Separator()
				u.Color(th.DimText).Label("you@example.com")
			})
		})
	})
	before := a.folder
	u.Look(ui.WidgetStyle{NoBorder: true, Radius: -1}).Tree("folders", &a.folder, func() {
		for _, f := range systemFolders {
			a.folderItem(u, f, nil)
		}
		u.Expanded(true).Icon(ui.IconTag).TreeItem("labels", "Labels", func() {
			for _, f := range a.labels {
				if strings.Contains(f.key, "/") {
					continue
				}
				var kids func()
				if f.key == "work" {
					kids = func() {
						for _, g := range a.labels {
							if strings.HasPrefix(g.key, "work/") {
								a.folderItem(u, g, nil)
							}
						}
					}
				}
				a.folderItem(u, f, kids)
			}
		})
	})
	if a.folder != before {
		if a.folder == "labels" {
			a.folder = before
		} else {
			a.sel.Clear()
			a.cursor = -1
			a.reading = 0
			a.folders = false
			a.update()
		}
	}
	u.Padding(8).Row(func() {
		if u.Icon(ui.IconAdd).Button("New label") {
			a.newLabelOpen, a.newLabel = true, ""
		}
	})
}

func (a *app) folderItem(u *ui.Ctx, f folder, kids func()) {
	n := a.unread(f.key)
	if n > 0 {
		if f.key == "drafts" {
			u.Trailing(strconv.Itoa(n))
		} else {
			u.Style(ui.Bold).Trailing(count(n))
		}
	}
	if f.label {
		u.Color(f.col)
	}
	if kids != nil {
		u.Expanded(true)
	}
	u.Icon(f.icon).TreeItem(f.key, f.name, kids)
	if p, ok := u.DropTarget(); ok {
		if r, ok := p.(dragRow); ok {
			rows := []int{int(r)}
			if a.sel.Has(int(r)) {
				rows = a.sel.Rows()
			}
			ms := a.msgsOf(rows)
			a.moveTo(ms, f.key)
			a.toast(u, fmt.Sprintf("%d moved to %s", len(ms), f.name))
		}
	}
	u.ContextMenu("folder", func() {
		if u.Enabled(n > 0).MenuItem("Mark all as &read", "") {
			for _, m := range a.msgs {
				if inFolder(m, f.key) {
					m.unread = false
				}
			}
			a.ver++
		}
		if f.key == "trash" || f.key == "spam" {
			if u.MenuItem("&Empty "+f.name, "") {
				a.folder = f.key
				a.emptyAsk = true
			}
		}
	})
}

func count(n int) string {
	if n > 9999 {
		return fmt.Sprintf("%dK", n/1000)
	}
	return strconv.Itoa(n)
}

// --- The list -----------------------------------------------------------------------------------------------

func (a *app) folderName() string {
	for _, f := range append(slices.Clone(systemFolders), a.labels...) {
		if f.key == a.folder {
			return f.name
		}
	}
	return a.folder
}

func (a *app) listPane(u *ui.Ctx) {
	th := u.Theme()
	w, _ := u.WindowSize()
	u.Spacing(6).Padding(8).Col(func() {
		u.Spacing(6).Row(func() {
			if w < 980 && u.IconButton(ui.IconMenu, "Folders") {
				a.folders = !a.folders
			}
			u.Weight(1).Placeholder("Search mail (from: has:attachment is:unread)").TextBox("search", &a.search)
			if a.focusSearch {
				u.Focus()
				a.focusSearch = false
			}
			if a.search != "" && u.IconButton(ui.IconClose, "Clear the search") {
				a.search = ""
			}
		})
		u.Spacing(6).Row(func() {
			u.Weight(1).Segments("quick", &a.quick, []string{"All", "Unread", "Starred", "Files"})
			u.Combo("sort", &a.sortBy, []string{"Date", "Sender", "Subject"})
			icon := ui.IconDown
			if a.asc {
				icon = ui.IconUp
			}
			if u.IconButton(icon, "Order") {
				a.asc = !a.asc
			}
		})
		u.Row(func() {
			u.Style(ui.Bold).Label(a.folderName())
			u.Spacer()
			if k := a.sel.Len(); k > 1 {
				u.Color(th.Accent).Labelf("%d chosen", k)
			} else {
				u.Color(th.DimText).Labelf("%d", len(a.rows))
			}
		})
	})
	u.Separator()
	a.update()
	old := a.cursor
	changed := u.Look(ui.WidgetStyle{NoBorder: true, Radius: -1}).Multi(&a.sel).List("mails", len(a.rows), &a.cursor, func(i int) { a.listRow(u, i) })
	if a.focusList {
		u.Focus()
		a.focusList = false
	}
	activated := u.Activated()
	if (changed || a.cursor != old) && a.cursor >= 0 && a.cursor < len(a.rows) && a.sel.Len() <= 1 {
		a.read(a.rows[a.cursor].msg)
	}
	if activated && a.cursor >= 0 && a.cursor < len(a.rows) {
		m := a.rows[a.cursor].msg
		if m.folder == "drafts" && m.draft != nil {
			a.comp = m.draft
		} else if a.threads && a.rows[a.cursor].count > 1 && a.rows[a.cursor].depth == 0 {
			a.toggleThread(a.rows[a.cursor].msg.thread)
		}
	}
	if u.Focused() {
		if u.Shortcut(ui.KeyDelete, ui.Mods{}) {
			a.trash(u, a.chosenMsgs())
		}
		if a.threads && a.cursor >= 0 && a.cursor < len(a.rows) {
			r := a.rows[a.cursor]
			if r.count > 1 && r.depth == 0 && (u.Shortcut(ui.KeyRight, ui.Mods{}) && !a.opened[r.msg.thread] ||
				u.Shortcut(ui.KeyLeft, ui.Mods{}) && a.opened[r.msg.thread]) {
				a.toggleThread(r.msg.thread)
			}
		}
	}
	u.ContextMenu("mails", func() { a.mailMenu(u) })
	if len(a.rows) == 0 {
		u.Padding(20).Col(func() {
			u.Align(ui.AlignCenter).Color(th.DimText).Label("No mail here")
		})
	}
}

func (a *app) toggleThread(t int) {
	if a.opened[t] {
		delete(a.opened, t)
	} else {
		a.opened[t] = true
	}
}

func (a *app) mailMenu(u *ui.Ctx) {
	ms := a.chosenMsgs()
	if len(ms) == 0 {
		return
	}
	one := len(ms) == 1 || a.sel.Len() <= 1
	cur := a.rows[max(0, min(a.cursor, len(a.rows)-1))].msg
	if u.Enabled(one).MenuItem("&Reply", "R") {
		a.comp = a.compose("reply", cur)
	}
	if u.Enabled(one).MenuItem("Reply &all", "A") {
		a.comp = a.compose("all", cur)
	}
	if u.Enabled(one).MenuItem("&Forward", "F") {
		a.comp = a.compose("forward", cur)
	}
	u.MenuSeparator()
	unread := slices.ContainsFunc(ms, func(m *message) bool { return m.unread })
	if u.MenuItem(map[bool]string{true: "Mark as r&ead", false: "Mark as &unread"}[unread], "U") {
		a.markRead(ms, unread)
	}
	if u.MenuItem("&Star", "S") {
		a.star(ms)
	}
	u.Menu("&Move to", func() {
		for _, f := range systemFolders {
			if f.key == "starred" || f.key == "drafts" || f.key == "sent" {
				continue
			}
			if u.Enabled(f.key != a.folder).MenuItem(f.name, "") {
				a.moveTo(ms, f.key)
			}
		}
	})
	u.Menu("&Label", func() {
		for _, f := range a.labels {
			on := !slices.ContainsFunc(ms, func(m *message) bool { return !slices.Contains(m.labels, f.key) })
			if u.MenuCheck(f.name, "", &on) {
				for _, m := range ms {
					if on {
						if !slices.Contains(m.labels, f.key) {
							m.labels = append(m.labels, f.key)
						}
					} else {
						m.labels = slices.DeleteFunc(m.labels, func(l string) bool { return l == f.key })
					}
				}
				a.ver++
			}
		}
	})
	u.MenuSeparator()
	if u.MenuItem("Arc&hive", "E") {
		a.moveTo(ms, "archive")
	}
	if u.MenuItem("&Delete", "Del") {
		a.trash(u, ms)
	}
}

func (a *app) labelOf(key string) (folder, bool) {
	for _, f := range a.labels {
		if f.key == key {
			return f, true
		}
	}
	return folder{}, false
}

func (a *app) when(t time.Time) string {
	now := a.now()
	switch {
	case t.Year() == now.Year() && t.YearDay() == now.YearDay():
		return t.Format("15:04")
	case now.Sub(t) < 6*24*time.Hour:
		return t.Format("Mon")
	case t.Year() == now.Year():
		return t.Format("2 Jan")
	}
	return t.Format("02.01.06")
}

func (a *app) listRow(u *ui.Ctx, i int) {
	th := u.Theme()
	r := a.rows[i]
	m := r.msg
	style := ui.FontStyle(0)
	if r.unread {
		style = ui.Bold
	}
	u.Spacing(8).Weight(1).Row(func() {
		if r.depth > 0 {
			u.Space(26)
		}
		u.Size(8, 8).Col(func() {
			if r.unread {
				u.Look(ui.WidgetStyle{Fill: th.Accent}).Badge("")
			}
		})
		u.Size(34, 34).Avatar(m.from.name, nil)
		u.Weight(1).Spacing(1).Col(func() {
			u.Spacing(6).Row(func() {
				who := m.from.name
				if a.folder == "sent" || a.folder == "drafts" {
					who = "To: " + strings.Join(names(m.to), ", ")
				}
				u.Weight(1).Style(style).Label(who)
				if r.count > 1 && r.depth == 0 {
					u.Color(th.DimText).Labelf("%d", r.count)
				}
				if r.attach {
					u.Color(th.DimText).Size(14, 14).IconLabel(ui.IconAttach)
				}
				col := th.DimText
				if r.unread {
					col = th.Accent
				}
				u.Color(col).Style(style).Label(a.when(m.date))
			})
			u.Spacing(6).Row(func() {
				subject := m.subject
				if subject == "" {
					subject = "(no subject)"
				}
				u.Weight(1).Style(style).Label(subject)
				for _, l := range m.labels {
					if f, ok := a.labelOf(l); ok {
						u.Look(ui.WidgetStyle{Fill: mix(th.Field, f.col, 0.18), Text: f.col}).Badge(f.name)
					}
				}
			})
			u.Spacing(6).Row(func() {
				u.Weight(1).Color(th.DimText).Label(m.snippet)
				if a.threads && r.count > 1 && r.depth == 0 {
					icon := ui.IconDown
					if a.opened[m.thread] {
						icon = ui.IconUp
					}
					if u.Size(18, 18).IconButton(icon, "Show the conversation") {
						a.toggleThread(m.thread)
					}
				}
				star := ui.IconStar
				col := th.DimText
				if r.starred {
					col = color.NRGBA{0xE8, 0xA3, 0x17, 255}
				}
				if u.Look(ui.WidgetStyle{Text: col}).Size(18, 18).IconButton(star, "Star") {
					a.star([]*message{m})
				}
			})
		})
	})
	// dragged: the mails chosen, or this one
	label := m.subject
	if a.sel.Has(i) && a.sel.Len() > 1 {
		label = fmt.Sprintf("%d conversations", a.sel.Len())
	}
	u.DragSource(dragRow(i), label)
}

func names(addrs []string) []string {
	out := make([]string, len(addrs))
	for i, s := range addrs {
		out[i] = strings.Fields(nameOf(s) + " ")[0]
	}
	return out
}

func mix(a, b color.NRGBA, k float64) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k + 0.5) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

// --- Reading ---------------------------------------------------------------------------------------------------

func (a *app) readingPane(u *ui.Ctx, narrow bool) {
	th := u.Theme()
	if k := a.sel.Len(); k > 1 {
		u.Spacer()
		u.Align(ui.AlignCenter).Spacing(10).Col(func() {
			u.Align(ui.AlignCenter).Style(ui.Bold).FontSize(18).Labelf("%d conversations chosen", k)
			u.Spacing(6).Row(func() {
				ms := a.chosenMsgs()
				if u.Icon(ui.IconMail).Button("Mark as read") {
					a.markRead(ms, true)
				}
				if u.Icon(ui.IconArchive).Button("Archive") {
					a.moveTo(ms, "archive")
				}
				if u.Icon(ui.IconTrash).Button("Delete") {
					a.trash(u, ms)
				}
			})
			u.Align(ui.AlignCenter).Color(th.DimText).Label("Drag them to a folder or a label to move them")
		})
		u.Spacer()
		return
	}
	m := a.current()
	if m == nil {
		u.Spacer()
		u.Align(ui.AlignCenter).Spacing(6).Col(func() {
			u.Align(ui.AlignCenter).Color(th.DimText).Size(48, 48).IconLabel(ui.IconMail)
			u.Align(ui.AlignCenter).Color(th.DimText).Label("Choose a mail to read")
		})
		u.Spacer()
		return
	}
	conv := a.conversation(m)
	if len(conv) == 0 {
		conv = []*message{m}
	}
	// the bar of actions
	u.Padding(6).Spacing(2).Wrap(func() {
		if narrow && u.IconButton(ui.IconLeft, "Back to the list") {
			a.reading = 0
		}
		last := conv[len(conv)-1]
		if u.IconButton(ui.IconReply, "Reply (R)") {
			a.comp = a.compose("reply", last)
		}
		if u.IconButton(ui.IconReplyAll, "Reply all (A)") {
			a.comp = a.compose("all", last)
		}
		if u.IconButton(ui.IconForward, "Forward (F)") {
			a.comp = a.compose("forward", last)
		}
		u.Separator()
		if u.IconButton(ui.IconArchive, "Archive (E)") {
			a.moveTo(conv, "archive")
			a.toast(u, "Archived")
		}
		if u.IconButton(ui.IconTrash, "Delete (#)") {
			a.trash(u, conv)
		}
		if u.IconButton(ui.IconMail, "Mark as unread (U)") {
			a.markRead(conv[len(conv)-1:], false)
			a.reading = 0
		}
		u.IconButton(ui.IconMoreV, "More")
		u.DropMenu("more", func() { a.mailMenu(u) })
	})
	u.Separator()
	u.ScrollView("thread", &a.thread, func() {
		u.Padding(14).Spacing(10).Col(func() {
			u.Spacing(8).Wrap(func() {
				u.Style(ui.Bold).FontSize(20).Label(strings.TrimPrefix(m.subject, "Re: "))
				for _, l := range m.labels {
					if f, ok := a.labelOf(l); ok {
						u.Look(ui.WidgetStyle{Fill: mix(th.Field, f.col, 0.18), Text: f.col}).Badge(f.name)
					}
				}
			})
			for _, x := range conv {
				u.ID(x.id, func() { a.mailCard(u, x, len(conv) == 1) })
			}
		})
	})
}

// mailCard is one mail of the conversation: open, or a line that opens
func (a *app) mailCard(u *ui.Ctx, m *message, only bool) {
	th := u.Theme()
	open := only || a.expanded[m.id]
	u.Look(ui.WidgetStyle{Fill: th.Field, Border: th.Border, Radius: 8}).Padding(12).Spacing(8).Col(func() {
		u.Spacing(10).Row(func() {
			u.Size(38, 38).Avatar(m.from.name, nil)
			u.Weight(1).Spacing(1).Col(func() {
				u.Spacing(6).Row(func() {
					u.Style(ui.Bold).Label(m.from.name)
					u.Weight(1).Color(th.DimText).Label("<" + m.from.addr + ">")
				})
				if open {
					to := "to " + strings.Join(names(m.to), ", ")
					if len(m.cc) > 0 {
						to += ", cc " + strings.Join(names(m.cc), ", ")
					}
					u.Color(th.DimText).Label(to)
				} else {
					u.Color(th.DimText).Label(m.snippet)
				}
			})
			u.Color(th.DimText).Label(m.date.Format("2 Jan 2006, 15:04"))
			col := th.DimText
			if m.starred {
				col = color.NRGBA{0xE8, 0xA3, 0x17, 255}
			}
			if u.Look(ui.WidgetStyle{Text: col}).IconButton(ui.IconStar, "Star") {
				a.star([]*message{m})
			}
		})
		if u.Clicked() && !only {
			a.expanded[m.id] = !open
		}
		if !open {
			return
		}
		res := u.Look(ui.WidgetStyle{NoBorder: true, Fill: th.Field}).RichEditor("body", a.docOf(m), &ui.RichOptions{ReadOnly: true, Fit: true, Padding: -1, Spacing: 8})
		if res.Link != "" {
			if err := openLink(res.Link); err != nil {
				a.toast(u, "Not opened: "+res.Link)
			}
		}
		if len(m.attach) > 0 {
			u.Separator()
			u.Color(th.DimText).Label(map[bool]string{true: "1 attachment", false: fmt.Sprintf("%d attachments", len(m.attach))}[len(m.attach) == 1])
			u.Spacing(8).Wrap(func() {
				for i, f := range m.attach {
					u.ID(i, func() {
						u.Look(ui.WidgetStyle{Fill: th.Background, Border: th.Border, Radius: 6, FillHover: mix(th.Background, th.Accent, 0.1)}).
							Padding(8).Spacing(8).Row(func() {
							u.Color(th.Accent).Size(22, 22).IconLabel(fileIcon(f.name))
							u.Spacing(0).Col(func() {
								u.Label(f.name)
								u.Color(th.DimText).Label(size(f.size))
							})
							if u.IconButton(ui.IconDownload, "Save "+f.name) {
								u.SaveFile(ui.FileDialog{Title: "Save", Name: f.name}, func(path string, err error) {
									if err == nil && path != "" {
										a.toast(a.u, "Saved "+baseName(path))
									}
								})
							}
						})
						u.Tooltip(f.name + ", " + size(f.size))
					})
				}
			})
		}
		if m == a.conversation(m)[len(a.conversation(m))-1] && m.folder != "drafts" {
			u.Spacing(6).Row(func() {
				if u.Icon(ui.IconReply).Button("Reply") {
					a.comp = a.compose("reply", m)
				}
				if u.Icon(ui.IconReplyAll).Button("Reply all") {
					a.comp = a.compose("all", m)
				}
				if u.Icon(ui.IconForward).Button("Forward") {
					a.comp = a.compose("forward", m)
				}
			})
		}
	})
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func fileIcon(name string) ui.Icon {
	switch {
	case strings.HasSuffix(name, ".jpg"), strings.HasSuffix(name, ".png"):
		return ui.IconImage
	}
	return ui.IconFile
}

func (a *app) composerPane(u *ui.Ctx) {
	c := a.comp
	th := u.Theme()
	u.Padding(8).Spacing(8).Row(func() {
		title := c.subject
		if title == "" {
			title = "New message"
		}
		u.Weight(1).Style(ui.Bold).FontSize(17).Label(title)
		if u.IconButton(ui.IconClose, "Close (the draft is kept)") {
			if c.dirty || !c.body.Empty() {
				c.saveDraft()
			}
			a.comp = nil
		}
	})
	u.Look(ui.WidgetStyle{Fill: th.Field}).Spacing(0).Weight(1).Col(func() {
		c.view(u, false)
	})
}

func (a *app) dialogs(u *ui.Ctx) {
	if u.Prompt("newlabel", "New label", "The name of the label:", &a.newLabel, &a.newLabelOpen) == ui.DialogAccept {
		if name := strings.TrimSpace(a.newLabel); name != "" {
			key := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
			a.labels = append(a.labels, folder{key: key, name: name, icon: ui.IconTag, col: ui.AvatarColor(name), label: true})
		}
	}
	if u.Confirm("empty", "Empty", "Delete every mail of "+a.folderName()+" for ever?", "Delete", "Cancel", &a.emptyAsk) == ui.DialogAccept {
		f := a.folder
		a.msgs = slices.DeleteFunc(a.msgs, func(m *message) bool {
			if m.folder == f {
				delete(a.byID, m.id)
				return true
			}
			return false
		})
		a.ver++
	}
}
