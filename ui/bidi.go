package ui

import (
	"unicode"

	"golang.org/x/text/unicode/bidi"
)

// The order of a text that has Hebrew, Arabic and the like: the rules of
// Unicode (UAX #9) without the explicit embeddings, which are only
// invisible characters here. The direction of a line is that of its first
// letter with one.

// rtlRune tells whether the rune is of a right-to-left script
func rtlRune(r rune) bool {
	return r >= 0x590 && r < 0x900 || r >= 0xFB1D && r < 0xFE00 || r >= 0xFE70 && r < 0xFEFF ||
		r >= 0x10800 && r < 0x11000 || r >= 0x1E800 && r < 0x1F000
}

// hasRTL tells whether the order of the text differs from that of its bytes
func hasRTL(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0xD6 { // U+0590 and on start with no less
			for _, r := range s[i:] {
				if rtlRune(r) {
					return true
				}
			}
			return false
		}
	}
	return false
}

// bidiLevels are the levels of the runes: an odd one goes right to left
func bidiLevels(rs []rune) []int8 {
	n := len(rs)
	cls := make([]bidi.Class, n)
	base := int8(-1)
	for i, r := range rs {
		p, _ := bidi.LookupRune(r)
		k := p.Class()
		switch k {
		case bidi.BN, bidi.LRO, bidi.RLO, bidi.LRE, bidi.RLE, bidi.PDF, bidi.LRI, bidi.RLI, bidi.FSI, bidi.PDI:
			k = bidi.NSM // as what is before it
		}
		if base < 0 {
			switch k {
			case bidi.L:
				base = 0
			case bidi.R, bidi.AL:
				base = 1
			}
		}
		cls[i] = k
	}
	base = max(base, 0)
	dir := func(lv int8) bidi.Class {
		if lv&1 != 0 {
			return bidi.R
		}
		return bidi.L
	}
	sos := dir(base)
	orig := append([]bidi.Class(nil), cls...)

	// the weak ones: W1-W7
	prev, strong := sos, sos
	for i, k := range cls {
		if k == bidi.NSM {
			k = prev
		}
		prev = k
		switch k {
		case bidi.L, bidi.R, bidi.AL:
			strong = k
		case bidi.EN:
			if strong == bidi.AL {
				k = bidi.AN
			}
		}
		cls[i] = k
	}
	for i, k := range cls {
		if k == bidi.AL {
			cls[i] = bidi.R
		}
		if i > 0 && i+1 < n && cls[i-1] == cls[i+1] &&
			(cls[i-1] == bidi.EN && (k == bidi.ES || k == bidi.CS) || cls[i-1] == bidi.AN && k == bidi.CS) {
			cls[i] = cls[i-1]
		}
	}
	for i := 0; i < n; i++ {
		if cls[i] != bidi.ET {
			continue
		}
		j := i
		for j < n && cls[j] == bidi.ET {
			j++
		}
		if i > 0 && cls[i-1] == bidi.EN || j < n && cls[j] == bidi.EN {
			for k := i; k < j; k++ {
				cls[k] = bidi.EN
			}
		}
		i = j - 1
	}
	strong = sos
	for i, k := range cls {
		switch k {
		case bidi.L, bidi.R:
			strong = k
		case bidi.EN:
			if strong == bidi.L {
				cls[i] = bidi.L
			}
		case bidi.ES, bidi.ET, bidi.CS, bidi.S, bidi.B, bidi.WS:
			cls[i] = bidi.ON
		}
	}

	// the brackets: N0
	side := func(k bidi.Class) bidi.Class {
		switch k {
		case bidi.L:
			return bidi.L
		case bidi.R, bidi.EN, bidi.AN:
			return bidi.R
		}
		return bidi.ON
	}
	var open []int
	for i, r := range rs {
		if cls[i] != bidi.ON {
			continue
		}
		switch r {
		case '(', '[', '{':
			open = append(open, i)
		case ')', ']', '}':
			for k := len(open) - 1; k >= 0; k-- {
				if mirrored(rs[open[k]]) != r {
					continue
				}
				o := open[k]
				open = open[:k]
				same, other := false, false
				for _, in := range cls[o+1 : i] {
					switch side(in) {
					case bidi.ON:
					case sos:
						same = true
					default:
						other = true
					}
				}
				to := sos
				if !same && other {
					for k := o - 1; k >= 0; k-- {
						if d := side(cls[k]); d != bidi.ON {
							to = d
							break
						}
					}
				}
				if same || other {
					cls[o], cls[i] = to, to
				}
				break
			}
		}
	}

	// the neutral ones, N1 and N2, and the levels
	levels := make([]int8, n)
	for i := 0; i < n; i++ {
		if cls[i] != bidi.ON {
			continue
		}
		j := i
		for j < n && cls[j] == bidi.ON {
			j++
		}
		a, b := sos, sos
		if i > 0 {
			a = side(cls[i-1])
		}
		if j < n {
			b = side(cls[j])
		}
		if a != b {
			a = sos
		}
		for k := i; k < j; k++ {
			cls[k] = a
		}
		i = j - 1
	}
	for i, k := range cls {
		lv := base
		switch {
		case k == bidi.R && lv == 0, k == bidi.L && lv == 1:
			lv++
		case k == bidi.EN || k == bidi.AN:
			lv = 2
		}
		levels[i] = lv
	}
	// the spaces at the end stay there: L1
	for i := n - 1; i >= 0 && (orig[i] == bidi.WS || orig[i] == bidi.S || orig[i] == bidi.B || orig[i] == bidi.NSM && !unicode.IsMark(rs[i])); i-- {
		levels[i] = base
	}
	return levels
}

// mirrored is the rune as it is shown right to left
func mirrored(r rune) rune {
	switch r {
	case '(':
		return ')'
	case ')':
		return '('
	case '[':
		return ']'
	case ']':
		return '['
	case '{':
		return '}'
	case '}':
		return '{'
	case '<':
		return '>'
	case '>':
		return '<'
	case '«':
		return '»'
	case '»':
		return '«'
	}
	return r
}

// visualOrder is the order the runs of the levels are shown in, from the left
func visualOrder(levels []int8) []int {
	order := make([]int, len(levels))
	top := int8(0)
	for i, lv := range levels {
		order[i] = i
		top = max(top, lv)
	}
	for lv := top; lv > 0; lv-- {
		for i := 0; i < len(order); i++ {
			j := i
			for j < len(order) && levels[order[j]] >= lv {
				j++
			}
			for a, b := i, j-1; a < b; a, b = a+1, b-1 {
				order[a], order[b] = order[b], order[a]
			}
			if j > i {
				i = j
			}
		}
	}
	return order
}

// rtlAt tells whether the caret at the byte i is in a right-to-left part:
// the left arrow goes on there
func rtlAt(s string, i int) bool {
	if !hasRTL(s) {
		return false
	}
	rs := []rune(s)
	k := len([]rune(s[:i])) - 1
	return bidiLevels(rs)[max(k, 0)]&1 != 0
}

// --- Arabic letters joined ---------------------------------------------

// arabicForms: the letter, its first presentation form (alone, at the end,
// at the start, in the middle) and how many it has
var arabicForms = func() map[rune][2]rune {
	m := map[rune][2]rune{}
	at := rune(0xFE80)
	for r := rune(0x621); r <= 0x64A; r++ {
		k := rune(4)
		switch r {
		case 0x621:
			k = 1
		case 0x622, 0x623, 0x624, 0x625, 0x627, 0x629, 0x62F, 0x630, 0x631, 0x632, 0x648, 0x649:
			k = 2
		case 0x63B, 0x63C, 0x63D, 0x63E, 0x63F, 0x640:
			continue
		}
		m[r] = [2]rune{at, k}
		at += k
	}
	m[0x67E], m[0x686], m[0x698] = [2]rune{0xFB56, 4}, [2]rune{0xFB7A, 4}, [2]rune{0xFB8A, 2}
	m[0x6A9], m[0x6AF], m[0x6CC] = [2]rune{0xFB8E, 4}, [2]rune{0xFB92, 4}, [2]rune{0xFBFC, 4}
	return m
}()

// joinArabic gives the letters the forms they have in a word; has tells
// whether there is a glyph
func joinArabic(rs []rune, has func(r rune) bool) []rune {
	out := append([]rune(nil), rs...)
	near := func(i, d int) rune {
		for i += d; i >= 0 && i < len(rs); i += d {
			if !unicode.Is(unicode.Mn, rs[i]) {
				return rs[i]
			}
		}
		return 0
	}
	for i, r := range rs {
		f, ok := arabicForms[r]
		if !ok {
			continue
		}
		p, n := near(i, -1), near(i, 1)
		before := arabicForms[p][1] == 4 || p == 0x640 || p == 0x200D
		after := arabicForms[n][1] >= 2 || n == 0x640 || n == 0x200D
		form := f[0]
		switch {
		case f[1] == 4 && before && after:
			form += 3
		case f[1] == 4 && after:
			form += 2
		case f[1] >= 2 && before:
			form++
		}
		if has(form) {
			out[i] = form
		}
	}
	return out
}
