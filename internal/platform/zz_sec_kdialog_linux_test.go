//go:build linux

package platform

import "testing"

func TestKdialogDirNotAnOption(t *testing.T) {
	for in, want := range map[string]string{
		"":        ".",
		"/home/a": "/home/a",
		"docs":    "docs",
		"--help":  "./--help",
		"-x":      "./-x",
	} {
		if got := kdialogDir(in); got != want {
			t.Errorf("kdialogDir(%q) = %q, want %q", in, got, want)
		}
	}
}
