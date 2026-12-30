package ui

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every Go block of AGENTS.md compiles: a whole program as it is, others
// with the imports they need; statements alone go in a view function.
func TestAgentsGuide(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```go\r?\n(.*?)```").FindAllStringSubmatch(string(text), -1)
	if len(blocks) < 8 {
		t.Fatalf("%d blocks", len(blocks))
	}
	paths := map[string]string{"ui": "github.com/randstev/vgoui/ui", "color": "image/color", "filepath": "path/filepath"}
	dir := t.TempDir()
	overlay := map[string]string{}
	args := []string{"build", "-overlay", filepath.Join(dir, "overlay.json")}
	for k, m := range blocks {
		src := m[1]
		pkg := fmt.Sprintf("guide%d", k)
		if !strings.HasPrefix(src, "package ") {
			if !regexp.MustCompile(`(?m)^(func|type|var) `).MatchString(src) {
				src = "func view(u *ui.Ctx, s string, f float64) {\n" + src + "}\n"
			}
			var imports strings.Builder
			for _, p := range []string{"ui", "color", "filepath", "fmt", "os", "slices", "strings", "testing", "time", "image", "context"} {
				if regexp.MustCompile(`\b` + p + `\.[A-Z]`).MatchString(src) {
					path := paths[p]
					if path == "" {
						path = p
					}
					fmt.Fprintf(&imports, "import %q\n", path)
				}
			}
			name := pkg
			if strings.Contains(src, "func main()") {
				name = "main"
			}
			src = "package " + name + "\n" + imports.String() + src
		}
		real := filepath.Join(dir, pkg+".go")
		if err := os.WriteFile(real, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		overlay[filepath.Join(root, "internal", pkg, "a.go")] = real
		args = append(args, "./internal/"+pkg)
	}
	b, _ := json.Marshal(map[string]any{"Replace": overlay})
	if err := os.WriteFile(filepath.Join(dir, "overlay.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// Everything the package gives has a comment, and AGENTS.md or the
// comment of the package names every function of Ctx
func TestDocumented(t *testing.T) {
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") || strings.HasSuffix(n, "_other.go") {
			continue
		}
		f, err := parser.ParseFile(fset, n, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	p, err := doc.NewFromFiles(fset, files, "github.com/randstev/vgoui/ui")
	if err != nil {
		t.Fatal(err)
	}
	guide, err := os.ReadFile("../AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	all := string(guide) + p.Doc
	need := func(name, text string) {
		if strings.TrimSpace(text) == "" {
			t.Errorf("%s has no comment", name)
		}
	}
	funcs := func(of string, fs []*doc.Func) {
		for _, f := range fs {
			need(of+f.Name, f.Doc)
			if of == "Ctx." && !regexp.MustCompile(`\b`+f.Name+`\b`).MatchString(all) {
				t.Errorf("Ctx.%s is in neither AGENTS.md nor the comment of the package", f.Name)
			}
		}
	}
	funcs("", p.Funcs)
	for _, x := range p.Types {
		need(x.Name, x.Doc)
		funcs("", x.Funcs)
		funcs(x.Name+".", x.Methods)
	}
}
