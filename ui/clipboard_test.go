package ui

import (
	"slices"
	"testing"

	"github.com/randstev/vgoui/internal/platform"
)

func TestClipboardItems(t *testing.T) {
	platform.SetHeadless()
	html := []byte("<b>bold</b>")
	if err := SetClipboardItems(ClipboardItem{"text/plain", []byte("bold")}, ClipboardItem{MIMEHTML, html},
		ClipboardItem{"application/x-own", []byte{1, 2}}); err != nil {
		t.Fatal(err)
	}
	html[0] = 'X' // the clipboard keeps its own copy
	formats, err := ClipboardFormats()
	if err != nil || !slices.Equal(formats, []string{MIMEText, MIMEHTML, "application/x-own"}) {
		t.Fatal(formats, err)
	}
	if text, _ := Clipboard(); text != "bold" {
		t.Errorf("text %q", text)
	}
	if got, ok, _ := ClipboardHTML(); !ok || got != "<b>bold</b>" {
		t.Errorf("html %q %v", got, ok)
	}
	if data, ok, _ := ClipboardData("application/x-own"); !ok || !slices.Equal(data, []byte{1, 2}) {
		t.Errorf("own data %v %v", data, ok)
	}
	if _, ok, _ := ClipboardData(MIMEPNG); ok {
		t.Error("an image that was not copied")
	}

	// One format replaces them all
	SetClipboard("plain")
	if _, ok, _ := ClipboardHTML(); ok {
		t.Error("html of an older copy")
	}
	if err := SetClipboardHTML("<i>x</i>", "x"); err != nil {
		t.Fatal(err)
	}
	if text, _ := Clipboard(); text != "x" {
		t.Errorf("text %q", text)
	}
	if got, _, _ := ClipboardHTML(); got != "<i>x</i>" {
		t.Errorf("html %q", got)
	}
}

func TestDecodeClipboardHTML(t *testing.T) {
	for _, c := range []struct {
		data []byte
		want string
	}{
		{[]byte("<p>é</p>\x00"), "<p>é</p>"},
		{[]byte{0xFF, 0xFE, '<', 0, 'p', 0, '>', 0, 0xE9, 0, 0, 0}, "<p>é"},
		{[]byte{0xFE, 0xFF, 0, '<', 0, 'b', 0, '>', 0x04, 0x30}, "<b>а"},
	} {
		if got := decodeClipboardHTML(c.data); got != c.want {
			t.Errorf("%v: %q, want %q", c.data, got, c.want)
		}
	}
}
