package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

type dialogApp struct {
	open, ask, msg, on bool
	name               string
	sel, saved, clicks int
	accepted           int
	long               bool
	secondRuns         int
}

func (a *dialogApp) view(u *Ctx) {
	if u.Button("Open") {
		a.open = true
	}
	if u.Button("Behind") {
		a.clicks++
	}
	// a local of view is set by the dialog's own function
	save := false
	res := u.Dialog("form", "The form", &a.open, func() {
		u.TextBox("name", &a.name)
		u.Combo("combo", &a.sel, []string{"Zero", "One", "Two", "Three", "Four", "Five"})
		u.Checkbox("On", &a.on)
		u.Tooltip("a tooltip")
		u.ContextMenu("menu", func() {
			if u.MenuItem("Reset", "") {
				a.on = false
			}
		})
		if a.long {
			for i := range 8 {
				u.Labelf("line %d", i)
			}
		}
		save = u.Primary().Button("Save")
		if u.Button("Ask") {
			a.ask = true
		}
		if u.Confirm("ask", "Sure", "Are you sure?", "Yes", "No", &a.ask) == DialogAccept {
			a.accepted++
			a.open = false
		}
	})
	if save || res == DialogAccept {
		a.saved++
		a.open = false
	}
	if res == DialogCancel {
		a.open = false
	}
	u.Message("msg", "News", "Hello", &a.msg)
}

func newDialogTest(a *dialogApp) *Tester {
	return NewTester(Options{Width: 400, Height: 300, Dialogs: DialogsWindows}, a.view)
}

func TestDialogWindow(t *testing.T) {
	a := &dialogApp{}
	tt := newDialogTest(a)
	defer tt.Close()
	c := tt.Ctx
	wins := func(n int) {
		t.Helper()
		if len(c.dialogWins) != n {
			t.Fatalf("%d windows, not %d\n%s", len(c.dialogWins), n, tt.Dump())
		}
	}
	tt.Click("Open")
	wins(1)
	d := c.dialogWins[0]
	w := rawWin(d.win).(*platform.HeadlessWindow)
	if !w.Modal() || w.Title() != "The form" || !tt.w.Blocked() || c.inactive {
		t.Fatalf("modal %v, title %q, blocked %v, inactive %v", w.Modal(), w.Title(), tt.w.Blocked(), c.inactive)
	}
	if sw, sh := w.Size(); image.Pt(sw, sh) != d.size || sw < 100 || sh < 100 {
		t.Fatalf("%dx%d, the content %v", sw, sh, d.size)
	}
	// in the middle of the window
	x, y := w.Pos()
	mx, my := tt.w.Pos()
	if dx := x + d.size.X/2 - mx - 200; dx < -2 || dx > 2 {
		t.Fatalf("at %d,%d; the window at %d,%d", x, y, mx, my)
	}
	// the text box has the focus; what is typed goes there
	tt.Type("Ann")
	tt.Click("On")
	tt.Click("Behind")
	if a.name != "Ann" || !a.on || a.clicks != 0 {
		t.Fatalf("%+v", a)
	}
	// a list, a menu in windows of their own, owned by the dialog's
	tt.Click("combo")
	if !c.anyPopout() || c.popouts[0].host != d {
		t.Fatal("no list")
	}
	tt.Click("Four")
	if a.sel != 4 || c.anyPopout() {
		t.Fatalf("selected %d", a.sel)
	}
	r, _ := tt.Find("On")
	tt.RightClickAt(r.Min.X+5, r.Min.Y+5)
	tt.Click("Reset")
	if a.on {
		t.Fatal("the menu did nothing")
	}
	// it grows with its content
	h := d.size.Y
	a.long = true
	c.Wake()
	tt.Settle()
	if _, sh := w.Size(); sh <= h || sh != d.size.Y {
		t.Fatalf("%d high, was %d, %v", sh, h, d.size)
	}
	// a dialog over the dialog
	tt.Click("Ask")
	wins(2)
	if !w.Blocked() {
		t.Fatal("the form is not blocked")
	}
	tt.CloseDialog() // is No
	wins(1)
	if a.ask || a.accepted != 0 || w.Blocked() || c.inactive {
		t.Fatalf("%+v", a)
	}
	tt.Click("Save")
	wins(0)
	if a.saved != 1 || tt.w.Blocked() || c.inactive {
		t.Fatalf("saved %d, blocked %v", a.saved, tt.w.Blocked())
	}
	tt.Click("Behind")
	if a.clicks != 1 {
		t.Fatal("the window is still blocked")
	}
	// both close at once
	tt.Click("Open")
	tt.Click("Ask")
	tt.Click("Yes")
	wins(0)
	if a.accepted != 1 || tt.w.Blocked() {
		t.Fatalf("%+v", a)
	}
	// one after another
	tt.Click("Open")
	a.open, a.msg = false, true
	c.Wake()
	tt.Settle()
	wins(1)
	if !tt.w.Blocked() || c.dialogWins[0].title != "News" {
		t.Fatal("not the message")
	}
	tt.Key(KeyEnter, Mods{})
	wins(0)
	// Escape, the close button
	tt.Click("Open")
	tt.Key(KeyEsc, Mods{})
	wins(0)
	tt.Click("Open")
	tt.CloseDialog()
	wins(0)
	if a.saved != 1 || a.open {
		t.Fatalf("%+v", a)
	}
	// the main window closes: so do the dialogs
	tt.Click("Open")
	c.Close()
	wins(0)
}

// What the window shows is the panel inside the main window
func TestDialogWindowPixels(t *testing.T) {
	for _, scale := range []float64{1, 1.5} {
		a := &dialogApp{msg: true}
		tt := newDialogTest(a)
		tt.Settle()
		if len(tt.Ctx.dialogWins) != 1 {
			t.Fatal("a dialog open from the start has no window")
		}
		d := tt.Ctx.dialogWins[0]
		w := rawWin(d.win).(*platform.HeadlessWindow)
		w.MoveToScreen(scale) // another screen than the main window's
		tt.Ctx.Wake()
		tt.Settle()
		img := tt.RenderDialog()
		bg := tt.Ctx.theme.Popup
		dark := 0
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				if c := img.RGBAAt(x, y); c.R < 100 && c.A == 255 {
					dark++
				}
			}
		}
		if c := img.RGBAAt(1, 1); c.R != bg.R || dark < 20 {
			t.Fatalf("the corner %v, %d dark pixels", c, dark)
		}
		if tt.Ctx.scale != 1 {
			t.Fatalf("the main window's scale is %v", tt.Ctx.scale)
		}
		tt.Click("OK")
		if a.msg {
			t.Fatal("not closed")
		}
		tt.Close()
	}
}

func TestDialogInside(t *testing.T) {
	a := &dialogApp{}
	tt := NewTester(Options{Width: 400, Height: 300}, a.view)
	defer tt.Close()
	tt.Click("Open")
	if len(tt.Ctx.dialogWins) != 0 || !strings.Contains(tt.Dump(), "dialog") || tt.RenderDialog() != nil {
		t.Fatal("not inside")
	}
	tt.Ctx.SetDialogs(DialogsWindows) // for the next one
	tt.Click("Ask")
	if len(tt.Ctx.dialogWins) != 0 {
		t.Fatal("a window over a dialog inside")
	}
	tt.Key(KeyEsc, Mods{})
	tt.Key(KeyEsc, Mods{})
	tt.Click("Open")
	if len(tt.Ctx.dialogWins) != 1 {
		t.Fatal("inside")
	}
}

// A screen reader gets the dialog from its window, and not from the main
func TestAccessDialogWindow(t *testing.T) {
	a := &dialogApp{open: true, name: "Ann"}
	tt := newDialogTest(a)
	defer tt.Close()
	tt.Settle()
	d := tt.Ctx.dialogWins[0]
	p, m := accessProvider{tt.Ctx, d}, accessProvider{c: tt.Ctx}
	if r, _ := p.AccessNode(0); r.Name != "The form" || r.Bounds.Size() != d.size {
		t.Fatalf("%+v", r)
	}
	b := accFind(p, platform.RoleButton, "Save")
	if b.ID == 0 || !b.Bounds.In(image.Rectangle{Max: d.size}) {
		t.Fatalf("%+v", b)
	}
	if accFind(m, platform.RoleButton, "Save").ID != 0 || accFind(p, platform.RoleButton, "Behind").ID != 0 {
		t.Fatal("the windows are mixed")
	}
	if id := p.AccessAt(b.Bounds.Min.X+3, b.Bounds.Min.Y+3); id != b.ID {
		t.Fatal(fmt.Sprint("at the button is ", id))
	}
	if !p.AccessDo(b.ID, platform.AccessInvoke, "") || a.saved != 1 {
		t.Fatal("not pressed")
	}
}

// the cross of the window closes what is open over the dialog
func TestDialogCrossPopover(t *testing.T) {
	open, pop, cancels := true, true, 0
	tt := NewTester(Options{Width: 400, Height: 300, Dialogs: DialogsWindows}, func(u *Ctx) {
		res := u.Dialog("d", "Title", &open, func() {
			u.Button("Anchor")
			u.Popover("p", &pop, func() { u.Label("popped") })
		})
		if res == DialogCancel {
			cancels++ // it stays
		}
	})
	defer tt.Close()
	tt.Settle() // the window opens after the first pass
	if !tt.Has("popped") {
		t.Fatal(tt.Dump())
	}
	tt.CloseDialog()
	if pop || cancels != 1 || tt.Has("popped") {
		t.Fatal(pop, cancels, tt.Dump())
	}
}

// an event that comes to a window already closed (X11 closes them a little
// later) is not for the window below
func TestDialogLateEvents(t *testing.T) {
	open, clicks := false, 0
	tt := NewTester(Options{Width: 400, Height: 300, Dialogs: DialogsWindows}, func(u *Ctx) {
		if u.Button("Go") {
			clicks++
			open = true
		}
		if r := u.Dialog("d", "Title", &open, func() { u.Button("OK") }); r != DialogNone {
			open = false
		}
	})
	defer tt.Close()
	tt.Click("Go")
	d := tt.Ctx.dialogWins[0]
	win := rawWin(d.win).(*platform.HeadlessWindow)
	tt.Key(platform.KeyEsc, platform.KeyModifiers{})
	if open || clicks != 1 || len(tt.Ctx.dialogWins) != 0 {
		t.Fatal(open, clicks, tt.Dump())
	}
	for _, k := range []platform.Key{platform.KeySpace, platform.KeyEnter} {
		if !win.KeyDown(k, platform.KeyModifiers{}) {
			t.Error("the key is told to be unused")
		}
	}
	tt.Settle()
	if open || clicks != 1 {
		t.Fatal("the key came to the window below", tt.Dump())
	}
}

// what is popped up over a dialog comes back with the focus; what is over
// the window under it stays in that window
func TestDialogPopouts(t *testing.T) {
	open, inner, outer := false, false, true
	sel := 0
	items := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	tt := NewTester(Options{Width: 300, Height: 120, Dialogs: DialogsWindows}, func(u *Ctx) {
		u.Dialog("d", "Title", &open, func() {
			u.Button("Anchor")
			u.Popover("in", &inner, func() { u.Label("inner") })
			u.Combo("combo", &sel, items)
		})
		if u.Button("Main") {
			open = true
		}
		u.Popover("out", &outer, func() {
			for range 10 {
				u.Label("outer")
			}
			if u.Button("Ask") {
				open = true
			}
		})
	})
	defer tt.Close()
	c := tt.Ctx
	own := func() (n int) {
		for _, po := range c.popouts {
			if po.shown {
				n++
			}
		}
		return n
	}
	if own() != 1 {
		t.Fatal("the popover does not fit, yet has no window", tt.Dump())
	}
	open = true
	c.Wake()
	tt.Settle()
	if len(c.dialogWins) != 1 || own() != 0 {
		t.Fatal("the popover covers the dialog", own(), tt.Dump())
	}
	for ch := c.shown.nodes[rootOverlay].first; ch >= 0; ch = c.shown.nodes[ch].next {
		if n := &c.shown.nodes[ch]; n.kind == kPopover && n.r.Min.X > 1000 {
			t.Error("the popover of the window went to the dialog", n.r)
		}
	}
	inner = true
	c.Wake()
	tt.Settle()
	if own() != 1 {
		t.Fatal("the popover of the dialog has no window", tt.Dump())
	}
	c.lostActive()
	tt.Settle()
	c.gotActive()
	tt.Settle()
	if own() != 1 {
		t.Error("the popover did not come back with the focus")
	}
	inner, c.hidden = false, true // the window is in the tray
	c.Wake()
	tt.Settle()
	tt.Click("combo")
	for _, po := range c.popouts {
		if po.shown && po.r.Dy() < 100 {
			t.Error("the list is squeezed into the dialog", po.r)
		}
	}
	if own() != 1 {
		t.Error("the list has no window", tt.Dump())
	}
}
