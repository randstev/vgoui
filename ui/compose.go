package ui

import "math"

// paintComposed paints a line, with the text of the input method where
// the caret is if it is here; what follows goes aside. draw paints the
// line moved by dx. It returns where the caret is.
func (c *Ctx) paintComposed(p *painter, here bool, caret, y0, y1 float64, f fontSpec, draw func(dx float64)) float64 {
	if !here || c.compose == "" {
		draw(0)
		return caret
	}
	w := c.measure(c.compose, f)
	old := p.clip
	at, end := int(math.Round(caret)), int(math.Round(caret+w))
	p.clip = old
	p.clip.Max.X = min(old.Max.X, at)
	if !p.clip.Empty() {
		draw(0)
	}
	p.clip = old
	p.clip.Min.X = max(old.Min.X, end)
	if !p.clip.Empty() {
		draw(w)
	}
	p.clip = old
	p.textF(caret, y0, c.compose, c.theme.Text, f)
	p.fillF(rectF{caret, y1 - 2, caret + w, y1 - 1}, 0, c.theme.Text)
	return caret + c.measure(c.compose[:c.composeAt], f)
}
