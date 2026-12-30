package platform

import (
	"image"
	"io"
	"os"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"
)

// Two ends of a wire
func wlPair(t *testing.T) (a, b *wlConn) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	a, b = newWlConn(fds[0]), newWlConn(fds[1])
	t.Cleanup(func() { a.close(); b.close() })
	return a, b
}

func TestWlWire(t *testing.T) {
	a, b := wlPair(t)
	var got []any
	b.handlers[7] = func(m *wlMsg) {
		got = append(got, m.op, m.u32(), m.int(), m.str(), m.fixed(), m.str(), m.int(), m.u32(), m.str())
	}
	a.req(7, 3, uint32(9), -5, "день", wlFixed(-1.5), "abc", 4)
	a.req(8, 1) // to nobody
	a.req(7, 4, uint32(1), 2, "", wlFixed(0), "x", 0)
	a.flush()
	b.dispatch()
	want := []any{3, uint32(9), -5, "день", -1.5, "abc", 4, uint32(0), "", // what is not there reads as nothing
		4, uint32(1), 2, "", 0.0, "x", 0, uint32(0), ""}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v\nnot\n%v", got, want)
	}

	// a file
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	fd, _ := unix.Dup(int(w.Fd()))
	w.Close()
	b.handlers[9] = func(m *wlMsg) {
		f := os.NewFile(uintptr(m.fd()), "pipe")
		f.WriteString("hello " + m.str())
		f.Close()
	}
	a.req(9, 0, "all", wlFd(fd))
	a.flush()
	b.dispatch()
	if data, _ := io.ReadAll(r); string(data) != "hello all" {
		t.Fatalf("%q", data)
	}

	// an event in parts, and a handler that reads events itself
	n := 0
	b.handlers[5] = func(m *wlMsg) {
		n++
		b.dispatch()
	}
	a.req(5, 0)
	a.req(5, 0)
	msg := a.out
	a.out = nil
	for _, part := range [][]byte{msg[:3], msg[3:13], msg[13:]} {
		unix.Write(a.fd, part)
		b.dispatch()
	}
	if n != 2 || b.err != nil {
		t.Fatal(n, b.err)
	}

	// ids are used again once the other side lets them go
	id := b.new(nil)
	a.req(1, 1, id) // delete_id
	a.flush()
	b.dispatch()
	if b.handlers[id] != nil || b.new(nil) != id {
		t.Fatal("the id is not used again")
	}

	// an error is told
	a.req(1, 0, uint32(3), uint32(2), "bad")
	a.flush()
	b.dispatch()
	if b.err == nil {
		t.Fatal("no error")
	}
}

func TestWlWireBroken(t *testing.T) {
	a, b := wlPair(t)
	unix.Write(a.fd, make([]byte, 8)) // a size of 0
	b.dispatch()
	if b.err == nil {
		t.Fatal("no error")
	}
	a, b = wlPair(t)
	a.req(1, 0, uint32(3), uint32(2), "why")
	a.flush()
	unix.Shutdown(a.fd, unix.SHUT_RDWR)
	b.dispatch()
	b.dispatch()
	if b.err == nil || b.err.Error() != "wayland: error 2 of object 3: why" {
		t.Fatal(b.err)
	}
	m := &wlMsg{data: []byte{255, 255, 255, 127, 1}} // an array longer than the event
	if m.bytes() != nil || m.u32() != 0 || m.str() != "" || (&wlMsg{conn: newWlConn(-1)}).fd() != -1 {
		t.Fatal("what is not there was read")
	}
}

func TestWlWanted(t *testing.T) {
	for _, x := range []struct {
		env  map[string]string
		want bool
	}{
		{map[string]string{}, false},
		{map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"}, false},
		{map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, true},
		{map[string]string{"WAYLAND_DISPLAY": "wayland-0", "VGOUI_WAYLAND": "0"}, false},
		{map[string]string{"DISPLAY": ":0", "VGOUI_WAYLAND": "1"}, true},
	} {
		if got := wlWanted(func(k string) string { return x.env[k] }); got != x.want {
			t.Errorf("%v: %v", x.env, got)
		}
	}
}

func TestWlFramePart(t *testing.T) {
	c := &nativeWindow{}
	c.platform.allowMaximize, c.platform.allowMinimize = true, true
	w := &wlWindow{c: c, w: 300, h: 200}
	f := &wlFrame{w: w}
	const e = wlEdge
	for _, x := range []struct{ x, y, want int }{
		{e + 100, e + 15, wlTitleBar},
		{e + 299, e + 15, wlClose},
		{e + 299, e + 1, wlClose}, // not the edge: the button reaches it
		{e + 300 - wlButton - 1, e + 15, wlMaximize},
		{e + 300 - 2*wlButton - 1, e + 15, wlMinimize},
		{e + 100, e - 2, wlEdges + 1},
		{e + 100, e + 1, wlEdges + 1},
		{e + 100, e + wlTitle + 201, wlEdges + 2},
		{e - 1, e + 100, wlEdges + 4},
		{e + 301, e + 100, wlEdges + 8},
		{e - 1, e - 1, wlEdges + 5},
		{e + 301, e + wlTitle + 201, wlEdges + 10},
		{e + 301, e + 5, wlEdges + 9},
		{e + 100, e + wlTitle + 50, wlNowhere},
	} {
		if got := f.part(x.x, x.y); got != x.want {
			t.Errorf("at %d,%d: %d, not %d", x.x, x.y, got, x.want)
		}
		if got := f.part(x.x, x.y); got >= wlEdges && wlEdgeCursors[got-wlEdges] == 0 {
			t.Errorf("no cursor of %d", got)
		}
	}
	w.maximized = true // no edges
	if f.part(299, 0) != wlClose || f.part(0, 0) != wlTitleBar {
		t.Error("of a maximized window")
	}
	w.maximized, c.platform.dialog = false, true
	if f.part(e+300-wlButton-1, e+15) != wlTitleBar || f.part(e-1, e+100) != wlNowhere {
		t.Error("of a dialog")
	}
}

func TestWlTouch(t *testing.T) {
	a := image.Rect(0, 0, 100, 100)
	for _, x := range []struct {
		r    image.Rectangle
		want bool
	}{
		{image.Rect(10, 10, 20, 20), true},
		{image.Rect(10, 100, 20, 120), true}, // side by side
		{image.Rect(10, 103, 20, 120), false},
		{image.Rect(-20, 0, -1, 20), false},
	} {
		if wlTouch(a, x.r) != x.want || wlTouch(x.r, a) != x.want {
			t.Error(x.r)
		}
	}
}

func TestXkb(t *testing.T) {
	if !loadXkb() {
		t.Skip("no libxkbcommon here")
	}
	const text = `xkb_keymap {
xkb_keycodes { minimum = 8; maximum = 255; <AD01> = 24; <LFSH> = 50; };
xkb_types { type "TWO" { modifiers = Shift; map[Shift] = Level2; level_name[Level1] = "a"; level_name[Level2] = "b"; };
            type "ONE_LEVEL" { modifiers = none; level_name[Level1] = "a"; }; };
xkb_compatibility { interpret Shift_L { action = SetMods(modifiers=Shift); }; };
xkb_symbols { key <AD01> { type = "TWO", [ Cyrillic_shorti, Cyrillic_SHORTI ] }; };
};`
	fd, err := unix.MemfdCreate("keymap", 0)
	if err != nil {
		t.Fatal(err)
	}
	data := append([]byte(text), 0)
	unix.Write(fd, data)
	var k wlKeymap
	if s, _, _ := k.press(24); s != "" {
		t.Fatal("without a layout", s)
	}
	k.load(fd, len(data))
	if k.state == nil {
		t.Fatal("the layout was not taken")
	}
	if s, _, _ := k.press(24); s != "й" {
		t.Fatalf("%q", s)
	}
	k.update(1, 0, 0, 0)
	if s, _, _ := k.press(24); s != "Й" || !modifiersOf(k.mods()).Shift {
		t.Fatalf("%q, %b", s, k.mods())
	}
	k.load(-1, 5) // nothing changes
	if s, _, _ := k.press(24); s != "Й" {
		t.Fatalf("%q", s)
	}
}

func TestWlFade(t *testing.T) {
	pix := []uint32{0xFFFFFFFF, 0xFF804020, 0x00000000, 0xFF000000}
	fadePixels(pix, 4, image.Rect(0, 0, 4, 1), 255)
	if want := []uint32{0xFFFFFFFF, 0xFF804020, 0, 0xFF000000}; !reflect.DeepEqual(pix, want) {
		t.Fatalf("%#x", pix)
	}
	fadePixels(pix, 4, image.Rect(0, 0, 3, 1), 128)
	if want := []uint32{0x80808080, 0x80402010, 0, 0xFF000000}; !reflect.DeepEqual(pix, want) {
		t.Fatalf("%#x", pix)
	}
	fadePixels(pix, 4, image.Rect(0, 0, 4, 1), 0)
	if want := []uint32{0, 0, 0, 0}; !reflect.DeepEqual(pix, want) {
		t.Fatalf("%#x", pix)
	}
}
