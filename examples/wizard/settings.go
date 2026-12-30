package wizard

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/randstev/vgoui/ui"
)

// the kinds of settings
const (
	sBool   = iota
	sNumber // with a unit
	sSlider
	sColor
	sKey   // a shortcut
	sCombo // with a description of each choice
	sCards // radio cards: a choice in a box with its description
)

// item is a setting: its words are keys of words; a choice's description
// is its key and ".d"
type item struct {
	id, title    string
	page, kind   int
	lo, hi, step float64
	unit         string
	opts         []string
}

// value is a setting's value, whatever its kind: comparable
type value struct {
	B    bool
	F    float64
	N    int
	C    color.NRGBA
	K    ui.Key
	Mods ui.Mods
}

var pageKeys = []string{"p.general", "p.appearance", "p.editor", "p.keys", "p.privacy", "p.updates"}

var items = []item{
	{id: "g.last", page: 0, kind: sBool},
	{id: "g.save", page: 0, kind: sNumber, lo: 1, hi: 60, step: 1, unit: "u.min"},
	{id: "g.lang", page: 0, kind: sCombo},
	{id: "g.start", page: 0, kind: sBool},
	{id: "a.theme", page: 1, kind: sCards, opts: []string{"a.light", "a.darkt", "a.system"}},
	{id: "a.accent", page: 1, kind: sColor},
	{id: "a.size", page: 1, kind: sSlider, lo: 10, hi: 20, step: 1, unit: "u.px"},
	{id: "a.density", page: 1, kind: sCombo, opts: []string{"d.compact", "d.normal", "d.roomy"}},
	{id: "e.tab", page: 2, kind: sNumber, lo: 1, hi: 16, step: 1, unit: "u.spaces"},
	{id: "e.wrap", page: 2, kind: sBool},
	{id: "e.spell", page: 2, kind: sBool},
	{id: "e.line", page: 2, kind: sSlider, lo: 1, hi: 2, step: 0.1, unit: "×"},
	{id: "k.new", page: 3, kind: sKey},
	{id: "k.find", page: 3, kind: sKey},
	{id: "k.switch", page: 3, kind: sKey},
	{id: "pr.crash", page: 4, kind: sBool},
	{id: "pr.lock", page: 4, kind: sNumber, lo: 0, hi: 120, step: 5, unit: "u.min"},
	{id: "pr.history", page: 4, kind: sBool},
	{id: "up.check", page: 5, kind: sCombo, opts: []string{"up.never", "up.daily", "up.weekly"}},
	{id: "up.bg", page: 5, kind: sBool},
	{id: "up.channel", page: 5, kind: sCards, opts: []string{"up.stable", "up.beta"}},
}

func defaults() map[string]value {
	return map[string]value{
		"g.last": {B: true}, "g.save": {F: 5}, "g.lang": {N: en}, "g.start": {},
		"a.theme": {N: 2}, "a.accent": {C: ui.LightTheme().Accent}, "a.size": {F: 13}, "a.density": {N: 1},
		"e.tab": {F: 4}, "e.wrap": {B: true}, "e.spell": {B: true}, "e.line": {F: 1.4},
		"k.new": {K: ui.KeyN, Mods: ui.Mods{Ctrl: true}}, "k.find": {K: ui.KeyF, Mods: ui.Mods{Ctrl: true, Shift: true}},
		"k.switch": {K: ui.KeyP, Mods: ui.Mods{Ctrl: true}},
		"pr.crash": {B: true}, "pr.lock": {F: 0}, "pr.history": {},
		"up.check": {N: 2}, "up.bg": {B: true}, "up.channel": {N: 0},
	}
}

type settings struct {
	a           *app
	open        bool // its window is open
	page        int
	search      string
	def, saved  map[string]value
	work        map[string]value // what the user is changing
	discard     bool             // asks before losing the changes
	closeAfter  bool             // the window closes once the changes are dropped
	seen        int              // the version of the looks this window has
	focusSearch bool
}

func newSettings(a *app) *settings {
	s := &settings{a: a, def: defaults(), saved: defaults(), work: defaults(), focusSearch: true}
	return s
}

func (s *settings) tr(key string) string { return s.a.tr(key) }

// dirty tells whether something was changed and not applied
func (s *settings) dirty() bool {
	for k, v := range s.work {
		if s.saved[k] != v {
			return true
		}
	}
	return false
}

func (s *settings) apply() {
	for k, v := range s.work {
		s.saved[k] = v
	}
	if l := s.saved["g.lang"].N; l != s.a.lang {
		s.a.setLanguage(l)
	}
	s.a.looks.theme = s.saved["a.theme"].N
	s.a.looks.accent = s.saved["a.accent"].C
	s.a.looks.size = s.saved["a.size"].F
	s.a.looks.density = s.saved["a.density"].N
	s.a.looksGen++
}

// revert drops the changes not applied
func (s *settings) revert() {
	for k, v := range s.saved {
		s.work[k] = v
	}
}

// matches tells whether the setting has the words searched for
func (s *settings) matches(it *item, q string) bool {
	if q == "" {
		return true
	}
	texts := []string{s.tr(it.id), s.tr(it.id + ".d")}
	for _, o := range it.opts {
		texts = append(texts, s.tr(o), s.tr(o+".d"))
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

func (s *settings) view(u *ui.Ctx) {
	a := s.a
	u.SetTitle(s.tr("s.title"))
	a.applyLooks(u, &s.seen)
	if s.work["g.lang"].N != a.lang && !s.dirty() { // the language was changed in the wizard
		s.saved["g.lang"], s.work["g.lang"] = value{N: a.lang}, value{N: a.lang}
	}
	th := u.Theme()
	q := strings.ToLower(strings.TrimSpace(s.search))
	u.WindowPadding(0)
	u.Spacing(0).Weight(1).Row(func() {
		// the pages, and the search over them all
		u.Size(230, 0).Look(ui.WidgetStyle{Fill: th.Control, Radius: -1}).Padding(10).Spacing(8).Col(func() {
			u.Row(func() {
				u.Color(th.DimText).IconLabel(ui.IconSearch)
				if u.Weight(1).Placeholder(s.tr("s.search")).TextBox("search", &s.search) {
					q = strings.ToLower(strings.TrimSpace(s.search))
					if q != "" {
						u.Announce(fmt.Sprintf(s.tr("s.found"), s.count(q, -1)))
					}
				}
				if s.focusSearch {
					s.focusSearch = false
					u.Focus()
				}
			})
			names := make([]string, len(pageKeys))
			for i, k := range pageKeys {
				names[i] = s.tr(k)
			}
			if u.Look(ui.WidgetStyle{NoBorder: true, Fill: th.Control}).AccessName(s.tr("s.title")).List("pages", len(pageKeys), &s.page, func(i int) {
				u.Weight(1).Row(func() {
					u.Label(names[i])
					if q != "" {
						if n := s.count(q, i); n > 0 {
							u.Spacer()
							u.Badge(fmt.Sprint(n))
						}
					}
				})
			}) {
				s.search = "" // a page picked: all of it
				q = ""
			}
		})
		u.Separator()
		u.Weight(1).Padding(16).Scroll("content", func() {
			u.MaxWidth(620).Spacing(14).Col(func() { s.content(u, q) })
		})
	})
	u.Separator()
	u.Padding(10).Row(func() {
		if s.dirty() {
			u.Color(th.DimText).Label("● " + s.tr("s.unsaved"))
		}
		u.Spacer()
		if u.OnEnter().Primary().Button(s.tr("s.ok")) {
			s.apply()
			s.close(u)
		}
		if u.OnEscape().Button(s.tr("cancel")) {
			s.cancel(u)
		}
		if u.Enabled(s.dirty()).Button(s.tr("s.apply")) {
			s.apply()
		}
	})
	if u.CloseRequested() {
		s.cancel(u)
	}
	if u.Confirm("discard", s.tr("s.discard"), s.tr("s.unsaved"), s.tr("s.drop"), s.tr("s.keep"), &s.discard) == ui.DialogAccept {
		s.revert()
		if s.closeAfter {
			s.close(u)
		}
	}
}

// cancel closes, after asking when there are changes
func (s *settings) cancel(u *ui.Ctx) {
	if s.dirty() {
		s.discard, s.closeAfter = true, true
		return
	}
	s.close(u)
}

func (s *settings) close(u *ui.Ctx) {
	s.open, s.focusSearch = false, true
	u.Close()
}

// count is how many settings of the page (-1: all) match
func (s *settings) count(q string, page int) int {
	n := 0
	for i := range items {
		if (page < 0 || items[i].page == page) && s.matches(&items[i], q) {
			n++
		}
	}
	return n
}

func (s *settings) content(u *ui.Ctx, q string) {
	if q == "" {
		u.FontSize(20).Style(ui.Bold).Label(s.tr(pageKeys[s.page]))
		for i := range items {
			if items[i].page == s.page {
				s.item(u, &items[i], q)
			}
		}
		return
	}
	u.Color(u.Theme().DimText).Labelf(s.tr("s.found"), s.count(q, -1))
	if s.count(q, -1) == 0 {
		u.Text(fmt.Sprintf(s.tr("s.none"), s.search))
	}
	for p := range pageKeys { // the matches of all the pages, under their names
		if s.count(q, p) == 0 {
			continue
		}
		u.Style(ui.Bold).Color(u.Theme().DimText).Label(s.tr(pageKeys[p]))
		for i := range items {
			if items[i].page == p && s.matches(&items[i], q) {
				s.item(u, &items[i], q)
			}
		}
	}
}

// marked shows text with what was searched for lit
func marked(u *ui.Ctx, text, q string, style ui.FontStyle, col color.NRGBA) {
	low := strings.ToLower(text)
	if q == "" || len(low) != len(text) || !strings.Contains(low, q) {
		u.Style(style).Color(col).Label(text)
		return
	}
	var parts []ui.TextPart
	back := u.Theme().Warning
	back.A = 90
	for at := 0; at < len(text); {
		k := strings.Index(low[at:], q)
		if k < 0 {
			parts = append(parts, ui.TextPart{Text: text[at:], Color: col})
			break
		}
		if k > 0 {
			parts = append(parts, ui.TextPart{Text: text[at : at+k], Color: col})
		}
		parts = append(parts, ui.TextPart{Text: text[at+k : at+k+len(q)], Back: back, Color: col})
		at += k + len(q)
	}
	u.Row(func() { u.Style(style).RichText(parts...) })
}

func (s *settings) item(u *ui.Ctx, it *item, q string) {
	th := u.Theme()
	v := s.work[it.id]
	modified := v != s.def[it.id]
	title, desc := s.tr(it.id), s.tr(it.id+".d")
	if modified {
		desc += " (" + s.tr("s.modified") + ")"
	}
	u.PushIDString(it.id)
	defer u.PopID()
	u.Spacing(10).Row(func() {
		// a modified setting has a bar on its side, as editors have
		bar := ui.WidgetStyle{Radius: 2}
		if modified {
			bar.Fill = th.Accent
		}
		u.Size(3, 0).Look(bar).Col(func() {})
		u.Weight(1).Spacing(4).Col(func() {
			u.Size(0, th.ControlHeight).Row(func() { // the title, and the way back to the default
				marked(u, title, q, ui.Bold, th.Text)
				if modified && u.AccessName(s.tr("s.reset")+": "+title).IconButton(ui.IconUndo, s.tr("s.reset")) {
					v = s.def[it.id]
				}
			})
			marked(u, s.tr(it.id+".d"), q, 0, th.DimText)
			if it.kind != sBool {
				s.control(u, it, &v, title, desc, q)
			}
		})
		if it.kind == sBool {
			u.AccessName(title).AccessDescription(desc).Switch("##"+it.id, &v.B)
		}
	})
	s.work[it.id] = v
}

// control is the field of a setting of a kind other than a switch
func (s *settings) control(u *ui.Ctx, it *item, v *value, title, desc, q string) {
	th := u.Theme()
	name := func() *ui.Ctx { return u.AccessName(title).AccessDescription(desc) }
	switch it.kind {
	case sNumber:
		u.Row(func() {
			name().Size(120, 0).Number(it.id, &v.F, it.lo, it.hi, it.step)
			u.Label(s.tr(it.unit))
		})
	case sSlider:
		u.Row(func() {
			name().Size(260, 0).Slider(it.id, &v.F, it.lo, it.hi, it.step)
			u.Labelf("%g %s", v.F, s.tr(it.unit))
		})
	case sColor:
		u.Row(func() {
			name().ColorButton(it.id, &v.C)
			u.Color(th.DimText).Labelf("#%02X%02X%02X", v.C.R, v.C.G, v.C.B)
		})
	case sKey:
		name().Size(220, 0).Placeholder(s.tr("k.press")).KeyBox(it.id, &v.K, &v.Mods)
	case sCombo:
		opts := make([]string, len(it.opts))
		for i, o := range it.opts {
			opts[i] = s.tr(o)
		}
		if it.id == "g.lang" {
			opts = opts[:0]
			for _, l := range languages {
				opts = append(opts, l.name)
			}
		}
		u.Row(func() {
			name().Combo(it.id, &v.N, opts)
			if v.N < len(it.opts) { // what the choice means
				u.Color(th.DimText).Label(s.tr(it.opts[v.N] + ".d"))
			}
		})
	case sCards:
		u.Wrap(func() {
			for j, o := range it.opts {
				u.ID(j, func() {
					on := v.N == j
					look := ui.WidgetStyle{Fill: th.Field, FillHover: th.ControlHover, Border: th.Border, Radius: 8}
					if on {
						look.Border, look.Fill = th.Accent, mixColor(th.Field, th.Accent, 0.08)
					}
					u.Size(180, 0).Look(look).Padding(10).Spacing(2).Col(func() {
						u.Radio(s.tr(o), &v.N, j)
						u.Color(th.DimText).Text(s.tr(o + ".d"))
					})
					if u.Clicked() { // the card, not only its radio
						v.N = j
					}
				})
			}
		})
	}
}

func mixColor(a, b color.NRGBA, k float64) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-k) + float64(y)*k + 0.5) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}
