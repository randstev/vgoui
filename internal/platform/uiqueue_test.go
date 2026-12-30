//go:build linux || windows

package platform

import (
	"slices"
	"testing"
)

// A posted function that runs a loop of its own (a file dialog) has the
// functions posted after it run in that loop, in their order; one that
// re-posts itself waits for the next call
func TestRunPostedOrder(t *testing.T) {
	var got []int
	add := func(fs ...func()) {
		postedMu.Lock()
		posted = append(posted, fs...)
		postedMu.Unlock()
	}
	add(func() {
		got = append(got, 1)
		runPosted() // the loop of the dialog
		got = append(got, 9)
	}, func() { got = append(got, 2) }, func() { got = append(got, 3) })
	runPosted()
	if want := []int{1, 2, 3, 9}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	got = nil
	var again func()
	again = func() {
		got = append(got, len(got))
		add(again)
	}
	add(again)
	runPosted()
	if len(got) != 1 {
		t.Errorf("a function that re-posts itself ran %d times", len(got))
	}
	postedMu.Lock()
	posted = nil
	postedMu.Unlock()
}
