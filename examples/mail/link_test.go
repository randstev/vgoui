package mail

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randstev/vgoui/ui"
)

func TestMailLinkSchemes(t *testing.T) {
	tt := ui.NewTester(ui.Options{Width: 100, Height: 100}, func(u *ui.Ctx) {})
	defer tt.Close()
	for link, ok := range map[string]bool{
		"https://example.com/a": true, "HTTP://example.com": true, "mailto:ann@example.com": true,
		"": false, "example.com": false, "https:": false, "http:/etc/passwd": false,
		"file:///home/user/a.sh": false, "/home/user/a.sh": false, `C:\a.exe`: false, `\\host\a.exe`: false,
		"javascript:alert(1)": false, "ms-settings:": false, "smb://host/a": false, " https://example.com": false,
	} {
		before := len(tt.Opened())
		err := openLink(link)
		opened := tt.Opened()[before:]
		if ok && (err != nil || len(opened) != 1 || opened[0] != link) || !ok && (err == nil || len(opened) != 0) {
			t.Errorf("%q: opened %q, %v", link, opened, err)
		}
	}
}

// Links are opened by openLink alone
func TestMailLinksChecked(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal("no files", err)
	}
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if name != "link.go" && !strings.HasSuffix(name, "_test.go") && strings.Contains(string(src), "OpenURL(") {
			t.Errorf("%s opens an address unchecked", name)
		}
	}
}
