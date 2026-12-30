package platform

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Cocoa runs every window on the main thread, the UI thread: its one shared
// run loop serves them all. The functions posted to it wait in a queue of
// our own, served by a source of the run loop. Not in the main queue of
// dispatch: that one stands still while a function of it runs, and one that
// opens a panel of the system (a file to open) runs until the user is done.

var (
	postedMu sync.Mutex
	posted   []func()

	mainLoop, postedSource uintptr
	cfRunLoopSourceSignal  func(source uintptr)
	cfRunLoopWakeUp        func(loop uintptr)
	// commonModes is kCFRunLoopCommonModes: while a window is resized, a
	// menu or a panel is open too
	commonModes uintptr
)

// loadPosted makes the source; from init, on the main thread
func loadPosted(cf uintptr) {
	var (
		getMain   func() uintptr
		create    func(alloc uintptr, order int, context unsafe.Pointer) uintptr
		addSource func(loop, source, mode uintptr)
	)
	purego.RegisterLibFunc(&getMain, cf, "CFRunLoopGetMain")
	purego.RegisterLibFunc(&create, cf, "CFRunLoopSourceCreate")
	purego.RegisterLibFunc(&addSource, cf, "CFRunLoopAddSource")
	purego.RegisterLibFunc(&cfRunLoopSourceSignal, cf, "CFRunLoopSourceSignal")
	purego.RegisterLibFunc(&cfRunLoopWakeUp, cf, "CFRunLoopWakeUp")
	p, err := purego.Dlsym(cf, "kCFRunLoopCommonModes")
	if err != nil {
		panic(err)
	}
	commonModes = **(**uintptr)(unsafe.Pointer(&p))
	// CFRunLoopSourceContext: version, info, retain, release,
	// copyDescription, equal, hash, schedule, cancel, perform
	var context [10]uintptr
	context[9] = purego.NewCallback(func(uintptr) uintptr {
		runPosted()
		return 0
	})
	mainLoop = getMain()
	postedSource = create(0, 0, unsafe.Pointer(&context)) // it copies the context
	addSource(mainLoop, postedSource, commonModes)
}

func initUIThread() {}

func canOpen() error { return nil }

func isUIThread() bool {
	return isMainThread()
}

func postToUIThread(f func()) {
	postedMu.Lock()
	posted = append(posted, f)
	postedMu.Unlock()
	wakePosted()
}

func wakePosted() {
	cfRunLoopSourceSignal(postedSource)
	cfRunLoopWakeUp(mainLoop)
}

// runPosted runs the functions posted so far, taking them one by one: one
// that runs a loop of its own leaves the rest to it. A function posted
// meanwhile waits for the next turn of the loop.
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
		withAutoreleasePool(f)
	}
	postedMu.Lock()
	left := len(posted) > 0
	postedMu.Unlock()
	if left {
		wakePosted()
	}
}
