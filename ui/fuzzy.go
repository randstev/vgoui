package ui

import (
	"slices"
	"unicode"
	"unicode/utf8"
)

// Fuzzy matching: the letters of a query found in order in a text, as a
// command palette or a quick open of files finds what is typed ("fsv"
// finds "File: Save").

// Fuzzy tells how well query matches text: 0 if its letters are not all in
// text in their order (case aside), else a score that is higher for letters
// at the starts of words, after a "/" and in runs. at are the byte offsets
// in text of the letters matched, for MatchLabel. An empty query matches
// every text with the score 1.
func Fuzzy(query, text string) (score int, at []int) {
	if query == "" {
		return 1, nil
	}
	var q, qo []rune // the query in lower case, and as typed
	for _, r := range query {
		if r != ' ' {
			q, qo = append(q, unicode.ToLower(r)), append(qo, r)
		}
	}
	if len(q) == 0 {
		return 1, nil
	}
	var t []rune
	var offs []int
	for i, r := range text {
		t = append(t, r)
		offs = append(offs, i)
	}
	m, n := len(q), len(t)
	if m > n {
		return 0, nil
	}
	// a quick test first: are the letters there at all
	k := 0
	for _, r := range t {
		if k < m && unicode.ToLower(r) == q[k] {
			k++
		}
	}
	if k < m {
		return 0, nil
	}
	const none = -1 << 30
	bonus := make([]int, n)
	for j := range t {
		bonus[j] = fuzzyBonus(t, j)
	}
	// best[i][j]: the best score of q[:i+1] with q[i] on t[j]; from[i][j]
	// the place of q[i-1] then
	best := make([]int, m*n)
	from := make([]int32, m*n)
	for i := range best {
		best[i] = none
	}
	for i := 0; i < m; i++ {
		run, runAt := none, int32(-1) // the best of row i-1 left of j-1, less the gap
		for j := i; j < n; j++ {
			if i > 0 && j >= 2 {
				run -= 1
				if v := best[(i-1)*n+j-2]; v != none && v-3 > run {
					run, runAt = v-3, int32(j-2)
				}
			}
			if unicode.ToLower(t[j]) != q[i] {
				continue
			}
			s := 16 + bonus[j]
			if t[j] == qo[i] && unicode.IsUpper(qo[i]) {
				s += 2 // a capital typed is meant
			}
			if i == 0 {
				best[j] = s - min(j, 12) // nearer the start is better
				from[j] = -1
				continue
			}
			v, f := none, int32(-1)
			if p := best[(i-1)*n+j-1]; p != none {
				v, f = p+s+5, int32(j-1) // in a run
			}
			if run != none && run+s > v {
				v, f = run+s, runAt
			}
			best[i*n+j], from[i*n+j] = v, f
		}
	}
	end, top := -1, none
	for j := m - 1; j < n; j++ {
		if v := best[(m-1)*n+j]; v > top {
			top, end = v, j
		}
	}
	if end < 0 {
		return 0, nil
	}
	at = make([]int, m)
	for i, j := m-1, int32(end); i >= 0; i-- {
		at[i] = offs[j]
		j = from[i*n+int(j)]
	}
	return max(top, 1), at
}

// fuzzyBonus is what a letter at t[j] is worth more: the start of the text
// or of a word, of a name in a path, a capital in camelCase
func fuzzyBonus(t []rune, j int) int {
	if j == 0 {
		return 12
	}
	p, r := t[j-1], t[j]
	switch {
	case p == '/' || p == '\\':
		return 11
	case p == ' ' || p == '_' || p == '-' || p == '.' || p == ':' || p == '(' || p == '[':
		return 10
	case unicode.IsLower(p) && unicode.IsUpper(r):
		return 10
	case !unicode.IsLetter(p) && !unicode.IsDigit(p) && (unicode.IsLetter(r) || unicode.IsDigit(r)):
		return 6
	}
	return 0
}

// FuzzyMatch is a text found by FuzzyFind: its index, its score and where
// its letters are
type FuzzyMatch struct {
	Index int
	Score int
	At    []int
}

// FuzzyFind matches query against n texts and returns those that match,
// the best first (the earlier first among equals)
func FuzzyFind(query string, n int, text func(i int) string) []FuzzyMatch {
	var out []FuzzyMatch
	for i := range n {
		if s, at := Fuzzy(query, text(i)); s > 0 {
			out = append(out, FuzzyMatch{i, s, at})
		}
	}
	slices.SortStableFunc(out, func(a, b FuzzyMatch) int { return b.Score - a.Score })
	return out
}

// MatchLabel shows text as a Label with the letters at the byte offsets
// at (from Fuzzy) in bold, in the accent colour: what a search matched
func (c *Ctx) MatchLabel(text string, at []int) {
	th := &c.theme
	hl := th.Accent
	if c.nx.look != nil && c.nx.look.Accent.A > 0 {
		hl = c.nx.look.Accent
	}
	parts := make([]TextPart, 0, 2*len(at)+1)
	k, from := 0, 0
	for from < len(text) {
		if k < len(at) && at[k] == from {
			_, size := utf8.DecodeRuneInString(text[from:])
			to := from + size
			for k++; k < len(at) && at[k] == to; k++ { // a run in one part
				_, size = utf8.DecodeRuneInString(text[to:])
				to += size
			}
			parts = append(parts, TextPart{Text: text[from:to], Style: Bold, Color: hl})
			from = to
			continue
		}
		to := len(text)
		for k < len(at) && at[k] < from {
			k++
		}
		if k < len(at) {
			to = at[k]
		}
		parts = append(parts, TextPart{Text: text[from:to]})
		from = to
	}
	if c.nx.maxW == 0 {
		c.nx.maxW = 1 << 16 // a line, not a paragraph of 360
	}
	i := c.add(kRich, "#match", 0) // takes no pointer: a click is the row's
	n := &c.rec.nodes[i]
	n.ext = &richView{parts: parts}
	n.text = text
}
