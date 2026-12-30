//go:build linux

package platform

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// HTML copied here is offered to other applications of X11 as the target
// text/html beside the text, as browsers offer it. Needs an X server, see
// needX.
func TestClipboardServesHTML(t *testing.T) {
	needX(t)
	if _, _, err := clipboardWindow(); err != nil {
		t.Fatal(err)
	}
	html := "<b>жирный</b>"
	if err := clipboardSet([]ClipboardItem{{MIMEText, []byte("жирный")}, {MIMEHTML, []byte(html)}}); err != nil {
		t.Fatal(err)
	}
	d2 := xOpenDisplay(0)
	if d2 == 0 {
		t.Fatal("no display")
	}
	defer xCloseDisplay(d2)
	win := xCreateWindow(d2, xRootWindow(d2, xDefaultScreen(d2)), 0, 0, 1, 1, 0, 0, xInputOnly, 0, 0, nil)
	intern := func(s string) uintptr { return xInternAtom(d2, s, xFalse) }
	prop := intern("VGOUI_TEST_PROP")

	// convert asks this application for the target, as another one pastes
	convert := func(target uintptr) (data []byte, format int32, n uintptr) {
		t.Helper()
		xConvertSelection(d2, intern("CLIPBOARD"), target, prop, win, xCurrentTime)
		xFlush(d2)
		var ev xEvent
		for deadline := time.Now().Add(5 * time.Second); ; {
			for xPending(xDisplay) > 0 {
				var e xEvent
				xNextEvent(xDisplay, unsafe.Pointer(&e))
				processClipboardEvent(&e)
			}
			if xCheckTypedWindowEvent(d2, win, xSelectionNotify, unsafe.Pointer(&ev)) != 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("no answer")
			}
			time.Sleep(time.Millisecond)
		}
		if (*xSelectionEvent)(unsafe.Pointer(&ev)).Property != prop {
			t.Fatalf("target %d refused", target)
		}
		var typ, after uintptr
		var p unsafe.Pointer
		if xGetWindowProperty(d2, win, prop, 0, 1<<16, xTrue, xAnyPropertyType, unsafe.Pointer(&typ),
			unsafe.Pointer(&format), unsafe.Pointer(&n), unsafe.Pointer(&after), unsafe.Pointer(&p)) != xSuccess || p == nil {
			t.Fatal("no property")
		}
		defer xFree(p)
		size := int(n)
		if format == 32 {
			size *= int(unsafe.Sizeof(uintptr(0)))
		}
		return slices.Clone(unsafe.Slice((*byte)(p), size)), format, n
	}

	data, format, n := convert(intern("TARGETS"))
	if format != 32 {
		t.Fatalf("TARGETS of format %d", format)
	}
	targets := unsafe.Slice((*uintptr)(unsafe.Pointer(&data[0])), int(n))
	for _, name := range []string{"TARGETS", "UTF8_STRING", MIMEHTML} {
		if !slices.Contains(targets, intern(name)) {
			t.Errorf("TARGETS lacks %s", name)
		}
	}
	if data, _, _ := convert(intern(MIMEHTML)); string(data) != html {
		t.Errorf("text/html %q", data)
	}
	if data, _, _ := convert(intern("UTF8_STRING")); string(data) != "жирный" {
		t.Errorf("UTF8_STRING %q", data)
	}
}

// HTML of another application comes as its target text/html, in parts too
// (INCR). Needs an X server, see needX.
func TestClipboardReadsHTMLInParts(t *testing.T) {
	needX(t)
	if _, _, err := clipboardWindow(); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	defer close(stop)
	go incrOwnerOf(t, MIMEHTML, func(i int) ([]byte, time.Duration, bool) {
		return []byte("<p>" + strings.Repeat("x", 1000) + "</p>"), 0, i < 3
	}, stop)
	time.Sleep(300 * time.Millisecond)
	data, ok, err := clipboardGet(MIMEHTML)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if want := strings.Repeat("<p>"+strings.Repeat("x", 1000)+"</p>", 3); string(data) != want {
		t.Errorf("%d bytes, want %d", len(data), len(want))
	}
}
