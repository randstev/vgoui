package platform

import (
	"bytes"
	"fmt"
	"strconv"
)

// HTML on the Windows clipboard is the format "HTML Format" (CF_HTML): a
// header of byte offsets into the data, then a document whose fragment
// between <!--StartFragment--> and <!--EndFragment--> is what was copied
// (learn.microsoft.com/windows/win32/dataxchg/html-clipboard-format).
// Platform independent, so it is tested anywhere.

const cfHTMLName = "HTML Format"

const cfHTMLHeader = "Version:0.9\r\nStartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n"

// cfHTMLFromHTML wraps the fragment of HTML, UTF-8, in a CF_HTML document
func cfHTMLFromHTML(html []byte) []byte {
	const pre = "<html>\r\n<body>\r\n<!--StartFragment-->"
	const post = "<!--EndFragment-->\r\n</body>\r\n</html>"
	start := len(fmt.Sprintf(cfHTMLHeader, 0, 0, 0, 0))
	startFrag := start + len(pre)
	endFrag := startFrag + len(html)
	end := endFrag + len(post)
	out := make([]byte, 0, end)
	out = fmt.Appendf(out, cfHTMLHeader, start, end, startFrag, endFrag)
	out = append(out, pre...)
	out = append(out, html...)
	return append(out, post...)
}

// htmlFromCFHTML returns the fragment of a CF_HTML document, or the whole
// HTML of the document when it marks no fragment; data without a header is
// taken for HTML itself
func htmlFromCFHTML(data []byte) []byte {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		data = data[:i] // the memory of the clipboard is rounded up
	}
	offsets := map[string]int{}
	for rest := data; len(rest) > 0 && rest[0] != '<'; {
		line := rest
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			line, rest = rest[:i], rest[i+1:]
		} else {
			rest = nil
		}
		key, value, ok := bytes.Cut(bytes.TrimRight(line, "\r"), []byte(":"))
		if !ok {
			break
		}
		if n, err := strconv.Atoi(string(value)); err == nil {
			offsets[string(key)] = n
		}
	}
	valid := func(a, b string) bool {
		s, ok1 := offsets[a]
		e, ok2 := offsets[b]
		return ok1 && ok2 && 0 <= s && s <= e && e <= len(data)
	}
	switch {
	case valid("StartFragment", "EndFragment"):
		return data[offsets["StartFragment"]:offsets["EndFragment"]]
	case valid("StartHTML", "EndHTML"):
		return data[offsets["StartHTML"]:offsets["EndHTML"]]
	case len(offsets) == 0:
		return data
	}
	return nil
}
