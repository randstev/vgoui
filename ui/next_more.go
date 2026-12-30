package ui

// MaxWidth makes the next node no wider than px, however much room there
// is: a bubble of a chat, a column of text that stays readable. A Text
// with it is as wide as its text up to px (else up to 360).
func (c *Ctx) MaxWidth(px int) *Ctx { c.nx.maxW = max(px, 0); return c }

// Lines makes the next TextArea or Editor as high as its text, from lo to
// hi lines; beyond it scrolls: the field where a message is written
func (c *Ctx) Lines(lo, hi int) *Ctx {
	lo = max(lo, 1)
	c.nx.lines = [2]int{lo, max(hi, lo)}
	return c
}

// SubmitOnEnter makes Enter of the next TextArea submit what is written
// (see Submitted), and Shift+Enter break the line
func (c *Ctx) SubmitOnEnter() *Ctx { c.nx.submit = true; return c }

// Submitted tells whether the TextBox or TextArea just added was submitted:
// Enter in a TextBox; in a TextArea Ctrl+Enter (Cmd+Enter on a Mac), or
// Enter after SubmitOnEnter. The program sends it and clears the text.
func (c *Ctx) Submitted() bool {
	if c.last != 0 && c.submitted == c.last {
		c.changed = true // what the program does with it is shown at once
		return true
	}
	return false
}

// linesHeight is the height of an editor of rows rows of lh between lines
func linesHeight(rows int, lines [2]int, lh int) int {
	return min(max(rows, lines[0]), lines[1])*lh + 2
}
