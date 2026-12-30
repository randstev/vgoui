package ui

import (
	"image"
	"slices"

	"github.com/randstev/vgoui/internal/platform"
)

// PickItem is an item of a QuickPick: a command, a file
type PickItem struct {
	Label  string // what the query is matched with first
	Detail string // after it, dimmed (a folder, a category); matched too
	Keys   string // its shortcut, shown at the right: "Ctrl+S" (Cmd on a Mac)
	Icon   Icon
}

// QuickPick is a command palette, or a quick open of files: a field at the
// top of the window and the items whose letters match what is typed (see
// Fuzzy), the best first, the letters matched in bold. It lives in the
// program's data; the program sets Open (by Ctrl+Shift+P) and QuickPick
// shows it. Up, Down and Enter choose, Escape or a click elsewhere closes.
type QuickPick struct {
	Open        bool
	Query       string
	Placeholder string
	// Recent are the labels picked, the latest first: they come first while
	// the query is empty, and before their equals after. The program may
	// save them.
	Recent []string

	sel     int
	wasOpen bool
	moved   bool
}

// pickFound is an item shown: its index and what matched
type pickFound struct {
	k, score    int
	label, info []int
}

// QuickPick shows the palette while p.Open; it returns the index of the
// item picked (which closes it), -1 while none is. Call it on every run.
func (c *Ctx) QuickPick(id string, p *QuickPick, items []PickItem) int {
	if !p.Open {
		p.wasOpen = false
		return -1
	}
	opened := !p.wasOpen
	if opened {
		p.sel, p.Query = 0, ""
	}
	p.wasOpen = true
	found := pickMatch(p, items)
	picked := -1
	if c.ev.kind == evKey && !c.ev.used && c.keysAllowed() && noMods(c.ev.mods) {
		used := true
		switch c.ev.key {
		case platform.KeyArrowDown:
			p.sel++
		case platform.KeyArrowUp:
			p.sel--
		case platform.KeyPageDown:
			p.sel += 10
		case platform.KeyPageUp:
			p.sel -= 10
		case platform.KeyEnter:
			if p.sel >= 0 && p.sel < len(found) {
				picked = found[p.sel].k
			}
		default:
			used = false
		}
		if used {
			c.ev.used, p.moved = true, true
		}
	}
	p.sel = max(0, min(p.sel, len(found)-1))
	th := &c.theme
	if c.nx.fixW == 0 {
		c.nx.fixW = 600
	}
	c.topPanel(id, &p.Open, func() {
		c.Spacing(4).Col(func() {
			q := p.Query
			if c.Placeholder(p.Placeholder).TextBox("#query", &p.Query) && p.Query != q {
				p.sel = 0
				found = pickMatch(p, items)
			}
			if opened {
				c.Focus()
			}
			if len(found) == 0 {
				c.Padding(6).Col(func() { c.Color(th.DimText).Label(texts.NoMatches) })
				return
			}
			rowH := c.lineH() + 10
			shown := min(len(found), 12)
			h := shown*rowH + (shown-1)*2
			c.Size(0, h).Spacing(2).Scroll("#items", func() {
				for j, f := range found {
					it := items[f.k]
					look := WidgetStyle{FillHover: th.ControlHover, Radius: 4}
					if j == p.sel {
						look = WidgetStyle{Fill: th.Selection, Radius: 4}
					}
					c.ID(f.k, func() {
						c.Look(look).Padding(4).Spacing(8).Size(0, rowH).Row(func() {
							if it.Icon != IconNone {
								c.Align(AlignCenter).IconLabel(it.Icon)
							}
							c.Align(AlignCenter).MatchLabel(it.Label, f.label)
							if it.Detail != "" {
								c.Align(AlignCenter).Color(th.DimText).MatchLabel(it.Detail, f.info)
							}
							c.Spacer()
							if it.Keys != "" {
								c.Align(AlignCenter).Color(th.DimText).Label(shownShortcut(it.Keys))
							}
						})
						if c.Clicked() {
							picked = f.k
						}
						if j == p.sel && p.moved {
							c.Reveal()
						}
					})
				}
			})
		})
	})
	p.moved = false
	if picked >= 0 {
		p.Open, p.wasOpen = false, false
		label := items[picked].Label
		p.Recent = slices.DeleteFunc(p.Recent, func(s string) bool { return s == label })
		p.Recent = append([]string{label}, p.Recent[:min(len(p.Recent), 29)]...)
		c.changed = true
	}
	return picked
}

// pickMatch is what the query of p finds in the items, at most 500
func pickMatch(p *QuickPick, items []PickItem) []pickFound {
	rank := func(label string) int {
		if k := slices.Index(p.Recent, label); k >= 0 {
			return k
		}
		return len(p.Recent)
	}
	var out []pickFound
	for k, it := range items {
		s, at := Fuzzy(p.Query, it.Label)
		var info []int
		if p.Query != "" {
			if s2, at2 := Fuzzy(p.Query, it.Detail); s2/2 > s {
				s, at, info = s2/2, nil, at2
			}
		}
		if s <= 0 {
			continue
		}
		if r := rank(it.Label); r < len(p.Recent) && p.Query != "" {
			s += max(0, 8-r)
		}
		out = append(out, pickFound{k, s, at, info})
	}
	if p.Query == "" {
		slices.SortStableFunc(out, func(a, b pickFound) int { return rank(items[a.k].Label) - rank(items[b.k].Label) })
	} else {
		slices.SortStableFunc(out, func(a, b pickFound) int { return b.score - a.score })
	}
	return out[:min(len(out), 500)]
}

// topPanel is a Popover at the top of the window, in the middle, as wide
// as Size says (see placeTop)
func (c *Ctx) topPanel(id string, open *bool, f func()) {
	old := c.begin(rootOverlay)
	c.idStack = append(c.idStack, hashString(0, "#top:"+id))
	i := c.add(kPopover, id, fHover)
	n := &c.rec.nodes[i]
	nid := n.id
	if n.pad < 0 {
		n.pad = 6
	}
	if c.dialogClose != 0 {
		*open = false
	}
	if p := c.prev(nid); p != nil && c.keysAllowed() {
		above := c.inOverlay(c.hot) && c.hot != nid && !c.inNode(c.hot, nid)
		switch {
		case c.ev.kind == evDown && !c.ptr.In(p.r) && !above:
			*open = false
			c.again = true
		case c.ev.kind == evKey && !c.ev.used && c.ev.key == platform.KeyEsc:
			*open = false
			c.ev.used, c.again = true, true
		}
	}
	c.begin(i)
	f()
	c.PopID()
	c.end(old)
}

// inNode tells whether the shown node id is in the shown node in
func (c *Ctx) inNode(id, in uint64) bool {
	t := c.shown
	i, ok := t.byID[id]
	if !ok {
		return false
	}
	for a := i; a >= 0; a = t.nodes[a].parent {
		if t.nodes[a].id == in {
			return true
		}
	}
	return false
}

// placeTop puts a panel of topPanel near the top of the window, in the
// middle
func (c *Ctx) placeTop(t *tree, i int32, win image.Rectangle) {
	m := &t.nodes[i]
	w, h := min(m.nw, win.Dx()-16), min(m.nh, win.Dy()-16)
	x := win.Min.X + (win.Dx()-w)/2
	y := win.Min.Y + min(40, max(8, (win.Dy()-h)/6))
	c.place(t, i, image.Rect(x, y, x+w, y+h))
}
