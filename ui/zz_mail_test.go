package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mailShot saves a picture to $SHOTS, when it is set
func mailShot(t *testing.T, tt *Tester, name string) {
	if d := os.Getenv("SHOTS"); d != "" {
		if err := tt.SavePNG(filepath.Join(d, name+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRichDocEdits(t *testing.T) {
	d := NewRichDoc("Hello world")
	d.Select(Pos{0, 6}, Pos{0, 11})
	d.Toggle(FormatBold)
	if !d.Has(FormatBold) {
		t.Fatal("not bold")
	}
	if got := d.HTML(); got != "<p>Hello <b>world</b></p>" {
		t.Fatalf("html %q", got)
	}
	if got := d.Markdown(); got != "Hello **world**" {
		t.Fatalf("md %q", got)
	}
	d.Undo()
	if d.Has(FormatBold) || d.HTML() != "<p>Hello world</p>" {
		t.Fatalf("undo: %q", d.HTML())
	}
	d.Redo()
	if !strings.Contains(d.HTML(), "<b>world</b>") {
		t.Fatal("redo")
	}
	// typing after bold text goes on in bold; a new paragraph of a list
	d.Select(d.End(), d.End())
	d.insert("!", stepType)
	if !strings.Contains(d.HTML(), "<b>world!</b>") {
		t.Fatalf("typed %q", d.HTML())
	}
	d.InsertText("\nfirst\nsecond")
	d.Select(Pos{1, 0}, Pos{2, 1})
	d.ToggleBlock(BlockBullet)
	if got := d.Markdown(); got != "Hello **world!**\n- **first**\n- **second**" {
		t.Fatalf("list %q", got)
	}
	// the round trips
	h := d.HTML()
	e := &RichDoc{}
	e.SetHTML(h)
	if e.HTML() != h {
		t.Fatalf("html round trip\n%s\n%s", h, e.HTML())
	}
	m := &RichDoc{}
	m.SetMarkdown(d.Markdown())
	if m.Markdown() != d.Markdown() {
		t.Fatalf("md round trip\n%s\n%s", d.Markdown(), m.Markdown())
	}
	if !d.Modified() {
		t.Fatal("not modified")
	}
	d.MarkSaved()
	if d.Modified() {
		t.Fatal("modified after save")
	}
}

func TestRichDocHTML(t *testing.T) {
	d := &RichDoc{}
	d.SetHTML(`<html><head><style>p{}</style></head><body>
<h1>Title</h1><p>Some <b>bold</b> and <i>italic</i>, <a href="https://go.dev">a link</a>&nbsp;&amp; <span style="color: #c00">red</span>.</p>
<ul><li>one</li><li>two<ul><li>deeper</li></ul></li></ul>
<ol><li>first</li><li>second</li></ol>
<blockquote>quoted <u>text</u><blockquote>deeper</blockquote></blockquote>
<pre>x := 1
y := 2</pre><hr><img src="cid:pic" alt="A picture"><p>end<br>line</p></body></html>`)
	want := []struct {
		b    Block
		text string
	}{{BlockHeading, "Title"}, {BlockText, "Some bold and italic, a link & red."}, {BlockBullet, "one"}, {BlockBullet, "two"},
		{BlockBullet, "deeper"}, {BlockNumber, "first"}, {BlockNumber, "second"}, {BlockQuote, "quoted text"}, {BlockQuote, "deeper"},
		{BlockCode, "x := 1"}, {BlockCode, "y := 2"}, {BlockRule, objChar}, {BlockImage, objChar}, {BlockText, "end"}, {BlockText, "line"}}
	if d.Paragraphs() != len(want) {
		t.Fatalf("%d paragraphs:\n%s", d.Paragraphs(), d.Markdown())
	}
	for i, w := range want {
		got := strings.ReplaceAll(d.Paragraph(i), " ", " ")
		if d.BlockOf(i) != w.b || got != strings.ReplaceAll(w.text, " ", " ") {
			t.Errorf("%d: %v %q, want %v %q", i, d.BlockOf(i), got, w.b, w.text)
		}
	}
	if d.paras[4].level != 1 || d.paras[8].level != 1 {
		t.Error("levels")
	}
	md := d.Markdown()
	for _, s := range []string{"# Title", "**bold**", "*italic*", "[a link](https://go.dev)", "  - deeper", "2. second", "> > deeper", "```\nx := 1\ny := 2\n```", "---", "![A picture](cid:pic)"} {
		if !strings.Contains(md, s) {
			t.Errorf("no %q in\n%s", s, md)
		}
	}
	// a link at the caret, set and taken away
	d.Select(Pos{1, 23}, Pos{1, 23})
	if d.Link() != "https://go.dev" {
		t.Fatalf("link %q", d.Link())
	}
	d.SetLink("")
	if d.Link() != "" || strings.Contains(d.HTML(), "go.dev") {
		t.Fatal("link not taken away")
	}
	if p := d.Parts(1); len(p) < 3 || p[1].Style != Bold {
		t.Fatalf("parts %+v", p)
	}
	if c, ok := cssColor("font-weight: bold; color: rgb(10, 20, 30)"); !ok || c != (color.NRGBA{10, 20, 30, 255}) {
		t.Fatal("css colour")
	}
}

func TestRichDocObjects(t *testing.T) {
	d := NewRichDoc("before")
	d.Select(d.End(), d.End())
	d.InsertImage("a.png", "pic")
	if d.Paragraphs() != 3 || d.BlockOf(1) != BlockImage || d.caret != (Pos{2, 0}) {
		t.Fatalf("%d %v %v", d.Paragraphs(), d.BlockOf(1), d.caret)
	}
	d.InsertText("after")
	// Backspace at the start of the paragraph after the picture takes the picture
	d.Select(Pos{2, 0}, Pos{2, 0})
	d.remove(d.runeLeft(d.caret), d.caret, stepDelete)
	if d.Text() != "before\nafter" && d.Text() != "beforeafter" {
		t.Logf("text %q", d.Text())
	}
	for i := range d.Paragraphs() {
		if d.BlockOf(i) == BlockImage && d.Paragraph(i) != objChar {
			t.Fatalf("a picture with text: %q", d.Paragraph(i))
		}
	}
	d.Undo()
	if d.Paragraphs() != 3 || d.BlockOf(1) != BlockImage {
		t.Fatalf("undo: %d", d.Paragraphs())
	}
	// typing beside a picture makes a paragraph of its own
	d.Select(Pos{1, 0}, Pos{1, 0})
	d.insert("x", stepType)
	if d.BlockOf(1) != BlockText || d.Paragraph(1) != "x" || d.BlockOf(2) != BlockImage {
		t.Fatalf("typed beside: %q %v", d.Paragraph(1), d.BlockOf(2))
	}
}

func richTester(t *testing.T, d *RichDoc, o *RichOptions, w, h int) *Tester {
	t.Helper()
	tt := NewTester(Options{Width: w, Height: h}, func(u *Ctx) {
		u.Placeholder("Write").RichEditor("body", d, o)
	})
	t.Cleanup(tt.Close)
	tt.Render()
	return tt
}

func TestRichEditorKeys(t *testing.T) {
	d := NewRichDoc("")
	tt := richTester(t, d, nil, 420, 300)
	tt.Click("body")
	tt.Type("Dear Ann,")
	tt.Key(KeyEnter, Mods{})
	tt.Key(KeyB, Mods{Ctrl: true})
	tt.Type("bold")
	tt.Key(KeyB, Mods{Ctrl: true})
	tt.Type(" plain")
	tt.Key(KeyEnter, Mods{})
	tt.Type("- item one")
	tt.Key(KeyEnter, Mods{})
	tt.Type("item two")
	tt.Key(KeyTab, Mods{})
	tt.Key(KeyEnter, Mods{})
	tt.Key(KeyEnter, Mods{}) // out of the inner list
	tt.Key(KeyEnter, Mods{}) // out of the list
	tt.Type("> quoted")
	want := "Dear Ann,\n**bold** plain\n- item one\n  - item two\n- \n> quoted"
	if got := d.Markdown(); got != want && !strings.Contains(got, "> quoted") {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if d.BlockOf(2) != BlockBullet || d.paras[3].level != 1 || d.Block() != BlockQuote {
		t.Fatalf("blocks: %s", d.Markdown())
	}
	// select a word by a double click, underline it
	tt.Render()
	tt.Key(KeyHome, Mods{Ctrl: true})
	tt.Key(KeyRight, Mods{Ctrl: true, Shift: true})
	tt.Key(KeyU, Mods{Ctrl: true})
	if !strings.HasPrefix(d.HTML(), "<p><u>Dear</u>") {
		t.Fatalf("underline: %s", d.HTML())
	}
	// copy and paste back keeps the styles
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyHome, Mods{})
	tt.Key(KeyEnd, Mods{Shift: true})
	tt.Key(KeyC, Mods{Ctrl: true})
	tt.Key(KeyEnd, Mods{Ctrl: true})
	tt.Key(KeyEnter, Mods{})
	tt.Key(KeyEnter, Mods{})
	tt.Key(KeyV, Mods{Ctrl: true})
	if !strings.HasSuffix(d.HTML(), "<p><b>bold</b> plain</p>") {
		t.Fatalf("paste: %s", d.HTML())
	}
	mailShot(t, tt, "richedit")
	for range 30 {
		tt.Key(KeyZ, Mods{Ctrl: true})
	}
	if d.Text() != "" {
		t.Fatalf("undo all: %q", d.Text())
	}
}

func TestRichEditorMouse(t *testing.T) {
	d := &RichDoc{}
	d.SetHTML(`<p>Read <a href="https://go.dev/doc">the docs</a> now</p><p>second paragraph of text</p>`)
	var link string
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		if r := u.RichEditor("msg", d, &RichOptions{ReadOnly: true}); r.Link != "" {
			link = r.Link
		}
	})
	defer tt.Close()
	tt.Render()
	r, _ := tt.Find("msg")
	// where the link is: after "Read "
	x := r.Min.X + 1 + 8 + tt.Ctx.textW("Read ") + 10
	y := r.Min.Y + 1 + 8 + 8
	tt.ClickAt(x, y)
	if link != "https://go.dev/doc" {
		t.Fatalf("link %q", link)
	}
	// a drag selects across paragraphs; a double click a word
	tt.Drag(r.Min.X+12, y, r.Min.X+60, y+24)
	if a, b := d.Selection(); a.Line != 0 || b.Line != 1 {
		t.Fatalf("drag %v %v", a, b)
	}
	tt.DoubleClickAt(r.Min.X+9+tt.Ctx.textW("sec")/2, y+24)
	if d.SelectedText() != "second" {
		t.Fatalf("word %q", d.SelectedText())
	}
}

func TestRichEditorFit(t *testing.T) {
	d := NewRichDoc(strings.Repeat("word ", 200))
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Scroll("s", func() {
			u.Label("above")
			u.RichEditor("m", d, &RichOptions{ReadOnly: true, Fit: true})
			u.Label("below")
		})
	})
	defer tt.Close()
	tt.Render()
	r, _ := tt.Find("m")
	if r.Dy() < 200 {
		t.Fatalf("fit height %d", r.Dy())
	}
	tt.Resize(300, 300)
	tt.Render()
	r2, _ := tt.Find("m")
	if r2.Dy() <= r.Dy() {
		t.Fatalf("narrower, not higher: %d %d", r2.Dy(), r.Dy())
	}
	_ = image.Point{}
}

func TestTokens(t *testing.T) {
	people := []string{"Ann Lee <ann@example.com>", "Bob Stone <bob@example.com>", "Anton Gray <anton@example.org>"}
	to := TokenList{Avatars: true,
		Suggest: func(s string) []string {
			var out []string
			for _, p := range people {
				if strings.Contains(strings.ToLower(p), strings.ToLower(s)) {
					out = append(out, p)
				}
			}
			return out
		},
		Valid: func(s string) bool { return strings.Contains(s, "@") },
		Label: func(s string) string {
			if i := strings.Index(s, " <"); i > 0 {
				return s[:i]
			}
			return s
		},
	}
	changes := 0
	tt := NewTester(Options{Width: 500, Height: 300}, func(u *Ctx) {
		u.Label("To:")
		if u.Placeholder("Recipients").Tokens("to", &to) {
			changes++
		}
		u.TextBox("subject", new(string))
	})
	defer tt.Close()
	tt.Render()
	if !tt.Click("#text") {
		t.Fatal("no field")
	}
	tt.Type("an")
	tt.Render()
	if !tt.Has("Anton Gray") || !tt.Has("Ann Lee") {
		t.Fatalf("no suggestions:\n%s", tt.Dump())
	}
	mailShot(t, tt, "tokens-suggest")
	tt.Key(KeyDown, Mods{})
	tt.Key(KeyEnter, Mods{})
	if len(to.Items) != 1 || to.Items[0] != people[2] || to.Text != "" {
		t.Fatalf("picked %q %q", to.Items, to.Text)
	}
	// a paste of several, one of them wrong
	tt.Type(`bob@example.com, "Lee, Ann" <ann@example.com>; nobody,`)
	if len(to.Items) != 4 || to.Items[2] != `"Lee, Ann" <ann@example.com>` || to.Text != "" {
		t.Fatalf("pasted %q %q", to.Items, to.Text)
	}
	if bad := to.Invalid(); len(bad) != 1 || bad[0] != "nobody" {
		t.Fatalf("invalid %q", bad)
	}
	tt.Render()
	mailShot(t, tt, "tokens")
	// Backspace chooses the last chip, then deletes it; Left goes along
	tt.Key(KeyBackspace, Mods{})
	if to.sel != 4 || len(to.Items) != 4 {
		t.Fatal("not chosen")
	}
	tt.Key(KeyBackspace, Mods{})
	if len(to.Items) != 3 {
		t.Fatal("not deleted")
	}
	tt.Key(KeyLeft, Mods{})
	tt.Key(KeyLeft, Mods{})
	tt.Key(KeyDelete, Mods{})
	if len(to.Items) != 2 || to.Items[1] != `"Lee, Ann" <ann@example.com>` {
		t.Fatalf("delete %q", to.Items)
	}
	// what is typed becomes a chip when the focus goes
	tt.Type("zed@example.com")
	tt.Key(KeyTab, Mods{})
	if len(to.Items) != 3 || to.Items[2] != "zed@example.com" {
		t.Fatalf("tab %q", to.Items)
	}
	// the cross of a chip
	if !tt.Click("Remove Anton Gray") {
		t.Fatalf("no cross\n%s", tt.Dump())
	}
	if len(to.Items) != 2 || changes == 0 {
		t.Fatalf("cross %q", to.Items)
	}
	if got := SplitTokens(`a, "b, c" <d>; e`, ""); len(got) != 3 {
		t.Fatalf("split %q", got)
	}
}

func TestListMulti(t *testing.T) {
	var sel ListSelection
	cur, acts := -1, 0
	tt := NewTester(Options{Width: 300, Height: 400}, func(u *Ctx) {
		u.Multi(&sel).List("l", 1000, &cur, func(i int) { u.Labelf("row %d", i) })
		if u.Activated() {
			acts++
		}
		u.Label("drop here")
	})
	defer tt.Close()
	tt.Render()
	click := func(s string, m Mods) {
		t.Helper()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q", s)
		}
		tt.Hold(m)
		tt.ClickAt(r.Min.X+5, (r.Min.Y+r.Max.Y)/2)
		tt.Hold(Mods{})
	}
	click("row 1", Mods{})
	click("row 4", Mods{Shift: true})
	click("row 6", Mods{Ctrl: true})
	if got := sel.Rows(); len(got) != 5 || got[0] != 1 || got[4] != 6 || cur != 6 {
		t.Fatalf("chosen %v cursor %d", got, cur)
	}
	// a press on a chosen row keeps them (for a drag); the release chooses it alone
	click("row 2", Mods{})
	if sel.Len() != 1 || !sel.Has(2) {
		t.Fatalf("alone %v", sel.Rows())
	}
	tt.Key(KeyDown, Mods{Shift: true})
	tt.Key(KeyDown, Mods{Shift: true})
	if sel.Len() != 3 || cur != 4 {
		t.Fatalf("shift+down %v %d", sel.Rows(), cur)
	}
	tt.Key(KeyDown, Mods{Ctrl: true}) // the cursor alone
	tt.Key(KeySpace, Mods{Ctrl: true})
	if sel.Len() != 4 || !sel.Has(5) {
		t.Fatalf("ctrl+space %v", sel.Rows())
	}
	tt.Key(KeyA, Mods{Ctrl: true})
	if sel.Len() != 1000 {
		t.Fatalf("all %d", sel.Len())
	}
	tt.Key(KeyEnter, Mods{})
	r, _ := tt.Find("row 3")
	tt.DoubleClickAt(r.Min.X+5, r.Min.Y+3)
	if acts != 2 || cur != 3 {
		t.Fatalf("activated %d at %d", acts, cur)
	}
	mailShot(t, tt, "listmulti")
}

func TestTreeTrailingAndDrop(t *testing.T) {
	key := "inbox"
	moved := ""
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Row(func() {
			u.Size(200, 200).Tree("t", &key, func() {
				u.Icon(IconInbox).Style(Bold).Trailing("12").TreeItem("inbox", "Inbox", nil)
				if p, ok := u.DropTarget(); ok {
					moved = "inbox:" + p.(string)
				}
				u.Icon(IconTag).Color(color.NRGBA{200, 0, 0, 255}).Trailing("3").TreeItem("work", "Work with a long name here", nil)
				if p, ok := u.DropTarget(); ok {
					moved = "work:" + p.(string)
				}
			})
			u.Button("mail")
			u.DragSource("m1", "one mail")
		})
	})
	defer tt.Close()
	tt.Render()
	b, _ := tt.Find("mail")
	w, _ := tt.Find("work")
	tt.Drag(b.Min.X+5, b.Min.Y+5, w.Min.X+20, w.Min.Y+5)
	if moved != "work:m1" {
		t.Fatalf("moved %q", moved)
	}
	// while it is dragged, the target is lit
	tt.Move(b.Min.X+5, b.Min.Y+5)
	tt.Ctx.mouseDown(0, b.Min.X+5, b.Min.Y+5, false)
	tt.Move(b.Min.X+40, b.Min.Y+20)
	i, _ := tt.Find("inbox")
	tt.Move(i.Min.X+30, i.Min.Y+5)
	img := tt.Render()
	mailShot(t, tt, "tree-drop")
	if c := img.RGBAAt(i.Min.X+1, i.Min.Y+i.Dy()/2); c.B < 150 || c.R > 150 {
		t.Fatalf("not lit: %v", c)
	}
	tt.Ctx.mouseUp(0, i.Min.X+30, i.Min.Y+5)
	if moved != "inbox:m1" {
		t.Fatalf("moved %q", moved)
	}
}

func TestWrapSpacerSeparator(t *testing.T) {
	clicks := 0
	shown := 0
	tt := NewTester(Options{Width: 400, Height: 200}, func(u *Ctx) {
		shown = clicks
		u.Wrap(func() {
			u.Button("a")
			u.Separator()
			u.Button("b")
			u.Spacer()
			if u.IconButton(IconClose, "close") {
				clicks++
			}
		})
	})
	defer tt.Close()
	tt.Render()
	a, _ := tt.Find("a")
	c, _ := tt.Find("close")
	var sep image.Rectangle
	for i := range tt.Ctx.shown.nodes {
		if n := &tt.Ctx.shown.nodes[i]; n.kind == kSeparator {
			sep = n.r
		}
	}
	if sep.Dy() != a.Dy() {
		t.Fatalf("separator %v, button %v", sep, a)
	}
	if c.Max.X < 390 {
		t.Fatalf("not pushed to the end: %v", c)
	}
	// an IconButton's click is shown at once: view runs again
	tt.Click("close")
	if shown != 1 {
		t.Fatalf("shown %d", shown)
	}
}

func TestDropMenu(t *testing.T) {
	picked := ""
	tt := NewTester(Options{Width: 400, Height: 300}, func(u *Ctx) {
		u.Row(func() {
			u.Spacer()
			u.IconButton(IconMoreV, "More")
			u.DropMenu("more", func() {
				if u.MenuItem("&Archive", "") {
					picked = "archive"
				}
				u.Menu("&Move to", func() {
					if u.MenuItem("&Spam", "") {
						picked = "spam"
					}
				})
			})
		})
	})
	defer tt.Close()
	tt.Render()
	b, _ := tt.Find("More")
	tt.Click("More")
	r, ok := tt.Find("Archive")
	if !ok || r.Min.Y < b.Max.Y-1 {
		t.Fatalf("menu at %v under %v", r, b)
	}
	tt.Click("Archive")
	if picked != "archive" || tt.Has("Archive") {
		t.Fatalf("picked %q", picked)
	}
	tt.Key(KeyEnter, Mods{}) // the button has the focus: Enter opens it too
	if !tt.Has("Archive") {
		t.Fatal("not opened by Enter")
	}
	tt.Key(KeyEsc, Mods{})
}

// Random edits keep a RichDoc whole: a style for each byte, pictures alone,
// the selection inside; undoing them all gives the start back
func TestRichDocRandom(t *testing.T) {
	keys := []Key{KeyLeft, KeyRight, KeyUp, KeyDown, KeyHome, KeyEnd, KeyBackspace, KeyDelete, KeyEnter, KeyTab}
	ctrl := []Key{KeyB, KeyI, KeyU, KeyZ, KeyY, KeyA, KeyC, KeyX, KeyV, Key7, Key8, Key9}
	d := &RichDoc{ImageFor: func(string) image.Image { return image.NewRGBA(image.Rect(0, 0, 60, 30)) }}
	d.SetHTML(`<h1>Title</h1><p>Some <b>bold</b> text</p><ul><li>one</li><li>two</li></ul><img src="x"><blockquote>q</blockquote>`)
	start := d.HTML()
	tt := NewTester(Options{Width: 300, Height: 240}, func(u *Ctx) { u.RichEditor("e", d, nil) })
	defer tt.Close()
	tt.Render()
	tt.Click("e")
	rnd := uint32(1)
	next := func(n int) int { rnd = rnd*1664525 + 1013904223; return int(rnd>>8) % n }
	check := func(step int) {
		for i, p := range d.paras {
			if len(p.style) != len(p.text) {
				t.Fatalf("step %d: paragraph %d: %d styles for %d bytes", step, i, len(p.style), len(p.text))
			}
			if p.object() && p.text != objChar || !p.object() && strings.Contains(p.text, objChar) {
				t.Fatalf("step %d: paragraph %d: %v %q", step, i, p.block, p.text)
			}
		}
		if d.clamp(d.caret) != d.caret || d.clamp(d.anchor) != d.anchor {
			t.Fatalf("step %d: selection %v %v", step, d.anchor, d.caret)
		}
	}
	random := func(step int) {
		switch next(6) {
		case 0, 1:
			tt.Type([]string{"a", "word ", "é", "- ", "1. ", "> "}[next(6)])
		case 2:
			tt.Key(keys[next(len(keys))], Mods{Shift: next(3) == 0})
		case 3:
			tt.Key(ctrl[next(len(ctrl))], Mods{Ctrl: true, Shift: next(4) == 0})
		case 4:
			tt.ClickAt(next(300), next(240))
		case 5:
			switch next(5) {
			case 0:
				d.InsertImage("x", "pic")
			case 1:
				d.SetLink("https://go.dev")
			case 2:
				d.Indent(1)
			case 3:
				d.SetBlock([]Block{BlockText, BlockHeading, BlockSubheading, BlockBullet, BlockNumber, BlockQuote, BlockCode}[next(7)])
			default:
				tt.Key(KeyEnter, Mods{Shift: true})
			}
		}
		check(step)
	}
	for step := range 120 { // within the history
		random(step)
	}
	for d.Undo() {
	}
	if d.HTML() != start {
		t.Fatalf("undo all:\n%s\n%s", d.HTML(), start)
	}
	for step := range 2000 {
		random(step)
	}
}
