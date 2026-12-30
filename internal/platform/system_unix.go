//go:build linux || darwin

package platform

import (
	"errors"
	"os/exec"
	"strings"
)

// runTool starts a program of the system and lets it run; what it was
// given must not look like one of its options
func runTool(tool string, args ...string) error {
	if _, err := exec.LookPath(tool); err != nil {
		return ErrNotSupported
	}
	cmd := exec.Command(tool, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func checkTarget(target string) error {
	if target == "" || strings.HasPrefix(target, "-") {
		return errors.New("platform: can't open " + target)
	}
	return nil
}
