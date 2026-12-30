package chat

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

// person is someone the user writes with; people[0] is the user
type person struct {
	name   string
	online bool
	seen   time.Time // last seen, when not online
}

// attachment is a file sent in a message
type attachment struct {
	name string
	size int64
	got  float64 // downloaded: 0..1; 1 has it
	busy bool
}

// voice is a voice message
type voice struct {
	secs    float64
	wave    []float64 // 0..1
	playing bool
	started time.Time // where it started playing, less what was played
	at      float64   // played, seconds
}

type reaction struct {
	emoji string
	n     int
	mine  bool
}

// message is one message of a chat
type message struct {
	id        int
	from      int // an index of people: 0 the user
	text      string
	at        time.Time
	reply     int // the id of the message it answers, 0 none
	img       *image.RGBA
	file      *attachment
	voice     *voice
	reactions []reaction
	edited    bool
	read      bool // by the others (the user's own messages)
	system    bool // "Anna joined"
	forwarded string
}

// chat is a conversation with one person or a group
type chat struct {
	id      int
	title   string
	group   bool
	members []int // people, without the user
	msgs    []message
	older   int // pages of history not loaded yet
	loading bool
	unread  int
	muted   bool
	pinned  bool
	draft   string
	typing  int // who types now, 0 none
	pinMsg  int // the pinned message, 0 none

	feed        ui.Scroller
	firstUnread int // the id of the first unread when the chat was opened
	newBelow    int // came while the user read higher up
}

var names = []string{"You", "Anna Petrova", "Boris Kim", "Clara Diaz", "Dmitri Volkov", "Eva Novak",
	"Farid Haddad", "Grace Lin", "Hugo Martin", "Ines Moreau", "Jonas Berg"}

var phrases = []string{
	"Hi! How are you?",
	"Did you see the new build? It starts **twice as fast** now.",
	"I'll be there in ten minutes",
	"Sounds good 👍",
	"Can you send me the file from yesterday?",
	"The meeting moved to 3 pm, the room is the same.",
	"Here is the link: https://go.dev/doc/effective_go",
	"Haha 😂 that is exactly what happened to me",
	"Let me check and get back to you.",
	"We should also update `go.mod` before the release, the old version has a bug in the parser that we hit last week.",
	"ok",
	"Thanks!",
	"Who is taking the notes today?",
	"I pushed a fix: the table now keeps its scroll place when rows are added above. Could you try it on Windows and Linux? On my Mac it works, but the trackpad there is different.",
	"*Really* nice work on the charts 🎉",
	"Lunch?",
	"The tests are green again ✅",
	"Don't forget the slides for Friday",
	"Can we move our call to tomorrow morning?",
	"I think the second option is better: fewer moving parts, and we can always add the cache later if it is slow.",
	"See www.example.com for the details",
	"🙂",
	"Where did we leave the keys?",
	"Running late, start without me",
}

var answers = []string{
	"Got it, thanks!",
	"Sure, give me a minute.",
	"Haha, yes 😄",
	"Let me think about it…",
	"Agreed. Let's do it this way.",
	"I'm on it.",
	"Interesting! Tell me more.",
	"👍",
}

var emojis = []string{"👍", "❤️", "😂", "😮", "😢", "🎉", "🔥", "👏", "🙏", "😊", "🤔", "👀",
	"✅", "❌", "💡", "🚀", "☕", "🍕", "🎂", "🌟", "😎", "🙈", "💪", "🤝"}

// model is the data of the messenger: people and chats
type model struct {
	people []person
	chats  []*chat
	nextID int
	rnd    *rand.Rand
	now    time.Time
}

func (m *model) id() int { m.nextID++; return m.nextID }

// newModel makes the chats of the example, as at now
func newModel(now time.Time) *model {
	m := &model{rnd: rand.New(rand.NewPCG(7, 11)), now: now}
	for i, n := range names {
		p := person{name: n, online: i%3 == 1}
		p.seen = now.Add(-time.Duration(5+i*37) * time.Minute)
		m.people = append(m.people, p)
	}
	add := func(title string, group bool, members []int, count, older int) *chat {
		c := &chat{id: len(m.chats) + 1, title: title, group: group, members: members, older: older}
		c.feed.End = true
		c.msgs = m.history(c, count, now)
		m.chats = append(m.chats, c)
		return c
	}
	design := add("Design team", true, []int{1, 2, 3, 7}, 60, 4)
	design.pinned, design.unread = true, 5
	design.pinMsg = design.msgs[len(design.msgs)-20].id
	anna := add("Anna Petrova", false, []int{1}, 40, 2)
	anna.unread = 2
	add("Boris Kim", false, []int{2}, 25, 1).draft = "About the release…"
	fam := add("Family", true, []int{4, 5, 6}, 50, 3)
	fam.unread = 12
	add("Go meetup", true, []int{2, 6, 7, 8, 9, 10}, 80, 5).muted = true
	m.chats[len(m.chats)-1].unread = 37
	add("Clara Diaz", false, []int{3}, 15, 0)
	add("Dmitri Volkov", false, []int{4}, 30, 1)
	add("Eva Novak", false, []int{5}, 8, 0)
	add("Grace Lin", false, []int{7}, 20, 0)
	add("Hugo Martin", false, []int{8}, 12, 0)
	saved := add("Saved messages", false, nil, 6, 0)
	saved.members = nil
	for i := range saved.msgs {
		saved.msgs[i].from = 0
	}
	for _, c := range m.chats {
		markRead(c)
	}
	return m
}

// markRead marks the user's messages read but the last few of a chat with unread ones
func markRead(c *chat) {
	for i := range c.msgs {
		c.msgs[i].read = c.msgs[i].from == 0
	}
}

// history makes count messages of the chat ending before end
func (m *model) history(c *chat, count int, end time.Time) []message {
	msgs := make([]message, 0, count)
	t := end.Add(-time.Duration(count) * 47 * time.Minute)
	for k := 0; k < count; k++ {
		t = t.Add(time.Duration(10+m.rnd.IntN(80)) * time.Minute)
		if !t.Before(end) {
			t = end.Add(-time.Duration(count-k) * time.Minute)
		}
		msgs = append(msgs, m.message(c, t, msgs))
	}
	return msgs
}

// message makes a message of the chat at t; before are the messages before it
func (m *model) message(c *chat, t time.Time, before []message) message {
	from := 0
	if len(c.members) > 0 && m.rnd.IntN(5) > 1 {
		from = c.members[m.rnd.IntN(len(c.members))]
	}
	msg := message{id: m.id(), from: from, at: t, text: phrases[m.rnd.IntN(len(phrases))]}
	switch r := m.rnd.IntN(40); {
	case r < 2:
		msg.img = picture(m.rnd.IntN(1000), 320, 200+m.rnd.IntN(3)*40)
		if r == 0 {
			msg.text = ""
		} else {
			msg.text = "Look at this!"
		}
	case r == 2:
		msg.file = &attachment{name: []string{"report-q3.pdf", "slides.key", "photos.zip", "notes.txt"}[m.rnd.IntN(4)],
			size: int64(20_000 + m.rnd.IntN(9_000_000))}
		msg.text = ""
	case r == 3:
		msg.voice = &voice{secs: float64(3 + m.rnd.IntN(50))}
		for range 40 {
			msg.voice.wave = append(msg.voice.wave, 0.15+0.85*m.rnd.Float64()*m.rnd.Float64())
		}
		msg.text = ""
	case r < 7 && len(before) > 3:
		q := before[len(before)-1-m.rnd.IntN(min(len(before), 12))]
		if !q.system {
			msg.reply = q.id
		}
	case r == 8 && c.group:
		msg.system, msg.from = true, c.members[m.rnd.IntN(len(c.members))]
		msg.text = names[msg.from] + " joined the group"
	case r == 9:
		msg.forwarded = names[1+m.rnd.IntN(len(names)-1)]
	}
	if !msg.system && m.rnd.IntN(6) == 0 {
		e := emojis[m.rnd.IntN(8)]
		msg.reactions = append(msg.reactions, reaction{emoji: e, n: 1 + m.rnd.IntN(4), mine: m.rnd.IntN(3) == 0})
		if m.rnd.IntN(2) == 0 {
			if e2 := emojis[m.rnd.IntN(8)]; e2 != e {
				msg.reactions = append(msg.reactions, reaction{emoji: e2, n: 1 + m.rnd.IntN(2)})
			}
		}
	}
	msg.edited = m.rnd.IntN(25) == 0
	return msg
}

// loadOlder adds a page of history before the chat's first message
func (m *model) loadOlder(c *chat) {
	if c.older <= 0 {
		return
	}
	c.older--
	end := m.now.Add(-30 * 24 * time.Hour)
	if len(c.msgs) > 0 {
		end = c.msgs[0].at
	}
	page := m.history(c, 30, end)
	for i := range page {
		page[i].read = true
	}
	c.msgs = append(page, c.msgs...)
}

// picture draws a photo-like picture: a sky, the sun, hills
func picture(seed, w, h int) *image.RGBA {
	r := rand.New(rand.NewPCG(uint64(seed), 3))
	hue := r.Float64()
	sky := hsl(hue, 0.55, 0.62)
	sky2 := hsl(math.Mod(hue+0.08, 1), 0.6, 0.85)
	return ui.DrawImage(float64(w), float64(h), 1, func(p *ui.Painter) {
		p.Gradient(0, 0, float64(w), float64(h), sky, sky2, false)
		p.Circle(float64(w)*(0.2+0.6*r.Float64()), float64(h)*0.35, float64(h)*0.12, color.NRGBA{255, 244, 214, 255})
		for k := range 3 {
			var path ui.Path
			base := float64(h) * (0.55 + 0.13*float64(k))
			path.MoveTo(0, float64(h))
			path.LineTo(0, base)
			for x := 0.0; x <= float64(w); x += 20 {
				path.LineTo(x, base-18*math.Sin(x/float64(w)*math.Pi*(1.5+float64(k))+r.Float64()))
			}
			path.LineTo(float64(w), float64(h))
			path.Close()
			p.Fill(&path, hsl(math.Mod(hue+0.35+0.05*float64(k), 1), 0.35, 0.45-0.1*float64(k)))
		}
	})
}

// hsl is a colour from hue, saturation and lightness, all 0..1
func hsl(h, s, l float64) color.NRGBA {
	f := func(n float64) uint8 {
		k := math.Mod(n+h*12, 12)
		a := s * math.Min(l, 1-l)
		return uint8(255 * (l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))))
	}
	return color.NRGBA{f(0), f(8), f(4), 255}
}

// size is a size of a file as people read it
func size(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d B", n)
	case n < 1_000_000:
		return fmt.Sprintf("%.0f KB", float64(n)/1e3)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/1e6)
}

// clock is the time of day of a message
func clock(t time.Time) string { return t.Format("15:04") }

// when is the time of the last message in the list of chats
func when(t, now time.Time) string {
	switch {
	case sameDay(t, now):
		return clock(t)
	case now.Sub(t) < 6*24*time.Hour:
		return t.Format("Mon")
	case t.Year() == now.Year():
		return t.Format("Jan 2")
	}
	return t.Format("02.01.06")
}

// day is the title of the messages of a day
func day(t, now time.Time) string {
	switch {
	case sameDay(t, now):
		return "Today"
	case sameDay(t, now.AddDate(0, 0, -1)):
		return "Yesterday"
	case t.Year() == now.Year():
		return t.Format("Monday, January 2")
	}
	return t.Format("January 2, 2006")
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// seen is the status of a person who is not online
func seen(p person, now time.Time) string {
	if p.online {
		return "online"
	}
	d := now.Sub(p.seen)
	switch {
	case d < time.Minute:
		return "last seen just now"
	case d < time.Hour:
		return fmt.Sprintf("last seen %d minutes ago", int(d.Minutes()))
	case sameDay(p.seen, now):
		return "last seen at " + clock(p.seen)
	}
	return "last seen " + p.seen.Format("Jan 2")
}

// preview is a message as the list of chats shows it: one line
func preview(m message) string {
	switch {
	case m.img != nil && m.text == "":
		return "🖼 Photo"
	case m.file != nil:
		return "📎 " + m.file.name
	case m.voice != nil:
		return fmt.Sprintf("🎤 Voice message (%d:%02d)", int(m.voice.secs)/60, int(m.voice.secs)%60)
	}
	var b strings.Builder
	for _, p := range ui.Markup(m.text) {
		b.WriteString(p.Text)
	}
	return strings.ReplaceAll(b.String(), "\n", " ")
}
