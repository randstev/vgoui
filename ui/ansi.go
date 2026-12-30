package ui

import (
	"image/color"
	"strconv"
	"strings"
	"unicode/utf8"
)

// RichLine is a RichText of one line that is not wrapped: what does not
// fit its width is cut. A row of a log, of a terminal. With Style(Mono)
// its parts are in the monospaced font, on no shade of their own.
func (c *Ctx) RichLine(parts ...TextPart) string {
	link := c.RichText(parts...)
	c.rec.nodes[c.lastIdx].sub = true
	return link
}

// richWidth is the width a paragraph is laid out at
func richWidth(n *node) int {
	if n.sub {
		return 1 << 20
	}
	return max(n.r.Dx(), 20)
}

// the 16 colours of a terminal, on a light and on a dark background: the
// same hues, each readable on its background
var ansiLight = [16]color.NRGBA{
	{0x24, 0x29, 0x2E, 255}, {0xC0, 0x1C, 0x28, 255}, {0x1A, 0x7F, 0x37, 255}, {0x9A, 0x67, 0x00, 255},
	{0x05, 0x50, 0xAE, 255}, {0x8A, 0x3F, 0xD1, 255}, {0x0B, 0x7A, 0x8A, 255}, {0x6E, 0x77, 0x81, 255},
	{0x57, 0x60, 0x6A, 255}, {0xE0, 0x1B, 0x24, 255}, {0x2E, 0x9E, 0x48, 255}, {0xB0, 0x7D, 0x00, 255},
	{0x1C, 0x71, 0xD8, 255}, {0xA3, 0x5B, 0xE8, 255}, {0x10, 0x95, 0xA8, 255}, {0x8C, 0x95, 0x9F, 255},
}

var ansiDark = [16]color.NRGBA{
	{0x8B, 0x94, 0x9E, 255}, {0xFF, 0x7B, 0x72, 255}, {0x7E, 0xE7, 0x87, 255}, {0xE3, 0xB3, 0x41, 255},
	{0x79, 0xC0, 0xFF, 255}, {0xD2, 0xA8, 0xFF, 255}, {0x56, 0xD4, 0xDD, 255}, {0xC9, 0xD1, 0xD9, 255},
	{0x9D, 0xA5, 0xAE, 255}, {0xFF, 0xA1, 0x98, 255}, {0x9F, 0xF0, 0xA6, 255}, {0xF2, 0xCC, 0x60, 255},
	{0xA5, 0xD6, 0xFF, 255}, {0xE2, 0xC5, 0xFF, 255}, {0x8B, 0xE9, 0xF0, 255}, {0xF0, 0xF6, 0xFC, 255},
}

// ANSI cuts a line with the escapes of a terminal (SGR: ESC [ … m) into
// the parts of a RichText or a RichLine: bold, italic, dim, inverse, the
// 16 colours (in shades readable on the theme), 256 colours and RGB, for
// the text and behind it. Other escapes are left out; tabs become spaces
// to the next column of 8.
func (c *Ctx) ANSI(s string) []TextPart {
	pal := &ansiLight
	if c.theme.Dark {
		pal = &ansiDark
	}
	return parseANSI(s, pal, c.theme.Text, c.theme.Background, c.theme.DimText)
}

// StripANSI is the text of s without the escapes of a terminal: to search
// and filter what ANSI shows
func StripANSI(s string) string {
	if strings.IndexByte(s, 0x1b) < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i += escLen(s[i:])
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// escLen is the length of the escape at the start of s
func escLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[': // CSI: parameters, then a final byte in @..~
		for j := 2; j < len(s); j++ {
			if s[j] >= 0x40 && s[j] <= 0x7e {
				return j + 1
			}
		}
		return len(s)
	case ']': // OSC: up to BEL or ESC \
		for j := 2; j < len(s); j++ {
			if s[j] == 7 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
		}
		return len(s)
	}
	return 2
}

// ansiTabs puts spaces for the tabs of s, to the next column of 8, s
// starting at the column col; it returns the column after s
func ansiTabs(s string, col int) (string, int) {
	if strings.IndexByte(s, '\t') < 0 {
		if k := strings.LastIndexByte(s, '\n'); k >= 0 {
			return s, utf8.RuneCountInString(s[k+1:])
		}
		return s, col + utf8.RuneCountInString(s)
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\t':
			n := 8 - col%8
			b.WriteString("        "[:n])
			col += n
		case '\n':
			b.WriteRune(r)
			col = 0
		default:
			b.WriteRune(r)
			col++
		}
	}
	return b.String(), col
}

func parseANSI(s string, pal *[16]color.NRGBA, text, back, dim color.NRGBA) []TextPart {
	if strings.IndexByte(s, 0x1b) < 0 && strings.IndexByte(s, '\t') < 0 {
		return []TextPart{{Text: s}}
	}
	var out []TextPart
	var fg, bg color.NRGBA
	var bold, faint, inverse bool
	var style FontStyle
	col := 0 // the column, for the tabs
	flush := func(str string) {
		if str == "" {
			return
		}
		str, col = ansiTabs(str, col)
		p := TextPart{Text: str, Style: style, Color: fg, Back: bg}
		if bold {
			p.Style |= Bold
		}
		if faint && p.Color.A == 0 {
			p.Color = dim
		}
		if inverse {
			f, b := p.Color, p.Back
			if f.A == 0 {
				f = text
			}
			if b.A == 0 {
				b = back
			}
			p.Color, p.Back = b, f
		}
		out = append(out, p)
	}
	from := 0
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			i++
			continue
		}
		flush(s[from:i])
		e := escLen(s[i:])
		seq := s[i : i+e]
		i += e
		from = i
		if len(seq) < 3 || seq[1] != '[' || seq[len(seq)-1] != 'm' {
			continue
		}
		args := strings.Split(seq[2:len(seq)-1], ";")
		for k := 0; k < len(args); k++ {
			a, err := strconv.Atoi(args[k])
			if err != nil {
				a = 0 // ESC[m is a reset
			}
			switch {
			case a == 0:
				fg, bg, bold, faint, inverse, style = color.NRGBA{}, color.NRGBA{}, false, false, false, 0
			case a == 1:
				bold = true
			case a == 2:
				faint = true
			case a == 3:
				style |= Italic
			case a == 7:
				inverse = true
			case a == 22:
				bold, faint = false, false
			case a == 23:
				style &^= Italic
			case a == 27:
				inverse = false
			case a >= 30 && a <= 37:
				fg = pal[a-30]
			case a >= 90 && a <= 97:
				fg = pal[a-90+8]
			case a == 39:
				fg = color.NRGBA{}
			case a >= 40 && a <= 47:
				bg = pal[a-40]
			case a >= 100 && a <= 107:
				bg = pal[a-100+8]
			case a == 49:
				bg = color.NRGBA{}
			case a == 38 || a == 48:
				col, used := extColor(args[k+1:], pal)
				k += used
				if a == 38 {
					fg = col
				} else {
					bg = col
				}
			}
		}
	}
	flush(s[from:])
	if out == nil {
		out = []TextPart{{Text: ""}}
	}
	return out
}

// readableOn is a colour of text readable on b: dark on light
func readableOn(b color.NRGBA) color.NRGBA {
	if b.A > 0 && luma(b) > 140 {
		return color.NRGBA{0x20, 0x20, 0x20, 255}
	}
	return color.NRGBA{0xE6, 0xE6, 0xE6, 255}
}

// extColor reads "5;n" or "2;r;g;b" after 38 or 48; it returns the colour
// and the arguments it took
func extColor(args []string, pal *[16]color.NRGBA) (color.NRGBA, int) {
	num := func(k int) int {
		if k >= len(args) {
			return 0
		}
		v, _ := strconv.Atoi(args[k])
		return max(0, min(v, 255))
	}
	if len(args) == 0 {
		return color.NRGBA{}, 0
	}
	switch args[0] {
	case "5":
		n := num(1)
		switch {
		case n < 16:
			return pal[n], 2
		case n < 232: // a cube of 6×6×6
			n -= 16
			lv := func(x int) uint8 {
				if x == 0 {
					return 0
				}
				return uint8(55 + 40*x)
			}
			return color.NRGBA{lv(n / 36), lv(n / 6 % 6), lv(n % 6), 255}, 2
		default: // greys
			g := uint8(8 + 10*(n-232))
			return color.NRGBA{g, g, g, 255}, 2
		}
	case "2":
		return color.NRGBA{uint8(num(1)), uint8(num(2)), uint8(num(3)), 255}, 4
	}
	return color.NRGBA{}, 1
}

// Highlight marks the spans of the whole text of the parts (byte offsets
// as regexp's FindAllStringIndex gives them, in order) with back behind
// them, and their text in a colour readable on it: what a search found
func Highlight(parts []TextPart, spans [][]int, back color.NRGBA) []TextPart {
	if len(spans) == 0 {
		return parts
	}
	fore := readableOn(back)
	out := make([]TextPart, 0, len(parts)+2*len(spans))
	base, k := 0, 0
	for _, p := range parts {
		s, at := p.Text, base
		for s != "" {
			for k < len(spans) && spans[k][1] <= at {
				k++
			}
			if k == len(spans) || spans[k][0] >= at+len(s) {
				q := p
				q.Text = s
				out = append(out, q)
				break
			}
			a, b := max(spans[k][0], at)-at, min(spans[k][1], at+len(s))-at
			if a > 0 {
				q := p
				q.Text = s[:a]
				out = append(out, q)
			}
			q := p
			q.Text, q.Back, q.Color = s[a:b], back, fore
			out = append(out, q)
			s, at = s[b:], at+b
		}
		base += len(p.Text)
	}
	return out
}
