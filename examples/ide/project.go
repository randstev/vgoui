package ide

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// The project the example works on: files made up in memory, so that it
// runs anywhere and its tests see the same thing

// projectFiles makes the files of the project, by their paths
func projectFiles() map[string]string {
	files := map[string]string{
		"go.mod":    "module example.com/shop\n\ngo 1.24\n",
		"README.md": "# Shop\n\nA small web shop: a server, a store of orders, a client.\n\n## Run\n\n    go run ./cmd/server\n",
		"cmd/server/main.go": `package main

import (
	"log"
	"net/http"

	"example.com/shop/api"
)

func main() {
	mux := http.NewServeMux()
	api.Routes(mux)
	// TODO: read the address from the settings
	log.Fatal(http.ListenAndServe(":8080", mux))
}
`,
		"cmd/client/main.go": `package main

import (
	"fmt"
	"maps"
	"net/http"
)

func main() {
	res, err := http.Get("http://localhost:8080/users")
	if err != nil {
		panic(err)
	}
	fmt.Println(res.Status)
}
`,
		"config/defaults.json": "{\n  \"port\": 8080,\n  \"db\": \"shop.db\",\n  \"debug\": false\n}\n",
		"sql/schema.sql":       "create table users (\n  id integer primary key,\n  name text not null,\n  city text\n);\n\ncreate table orders (\n  id integer primary key,\n  user integer references users(id),\n  total real\n);\n",
		"sql/report.sql":       "select u.name, sum(o.total)\nfrom users u join orders o on o.user = u.id\ngroup by u.name;\n",
	}
	parts := []struct{ dir, name string }{
		{"api", "routes"}, {"api", "users"}, {"api", "orders"}, {"api", "auth"}, {"api", "errors"},
		{"store", "store"}, {"store", "users"}, {"store", "orders"}, {"store", "migrate"}, {"store", "cache"},
		{"model", "user"}, {"model", "order"}, {"model", "money"}, {"model", "address"},
		{"web", "server"}, {"web", "templates"}, {"web", "static"}, {"web", "session"},
		{"mail", "mail"}, {"mail", "queue"}, {"report", "daily"}, {"report", "csv"},
		{"internal/log", "log"}, {"internal/config", "config"}, {"internal/clock", "clock"},
		{"internal/retry", "retry"}, {"internal/ids", "ids"}, {"internal/text", "slug"},
	}
	for k, p := range parts {
		files[p.dir+"/"+p.name+".go"] = goFile(path.Base(p.dir), p.name, k)
		if k%4 == 0 {
			files[p.dir+"/"+p.name+"_test.go"] = goTest(path.Base(p.dir), p.name)
		}
	}
	return files
}

// goFile is a Go file of made-up code
func goFile(pkg, name string, k int) string {
	t := strings.ToUpper(name[:1]) + name[1:]
	var b strings.Builder
	fmt.Fprintf(&b, "// Package %s is a part of the shop\npackage %s\n\nimport (\n\t\"errors\"\n\t\"fmt\"\n)\n\n", pkg, pkg)
	fmt.Fprintf(&b, "// %s is what the shop keeps of a %s\ntype %s struct {\n\tID    int\n\tName  string\n\tItems []string\n}\n\n", t, name, t)
	fmt.Fprintf(&b, "// ErrNo%s is returned when there is none\nvar ErrNo%s = errors.New(\"%s: none\")\n\n", t, t, name)
	fmt.Fprintf(&b, "// New%s makes a %s\nfunc New%s(id int, name string) *%s {\n\treturn &%s{ID: id, Name: name}\n}\n\n", t, name, t, t, t)
	for f := range 3 + k%4 {
		fn := []string{"Add", "Remove", "Find", "Count", "Check", "Format", "Load"}[f]
		fmt.Fprintf(&b, "// %s works on the items\nfunc (x *%s) %s(item string) (int, error) {\n", fn, t, fn)
		fmt.Fprintf(&b, "\tif item == \"\" {\n\t\treturn 0, ErrNo%s\n\t}\n", t)
		if (f+k)%5 == 0 {
			b.WriteString("\t// TODO: handle the duplicates\n")
		}
		b.WriteString("\tfor i, it := range x.Items {\n\t\tif it == item {\n\t\t\treturn i, nil\n\t\t}\n\t}\n")
		fmt.Fprintf(&b, "\tx.Items = append(x.Items, item)\n\treturn len(x.Items) - 1, fmt.Errorf(\"%s %%q: %%w\", item, nil)\n}\n\n", strings.ToLower(fn))
	}
	return b.String()
}

func goTest(pkg, name string) string {
	t := strings.ToUpper(name[:1]) + name[1:]
	return fmt.Sprintf("package %s\n\nimport \"testing\"\n\nfunc Test%s(t *testing.T) {\n\tx := New%s(1, \"a\")\n\tif _, err := x.Add(\"\"); err == nil {\n\t\tt.Fatal(\"no error\")\n\t}\n}\n", pkg, t, t)
}

// sortedPaths are the paths of the files in order
func sortedPaths(files map[string]string) []string { return slices.Sorted(maps.Keys(files)) }

// folder is a folder of the tree of the explorer
type folder struct {
	name    string
	path    string
	folders []*folder
	files   []string // paths
}

// tree makes the folders of the paths
func tree(paths []string) *folder {
	root := &folder{}
	for _, p := range paths {
		f := root
		dirs := strings.Split(path.Dir(p), "/")
		if dirs[0] == "." {
			dirs = nil
		}
		for k, d := range dirs {
			i := slices.IndexFunc(f.folders, func(x *folder) bool { return x.name == d })
			if i < 0 {
				f.folders = append(f.folders, &folder{name: d, path: strings.Join(dirs[:k+1], "/")})
				i = len(f.folders) - 1
			}
			f = f.folders[i]
		}
		f.files = append(f.files, p)
	}
	var sortf func(f *folder)
	sortf = func(f *folder) {
		slices.SortFunc(f.folders, func(a, b *folder) int { return strings.Compare(a.name, b.name) })
		slices.Sort(f.files)
		for _, s := range f.folders {
			sortf(s)
		}
	}
	sortf(root)
	return root
}

// symbol is a func or a type of a Go file, for the outline
type symbol struct {
	name string
	kind string // func, type, method
	line int
}

// symbols finds the funcs and the types of Go code
func symbols(lines func(i int) string, n int) []symbol {
	var out []symbol
	for i := range n {
		l := lines(i)
		switch {
		case strings.HasPrefix(l, "func ("):
			if j := strings.Index(l, ") "); j > 0 {
				name := l[j+2:]
				if k := strings.IndexAny(name, "( "); k > 0 {
					name = name[:k]
				}
				out = append(out, symbol{name, "method", i})
			}
		case strings.HasPrefix(l, "func "):
			name := l[5:]
			if k := strings.IndexAny(name, "( "); k > 0 {
				name = name[:k]
			}
			out = append(out, symbol{name, "func", i})
		case strings.HasPrefix(l, "type "):
			f := strings.Fields(l)
			if len(f) > 1 {
				out = append(out, symbol{f[1], "type", i})
			}
		}
	}
	return out
}
