package logs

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

func tester(t *testing.T, w, h int, lines int) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(options{keep: keeps[0]}, func() time.Time { return at })
	if lines > 0 {
		a.add(a.g.make(lines, at.Add(-10*time.Minute), 10*time.Minute/time.Duration(lines)))
	}
	tt := ui.NewTester(ui.Options{Width: w, Height: h, Dialogs: ui.DialogsInside}, a.view)
	t.Cleanup(tt.Close)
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

// wait runs what the goroutines post until done
func wait(t *testing.T, tt *ui.Tester, done func() bool) {
	t.Helper()
	for range 2000 {
		tt.Settle()
		if done() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("waited too long")
}

// more lines come, as from the generator
func (a *app) more(tt *ui.Tester, n int) {
	a.arrive(a.g.make(n, at, time.Millisecond))
	tt.Ctx.Wake()
	tt.Settle()
}

// rowY is the top of the row of the line in the window, -1 if not shown
func rowY(tt *ui.Tester, a *app, seq uint64) int {
	e := a.st.get(seq)
	if e == nil {
		return -1
	}
	r, ok := tt.Find(ui.StripANSI(e.text))
	if !ok {
		return -1
	}
	return r.Min.Y
}

func TestFollow(t *testing.T) {
	a, tt := tester(t, 1000, 600, 1000)
	shot(t, tt, "start")
	if !a.feed.AtEnd() || !tt.Has("Following") {
		t.Fatal("not following at the start")
	}
	last := a.st.next - 1
	if rowY(tt, a, last) < 0 {
		t.Fatalf("the last line is not shown\n%s", tt.Dump())
	}
	a.more(tt, 500)
	if rowY(tt, a, a.st.next-1) < 0 || !a.feed.AtEnd() {
		t.Fatal("did not follow")
	}
	// up: it stays while lines come
	tt.Move(500, 400)
	tt.Wheel(5)
	if a.feed.AtEnd() {
		t.Fatal("still following after the wheel")
	}
	f, l := a.feed.Rows()
	seq := a.seqAt((f + l) / 2)
	y0 := rowY(tt, a, seq)
	a.more(tt, 3000)
	if y1 := rowY(tt, a, seq); y1 != y0 {
		t.Fatalf("the line moved %d -> %d", y0, y1)
	}
	if a.newBelow != 3000 || !tt.Has("3 000") {
		t.Fatalf("new below: %d", a.newBelow)
	}
	shot(t, tt, "scrolled")
	// the button goes back to the end, and it follows again
	if !tt.Click("Follow the end (End)") {
		t.Fatal("no button")
	}
	a.more(tt, 10)
	if !a.feed.AtEnd() || rowY(tt, a, a.st.next-1) < 0 {
		t.Fatal("not at the end again")
	}
	// pause: the lines wait
	tt.Click("Pause")
	a.more(tt, 100)
	if len(a.waiting) != 100 || !tt.Has("Paused, 100 waiting") {
		t.Fatalf("waiting %d", len(a.waiting))
	}
	tt.Click("Go on")
	if len(a.waiting) != 0 || rowY(tt, a, a.st.next-1) < 0 {
		t.Fatal("the lines waiting did not come")
	}
	tt.Click("Clear")
	if len(a.st.lines) != 0 || !tt.Has("No lines yet. Open a file or drop one here.") {
		t.Fatal("not cleared")
	}
	a.more(tt, 50)
	if rowY(tt, a, a.st.next-1) < 0 {
		t.Fatal("after Clear")
	}
}

// A million lines: kept, shown at once, filtered in the background
func TestMillion(t *testing.T) {
	n := 1_000_000
	if raceOn {
		n = 100_000
	}
	a, tt := tester(t, 1200, 760, n)
	start := time.Now()
	const runs = 40
	for k := range runs {
		a.more(tt, 2000) // a pass with 2000 lines more: 40 000 a second at 20 batches a second
		if k == runs/2 {
			tt.Move(600, 400)
			tt.Wheel(3)
		}
		tt.Render()
	}
	per := time.Since(start) / runs
	t.Logf("%d lines, %v a batch with its pass and picture", len(a.st.lines), per)
	if per > 30*time.Millisecond && !raceOn {
		t.Errorf("%v a batch", per)
	}
	if len(a.st.lines) > keeps[0]+keeps[0]/16 {
		t.Fatalf("%d lines kept", len(a.st.lines))
	}
	// the filter: errors only, in the background
	for _, l := range []string{"Error", "Fatal"} { // the first: only it; the next: it too
		tt.Click(l)
	}
	wait(t, tt, func() bool { return !a.scanning })
	if a.shown == nil || len(a.shown) == 0 || len(a.shown) > len(a.st.lines)/20 {
		t.Fatalf("%d shown", len(a.shown))
	}
	for _, seq := range a.shown[:100] {
		if a.st.get(seq).lvl < lError {
			t.Fatal("a line that is no error shown")
		}
	}
	shot(t, tt, "errors")
	// lines that come are filtered at once
	before := len(a.shown)
	a.more(tt, 5000)
	if len(a.shown) <= before {
		t.Fatal("no error in 5000 new lines")
	}
	// text
	tt.Click("filter")
	tt.Type("connection reset")
	wait(t, tt, func() bool { return !a.scanning })
	for _, seq := range a.shown {
		if !strings.Contains(a.st.get(seq).text, "connection reset") {
			t.Fatal("a line without the text")
		}
	}
	if len(a.shown) == 0 {
		t.Fatal("none")
	}
}

func TestSearchFoldSelect(t *testing.T) {
	a, tt := tester(t, 1100, 700, 20_000)
	tt.Key(ui.KeyF, ui.Mods{Ctrl: true})
	tt.Type("panic")
	wait(t, tt, func() bool { return !a.finding })
	if len(a.hits) == 0 {
		t.Fatal("no panic found")
	}
	tt.Key(ui.KeyEnter, ui.Mods{}) // the first after the start
	if a.cursor != a.hits[0] {
		t.Fatalf("the cursor on %d, the first found %d", a.cursor, a.hits[0])
	}
	if y := rowY(tt, a, a.cursor); y < 0 {
		t.Fatalf("the line found is not shown\n%s", tt.Dump())
	}
	if !tt.Has(fmt.Sprintf("1 of %d", len(a.hits))) {
		t.Fatal("no 1 of n")
	}
	tt.Key(ui.KeyF3, ui.Mods{})
	if a.cursor != a.hits[1] || !tt.Has(fmt.Sprintf("2 of %d", len(a.hits))) {
		t.Fatal("F3")
	}
	tt.Key(ui.KeyF3, ui.Mods{Shift: true})
	if a.cursor != a.hits[0] {
		t.Fatal("Shift+F3")
	}
	shot(t, tt, "search")
	// the stack trace unfolds: the rows below go down
	seq := a.cursor
	e := a.st.get(seq)
	if len(e.more) == 0 {
		t.Fatal("a panic without its stack")
	}
	tt.ClickAt(300, rowY(tt, a, seq)+5) // the time: the row takes the focus off the search
	tt.Key(ui.KeyEnter, ui.Mods{})
	if !a.open[seq] || !tt.Has(e.more[1]) {
		t.Fatalf("not open\n%s", tt.Dump())
	}
	y0 := rowY(tt, a, seq)
	shot(t, tt, "unfolded")
	// the bookmark, the selection, the copy
	tt.Key(ui.KeyB, ui.Mods{Ctrl: true})
	if !a.marks[seq] {
		t.Fatal("no bookmark")
	}
	tt.Key(ui.KeyDown, ui.Mods{Shift: true})
	tt.Key(ui.KeyDown, ui.Mods{Shift: true})
	if a.cursor-a.anchor != 2 || !tt.Has("3 selected") {
		t.Fatalf("selection %d..%d", a.anchor, a.cursor)
	}
	tt.Key(ui.KeyC, ui.Mods{Ctrl: true})
	text, _ := ui.Clipboard()
	if strings.Count(text, "\n") != 3+len(e.more) || !strings.Contains(text, "panic:") || strings.Contains(text, "\x1b") {
		t.Fatalf("copied %q", text)
	}
	if y := rowY(tt, a, seq); y != y0 {
		t.Fatalf("the line moved while the selection grew: %d -> %d, cursor at %d\n%s", y0, y, rowY(tt, a, a.cursor), tt.Dump())
	}
	tt.Key(ui.KeyEnd, ui.Mods{Ctrl: true})
	if !a.feed.AtEnd() {
		t.Fatal("Ctrl+End")
	}
	tt.Key(ui.KeyF2, ui.Mods{})
	if a.cursor != seq || rowY(tt, a, seq) < 0 {
		t.Fatal("F2 to the bookmark")
	}
	// wrapping: long lines take more rows, the line stays where it is
	tt.Resize(560, 600)
	tt.Click("Wrap long lines")
	shot(t, tt, "wrapped-narrow")
	if rowY(tt, a, seq) < 0 {
		t.Fatal("the cursor's line went away with the wrap")
	}
}

// The timeline: a click goes to that time
func TestTimeline(t *testing.T) {
	a, tt := tester(t, 1100, 700, 50_000)
	// the first column, at the left of the chart
	r, ok := tt.Find("timeline")
	if !ok {
		t.Fatal("no timeline\n" + tt.Dump())
	}
	tt.ClickAt(r.Min.X+60, r.Max.Y-30)
	if a.cursor == 0 || a.feed.AtEnd() {
		t.Fatalf("the click went nowhere (%d)", a.cursor)
	}
	if e := a.st.get(a.cursor); time.Unix(0, e.at).After(at.Add(-8 * time.Minute)) {
		t.Fatalf("went to %v", time.Unix(0, e.at))
	}
	shot(t, tt, "timeline")
}

// A file read in the background: times, levels, sources, stack traces
func TestOpenFile(t *testing.T) {
	a, tt := tester(t, 1100, 700, 0)
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	var b strings.Builder
	for k := range 50_000 {
		ts := at.Add(time.Duration(k) * 10 * time.Millisecond).Format("2006-01-02 15:04:05.000")
		switch k % 1000 {
		case 7:
			fmt.Fprintf(&b, "%s ERROR [db] query %d failed\n\tat db.Query(db.go:12)\n\tat main.run(main.go:40)\n", ts, k)
		case 9:
			fmt.Fprintf(&b, "%s WARN [api] \x1b[33mslow\x1b[0m request %d\n", ts, k)
		default:
			fmt.Fprintf(&b, "%s INFO [web] GET /page/%d 200\n", ts, k)
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	tt.Answer(path)
	tt.Key(ui.KeyO, ui.Mods{Ctrl: true})
	wait(t, tt, func() bool { return !a.loading && len(a.st.lines) > 0 })
	if len(a.st.lines) != 50_000 {
		t.Fatalf("%d lines read", len(a.st.lines))
	}
	if tt.Title() != "app.log – Logs" {
		t.Fatalf("title %q", tt.Title())
	}
	e := a.st.get(a.st.base() + 7)
	if e.lvl != lError || a.st.sources[e.src] != "db" || len(e.more) != 2 || e.text != "query 7 failed" {
		t.Fatalf("parsed %+v", e)
	}
	if !a.feed.AtEnd() {
		t.Fatal("not at the end of the file")
	}
	a.dark = true
	a.applyTheme(a.u)
	tt.Ctx.Wake()
	tt.Settle()
	shot(t, tt, "file-dark")
	tt.Resize(560, 480)
	tt.Click("E##ERROR") // narrow: the letters
	tt.Click("W##WARN")  // errors only, then warnings too
	wait(t, tt, func() bool { return !a.scanning })
	if len(a.shown) != 100 {
		t.Fatalf("%d shown", len(a.shown))
	}
	shot(t, tt, "file-dark-narrow")
}
