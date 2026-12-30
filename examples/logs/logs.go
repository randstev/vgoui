// Package logs is a log viewer, a console: lines come by thousands a
// second and a million or more are kept; it follows the end until the user
// scrolls up; lines in the colours of a terminal, levels, filters by level,
// source and text (or a regular expression), a search with highlights,
// stack traces that fold, wrapping, bookmarks, a timeline of the lines a
// second to jump by, lines selected and copied, files read in the
// background.
//
//	go run . logs
package logs

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

var keeps = []int{1_000_000, 2_000_000, 5_000_000}
var keepNames = []string{"Keep 1M", "Keep 2M", "Keep 5M"}

type app struct {
	st   *store
	g    *gen
	u    *ui.Ctx
	feed ui.Scroller

	// what is shown: the numbers of the lines that pass the filter, in
	// order; nil when all do
	shown    []uint64
	flt      filter
	fltText  string
	fltRegex bool
	src      int // in the combo: 0 all
	scanning bool
	scanGen  int

	// the search: the lines that have it, in order
	find      string
	findRegex bool
	findF     filter // its text and regex
	hits      []uint64
	finding   bool // a scan runs
	findGen   int
	focusFind bool
	inField   bool // the filter or the search has the focus

	cursor, anchor uint64 // the line of the cursor, the other end of the selection; 0 none
	open           map[uint64]bool
	marks          map[uint64]bool
	wrap           bool
	dark           bool
	keepSel        int
	paused         bool
	waiting        []entry
	newBelow       int

	live    bool
	rate    float64 // lines a second, made up
	rateSel int
	stop    chan struct{}
	arrived []int64 // when the batches came, and how many: the rate shown
	counts  []int

	file      string
	loading   bool
	loadFrac  float64
	loadStop  chan struct{}
	timeline  ui.Chart
	histVer   int
	histXs    []float64
	histAll   []float64
	histErr   []float64
	histWidth float64
	clock     func() time.Time
}

// options of a new viewer: the tests make no lines by themselves
type options struct {
	live    bool    // lines made up as they come
	rate    float64 // a second
	prefill int     // lines made up before
	keep    int
}

// New returns the view of a log viewer
func New() func(u *ui.Ctx) {
	a := newApp(options{live: true, rate: 2000, prefill: 50_000, keep: keeps[0]}, time.Now)
	return a.view
}

func newApp(o options, clock func() time.Time) *app {
	a := &app{st: newStore(o.keep), g: newGen(1), feed: ui.Scroller{End: true}, src: 0, clock: clock,
		open: map[uint64]bool{}, marks: map[uint64]bool{}, live: o.live, rate: o.rate, rateSel: 1}
	for _, s := range a.g.srcs {
		a.st.source(s)
	}
	for i := range a.flt.levels {
		a.flt.levels[i] = true
	}
	a.flt.src = -1
	a.findF.src = -1
	a.timeline = ui.Chart{NoZoom: true, Legend: ui.LegendNone, X: ui.Axis{Time: true}, Y: ui.Axis{NoGrid: true}}
	if o.prefill > 0 {
		now := clock()
		dt := 10 * time.Minute / time.Duration(o.prefill)
		a.add(a.g.make(o.prefill, now.Add(-10*time.Minute), dt))
	}
	return a
}

// --- Lines coming ----------------------------------------------------------------------

// add takes new lines: into the store, into what is shown and found
func (a *app) add(batch []entry) {
	if len(batch) == 0 {
		return
	}
	if a.paused {
		a.waiting = append(a.waiting, batch...)
		return
	}
	first := a.st.add(batch)
	base := a.st.base()
	// the lines gone: from what is shown and found
	a.shown = dropBefore(a.shown, base)
	a.hits = dropBefore(a.hits, base)
	for seq := range a.marks {
		if seq < base {
			delete(a.marks, seq)
		}
	}
	for seq := range a.open {
		if seq < base {
			delete(a.open, seq)
		}
	}
	if !a.feed.AtEnd() {
		a.newBelow += len(batch)
	}
	// the new lines, filtered at once; a scan running takes them at its end
	for seq := max(first, base); seq < a.st.next; seq++ {
		e := a.st.get(seq)
		if a.shown != nil && !a.scanning && a.flt.match(e) {
			a.shown = append(a.shown, seq)
		}
		if a.find != "" && !a.finding && !a.findF.bad && matchText(e, a.findF.lower, a.findF.re) {
			a.hits = append(a.hits, seq)
		}
	}
	if a.shown != nil && !a.scanning && len(a.shown) == 0 {
		a.shown = []uint64{} // none: not all
	}
}

func dropBefore(s []uint64, base uint64) []uint64 {
	if s == nil {
		return nil
	}
	k := sort.Search(len(s), func(i int) bool { return s[i] >= base })
	if k == 0 {
		return s
	}
	return append(s[:0:0], s[k:]...)
}

// start makes lines up in a goroutine, a batch every 50 ms
func (a *app) start(u *ui.Ctx) {
	a.stop = make(chan struct{})
	stop := a.stop
	g := newGen(uint64(time.Now().UnixNano()))
	rate := a.rate
	go func() {
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		acc := 0.0
		for {
			select {
			case <-stop:
				return
			case <-u.Done():
				return
			case t := <-tick.C:
				acc += rate / 20
				n := int(acc)
				acc -= float64(n)
				batch := g.make(n, t.Add(-50*time.Millisecond), 50*time.Millisecond/time.Duration(max(n, 1)))
				ui.Post(func() {
					select {
					case <-stop:
						return
					default:
					}
					a.arrive(batch)
					u.Wake()
				})
			}
		}
	}()
}

// arrive takes a batch that came, and counts the rate
func (a *app) arrive(batch []entry) {
	now := a.clock().UnixNano()
	a.arrived = append(a.arrived, now)
	a.counts = append(a.counts, len(batch))
	k := 0
	for k < len(a.arrived) && a.arrived[k] < now-int64(time.Second) {
		k++
	}
	a.arrived, a.counts = a.arrived[k:], a.counts[k:]
	a.add(batch)
}

func (a *app) perSecond() int {
	n := 0
	for _, c := range a.counts {
		n += c
	}
	return n
}

var rates = []float64{1000, 2000, 5000, 20_000, 100_000}
var rateNames = []string{"1 000/s", "2 000/s", "5 000/s", "20 000/s", "100 000/s"}

func (a *app) stopLive() {
	if a.stop != nil {
		close(a.stop)
		a.stop = nil
	}
	a.live = false
}

// --- What is shown -----------------------------------------------------------------------

func (a *app) count() int {
	if a.shown != nil {
		return len(a.shown)
	}
	return len(a.st.lines)
}

func (a *app) seqAt(i int) uint64 {
	if a.shown != nil {
		return a.shown[i]
	}
	return a.st.lines[i].seq
}

// rowOf is the row of the line, or of the first shown after it
func (a *app) rowOf(seq uint64) int {
	if a.shown != nil {
		return min(sort.Search(len(a.shown), func(i int) bool { return a.shown[i] >= seq }), max(len(a.shown)-1, 0))
	}
	return max(0, min(int(seq-a.st.base()), len(a.st.lines)-1))
}

// applyFilter shows the lines that pass the filter: at once when all do,
// else after a scan in a goroutine (the lines shown so far stay meanwhile)
func (a *app) applyFilter() {
	a.flt.text, a.flt.regex = a.fltText, a.fltRegex
	a.flt.src = a.src - 1
	a.flt.prepare()
	a.scanGen++
	if a.flt.all() {
		a.shown, a.scanning = nil, false
		return
	}
	a.scanning = true
	gen, f, lines, end := a.scanGen, a.flt, a.st.lines, a.st.next
	u := a.u
	go func() {
		out := make([]uint64, 0, 1024)
		for i := range lines {
			if f.match(&lines[i]) {
				out = append(out, lines[i].seq)
			}
		}
		ui.Post(func() {
			if gen != a.scanGen {
				return
			}
			a.shown, a.scanning = a.catchUp(out, end, a.flt.match), false
			if u != nil {
				u.Wake()
			}
		})
	}()
}

// catchUp adds to what a scan found the lines that came during it, and
// lets go of those gone
func (a *app) catchUp(out []uint64, end uint64, match func(*entry) bool) []uint64 {
	out = dropBefore(out, a.st.base())
	for seq := max(end, a.st.base()); seq < a.st.next; seq++ {
		if match(a.st.get(seq)) {
			out = append(out, seq)
		}
	}
	if out == nil {
		out = []uint64{}
	}
	return out
}

// applyFind looks for the text searched in a goroutine
func (a *app) applyFind() {
	a.findF.text, a.findF.regex = a.find, a.findRegex
	a.findF.prepare()
	a.findGen++
	a.hits = nil
	if a.find == "" || a.findF.bad {
		a.finding = false
		return
	}
	a.finding = true
	gen, f, lines, end := a.findGen, a.findF, a.st.lines, a.st.next
	u := a.u
	go func() {
		var out []uint64
		for i := range lines {
			if matchText(&lines[i], f.lower, f.re) {
				out = append(out, lines[i].seq)
			}
		}
		ui.Post(func() {
			if gen != a.findGen {
				return
			}
			a.hits = a.catchUp(out, end, func(e *entry) bool { return matchText(e, f.lower, f.re) })
			a.finding = false
			if u != nil {
				u.Wake()
			}
		})
	}()
}

// nextHit goes to the next line found and shown after the cursor (before
// it: dir -1), round
func (a *app) nextHit(dir int) {
	if len(a.hits) == 0 {
		return
	}
	from := a.cursor
	if from == 0 {
		if dir > 0 {
			from = a.seqAt(0)
		} else {
			from = a.st.next
		}
	}
	k := sort.Search(len(a.hits), func(i int) bool { return a.hits[i] > from })
	if dir < 0 {
		k = sort.Search(len(a.hits), func(i int) bool { return a.hits[i] >= from }) - 1
	}
	for range len(a.hits) {
		k = (k + len(a.hits)) % len(a.hits)
		seq := a.hits[k]
		if e := a.st.get(seq); e != nil && (a.shown == nil || a.flt.match(e)) {
			a.goTo(seq, false)
			return
		}
		k += dir
	}
}

// hitIndex is the place of the cursor in what was found: "3 of 120"
func (a *app) hitIndex() int {
	return sort.Search(len(a.hits), func(i int) bool { return a.hits[i] >= a.cursor })
}

// goTo puts the cursor on the line and shows it
func (a *app) goTo(seq uint64, extend bool) {
	a.cursor = seq
	if !extend || a.anchor == 0 {
		a.anchor = seq
	}
	if a.count() > 0 {
		a.feed.RevealRow(a.rowOf(seq))
	}
}

func (a *app) selected(seq uint64) bool {
	if a.cursor == 0 {
		return false
	}
	lo, hi := min(a.cursor, a.anchor), max(a.cursor, a.anchor)
	return seq >= lo && seq <= hi
}

// copyText is the text of the lines selected and shown
func (a *app) copyText() (string, int) {
	if a.cursor == 0 {
		return "", 0
	}
	lo, hi := min(a.cursor, a.anchor), max(a.cursor, a.anchor)
	var b strings.Builder
	n := 0
	for r := a.rowOf(lo); r < a.count(); r++ {
		seq := a.seqAt(r)
		if seq > hi {
			break
		}
		if seq < lo {
			continue
		}
		e := a.st.get(seq)
		fmt.Fprintf(&b, "%s %-5s [%s] %s\n", time.Unix(0, e.at).Format("2006-01-02 15:04:05.000"), levelNames[e.lvl],
			a.st.sources[e.src], ui.StripANSI(e.text))
		for _, m := range e.more {
			b.WriteString(ui.StripANSI(m))
			b.WriteByte('\n')
		}
		n++
	}
	return b.String(), n
}

// nextMark goes to the next bookmark after the cursor (dir -1: before)
func (a *app) nextMark(dir int) {
	var best uint64
	for seq := range a.marks {
		if dir > 0 && seq > a.cursor && (best == 0 || seq < best) ||
			dir < 0 && (a.cursor == 0 || seq < a.cursor) && seq > best {
			best = seq
		}
	}
	if best == 0 { // round
		for seq := range a.marks {
			if dir > 0 && (best == 0 || seq < best) || dir < 0 && seq > best {
				best = seq
			}
		}
	}
	if best != 0 {
		a.goTo(best, false)
	}
}

func (a *app) clear() {
	a.st.clear()
	a.shown = dropBefore(a.shown, a.st.next)
	a.hits = nil
	a.cursor, a.anchor = 0, 0
	clear(a.marks)
	clear(a.open)
	a.waiting = nil
	a.newBelow = 0
	a.feed.ToEnd()
}

// openFile reads a file in the background, in batches
func (a *app) openFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		a.u.Toast(err.Error())
		return
	}
	size := int64(0)
	if fi, err := f.Stat(); err == nil {
		size = fi.Size()
	}
	a.stopLive()
	if a.loadStop != nil {
		close(a.loadStop)
	}
	a.paused = false
	a.clear()
	a.file, a.loading, a.loadFrac = path, true, 0
	stop := make(chan struct{})
	a.loadStop = stop
	u := a.u
	go func() {
		defer f.Close()
		err := readLines(f, size, stop, func(batch []entry, names []string, frac float64) {
			done := make(chan struct{})
			ui.Post(func() {
				defer close(done)
				select {
				case <-stop:
					return
				default:
				}
				for i := range batch { // the sources of the file are the store's
					batch[i].src = a.st.source(names[batch[i].src])
				}
				a.add(batch)
				a.loadFrac = frac
				if frac >= 1 {
					a.loading = false
				}
				u.Wake()
			})
			select { // one batch at a time: the window stays quick
			case <-done:
			case <-stop:
			case <-u.Done():
			}
		})
		if err != nil {
			ui.Post(func() { a.loading = false; u.Toast(err.Error()); u.Wake() })
		}
	}()
}

// --- The view ----------------------------------------------------------------------------

func (a *app) view(u *ui.Ctx) {
	if a.u == nil {
		a.u = u
		a.dark = ui.SystemDark() // as the desktop, at first
		a.applyTheme(u)
		if a.live {
			a.start(u)
		}
	}
	th := u.Theme()
	u.SetTitle(a.title())
	u.WindowPadding(0)
	a.toolbar(u)
	a.keys(u) // after the fields of the toolbar, which take Enter
	u.Separator()
	a.histogram(u)
	u.Separator()
	u.Weight(1).Stack(func() {
		count := a.count()
		u.Spacing(0).Padding(0).VirtualView("log", &a.feed, count, a.seqAt, func(i int) { a.row(u, i) })
		if files, ok := u.DroppedHere(); ok && len(files) > 0 {
			a.openFile(files[0])
		}
		if count == 0 {
			u.Align(ui.AlignCenter).Col(func() {
				u.Spacer()
				switch {
				case a.scanning || a.loading:
					u.Align(ui.AlignCenter).Spinner()
				case len(a.st.lines) == 0:
					u.Color(th.DimText).Label("No lines yet. Open a file or drop one here.")
				default:
					u.Color(th.DimText).Label("No line passes the filter")
				}
				u.Spacer()
			})
		}
		if !a.feed.AtEnd() && count > 0 {
			u.Align(ui.AlignEnd).Padding(16).Spacing(2).Col(func() {
				if a.newBelow > 0 {
					u.Align(ui.AlignCenter).Badge(short(a.newBelow))
				}
				u.Look(ui.WidgetStyle{Fill: th.Field, Border: th.Border, Radius: 20, Height: 40})
				if u.IconButton(ui.IconDown, "Follow the end (End)") {
					a.feed.ToEnd()
				}
			})
		}
	})
	if a.feed.AtEnd() {
		a.newBelow = 0
	}
	a.status(u)
}

func (a *app) title() string {
	if a.file != "" {
		return filepath.Base(a.file) + " – Logs"
	}
	return "Logs"
}

func (a *app) applyTheme(u *ui.Ctx) {
	t := ui.LightTheme()
	if a.dark {
		t = ui.DarkTheme()
	}
	u.SetTheme(t.WithDensity(ui.DensityCompact))
}

// keys: before the view of the lines, which scrolls by them otherwise
func (a *app) keys(u *ui.Ctx) {
	n := a.count()
	move := func(d int) {
		if n == 0 {
			return
		}
		r := 0
		if a.cursor != 0 {
			r = a.rowOf(a.cursor) + d
		} else if f, _ := a.feed.Rows(); f >= 0 {
			r = f
		}
		a.goTo(a.seqAt(max(0, min(r, n-1))), u.KeyMods().Shift)
	}
	page := 10
	if f, l := a.feed.Rows(); f >= 0 {
		page = max(l-f-1, 1)
	}
	switch {
	case u.Shortcut(ui.KeyDown, ui.Mods{}), u.Shortcut(ui.KeyDown, ui.Mods{Shift: true}):
		move(1)
	case u.Shortcut(ui.KeyUp, ui.Mods{}), u.Shortcut(ui.KeyUp, ui.Mods{Shift: true}):
		move(-1)
	case u.Shortcut(ui.KeyPageDown, ui.Mods{}):
		move(page)
	case u.Shortcut(ui.KeyPageUp, ui.Mods{}):
		move(-page)
	case u.Shortcut(ui.KeyHome, ui.Mods{Ctrl: true}):
		a.feed.ToStart()
	case u.Shortcut(ui.KeyEnd, ui.Mods{Ctrl: true}):
		a.feed.ToEnd()
	case u.Shortcut(ui.KeyC, ui.Mods{Ctrl: true}):
		if u.SelectedText() == "" {
			if s, k := a.copyText(); k > 0 {
				ui.SetClipboard(s)
				u.Toast(fmt.Sprintf("%s copied", plural(k, "line")))
			}
		}
	case u.Shortcut(ui.KeyA, ui.Mods{Ctrl: true}):
		if n > 0 {
			a.anchor, a.cursor = a.seqAt(0), a.seqAt(n-1)
		}
	case u.Shortcut(ui.KeyB, ui.Mods{Ctrl: true}):
		a.toggleMark()
	case u.Shortcut(ui.KeyF2, ui.Mods{}):
		a.nextMark(1)
	case u.Shortcut(ui.KeyF2, ui.Mods{Shift: true}):
		a.nextMark(-1)
	case u.Shortcut(ui.KeyF3, ui.Mods{}), u.Shortcut(ui.KeyG, ui.Mods{Ctrl: true}):
		a.nextHit(1)
	case u.Shortcut(ui.KeyF3, ui.Mods{Shift: true}), u.Shortcut(ui.KeyG, ui.Mods{Ctrl: true, Shift: true}):
		a.nextHit(-1)
	case u.Shortcut(ui.KeyF, ui.Mods{Ctrl: true}):
		a.focusFind = true
	case !a.inField && u.Shortcut(ui.KeyEnter, ui.Mods{}): // Enter in a field is its own
		if e := a.st.get(a.cursor); e != nil && len(e.more) > 0 {
			a.open[a.cursor] = !a.open[a.cursor]
		}
	case u.Shortcut(ui.KeyEsc, ui.Mods{}):
		a.cursor, a.anchor = 0, 0
	case u.Shortcut(ui.KeyO, ui.Mods{Ctrl: true}):
		a.pickFile(u)
	}
}

func (a *app) toggleMark() {
	if a.cursor == 0 {
		return
	}
	if a.marks[a.cursor] {
		delete(a.marks, a.cursor)
	} else {
		a.marks[a.cursor] = true
	}
}

func (a *app) pickFile(u *ui.Ctx) {
	u.OpenFile(ui.FileDialog{Title: "Open a log", Filters: []ui.FileFilter{{Name: "Logs", Patterns: []string{"*.log", "*.txt", "*.out"}}}},
		func(paths []string, err error) {
			if err == nil && len(paths) > 0 {
				a.openFile(paths[0])
			}
		})
}

func (a *app) toolbar(u *ui.Ctx) {
	th := u.Theme()
	w, _ := u.WindowSize()
	u.Padding(6).Spacing(6).Wrap(func() {
		if u.IconButton(ui.IconFolder, "Open a log file (Ctrl+O)") {
			a.pickFile(u)
		}
		icon, tip := ui.IconPause, "Pause"
		if a.paused {
			icon, tip = ui.IconPlay, "Go on"
		}
		if u.IconToggle(icon, tip, a.paused) {
			a.paused = !a.paused
			if !a.paused {
				w := a.waiting
				a.waiting = nil
				a.add(w)
			}
		}
		if u.IconButton(ui.IconTrash, "Clear") {
			a.clear()
		}
		u.Space(4)
		// the levels
		// all shown: no button is on; a click shows that level only, the next ones add
		// or take theirs away, and none or all left is all again
		all := a.allLevels()
		for l := range nLevels {
			on := a.flt.levels[l] && !all
			if u.Look(levelLook(th, l, on, all)).ToggleButton(levelLabel(l, w), on) {
				if all {
					a.flt.levels = [nLevels]bool{}
				}
				a.flt.levels[l] = !on
				if a.noLevels() {
					for i := range a.flt.levels {
						a.flt.levels[i] = true
					}
				}
				a.applyFilter()
			}
			switch {
			case all:
				u.Tooltip("Show only the lines of " + levelNames[l])
			case on:
				u.Tooltip("Hide the lines of " + levelNames[l])
			default:
				u.Tooltip("Show the lines of " + levelNames[l] + " too")
			}
		}
		names := append([]string{"All sources"}, a.st.sources...)
		if u.Combo("source", &a.src, names) {
			a.applyFilter()
		}
		box := 180
		switch {
		case w < 1000:
			box = 130
		case w < 1250:
			box = 150
		}
		if u.Size(box, 0).Placeholder("Filter").TextBox("filter", &a.fltText) {
			a.applyFilter()
		}
		a.inField = u.Focused()
		if a.flt.bad {
			u.Tooltip("Not a regular expression")
		}
		if u.IconToggle(ui.IconText, "A regular expression", a.fltRegex) {
			a.fltRegex = !a.fltRegex
			a.applyFilter()
		}
		u.Space(4)
		if u.Size(box, 0).Placeholder("Search (Ctrl+F)").TextBox("find", &a.find) {
			a.applyFind()
		}
		if a.focusFind {
			u.Focus()
			a.focusFind = false
		}
		a.inField = a.inField || u.Focused()
		if u.Submitted() {
			a.nextHit(1)
		}
		if u.Enabled(len(a.hits) > 0).IconButton(ui.IconUp, "Previous (Shift+F3)") {
			a.nextHit(-1)
		}
		if u.Enabled(len(a.hits) > 0).IconButton(ui.IconDown, "Next (F3)") {
			a.nextHit(1)
		}
		switch {
		case a.find == "":
		case a.finding:
			u.Size(16, 16).Spinner()
		case a.findF.bad:
			u.Color(th.Danger).Label("Not a regex")
		case len(a.hits) == 0:
			u.Color(th.DimText).Label("Not found")
		default:
			k := a.hitIndex()
			if k < len(a.hits) && a.hits[k] == a.cursor {
				u.Color(th.DimText).Labelf("%d of %s", k+1, short(len(a.hits)))
			} else {
				u.Color(th.DimText).Labelf("%s found", short(len(a.hits)))
			}
		}
		u.Space(4)
		if u.IconToggle(ui.IconList, "Wrap long lines", a.wrap) {
			a.wrap = !a.wrap
		}
		if u.IconToggle(ui.IconStar, "Bookmark the line (Ctrl+B); F2: the next", a.cursor != 0 && a.marks[a.cursor]) {
			a.toggleMark()
		}
	})
}

// levelLabel is the name of a level's button: a letter in a narrow window
func levelLabel(l level, w int) string {
	name := levelNames[l]
	if w < 900 {
		return name[:1] + "##" + name
	}
	return name[:1] + strings.ToLower(name[1:]) + "##" + name
}

// allLevels tells whether no level is filtered out
func (a *app) allLevels() bool {
	for _, on := range a.flt.levels {
		if !on {
			return false
		}
	}
	return true
}

// noLevels tells whether every level is filtered out
func (a *app) noLevels() bool {
	for _, on := range a.flt.levels {
		if on {
			return false
		}
	}
	return true
}

// levelLook is the look of a level's button: its colour while on; while all
// are shown, a plain button with the level's colour; while others are chosen, dim
func levelLook(th ui.Theme, l level, on, all bool) ui.WidgetStyle {
	c := levelColor(th, l)
	if all {
		return ui.WidgetStyle{Text: c}
	}
	if !on {
		return ui.WidgetStyle{Text: th.DimText}
	}
	// Accent: the colour of a pressed button and its border
	return ui.WidgetStyle{Fill: mix(th.Background, c, 0.1), Text: c, Accent: c}
}

func levelColor(th ui.Theme, l level) color.NRGBA {
	switch l {
	case lTrace:
		return th.DimText
	case lDebug:
		return mix(th.DimText, th.Accent, 0.5)
	case lInfo:
		return th.Accent
	case lWarn:
		if th.Dark {
			return color.NRGBA{0xE3, 0xB3, 0x41, 255}
		}
		return color.NRGBA{0x9A, 0x67, 0x00, 255}
	}
	return th.Danger
}

func mix(a, b color.NRGBA, k float64) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k + 0.5) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

// histogram is the timeline: the lines a second, the errors in red, where
// the view is; a click goes there
func (a *app) histogram(u *ui.Ctx) {
	th := u.Theme()
	if a.histVer != a.st.version {
		a.histVer = a.st.version
		a.bins()
	}
	if len(a.histXs) == 0 {
		return
	}
	res := u.Size(0, 84).Chart("timeline", &a.timeline, func(p *ui.Plot) {
		p.Columns("Lines", a.histXs, a.histAll).Colors(mix(th.Background, th.Accent, 0.55), mix(th.Background, th.Accent, 0.55))
		p.Columns("Errors", a.histXs, a.histErr).Colors(th.Danger, th.Danger)
		if f, l := a.feed.Rows(); f >= 0 && l < a.count() {
			t0 := float64(a.st.get(a.seqAt(f)).at) / 1e9
			t1 := float64(a.st.get(a.seqAt(l)).at) / 1e9
			p.BandX(t0-a.histWidth/2, t1+a.histWidth/2, "")
		}
	})
	clicked := u.Clicked() // anywhere on it: res.X is the time
	if res.Clicked && res.Index >= 0 && res.Index < len(a.histXs) {
		res.X = a.histXs[res.Index] - a.histWidth/2 // a column: its start
	}
	if (clicked || res.Clicked) && a.count() > 0 {
		seq := a.st.atTime(int64(res.X * 1e9))
		a.goTo(a.seqAt(a.rowOf(seq)), false)
	}
}

// bins puts the seconds into 200 columns at most
func (a *app) bins() {
	a.histXs, a.histAll, a.histErr = a.histXs[:0], a.histAll[:0], a.histErr[:0]
	b := a.st.buckets
	if len(b) == 0 {
		return
	}
	span := b[len(b)-1].sec - b[0].sec + 1
	w := max(1, (span+199)/200)
	a.histWidth = float64(w)
	t0 := b[0].sec
	for _, x := range b {
		k := int((x.sec - t0) / w)
		for len(a.histXs) <= k {
			a.histXs = append(a.histXs, float64(t0+int64(len(a.histXs))*w)+float64(w)/2)
			a.histAll = append(a.histAll, 0)
			a.histErr = append(a.histErr, 0)
		}
		a.histAll[k] += float64(x.n)
		a.histErr[k] += float64(x.err)
	}
}

// row is one line: the bookmark, the time, the level, the source, the text;
// a stack trace below it when open
func (a *app) row(u *ui.Ctx, i int) {
	th := u.Theme()
	seq := a.seqAt(i)
	e := a.st.get(seq)
	if e == nil {
		return
	}
	sel := a.selected(seq)
	look := ui.WidgetStyle{Radius: -1}
	switch {
	case sel:
		look.Fill = th.Selection
	case a.marks[seq]:
		look.Fill = mix(th.Background, th.Accent, 0.1)
	case e.lvl >= lError:
		look.Fill = mix(th.Background, th.Danger, 0.06)
	case e.lvl == lWarn:
		look.Fill = mix(th.Background, levelColor(th, lWarn), 0.06)
	}
	w, _ := u.WindowSize()
	narrow := w < 720
	var found [][]int
	plainText := ""
	if a.find != "" && !a.findF.bad {
		plainText = ui.StripANSI(e.text)
		found = spans(plainText, a.findF.lower, a.findF.re)
	}
	mark := mix(th.Background, color.NRGBA{0xFF, 0xC8, 0x00, 255}, 0.75)
	u.Look(look).Spacing(0).Col(func() {
		u.Padding(1).Spacing(8).Row(func() {
			// the gutter: a bookmark, the fold of a stack trace
			u.Size(14, 0).Col(func() {
				if a.marks[seq] {
					u.Align(ui.AlignCenter).Color(th.Accent).Size(12, 12).IconLabel(ui.IconStar)
				}
			})
			mono := ui.Mono
			u.Color(th.DimText).Style(mono).Label(time.Unix(0, e.at).Format("15:04:05.000"))
			cw, _ := u.MeasureText("M", mono|ui.Bold, 0) // a letter of the font: the columns grow with the text
			if !narrow {
				u.Color(levelColor(th, e.lvl)).Style(mono|ui.Bold).Size(max(40, int(math.Ceil(5*cw))), 0).Label(levelNames[e.lvl])
				u.Color(th.DimText).Style(mono).Size(max(52, int(math.Ceil(6.5*cw))), 0).Label(a.st.sources[e.src])
			} else {
				u.Color(levelColor(th, e.lvl)).Style(mono|ui.Bold).Size(max(10, int(math.Ceil(cw))), 0).Label(levelNames[e.lvl][:1])
			}
			parts := u.ANSI(e.text)
			if found != nil {
				parts = ui.Highlight(parts, found, mark)
			}
			if len(e.more) > 0 {
				icon := ui.IconRight
				if a.open[seq] {
					icon = ui.IconDown
				}
				if u.Size(16, 16).Look(ui.WidgetStyle{Radius: 3}).IconButton(icon, fmt.Sprintf("%d more lines (Enter)", len(e.more))) {
					a.open[seq] = !a.open[seq]
				}
			}
			if a.wrap {
				u.Weight(1).Style(mono).RichText(parts...)
			} else {
				u.Weight(1).Style(mono).RichLine(parts...)
			}
			if u.Clicked() && u.SelectedText() == "" {
				a.click(u, seq)
			}
		})
		if a.open[seq] {
			u.Padding(1).Spacing(0).Col(func() {
				for k, m := range e.more {
					u.ID(k, func() {
						u.Row(func() {
							u.Size(14+8+90, 0).Col(func() {}) // under the text of the line
							if a.wrap {
								u.Weight(1).Style(ui.Mono).Color(th.DimText).RichText(u.ANSI(m)...)
							} else {
								u.Weight(1).Style(ui.Mono).Color(th.DimText).RichLine(u.ANSI(m)...)
							}
						})
					})
				}
			})
		}
	})
	if u.Clicked() {
		a.click(u, seq)
	}
	u.ContextMenu("line", func() {
		if !a.selected(seq) {
			a.goTo(seq, false)
		}
		if u.MenuItem("&Copy", "Ctrl+C") {
			if s, k := a.copyText(); k > 0 {
				ui.SetClipboard(s)
			}
		}
		if u.MenuItem("&Bookmark", "Ctrl+B") {
			a.toggleMark()
		}
		if u.MenuItem("Only this &source", "") {
			a.src = int(e.src) + 1
			a.applyFilter()
		}
		if len(e.more) > 0 && u.MenuItem("&Fold or unfold", "") {
			a.open[seq] = !a.open[seq]
		}
	})
}

func (a *app) click(u *ui.Ctx, seq uint64) {
	m := u.KeyMods()
	a.cursor = seq
	if !m.Shift || a.anchor == 0 {
		a.anchor = seq
	}
}

func (a *app) status(u *ui.Ctx) {
	th := u.Theme()
	u.StatusBar(func() {
		u.Labelf("%s lines", short(len(a.st.lines)))
		if a.shown != nil {
			u.Color(th.DimText).Labelf("%s shown", short(len(a.shown)))
		}
		if a.scanning {
			u.Color(th.DimText).Label("Filtering…")
		}
		if a.loading {
			u.Size(120, 0).Progress(a.loadFrac)
			u.Color(th.DimText).Labelf("Reading %s", filepath.Base(a.file))
		}
		if a.live {
			u.Color(th.DimText).Labelf("%s/s", short(a.perSecond()))
			if u.Combo("rate", &a.rateSel, rateNames) {
				a.stopLive()
				a.rate, a.live = rates[a.rateSel], true
				a.start(u)
			}
			u.Tooltip("How many lines are made up a second")
		}
		if a.paused {
			u.Color(levelColor(th, lWarn)).Labelf("Paused, %s waiting", short(len(a.waiting)))
		}
		if a.cursor != 0 && a.anchor != a.cursor {
			lo, hi := min(a.cursor, a.anchor), max(a.cursor, a.anchor)
			u.Color(th.DimText).Labelf("%s selected", short(int(hi-lo+1)))
		}
		if len(a.marks) > 0 {
			u.Color(th.DimText).Label(plural(len(a.marks), "bookmark"))
		}
		u.Spacer()
		if u.Combo("keep", &a.keepSel, keepNames) {
			a.st.keep = keeps[a.keepSel]
		}
		icon := ui.IconMoon
		if a.dark {
			icon = ui.IconSun
		}
		if u.IconButton(icon, "Light or dark") {
			a.dark = !a.dark
			a.applyTheme(u)
		}
		if a.feed.AtEnd() {
			u.Color(th.Accent).Label("Following")
		} else if f, _ := a.feed.Rows(); f >= 0 {
			u.Color(th.DimText).Labelf("Line %s of %s", short(f+1), short(a.count()))
		}
	})
}

// short writes a number with thin groups: 1 234 567
func short(n int) string {
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return short(n) + " " + s + "s"
}
