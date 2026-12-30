//go:build linux

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

// A file dialog is modal over its window: the input of the window is
// dropped while the helper runs and comes back after it; kdialog is made
// transient for the window and placed in its middle
func TestFileDialogModal(t *testing.T) {
	p := &nativeWindow{windowPosX: 100, windowPosY: 50, windowWidth: 1200, windowHeight: 800}
	p.platform.window = 0x6800001
	dir := t.TempDir()
	// A kdialog that tells whether its window takes input: the test sees it from the helper
	os.WriteFile(filepath.Join(dir, "kdialog"), []byte("#!/bin/sh\necho \"$@\"\n"), 0o755)
	t.Setenv("PATH", dir)
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	blocked := false
	var args []string
	err := withHelper(p, func(kind, bin string, attach []string) error {
		blocked = p.inputBlocked()
		args = attach
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !blocked {
		t.Error("the window takes input while its dialog is open")
	}
	if p.inputBlocked() {
		t.Error("the window takes no input after its dialog")
	}
	want := "--attach 109051905 --geometry 900x620+250+140"
	if got := strings.Join(args, " "); got != want {
		t.Errorf("kdialog %q, not %q", got, want)
	}
	// The whole call: the arguments reach kdialog
	out, err := selectDirectoryDialog(p, SelectDirectoryDialogOptions{Title: "T", DefaultDirectory: "/tmp"})
	if err != nil || !strings.HasPrefix(out, want+" --getexistingdirectory /tmp") {
		t.Errorf("kdialog ran with %q (%v)", out, err)
	}
}

// kdialog fills the name in only from an absolute path: without a default
// folder it gets the current one in full
func TestKdialogSaveAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "kdialog")
	os.WriteFile(bin, []byte("#!/bin/sh\necho \"$2\"\n"), 0o755)
	t.Chdir(dir)
	got, err := saveFileDialogKdialog(bin, SaveFileDialogOptions{DefaultFileName: "a.csv"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "a.csv"); got != want {
		t.Errorf("kdialog got %q, want %q", got, want)
	}
}

func TestFileDialogFilters(t *testing.T) {
	fs := []FileDialogFilter{{"Text | and\nmore", []string{"*.txt", "*.md"}}, {"", []string{"*"}}}
	if got := strings.Join(zenityFilterArgs(fs), ";"); got != "--file-filter=Text / and/more | *.txt *.md;--file-filter=*" {
		t.Errorf("%q", got)
	}
	if got := strings.Join(kdialogFilterArgs(fs), ";"); got != "*.txt *.md|Text / and/more\n*|" {
		t.Errorf("%q", got)
	}
}

// Where there is no helper at all the portal is asked; there is none here
func TestFileDialogNoHelper(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent")
	if _, err := openFileDialog(nil, OpenFileDialogOptions{}); !errors.Is(err, ErrNoFileDialog) {
		t.Error(err)
	}
}

func TestPortalAnswer(t *testing.T) {
	uris := map[string]dbus.Variant{"uris": dbus.MakeVariant([]string{"file:///tmp/a%20b", "file:///tmp/%D0%BC"})}
	if got, err := portalAnswer([]any{uint32(0), uris}); err != nil || len(got) != 1 {
		t.Error(got, err)
	}
	for code := range uint32(2) {
		if _, err := portalAnswer([]any{code + 1, uris}); err != errPortalCancelled {
			t.Error("cancelled:", err)
		}
	}
	for _, body := range [][]any{nil, {"?"}, {uint32(0), "?"}} {
		if _, err := portalAnswer(body); err == nil {
			t.Error(body)
		}
	}
	if sig := dbus.SignatureOf(portalOptions("/tmp", "a", []FileDialogFilter{{"T", []string{"*"}}}, true, true)["filters"].Value()).String(); sig != "a(sa(us))" {
		t.Error(sig)
	}
}
