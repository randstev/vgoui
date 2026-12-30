package ui

import (
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

// wizShot saves a picture to $SHOTS, when it is set
func wizShot(t *testing.T, tt *Tester, name string) {
	t.Helper()
	if d := os.Getenv("SHOTS"); d != "" {
		if err := tt.SavePNG(filepath.Join(d, name+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

// rerun runs view again after the test changed its data
func rerun(tt *Tester) {
	tt.Ctx.Wake()
	tt.Settle()
	tt.Render()
}

func wboxOf(t *testing.T, tt *Tester, s string) image.Rectangle {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q\n%s", s, tt.Dump())
	}
	return r
}

func focusedLine(tt *Tester) string {
	for _, l := range strings.Split(tt.Dump(), "\n") {
		if strings.HasSuffix(l, " focused") || strings.Contains(l, " focused ") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}

// a form of most widgets, for both directions
type rtlForm struct {
	name            string
	on, mixed       bool
	radio, seg, tab int
	vol             float64
	combo, step     int
	frac            float64
	sel             int
	ok              int
}

func (f *rtlForm) view(u *Ctx) {
	u.MenuBar(func() {
		u.Menu("&File", func() {
			u.MenuItem("&Open", "Ctrl+O")
			u.Menu("&Recent", func() { u.MenuItem("a.txt", "") })
		})
		u.Menu("&Help", func() { u.MenuItem("&About", "") })
	})
	u.Steps("steps", &f.step, []string{"Welcome", "Licence", "Account", "Install"})
	u.Tabs("tabs", &f.tab, []string{"One", "Two", "Three"})
	u.Grid(2, []float64{0, 1}, func() {
		u.FieldLabel("&Name:")
		u.Placeholder("Your name").TextBox("name", &f.name)
		u.Label("Volume:")
		u.Slider("volume", &f.vol, 0, 100, 1)
		u.Label("Kind:")
		u.Combo("kind", &f.combo, []string{"Alpha", "Beta"})
	})
	u.Row(func() {
		u.Checkbox("&Loud", &f.on)
		u.Mixed(true).Checkbox("Some", &f.mixed)
		u.Radio("One", &f.radio, 0)
		u.Radio("Two", &f.radio, 1)
		u.Switch("Wi-Fi", &f.on)
	})
	u.Segments("seg", &f.seg, []string{"Left", "Middle", "Right"})
	u.Progress(0.3)
	u.Row(func() {
		u.Icon(IconLeft).Button("Back")
		u.Icon(IconSave).Button("Save")
		u.IconButton(IconRight, "Next")
		u.Spacer()
		if u.OnEnter().Primary().Button("&OK") {
			f.ok++
		}
	})
	u.SplitH("split", &f.frac, func() {
		u.List("list", 40, &f.sel, func(i int) { u.Labelf("Row %d", i) })
	}, func() {
		u.Foldout("More", &f.on, func() { u.Label("Inside") })
	})
}

func newRTLForm(rtl bool) (*rtlForm, *Tester) {
	f := &rtlForm{frac: 0.4, vol: 30}
	tt := NewTester(Options{Width: 560, Height: 520}, func(u *Ctx) {
		if rtl {
			u.SetRTL(true)
		}
		f.view(u)
	})
	tt.Render()
	return f, tt
}

// Right to left the boxes are mirrored; the widgets draw themselves
// mirrored, texts kept; menus open to the left
func TestRTLLayout(t *testing.T) {
	_, ltr := newRTLForm(false)
	defer ltr.Close()
	f, tt := newRTLForm(true)
	defer tt.Close()
	if !tt.Ctx.RTL() || ltr.Ctx.RTL() {
		t.Fatal("RTL")
	}
	wizShot(t, ltr, "form-ltr")
	wizShot(t, tt, "form-rtl")
	// every box is the mirror of its box left to right
	for _, s := range []string{"&Name:", "name", "volume", "kind", "&Loud", "Wi-Fi", "seg", "Back", "&OK", "list", "More"} {
		a, b := wboxOf(t, ltr, s), wboxOf(t, tt, s)
		if b.Min.X != 560-a.Max.X || b.Min.Y != a.Min.Y || b.Size() != a.Size() {
			t.Errorf("%s: %v left to right, %v right to left", s, a, b)
		}
	}
	// a click goes to what is drawn there: the first segment is on the right
	seg := wboxOf(t, tt, "seg")
	tt.ClickAt(seg.Max.X-5, seg.Min.Y+seg.Dy()/2)
	tt.Render()
	if f.seg != 0 {
		t.Fatalf("the right end of the segments is %d", f.seg)
	}
	tt.ClickAt(seg.Min.X+5, seg.Min.Y+seg.Dy()/2)
	tt.Render()
	if f.seg != 2 {
		t.Fatalf("the left end of the segments is %d", f.seg)
	}
	if r := wboxOf(t, tt, "Right"); r.Max.X > seg.Min.X+seg.Dx()/3+1 {
		t.Errorf("the tester finds the segment Right at %v", r)
	}
	// the slider grows to the left
	sl := wboxOf(t, tt, "volume")
	tt.ClickAt(sl.Min.X+knob/2, sl.Min.Y+sl.Dy()/2)
	tt.Render()
	if f.vol != 100 {
		t.Fatalf("the left end of the slider is %v", f.vol)
	}
	tt.Click("volume") // the middle, and the focus: Left goes up
	mid := f.vol
	tt.Key(KeyLeft, Mods{})
	if f.vol != mid+1 {
		t.Fatalf("Left in a slider: %v from %v", f.vol, mid)
	}
	tt.Key(KeyRight, Mods{})
	tt.Key(KeyRight, Mods{})
	if f.vol != mid-1 {
		t.Fatalf("Left, Right, Right in a slider: %v", f.vol)
	}
	// tabs: the first on the right
	tabs := wboxOf(t, tt, "tabs")
	tt.ClickAt(tabs.Max.X-10, tabs.Min.Y+10)
	if f.tab != 0 {
		t.Fatalf("the right end of the tabs is %d", f.tab)
	}
	if tt.Click("Three"); f.tab != 2 {
		t.Fatalf("Three is %d", f.tab)
	}
	// the list's bar is on the left and scrolls
	l := wboxOf(t, tt, "list")
	tt.Drag(l.Min.X+5, l.Min.Y+10, l.Min.X+5, l.Min.Y+120)
	tt.Render()
	if tt.Has("Row 0") {
		t.Fatalf("the bar on the left does not scroll\n%s", tt.Dump())
	}
	// the split's first side is on the right, its handle left of it
	sp := wboxOf(t, tt, "split")
	tt.Drag(l.Min.X-3, sp.Min.Y+50, l.Min.X-63, sp.Min.Y+50)
	tt.Render()
	if f.frac < 0.45 {
		t.Fatalf("dragged left, the first side is %v", f.frac)
	}
	// a menu opens under its title at its right end; a submenu on the left
	tt.Click("&File")
	tt.Render()
	title, menu := wboxOf(t, tt, "&File"), wboxOf(t, tt, "&Open")
	if menu.Max.X > title.Max.X+2 || menu.Max.X < title.Max.X-8 {
		t.Errorf("the menu %v is not under the right end of its title %v", menu, title)
	}
	tt.Click("&Recent")
	tt.Render()
	if rec, sub := wboxOf(t, tt, "&Recent"), wboxOf(t, tt, "a.txt"); sub.Max.X > rec.Min.X+4 {
		t.Errorf("the submenu %v is not left of %v", sub, rec)
	}
	wizShot(t, tt, "menu-rtl")
}

// Left to right nothing changes: the trees with SetRTL(false) and without
// it are the same, and so are the pictures
func TestRTLOffChangesNothing(t *testing.T) {
	_, a := newRTLForm(false)
	defer a.Close()
	f := &rtlForm{frac: 0.4, vol: 30}
	b := NewTester(Options{Width: 560, Height: 520}, func(u *Ctx) { u.SetRTL(false); f.view(u) })
	defer b.Close()
	b.Render()
	if a.Dump() != b.Dump() {
		t.Fatal("SetRTL(false) changed the layout")
	}
	pa, pb := a.Render(), b.Render()
	if string(pa.Pix) != string(pb.Pix) {
		t.Fatal("SetRTL(false) changed the picture")
	}
}

// Hebrew texts mirror every window by themselves
func TestRTLByTexts(t *testing.T) {
	he := TextsFor("he-IL")
	if !he.RightToLeft || he.OK != "אישור" || !TextsFor("ar").RightToLeft || TextsFor("ru").RightToLeft {
		t.Fatal("TextsFor")
	}
	SetTexts(he)
	defer SetTexts(TextsFor("en"))
	_, tt := newRTLForm(false)
	defer tt.Close()
	if !tt.Ctx.RTL() {
		t.Fatal("not mirrored by the texts")
	}
	if r := wboxOf(t, tt, "&Name:"); r.Max.X != 550 {
		t.Fatalf("the label is at %v", r)
	}
}

// A text field right to left: its text, its hint and its caret on the right
func TestRTLTextBox(t *testing.T) {
	s := ""
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) {
		u.SetRTL(true)
		u.Placeholder("hint").TextBox("t", &s)
	})
	defer tt.Close()
	tt.Click("t")
	tt.Type("abc")
	tt.Render()
	n := tt.Ctx.shown.find(tt.Ctx.focus)
	if n == nil || n.val >= 0 {
		t.Fatalf("the text is not on the right: %v", n)
	}
	r := n.r
	tt.ClickAt(r.Max.X-8, r.Min.Y+r.Dy()/2) // at its end
	tt.Type("d")
	if s != "abcd" {
		t.Fatalf("typed at the end: %q", s)
	}
}

// A RichText of Hebrew words with a lit part keeps the order of the words
func TestRTLRichText(t *testing.T) {
	tt := NewTester(Options{Width: 400, Height: 100}, func(u *Ctx) {
		u.RichText(TextPart{Text: "ש"}, TextPart{Text: "מירה כל"})
	})
	defer tt.Close()
	tt.Render()
	var v *richView
	for i := range tt.Ctx.shown.nodes {
		if n := &tt.Ctx.shown.nodes[i]; n.kind == kRich {
			v = n.ext.(*richView)
		}
	}
	// the first word ש+מירה is on the right of כל
	x := map[string]int{}
	for _, f := range v.frags {
		x[strings.TrimSpace(f.s)] = f.x
	}
	if !(x["ש"] > x["כל"] && x["מירה"] > x["כל"]) {
		t.Fatalf("the pieces: %+v", v.frags)
	}
}

// Invalid: shown once the field was left, or by FocusInvalid; red, with
// the message under it; the reader hears it
func TestInvalid(t *testing.T) {
	var name, mail string
	next := 0
	valid := true
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.FieldLabel("&Name")
		err := ""
		if name == "" {
			err = "Enter a name"
		}
		u.Required().Invalid(err).TextBox("name", &name)
		u.Label("Mail")
		err = ""
		if !strings.Contains(mail, "@") {
			err = "Enter a mail address"
		}
		u.Weight(1).Invalid(err).TextBox("mail", &mail)
		valid = u.AllValid()
		if u.OnEnter().Button("&Next") && !u.FocusInvalid() {
			next++
		}
	})
	defer tt.Close()
	tt.w.Reader = true
	tt.Render()
	if tt.Has("Enter a name") || valid {
		t.Fatalf("shown before the user was there\n%s", tt.Dump())
	}
	tt.Click("name")
	tt.Key(KeyTab, Mods{}) // left empty
	tt.Render()
	if !tt.Has("Enter a name") || tt.Has("Enter a mail address") {
		t.Fatalf("after leaving the name\n%s", tt.Dump())
	}
	if said := tt.Said(); len(said) != 1 || said[0] != "Enter a name" {
		t.Fatalf("said %q", said)
	}
	acc := tt.AccessTree()
	if !strings.Contains(acc, `edit "Name" invalid required help="Enter a name"`) {
		t.Fatalf("the reader's tree\n%s", acc)
	}
	if !strings.Contains(tt.Dump(), `invalid="Enter a name"`) {
		t.Fatal("the dump has no invalid")
	}
	wizShot(t, tt, "invalid")
	tt.Key(KeyEnter, Mods{}) // in the mail: Next, which shows all and goes to the first
	tt.Render()
	if next != 0 || !tt.Has("Enter a mail address") || !strings.Contains(focusedLine(tt), `"name"`) {
		t.Fatalf("FocusInvalid: next %d\n%s", next, tt.Dump())
	}
	tt.Type("Ann")
	tt.Render()
	if tt.Has("Enter a name") {
		t.Fatal("the error stays when it is right")
	}
	tt.Key(KeyTab, Mods{})
	tt.Type("a@b")
	tt.Key(KeyEnter, Mods{})
	if next != 1 || !valid {
		t.Fatalf("all valid: next %d", next)
	}
}

// The red border is drawn around the field
func TestInvalidPaint(t *testing.T) {
	s := ""
	tt := NewTester(Options{Width: 300, Height: 120}, func(u *Ctx) {
		u.Invalid("wrong").TextBox("t", &s)
		u.Button("other")
	})
	defer tt.Close()
	tt.Click("t")
	tt.Click("other")
	img := tt.Render()
	r := wboxOf(t, tt, "t")
	got := img.RGBAAt(r.Min.X+r.Dx()/2, r.Min.Y)
	d := tt.Ctx.theme.Danger
	if absDiff(got.R, d.R) > 40 || absDiff(got.G, d.G) > 40 {
		t.Fatalf("the border is %v, not %v", got, d)
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// Mixed: a checkbox of some; a click turns it on
func TestMixed(t *testing.T) {
	all := false
	tt := NewTester(Options{Width: 300, Height: 100}, func(u *Ctx) {
		u.Mixed(true).Checkbox("All", &all)
	})
	defer tt.Close()
	tt.w.Reader = true
	tt.Render()
	if !strings.Contains(tt.AccessTree(), `checkbox "All" mixed`) || !strings.Contains(tt.Dump(), "mixed") {
		t.Fatalf("not mixed\n%s", tt.AccessTree())
	}
	tt.Click("All")
	if !all {
		t.Fatal("a click on a mixed one did not turn it on")
	}
}

// Mnemonics: Alt and the letter press the button, check the checkbox,
// focus the field after a FieldLabel; "&&" is an "&"
func TestMnemonics(t *testing.T) {
	saved, on := 0, false
	var a, b string
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		if u.Button("&Save") {
			saved++
		}
		u.Checkbox("&Loud", &on)
		u.Button("Salt && &Pepper")
		u.FieldLabel("&Name")
		u.TextBox("a", &a)
		u.FieldLabel("&Mail")
		u.TextBox("b", &b)
	})
	defer tt.Close()
	tt.Render()
	if !tt.Has("Salt & Pepper") || !tt.Has("Save") {
		t.Fatalf("the texts\n%s", tt.Dump())
	}
	tt.Key(KeyS, Mods{Alt: true})
	tt.Key(KeyL, Mods{Alt: true})
	if saved != 1 || !on {
		t.Fatalf("saved %d on %v", saved, on)
	}
	tt.Key(KeyM, Mods{Alt: true})
	if !strings.Contains(focusedLine(tt), `"b"`) {
		t.Fatalf("Alt+M: %q", focusedLine(tt))
	}
	if runtime.GOOS != "darwin" { // there Option with a letter types in a field
		tt.Key(KeyN, Mods{Alt: true})
		if !strings.Contains(focusedLine(tt), `"a"`) {
			t.Fatalf("Alt+N: %q", focusedLine(tt))
		}
	}
	// the underline shows while Alt is held
	n := tt.Ctx.shown.find(boxID(tt, "&Save"))
	if n.mnem != 0 || n.mkey != KeyS {
		t.Fatalf("the mnemonic %d %v", n.mnem, n.mkey)
	}
	if txt, at, k := widgetMnemonic("R&&D &ok & more"); txt != "R&D ok & more" || at != 4 || k != KeyO {
		t.Fatalf("%q %d %v", txt, at, k)
	}
	if txt, at, _ := widgetMnemonic("&Далее"); txt != "Далее" || at != -1 {
		t.Fatalf("%q %d", txt, at)
	}
}

func boxID(tt *Tester, key string) uint64 {
	for i := range tt.Ctx.shown.nodes {
		if n := &tt.Ctx.shown.nodes[i]; n.key == key {
			return n.id
		}
	}
	return 0
}

// OnEnter and OnEscape: the keys no widget took; Enter on a checkbox too
func TestDefaultButtons(t *testing.T) {
	ok, cancel := 0, 0
	on := false
	s := ""
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		u.TextBox("t", &s)
		u.Checkbox("Check", &on)
		if u.OnEscape().Button("Cancel") {
			cancel++
		}
		if u.OnEnter().Button("OK") {
			ok++
		}
	})
	defer tt.Close()
	tt.Click("t")
	tt.Key(KeyEnter, Mods{})
	tt.Key(KeyEsc, Mods{})
	if ok != 1 || cancel != 1 {
		t.Fatalf("ok %d cancel %d", ok, cancel)
	}
	tt.Click("Check")
	on = false
	tt.Key(KeyEnter, Mods{})
	if ok != 2 || on {
		t.Fatalf("Enter on a checkbox: ok %d on %v", ok, on)
	}
	tt.Key(KeySpace, Mods{})
	if !on {
		t.Fatal("Space on the checkbox")
	}
	tt.Click("Cancel") // the focused button takes Enter itself
	tt.Key(KeyEnter, Mods{})
	if cancel != 3 || ok != 2 {
		t.Fatalf("Enter on Cancel: ok %d cancel %d", ok, cancel)
	}
}

// Steps: back by a click, not beyond what was reached; the keys; the reader
func TestSteps(t *testing.T) {
	cur := 0
	names := []string{"One", "Two", "Three", "Four"}
	tt := NewTester(Options{Width: 500, Height: 120}, func(u *Ctx) {
		u.AccessName("Steps").Steps("steps", &cur, names)
	})
	defer tt.Close()
	tt.w.Reader = true
	cur = 2
	rerun(tt)
	if tt.Click("Four"); cur != 2 {
		t.Fatal("a step not reached was taken")
	}
	if tt.Click("One"); cur != 0 {
		t.Fatalf("a step done: %d", cur)
	}
	if tt.Click("Three"); cur != 2 {
		t.Fatalf("a step reached: %d", cur)
	}
	tt.Click("Two")
	tt.Key(KeyRight, Mods{})
	tt.Key(KeyRight, Mods{})
	if cur != 2 {
		t.Fatalf("Right beyond: %d", cur)
	}
	tt.Key(KeyHome, Mods{})
	if cur != 0 {
		t.Fatalf("Home: %d", cur)
	}
	tt.Key(KeyEnd, Mods{})
	acc := tt.AccessTree()
	for _, want := range []string{`tablist "Steps"`, `tab "One" 1/4 help="done"`, `tab "Three" selected 3/4 focused help="current step"`, `tab "Four" 4/4 disabled`} {
		if !strings.Contains(acc, want) {
			t.Fatalf("no %s in\n%s", want, acc)
		}
	}
	wizShot(t, tt, "steps")
}

// KeyBox takes a shortcut; Backspace clears; Tab goes on
func TestKeyBox(t *testing.T) {
	var k Key
	var m Mods
	s := ""
	tt := NewTester(Options{Width: 300, Height: 120}, func(u *Ctx) {
		u.Placeholder("Press").KeyBox("key", &k, &m)
		u.TextBox("next", &s)
	})
	defer tt.Close()
	tt.Click("key")
	tt.Key(KeyK, Mods{Ctrl: true, Shift: true})
	tt.Render()
	if k != KeyK || !m.Ctrl || !m.Shift || !tt.Has("Ctrl+Shift+K") {
		t.Fatalf("%v %v\n%s", k, m, tt.Dump())
	}
	tt.Key(KeyBackspace, Mods{})
	if k != 0 {
		t.Fatal("Backspace did not clear")
	}
	tt.Key(KeyTab, Mods{})
	if !strings.Contains(focusedLine(tt), `"next"`) || k != 0 {
		t.Fatalf("Tab: %q", focusedLine(tt))
	}
	if ShortcutText(KeyLeft, Mods{Alt: true}) != "Alt+Left" {
		t.Fatal(ShortcutText(KeyLeft, Mods{Alt: true}))
	}
}

// AccessName, AccessDescription; a label's star is not read; a
// placeholder names a field only without a label; an IconToggle off
func TestAccessNames(t *testing.T) {
	var a, b string
	var v = 3.0
	on := false
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Label("Mail *")
		u.Placeholder("name@example.com").TextBox("mail", &a)
		u.Placeholder("Search").TextBox("search", &b)
		u.AccessName("Save every").AccessDescription("In minutes").Number("every", &v, 1, 60, 1)
		u.IconToggle(IconEye, "Show", on)
	})
	defer tt.Close()
	tt.w.Reader = true
	tt.Render()
	acc := tt.AccessTree()
	for _, want := range []string{`edit "Mail"`, `edit "Search"`, `edit "Save every" value="3" help="In minutes"`, `button "Show" unchecked`} {
		if !strings.Contains(acc, want) {
			t.Fatalf("no %s in\n%s", want, acc)
		}
	}
}

func TestAnnounce(t *testing.T) {
	tt := NewTester(Options{Width: 200, Height: 100}, func(u *Ctx) {
		if u.Button("Go") {
			u.Announce("Done")
		}
	})
	defer tt.Close()
	tt.w.Reader = true
	tt.Click("Go")
	if said := tt.Said(); len(said) != 1 || said[0] != "Done" {
		t.Fatalf("%q", said)
	}
	found := false
	for _, e := range tt.w.AccessEvents {
		found = found || e.Event == platform.AccessSaid && e.Text == "Done"
	}
	if !found {
		t.Fatal("the reader was not told")
	}
}

func TestPasswordStrength(t *testing.T) {
	for _, c := range []struct {
		pw     string
		lo, hi int
	}{
		{"", 0, 0}, {"abc", 0, 0}, {"password1", 0, 1}, {"12345678", 0, 1}, {"aaaaaaaaaaaa", 0, 1},
		{"tulip7Bay", 2, 3}, {"Correct horse battery 9", 4, 4}, {"x9!Qm#2vLp@8", 4, 4},
	} {
		if s := PasswordStrength(c.pw); s < c.lo || s > c.hi {
			t.Errorf("%q: %d, not %d..%d", c.pw, s, c.lo, c.hi)
		}
	}
}

// Size gives a field in a column its width; Align(AlignFill) still fills
func TestSizeInColumn(t *testing.T) {
	var a, b string
	tt := NewTester(Options{Width: 400, Height: 100}, func(u *Ctx) {
		u.Size(120, 0).TextBox("a", &a)
		u.Size(120, 0).Align(AlignFill).TextBox("b", &b)
	})
	defer tt.Close()
	tt.Render()
	if w := wboxOf(t, tt, "a").Dx(); w != 120 {
		t.Fatalf("Size(120, 0): %d", w)
	}
	if w := wboxOf(t, tt, "b").Dx(); w != 380 {
		t.Fatalf("with AlignFill: %d", w)
	}
}
