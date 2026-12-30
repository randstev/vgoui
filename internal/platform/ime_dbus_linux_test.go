package platform

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestImeKinds(t *testing.T) {
	for _, x := range []struct {
		env  map[string]string
		want []string
	}{
		{nil, []string{"fcitx", "ibus"}},
		{map[string]string{"XMODIFIERS": "@im=ibus"}, []string{"ibus", "fcitx"}},
		{map[string]string{"GTK_IM_MODULE": "fcitx"}, []string{"fcitx", "ibus"}},
		{map[string]string{"XMODIFIERS": "@im=none"}, nil},
		{map[string]string{"XMODIFIERS": "@im=ibus", "VGOUI_IM": "none"}, nil},
		{map[string]string{"XMODIFIERS": "@im=none", "VGOUI_IM": "ibus"}, []string{"ibus", "fcitx"}},
	} {
		if got := imeKinds(func(k string) string { return x.env[k] }); !slices.Equal(got, x.want) {
			t.Errorf("%v: %v, not %v", x.env, got, x.want)
		}
	}
}

func TestIBusDisplays(t *testing.T) {
	for _, x := range []struct {
		x11, wayland string
		want         []string
	}{
		{":0", "", []string{"unix-0"}},
		{":1.0", "wayland-0", []string{"unix-wayland-0", "unix-1"}},
		{"host:10.0", "", []string{"host-10"}},
		{"", "", nil},
	} {
		if got := ibusDisplays(x.x11, x.wayland); !slices.Equal(got, x.want) {
			t.Errorf("%v: %v", x, got)
		}
	}
}

// The text of a window under a server that answers as told
func TestIme(t *testing.T) {
	var typed, shown string
	var caret int
	w := &nativeWindow{}
	w.onChar = func(r rune) { typed += string(r) }
	w.onCompose = func(s string, at int) { shown, caret = s, at }
	w.platform.textActive = true

	var calls []string
	var took bool
	var fail error
	closed := false
	s := &imeServer{
		path:  "/ic",
		alive: func() bool { return true },
		close: func() { closed = true },
		call: func(_ time.Duration, method string, _ ...any) (bool, error) {
			calls = append(calls, method)
			return took, fail
		},
	}
	old := ime
	defer func() { ime = old }()
	ime.server, ime.target = s, w

	send := func(name string, body ...any) {
		s.signals = append(s.signals, &dbus.Signal{Path: "/ic", Name: "a.b." + name, Body: body})
	}
	text := func(s string) dbus.Variant {
		return dbus.MakeVariant([]any{"IBusText", map[string]dbus.Variant{}, s, dbus.MakeVariant("")})
	}
	key := func() bool { return imeAsk(s, 'a', 38, 0, false, 0) }
	check := func(wantTyped, wantShown string, wantCaret int) {
		t.Helper()
		if typed != wantTyped || shown != wantShown || caret != wantCaret {
			t.Fatalf("%q typed, %q shown, the caret at %d", typed, shown, caret)
		}
		typed = ""
	}

	// IBus counts the caret in characters
	took = true
	send("UpdatePreeditTextWithMode", text("你好"), uint32(1), true, uint32(0))
	if !key() {
		t.Fatal("the key was not taken")
	}
	check("", "你好", 3)
	send("HidePreeditText")
	send("CommitText", text("你好"))
	took = false
	if key() {
		t.Fatal("the key was taken")
	}
	check("你好", "", 0)

	// left unfinished: dropped or kept, as the engine wants
	for _, keep := range []bool{false, true} {
		mode, want := uint32(0), ""
		if keep {
			mode, want = 1, "ab"
		}
		send("UpdatePreeditTextWithMode", text("ab"), uint32(2), true, mode)
		imeDrain(s)
		check("", "ab", 2)
		calls = nil
		w.FinishComposition()
		check(want, "", 0)
		if !reflect.DeepEqual(calls, []string{"Reset"}) {
			t.Fatal(calls)
		}
	}

	// Fcitx counts it in bytes, and sends pieces
	send("UpdateFormattedPreedit", [][]any{{"你", int32(0)}, {"hao", int32(8)}}, int32(3))
	imeDrain(s)
	check("", "你hao", 3)
	send("UpdateFormattedPreedit", [][]any{}, int32(-1))
	send("CommitString", "好")
	imeDrain(s)
	check("好", "", 0)

	// what is not understood is passed by
	send("CommitText", "text")
	send("CommitString")
	send("UpdatePreeditText")
	send("Other", uint32(1))
	imeDrain(s)
	check("", "", 0)

	// no answer: the keys go on, and the server is let alone
	fail = context.DeadlineExceeded
	if key() || ime.rest.After(time.Now()) {
		t.Fatal("the first key")
	}
	if key() || !ime.rest.After(time.Now()) {
		t.Fatal("the second key")
	}
	send("CommitText", text("late"))
	imeDrain(s)
	check("", "", 0)
	// it is gone
	fail = errors.New("gone")
	if key() || ime.server != nil || !closed {
		t.Fatal("the server was not left")
	}
}
