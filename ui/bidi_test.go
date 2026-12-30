package ui

import (
	"image"
	"strings"
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

// shown is the text as it is seen from the left
func shown(s string) string {
	rs := []rune(s)
	var b strings.Builder
	lv := bidiLevels(rs)
	for _, i := range visualOrder(lv) {
		r := rs[i]
		if lv[i]&1 != 0 {
			r = mirrored(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func TestBidi(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"abc", "abc"},
		{"אבג", "גבא"},
		{"abc אבג def", "abc גבא def"},
		{"abc אבג דהו def", "abc והד גבא def"},
		{"אבג abc דהו", "והד abc גבא"},
		{"אבג 123 דהו", "והד 123 גבא"},
		{"אבג!", "!גבא"},
		{"abc אבג!", "abc גבא!"},
		{"(אבג)", "(גבא)"},
		{"אבג (abc) ד", "ד (abc) גבא"},
		{"a (אב) c", "a (בא) c"},
		{"אב 1,5 12:30", "12:30 1,5 בא"},
		{"אב -5%", "5%- בא"},
		{"اب 12", "12 با"},
		{"", ""},
	} {
		if got := shown(tc.in); got != tc.want {
			t.Errorf("%q is shown %q, not %q", tc.in, got, tc.want)
		}
	}
}

func TestJoinArabic(t *testing.T) {
	// seen meem | beh alone | alef breaks the word
	got := string(joinArabic([]rune("سم ب با"), func(rune) bool { return true }))
	if want := "ﺳﻢ ﺏ ﺑﺎ"; got != want {
		t.Fatalf("%+q, not %+q", got, want)
	}
}

// The caret, a click, the selection and the arrows in a text box
func TestTextBoxRTL(t *testing.T) {
	s := "abאבגcd"
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) { u.TextBox("t", &s) })
	defer tt.Close()
	tt.Render()
	f := tt.Ctx.defaultFont()
	at := func(i int) float64 { return tt.Ctx.xAt(s, i, f) }
	// the byte 2 is the right end of the Hebrew, 8 is the start of cd
	if !(at(1) < at(4) && at(4) > at(6) && at(2) == at(8)) {
		t.Fatalf("%v %v %v %v %v", at(1), at(2), at(4), at(6), at(8))
	}
	if sp := tt.Ctx.selSpans(s, 0, 4, f); len(sp) != 2 || sp[0][1] >= sp[1][0] {
		t.Fatalf("the selection %v", sp)
	}
	if sp := tt.Ctx.selSpans(s, 0, len(s), f); len(sp) != 1 || sp[0][0] != 0 || sp[0][1]-tt.Ctx.measure(s, f) > 0.01 {
		t.Fatalf("all selected %v", sp)
	}
	r, _ := tt.Find("t")
	in := tt.Ctx.textInner(r, f)
	tt.ClickAt(in.Min.X+int(at(4)+0.5), in.Min.Y+4)
	tt.Type("X")
	if s != "abאXבגcd" {
		t.Fatalf("typed to %q", s)
	}
	s = "אבג"
	tt.Ctx.Wake()
	tt.Settle()
	tt.Key(platform.KeyHome, Mods{})
	tt.Key(KeyLeft, Mods{}) // goes on
	tt.Type("X")
	if s != "אXבג" {
		t.Fatalf("typed to %q", s)
	}
	tt.Render()
}

// Every position of every row: the caret is where a click puts it
func TestEditorRTL(t *testing.T) {
	doc := NewTextDoc("plain line\nשלום\tעולם abc 12\n" + strings.Repeat("שלום עולם and more ", 12))
	wrap := false
	tt := NewTester(Options{Width: 300, Height: 300}, func(u *Ctx) {
		u.Editor("e", doc, &EditorOptions{Wrap: wrap, Highlight: func(l int, s string) []Span {
			return []Span{{From: 0, To: min(len(s), 4), Color: testBlack}}
		}})
	})
	defer tt.Close()
	for _, wrap = range []bool{false, true} {
		tt.Ctx.Wake()
		tt.Settle()
		tt.Render()
		lines := doc.Lines()
		for l := range lines {
			line := doc.Line(l)
			for i := 0; i < len(line); i = nextRune(line, i) {
				doc.Select(Pos{l, i}, Pos{l, i})
				tt.Ctx.Wake()
				tt.Settle()
				r := tt.Ctx.textRect
				if r == (image.Rectangle{}) {
					tt.Click("e")
					continue
				}
				tt.ClickAt(r.Min.X, r.Min.Y+4)
				tt.Ctx.Wake()
				tt.Settle()
				if d := tt.Ctx.textRect; d.Min.Y != r.Min.Y || d.Min.X < r.Min.X-1 || d.Min.X > r.Min.X+1 {
					t.Fatalf("wrap %v: %d:%d at %v, a click there goes to %v (%v)", wrap, l, i, r, doc.caret, d)
				}
			}
		}
		doc.Select(Pos{0, 3}, Pos{2, 30})
		tt.Render()
	}
	tt.Resize(120, 300)
	tt.Render()
}

func TestElideRTL(t *testing.T) {
	tt := NewTester(Options{}, func(u *Ctx) {})
	defer tt.Close()
	f := tt.Ctx.defaultFont()
	s := tt.Ctx.elide("שלום עולם abc", 50, f)
	if !strings.HasPrefix(s, "ש") || !strings.HasSuffix(s, "…") || len(s) < 8 {
		t.Fatalf("%q", s)
	}
}
