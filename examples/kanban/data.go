package kanban

import (
	"image/color"
	"slices"
	"strings"
	"time"
)

// The model: boards of columns of cards, the people, the labels; and the
// history that undo and redo go through.

type label struct {
	name string
	col  color.NRGBA
}

var labels = []label{
	{"Bug", color.NRGBA{0xD9, 0x3F, 0x3F, 255}},
	{"Feature", color.NRGBA{0x2F, 0x7C, 0xF6, 255}},
	{"Design", color.NRGBA{0x8A, 0x4F, 0xD8, 255}},
	{"Backend", color.NRGBA{0x12, 0x8C, 0x7E, 255}},
	{"Docs", color.NRGBA{0x3E, 0x8E, 0x41, 255}},
	{"Research", color.NRGBA{0xC2, 0x6A, 0x12, 255}},
}

var people = []string{"Anna Petrova", "Ben Ortiz", "Chen Wei", "Dana Kim", "Eli Novak"}

// priorities, from none to urgent
var priorities = []string{"No priority", "Low", "Medium", "High", "Urgent"}

type checkItem struct {
	id   int
	text string
	done bool
}

type comment struct {
	who  int // in people; -1: the system (what happened to the card)
	text string
	at   time.Time
}

type card struct {
	id       int
	title    string
	desc     string // Markup
	labels   []int
	people   []int
	due      time.Time // zero: none
	prio     int
	check    []checkItem
	comments []comment
}

type column struct {
	id    int
	title string
	wip   int // the most cards it should hold; 0: no limit
	cards []*card
}

type board struct {
	name string
	cols []*column
}

// clone is a deep copy of the board, for the history
func (b *board) clone() *board {
	nb := &board{name: b.name}
	for _, c := range b.cols {
		nc := *c
		nc.cards = make([]*card, len(c.cards))
		for k, cd := range c.cards {
			x := *cd
			x.labels = slices.Clone(cd.labels)
			x.people = slices.Clone(cd.people)
			x.check = slices.Clone(cd.check)
			x.comments = slices.Clone(cd.comments)
			nc.cards[k] = &x
		}
		nb.cols = append(nb.cols, &nc)
	}
	return nb
}

// find is the column and the index of the card of the id
func (b *board) find(id int) (*column, int) {
	for _, c := range b.cols {
		for k, cd := range c.cards {
			if cd.id == id {
				return c, k
			}
		}
	}
	return nil, -1
}

func (b *board) card(id int) *card {
	if c, k := b.find(id); c != nil {
		return c.cards[k]
	}
	return nil
}

func (b *board) column(id int) *column {
	for _, c := range b.cols {
		if c.id == id {
			return c
		}
	}
	return nil
}

func (b *board) count() int {
	n := 0
	for _, c := range b.cols {
		n += len(c.cards)
	}
	return n
}

func (c *card) done() (done, all int) {
	for _, it := range c.check {
		if it.done {
			done++
		}
	}
	return done, len(c.check)
}

// matches tells whether the card passes the filters
func (c *card) matches(f filters) bool {
	if f.label >= 0 && !slices.Contains(c.labels, f.label) {
		return false
	}
	if f.person >= 0 && !slices.Contains(c.people, f.person) {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(f.text))
	if q == "" {
		return true
	}
	for _, w := range strings.Fields(q) {
		if !strings.Contains(strings.ToLower(c.title+" "+c.desc), w) {
			return false
		}
	}
	return true
}

type filters struct {
	label, person int // -1: all
	text          string
}

func (f filters) on() bool { return f.label >= 0 || f.person >= 0 || strings.TrimSpace(f.text) != "" }

// history keeps the states of the boards before each change
type history struct {
	undo, redo []snapshot
}

type snapshot struct {
	board int
	state *board
	what  string
}

// sample makes the boards of the example, with dates around now
func sample(now time.Time) ([]*board, int) {
	id := 0
	next := func() int { id++; return id }
	day := func(d int) time.Time {
		y, m, dd := now.Date()
		return time.Date(y, m, dd+d, 17, 0, 0, 0, now.Location())
	}
	mk := func(title string, prio int, lbl []int, ppl []int, due time.Time, checks ...string) *card {
		c := &card{id: next(), title: title, prio: prio, labels: lbl, people: ppl, due: due}
		for k, s := range checks {
			c.check = append(c.check, checkItem{id: next(), text: s, done: k%3 == 0})
		}
		return c
	}
	launch := &board{name: "Product launch"}
	todo := &column{id: next(), title: "To do"}
	doing := &column{id: next(), title: "In progress", wip: 3}
	review := &column{id: next(), title: "Review", wip: 2}
	done := &column{id: next(), title: "Done"}
	todo.cards = []*card{
		mk("Pricing page copy", 2, []int{4}, []int{3}, day(5), "Draft", "Legal review", "Translate"),
		mk("Onboarding checklist for new teams", 3, []int{1, 2}, []int{0, 2}, day(2), "Wireframes", "Empty states", "Tooltips", "Analytics"),
		mk("Investigate slow board loading on large workspaces", 4, []int{0, 3}, []int{1}, day(-1)),
		mk("Interview five customers about recurring tasks", 1, []int{5}, []int{4}, time.Time{}),
		mk("Keyboard shortcuts cheat sheet", 0, []int{4, 2}, nil, time.Time{}),
		mk("Webhooks for card events", 2, []int{1, 3}, []int{1, 2}, day(12), "Schema", "Retries", "Docs"),
		mk("Dark mode for the email digest", 1, []int{2}, []int{3}, time.Time{}),
	}
	doing.cards = []*card{
		mk("Drag and drop between columns", 3, []int{1}, []int{0}, day(1), "Insertion line", "Auto-scroll", "Keyboard moves", "Screen reader"),
		mk("Fix date picker in Safari", 4, []int{0}, []int{2}, day(-3), "Reproduce", "Patch"),
		mk("Launch blog post", 2, []int{4, 5}, []int{3, 4}, day(4)),
	}
	review.cards = []*card{
		mk("Billing: proration on plan change", 3, []int{3}, []int{1}, day(0), "Unit tests", "Edge cases", "QA"),
		mk("New icons for labels", 1, []int{2}, []int{3}, time.Time{}),
	}
	done.cards = []*card{
		mk("Set up the staging environment", 2, []int{3}, []int{1, 2}, day(-8), "Database", "CDN", "Secrets"),
		mk("Logo refresh", 1, []int{2}, []int{3}, day(-10)),
		mk("Release notes template", 0, []int{4}, nil, time.Time{}),
	}
	doing.cards[0].desc = "Cards move **within** and **between** columns.\n\nWhile dragging:\n- a gap shows where the card lands\n- the column scrolls near its edges\n\nSee `ui.DropIndex` and https://go.dev"
	doing.cards[0].comments = []comment{
		{-1, "Anna Petrova moved this card from To do to In progress", now.Add(-26 * time.Hour)},
		{1, "The gap should be as high as the card, not a line.", now.Add(-5 * time.Hour)},
		{0, "Done, and the other cards *glide* aside now.", now.Add(-2 * time.Hour)},
	}
	todo.cards[1].comments = []comment{{4, "Can we reuse the empty states of the mobile app?", now.Add(-50 * time.Hour)}}
	review.cards[0].comments = []comment{{2, "Looks good to me", now.Add(-3 * time.Hour)}, {1, "Thanks!", now.Add(-time.Hour)}}
	launch.cols = []*column{todo, doing, review, done}

	site := &board{name: "Website"}
	ideas := &column{id: next(), title: "Ideas"}
	build := &column{id: next(), title: "Building", wip: 2}
	live := &column{id: next(), title: "Live"}
	ideas.cards = []*card{
		mk("Customer stories page", 1, []int{4}, []int{4}, time.Time{}),
		mk("Status page", 2, []int{3}, []int{1}, day(20)),
	}
	build.cards = []*card{mk("New navigation", 3, []int{2, 1}, []int{3, 0}, day(3), "Desktop", "Mobile")}
	live.cards = []*card{mk("Cookie banner", 0, []int{0}, []int{2}, day(-30))}
	site.cols = []*column{ideas, build, live}
	return []*board{launch, site}, id
}
