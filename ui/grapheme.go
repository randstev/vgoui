package ui

import (
	"unicode"
	"unicode/utf8"
)

// A simplified segmentation into grapheme clusters (what the user sees as
// one character): a base with the marks that follow it, emoji joined by
// ZWJ, variation selectors, skin tones and tags, flags of two regional
// indicators, CR LF. Hangul syllables made of jamo are not joined.

func extends(r rune) bool {
	switch {
	case r == 0x200C || r == 0x200D: // ZWNJ, ZWJ
		return true
	case r >= 0xFE00 && r <= 0xFE0F, r >= 0xE0100 && r <= 0xE01EF: // variation selectors
		return true
	case r >= 0x1F3FB && r <= 0x1F3FF: // skin tones
		return true
	case r >= 0xE0020 && r <= 0xE007F: // tags
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc)
}

func regional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// nextCluster is the end of the cluster that starts at i
func nextCluster(s string, i int) int {
	if i >= len(s) {
		return len(s)
	}
	r, n := utf8.DecodeRuneInString(s[i:])
	i += n
	if r == '\r' && i < len(s) && s[i] == '\n' {
		return i + 1
	}
	if regional(r) {
		if r2, n2 := utf8.DecodeRuneInString(s[i:]); i < len(s) && regional(r2) {
			return i + n2
		}
		return i
	}
	for i < len(s) {
		r2, n2 := utf8.DecodeRuneInString(s[i:])
		if !extends(r2) {
			break
		}
		i += n2
		if r2 == 0x200D && i < len(s) { // ZWJ joins the next character
			_, n3 := utf8.DecodeRuneInString(s[i:])
			i += n3
		}
	}
	return i
}

// prevCluster is the start of the cluster that ends at i
func prevCluster(s string, i int) int {
	if i <= 0 {
		return 0
	}
	// clusters from a little before, up to i
	from := max(0, i-256)
	for from > 0 && !utf8.RuneStart(s[from]) {
		from--
	}
	// regional indicators pair from the start of their run
	for from > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:from])
		if !regional(r) {
			break
		}
		from -= n
	}
	last := from
	for at := from; at < i; {
		last = at
		at = nextCluster(s, at)
		if at > i { // i was inside a cluster: its start
			return last
		}
	}
	return last
}

// clusterStart moves i back to the start of the cluster it is in
func clusterStart(s string, i int) int {
	if i <= 0 || i >= len(s) {
		return min(max(i, 0), len(s))
	}
	if nextCluster(s, prevCluster(s, i)) == i {
		return i
	}
	return prevCluster(s, i)
}
