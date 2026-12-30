package platform

import (
	"fmt"
	"strings"
	"testing"
)

func TestCFHTMLRoundTrip(t *testing.T) {
	frag := "<b>bold</b> и <i>курсив</i>"
	data := cfHTMLFromHTML([]byte(frag))
	if !strings.HasPrefix(string(data), "Version:0.9\r\nStartHTML:") {
		t.Fatalf("header %q", data)
	}
	// The memory of the clipboard comes rounded up, with zeros
	if got := string(htmlFromCFHTML(append(data, 0, 0, 0))); got != frag {
		t.Errorf("fragment %q", got)
	}
}

// As Word and the browsers write it: offsets of their own, -1 for an
// absent selection, the fragment inside a full document
func TestCFHTMLOfOtherApplications(t *testing.T) {
	doc := "<html><body><!--StartFragment--><p>x</p><!--EndFragment--></body></html>"
	head := "Version:1.0\r\nStartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\nStartSelection:-1\r\n"
	n := len(fmt.Sprintf(head, 0, 0, 0, 0))
	data := fmt.Sprintf(head, n, n+len(doc), n+strings.Index(doc, "<p>"), n+strings.Index(doc, "<!--End")) + doc
	if got := string(htmlFromCFHTML([]byte(data))); got != "<p>x</p>" {
		t.Errorf("fragment %q", got)
	}
	if got := string(htmlFromCFHTML([]byte("<p>plain</p>"))); got != "<p>plain</p>" {
		t.Errorf("no header: %q", got)
	}
	if got := htmlFromCFHTML([]byte("Version:0.9\r\nStartFragment:900\r\nEndFragment:999\r\n<p>")); got != nil {
		t.Errorf("offsets past the end: %q", got)
	}
}
