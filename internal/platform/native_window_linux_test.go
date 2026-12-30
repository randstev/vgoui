//go:build linux

package platform

import (
	"slices"
	"testing"
)

// The states asked for before the first map are kept together, each once,
// and those of a maximized window join them
func TestInitialWMStates(t *testing.T) {
	var s []uintptr
	s = withWMState(s, 10, true) // modal
	s = withWMState(s, 11, true) // fullscreen
	s = withWMState(s, 11, true)
	s = withWMState(s, 12, true) // above
	s = withWMState(s, 12, false)
	if !slices.Equal(s, []uintptr{10, 11}) {
		t.Errorf("kept %v", s)
	}
	got := initialWMStates(s, true, 20, 21)
	if !slices.Equal(got, []uintptr{10, 11, 20, 21}) {
		t.Errorf("written %v", got)
	}
	if !slices.Equal(s, []uintptr{10, 11}) {
		t.Errorf("the kept ones changed: %v", s)
	}
	if got := initialWMStates(nil, false, 20, 21); len(got) != 0 {
		t.Errorf("nothing asked: %v", got)
	}
}
