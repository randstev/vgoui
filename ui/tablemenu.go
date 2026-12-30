package ui

import (
	"slices"
	"strings"
)

// The menu of a column's title, the list of its filter, the editor of a cell

// columnMenu is the menu of the title just added
func (c *Ctx) columnMenu(t *Table, col int, st *tableState, res *TableResult) {
	cl := &t.Columns[col]
	data := t.dataMode()
	c.ContextMenu("#columns", func() {
		if !cl.NoSort && (cl.sortable() || !data) {
			if c.MenuItem(texts.SortUp, "") {
				t.Sort = []SortKey{{Col: col}}
				t.syncSortOut()
				res.Sorted = true
			}
			if c.MenuItem(texts.SortDown, "") {
				t.Sort = []SortKey{{Col: col, Desc: true}}
				t.syncSortOut()
				res.Sorted = true
			}
			if len(t.Sort) > 0 && data && c.MenuItem(texts.SortNone, "") {
				t.Sort = t.Sort[:0]
				t.syncSortOut()
				res.Sorted = true
			}
			c.MenuSeparator()
		}
		if cl.Value != nil && !cl.NoFilter && data {
			if c.MenuItem(texts.Filter, "") {
				st.filter, st.filterC, st.filterQ = true, col, ""
			}
			if (cl.Filter != "" || len(cl.Out) > 0) && c.MenuItem(texts.FilterNone, "") {
				cl.Filter, cl.Out = "", nil
				res.Filtered = true
			}
			if t.filtering() && c.MenuItem(texts.FiltersNone, "") {
				t.ClearFilters()
				res.Filtered = true
			}
		}
		if cl.Value != nil && !cl.NoGroup && data {
			if slices.Contains(t.GroupBy, col) {
				if c.MenuItem(texts.Ungroup, "") {
					t.GroupBy = slices.DeleteFunc(t.GroupBy, func(k int) bool { return k == col })
					res.Expanded = true
				}
			} else if c.MenuItem(texts.GroupBy, "") {
				t.GroupBy = append(t.GroupBy, col)
				res.Expanded = true
			}
			if len(t.GroupBy) > 0 {
				if c.MenuItem(texts.ExpandAll, "") {
					t.ExpandAll(true)
					res.Expanded = true
				}
				if c.MenuItem(texts.CollapseAll, "") {
					t.ExpandAll(false)
					res.Expanded = true
				}
			}
		}
		c.MenuSeparator()
		c.Menu(texts.Pin, func() {
			for _, p := range []struct {
				pin  Pin
				name string
			}{{PinLeft, texts.PinLeft}, {PinRight, texts.PinRight}, {PinNone, texts.PinNone}} {
				on := cl.Pin == p.pin
				if c.MenuCheck(p.name, "", &on) {
					cl.Pin = p.pin
					res.Changed = true
				}
			}
		})
		if !cl.NoResize {
			if c.MenuItem(texts.SizeToFit, "") {
				v, _ := c.shownTableView(t)
				c.autoSize(t, col, v)
				res.Changed = true
			}
			if c.MenuItem(texts.SizeAllToFit, "") {
				v, _ := c.shownTableView(t)
				for k := range t.Columns {
					if !t.Columns[k].Hidden && !t.Columns[k].NoResize {
						c.autoSize(t, k, v)
					}
				}
				res.Changed = true
			}
		}
		if !cl.NoHide && c.MenuItem(texts.HideColumn, "") {
			cl.Hidden = true
			res.Changed = true
		}
		c.Menu(texts.Columns, func() {
			for _, k := range t.order {
				col := &t.Columns[k]
				on := !col.Hidden
				if c.Enabled(!col.NoHide).MenuCheck(col.Title+"##col"+col.id(), "", &on) {
					col.Hidden = !on
					res.Changed = true
				}
			}
			c.MenuSeparator()
			if c.MenuItem(texts.ShowAll, "") {
				for k := range t.Columns {
					t.Columns[k].Hidden = false
				}
				res.Changed = true
			}
		})
	})
}

// shownTableView is the view of the table as it was shown
func (c *Ctx) shownTableView(t *Table) (*tableView, bool) {
	for i := range c.shown.nodes {
		if n := &c.shown.nodes[i]; n.kind == kTable {
			if v, ok := n.ext.(*tableView); ok && len(v.cols) > 0 && v.cols[0].col < len(t.Columns) {
				return v, true
			}
		}
	}
	return &tableView{treeCol: -1}, false
}

// filterValues are the values of a column the list offers, kept while it is open
type filterValues struct {
	sig  uint64
	vals []string
}

// filterList is the list of the filter of the column whose title was just added
func (c *Ctx) filterList(t *Table, col int, st *tableState, res *TableResult) {
	cl := &t.Columns[col]
	fv := state[filterValues](c, c.idOf("#filtervalues"))
	if sig := uint64(t.version)<<32 ^ uint64(t.model.n) ^ uint64(col)<<56; fv.sig != sig || fv.vals == nil {
		fv.sig = sig
		seen := map[string]bool{}
		n := t.model.n
		for r := range n {
			s := t.CellText(r, col)
			if !seen[s] {
				seen[s] = true
				if len(seen) > 2000 {
					break
				}
			}
		}
		for _, s := range cl.Out {
			seen[s] = true
		}
		fv.vals = fv.vals[:0]
		for s := range seen {
			fv.vals = append(fv.vals, s)
		}
		slices.SortFunc(fv.vals, naturalCompare)
	}
	out := map[string]bool{}
	for _, s := range cl.Out {
		out[s] = true
	}
	c.Popover("#filter", &st.filter, func() {
		c.Style(Bold).Label(cl.Title)
		if c.Size(240, 0).Placeholder(texts.FilterHint).TextBox("##condition", &cl.Filter) {
			res.Filtered = true
		}
		c.Placeholder(texts.Search).TextBox("##values", &st.filterQ)
		q := strings.ToLower(strings.TrimSpace(st.filterQ))
		c.Size(240, 160).Scroll("##list", func() {
			all := len(cl.Out) == 0
			if q == "" && c.Checkbox(texts.AllValues, &all) {
				cl.Out = nil
				if !all {
					cl.Out = slices.Clone(fv.vals)
				}
				res.Filtered = true
			}
			for k, s := range fv.vals {
				if q != "" && !strings.Contains(strings.ToLower(s), q) {
					continue
				}
				label := s
				if label == "" {
					label = texts.Blank
				}
				on := !out[s]
				c.PushID(k)
				if c.Checkbox(label+"##v", &on) {
					if on {
						cl.Out = slices.DeleteFunc(cl.Out, func(x string) bool { return x == s })
					} else {
						cl.Out = append(cl.Out, s)
					}
					res.Filtered = true
				}
				c.PopID()
			}
		})
		c.Row(func() {
			if c.Button(texts.Clear) {
				cl.Filter, cl.Out = "", nil
				res.Filtered = true
			}
			c.Spacer()
			if c.Primary().Button(texts.Close) {
				st.filter = false
			}
		})
	})
}

// tableEditor records the editor of a cell
func (c *Ctx) tableEditor(t *Table, edit *editState) {
	cl := &t.Columns[edit.col]
	if edit.err != "" {
		c.Look(WidgetStyle{Border: c.theme.Danger, Accent: c.theme.Danger})
	}
	switch cl.editor() {
	case EditChoice:
		before := edit.choice
		c.Combo("##edit", &edit.choice, cl.Choices)
		if edit.first {
			c.popup = c.last
		}
		if edit.choice != before {
			edit.first = false
			c.again = true
			c.setFocus(0) // the editor is left: it takes the choice
		}
	default:
		c.TextBox("##edit", &edit.text)
	}
	edit.id = c.last
	if edit.first {
		c.Focus()
		c.focusMoved = true
	}
	if edit.err != "" {
		c.Tooltip(edit.err)
		if c.tipShown || true {
			c.tipBlocked = false
		}
	}
}
