// Package chat is a messenger: a list of chats with pictures, unread counts
// and drafts; a feed of messages in bubbles that keeps its place while the
// history loads above and follows new messages at the bottom; replies,
// reactions, pictures, files, voice messages, search, a field that grows.
// The other side answers by itself.
//
//	go run . chat
package chat

import (
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

type app struct {
	*model
	u      *ui.Ctx
	cur    *chat
	sel    int // in the list shown
	split  float64
	search string
	folder int // 0 all, 1 unread, 2 groups

	replyTo, editing int // message ids
	pending          []string
	emojiOpen        bool
	reactFor         int // the message whose reaction picker is open
	reactOpen        bool
	info             bool
	settings         bool
	dark             bool
	compact          bool

	finding    bool
	focusFind  bool // the search box takes the focus at the next run
	focusDraft bool // the field of the message
	find       string
	findAt     int // the index in the matches
	jumpTo     int // the message to show
	flash      int // shown lit for a moment
	flashEnd   time.Time
	hover      int // the message under the pointer

	viewer    bool
	viewerMsg *message
	confirm   bool // delete
	delMsg    int
	forward   bool
	fwdMsg    int
	fwdSel    int

	clock func() time.Time // now: the tests stop it
}

// New returns the view of a messenger window
func New() func(u *ui.Ctx) {
	a := newApp(time.Now(), time.Now)
	return a.view
}

func newApp(now time.Time, clock func() time.Time) *app {
	a := &app{model: newModel(now), split: 0.32, sel: -1, clock: clock}
	return a
}

func (a *app) now() time.Time { return a.clock() }

// later runs f on the UI thread after d, and shows what it changed
func (a *app) later(d time.Duration, f func()) {
	u := a.u
	time.AfterFunc(d, func() {
		ui.Post(func() {
			select {
			case <-u.Done():
				return
			default:
			}
			f()
			u.Wake()
		})
	})
}

// shown are the chats of the list: the folder, the search, pinned first
func (a *app) shown() []*chat {
	var out []*chat
	q := strings.ToLower(strings.TrimSpace(a.search))
	for _, c := range a.chats {
		switch {
		case a.folder == 1 && c.unread == 0,
			a.folder == 2 && !c.group:
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(c.title), q) {
			found := false
			for _, m := range c.msgs {
				if strings.Contains(strings.ToLower(m.text), q) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(x, y *chat) int {
		if x.pinned != y.pinned {
			if x.pinned {
				return -1
			}
			return 1
		}
		return last(y).at.Compare(last(x).at)
	})
	return out
}

func last(c *chat) message {
	if len(c.msgs) == 0 {
		return message{}
	}
	return c.msgs[len(c.msgs)-1]
}

func (a *app) open(c *chat) {
	if a.cur == c {
		return
	}
	a.cur = c
	a.replyTo, a.editing, a.finding, a.find, a.info = 0, 0, false, "", a.info && c != nil
	a.pending = nil
	if c == nil {
		return
	}
	a.focusDraft = true // what is typed goes to the field of the chat
	c.firstUnread = 0
	if c.unread > 0 && c.unread <= len(c.msgs) {
		c.firstUnread = c.msgs[len(c.msgs)-c.unread].id
		a.jumpTo = c.firstUnread
	} else {
		c.feed.ToEnd()
	}
	c.newBelow = 0
}

func (a *app) view(u *ui.Ctx) {
	if a.u == nil {
		a.u = u
		a.dark = ui.SystemDark()
		a.applyTheme(u)
		go a.life(u)
	}
	u.WindowPadding(0)
	unread := 0
	for _, c := range a.chats {
		if !c.muted {
			unread += c.unread
		}
	}
	if unread > 0 {
		u.SetTitle(fmt.Sprintf("Messenger (%d)", unread))
		u.SetBadge(fmt.Sprint(unread))
	} else {
		u.SetTitle("Messenger")
		u.SetBadge("")
	}
	a.keys(u)
	u.Spacing(0).SplitH("main", &a.split, a.sidebar, func() {
		if a.cur == nil {
			u.Spacer()
			u.Align(ui.AlignCenter).Look(ui.WidgetStyle{Fill: u.Theme().Field}).Padding(10).Row(func() {
				u.Color(u.Theme().DimText).Label("Choose a chat to start messaging")
			})
			u.Spacer()
			return
		}
		w, _ := u.WindowSize()
		if a.info && float64(w)*(1-a.split)-260 < 340 { // no room beside: instead of the chat
			u.Padding(6).Row(func() {
				if u.IconButton(ui.IconLeft, "Back to the chat") {
					a.info = false
				}
				u.Style(ui.Bold).Label("Info")
			})
			u.Separator()
			u.Weight(1).Col(func() { a.infoPanel(u) })
		} else if a.info {
			u.Spacing(0).Weight(1).Row(func() {
				u.Weight(1).Col(func() { a.chatView(u) })
				u.Separator()
				u.Size(260, 0).Col(func() { a.infoPanel(u) })
			})
		} else {
			a.chatView(u)
		}
	})
	a.dialogs(u)
}

func (a *app) applyTheme(u *ui.Ctx) {
	t := ui.LightTheme()
	if a.dark {
		t = ui.DarkTheme()
	}
	t = t.WithAccent(color.NRGBA{0x2F, 0x7C, 0xF6, 255})
	if a.compact {
		t = t.WithDensity(ui.DensityCompact)
	}
	u.SetTheme(t)
}

func (a *app) keys(u *ui.Ctx) {
	ctrl := ui.Mods{Ctrl: true}
	if u.Shortcut(ui.KeyF, ctrl) && a.cur != nil {
		a.finding, a.focusFind = true, true
	}
	if u.Shortcut(ui.KeyEsc, ui.Mods{}) {
		switch {
		case a.emojiOpen:
			a.emojiOpen = false
		case a.replyTo != 0 || a.editing != 0:
			if a.editing != 0 && a.cur != nil {
				a.cur.draft = ""
			}
			a.replyTo, a.editing = 0, 0
		case a.finding:
			a.finding, a.find = false, ""
		case a.info:
			a.info = false
		}
	}
	// Alt+Up and Down: the chat above and below
	if list := a.shown(); len(list) > 0 {
		d := 0
		if u.Shortcut(ui.KeyUp, ui.Mods{Alt: true}) {
			d = -1
		}
		if u.Shortcut(ui.KeyDown, ui.Mods{Alt: true}) {
			d = 1
		}
		if d != 0 {
			k := slices.Index(list, a.cur) + d
			if k >= 0 && k < len(list) {
				a.open(list[k])
			}
		}
	}
}

// --- The list of chats ---------------------------------------------------------------

// narrow tells whether the list of chats is too narrow for names: it
// shows the pictures only
func (a *app) narrow() bool {
	w, _ := a.u.WindowSize()
	return float64(w)*a.split < 230
}

func (a *app) sidebar() {
	u := a.u
	th := u.Theme()
	if a.narrow() {
		list := a.shown()
		a.sel = slices.Index(list, a.cur)
		if u.Look(ui.WidgetStyle{NoBorder: true, Radius: -1}).List("chats", len(list), &a.sel, func(i int) {
			c := list[i]
			u.Weight(1).Row(func() {
				u.Spacer()
				u.Stack(func() { // the count over the picture
					u.Padding(3).Col(func() {
						if !c.group && len(c.members) == 1 && a.people[c.members[0]].online {
							u.Color(th.Success)
						}
						u.Size(46, 46).Avatar(c.title, nil)
					})
					if c.unread > 0 {
						u.Row(func() { // at the top right
							u.Spacer()
							u.Col(func() {
								if c.muted {
									u.Look(ui.WidgetStyle{Fill: th.DimText})
								}
								u.Badge(count(c.unread))
								u.Spacer()
							})
						})
					}
				})
				u.Tooltip(c.title)
				u.Spacer()
			})
		}) && a.sel >= 0 {
			a.open(list[a.sel])
		}
		return
	}
	u.Spacing(6).Padding(8).Col(func() {
		u.Row(func() {
			if u.IconButton(ui.IconMenu, "Settings") {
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
				u.Separator()
				u.Labelf("Signed in as %s", "you@example.com")
			})
			u.Weight(1).Placeholder("Search").TextBox("search", &a.search)
			if u.Shortcut(ui.KeyK, ui.Mods{Ctrl: true}) {
				u.Focus()
			}
			if a.search != "" && u.IconButton(ui.IconClose, "Clear the search") {
				a.search = ""
			}
		})
		u.Align(ui.AlignFill).Segments("folders", &a.folder, []string{"All", "Unread", "Groups"})
	})
	list := a.shown()
	a.sel = slices.Index(list, a.cur)
	if u.Look(ui.WidgetStyle{NoBorder: true, Radius: -1}).List("chats", len(list), &a.sel, func(i int) { a.chatRow(u, list[i]) }) && a.sel >= 0 {
		a.open(list[a.sel])
	}
	u.ContextMenu("chat", func() {
		if a.sel < 0 || a.sel >= len(list) {
			return
		}
		c := list[a.sel]
		if u.MenuItem(map[bool]string{true: "Unpin", false: "&Pin"}[c.pinned], "") {
			c.pinned = !c.pinned
		}
		if u.MenuItem(map[bool]string{true: "Unmute", false: "&Mute"}[c.muted], "") {
			c.muted = !c.muted
		}
		if c.unread > 0 {
			if u.MenuItem("Mark as &read", "") {
				c.unread = 0
			}
		} else if u.MenuItem("Mark as &unread", "") {
			c.unread = 1
		}
		u.MenuSeparator()
		if u.MenuItem("&Clear history", "") {
			c.msgs, c.older, c.unread = nil, 0, 0
		}
	})
	if len(list) == 0 {
		u.Padding(16).Col(func() { u.Color(th.DimText).Text("No chats found") })
	}
}

func (a *app) chatRow(u *ui.Ctx, c *chat) {
	th := u.Theme()
	lm := last(c)
	u.Weight(1).Spacing(10).Row(func() {
		online := !c.group && len(c.members) == 1 && a.people[c.members[0]].online
		if online {
			u.Color(th.Success)
		}
		u.Size(46, 46).Avatar(c.title, nil)
		u.Weight(1).Spacing(2).Col(func() {
			u.Spacing(4).Row(func() {
				if c.group {
					u.Size(14, 14).IconLabel(ui.IconUser)
				}
				u.Weight(1).Style(ui.Bold).Label(c.title)
				if c.muted {
					u.Size(14, 14).IconLabel(ui.IconBellOff)
				}
				if lm.from == 0 && !lm.system && len(c.msgs) > 0 {
					a.ticks(u, lm, th.Accent)
				}
				if len(c.msgs) > 0 {
					u.Color(th.DimText).Label(when(lm.at, a.now()))
				}
			})
			u.Spacing(4).Row(func() {
				switch {
				case c.typing != 0:
					u.Weight(1).Color(th.Accent).Label(a.typingText(c))
				case c.draft != "" && c != a.cur:
					u.Color(th.Danger).Label("Draft:")
					u.Weight(1).Color(th.DimText).Label(c.draft)
				default:
					text := preview(lm)
					if c.group && !lm.system && len(c.msgs) > 0 {
						who := "You"
						if lm.from != 0 {
							who = strings.Fields(names[lm.from])[0]
						}
						u.Label(who + ":")
					}
					u.Weight(1).Color(th.DimText).Label(text)
				}
				switch {
				case c.unread > 0:
					if c.muted {
						u.Look(ui.WidgetStyle{Fill: th.DimText})
					}
					u.Badge(count(c.unread))
				case c.pinned:
					u.Size(14, 14).IconLabel(ui.IconPin)
				}
			})
		})
	})
}

func count(n int) string {
	if n > 999 {
		return fmt.Sprintf("%dK", n/1000)
	}
	return fmt.Sprint(n)
}

func (a *app) typingText(c *chat) string {
	if c.group {
		return strings.Fields(names[c.typing])[0] + " is typing…"
	}
	return "typing…"
}

// ticks shows whether a message of the user was read: one check sent, two read
func (a *app) ticks(u *ui.Ctx, m message, col color.NRGBA) {
	icon := ui.IconCheck
	if m.read {
		icon = ui.IconChecks
	}
	u.Color(col).Size(15, 15).IconLabel(icon)
}

// --- A chat ------------------------------------------------------------------------------

func (a *app) chatView(u *ui.Ctx) {
	c := a.cur
	th := u.Theme()
	// the head: who, the status, the buttons
	u.Spacing(10).Padding(8).Row(func() {
		online := !c.group && len(c.members) == 1 && a.people[c.members[0]].online
		if online {
			u.Color(th.Success)
		}
		u.Size(38, 38).Avatar(c.title, nil)
		if u.Clicked() {
			a.info = !a.info
		}
		u.Weight(1).Spacing(0).Col(func() {
			u.Style(ui.Bold).Label(c.title)
			switch {
			case c.typing != 0:
				u.Color(th.Accent).Label(a.typingText(c))
			case c.group:
				on := 0
				for _, p := range c.members {
					if a.people[p].online {
						on++
					}
				}
				u.Color(th.DimText).Labelf("%d members, %d online", len(c.members)+1, on)
			case len(c.members) == 1:
				p := a.people[c.members[0]]
				if p.online {
					u.Color(th.Accent).Label("online")
				} else {
					u.Color(th.DimText).Label(seen(p, a.now()))
				}
			default:
				u.Color(th.DimText).Label("your notes")
			}
		})
		if u.IconButton(ui.IconSearch, "Search in the chat (Ctrl+F)") {
			a.finding, a.focusFind = !a.finding, !a.finding
			a.find = ""
		}
		if !c.group && len(c.members) > 0 {
			if u.IconButton(ui.IconPhone, "Call") {
				u.Toast("Calling " + c.title + "…")
			}
			if u.IconButton(ui.IconVideo, "Video call") {
				u.Toast("Starting a video call…")
			}
		}
		if u.IconToggle(ui.IconInfo, "Info", a.info) {
			a.info = !a.info
		}
	})
	u.Separator()
	if a.finding {
		a.findBar(u)
	}
	if k := a.index(c.pinMsg); k >= 0 {
		pm := c.msgs[k]
		u.Look(ui.WidgetStyle{Fill: th.Field, FillHover: mix(th.Field, th.Accent, 0.08), Radius: -1}).Padding(6).Spacing(8).Row(func() {
			u.Space(4)
			u.Color(th.Accent).Size(16, 16).IconLabel(ui.IconPin)
			u.Weight(1).Spacing(0).Col(func() {
				u.Color(th.Accent).Style(ui.Bold).Label("Pinned message")
				u.Label(preview(pm))
			})
			if u.IconButton(ui.IconClose, "Unpin") {
				c.pinMsg = 0
			}
		})
		if u.Clicked() {
			a.jumpTo = pm.id
		}
		u.Separator()
	}
	// the feed, and a button down over it
	feedBack := mix(th.Background, th.Accent, 0.04)
	u.Weight(1).Look(ui.WidgetStyle{Fill: feedBack, Radius: -1}).Stack(func() {
		a.feed(u, c)
		if files, ok := u.DroppedHere(); ok {
			a.pending = append(a.pending, files...)
		}
		if !c.feed.AtEnd() {
			u.Align(ui.AlignEnd).Padding(18).Spacing(2).Col(func() {
				if c.newBelow > 0 {
					u.Align(ui.AlignCenter).Badge(count(c.newBelow))
				}
				u.Look(ui.WidgetStyle{Fill: th.Field, Border: th.Border, Radius: 20, Height: 40})
				if u.IconButton(ui.IconDown, "To the latest messages") {
					c.feed.ToEnd()
					c.newBelow = 0
				}
			})
		}
	})
	if c.feed.AtEnd() {
		c.newBelow = 0
		if c.unread > 0 && u.Active() {
			c.unread = 0
		}
	}
	if c.feed.AtStart() && c.older > 0 && !c.loading {
		c.loading = true
		a.later(400*time.Millisecond, func() {
			a.loadOlder(c)
			c.loading = false
		})
	}
	u.Separator()
	a.composer(u, c)
}

func mix(a, b color.NRGBA, k float64) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k + 0.5) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

func (a *app) index(id int) int {
	if id == 0 || a.cur == nil {
		return -1
	}
	return slices.IndexFunc(a.cur.msgs, func(m message) bool { return m.id == id })
}

// matches are the indices of the messages with the text searched
func (a *app) matches() []int {
	q := strings.ToLower(strings.TrimSpace(a.find))
	if q == "" || a.cur == nil {
		return nil
	}
	var out []int
	for i, m := range a.cur.msgs {
		if strings.Contains(strings.ToLower(m.text), q) {
			out = append(out, i)
		}
	}
	return out
}

func (a *app) findBar(u *ui.Ctx) {
	found := a.matches()
	go2 := func(k int) {
		if len(found) == 0 {
			return
		}
		a.findAt = (k + len(found)) % len(found)
		a.jumpTo = a.cur.msgs[found[a.findAt]].id
	}
	u.Padding(6).Spacing(6).Row(func() {
		if u.Weight(1).Placeholder("Search messages").TextBox("find", &a.find) {
			a.findAt = len(found) // from the latest
			go2(len(found) - 1)
		}
		if a.focusFind {
			u.Focus()
			a.focusFind = false
		}
		if u.Submitted() {
			go2(a.findAt - 1)
		}
		switch {
		case a.find == "":
		case len(found) == 0:
			u.Color(u.Theme().DimText).Label("Not found")
		default:
			u.Color(u.Theme().DimText).Labelf("%d of %d", len(found)-a.findAt, len(found))
		}
		if u.Enabled(len(found) > 0).IconButton(ui.IconUp, "Earlier") {
			go2(a.findAt - 1)
		}
		if u.Enabled(len(found) > 0).IconButton(ui.IconDown, "Later") {
			go2(a.findAt + 1)
		}
		if u.IconButton(ui.IconClose, "Close the search") {
			a.finding, a.find = false, ""
		}
	})
	u.Separator()
}

// --- The messages -------------------------------------------------------------------

// typingKey is the key of the row of someone typing, after the messages
const typingKey = 1 << 62

// feed shows the messages in a VirtualView: only those in sight are
// recorded, a history of any length stays quick. Its rows: the messages,
// someone typing. The first message has the beginning above it, or the
// spinner of the history loading: what is read stays in place as the
// history comes before it.
func (a *app) feed(u *ui.Ctx, c *chat) {
	th := u.Theme()
	if len(c.msgs) == 0 {
		u.Weight(1).Col(func() {
			u.Spacer()
			u.Align(ui.AlignCenter).Color(th.DimText).Label("No messages here yet")
			u.Spacer()
		})
		return
	}
	w, _ := u.WindowSize()
	room := int(float64(w) * (1 - a.split))
	if a.info {
		room -= 260
	}
	bubbleW := max(200, min(560, room*3/4))
	now := a.now()
	hover := 0
	if a.flash != 0 && now.After(a.flashEnd) {
		a.flash = 0
	}
	if a.flash != 0 {
		u.WakeIn(a.flashEnd.Sub(now))
	}
	if a.jumpTo != 0 && a.index(a.jumpTo) < 0 && c.older > 0 && !c.loading {
		a.loadOlder(c) // not loaded yet: the history down to it
		u.Changed()
	}
	if k := a.index(a.jumpTo); k >= 0 { // shown in the middle; a message lit for a moment
		c.feed.RevealRow(k)
		if a.jumpTo != c.firstUnread {
			a.flash, a.flashEnd = a.jumpTo, now.Add(1500*time.Millisecond)
		}
		a.jumpTo = 0
	}
	count := len(c.msgs)
	if c.typing != 0 {
		count++
	}
	key := func(i int) uint64 {
		if i == len(c.msgs) {
			return typingKey
		}
		return uint64(c.msgs[i].id)
	}
	u.Padding(12).VirtualView("feed", &c.feed, count, key, func(k int) {
		if k == len(c.msgs) {
			a.typingRow(u, c)
			return
		}
		m := &c.msgs[k]
		if k == 0 {
			if c.older > 0 {
				u.Align(ui.AlignCenter).Spinner()
			} else {
				u.Align(ui.AlignCenter).Color(th.DimText).Label("The beginning of the conversation")
			}
		}
		func() {
			if k == 0 || !sameDay(c.msgs[k-1].at, m.at) {
				u.Space(4)
				u.Align(ui.AlignCenter).Look(ui.WidgetStyle{Fill: th.Field, Radius: 11}).Padding(3).Row(func() {
					u.Space(6)
					u.Color(th.DimText).FontSize(th.FontSize * 0.9).Label(day(m.at, now))
					u.Space(6)
				})
				u.Space(4)
			}
			if m.id == c.firstUnread {
				u.Align(ui.AlignFill).Look(ui.WidgetStyle{Fill: mix(th.Field, th.Accent, 0.1), Radius: -1}).Padding(4).Row(func() {
					u.Spacer()
					u.Color(th.Accent).Label("Unread messages")
					u.Spacer()
				})
			}
			if m.system {
				u.Align(ui.AlignCenter).Color(th.DimText).FontSize(th.FontSize * 0.9).Label(m.text)
				return
			}
			first := k == 0 || c.msgs[k-1].from != m.from || c.msgs[k-1].system || !sameDay(c.msgs[k-1].at, m.at) ||
				m.at.Sub(c.msgs[k-1].at) > 10*time.Minute
			lastOf := k == len(c.msgs)-1 || c.msgs[k+1].from != m.from || c.msgs[k+1].system ||
				c.msgs[k+1].at.Sub(m.at) > 10*time.Minute
			if first && k > 0 {
				u.Space(6)
			}
			lit := m.id == a.flash
			rowLook := ui.WidgetStyle{Radius: 8}
			if lit {
				rowLook.Fill = mix(th.Background, th.Accent, 0.18)
			}
			u.Look(rowLook).Spacing(6).Row(func() {
				mine := m.from == 0
				if mine {
					u.Spacer()
					if a.hover == m.id {
						a.quickActions(u, m)
					}
				} else if c.group {
					if lastOf {
						u.Align(ui.AlignEnd).Size(32, 32).Avatar(names[m.from], nil)
					} else {
						u.Space(32)
					}
				}
				a.bubble(u, c, m, first, bubbleW)
				if !mine {
					if a.hover == m.id {
						a.quickActions(u, m)
					}
					u.Spacer()
				}
			})
			if u.Hovered() {
				hover = m.id
			}
		}()
	})
	if hover != a.hover {
		a.hover = hover
		u.Changed()
	}
}

// typingRow shows who is typing: dots that rise in turn
func (a *app) typingRow(u *ui.Ctx, c *chat) {
	th := u.Theme()
	{
		u.Space(4)
		u.Spacing(6).Row(func() {
			if c.group {
				u.Size(32, 32).Avatar(names[c.typing], nil)
			}
			u.Look(ui.WidgetStyle{Fill: th.Field, Radius: 14}).Padding(8).Row(func() {
				p, _ := u.Size(36, 12).Canvas("typing")
				t := float64(u.Animate().UnixMilli()%1200) / 1200
				for k := range 3 {
					ph := math.Mod(t-float64(k)*0.15+1, 1)
					lift := math.Max(0, math.Sin(ph*math.Pi*2)) * 3
					col := th.DimText
					col.A = uint8(120 + 135*lift/3)
					p.Circle(6+float64(k)*12, 8-lift, 3.5, col)
				}
			})
		})
	}
}

// quickActions are the buttons beside a message under the pointer
func (a *app) quickActions(u *ui.Ctx, m *message) {
	u.Align(ui.AlignCenter).Spacing(0).Row(func() {
		if u.IconButton(ui.IconReply, "Reply") {
			a.replyTo, a.editing, a.focusDraft = m.id, 0, true
		}
		if u.IconButton(ui.IconSmile, "React") {
			a.reactFor, a.reactOpen = m.id, true
		}
		if a.reactFor == m.id {
			u.Popover("react", &a.reactOpen, func() {
				u.Spacing(2).Row(func() {
					for _, e := range emojis[:8] {
						if u.FontSize(20).Button(e) {
							a.react(m, e)
							a.reactOpen = false
						}
					}
				})
			})
		}
	})
}

func (a *app) react(m *message, e string) {
	for i := range m.reactions {
		r := &m.reactions[i]
		if r.emoji == e {
			if r.mine {
				r.n--
			} else {
				r.n++
			}
			r.mine = !r.mine
			if r.n <= 0 {
				m.reactions = slices.Delete(m.reactions, i, i+1)
			}
			return
		}
	}
	m.reactions = append(m.reactions, reaction{emoji: e, n: 1, mine: true})
}

func (a *app) bubble(u *ui.Ctx, c *chat, m *message, first bool, maxW int) {
	th := u.Theme()
	mine := m.from == 0
	st := ui.WidgetStyle{Fill: th.Field, Radius: 14}
	dim := th.DimText
	if mine {
		st.Fill, st.Text, st.Accent = th.Accent, th.AccentText, th.AccentText
		dim = mix(th.Accent, th.AccentText, 0.75)
	}
	onlyPicture := m.img != nil && m.text == "" && m.reply == 0 && m.forwarded == ""
	pad := 8
	if onlyPicture {
		pad = 3
	}
	u.MaxWidth(maxW).Look(st).Padding(pad).Spacing(4).Col(func() {
		if c.group && !mine && first {
			u.Color(ui.AvatarColor(names[m.from])).Style(ui.Bold).Label(names[m.from])
		}
		if m.forwarded != "" {
			u.Color(dim).Style(ui.Italic).Label("Forwarded from " + m.forwarded)
		}
		if k := a.index(m.reply); k >= 0 {
			q := c.msgs[k]
			bar := th.Accent
			if mine {
				bar = th.AccentText
			}
			u.Look(ui.WidgetStyle{Fill: mix(st.Fill, bar, 0.14), FillHover: mix(st.Fill, bar, 0.22), Radius: 6}).Padding(6).Spacing(0).Col(func() {
				who := names[q.from]
				if q.from == 0 {
					who = "You"
				}
				u.Color(bar).Style(ui.Bold).Label(who)
				u.Label(preview(q))
			})
			if u.Clicked() {
				a.jumpTo = q.id
			}
		}
		if m.img != nil {
			b := m.img.Bounds()
			w := min(b.Dx(), maxW-2*pad)
			u.Look(ui.WidgetStyle{Radius: 11}).Size(w, b.Dy()*w/b.Dx()).Image(m.img)
			if u.Clicked() {
				a.viewer, a.viewerMsg = true, m
			}
		}
		if m.file != nil {
			a.file(u, m.file, mine)
		}
		if m.voice != nil {
			a.voice(u, m.voice, mine)
		}
		if m.text != "" {
			parts := ui.Markup(m.text)
			if q := strings.TrimSpace(a.find); a.finding && q != "" {
				parts = mark(parts, q, color.NRGBA{0xFF, 0xD5, 0x4F, 200})
			}
			if link := u.RichText(parts...); link != "" {
				if err := openLink(link); err != nil {
					u.Toast("Not opened: " + link)
				}
			}
		}
		if len(m.reactions) > 0 {
			u.Spacing(4).Wrap(func() {
				for i := range m.reactions {
					r := &m.reactions[i]
					look := ui.WidgetStyle{Radius: 12, Height: 24, PadX: 8, Fill: mix(st.Fill, th.Text, 0.08)}
					if mine {
						look.Fill = mix(st.Fill, th.AccentText, 0.2)
					}
					if r.mine {
						look.Border = dim
					} else {
						look.NoBorder = true
					}
					if u.Look(look).Button(fmt.Sprintf("%s %d##%s", r.emoji, r.n, r.emoji)) {
						a.react(m, r.emoji)
					}
				}
			})
		}
		u.Spacing(3).Align(ui.AlignEnd).Row(func() {
			small := th.FontSize * 0.82
			if m.edited {
				u.Color(dim).FontSize(small).Label("edited")
			}
			u.Color(dim).FontSize(small).Label(clock(m.at))
			if mine && c.members != nil {
				a.ticks(u, *m, dim)
			}
		})
	})
	a.messageMenu(u, c, m)
}

// mark lights the places of q in the parts
func mark(parts []ui.TextPart, q string, back color.NRGBA) []ui.TextPart {
	var out []ui.TextPart
	lq := strings.ToLower(q)
	for _, p := range parts {
		s := p.Text
		for {
			k := strings.Index(strings.ToLower(s), lq)
			if k < 0 || len(strings.ToLower(s)) != len(s) {
				break
			}
			if k > 0 {
				part := p
				part.Text = s[:k]
				out = append(out, part)
			}
			part := p
			part.Text, part.Back = s[k:k+len(q)], back
			part.Color = color.NRGBA{0x20, 0x20, 0x20, 255}
			out = append(out, part)
			s = s[k+len(q):]
		}
		if s != "" {
			p.Text = s
			out = append(out, p)
		}
	}
	return out
}

func (a *app) messageMenu(u *ui.Ctx, c *chat, m *message) {
	u.ContextMenu("message", func() {
		if u.MenuItem("&Reply", "") {
			a.replyTo, a.editing, a.focusDraft = m.id, 0, true
		}
		if sel := u.SelectedText(); sel != "" {
			if u.MenuItem("&Copy", "Ctrl+C") {
				ui.SetClipboard(sel)
			}
		} else if m.text != "" && u.MenuItem("&Copy text", "") {
			ui.SetClipboard(m.text)
			u.Toast("Copied")
		}
		if m.img != nil && u.MenuItem("Copy &picture", "") {
			ui.SetClipboardImage(m.img)
		}
		if m.from == 0 && m.text != "" && u.MenuItem("&Edit", "") {
			a.editing, a.replyTo, a.focusDraft = m.id, 0, true
			c.draft = m.text
		}
		if u.MenuItem(map[bool]string{true: "Un&pin", false: "&Pin"}[c.pinMsg == m.id], "") {
			if c.pinMsg == m.id {
				c.pinMsg = 0
			} else {
				c.pinMsg = m.id
			}
		}
		if u.MenuItem("&Forward…", "") {
			a.forward, a.fwdMsg, a.fwdSel = true, m.id, -1
		}
		u.Menu("Re&act", func() {
			for _, e := range emojis[:8] {
				if u.MenuItem(e, "") {
					a.react(m, e)
				}
			}
		})
		u.MenuSeparator()
		if u.MenuItem("&Delete", "Del") {
			a.confirm, a.delMsg = true, m.id
		}
	})
}

func (a *app) file(u *ui.Ctx, f *attachment, mine bool) {
	th := u.Theme()
	u.Spacing(10).Row(func() {
		fill, ink := th.Accent, th.AccentText
		if mine {
			fill, ink = th.AccentText, th.Accent
		}
		u.Look(ui.WidgetStyle{Fill: fill, Radius: 20}).Size(40, 40).Padding(10).Col(func() {
			icon := ui.IconDownload
			if f.got >= 1 {
				icon = ui.IconFile
			}
			u.Color(ink).Size(20, 20).IconLabel(icon)
		})
		if u.Clicked() && !f.busy && f.got < 1 {
			a.download(f)
		}
		u.Spacing(2).Col(func() {
			u.Style(ui.Bold).Label(f.name)
			ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(f.name), "."))
			switch {
			case f.busy:
				u.Size(140, 0).Progress(f.got)
			case f.got >= 1:
				u.Labelf("%s · %s · downloaded", size(f.size), ext)
			default:
				u.Labelf("%s · %s", size(f.size), ext)
			}
		})
	})
}

func (a *app) download(f *attachment) {
	f.busy = true
	var step func()
	step = func() {
		f.got = math.Min(1, f.got+0.12)
		if f.got >= 1 {
			f.busy = false
			return
		}
		a.later(80*time.Millisecond, step)
	}
	a.later(80*time.Millisecond, step)
}

func (a *app) voice(u *ui.Ctx, v *voice, mine bool) {
	th := u.Theme()
	played := v.at
	if v.playing {
		played = time.Since(v.started).Seconds()
		if played >= v.secs {
			v.playing, v.at, played = false, 0, 0
		} else {
			u.Animate()
		}
	}
	u.Spacing(8).Row(func() {
		icon := ui.IconPlay
		if v.playing {
			icon = ui.IconPause
		}
		fill, ink := th.Accent, th.AccentText
		if mine {
			fill, ink = th.AccentText, th.Accent
		}
		if u.Look(ui.WidgetStyle{Fill: fill, Text: ink, Radius: 18, Height: 36, PadX: 9}).Icon(icon).Button("") {
			if v.playing {
				v.playing, v.at = false, time.Since(v.started).Seconds()
			} else {
				v.playing, v.started = true, time.Now().Add(-time.Duration(v.at*float64(time.Second)))
			}
		}
		u.Spacing(2).Col(func() {
			p, in := u.Size(170, 24).Canvas("wave")
			w, h := p.Size()
			if in.Pressed && w > 0 {
				v.at = math.Max(0, math.Min(v.secs, in.X/w*v.secs))
				v.started = time.Now().Add(-time.Duration(v.at * float64(time.Second)))
				played = v.at
			}
			on, off := th.Accent, mix(th.Field, th.DimText, 0.5)
			if mine {
				on, off = th.AccentText, mix(th.Accent, th.AccentText, 0.45)
			}
			n := len(v.wave)
			bw := w / float64(n)
			for k, x := range v.wave {
				col := off
				if float64(k)/float64(n) < played/v.secs {
					col = on
				}
				bh := math.Max(2, x*h)
				p.Rect(float64(k)*bw+0.5, (h-bh)/2, math.Max(1.5, bw-1.5), bh, 1, col)
			}
			left := v.secs - played
			if !v.playing && v.at == 0 {
				left = v.secs
			}
			u.Labelf("%d:%02d", int(left)/60, int(left)%60)
		})
	})
}

// --- Writing ------------------------------------------------------------------------

func (a *app) composer(u *ui.Ctx, c *chat) {
	th := u.Theme()
	if a.replyTo != 0 || a.editing != 0 {
		id, icon, title := a.replyTo, ui.IconReply, ""
		if a.editing != 0 {
			id, icon, title = a.editing, ui.IconEdit, "Editing"
		}
		k := a.index(id)
		if k < 0 {
			a.replyTo, a.editing = 0, 0
		} else {
			q := c.msgs[k]
			if title == "" {
				title = "Reply to " + names[q.from]
				if q.from == 0 {
					title = "Reply to your message"
				}
			}
			u.Padding(6).Spacing(10).Row(func() {
				u.Space(6)
				u.Color(th.Accent).Size(18, 18).IconLabel(icon)
				u.Weight(1).Spacing(0).Col(func() {
					u.Color(th.Accent).Style(ui.Bold).Label(title)
					u.Label(preview(q))
				})
				if u.IconButton(ui.IconClose, "Cancel (Esc)") {
					if a.editing != 0 {
						c.draft = ""
					}
					a.replyTo, a.editing = 0, 0
				}
			})
		}
	}
	if len(a.pending) > 0 {
		u.Padding(6).Spacing(6).Wrap(func() {
			for i, p := range a.pending {
				u.ID(i, func() {
					u.Look(ui.WidgetStyle{Fill: th.Field, Radius: 14}).Padding(4).Spacing(4).Row(func() {
						u.Space(4)
						u.Size(16, 16).IconLabel(ui.IconFile)
						u.Label(filepath.Base(p))
						if u.IconButton(ui.IconClose, "Remove") {
							a.pending = slices.Delete(a.pending, i, i+1)
						}
					})
				})
			}
		})
	}
	u.Padding(8).Spacing(6).Row(func() {
		if u.Align(ui.AlignEnd).IconButton(ui.IconAttach, "Attach files") {
			u.OpenFile(ui.FileDialog{Title: "Attach", Multiple: true}, func(paths []string, err error) {
				if err == nil {
					a.pending = append(a.pending, paths...)
				}
			})
		}
		u.Weight(1).Lines(1, 8).SubmitOnEnter().Placeholder("Write a message…").TextArea("compose", &c.draft)
		send := u.Submitted()
		if a.focusDraft {
			u.Focus()
			a.focusDraft = false
		}
		if c.draft == "" && u.Focused() && u.Shortcut(ui.KeyUp, ui.Mods{}) {
			// Up in an empty field edits the last message of the user
			for k := len(c.msgs) - 1; k >= 0; k-- {
				if c.msgs[k].from == 0 && c.msgs[k].text != "" {
					a.editing, c.draft = c.msgs[k].id, c.msgs[k].text
					break
				}
			}
		}
		if u.Align(ui.AlignEnd).IconToggle(ui.IconSmile, "Emoji", a.emojiOpen) {
			a.focusDraft = !a.emojiOpen // back to the field when it closes
			a.emojiOpen = !a.emojiOpen
		}
		u.Popover("emoji", &a.emojiOpen, func() {
			u.Color(th.DimText).Label("Emoji")
			u.Grid(8, nil, func() {
				for _, e := range emojis {
					if u.Look(ui.WidgetStyle{NoBorder: true, Fill: th.Field, PadX: 4}).FontSize(20).Button(e) {
						c.draft += e
					}
				}
			})
		})
		empty := strings.TrimSpace(c.draft) == "" && len(a.pending) == 0
		if empty && a.editing == 0 {
			if u.Align(ui.AlignEnd).IconButton(ui.IconMic, "Record a voice message") {
				u.Toast("Hold to record: not in this example")
			}
		} else {
			icon := ui.IconSend
			if a.editing != 0 {
				icon = ui.IconCheck
			}
			if u.Align(ui.AlignEnd).Look(ui.WidgetStyle{Fill: th.Accent, Text: th.AccentText, Radius: 20}).IconButton(icon, "Send (Enter)") {
				send = true
			}
		}
		if send {
			a.send(c)
		}
	})
}

func (a *app) send(c *chat) {
	text := strings.TrimSpace(c.draft)
	if a.editing != 0 {
		if k := a.index(a.editing); k >= 0 && text != "" && text != c.msgs[k].text {
			c.msgs[k].text, c.msgs[k].edited = text, true
		}
		a.editing, c.draft = 0, ""
		return
	}
	if text == "" && len(a.pending) == 0 {
		return
	}
	now := a.now()
	for _, p := range a.pending {
		c.msgs = append(c.msgs, message{id: a.id(), at: now, file: &attachment{name: filepath.Base(p), size: 123_456, got: 1}})
	}
	if text != "" {
		c.msgs = append(c.msgs, message{id: a.id(), at: now, text: text, reply: a.replyTo})
	}
	a.pending, a.replyTo, c.draft = nil, 0, ""
	c.feed.ToEnd()
	if len(c.members) > 0 {
		a.answer(c)
	}
}

// answer makes someone of the chat read the messages, type and answer
func (a *app) answer(c *chat) {
	who := c.members[a.rnd.IntN(len(c.members))]
	a.later(900*time.Millisecond, func() {
		for i := range c.msgs {
			c.msgs[i].read = true
		}
		c.typing = who
	})
	a.later(2600*time.Millisecond, func() {
		c.typing = 0
		a.arrive(c, message{id: a.id(), from: who, at: a.now(), text: answers[a.rnd.IntN(len(answers))]})
	})
}

// arrive adds a message that came: counted unread where the user does not see it
func (a *app) arrive(c *chat, m message) {
	c.msgs = append(c.msgs, m)
	seen := c == a.cur && c.feed.AtEnd() && a.u.Active()
	if !seen {
		c.unread++
		if c == a.cur {
			c.newBelow++
		}
	}
	if !c.muted && (c != a.cur || !a.u.Active()) {
		title := c.title
		if c.group {
			title = names[m.from] + " in " + c.title
		}
		ui.Notify(title, preview(m), func() {
			a.u.Show()
			a.open(c)
		})
	}
}

// life is the rest of the world: people come online, write now and then
func (a *app) life(u *ui.Ctx) {
	t := time.NewTicker(9 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-u.Done():
			return
		case <-t.C:
			ui.Post(func() {
				c := a.chats[a.rnd.IntN(len(a.chats))]
				if len(c.members) == 0 || c.typing != 0 {
					return
				}
				p := &a.people[c.members[a.rnd.IntN(len(c.members))]]
				p.online = !p.online || a.rnd.IntN(3) > 0
				if !p.online {
					p.seen = a.now()
				}
				if a.rnd.IntN(3) == 0 {
					who := c.members[a.rnd.IntN(len(c.members))]
					c.typing = who
					a.later(2*time.Second, func() {
						c.typing = 0
						a.arrive(c, message{id: a.id(), from: who, at: a.now(), text: phrases[a.rnd.IntN(len(phrases))]})
					})
				}
				u.Wake()
			})
		}
	}
}

// --- About a chat ---------------------------------------------------------------------

func (a *app) infoPanel(u *ui.Ctx) {
	c := a.cur
	th := u.Theme()
	u.Padding(12).Spacing(10).Scroll("info", func() {
		u.Align(ui.AlignCenter).Size(88, 88).Avatar(c.title, nil)
		u.Align(ui.AlignCenter).FontSize(th.FontSize * 1.25).Style(ui.Bold).Label(c.title)
		if c.group {
			u.Align(ui.AlignCenter).Color(th.DimText).Labelf("%d members", len(c.members)+1)
		} else if len(c.members) == 1 {
			u.Align(ui.AlignCenter).Color(th.DimText).Label(seen(a.people[c.members[0]], a.now()))
		}
		if on := !c.muted; u.Switch("Notifications", &on) {
			c.muted = !on
		}
		u.Separator()
		if c.group {
			u.Style(ui.Bold).Label("Members")
			for _, p := range append([]int{0}, c.members...) {
				u.ID(p, func() {
					u.Spacing(8).Row(func() {
						if a.people[p].online || p == 0 {
							u.Color(th.Success)
						}
						u.Size(30, 30).Avatar(names[p], nil)
						u.Spacing(0).Col(func() {
							u.Label(names[p])
							if p == 0 {
								u.Color(th.DimText).Label("owner")
							} else {
								u.Color(th.DimText).Label(seen(a.people[p], a.now()))
							}
						})
					})
				})
			}
			u.Separator()
		}
		u.Style(ui.Bold).Label("Photos")
		k := 0
		u.Spacing(4).Grid(3, []float64{1, 1, 1}, func() {
			for i := range c.msgs {
				m := &c.msgs[i]
				if m.img == nil {
					continue
				}
				u.ID(m.id, func() {
					u.Look(ui.WidgetStyle{Radius: 6}).Size(74, 74).Image(m.img)
					if u.Clicked() {
						a.viewer, a.viewerMsg = true, m
					}
				})
				k++
			}
		})
		if k == 0 {
			u.Color(th.DimText).Label("No photos yet")
		}
		files := 0
		for _, m := range c.msgs {
			if m.file != nil {
				files++
			}
		}
		u.Color(th.DimText).Labelf("%d files, %d photos", files, k)
	})
}

// --- Dialogs ---------------------------------------------------------------------------

func (a *app) dialogs(u *ui.Ctx) {
	if a.viewer && a.viewerMsg != nil {
		m := a.viewerMsg
		title := "Photo from " + names[m.from]
		u.Dialog("viewer", title, &a.viewer, func() {
			b := m.img.Bounds()
			u.Look(ui.WidgetStyle{Radius: 8}).Size(b.Dx()*2, b.Dy()*2).Image(m.img)
			u.Row(func() {
				u.Color(u.Theme().DimText).Label(day(m.at, a.now()) + ", " + clock(m.at))
				u.Spacer()
				if u.Button("Copy") {
					ui.SetClipboardImage(m.img)
				}
				if u.Primary().Button("Close") {
					a.viewer = false
				}
			})
		})
	}
	if a.cur != nil {
		c := a.cur
		if u.Confirm("delete", "Delete the message", "Delete this message for everyone?", "Delete", "Cancel", &a.confirm) == ui.DialogAccept {
			if k := a.index(a.delMsg); k >= 0 {
				c.msgs = slices.Delete(c.msgs, k, k+1)
			}
		}
	}
	if a.forward {
		r := u.Dialog("forward", "Forward to…", &a.forward, func() {
			u.Size(320, 300).List("to", len(a.chats), &a.fwdSel, func(i int) {
				u.Spacing(8).Row(func() {
					u.Size(28, 28).Avatar(a.chats[i].title, nil)
					u.Label(a.chats[i].title)
				})
			})
			u.Row(func() {
				u.Spacer()
				if u.Button("Cancel") {
					a.forward = false
				}
				if u.Enabled(a.fwdSel >= 0).Primary().Button("Forward") && a.cur != nil {
					if k := a.index(a.fwdMsg); k >= 0 {
						m := a.cur.msgs[k]
						m.id, m.from, m.at, m.reply, m.reactions = a.id(), 0, a.now(), 0, nil
						m.forwarded = names[a.cur.msgs[k].from]
						to := a.chats[a.fwdSel]
						to.msgs = append(to.msgs, m)
						to.feed.ToEnd()
						u.Toast("Forwarded to " + to.title)
					}
					a.forward = false
				}
			})
		})
		if r != ui.DialogNone {
			a.forward = false
		}
	}
}
