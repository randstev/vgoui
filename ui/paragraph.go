package ui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/randstev/vgoui/internal/platform"
)

// TextPart is a piece of a RichText: a word in bold, a link, a name
type TextPart struct {
	Text  string
	Style FontStyle   // added to the paragraph's: Bold, Italic, Mono
	Color color.NRGBA // zero: the paragraph's (a link: the accent)
	Back  color.NRGBA // a mark behind it: what was found
	Link  string      // RichText returns it when the part is clicked
}

// RichText shows a paragraph of parts in their own styles, wrapped to its
// width as Text; it returns the Link of the part clicked, "" if none. The
// user selects in it by dragging (a word by a double click) and copies
// with Ctrl+C; SelectedText tells what is selected. In a loop give it an
// ID. See Markup.
func (c *Ctx) RichText(parts ...TextPart) string {
	links := false
	var sb strings.Builder
	for _, p := range parts {
		links = links || p.Link != ""
		sb.WriteString(p.Text)
	}
	text := sb.String()
	fl := fHover
	if links {
		fl |= fTrack
	}
	i := c.add(kRich, "#rich", fl)
	n := &c.rec.nodes[i]
	n.ext = &richView{parts: parts}
	n.text = text // for the tests and screen readers
	id := n.id
	sel := &c.textSel
	if sel.id == id { // the text may have changed
		sel.a, sel.b = runeStart(text, min(sel.a, len(text))), runeStart(text, min(sel.b, len(text)))
	}
	p := c.prev(id)
	var pv *richView
	if p != nil {
		pv, _ = p.ext.(*richView)
	}
	if pv != nil {
		at := func() int { return c.richOffset(p, pv, c.ptr.Sub(p.r.Min)) }
		switch c.ev.kind {
		case evDown:
			if c.active == id && c.ev.btn == platform.MouseButtonLeft {
				o := at()
				if c.ev.dbl {
					a, b := wordAround(text, o)
					*sel = textSel{id: id, a: a, b: b}
				} else {
					*sel = textSel{id: id, a: o, b: o, drag: true}
				}
			}
		case evMove:
			if c.active == id && sel.id == id && sel.drag {
				sel.b = at()
			}
		case evUp:
			if sel.id == id {
				sel.drag = false
			}
		}
	}
	if sel.id == id && sel.a != sel.b && c.ev.kind == evKey && !c.ev.used && !c.focusText &&
		c.ev.key == platform.KeyC && (c.ev.mods.Ctrl || c.ev.mods.Cmd) && !c.ev.mods.Alt {
		SetClipboard(c.selectedIn(text))
		c.ev.used = true
	}
	if links && c.clicked == id && pv != nil && (sel.id != id || sel.a == sel.b) {
		if k := pv.at(c.ptr.Sub(p.r.Min)); k >= 0 && k < len(parts) && parts[k].Link != "" {
			c.changed = true
			return parts[k].Link
		}
	}
	return ""
}

// textSel is what is selected in a RichText: the bytes a to b (either way)
type textSel struct {
	id   uint64
	a, b int
	drag bool
}

// SelectedText is the text the user selected in a RichText, "" if none
func (c *Ctx) SelectedText() string {
	if n := c.shown.find(c.textSel.id); n != nil && n.kind == kRich {
		return c.selectedIn(n.text)
	}
	return ""
}

func (c *Ctx) selectedIn(text string) string {
	a, b := min(c.textSel.a, c.textSel.b), max(c.textSel.a, c.textSel.b)
	a, b = min(a, len(text)), min(b, len(text))
	return text[a:b]
}

// kRich's view: the parts and, after the layout, the pieces of the lines
type richView struct {
	parts []TextPart
	frags []richFrag
	lh    int
	w     int // laid out at
	n     int // the bytes of the text
}

// richFrag is a piece of one part on one line, from the paragraph's corner
type richFrag struct {
	part int
	s    string
	off  int // where s starts in the whole text
	x, y int
	w    int
}

// at is the part under the point (from the paragraph's corner), -1 if none
func (v *richView) at(pt image.Point) int {
	for _, f := range v.frags {
		if pt.Y >= f.y && pt.Y < f.y+v.lh && pt.X >= f.x && pt.X < f.x+f.w {
			return f.part
		}
	}
	return -1
}

// richOffset is the byte of the text nearest to the point (from the
// paragraph's corner): above it the start, below it the end
func (c *Ctx) richOffset(n *node, v *richView, pt image.Point) int {
	if len(v.frags) == 0 || pt.Y < 0 {
		return 0
	}
	lastY := v.frags[len(v.frags)-1].y
	if pt.Y >= lastY+v.lh {
		return v.n
	}
	y := max(0, pt.Y) / max(v.lh, 1) * v.lh
	res, found := 0, false
	for _, f := range v.frags {
		if f.y != y {
			if found {
				break
			}
			continue
		}
		if !found && pt.X < f.x {
			return f.off
		}
		found = true
		res = f.off + len(f.s)
		if pt.X >= f.x+f.w {
			continue
		}
		offs, xs := c.runeX(f.s, c.richFont(n, v.parts[f.part]))
		best, bd := 0, math.Inf(1)
		for k, x := range xs {
			if d := math.Abs(float64(f.x) + x - float64(pt.X)); d < bd {
				best, bd = offs[k], d
			}
		}
		return f.off + best
	}
	if found && res > 0 { // after the line: before its last space or its break
		return res
	}
	return v.n
}

func (c *Ctx) richFont(n *node, p TextPart) fontSpec {
	f := c.fontOf(n)
	f.style |= p.Style
	return f
}

// layoutRich cuts the parts into the lines of the width w
func (c *Ctx) layoutRich(n *node, v *richView, w int) (natW, h int) {
	v.frags, v.w = v.frags[:0], w
	lh := c.lineHf(c.fontOf(n))
	for _, p := range v.parts {
		lh = max(lh, c.lineHf(c.richFont(n, p)))
	}
	v.lh = lh
	x, y := 0, 0
	used := 0
	newLine := func() {
		x, y = 0, y+lh
	}
	put := func(k int, s string, off, sw int) {
		if s == "" {
			return
		}
		v.frags = append(v.frags, richFrag{part: k, s: s, off: off, x: x, y: y, w: sw})
		x += sw
		used = max(used, x)
	}
	base := 0
	for k, p := range v.parts {
		f := c.richFont(n, p)
		at := base // the byte of the whole text where line starts
		for li, line := range strings.Split(p.Text, "\n") {
			if li > 0 {
				newLine()
				at++ // the break
			}
			for line != "" {
				// a word with the spaces after it
				e := strings.IndexByte(line, ' ')
				if e < 0 {
					e = len(line)
				}
				for e < len(line) && line[e] == ' ' {
					e++
				}
				word, wordAt := line[:e], at
				line, at = line[e:], at+e
				ww := c.textWf(word, f)
				bare := c.textWf(strings.TrimRight(word, " "), f)
				if x > 0 && x+bare > w {
					newLine()
					if strings.TrimSpace(word) == "" {
						continue // spaces where a line breaks
					}
				}
				if bare <= w-x || x > 0 {
					put(k, word, wordAt, ww)
					continue
				}
				// a word wider than the line: cut between its letters,
				// measured once
				offs, xs := c.runeX(word, f)
				from := 0
				for from < len(offs)-1 {
					to := from + 1
					for to+1 < len(offs) && xs[to+1]-xs[from] <= float64(w) {
						to++
					}
					for to > from+1 && clusterStart(word, offs[to]) != offs[to] {
						to--
					}
					piece := word[offs[from]:offs[to]]
					put(k, piece, wordAt+offs[from], int(math.Ceil(xs[to]-xs[from])))
					from = to
					if from < len(offs)-1 {
						newLine()
					}
				}
			}
		}
		base += len(p.Text)
	}
	v.n = base
	c.rtlRich(n, v, w, c.RTL()) // rtl.go
	return used, y + lh
}

// measureRich measures the paragraph at the width it was placed at
func (c *Ctx) measureRich(n *node) {
	v, _ := n.ext.(*richView)
	if v == nil {
		return
	}
	limit := c.textCapOf(n)
	nat, nh := c.layoutRich(n, v, 1<<20) // as wide as it wants
	// a RichLine is not wrapped
	if n.sub {
		n.nw, n.nh = min(nat, limit), nh
		return
	}
	w, ok := c.wrapW[n.id]
	if !ok {
		w = min(nat, limit)
	}
	_, h := c.layoutRich(n, v, max(w, 20))
	n.nw, n.nh = min(nat, limit), h
}

func (c *Ctx) paintRich(p *painter, n *node, text color.NRGBA) {
	v, _ := n.ext.(*richView)
	if v == nil {
		return
	}
	if w := richWidth(n); v.w != w {
		c.layoutRich(n, v, w)
	}
	if n.sub { // a RichLine is cut at its end
		old := p.clip
		p.clip = p.clip.Intersect(n.r)
		defer func() { p.clip = old }()
	}
	hover := -1
	if c.hot == n.id {
		hover = v.at(c.ptr.Sub(n.r.Min))
	}
	sa, sb := -1, -1
	if sel := c.textSel; sel.id == n.id && sel.a != sel.b {
		sa, sb = min(sel.a, sel.b), max(sel.a, sel.b)
	}
	for _, fr := range v.frags {
		pt := v.parts[fr.part]
		f := c.richFont(n, pt)
		x, y := float64(n.r.Min.X+fr.x), float64(n.r.Min.Y+fr.y)
		if a, b := max(sa, fr.off), min(sb, fr.off+len(fr.s)); a < b { // selected
			x0 := x + c.measure(fr.s[:a-fr.off], f)
			x1 := x + c.measure(fr.s[:b-fr.off], f)
			p.fillF(rectF{x0, y, x1, y + float64(v.lh)}, 0, c.theme.Selection)
		}
		col := text
		if pt.Link != "" {
			col = c.theme.Accent
		}
		if pt.Color.A > 0 {
			col = pt.Color
		}
		if pt.Back.A > 0 {
			w := c.textWf(strings.TrimRight(fr.s, " "), f)
			p.fill(image.Rect(n.r.Min.X+fr.x, n.r.Min.Y+fr.y, n.r.Min.X+fr.x+w, n.r.Min.Y+fr.y+v.lh), 2, pt.Back)
		}
		if pt.Style&Mono != 0 && pt.Back.A == 0 { // code: on a shade of its own
			w := c.textWf(strings.TrimRight(fr.s, " "), f)
			p.fill(image.Rect(n.r.Min.X+fr.x-1, n.r.Min.Y+fr.y+1, n.r.Min.X+fr.x+w+1, n.r.Min.Y+fr.y+v.lh-1), 3,
				shade(text, color.NRGBA{}, 0.1))
		}
		p.textF(x, y+float64(v.lh-c.lineHf(f))/2, fr.s, col, f)
		if pt.Link != "" && (fr.part == hover || col == text) { // a link of the text's colour is told by its line
			w := float64(c.textWf(strings.TrimRight(fr.s, " "), f))
			uy := y + float64(v.lh) - 2
			p.line(x, uy, x+w, uy, 1, col)
		}
	}
}

// richCursor tells whether the pointer is on a link of the shown paragraph
func (c *Ctx) richCursor(n *node) bool {
	v, _ := n.ext.(*richView)
	if v == nil {
		return false
	}
	k := v.at(c.ptr.Sub(n.r.Min))
	return k >= 0 && v.parts[k].Link != ""
}

// Markup cuts a message as people write it into the parts of a RichText:
// **bold**, *italic* or _italic_, `code`, and the addresses that start
// with http://, https:// or www. as links
func Markup(s string) []TextPart {
	var out []TextPart
	var cur strings.Builder
	style := FontStyle(0)
	imark := byte(0) // what opened the italic part
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, TextPart{Text: cur.String(), Style: style})
			cur.Reset()
		}
	}
	// closes tells whether the mark m closes later on the same line
	closes := func(rest, m string) bool {
		e := strings.Index(rest, m)
		nl := strings.IndexByte(rest, '\n')
		return e > 0 && (nl < 0 || e < nl)
	}
	atWordStart := func(i int) bool {
		if i == 0 {
			return true
		}
		r, _ := utf8.DecodeLastRuneInString(s[:i])
		return r == ' ' || r == '\n' || r == '(' || r == '"'
	}
	for i := 0; i < len(s); {
		rest := s[i:]
		switch {
		case style == 0 && (strings.HasPrefix(rest, "http://") || strings.HasPrefix(rest, "https://") ||
			strings.HasPrefix(rest, "www.")) && atWordStart(i):
			e := strings.IndexAny(rest, " \n\t")
			if e < 0 {
				e = len(rest)
			}
			url := strings.TrimRight(rest[:e], ".,;:!?)\"'")
			flush()
			link := url
			if strings.HasPrefix(url, "www.") {
				link = "https://" + url
			}
			out = append(out, TextPart{Text: url, Link: link})
			i += len(url)
			continue
		case strings.HasPrefix(rest, "`") && style&Mono == 0 && closes(rest[1:], "`"):
			flush()
			e := strings.IndexByte(rest[1:], '`')
			out = append(out, TextPart{Text: rest[1 : 1+e], Style: style | Mono})
			i += e + 2
			continue
		case strings.HasPrefix(rest, "**") && (style&Bold != 0 || closes(rest[2:], "**")):
			flush()
			style ^= Bold
			i += 2
			continue
		case style&Italic != 0 && rest[0] == imark:
			flush()
			style &^= Italic
			i++
			continue
		case (rest[0] == '*' || rest[0] == '_') && style&Italic == 0 && atWordStart(i) &&
			len(rest) > 1 && rest[1] != ' ' && closes(rest[1:], rest[:1]):
			flush()
			style |= Italic
			imark = rest[0]
			i++
			continue
		}
		_, sz := utf8.DecodeRuneInString(rest)
		cur.WriteString(rest[:sz])
		i += sz
	}
	flush()
	return out
}
