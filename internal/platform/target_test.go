//go:build linux || darwin

package platform

import "testing"

func TestTargetNotAnOption(t *testing.T) {
	for _, bad := range []string{"", "-a", "--help"} {
		if checkTarget(bad) == nil {
			t.Errorf("%q is let through", bad)
		}
	}
	for _, good := range []string{"https://example.com/-x", "/home/user/a.txt"} {
		if err := checkTarget(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
}
