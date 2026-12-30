package ui

import "testing"

func TestClusters(t *testing.T) {
	cases := []struct {
		s     string
		parts []string
	}{
		{"abc", []string{"a", "b", "c"}},
		{"éx", []string{"é", "x"}},       // e + combining acute
		{"👍🏽!", []string{"👍🏽", "!"}},       // skin tone
		{"👨‍👩‍👧x", []string{"👨‍👩‍👧", "x"}}, // ZWJ family
		{"🇫🇷🇩🇪", []string{"🇫🇷", "🇩🇪"}},     // two flags
		{"❤️a", []string{"❤️", "a"}},       // variation selector
		{"мир", []string{"м", "и", "р"}},
	}
	for _, tc := range cases {
		var got []string
		for i := 0; i < len(tc.s); {
			j := nextCluster(tc.s, i)
			got = append(got, tc.s[i:j])
			i = j
		}
		if len(got) != len(tc.parts) {
			t.Fatalf("%q: %q", tc.s, got)
		}
		for k := range got {
			if got[k] != tc.parts[k] {
				t.Fatalf("%q: %q", tc.s, got)
			}
		}
		// backwards gives the same boundaries
		var back []string
		for i := len(tc.s); i > 0; {
			j := prevCluster(tc.s, i)
			back = append([]string{tc.s[j:i]}, back...)
			i = j
		}
		for k := range back {
			if back[k] != tc.parts[k] {
				t.Fatalf("%q backwards: %q", tc.s, back)
			}
		}
	}
	if clusterStart("👍🏽!", 5) != 0 {
		t.Fatal("clusterStart inside a cluster")
	}
}
