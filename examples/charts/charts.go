// Package charts is a gallery of the charts the ui package draws: a page
// for each kind, from the everyday ones to the markets' and the rare ones,
// with what they can be set to
package charts

import (
	"slices"

	"github.com/randstev/vgoui/ui"
)

// page is one page of the gallery: a kind of chart, or a few of one family
type page struct {
	group string // where it stands in the list: "Basic", "Markets"...
	name  string
	// new makes the page's data and returns its view, which fills the space
	// it is given
	new func() func(u *ui.Ctx)
}

var pages []page

// register adds a page; each file of the gallery registers its own in init
func register(group, name string, new func() func(u *ui.Ctx)) {
	pages = append(pages, page{group, name, new})
}

// groups is the order of the groups in the list
var groups = []string{"Basic", "Markets", "Statistics", "Parts of a whole", "Flows", "Polar", "Time", "More"}

func sortedPages() []page {
	out := slices.Clone(pages)
	rank := func(g string) int {
		if i := slices.Index(groups, g); i >= 0 {
			return i
		}
		return len(groups)
	}
	slices.SortStableFunc(out, func(a, b page) int { return rank(a.group) - rank(b.group) })
	return out
}

type app struct {
	pages   []page
	views   []func(u *ui.Ctx) // made when first shown
	sel     int
	dark    bool
	started bool    // the first run was
	split   float64 // the list's share of the width
}

// New makes the gallery's data and returns its view
func New() func(u *ui.Ctx) { return newApp().view }

func newApp() *app {
	a := &app{pages: sortedPages(), split: 0.2}
	a.views = make([]func(u *ui.Ctx), len(a.pages))
	return a
}

func (a *app) show(i int) func(u *ui.Ctx) {
	if a.views[i] == nil {
		a.views[i] = a.pages[i].new()
	}
	return a.views[i]
}

func (a *app) view(u *ui.Ctx) {
	if !a.started && ui.SystemDark() { // as the desktop, at first
		a.dark = true
		u.SetTheme(ui.DarkTheme())
	}
	a.started = true
	u.Toolbar(func() {
		if u.Switch("Dark", &a.dark) {
			if a.dark {
				u.SetTheme(ui.DarkTheme())
			} else {
				u.SetTheme(ui.LightTheme())
			}
		}
		u.Spacer()
		u.ZoomKeys()
		u.Color(u.Theme().DimText).Labelf("%d pages", len(a.pages))
	})
	u.SplitH("split", &a.split, func() {
		key := a.pages[a.sel].name
		if u.Tree("pages", &key, func() {
			for i := 0; i < len(a.pages); {
				group := a.pages[i].group
				j := i
				for j < len(a.pages) && a.pages[j].group == group {
					j++
				}
				u.Expanded(true).TreeItem("group:"+group, group, func() {
					for _, pg := range a.pages[i:j] {
						u.TreeItem(pg.name, pg.name, nil)
					}
				})
				i = j
			}
		}) {
			for i, pg := range a.pages {
				if pg.name == key {
					a.sel = i
				}
			}
		}
	}, func() {
		if a.sel >= 0 && a.sel < len(a.pages) {
			u.ID(a.sel, func() { u.Weight(1).Col(func() { a.show(a.sel)(u) }) })
		}
	})
}
