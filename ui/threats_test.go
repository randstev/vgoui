package ui

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// goFiles are the Go files under the folders of the module
func goFiles(t *testing.T, dirs ...string) []string {
	t.Helper()
	var files []string
	for _, dir := range dirs {
		err := filepath.WalkDir(filepath.Join("..", dir), func(name string, _ fs.DirEntry, err error) error {
			if strings.HasSuffix(name, ".go") {
				files = append(files, name)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// Every test named in docs/threats.md exists
func TestThreatMatrix(t *testing.T) {
	text, err := os.ReadFile("../docs/threats.md")
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	decl := regexp.MustCompile(`(?m)^func ((?:Test|Fuzz)\w+)\(`)
	for _, name := range goFiles(t, "ui", "gl", "internal", "examples") {
		if !strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range decl.FindAllStringSubmatch(string(src), -1) {
			have[m[1]] = true
		}
	}
	named := regexp.MustCompile("`((?:Test|Fuzz)\\w+)`").FindAllStringSubmatch(string(text), -1)
	if len(named) < 10 {
		t.Fatalf("only %d tests are named", len(named))
	}
	for _, m := range named {
		if !have[m[1]] {
			t.Errorf("docs/threats.md names %s, which does not exist", m[1])
		}
	}
}

// The library makes no network connections: only the files listed import
// net, for sockets of this computer, and none imports a package under it
// but net/url, which only parses. Files of all systems are read.
func TestNoNetwork(t *testing.T) {
	local := map[string]bool{
		"../ui/system.go": true, // SingleInstance
		"../internal/platform/wayland_wire_linux.go": true,
	}
	for _, name := range goFiles(t, "ui", "gl", "internal") {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range f.Imports {
			path := strings.Trim(im.Path.Value, `"`)
			switch {
			case path == "net/url", path == "net" && local[filepath.ToSlash(name)]:
			case path == "net", strings.HasPrefix(path, "net/"), strings.HasPrefix(path, "golang.org/x/net"), path == "crypto/tls":
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
	src, err := os.ReadFile("system.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`net\.(?:Dial|Listen)\w*\("(\w+)"`).FindAllStringSubmatch(string(src), -1) {
		if m[1] != "unix" {
			t.Errorf("system.go opens a socket of %s", m[1])
		}
	}
}

// A damaged file of the window's place is ignored. Placeless: the size alone
// is used, with no check of the place that would refuse it too.
func TestRememberPlaceDamaged(t *testing.T) {
	dir := t.TempDir()
	for _, v := range []string{"AppData", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(v, dir)
	}
	name := placeFile("damaged")
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	open := func(data string) (w, h int) {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		tt := NewTester(Options{Width: 300, Height: 200, Remember: "damaged"}, func(u *Ctx) {})
		defer tt.Close()
		return tt.Ctx.WindowSize()
	}
	if w, h := open(`{"W":400,"H":250,"Placeless":true}`); w != 400 || h != 250 {
		t.Fatalf("a good file is not read: %dx%d", w, h)
	}
	for _, bad := range []string{"", "{", `{"W":40,"H":250,"Placeless":true}`, `{"W":400,"H":-1,"Placeless":true}`, `{"W":20000,"H":250,"Placeless":true}`, `{"W":400,"H":1000000,"Placeless":true}`} {
		if w, h := open(bad); w != 300 || h != 200 {
			t.Errorf("%q: opened with %dx%d", bad, w, h)
		}
	}
}
