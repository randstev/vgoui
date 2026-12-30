//go:build linux || windows

package platform

import "sync"

// The functions posted to the UI thread (see Post). The platform event loop
// runs them when wakeUIThread wakes it: Linux polls a pipe next to the X
// connection, Windows handles a message sent to a hidden window.
var (
	postedMu sync.Mutex
	posted   []func()
)

func postToUIThread(f func()) {
	postedMu.Lock()
	posted = append(posted, f)
	postedMu.Unlock()
	wakeUIThread()
}

// runPosted runs the functions posted so far, in their order. UI thread
// only. They are taken one by one: one that runs a loop of its own (a file
// dialog) leaves the rest to that loop, in order, and nothing waits for the
// dialog. As many as there were at the start are run at most, so a function
// that keeps re-posting itself can't lock the event loop up: one posted
// meanwhile woke the loop for the next call.
func runPosted() {
	postedMu.Lock()
	n := len(posted)
	postedMu.Unlock()
	for range n {
		postedMu.Lock()
		if len(posted) == 0 {
			postedMu.Unlock()
			return
		}
		f := posted[0]
		posted[0] = nil
		posted = posted[1:]
		postedMu.Unlock()
		f()
	}
}
