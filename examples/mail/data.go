package mail

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

// contact is a person mail comes from and goes to
type contact struct {
	name, addr string
}

func (c contact) String() string { return c.name + " <" + c.addr + ">" }

// attachment is a file of a mail
type attachment struct {
	name string
	size int
	path string // a file of the disk the user attached; "" for one made up
}

// message is a mail
type message struct {
	id      int
	thread  int // the id of the first mail of its conversation
	from    contact
	to, cc  []string
	subject string
	snippet string
	body    string // HTML; made when it is first read, from seed
	seed    int64
	date    time.Time
	unread  bool
	starred bool
	folder  string
	labels  []string
	attach  []attachment
	draft   *composer // a draft being written
}

// folder is a place of the tree: a box of the system or a label
type folder struct {
	key, name string
	icon      ui.Icon
	col       color.NRGBA // of a label
	label     bool
}

var systemFolders = []folder{
	{key: "inbox", name: "Inbox", icon: ui.IconInbox},
	{key: "starred", name: "Starred", icon: ui.IconStar},
	{key: "sent", name: "Sent", icon: ui.IconSend},
	{key: "drafts", name: "Drafts", icon: ui.IconEdit},
	{key: "archive", name: "Archive", icon: ui.IconArchive},
	{key: "spam", name: "Spam", icon: ui.IconWarning},
	{key: "trash", name: "Trash", icon: ui.IconTrash},
}

var labelFolders = []folder{
	{key: "work", name: "Work", icon: ui.IconTag, col: color.NRGBA{0x2F, 0x6F, 0xE4, 255}, label: true},
	{key: "work/alpha", name: "Project Alpha", icon: ui.IconTag, col: color.NRGBA{0x1F, 0x84, 0x8C, 255}, label: true},
	{key: "work/beta", name: "Project Beta", icon: ui.IconTag, col: color.NRGBA{0x7B, 0x4F, 0xD0, 255}, label: true},
	{key: "family", name: "Family", icon: ui.IconTag, col: color.NRGBA{0x3E, 0x8E, 0x41, 255}, label: true},
	{key: "travel", name: "Travel", icon: ui.IconTag, col: color.NRGBA{0xC9, 0x6A, 0x12, 255}, label: true},
	{key: "receipts", name: "Receipts", icon: ui.IconTag, col: color.NRGBA{0xC2, 0x41, 0x8A, 255}, label: true},
}

const me = "You <you@example.com>"

var firstNames = []string{"Anna", "Boris", "Clara", "David", "Elena", "Felix", "Grace", "Hugo", "Irene", "Jonas",
	"Kira", "Leo", "Maya", "Nikolai", "Olga", "Pavel", "Quinn", "Rosa", "Sergei", "Tanya", "Umar", "Vera", "Walter", "Yuki", "Zoe"}
var lastNames = []string{"Petrova", "Ivanov", "Schmidt", "Nakamura", "Rossi", "Dubois", "Novak", "Kowalski", "Larsen",
	"Silva", "Okafor", "Brown", "Klein", "Moreau", "Haddad"}
var domains = []string{"example.com", "mail.example.org", "corp.example.net", "studio.example.io"}

var topics = []struct {
	subject string
	label   string
	text    string
}{
	{"Quarterly report draft", "work", "the numbers for the quarter are in, and the report needs a last look before Friday"},
	{"Alpha: release plan", "work/alpha", "we can ship the first release of Alpha in two weeks if the tests pass"},
	{"Beta design review", "work/beta", "the review of the new screens of Beta is set for Thursday afternoon"},
	{"Dinner on Sunday?", "family", "everybody is coming on Sunday; can you bring the cake"},
	{"Your flight to Lisbon", "travel", "your booking is confirmed: the flight leaves at 9:40 from terminal 2"},
	{"Receipt for your order", "receipts", "thank you for your order; the receipt is attached to this mail"},
	{"Team offsite ideas", "work", "a few ideas for the offsite: a hike, a cooking class or a boat trip"},
	{"Hotel booking", "travel", "the hotel has a room with a view of the river for the three nights"},
	{"Invoice 2026-114", "receipts", "please find the invoice for November attached"},
	{"Alpha: performance numbers", "work/alpha", "the new cache makes the list twice as fast on large folders"},
	{"Photos from the weekend", "family", "here are the photos from the lake, the light was beautiful"},
	{"Beta: feedback from users", "work/beta", "users love the new search, but they ask for filters"},
	{"Lunch tomorrow", "", "are you free for lunch tomorrow at the place near the office"},
	{"Newsletter: December", "", "this month: what is new, what is next and a recipe for the holidays"},
	{"Security notice", "", "a new sign-in to your account was noticed from a new device"},
	{"Meeting notes", "work", "the notes of today's meeting, with the actions and who does them"},
}

// model is all the mail
type model struct {
	msgs     []*message
	byID     map[int]*message
	contacts []contact
	nextID   int
	ver      int // changes with any change that the list shows
	rnd      *rand.Rand
	now      time.Time
}

func newModel(now time.Time, n int) *model {
	m := &model{byID: map[int]*message{}, rnd: rand.New(rand.NewSource(7)), now: now}
	for _, f := range firstNames {
		for _, l := range lastNames[:4] {
			m.contacts = append(m.contacts, contact{f + " " + l, strings.ToLower(f+"."+l) + "@" + domains[len(m.contacts)%len(domains)]})
		}
	}
	r := m.rnd
	t := now
	for len(m.msgs) < n {
		// a conversation of 1 to 6 mails, going back in time
		tp := topics[r.Intn(len(topics))]
		start := t.Add(-time.Duration(r.Intn(4*3600)+60) * time.Second)
		t = start
		k := 1 + r.Intn(6)
		if r.Intn(3) > 0 {
			k = 1
		}
		people := []contact{m.contacts[r.Intn(len(m.contacts))], m.contacts[r.Intn(len(m.contacts))]}
		folder := "inbox"
		switch x := r.Intn(100); {
		case x < 20:
			folder = "archive"
		case x < 22:
			folder = "spam"
		case x < 23:
			folder = "trash"
		}
		thread := m.nextID + 1
		for j := 0; j < k && len(m.msgs) < n; j++ {
			m.nextID++
			msg := &message{id: m.nextID, thread: thread, seed: r.Int63(), folder: folder,
				date: start.Add(time.Duration(j) * time.Duration(20+r.Intn(300)) * time.Minute)}
			from := people[j%2]
			msg.to = []string{me}
			if j%2 == 1 && r.Intn(2) == 0 { // the user answered
				msg.from = contact{"You", "you@example.com"}
				msg.to = []string{people[0].String()}
				if folder == "inbox" {
					msg.folder = "sent"
				}
			} else {
				msg.from = from
			}
			if r.Intn(5) == 0 {
				msg.cc = []string{people[1].String()}
			}
			msg.subject = tp.subject
			if j > 0 {
				msg.subject = "Re: " + tp.subject
			}
			msg.snippet = snippet(tp.text, r)
			msg.unread = msg.from.addr != "you@example.com" && (msg.date.After(now.Add(-72*time.Hour)) && r.Intn(3) > 0 || r.Intn(40) == 0)
			msg.starred = r.Intn(25) == 0
			if tp.label != "" && r.Intn(4) > 0 {
				msg.labels = []string{tp.label}
			}
			if r.Intn(6) == 0 || tp.label == "receipts" {
				msg.attach = []attachment{{name: fileNames[r.Intn(len(fileNames))], size: 20_000 + r.Intn(3_000_000)}}
				if r.Intn(3) == 0 {
					msg.attach = append(msg.attach, attachment{name: fileNames[r.Intn(len(fileNames))], size: 5_000 + r.Intn(800_000)})
				}
			}
			if msg.date.After(now) {
				msg.date = now.Add(-time.Duration(len(m.msgs)) * time.Minute)
			}
			m.add(msg)
		}
	}
	return m
}

var fileNames = []string{"report.pdf", "photo.jpg", "slides.pptx", "budget.xlsx", "notes.txt", "contract.pdf", "plan.docx", "ticket.pdf"}

var openers = []string{"Hi", "Hello", "Dear all", "Good morning", "Hey"}

func snippet(text string, r *rand.Rand) string {
	return openers[r.Intn(len(openers))] + ", " + text + "."
}

func (m *model) add(msg *message) {
	m.msgs = append(m.msgs, msg)
	m.byID[msg.id] = msg
	m.ver++
}

// bodyOf is the HTML of a mail, made at its first reading
func (m *model) bodyOf(msg *message) string {
	if msg.body != "" {
		return msg.body
	}
	r := rand.New(rand.NewSource(msg.seed))
	var b strings.Builder
	first := strings.Fields(msg.from.name)[0]
	fmt.Fprintf(&b, "<p>%s</p>", msg.snippet)
	switch r.Intn(4) {
	case 0:
		b.WriteString(`<h2>What is next</h2><ul><li>Look at the <b>numbers</b> once more</li><li>Send the <i>final</i> version to the team</li>` +
			`<li>Book the room<ul><li>with a projector</li></ul></li></ul>`)
	case 1:
		b.WriteString(`<p>The steps, in order:</p><ol><li>Open the <a href="https://example.com/docs">documents</a></li>` +
			`<li>Check the <code>config.yaml</code> file</li><li>Run it <u>twice</u></li></ol>`)
	case 2:
		fmt.Fprintf(&b, `<p>Here is the chart we talked about:</p><img src="cid:chart-%d" alt="A chart of the month">`+
			`<p>The <b>blue</b> line is this year, the <span style="color:#c9500b">orange</span> one the last.</p>`, r.Intn(4))
	default:
		b.WriteString(`<p>Some <b>bold</b> words, some in <i>italic</i>, one <s>struck</s>, and a link to ` +
			`<a href="https://go.dev">go.dev</a>.</p>`)
	}
	if r.Intn(3) == 0 {
		b.WriteString(`<p>Have a look at <a href="https://example.com/board">the board</a> when you can.</p>`)
	}
	fmt.Fprintf(&b, "<p>Best,<br>%s</p>", first)
	// a reply quotes what it answers
	if prev := m.previous(msg); prev != nil {
		fmt.Fprintf(&b, "<p>On %s, %s wrote:</p><blockquote>%s</blockquote>", prev.date.Format("Mon 2 Jan 2006 at 15:04"),
			prev.from.name, strings.SplitN(m.bodyOf(prev), "<p>On ", 2)[0])
	}
	msg.body = b.String()
	return msg.body
}

// previous is the mail before this one in its conversation
func (m *model) previous(msg *message) *message {
	var best *message
	for id := msg.id - 1; id >= msg.thread && id > 0; id-- {
		if p := m.byID[id]; p != nil && p.thread == msg.thread {
			best = p
			break
		}
	}
	return best
}

// images are the pictures of mails, by their cid
var imageCache = map[string]image.Image{}

func chartImage(src string) image.Image {
	if img, ok := imageCache[src]; ok {
		return img
	}
	k := 0
	fmt.Sscanf(src, "cid:chart-%d", &k)
	img := ui.DrawImage(420, 180, 1, func(p *ui.Painter) {
		p.Rect(0, 0, 420, 180, 8, color.NRGBA{0xF4, 0xF6, 0xFA, 255})
		for i := 0; i < 5; i++ {
			y := 30 + float64(i)*30
			p.Line(30, y, 400, y, 1, color.NRGBA{0xDD, 0xE1, 0xE8, 255})
		}
		line := func(phase float64, col color.NRGBA) {
			var xy []float64
			for i := 0; i <= 12; i++ {
				x := 30 + float64(i)*30
				y := 100 - 45*math.Sin(float64(i)/2+phase+float64(k)) - float64(i)*2
				xy = append(xy, x, y)
			}
			p.Polyline(3, col, xy...)
		}
		line(0, color.NRGBA{0x2F, 0x6F, 0xE4, 255})
		line(1.3, color.NRGBA{0xC9, 0x50, 0x0B, 255})
		p.Text(30, 6, "Visitors by month", color.NRGBA{0x33, 0x33, 0x33, 255})
	})
	imageCache[src] = img
	return img
}
