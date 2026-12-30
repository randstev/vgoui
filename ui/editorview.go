package ui

// What a program asks of an Editor after it: the lines it shows, and a
// line to scroll to (a minimap, an outline that follows the view)

// editorJust is the state of the Editor just added, nil if the widget
// just added is none
func (c *Ctx) editorJust() *editorState {
	if c.last == 0 || c.lastIdx < 0 || int(c.lastIdx) >= len(c.rec.nodes) {
		return nil
	}
	if n := &c.rec.nodes[c.lastIdx]; n.id != c.last || n.kind != kEditor {
		return nil
	}
	e, ok := c.states[c.last]
	if !ok {
		return nil
	}
	st, _ := e.v.(*editorState)
	return st
}

// ShownLines are the first and the last line of its text the Editor just
// added shows (-1, -1 before it was shown)
func (c *Ctx) ShownLines() (first, last int) {
	st := c.editorJust()
	if st == nil || len(st.view.rows) == 0 {
		return -1, -1
	}
	return st.view.rows[0].line, st.view.rows[len(st.view.rows)-1].line
}

// ScrollTo scrolls the Editor just added to show the line at its top, from
// the next run, without moving the caret
func (c *Ctx) ScrollTo(line int) {
	st := c.editorJust()
	if st == nil || st.view.lh == 0 {
		return
	}
	y := float64(st.rows.rowOf(Pos{Line: max(0, min(line, st.view.total-1))}) * st.view.lh)
	if y != st.scrollY {
		st.scrollY = y
		c.again = true
	}
}
