package mail

import (
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

// composer is a mail being written: in the reading pane or in a window of
// its own
type composer struct {
	a             *app
	to, cc, bcc   ui.TokenList
	showCc        bool
	subject       string
	body          *ui.RichDoc
	attach        []attachment
	draft         *message // its place in Drafts, once saved
	edited        time.Time
	dirty         bool
	savedAt       time.Time
	linkOpen      bool
	link          string
	window        *ui.Ctx // when it was popped out
	closed        bool
	discardAsk    bool
	errText       string
	focusTo       bool
	focusBody     bool
	lastSubject   string
	lastBodyState int
}

// validAddr tells whether a token is an address: "Name <a@b.c>" or "a@b.c"
func validAddr(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && strings.Contains(a.Address, ".")
}

// nameOf is what the chip of an address shows
func nameOf(s string) string {
	if a, err := mail.ParseAddress(s); err == nil {
		if a.Name != "" {
			return a.Name
		}
		return a.Address
	}
	return s
}

func (a *app) newComposer() *composer {
	c := &composer{a: a, body: ui.NewRichDoc("")}
	for _, t := range []*ui.TokenList{&c.to, &c.cc, &c.bcc} {
		t.Avatars = true
		t.Valid = validAddr
		t.Label = nameOf
		t.Suggest = a.suggest
	}
	c.body.ImageFor = chartImage
	return c
}

// suggest are the contacts that match what is typed
func (a *app) suggest(s string) []string {
	s = strings.ToLower(s)
	var first, more []string
	for _, c := range a.contacts {
		low := strings.ToLower(c.String())
		switch {
		case strings.HasPrefix(strings.ToLower(c.name), s) || strings.HasPrefix(c.addr, s):
			first = append(first, c.String())
		case strings.Contains(low, s):
			more = append(more, c.String())
		}
	}
	return append(first, more...)
}

// compose opens a new mail, an answer or a forward
func (a *app) compose(kind string, orig *message) *composer {
	c := a.newComposer()
	c.focusTo = true
	if orig != nil {
		doc := a.docOf(orig)
		switch kind {
		case "reply", "all":
			c.to.Items = []string{orig.from.String()}
			if orig.from.addr == "you@example.com" && len(orig.to) > 0 {
				c.to.Items = slices.Clone(orig.to)
			}
			if kind == "all" {
				for _, x := range append(slices.Clone(orig.to), orig.cc...) {
					if x != me && !slices.Contains(c.to.Items, x) {
						c.cc.Items = append(c.cc.Items, x)
					}
				}
				c.showCc = len(c.cc.Items) > 0
			}
			c.subject = "Re: " + strings.TrimPrefix(orig.subject, "Re: ")
			c.body.Append(ui.BlockText)
			c.body.Append(ui.BlockText, ui.TextPart{Text: fmt.Sprintf("On %s, %s wrote:", orig.date.Format("Mon 2 Jan 2006 at 15:04"), orig.from.name)})
			c.body.AppendDoc(doc, true)
			c.focusTo, c.focusBody = false, true
		case "forward":
			c.subject = "Fwd: " + orig.subject
			c.body.Append(ui.BlockText)
			c.body.Append(ui.BlockText, ui.TextPart{Text: "---------- Forwarded message ----------", Style: ui.Bold})
			c.body.Append(ui.BlockText, ui.TextPart{Text: "From: " + orig.from.String()})
			c.body.Append(ui.BlockText, ui.TextPart{Text: "Date: " + orig.date.Format("Mon 2 Jan 2006 at 15:04")})
			c.body.Append(ui.BlockText, ui.TextPart{Text: "Subject: " + orig.subject})
			c.body.Append(ui.BlockText)
			c.body.AppendDoc(doc, false)
			c.attach = slices.Clone(orig.attach)
		}
		c.body.Select(ui.Pos{}, ui.Pos{})
		c.body.MarkSaved()
	}
	c.lastSubject = c.subject
	return c
}

// changed notes an edit: the draft is saved a little later
func (c *composer) changed() {
	c.dirty, c.edited = true, c.a.now()
}

// autosave saves the draft two seconds after the last edit
func (c *composer) autosave(u *ui.Ctx) {
	if !c.dirty {
		return
	}
	left := 2*time.Second - c.a.now().Sub(c.edited)
	if left <= 0 {
		c.saveDraft()
		return
	}
	u.WakeIn(left)
}

// saveDraft keeps the mail in Drafts
func (c *composer) saveDraft() {
	a := c.a
	if c.draft == nil {
		a.nextID++
		c.draft = &message{id: a.nextID, thread: a.nextID, folder: "drafts", from: contact{"You", "you@example.com"}}
		a.add(c.draft)
	}
	d := c.draft
	d.to, d.cc, d.subject, d.date, d.draft = slices.Clone(c.to.Items), slices.Clone(c.cc.Items), c.subject, a.now(), c
	d.body = c.body.HTML()
	d.snippet = firstLine(c.body.Text())
	d.attach = slices.Clone(c.attach)
	c.dirty, c.savedAt = false, a.now()
	c.body.MarkSaved()
	a.ver++
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// send sends the mail: it goes to Sent; false with errText if it cannot
func (c *composer) send() bool {
	a := c.a
	for _, t := range []*ui.TokenList{&c.to, &c.cc, &c.bcc} {
		if strings.TrimSpace(t.Text) != "" {
			for _, s := range ui.SplitTokens(t.Text, "") {
				t.Add(s)
			}
			t.Text = ""
		}
	}
	switch {
	case len(c.to.Items)+len(c.cc.Items)+len(c.bcc.Items) == 0:
		c.errText = "Add at least one recipient"
		return false
	case len(c.to.Invalid())+len(c.cc.Invalid())+len(c.bcc.Invalid()) > 0:
		bad := append(append(c.to.Invalid(), c.cc.Invalid()...), c.bcc.Invalid()...)
		c.errText = fmt.Sprintf("Not an address: %s", strings.Join(bad, ", "))
		return false
	}
	if c.draft != nil {
		a.remove(c.draft)
	}
	a.nextID++
	m := &message{id: a.nextID, thread: a.nextID, folder: "sent", from: contact{"You", "you@example.com"},
		to: slices.Clone(c.to.Items), cc: slices.Clone(c.cc.Items), subject: c.subject, date: a.now(),
		body: c.body.HTML(), snippet: firstLine(c.body.Text()), attach: slices.Clone(c.attach)}
	if m.subject == "" {
		m.subject = "(no subject)"
	}
	a.add(m)
	a.sentCount++
	c.closed = true
	return true
}

// view records the composer: in the pane (inWindow false) or in its window
func (c *composer) view(u *ui.Ctx, inWindow bool) {
	a := c.a
	th := u.Theme()
	u.Spacing(0).Weight(1).Col(func() {
		// the bar: send, attach, the formats
		u.Padding(6).Spacing(4).Wrap(func() {
			if u.Primary().Icon(ui.IconSend).Button("Send") {
				c.trySend(u)
			}
			u.Space(6)
			if u.IconButton(ui.IconAttach, "Attach files") {
				c.pickFiles(u)
			}
			u.Separator()
			c.formatBar(u)
			u.Spacer()
			if !inWindow && u.IconButton(ui.IconUp, "Open in a window") {
				a.popOut(c)
			}
			if u.IconButton(ui.IconTrash, "Discard the draft") {
				c.discardAsk = true
			}
		})
		u.Separator()
		u.Padding(8).Spacing(6).Grid(2, []float64{0, 1}, func() {
			u.Color(th.DimText).Label("To")
			u.Row(func() {
				if u.Weight(1).Placeholder("Recipients").Tokens("to", &c.to) {
					c.changed()
				}
				if c.focusTo {
					u.Focus()
					c.focusTo = false
				}
				if !c.showCc && u.Link("Cc Bcc") {
					c.showCc = true
				}
			})
			if c.showCc {
				u.Color(th.DimText).Label("Cc")
				if u.Tokens("cc", &c.cc) {
					c.changed()
				}
				u.Color(th.DimText).Label("Bcc")
				if u.Tokens("bcc", &c.bcc) {
					c.changed()
				}
			}
			u.Color(th.DimText).Label("Subject")
			if u.TextBox("subject", &c.subject) {
				c.changed()
			}
		})
		if c.errText != "" {
			u.Padding(6).Look(ui.WidgetStyle{Fill: mix(th.Field, th.Danger, 0.12), Radius: -1}).Row(func() {
				u.Color(th.Danger).Size(16, 16).IconLabel(ui.IconWarning)
				u.Weight(1).Color(th.Danger).Label(c.errText)
				if u.IconButton(ui.IconClose, "Hide the error") {
					c.errText = ""
				}
			})
		}
		res := u.Placeholder("Write your message").Look(ui.WidgetStyle{NoBorder: true, Radius: -1}).
			RichEditor("body", c.body, &ui.RichOptions{Padding: 12})
		if c.focusBody {
			u.Focus()
			c.focusBody = false
		}
		if res.Changed {
			c.changed()
		}
		if res.Link != "" {
			if err := openLink(res.Link); err != nil {
				u.Toast("Not opened: " + res.Link)
			}
		}
		if files, ok := u.DroppedHere(); ok {
			c.addFiles(files)
		}
		if len(c.attach) > 0 {
			u.Separator()
			u.Padding(8).Spacing(6).Wrap(func() {
				for i, f := range c.attach {
					u.ID(i, func() {
						u.Look(ui.WidgetStyle{Fill: mix(th.Field, th.Text, 0.06), Radius: 6}).Padding(4).Spacing(6).Row(func() {
							u.Size(16, 16).IconLabel(ui.IconFile)
							u.Label(f.name)
							u.Color(th.DimText).Label(size(f.size))
							if u.Size(20, 20).IconButton(ui.IconClose, "Remove "+f.name) {
								c.attach = slices.Delete(c.attach, i, i+1)
								c.changed()
							}
						})
					})
				}
			})
		}
		u.Separator()
		u.Padding(6).Row(func() {
			switch {
			case c.dirty:
				u.Color(th.DimText).Label("Editing…")
			case !c.savedAt.IsZero():
				u.Color(th.DimText).Label("Draft saved at " + c.savedAt.Format("15:04"))
			}
			u.Spacer()
			u.Color(th.DimText).Labelf("%d words", len(strings.Fields(c.body.Text())))
		})
	})
	if u.Shortcut(ui.KeyEnter, ui.Mods{Ctrl: true}) {
		c.trySend(u)
	}
	if u.Shortcut(ui.KeyK, ui.Mods{Ctrl: true}) {
		c.askLink()
	}
	if u.Prompt("link", "Link", "The address of the link:", &c.link, &c.linkOpen) == ui.DialogAccept {
		if c.link = strings.TrimSpace(c.link); c.link != "" && !strings.Contains(c.link, "://") && !strings.HasPrefix(c.link, "mailto:") {
			c.link = "https://" + c.link
		}
		c.body.SetLink(c.link)
		c.focusBody = true
		c.changed()
	}
	if u.Confirm("discard", "Discard", "Discard this draft?", "Discard", "Cancel", &c.discardAsk) == ui.DialogAccept {
		if c.draft != nil {
			a.remove(c.draft)
		}
		c.closed = true
	}
	c.autosave(u)
}

func (c *composer) askLink() {
	c.link = c.body.Link()
	c.linkOpen = true
}

// formatBar is the buttons of the formats; they show the selection's
func (c *composer) formatBar(u *ui.Ctx) {
	d := c.body
	before := d.Version()
	for _, f := range []struct {
		icon ui.Icon
		tip  string
		f    ui.Format
	}{{ui.IconBold, "Bold (Ctrl+B)", ui.FormatBold}, {ui.IconItalic, "Italic (Ctrl+I)", ui.FormatItalic},
		{ui.IconUnderline, "Underline (Ctrl+U)", ui.FormatUnderline}, {ui.IconStrike, "Strikethrough (Ctrl+Shift+X)", ui.FormatStrike}} {
		if u.IconToggle(f.icon, f.tip, d.Has(f.f)) {
			d.Toggle(f.f)
			c.focusBody = true
		}
	}
	u.Separator()
	for _, b := range []struct {
		icon ui.Icon
		tip  string
		b    ui.Block
	}{{ui.IconList, "Bulleted list (Ctrl+Shift+8)", ui.BlockBullet}, {ui.IconNumbers, "Numbered list (Ctrl+Shift+7)", ui.BlockNumber},
		{ui.IconQuote, "Quote (Ctrl+Shift+9)", ui.BlockQuote}} {
		if u.IconToggle(b.icon, b.tip, d.Block() == b.b) {
			d.ToggleBlock(b.b)
			c.focusBody = true
		}
	}
	if u.IconToggle(ui.IconLink, "Link (Ctrl+K)", d.Link() != "") {
		c.askLink()
	}
	if u.IconButton(ui.IconUndo, "Undo (Ctrl+Z)") {
		d.Undo()
		c.focusBody = true
	}
	if d.Version() != before {
		c.changed()
	}
}

func (c *composer) trySend(u *ui.Ctx) {
	if c.send() {
		c.a.toast(u, "Message sent")
		c.a.u.Wake()
		if c.window != nil {
			c.window.Close()
		}
	}
}

func (c *composer) pickFiles(u *ui.Ctx) {
	u.OpenFile(ui.FileDialog{Title: "Attach files", Multiple: true}, func(paths []string, err error) {
		if err == nil {
			c.addFiles(paths)
		}
	})
}

func (c *composer) addFiles(paths []string) {
	for _, p := range paths {
		f := attachment{name: filepath.Base(p), path: p}
		if st, err := os.Stat(p); err == nil {
			if st.IsDir() {
				continue
			}
			f.size = int(st.Size())
		}
		c.attach = append(c.attach, f)
	}
	c.changed()
}

// popOut moves the composer to a window of its own
func (a *app) popOut(c *composer) {
	if a.comp == c {
		a.comp = nil
	}
	a.windows = append(a.windows, c)
	title := c.subject
	if title == "" {
		title = "New message"
	}
	ui.Post(func() {
		w := ui.Open(ui.Options{Title: title, Width: 720, Height: 620, MinWidth: 420, MinHeight: 360}, func(u *ui.Ctx) {
			c.window = u
			a.applyThemeTo(u)
			u.WindowPadding(0)
			c.view(u, true)
			if c.subject != c.lastSubject {
				c.lastSubject = c.subject
				u.SetTitle(strings.TrimSpace(c.subject + " "))
			}
			if u.CloseRequested() {
				if c.dirty {
					c.saveDraft()
				}
				u.Close()
			}
			if c.closed {
				u.Close()
			}
		})
		go func() {
			<-w.Done()
			ui.Post(func() {
				if !c.closed && c.dirty {
					c.saveDraft()
				}
				a.windows = slices.DeleteFunc(a.windows, func(x *composer) bool { return x == c })
				a.u.Wake()
			})
		}()
	})
}

func size(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d B", n)
}
