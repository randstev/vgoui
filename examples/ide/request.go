package ide

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

// The panel of requests: REST to a made-up server, SQL to a made-up base;
// the answer of REST is a tree of its JSON, of SQL a table

type request struct {
	mode    int // 0 REST, 1 SQL
	method  int
	url     string
	body    string
	busy    bool
	status  string
	took    time.Duration
	resp    any // the JSON answered
	raw     string
	treeSel string
	sql     *ui.TextDoc
	table   ui.Table
	rows    [][]any
	sqlErr  string
	fetch   func(method, url, body string) (int, string) // the server: tests take it
}

var methods = []string{"GET", "POST", "PUT", "DELETE"}

func newRequest() request {
	r := request{url: "https://api.shop.test/users", body: `{"name": "Eve", "city": "Oslo"}`,
		sql: ui.NewTextDoc("select * from users where city = 'Oslo'")}
	r.fetch = fakeServer
	return r
}

func (a *app) request(u *ui.Ctx) {
	r := &a.req
	th := u.Theme()
	u.Padding(6).Spacing(6).Weight(1).Col(func() {
		u.Segments("mode", &r.mode, []string{"REST", "SQL"})
		if r.mode == 1 {
			a.sqlPanel(u)
			return
		}
		u.Row(func() {
			u.Size(90, 0).Combo("method", &r.method, methods)
			u.Weight(1).Placeholder("https://").TextBox("url", &r.url)
			if u.Submitted() || u.Enabled(!r.busy).Primary().Icon(ui.IconSend).Button("Send") {
				a.send(u)
			}
		})
		if r.method == 1 || r.method == 2 {
			u.Lines(2, 6).Style(ui.Mono).TextArea("body", &r.body)
		}
		u.Row(func() {
			switch {
			case r.busy:
				u.Spinner()
				u.Label("Sending…")
			case r.status != "":
				col := th.Success
				if !strings.HasPrefix(r.status, "2") {
					col = th.Danger
				}
				u.Color(col).Style(ui.Bold).Label(r.status)
				u.Color(th.DimText).Labelf("%d ms · %d bytes", r.took.Milliseconds(), len(r.raw))
				u.Spacer()
				if u.IconButton(ui.IconCopy, "Copy the answer") {
					ui.SetClipboard(r.raw)
				}
			default:
				u.Color(th.DimText).Label("Send a request to see its answer.")
			}
		})
		if r.resp != nil {
			u.Weight(1).Tree("json", &r.treeSel, func() { jsonTree(u, "$", "", r.resp, 0) })
		}
	})
}

// send sends the request in the background; the answer comes on the UI
// thread
func (a *app) send(u *ui.Ctx) {
	r := &a.req
	r.busy = true
	method, url, body := methods[r.method], r.url, r.body
	start := time.Now()
	fetch := r.fetch
	go func() {
		code, text := fetch(method, url, body)
		ui.Post(func() {
			r.busy, r.raw, r.took = false, text, time.Since(start)
			r.status = fmt.Sprintf("%d %s", code, map[int]string{200: "OK", 201: "Created", 404: "Not Found", 400: "Bad Request"}[code])
			r.resp = nil
			var v any
			if json.Unmarshal([]byte(text), &v) == nil {
				r.resp = v
			}
			a.log(fmt.Sprintf("%s %s: %d", method, url, code))
			u.Wake()
		})
	}()
}

// jsonTree records a JSON value as items of a tree
func jsonTree(u *ui.Ctx, key, name string, v any, depth int) {
	label := name
	if label != "" {
		label += ": "
	}
	switch x := v.(type) {
	case map[string]any:
		keys := slices.Sorted(func(yield func(string) bool) {
			for k := range x {
				if !yield(k) {
					return
				}
			}
		})
		kids := func() {
			for _, k := range keys {
				jsonTree(u, key+"."+k, k, x[k], depth+1)
			}
		}
		if depth == 0 {
			kids()
			return
		}
		u.Expanded(depth < 2).TreeItem(key, fmt.Sprintf("%s{%d}", label, len(x)), kids)
	case []any:
		kids := func() {
			for k, e := range x {
				jsonTree(u, key+"["+strconv.Itoa(k)+"]", strconv.Itoa(k), e, depth+1)
			}
		}
		if depth == 0 {
			kids()
			return
		}
		u.Expanded(depth < 2).TreeItem(key, fmt.Sprintf("%s[%d]", label, len(x)), kids)
	default:
		b, _ := json.Marshal(x)
		u.TreeItem(key, label+string(b), nil)
	}
}

// --- The made-up data ---------------------------------------------------------------

var users = []map[string]any{
	{"id": 1, "name": "Ann", "city": "Oslo", "orders": []any{101, 104}},
	{"id": 2, "name": "Bob", "city": "Rome", "orders": []any{102}},
	{"id": 3, "name": "Chen", "city": "Oslo", "orders": []any{}},
	{"id": 4, "name": "Dana", "city": "Lima", "orders": []any{103, 105, 106}},
}

var orders = []map[string]any{
	{"id": 101, "user": 1, "total": 12.5}, {"id": 102, "user": 2, "total": 99.0}, {"id": 103, "user": 4, "total": 7.25},
	{"id": 104, "user": 1, "total": 40.0}, {"id": 105, "user": 4, "total": 15.0}, {"id": 106, "user": 4, "total": 3.5},
}

// fakeServer answers a request as a shop's server would
func fakeServer(method, url, body string) (int, string) {
	time.Sleep(30 * time.Millisecond)
	path := url
	if i := strings.Index(path, "://"); i >= 0 {
		path = path[i+3:]
		if j := strings.Index(path, "/"); j >= 0 {
			path = path[j:]
		} else {
			path = "/"
		}
	}
	enc := func(v any) string { b, _ := json.MarshalIndent(v, "", "  "); return string(b) }
	switch {
	case path == "/users" && method == "GET":
		return 200, enc(map[string]any{"users": users, "count": len(users)})
	case path == "/users" && method == "POST":
		var v map[string]any
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			return 400, enc(map[string]any{"error": err.Error()})
		}
		v["id"] = len(users) + 1
		return 201, enc(v)
	case strings.HasPrefix(path, "/users/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(path, "/users/"))
		for _, u := range users {
			if u["id"] == id {
				return 200, enc(u)
			}
		}
	case path == "/orders":
		return 200, enc(map[string]any{"orders": orders})
	}
	return 404, enc(map[string]any{"error": "no " + path})
}

// --- SQL ------------------------------------------------------------------------------

func (a *app) sqlPanel(u *ui.Ctx) {
	r := &a.req
	th := u.Theme()
	u.Lines(2, 6).Editor("sql", r.sql, &ui.EditorOptions{Language: ui.LanguageFor("q.sql"), LineNumbers: true})
	u.Row(func() {
		if u.Primary().Icon(ui.IconPlay).Button("Run") || u.Shortcut(ui.KeyEnter, ui.Mods{Ctrl: true}) {
			a.runSQL()
		}
		u.Color(th.DimText).Label("select * | cols from users | orders [where col = value] [order by col] [limit n]")
	})
	switch {
	case r.sqlErr != "":
		u.Color(th.Danger).Text(r.sqlErr)
	case len(r.table.Columns) > 0:
		u.Color(th.DimText).Labelf("%d rows", len(r.rows))
		u.Weight(1).Table("result", &r.table, len(r.rows), nil)
	}
}

var sqlRe = regexp.MustCompile(`(?is)^\s*select\s+(.+?)\s+from\s+(\w+)(?:\s+where\s+(\w+)\s*(=|>|<)\s*('[^']*'|[\d.]+))?(?:\s+order\s+by\s+(\w+)(\s+desc)?)?(?:\s+limit\s+(\d+))?\s*;?\s*$`)

// runSQL runs the query on the made-up base
func (a *app) runSQL() {
	r := &a.req
	r.sqlErr = ""
	m := sqlRe.FindStringSubmatch(r.sql.Text())
	if m == nil {
		r.sqlErr = "Not understood: try select * from users where city = 'Oslo'"
		return
	}
	var src []map[string]any
	switch strings.ToLower(m[2]) {
	case "users":
		src = users
	case "orders":
		src = orders
	default:
		r.sqlErr = "No table " + m[2]
		return
	}
	var cols []string
	if strings.TrimSpace(m[1]) == "*" {
		for k := range src[0] {
			cols = append(cols, k)
		}
		sort.Strings(cols)
		if i := slices.Index(cols, "id"); i > 0 {
			cols = append([]string{"id"}, slices.Delete(cols, i, i+1)...)
		}
	} else {
		for _, c := range strings.Split(m[1], ",") {
			c = strings.TrimSpace(c)
			if _, ok := src[0][c]; !ok {
				r.sqlErr = "No column " + c
				return
			}
			cols = append(cols, c)
		}
	}
	var rows [][]any
	for _, rec := range src {
		if m[3] != "" && !sqlWhere(rec[m[3]], m[4], strings.Trim(m[5], "'")) {
			continue
		}
		row := make([]any, len(cols))
		for k, c := range cols {
			row[k] = rec[c]
			if l, ok := row[k].([]any); ok {
				row[k] = fmt.Sprint(l)
			}
		}
		rows = append(rows, row)
	}
	if m[6] != "" {
		k := slices.Index(cols, m[6])
		if k < 0 {
			r.sqlErr = "No column " + m[6]
			return
		}
		slices.SortStableFunc(rows, func(x, y []any) int {
			d := strings.Compare(fmt.Sprint(x[k]), fmt.Sprint(y[k]))
			if fx, ok := toNum(x[k]); ok {
				fy, _ := toNum(y[k])
				d = int(fx - fy)
			}
			if m[7] != "" {
				d = -d
			}
			return d
		})
	}
	if m[8] != "" {
		n, _ := strconv.Atoi(m[8])
		rows = rows[:min(n, len(rows))]
	}
	r.rows = rows
	r.table = ui.Table{Stripes: true}
	for k, c := range cols {
		r.table.Columns = append(r.table.Columns, ui.Column{Title: c, Width: 110,
			Value: func(row int) any { return r.rows[row][k] }})
	}
	a.log(fmt.Sprintf("SQL: %d rows", len(rows)))
}

func toNum(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

func sqlWhere(v any, op, want string) bool {
	if f, ok := toNum(v); ok {
		w, err := strconv.ParseFloat(want, 64)
		if err != nil {
			return false
		}
		switch op {
		case ">":
			return f > w
		case "<":
			return f < w
		}
		return f == w
	}
	s := fmt.Sprint(v)
	switch op {
	case ">":
		return s > want
	case "<":
		return s < want
	}
	return strings.EqualFold(s, want)
}
