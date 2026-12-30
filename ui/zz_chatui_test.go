package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"
)

// A ScrollView with End starts at the end, follows what is added there,
// and keeps what the user reads in place when rows are added above
func TestScrollViewFeed(t *testing.T) {
	var feed = Scroller{End: true}
	rows := []int{}
	for k := range 60 {
		rows = append(rows, 1000+k)
	}
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.ScrollView("feed", &feed, func() {
			u.Label("title") // not data: no anchor
			for _, r := range rows {
				u.ID(r, func() { u.Labelf("row %d", r) })
			}
		})
	})
	defer tt.Close()
	if !feed.AtEnd() || feed.AtStart() {
		t.Fatalf("not at the end: %v %v", feed.AtStart(), feed.AtEnd())
	}
	if !tt.Has("row 1059") {
		t.Fatal("the last row is not shown")
	}
	rows = append(rows, 2000)
	tt.Ctx.Wake()
	tt.Settle()
	if !feed.AtEnd() || !tt.Has("row 2000") {
		t.Fatalf("did not follow the end: %v\n%s", feed.AtEnd(), tt.Dump())
	}
	// up a little: it stays there when rows come at the end
	tt.Move(100, 100)
	tt.Wheel(3)
	if feed.AtEnd() {
		t.Fatal("still at the end after the wheel")
	}
	r0, _ := tt.Find("row 1050")
	rows = append(rows, 2001, 2002)
	tt.Ctx.Wake()
	tt.Settle()
	if r1, _ := tt.Find("row 1050"); r1 != r0 {
		t.Fatalf("moved at rows below: %v -> %v", r0, r1)
	}
	// rows above: the same row at the same place
	older := []int{}
	for k := range 30 {
		older = append(older, k)
	}
	rows = append(older, rows...)
	tt.Ctx.Wake()
	tt.Settle()
	if r1, _ := tt.Find("row 1050"); r1 != r0 {
		t.Fatalf("moved at rows above: %v -> %v", r0, r1)
	}
	feed.ToEnd()
	tt.Ctx.Wake()
	tt.Settle()
	if !feed.AtEnd() {
		t.Fatal("ToEnd did not go to the end")
	}
	_, below := feed.Hidden()
	if below != 0 {
		t.Fatalf("%d below at the end", below)
	}
	feed.ToStart()
	tt.Ctx.Wake()
	tt.Settle()
	if !feed.AtStart() || !tt.Has("title") {
		t.Fatal("ToStart did not go to the start")
	}
}

// Reveal shows a row far away in the middle of the view
func TestReveal(t *testing.T) {
	var feed Scroller
	want := -1
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.ScrollView("feed", &feed, func() {
			for r := range 200 {
				u.ID(r, func() {
					u.Labelf("row %d", r)
					if r == want {
						u.Reveal()
					}
				})
			}
		})
	})
	defer tt.Close()
	want = 150
	tt.Ctx.Wake()
	tt.Settle()
	r, ok := tt.Find("row 150")
	if !ok || r.Min.Y < 40 || r.Max.Y > 160 {
		t.Fatalf("row 150 at %v %v\n%s", r, ok, tt.Dump())
	}
}

// The bottom of a ScrollView with padding at its end is the padding away
// from its bottom; so is the last row of a Scroll
func TestScrollPaddingEnd(t *testing.T) {
	feed := Scroller{End: true}
	tt := NewTester(Options{Width: 600, Height: 200}, func(u *Ctx) {
		u.Weight(1).Row(func() {
			u.Weight(1).Padding(12).ScrollView("v", &feed, func() {
				for r := range 50 {
					u.ID(r, func() { u.Labelf("view %d", r) })
				}
			})
			u.Weight(1).Padding(12).Scroll("s", func() {
				for r := range 50 {
					u.Labelf("row %d", r)
				}
			})
		})
	})
	defer tt.Close()
	tt.Move(450, 100) // the Scroll to its end by the wheel; the view is there by End
	for range 50 {
		tt.Wheel(-5)
	}
	for _, c := range [][2]string{{"view 49", "v"}, {"row 49", "s"}} {
		r, _ := tt.Find(c[0])
		sr, _ := tt.Find(c[1])
		if gap := sr.Max.Y - r.Max.Y; gap != 12 {
			t.Errorf("%s is %d above the bottom, not 12", c[0], gap)
		}
	}
}

// Enter in a TextArea after SubmitOnEnter submits; Shift+Enter breaks the line
func TestSubmitOnEnter(t *testing.T) {
	s, sent := "", []string{}
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Lines(1, 4).SubmitOnEnter().Placeholder("Message").TextArea("m", &s)
		if u.Submitted() {
			sent = append(sent, s)
			s = ""
		}
		u.Labelf("%d sent", len(sent))
	})
	defer tt.Close()
	r0, _ := tt.Find("m")
	tt.Click("m")
	tt.Type("one")
	tt.Key(KeyEnter, Mods{Shift: true})
	tt.Type("two")
	r1, _ := tt.Find("m")
	if r1.Dy() <= r0.Dy() {
		t.Fatalf("the area did not grow: %v -> %v", r0, r1)
	}
	tt.Key(KeyEnter, Mods{})
	if len(sent) != 1 || sent[0] != "one\ntwo" || s != "" || !tt.Has("1 sent") {
		t.Fatalf("sent %q, left %q\n%s", sent, s, tt.Dump())
	}
	if r2, _ := tt.Find("m"); r2.Dy() != r0.Dy() {
		t.Fatalf("did not shrink: %v", r2)
	}
	for range 10 {
		tt.Key(KeyEnter, Mods{Shift: true})
	}
	if r3, _ := tt.Find("m"); r3.Dy() > 4*30 {
		t.Fatalf("grew past 4 lines: %v", r3)
	}
}

// A box with a Look is a panel; Hovered and Clicked work on it, and not
// when the click is on a button in it
func TestBoxHoverClick(t *testing.T) {
	clicks, buttons, hovered := 0, 0, false
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Look(WidgetStyle{Fill: u.Theme().Accent, FillHover: u.Theme().Danger}).Padding(10).Col(func() {
			u.Label("card")
			if u.Button("inside") {
				buttons++
			}
		})
		hovered = u.Hovered()
		if u.Clicked() {
			clicks++
		}
		u.Label("below")
	})
	defer tt.Close()
	r, _ := tt.Find("card")
	tt.Move(r.Min.X+2, r.Min.Y+2)
	if !hovered {
		t.Fatal("not hovered")
	}
	tt.ClickAt(r.Min.X+2, r.Min.Y+2)
	tt.Click("inside")
	if clicks != 1 || buttons != 1 {
		t.Fatalf("clicks %d, buttons %d", clicks, buttons)
	}
	b, _ := tt.Find("below")
	tt.Move(b.Min.X+2, b.Min.Y+2)
	if hovered {
		t.Fatal("still hovered")
	}
}

// List rows are as high as the highest shown needs
func TestListRowHeight(t *testing.T) {
	sel := 0
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.List("l", 20, &sel, func(i int) {
			u.Size(40, 40).Avatar(fmt.Sprint("P ", i), nil)
			u.Col(func() {
				u.Labelf("name %d", i)
				u.Label("text")
			})
		})
	})
	defer tt.Close()
	a, _ := tt.Find("name 0")
	b, _ := tt.Find("name 1")
	if d := b.Min.Y - a.Min.Y; d < 40 {
		t.Fatalf("rows %d apart", d)
	}
}

// RichText: links are clicked, text is selected by a drag and copied
func TestRichText(t *testing.T) {
	clicked := ""
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		if l := u.RichText(Markup("Hello **bold** see https://go.dev now")...); l != "" {
			clicked = l
		}
	})
	defer tt.Close()
	if !tt.Click("Hello bold see https://go.dev now") {
		t.Fatal(tt.Dump())
	}
	r, _ := tt.Find("Hello bold see https://go.dev now")
	if clicked != "" {
		t.Fatal("a click off the link opened it")
	}
	// the link is after "Hello bold see "
	w := tt.Ctx.textW("Hello ") + tt.Ctx.textWf("bold", fontSpec{Bold, tt.Ctx.theme.FontSize}) + tt.Ctx.textW(" see ")
	tt.ClickAt(r.Min.X+w+10, r.Min.Y+5)
	if clicked != "https://go.dev" {
		t.Fatalf("clicked %q", clicked)
	}
	tt.Drag(r.Min.X+1, r.Min.Y+5, r.Min.X+tt.Ctx.textW("Hello")+1, r.Min.Y+5)
	if got := tt.Ctx.SelectedText(); got != "Hello" {
		t.Fatalf("selected %q", got)
	}
	tt.Key(KeyC, Mods{Ctrl: true})
	if got, _ := Clipboard(); got != "Hello" {
		t.Fatalf("copied %q", got)
	}
	tt.ClickAt(r.Max.X+20, r.Max.Y+20)
	if got := tt.Ctx.SelectedText(); got != "" {
		t.Fatalf("still selected %q", got)
	}
}

func TestMarkup(t *testing.T) {
	cases := map[string]string{
		"**bold** and *it* and _it2_ and `code`": "[bold B][ and ][it I][ and ][it2 I][ and ][code M]",
		"snake_case_name stays":                  "[snake_case_name stays]",
		"2 * 3 * 4":                              "[2 * 3 * 4]",
		"go to www.example.com.":                 "[go to ][www.example.com L][.]",
		"unclosed **bold":                        "[unclosed **bold]",
		"":                                       "",
	}
	for in, want := range cases {
		var b strings.Builder
		for _, p := range Markup(in) {
			b.WriteString("[" + p.Text)
			if p.Style&Bold != 0 {
				b.WriteString(" B")
			}
			if p.Style&Italic != 0 {
				b.WriteString(" I")
			}
			if p.Style&Mono != 0 {
				b.WriteString(" M")
			}
			if p.Link != "" {
				b.WriteString(" L")
			}
			b.WriteString("]")
		}
		if b.String() != want {
			t.Errorf("%q: %s, want %s", in, b.String(), want)
		}
	}
}

// A long word without spaces is cut into lines, fast
func TestRichTextLongWord(t *testing.T) {
	long := strings.Repeat("abcdefghij", 3000)
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Scroll("s", func() { u.RichText(TextPart{Text: long}) })
	})
	defer tt.Close()
	r, ok := tt.Find(long)
	if !ok || r.Dx() > 300 || r.Dy() < 100 {
		t.Fatalf("%v %v", r, ok)
	}
}

func TestBadgeAvatar(t *testing.T) {
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.SetBadge("3")
		u.Row(func() {
			u.Color(u.Theme().Success).Avatar("Ann Lee", nil)
			u.Badge("12")
			u.Badge("")
		})
	})
	defer tt.Close()
	if tt.Badge() != "3" {
		t.Fatalf("badge %q", tt.Badge())
	}
	if Initials("ann lee smith") != "AL" || Initials("  ") != "" || Initials("😀 Bob") != "B" {
		t.Fatal(Initials("ann lee smith"), Initials("😀 Bob"))
	}
	if AvatarColor("x") != AvatarColor("x") {
		t.Fatal("colour of a name changes")
	}
}

// Stack: a later layer takes the pointer where it is, the one below elsewhere
func TestStack(t *testing.T) {
	below, above := 0, 0
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.Weight(1).Stack(func() {
			u.Col(func() {
				if u.Button("under") {
					below++
				}
			})
			u.Align(AlignEnd).Padding(8).Col(func() {
				if u.Button("over") {
					above++
				}
			})
		})
	})
	defer tt.Close()
	tt.Click("under")
	tt.Click("over")
	r, _ := tt.Find("over")
	if below != 1 || above != 1 || r.Max.X < 280 || r.Max.Y < 180 {
		t.Fatalf("%d %d %v", below, above, r)
	}
}

// A feed as a chat has it: bubbles of paragraphs in a padded view in a
// stack; at the end the last bubble is the padding above the bottom
func TestFeedEndGap(t *testing.T) {
	feed := Scroller{End: true}
	n := 30
	tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) {
		u.Weight(1).Stack(func() {
			u.Padding(12).ScrollView("feed", &feed, func() {
				for r := range n {
					u.ID(r, func() {
						u.Row(func() {
							if r%2 == 0 {
								u.Spacer()
							}
							u.MaxWidth(300).Look(WidgetStyle{Fill: u.Theme().Field}).Padding(8).Col(func() {
								u.RichText(Markup(fmt.Sprintf("message %d with **some** words that wrap at the width of the bubble, more or less", r))...)
								u.Label("12:00")
							})
						})
					})
				}
			})
		})
		u.Label("composer")
	})
	defer tt.Close()
	check := func(when string) {
		t.Helper()
		var last, sv image.Rectangle
		for _, l := range strings.Split(tt.Dump(), "\n") {
			f := strings.Fields(l)
			if len(f) >= 3 && (f[0] == "col" || f[0] == "scroll") {
				var x, y, w, h int
				fmt.Sscanf(f[len(f)-2]+" "+f[len(f)-1], "%d,%d %dx%d", &x, &y, &w, &h)
				if f[0] == "scroll" {
					fmt.Sscanf(f[2]+" "+f[3], "%d,%d %dx%d", &x, &y, &w, &h)
					sv = image.Rect(x, y, x+w, y+h)
				} else {
					last = image.Rect(x, y, x+w, y+h)
				}
			}
		}
		if gap := sv.Max.Y - last.Max.Y; gap != 12 {
			t.Fatalf("%s: the last bubble %v is %d above the bottom of %v", when, last, gap, sv)
		}
	}
	check("at first")
	n++
	tt.Ctx.Wake()
	tt.Settle()
	check("after one more")
	tt.Resize(420, 300)
	check("narrower")
}
