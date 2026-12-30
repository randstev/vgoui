package ui

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A server imports the library on a machine without a display: nothing of X11
// is loaded, and Run returns an error instead of ending the program
func TestNoDisplay(t *testing.T) {
	if os.Getenv("VGOUI_TEST_CHILD") == "1" {
		maps, _ := os.ReadFile("/proc/self/maps")
		if strings.Contains(string(maps), "libX11") {
			t.Error("libX11 is loaded by the import")
		}
		if CanOpen() == nil {
			t.Error("CanOpen: no error")
		}
		if Run(Options{Title: "x"}, func(u *Ctx) {}) == nil {
			t.Error("Run: no error")
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestNoDisplay$", "-test.v")
	for _, e := range os.Environ() {
		switch name, _, _ := strings.Cut(e, "="); name {
		case "DISPLAY", "WAYLAND_DISPLAY", "WAYLAND_SOCKET", "VGOUI_WAYLAND", "DBUS_SESSION_BUS_ADDRESS":
		default:
			cmd.Env = append(cmd.Env, e)
		}
	}
	cmd.Env = append(cmd.Env, "VGOUI_TEST_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestNoDisplay") {
		t.Fatalf("%v\n%s", err, out)
	}
}
