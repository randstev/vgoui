// Package files browses the file system: a tree of folders read as they
// are opened, a table of a folder's entries sorted by any column, a
// filter, several rows selected at once, a context menu.
//
//	go run . files
package files

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

type entry struct {
	name  string
	dir   bool
	size  int64
	mod   time.Time
	ext   string
	error string
}

type app struct {
	roots  []string
	folder string // the folder shown in the table; also the tree's selection
	dirs   map[string][]string
	all    []entry // the folder's entries
	shown  []entry // filtered and sorted
	filter string
	hidden bool
	table  ui.Table
	frac   float64
	status string

	newFolder     bool // the prompt for a new folder's name is open
	newFolderName string
}

// New returns the view of a browser window, at the user's home folder
func New() func(u *ui.Ctx) {
	a := newApp()
	home, err := os.UserHomeDir()
	if err != nil {
		home = a.roots[0]
	}
	a.open(home)
	return a.view
}

func newApp() *app {
	a := &app{dirs: map[string][]string{}, frac: 0.3}
	a.table = ui.Table{
		Columns: []ui.Column{
			{Title: "Name", Width: 260},
			{Title: "Size", Width: 90, Align: ui.AlignEnd},
			{Title: "Type", Width: 80},
			{Title: "Modified", Width: 140},
		},
		Multi: true, Sorted: true,
	}
	a.roots = roots()
	return a
}

func roots() []string {
	if runtime.GOOS != "windows" {
		return []string{"/"}
	}
	var rs []string
	for d := 'A'; d <= 'Z'; d++ {
		p := string(d) + `:\`
		if _, err := os.Stat(p); err == nil {
			rs = append(rs, p)
		}
	}
	return rs
}

// subdirs are the folders in dir, read once
func (a *app) subdirs(dir string) []string {
	if ds, ok := a.dirs[dir]; ok {
		return ds
	}
	var ds []string
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if e.IsDir() && (a.hidden || !strings.HasPrefix(e.Name(), ".")) {
			ds = append(ds, filepath.Join(dir, e.Name()))
		}
	}
	slices.SortFunc(ds, func(x, y string) int { return cmp.Compare(strings.ToLower(x), strings.ToLower(y)) })
	a.dirs[dir] = ds
	return ds
}

func (a *app) open(dir string) {
	es, err := os.ReadDir(dir)
	if err != nil {
		a.status = err.Error()
		return
	}
	a.folder = dir
	a.all = a.all[:0]
	for _, e := range es {
		en := entry{name: e.Name(), dir: e.IsDir()}
		if info, err := e.Info(); err == nil {
			en.size, en.mod = info.Size(), info.ModTime()
		} else {
			en.error = err.Error()
		}
		if en.dir {
			en.ext = "Folder"
		} else if x := filepath.Ext(en.name); x != "" {
			en.ext = strings.ToUpper(x[1:])
		}
		a.all = append(a.all, en)
	}
	a.table.SelectOnly(-1)
	a.refresh()
	a.status = fmt.Sprintf("%d items", len(a.all))
}

// refresh filters and sorts the entries for the table
func (a *app) refresh() {
	a.shown = a.shown[:0]
	f := strings.ToLower(a.filter)
	for _, e := range a.all {
		if !a.hidden && strings.HasPrefix(e.name, ".") {
			continue
		}
		if f == "" || strings.Contains(strings.ToLower(e.name), f) {
			a.shown = append(a.shown, e)
		}
	}
	t := &a.table
	slices.SortStableFunc(a.shown, func(x, y entry) int {
		if x.dir != y.dir { // folders first, in either order
			if x.dir {
				return -1
			}
			return 1
		}
		d := 0
		switch t.SortCol {
		case 0:
			d = cmp.Compare(strings.ToLower(x.name), strings.ToLower(y.name))
		case 1:
			d = cmp.Compare(x.size, y.size)
		case 2:
			d = cmp.Compare(x.ext, y.ext)
		case 3:
			d = x.mod.Compare(y.mod)
		}
		if t.Desc {
			d = -d
		}
		return d
	})
}

func (a *app) view(u *ui.Ctx) {
	u.Row(func() {
		if u.Enabled(filepath.Dir(a.folder) != a.folder).IconButton(ui.IconUp, "The parent folder (Backspace)") {
			a.open(filepath.Dir(a.folder))
		}
		if u.IconButton(ui.IconRefresh, "Read again (F5)") {
			clear(a.dirs)
			a.open(a.folder)
		}
		u.Weight(1).Label(a.folder)
		u.Label("Filter:")
		if u.Size(180, 0).TextBox("filter", &a.filter) {
			a.table.SelectOnly(-1)
			a.refresh()
		}
		if u.Checkbox("Hidden", &a.hidden) {
			clear(a.dirs)
			a.refresh()
		}
	})
	u.Weight(1).SplitH("split", &a.frac, func() {
		sel := a.folder
		if u.Tree("folders", &sel, func() {
			for _, r := range a.roots {
				a.folderItem(u, r, r)
			}
		}) {
			a.open(sel)
		}
	}, func() {
		res := u.Table("entries", &a.table, len(a.shown), func(row, col int) {
			e := &a.shown[row]
			switch col {
			case 0:
				if e.dir {
					u.Style(ui.Bold).Label(e.name)
				} else {
					u.Label(e.name)
				}
			case 1:
				if !e.dir {
					u.Label(size(e.size))
				}
			case 2:
				u.Label(e.ext)
			case 3:
				if !e.mod.IsZero() {
					u.Label(e.mod.Format("2006-01-02 15:04"))
				}
			}
		})
		if res.Sorted {
			a.table.SelectOnly(-1)
			a.refresh()
		}
		if res.Activated && a.table.Cursor >= 0 && a.table.Cursor < len(a.shown) {
			if e := a.shown[a.table.Cursor]; e.dir {
				a.open(filepath.Join(a.folder, e.name))
			} else if err := ui.OpenURL(filepath.Join(a.folder, e.name)); err != nil {
				a.status = err.Error()
			}
		}
		u.ContextMenu("entries", func() {
			rows := a.table.SelectedRows()
			if u.Enabled(len(rows) > 0).MenuItem("&Copy names", "") {
				var names []string
				for _, r := range rows {
					names = append(names, a.shown[r].name)
				}
				ui.SetClipboard(strings.Join(names, "\n"))
			}
			if u.Enabled(len(rows) > 0).MenuItem("Copy &paths", "") {
				var paths []string
				for _, r := range rows {
					paths = append(paths, filepath.Join(a.folder, a.shown[r].name))
				}
				ui.SetClipboard(strings.Join(paths, "\n"))
			}
			if u.Enabled(len(rows) == 1).MenuItem("&Show in the system's file manager", "") {
				if err := ui.RevealFile(filepath.Join(a.folder, a.shown[rows[0]].name)); err != nil {
					a.status = err.Error()
				}
			}
			u.MenuSeparator()
			if u.MenuItem("&New folder…", "") {
				a.newFolder, a.newFolderName = true, "New folder"
			}
			if u.MenuItem("&Refresh", "F5") {
				a.open(a.folder)
			}
		})
	})
	if u.Prompt("newfolder", "New folder", "The name of the folder to make in "+a.folder+":", &a.newFolderName, &a.newFolder) == ui.DialogAccept {
		if err := os.Mkdir(filepath.Join(a.folder, a.newFolderName), 0o755); err != nil {
			a.status = err.Error()
		} else {
			delete(a.dirs, a.folder)
			a.open(a.folder)
		}
	}
	if u.Shortcut(ui.KeyF5, ui.Mods{}) {
		clear(a.dirs)
		a.open(a.folder)
	}
	if u.Shortcut(ui.KeyBackspace, ui.Mods{}) && filepath.Dir(a.folder) != a.folder {
		a.open(filepath.Dir(a.folder))
	}
	u.Row(func() {
		u.Weight(1).Label(a.status)
		if rows := a.table.SelectedRows(); len(rows) > 0 {
			var total int64
			for _, r := range rows {
				total += a.shown[r].size
			}
			u.Labelf("%d selected, %s", len(rows), size(total))
		}
	})
}

// folderItem records a folder of the tree; its subfolders are read when
// it is opened. The folders on the way to the current one start open.
func (a *app) folderItem(u *ui.Ctx, path, label string) {
	onPath := strings.HasPrefix(strings.ToLower(a.folder), strings.ToLower(path))
	u.Expanded(onPath && path != a.folder).TreeItem(path, label, func() {
		for _, d := range a.subdirs(path) {
			a.folderItem(u, d, filepath.Base(d))
		}
	})
}

func size(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/1024/1024)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1024/1024/1024)
}
