package ui

import (
	"image"
	"slices"

	"github.com/randstev/vgoui/internal/platform"
)

// ListSelection is the rows chosen in a List where several may be: a click
// chooses one, Ctrl (Cmd on a Mac) and a click adds or takes away one,
// Shift and a click or an arrow a range, Ctrl+A all, Ctrl+Space the
// cursor's row. A press on a chosen row keeps them all for a DragSource. It
// lives in the program's data; Multi gives it to the List, whose *sel is
// then the cursor: the row of the keys, the last one clicked. The rows are
// positions in the list: a program that changes its rows (sorts, filters)
// chooses them again by Clear and Set.
type ListSelection struct {
	rows    map[int]bool
	anchor  int // + 1; 0: none
	pending int // a press on a chosen row, + 1: it alone at the release, if nothing was dragged
}

// Multi makes the next List one of several chosen rows, kept in s
func (c *Ctx) Multi(s *ListSelection) *Ctx { c.nx.multi = s; return c }

// Has tells whether the row is chosen
func (s *ListSelection) Has(row int) bool { return s != nil && s.rows[row] }

// Len is the number of rows chosen
func (s *ListSelection) Len() int { return len(s.rows) }

// Rows are the rows chosen, in order
func (s *ListSelection) Rows() []int {
	out := make([]int, 0, len(s.rows))
	for r := range s.rows {
		out = append(out, r)
	}
	slices.Sort(out)
	return out
}

// Set chooses the row or takes it away
func (s *ListSelection) Set(row int, on bool) {
	if on {
		if s.rows == nil {
			s.rows = map[int]bool{}
		}
		s.rows[row] = true
	} else {
		delete(s.rows, row)
	}
}

// Clear chooses none
func (s *ListSelection) Clear() { clear(s.rows); s.pending = 0 }

// Only chooses the row alone (none if it is below 0); the next Shift
// starts from it
func (s *ListSelection) Only(row int) {
	s.Clear()
	if row >= 0 {
		s.Set(row, true)
		s.anchor = row + 1
	}
}

// addRange chooses the rows from a to b
func (s *ListSelection) addRange(a, b int) {
	if a > b {
		a, b = b, a
	}
	for r := max(a, 0); r <= b; r++ {
		s.Set(r, true)
	}
}

// moved follows a move of the cursor by the keys
func (s *ListSelection) moved(cursor int, m Mods) {
	switch {
	case m.Shift:
		from := s.anchor - 1
		if from < 0 {
			from = cursor
			s.anchor = cursor + 1
		}
		clear(s.rows)
		s.addRange(from, cursor)
	case isMod(m): // the cursor alone moves
	default:
		s.Only(cursor)
	}
}

// listMultiPre is what a List does first: Enter, Ctrl+A, the release
// after a press on a chosen row
func (c *Ctx) listMultiPre(nid uint64, st *listState, s *ListSelection, sel *int, count int) {
	st.act = false
	if s != nil && s.pending > 0 && c.ev.kind == evUp {
		if !c.drag.on && !c.drag.landed && s.pending-1 < count {
			s.Only(s.pending - 1)
			c.changed = true
		}
		s.pending = 0
	}
	if c.focus != nid || c.ev.kind != evKey || c.ev.used || count <= 0 {
		return
	}
	m := c.ev.mods
	switch k := c.ev.key; {
	case k == platform.KeyEnter && noMods(m) && *sel >= 0 && *sel < count:
		st.act = true
	case s != nil && k == platform.KeyA && isMod(m) && !m.Shift:
		s.addRange(0, count-1)
	case s != nil && k == platform.KeySpace && isMod(m) && *sel >= 0:
		s.Set(*sel, !s.Has(*sel))
		s.anchor = *sel + 1
	default:
		return
	}
	c.ev.used, c.changed = true, true
}

// listPress is a press on the row r of a List
func (c *Ctx) listPress(st *listState, s *ListSelection, sel *int, r int) {
	left := c.ev.btn == platform.MouseButtonLeft
	if left && c.ev.dbl {
		st.act = true
	}
	*sel = r
	if s == nil {
		return
	}
	c.changed = true
	m := c.ev.mods
	switch {
	case !left:
		if !s.Has(r) {
			s.Only(r)
		}
	case isMod(m):
		s.Set(r, !s.Has(r))
		s.anchor = r + 1
	case m.Shift:
		from := s.anchor - 1
		if from < 0 {
			from = r
		}
		clear(s.rows)
		s.addRange(from, r)
		s.anchor = from + 1
	case s.Has(r) && s.Len() > 1:
		s.pending = r + 1 // dragged they go together; else r alone at the release
	default:
		s.Only(r)
	}
}

// Activated tells whether the List just added was activated in this pass:
// a double click on a row, or Enter; *sel is the row (open a mail in a
// window of its own)
func (c *Ctx) Activated() bool {
	if i, ok := c.rec.byID[c.last]; c.last == 0 || !ok || c.rec.nodes[i].kind != kList {
		return false
	}
	if e, ok := c.states[c.last]; ok {
		if st, ok := e.v.(*listState); ok && st.act {
			c.changed = true
			return true
		}
	}
	return false
}

// DropMenu opens a menu under the widget just added when it is clicked
// (or activated by Enter or Space): a button ⋮ of more actions, "Move to".
// f records the items, as for ContextMenu. True while it is open.
func (c *Ctx) DropMenu(id string, f func()) bool {
	target := c.last
	if target == 0 {
		return false
	}
	cid := hashString(target, "#drop:"+id)
	ch := c.menu.chain
	open := len(ch) > 0 && ch[0] == cid
	if !open {
		p := c.prev(target)
		key := c.focus == target && c.ev.kind == evKey && c.ev.used &&
			(c.ev.key == platform.KeyEnter || c.ev.key == platform.KeySpace)
		if p != nil && (c.clicked == target || key) {
			c.openRootMenu(cid, false, key)
			c.menu.at = image.Pt(p.r.Min.X, p.r.Max.Y)
			open = true
		}
	}
	if open {
		c.menuList(cid, 0, f)
	}
	return open
}
