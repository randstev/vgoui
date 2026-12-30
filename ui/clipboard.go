package ui

import (
	"bytes"
	"unicode/utf16"

	"github.com/randstev/vgoui/internal/platform"
)

// The clipboard holds one piece of data in several formats at once, each
// named by its MIME type: a text and its HTML, an image as PNG, the data of
// an application. Copying offers all of them, so each application pastes
// the richest one it knows; SetClipboard, SetClipboardImage are the
// clipboard of one format.
//
// Each system names the formats its own way; the library maps them:
// X11 and Wayland use the MIME types themselves (the text also as
// UTF8_STRING, STRING, TEXT), macOS public.utf8-plain-text, public.html,
// public.png, Windows CF_UNICODETEXT, "HTML Format" (CF_HTML), "PNG" and a
// DIB. Other types are formats by the same name on every system.
// All of them are safe from any goroutine.

// ClipboardItem is the data of the clipboard in one format
type ClipboardItem struct {
	MIME string // the format, such as MIMEText, MIMEHTML, MIMEPNG
	Data []byte
}

// The formats every system knows
const (
	// MIMEText is a text, UTF-8. "text/plain" means the same.
	MIMEText = platform.MIMEText
	// MIMEHTML is HTML, UTF-8: a fragment of a document, as browsers copy
	MIMEHTML = platform.MIMEHTML
	// MIMEPNG is an image as PNG
	MIMEPNG = platform.MIMEPNG
)

// SetClipboardItems replaces the clipboard with the data in several formats
// at once. The data is copied: the caller may reuse its buffers.
func SetClipboardItems(items ...ClipboardItem) error {
	list := make([]platform.ClipboardItem, len(items))
	for i, it := range items {
		list[i] = platform.ClipboardItem{MIME: it.MIME, Data: it.Data}
	}
	return platform.ClipboardSet(list)
}

// ClipboardFormats are the formats of the data on the clipboard, the MIME
// types (MIMEText for a text in any encoding); formats of other
// applications that have no MIME type come by the names the system gives
func ClipboardFormats() ([]string, error) { return platform.ClipboardFormats() }

// ClipboardData returns the data on the clipboard in the format; ok is
// false when the clipboard has none of it
func ClipboardData(mime string) (data []byte, ok bool, err error) {
	return platform.ClipboardGet(mime)
}

// SetClipboardHTML puts HTML on the clipboard together with its text, for
// the applications that paste text only
func SetClipboardHTML(html, text string) error {
	return SetClipboardItems(ClipboardItem{MIMEText, []byte(text)}, ClipboardItem{MIMEHTML, []byte(html)})
}

// ClipboardHTML returns the HTML on the clipboard; ok is false when it has
// none. The HTML of some applications of X11 is UTF-16 with a byte order
// mark, ended by a zero: it comes as UTF-8, without the zero.
func ClipboardHTML() (html string, ok bool, err error) {
	data, ok, err := ClipboardData(MIMEHTML)
	if err != nil || !ok {
		return "", false, err
	}
	return decodeClipboardHTML(data), true, nil
}

// decodeClipboardHTML makes UTF-8 of the HTML of the clipboard
func decodeClipboardHTML(data []byte) string {
	var big bool
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		big = true
	default:
		return string(bytes.TrimRight(data, "\x00"))
	}
	data = data[2:]
	u := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if big {
			u = append(u, uint16(data[i])<<8|uint16(data[i+1]))
		} else {
			u = append(u, uint16(data[i])|uint16(data[i+1])<<8)
		}
	}
	for len(u) > 0 && u[len(u)-1] == 0 {
		u = u[:len(u)-1]
	}
	return string(utf16.Decode(u))
}
