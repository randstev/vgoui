//go:build linux

package platform

import (
	"slices"
	"testing"
	"time"
	"unsafe"
)

// The pairs of MULTIPLE: each target is converted to its property, a pair
// refused gets None as its property, an odd atom at the end is no pair.
func TestConvertPairs(t *testing.T) {
	var asked [][2]uintptr
	convert := func(target, property uintptr) bool {
		asked = append(asked, [2]uintptr{target, property})
		return target != 7
	}
	out, refused := convertPairs([]uintptr{5, 50, 7, 70, 6, xNone, 9}, convert)
	if !refused {
		t.Error("a refused pair is not told")
	}
	if want := []uintptr{5, 50, 7, xNone, 6, xNone}; !slices.Equal(out, want) {
		t.Errorf("pairs %v, want %v", out, want)
	}
	if want := [][2]uintptr{{5, 50}, {7, 70}}; !slices.Equal(asked, want) {
		t.Errorf("converted %v, want %v (none without a property)", asked, want)
	}
	out, refused = convertPairs([]uintptr{5, 50}, func(uintptr, uintptr) bool { return true })
	if refused || !slices.Equal(out, []uintptr{5, 50}) {
		t.Errorf("all served: %v, refused %v", out, refused)
	}
}

// MULTIPLE is offered with the data, and is not among the targets a
// clipboard manager is asked to keep
func TestClipboardTargetsListMultiple(t *testing.T) {
	c := clipboardState{targets: 1, multiple: 2, utf8: 3, plain: 4, textAtom: 5,
		hasText: true, items: map[uintptr][]byte{9: {1}}}
	all := c.targetAtoms()
	for _, atom := range []uintptr{1, 2, 3, 9} {
		if !slices.Contains(all, atom) {
			t.Errorf("TARGETS %v lacks %d", all, atom)
		}
	}
	kept := c.dataTargets()
	if slices.Contains(kept, 1) || slices.Contains(kept, 2) || !slices.Contains(kept, 9) || !slices.Contains(kept, 3) {
		t.Errorf("SAVE_TARGETS %v", kept)
	}
}

// A clipboard manager asks for the formats to keep with MULTIPLE: each pair
// is served, the one of a format not offered is refused in the list.
// Needs an X server, see needX.
func TestClipboardServesMultiple(t *testing.T) {
	needX(t)
	if _, _, err := clipboardWindow(); err != nil {
		t.Fatal(err)
	}
	if err := clipboardSet([]ClipboardItem{{MIMEText, []byte("kept")}}); err != nil {
		t.Fatal(err)
	}
	d2 := xOpenDisplay(0)
	if d2 == 0 {
		t.Fatal("no display")
	}
	defer xCloseDisplay(d2)
	root := xRootWindow(d2, xDefaultScreen(d2))
	win := xCreateWindow(d2, root, 0, 0, 1, 1, 0, 0, xInputOnly, 0, 0, nil)
	intern := func(s string) uintptr { return xInternAtom(d2, s, xFalse) }
	multiple, list := intern("MULTIPLE"), intern("VGOUI_TEST_LIST")
	p1, p2 := intern("VGOUI_TEST_P1"), intern("VGOUI_TEST_P2")
	pairs := []uintptr{intern("UTF8_STRING"), p1, intern("image/x-none"), p2}
	xChangeProperty(d2, win, list, intern("ATOM_PAIR"), 32, xPropModeReplace, unsafe.Pointer(&pairs[0]), int32(len(pairs)))
	xConvertSelection(d2, intern("CLIPBOARD"), multiple, list, win, xCurrentTime)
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
	if p := (*xSelectionEvent)(unsafe.Pointer(&ev)).Property; p != list {
		t.Fatalf("answered with property %d, want %d", p, list)
	}
	read := func(prop uintptr) ([]uintptr, []byte) {
		var typ uintptr
		var format int32
		var n, after uintptr
		var data unsafe.Pointer
		if xGetWindowProperty(d2, win, prop, 0, 1<<16, xFalse, xAnyPropertyType, unsafe.Pointer(&typ),
			unsafe.Pointer(&format), unsafe.Pointer(&n), unsafe.Pointer(&after), unsafe.Pointer(&data)) != xSuccess || data == nil {
			return nil, nil
		}
		defer xFree(data)
		if format == 32 {
			return slices.Clone(unsafe.Slice((*uintptr)(data), int(n))), nil
		}
		return nil, slices.Clone(unsafe.Slice((*byte)(data), int(n)))
	}
	if got, _ := read(list); !slices.Equal(got, []uintptr{pairs[0], p1, pairs[2], xNone}) {
		t.Errorf("pairs %v", got)
	}
	if _, text := read(p1); string(text) != "kept" {
		t.Errorf("text %q", text)
	}
}

// A request for a selection no longer served (the files of a drag that
// ended) is refused, so the requestor does not wait for ever. Needs an X
// server, see needX.
func TestUnservedSelectionRefused(t *testing.T) {
	needX(t)
	if _, _, err := clipboardWindow(); err != nil {
		t.Fatal(err)
	}
	selection := xInternAtom(xDisplay, "VGOUI_TEST_SELECTION", xFalse)
	owner := xCreateWindow(xDisplay, xRootWindow(xDisplay, xScreen), 0, 0, 1, 1, 0, 0, xInputOnly, 0, 0, nil)
	defer xDestroyWindow(xDisplay, owner)
	xSetSelectionOwner(xDisplay, selection, owner, xCurrentTime)
	xFlush(xDisplay)

	d2 := xOpenDisplay(0)
	if d2 == 0 {
		t.Fatal("no display")
	}
	defer xCloseDisplay(d2)
	win := xCreateWindow(d2, xRootWindow(d2, xDefaultScreen(d2)), 0, 0, 1, 1, 0, 0, xInputOnly, 0, 0, nil)
	xConvertSelection(d2, selection, xInternAtom(d2, "text/uri-list", xFalse), xInternAtom(d2, "VGOUI_TEST_P", xFalse), win, xCurrentTime)
	xFlush(d2)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		for xPending(xDisplay) > 0 {
			var e xEvent
			xNextEvent(xDisplay, unsafe.Pointer(&e))
			processClipboardEvent(&e)
		}
		var ev xEvent
		if xCheckTypedWindowEvent(d2, win, xSelectionNotify, unsafe.Pointer(&ev)) != 0 {
			if p := (*xSelectionEvent)(unsafe.Pointer(&ev)).Property; p != xNone {
				t.Errorf("property %d, want None", p)
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the request was not answered")
}
