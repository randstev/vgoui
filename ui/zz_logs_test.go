package ui

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"
)

// rows of a VirtualView in a test: keys, and heights that differ
type vrows struct {
	keys []uint64
	h    map[uint64]int
}

func newVRows(n int) *vrows {
	r := &vrows{h: map[uint64]int{}}
	for k := range n {
		r.keys = append(r.keys, uint64(1000+k))
	}
	return r
}

func (r *vrows) height(k uint64) int {
	if h, ok := r.h[k]; ok {
		return h
	}
	return 20 + int(k%3)*15 // 20, 35, 50
}

func vview(s *Scroller, r *vrows) func(u *Ctx) {
	return func(u *Ctx) {
		u.Spacing(0).VirtualView("log", s, len(r.keys), func(i int) uint64 { return r.keys[i] }, func(i int) {
			k := r.keys[i]
			u.Size(0, r.height(k)).Labelf("row %d", k)
		})
	}
}

// find the box of a row's label
func rowBox(tt *Tester, k uint64) (y int, ok bool) {
	b, ok := tt.Find(fmt.Sprintf("row %d", k))
	return b.Min.Y, ok
}

func TestVirtualViewFollowAndAnchor(t *testing.T) {
	s := Scroller{End: true}
	r := newVRows(1_000_000)
	tt := NewTester(Options{Width: 300, Height: 300}, vview(&s, r))
	defer tt.Close()
	if !s.AtEnd() || s.AtStart() {
		t.Fatalf("not at the end: %v %v", s.AtStart(), s.AtEnd())
	}
	last := r.keys[len(r.keys)-1]
	y, ok := rowBox(tt, last)
	if !ok {
		t.Fatalf("the last row is not shown\n%s", tt.Dump())
	}
	if want := 300 - 10 - r.height(last); y != want { // the window's padding
		t.Fatalf("the last row at %d, want %d\n%s", y, want, tt.Dump())
	}
	// few rows recorded
	if n := strings.Count(tt.Dump(), "row "); n > 30 {
		t.Fatalf("%d rows recorded", n)
	}
	// it follows the end
	r.keys = append(r.keys, 5_000_000, 5_000_001)
	tt.Ctx.Wake()
	tt.Settle()
	if _, ok := rowBox(tt, 5_000_001); !ok || !s.AtEnd() {
		t.Fatalf("did not follow\n%s", tt.Dump())
	}
	// up: it stays where it is when rows come at the end
	tt.Move(100, 100)
	tt.Wheel(3)
	if s.AtEnd() {
		t.Fatal("still at the end after the wheel")
	}
	f0, l0 := s.Rows()
	mid := r.keys[(f0+l0)/2]
	y0, ok := rowBox(tt, mid)
	if !ok {
		t.Fatal("no middle row")
	}
	r.keys = append(r.keys, 5_000_002)
	tt.Ctx.Wake()
	tt.Settle()
	if y1, _ := rowBox(tt, mid); y1 != y0 {
		t.Fatalf("moved at a row below: %d -> %d", y0, y1)
	}
	// rows above: the same row at the same place
	older := make([]uint64, 500)
	for k := range older {
		older[k] = uint64(10 + k)
	}
	r.keys = append(older, r.keys...)
	tt.Ctx.Wake()
	tt.Settle()
	if y1, ok := rowBox(tt, mid); !ok || y1 != y0 {
		t.Fatalf("moved at rows above: %d -> %d %v\n%s", y0, y1, ok, tt.Dump())
	}
	// rows above it change their heights: it stays
	f1, _ := s.Rows()
	for j := f1 - 4; j < f1; j++ {
		r.h[r.keys[j]] = 90
	}
	tt.Ctx.Wake()
	tt.Settle()
	if y1, _ := rowBox(tt, mid); y1 != y0 {
		t.Fatalf("moved when rows above grew: %d -> %d", y0, y1)
	}
	// rows removed at the start (a log that keeps the last lines)
	r.keys = r.keys[1000:]
	tt.Ctx.Wake()
	tt.Settle()
	if y1, _ := rowBox(tt, mid); y1 != y0 {
		t.Fatalf("moved when rows were removed above: %d -> %d", y0, y1)
	}
	// back to the end: it follows again
	s.ToEnd()
	tt.Ctx.Wake()
	tt.Settle()
	r.keys = append(r.keys, 6_000_000)
	tt.Ctx.Wake()
	tt.Settle()
	if _, ok := rowBox(tt, 6_000_000); !ok || !s.AtEnd() {
		t.Fatalf("did not follow again\n%s", tt.Dump())
	}
}

func TestVirtualViewRevealKeys(t *testing.T) {
	var s Scroller
	r := newVRows(100_000)
	tt := NewTester(Options{Width: 300, Height: 300}, vview(&s, r))
	defer tt.Close()
	if !s.AtStart() || s.AtEnd() {
		t.Fatal("not at the start")
	}
	if y, ok := rowBox(tt, 1000); !ok || y != 10 {
		t.Fatalf("the first row at %d", y)
	}
	s.RevealRow(50_000)
	tt.Ctx.Wake()
	tt.Settle()
	y, ok := rowBox(tt, 51_000)
	if !ok {
		t.Fatalf("not revealed\n%s", tt.Dump())
	}
	h := r.height(51_000)
	if mid := y + h/2; mid < 140 || mid > 160 {
		t.Fatalf("revealed at %d, not in the middle", y)
	}
	// already in sight: it does not move
	s.RevealRow(50_001)
	tt.Ctx.Wake()
	tt.Settle()
	if y1, _ := rowBox(tt, 51_000); y1 != y {
		t.Fatal("moved for a row in sight")
	}
	// the keys, once it has the focus
	tt.ClickAt(100, 100)
	f0, _ := s.Rows()
	tt.Key(KeyPageDown, Mods{})
	f1, _ := s.Rows()
	if f1 <= f0+3 {
		t.Fatalf("Page Down: %d -> %d", f0, f1)
	}
	tt.Key(KeyEnd, Mods{})
	if !s.AtEnd() {
		t.Fatal("End")
	}
	if _, ok := rowBox(tt, r.keys[len(r.keys)-1]); !ok {
		t.Fatal("End: the last row is not shown")
	}
	tt.Key(KeyHome, Mods{})
	if !s.AtStart() {
		t.Fatal("Home")
	}
	// the bar: the thumb dragged to the middle shows the rows of the middle
	tt.Drag(300-10-4, 14, 300-10-4, 150)
	if f, _ := s.Rows(); f < 30_000 || f > 70_000 {
		t.Fatalf("the thumb in the middle shows row %d", f)
	}
}

// A pass over a million rows takes a few milliseconds
func TestVirtualViewTiming(t *testing.T) {
	s := Scroller{End: true}
	r := newVRows(1_000_000)
	tt := NewTester(Options{Width: 800, Height: 600}, vview(&s, r))
	defer tt.Close()
	tt.Move(100, 100)
	runs0 := tt.Ctx.Stats().Runs
	start := time.Now()
	const n = 50
	for k := range n {
		if k%2 == 0 {
			tt.Wheel(2)
		} else {
			r.keys = append(r.keys, uint64(9_000_000+k))
			tt.Ctx.Wake()
			tt.Settle()
		}
		tt.Render()
	}
	runs := tt.Ctx.Stats().Runs - runs0
	if runs < n {
		t.Fatalf("%d runs", runs)
	}
	per := time.Since(start) / n
	st := tt.Ctx.Stats()
	t.Logf("%v a pass with its picture (%d runs of view; the last: view %v, layout %v, %d nodes)", per, runs, st.View, st.Layout, st.Nodes)
	if per > 20*time.Millisecond && !raceOn {
		t.Fatalf("%v a pass", per)
	}
}

// Rows that wrap: a narrower window makes them higher, the row at the top
// stays at the top
func TestVirtualViewWrapResize(t *testing.T) {
	var s Scroller
	words := strings.Repeat("word ", 40)
	tt := NewTester(Options{Width: 600, Height: 400}, func(u *Ctx) {
		u.VirtualView("log", &s, 10_000, nil, func(i int) {
			u.Text(fmt.Sprintf("row %d: %s", i, words[:(i%7)*25]))
		})
	})
	defer tt.Close()
	s.RevealRow(5000)
	tt.Ctx.Wake()
	tt.Settle()
	f, _ := s.Rows()
	top := func() (int, int) {
		f, _ := s.Rows()
		b, _ := tt.Find(fmt.Sprintf("row %d: %s", f+1, words[:((f+1)%7)*25]))
		return f + 1, b.Min.Y
	}
	k0, y0 := top()
	if f < 4980 || f > 5000 {
		t.Fatalf("row %d at the top", f)
	}
	tt.Resize(300, 400)
	b, ok := tt.Find(fmt.Sprintf("row %d: %s", k0, words[:(k0%7)*25]))
	if !ok {
		t.Fatalf("row %d went away\n%s", k0, tt.Dump())
	}
	if d := b.Min.Y - y0; d < -40 || d > 40 {
		t.Fatalf("row %d moved %d", k0, d)
	}
}

func TestANSI(t *testing.T) {
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) {})
	defer tt.Close()
	c := tt.Ctx
	parts := c.ANSI("\x1b[1;31mERROR\x1b[0m done\tin \x1b[38;5;46m5ms\x1b[m\x1b]0;title\x07!")
	var texts []string
	for _, p := range parts {
		texts = append(texts, p.Text)
	}
	if got := strings.Join(texts, "|"); got != "ERROR| done      in |5ms|!" {
		t.Fatalf("parts %q", got)
	}
	if parts[0].Style&Bold == 0 || parts[0].Color != ansiLight[1] || parts[1].Color.A != 0 {
		t.Fatalf("styles %+v", parts[:2])
	}
	if parts[2].Color != (color.NRGBA{0, 255, 0, 255}) {
		t.Fatalf("256 colours: %v", parts[2].Color)
	}
	if s := StripANSI("\x1b[32mok\x1b[0m \x1b[2Kgo"); s != "ok go" {
		t.Fatalf("strip %q", s)
	}
	c.SetTheme(DarkTheme())
	if p := c.ANSI("\x1b[30mblack"); p[0].Color != ansiDark[0] {
		t.Fatal("no dark palette")
	}
	if p := c.ANSI("\x1b[7minv"); p[0].Back.A == 0 || p[0].Color != c.theme.Background {
		t.Fatalf("inverse %+v", p[0])
	}
	// the marks of a search, across parts
	h := Highlight([]TextPart{{Text: "abc"}, {Text: "def", Style: Bold}}, [][]int{{2, 4}}, color.NRGBA{255, 220, 0, 255})
	var hs []string
	for _, p := range h {
		hs = append(hs, fmt.Sprintf("%s:%v", p.Text, p.Back.A > 0))
	}
	if got := strings.Join(hs, " "); got != "ab:false c:true d:true ef:false" || h[2].Style != Bold {
		t.Fatalf("highlight %q", got)
	}
}

// A RichLine is not wrapped: one line high, cut at its width
func TestRichLine(t *testing.T) {
	long := strings.Repeat("abcdef ", 60)
	tt := NewTester(Options{Width: 300, Height: 120}, func(u *Ctx) {
		u.RichLine(TextPart{Text: long})
		u.RichText(TextPart{Text: long})
	})
	defer tt.Close()
	var hs []int
	for _, l := range strings.Split(tt.Dump(), "\n") {
		if f := strings.Fields(l); len(f) > 2 && f[0] == "rich-text" {
			var w, h int
			fmt.Sscanf(f[len(f)-1], "%dx%d", &w, &h)
			hs = append(hs, h)
		}
	}
	if len(hs) != 2 || hs[0] != tt.Ctx.lineH() || hs[1] <= 3*hs[0] {
		t.Fatalf("heights %v\n%s", hs, tt.Dump())
	}
	tt.Render() // painted inside its box
}
