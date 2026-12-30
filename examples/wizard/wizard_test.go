package wizard

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/ui"
)

// clock is a time the tests move
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func tester(t *testing.T) (*app, *ui.Tester, *clock) {
	t.Helper()
	ck := &clock{time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)}
	a := newApp(ck.now)
	tt := ui.NewTester(ui.Options{Width: 860, Height: 640, Dialogs: ui.DialogsInside}, a.view)
	t.Cleanup(func() {
		tt.Close()
		ui.SetTexts(ui.TextsFor("en"))
	})
	return a, tt, ck
}

// shot saves a picture to $SHOTS, when it is set
func shot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if d := os.Getenv("SHOTS"); d != "" {
		tt.Render()
		if err := tt.SavePNG(filepath.Join(d, name+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

// show runs the view again after the test changed the data
func show(tt *ui.Tester) {
	tt.Ctx.Wake()
	tt.Settle()
	tt.Render()
}

func key(tt *ui.Tester, k ui.Key, m ...ui.Mods) {
	var mods ui.Mods
	if len(m) > 0 {
		mods = m[0]
	}
	tt.Key(k, mods)
	tt.Render()
}

// focused is the line of the dump of what has the focus
func focused(tt *ui.Tester) string {
	for _, l := range strings.Split(tt.Dump(), "\n") {
		if strings.HasSuffix(l, " focused") || strings.Contains(l, " focused ") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}

// tabTo presses Tab until what has the focus has s in its line
func tabTo(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	for range 40 {
		if strings.Contains(focused(tt), s) {
			return
		}
		key(tt, ui.KeyTab)
	}
	t.Fatalf("Tab never reaches %q\n%s", s, tt.Dump())
}

// fieldKey presses Alt with the mnemonic of a field's label; on a Mac,
// where Option with a letter types in a text box, Tab goes there instead
func fieldKey(t *testing.T, tt *ui.Tester, k ui.Key, id string) {
	t.Helper()
	if runtime.GOOS == "darwin" && strings.HasPrefix(focused(tt), "textbox") {
		tabTo(t, tt, id)
		return
	}
	key(tt, k, ui.Mods{Alt: true})
}

func typeIn(tt *ui.Tester, s string) {
	tt.Type(s)
	show(tt)
}

// TestKeyboardOnly goes through the whole wizard without the pointer
func TestKeyboardOnly(t *testing.T) {
	a, tt, ck := tester(t)
	show(tt)
	key(tt, ui.KeyEnter) // Next, the default button
	if a.page != pLicence {
		t.Fatalf("Enter on the welcome: page %d", a.page)
	}
	if !strings.Contains(focused(tt), "accept") {
		t.Fatalf("the licence's checkbox has not the focus: %q", focused(tt))
	}
	key(tt, ui.KeyEnter) // not accepted yet: Next is disabled... and Enter toggles the focused checkbox
	if a.page != pLicence {
		t.Fatal("went on without the licence accepted")
	}
	a.accepted = false
	key(tt, ui.KeyA, ui.Mods{Alt: true}) // the mnemonic of "I &accept"
	if !a.accepted {
		t.Fatalf("Alt+A did not accept\n%s", tt.Dump())
	}
	key(tt, ui.KeyN, ui.Mods{Alt: true}) // &Next
	if a.page != pAccount {
		t.Fatalf("Alt+N: page %d", a.page)
	}
	if !strings.Contains(focused(tt), `"name"`) {
		t.Fatalf("the name has not the focus: %q", focused(tt))
	}
	// Next with all empty: the first invalid field gets the focus, all the errors show
	key(tt, ui.KeyEnter)
	if a.page != pAccount || !tt.Has(a.tr("err.name")) || !tt.Has(a.tr("err.email")) {
		t.Fatalf("Next with empty fields\n%s", tt.Dump())
	}
	shot(t, tt, "en-account-errors")
	if said := strings.Join(tt.Said(), "|"); !strings.Contains(said, a.tr("err.name")) {
		t.Errorf("the reader was told %q", said)
	}
	acc := tt.AccessTree()
	if !strings.Contains(acc, `edit "Full name" focused invalid required help="Enter your name"`) {
		t.Errorf("the reader's tree:\n%s", acc)
	}
	typeIn(tt, "Ann Lee")
	key(tt, ui.KeyTab)
	typeIn(tt, "ann@example")
	key(tt, ui.KeyTab) // leaving it shows its error
	if !tt.Has(a.tr("err.email.form")) {
		t.Fatalf("no error of the e-mail\n%s", tt.Dump())
	}
	fieldKey(t, tt, ui.KeyE, `"email"`) // back to the e-mail by its label's mnemonic
	if !strings.Contains(focused(tt), `"email"`) {
		t.Fatalf("Alt+E: %q", focused(tt))
	}
	key(tt, ui.KeyEnd)
	typeIn(tt, ".com")
	if tt.Has(a.tr("err.email.form")) {
		t.Fatal("the error stays once it is right")
	}
	fieldKey(t, tt, ui.KeyP, `"password"`)
	typeIn(tt, "Correct horse battery 9")
	tabTo(t, tt, "Show the password")
	key(tt, ui.KeySpace)
	if !a.showPw {
		t.Fatal("Space on the eye did not show the password")
	}
	fieldKey(t, tt, ui.KeyO, `"password2"`)
	typeIn(tt, "Correct horse battery 9")
	shot(t, tt, "en-account-filled")
	key(tt, ui.KeyEnter)
	if a.page != pComponents {
		t.Fatalf("a right account: page %d\n%s", a.page, tt.Dump())
	}
	// the components: Space on a group of some turns all on
	tabTo(t, tt, "Documentation")
	if !strings.Contains(tt.AccessTree(), `checkbox "Documentation" mixed`) {
		t.Errorf("the documentation is not mixed:\n%s", tt.AccessTree())
	}
	key(tt, ui.KeySpace)
	if on, mixed := a.compState(1); !on || mixed {
		t.Fatalf("Space on a mixed group: on %v mixed %v", on, mixed)
	}
	key(tt, ui.KeySpace)
	if on, _ := a.compState(1); on || a.comps[2].on {
		t.Fatal("Space again does not turn all off")
	}
	key(tt, ui.KeyEnter)
	if a.page != pFolder {
		t.Fatalf("page %d", a.page)
	}
	key(tt, ui.KeyA, ui.Mods{Ctrl: true})
	typeIn(tt, "aurora")
	key(tt, ui.KeyEnter)
	if a.page != pFolder || !tt.Has(a.tr("err.folder.abs")) {
		t.Fatalf("a relative folder was taken\n%s", tt.Dump())
	}
	key(tt, ui.KeyHome)
	typeIn(tt, "/opt/")
	key(tt, ui.KeyEnter)
	if a.page != pInstall || !a.installing {
		t.Fatalf("Install: page %d", a.page)
	}
	ck.t = ck.t.Add(2 * time.Second)
	tt.Tick()
	show(tt)
	shot(t, tt, "en-installing")
	key(tt, ui.KeyEsc) // asks
	if !a.stopAsk {
		t.Fatal("Escape does not ask to stop")
	}
	key(tt, ui.KeyEsc) // the dialog's Escape: go on
	if a.stopAsk || !a.installing {
		t.Fatal("Escape in the dialog stopped")
	}
	ck.t = ck.t.Add(3 * time.Second)
	tt.Tick()
	show(tt)
	if a.installing || a.progress < 1 {
		t.Fatalf("not done: %v", a.progress)
	}
	key(tt, ui.KeyEnter)
	if a.page != pFinish {
		t.Fatalf("page %d", a.page)
	}
	shot(t, tt, "en-finish")
	key(tt, ui.KeyEnter) // Space would toggle the focused checkbox; Enter... toggles it too
	key(tt, ui.KeyF, ui.Mods{Alt: true})
	if !a.closed {
		t.Fatal("Alt+F does not finish")
	}
}

// TestEscapeAsks: Escape asks before leaving; the steps go back
func TestEscapeAsks(t *testing.T) {
	a, tt, _ := tester(t)
	show(tt)
	key(tt, ui.KeyEsc)
	if !a.leaving {
		t.Fatal("Escape does not ask")
	}
	shot(t, tt, "en-leave")
	key(tt, ui.KeyEsc)
	if a.leaving || a.closed {
		t.Fatal("Escape in the question left")
	}
	a.page, a.accepted = pAccount, true
	show(tt)
	if !tt.Click(a.tr("step.welcome")) || a.page != pWelcome {
		t.Fatalf("a click on a step done: page %d", a.page)
	}
	if tt.Click(a.tr("step.folder")); a.page != pWelcome {
		t.Fatal("a step not reached was taken")
	}
	if tt.Click(a.tr("step.account")); a.page != pAccount {
		t.Fatalf("a step reached: page %d", a.page)
	}
}

// TestHebrew: the layout is mirrored, the keys go the other way
func TestHebrew(t *testing.T) {
	a, tt, _ := tester(t)
	a.setLanguage(he)
	show(tt)
	if !tt.Ctx.RTL() {
		t.Fatal("Hebrew is not right to left")
	}
	next, _ := tt.Find(a.tr("next"))
	cancel, _ := tt.Find(a.tr("cancel"))
	if !(next.Min.X < cancel.Min.X) || next.Min.X > 200 {
		t.Fatalf("Next is not at the left: %v, Cancel %v", next, cancel)
	}
	shot(t, tt, "he-welcome")
	key(tt, ui.KeyEnter)
	a.accepted = true
	show(tt)
	key(tt, ui.KeyEnter) // on the checkbox: the default button
	if a.page != pAccount {
		t.Fatalf("page %d", a.page)
	}
	key(tt, ui.KeyEnter)
	shot(t, tt, "he-account-errors")
	name, _ := tt.Find("name")
	label, _ := tt.Find(a.tr("account.name") + " *")
	if label.Max.X < name.Max.X-4 {
		t.Fatalf("the label %v is not at the right of the field %v", label, name)
	}
	a.page = pComponents
	show(tt)
	shot(t, tt, "he-components")
	// the steps: Left goes on right to left
	a.page, a.shown = pAccount, pAccount
	show(tt)
	tabTo(t, tt, "steps")
	key(tt, ui.KeyRight)
	if a.page != pLicence {
		t.Fatalf("Right in Hebrew steps: page %d", a.page)
	}
	key(tt, ui.KeyLeft)
	if a.page != pAccount {
		t.Fatalf("Left in Hebrew steps: page %d", a.page)
	}
	a.page = pFolder
	show(tt)
	shot(t, tt, "he-folder")
	a.page, a.progress, a.logLines = pInstall, 0.5, []string{"a", "b"}
	show(tt)
	shot(t, tt, "he-install")
}

// TestShots: every page in Russian and dark
func TestShots(t *testing.T) {
	if os.Getenv("SHOTS") == "" {
		t.Skip("SHOTS is not set")
	}
	a, tt, _ := tester(t)
	for _, l := range []int{en, ru, he} {
		a.setLanguage(l)
		for _, dark := range []bool{false, true} {
			a.setDark(dark)
			for p := pWelcome; p <= pFinish; p++ {
				a.page, a.name, a.email, a.pw = p, "Ann", "ann@x", "abc"
				a.progress, a.logLines = 0.4, []string{"Copying aurora-notes", "Copying libaurora.so"}
				show(tt)
				theme := "light"
				if dark {
					theme = "dark"
				}
				shot(t, tt, languages[l].code+"-"+theme+"-"+stepKeys[p][5:])
			}
		}
	}
}

func settingsTester(t *testing.T) (*settings, *ui.Tester) {
	t.Helper()
	a := newApp(time.Now)
	tt := ui.NewTester(ui.Options{Width: 860, Height: 600, Dialogs: ui.DialogsInside}, a.set.view)
	t.Cleanup(func() {
		tt.Close()
		ui.SetTexts(ui.TextsFor("en"))
	})
	return a.set, tt
}

func TestSettings(t *testing.T) {
	s, tt := settingsTester(t)
	show(tt)
	if !strings.Contains(focused(tt), `"search"`) {
		t.Fatalf("the search has not the focus: %q", focused(tt))
	}
	shot(t, tt, "en-settings")
	typeIn(tt, "line")
	if !tt.Has(s.tr("e.wrap")) || tt.Has(s.tr("g.start")) {
		t.Fatalf("the search\n%s", tt.Dump())
	}
	if said := strings.Join(tt.Said(), "|"); !strings.Contains(said, "settings found") {
		t.Errorf("the count was not announced: %q", said)
	}
	shot(t, tt, "en-settings-search")
	key(tt, ui.KeyA, ui.Mods{Ctrl: true})
	key(tt, ui.KeyBackspace)
	// to the pages, and down to the keyboard
	tabTo(t, tt, `"pages"`)
	for range 3 {
		key(tt, ui.KeyDown)
	}
	if s.page != 3 {
		t.Fatalf("page %d", s.page)
	}
	tabTo(t, tt, `"k.new"`)
	key(tt, ui.KeyM, ui.Mods{Ctrl: true, Alt: true})
	if v := s.work["k.new"]; v.K != ui.KeyM || !v.Mods.Ctrl || !v.Mods.Alt {
		t.Fatalf("the shortcut %v", v)
	}
	if !tt.Has("Ctrl+Alt+M") {
		t.Fatalf("not shown\n%s", tt.Dump())
	}
	if !strings.Contains(tt.AccessTree(), "(modified)") {
		t.Errorf("the reader does not hear it modified:\n%s", tt.AccessTree())
	}
	shot(t, tt, "en-settings-keys")
	// Escape with a change asks; Escape keeps editing
	key(tt, ui.KeyTab) // out of the key box: Escape is the window's
	key(tt, ui.KeyEsc)
	if !s.discard {
		t.Fatal("Escape with changes does not ask")
	}
	shot(t, tt, "en-settings-discard")
	key(tt, ui.KeyEsc)
	if s.discard {
		t.Fatal("Escape in the question")
	}
	// reset to the default
	if !tt.Click(s.tr("s.reset")) || s.work["k.new"] != s.def["k.new"] {
		t.Fatalf("no reset\n%s", tt.AccessTree())
	}
}

func TestSettingsHebrewDark(t *testing.T) {
	s, tt := settingsTester(t)
	s.a.setLanguage(he)
	s.a.setDark(true)
	s.page = 1
	s.work["a.size"] = value{F: 15}
	show(tt)
	shot(t, tt, "he-dark-settings")
	search, _ := tt.Find("search")
	if search.Min.X < 400 {
		t.Fatalf("the sidebar is not on the right: %v", search)
	}
	s.search = "ש"
	show(tt)
	shot(t, tt, "he-dark-settings-search")
}
