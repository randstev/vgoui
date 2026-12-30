package ui_test

import (
	"fmt"
	"image/color"
	"slices"
	"strings"

	"github.com/randstev/vgoui/ui"
)

// The whole interface is a function of the program's data, run on every
// event. A widget returns what happened to it in this pass.
func Example() {
	var name, greeting string
	ui.Run(ui.Options{Title: "Hello", Width: 320, Height: 160}, func(u *ui.Ctx) {
		u.Label("Name:")
		u.TextBox("name", &name)
		if u.Button("Greet") {
			greeting = "Hello, " + name + "!"
		}
		u.Label(greeting)
	})
}

// Containers take closures; the settings of the next widget chain.
func Example_layout() {
	var volume float64 = 50
	var mute bool
	ui.Run(ui.Options{Title: "Layout"}, func(u *ui.Ctx) {
		u.Grid(2, []float64{0, 1}, func() {
			u.Label("Volume:")
			u.Row(func() {
				u.Weight(1).Slider("volume", &volume, 0, 100, 1)
				u.Size(40, 0).Labelf("%.0f", volume)
			})
			u.Label("")
			u.Checkbox("Mute", &mute)
		})
		u.Spacer()
		u.Row(func() {
			u.Spacer()
			u.Enabled(!mute).Button("Play")
			u.Button("Close")
		})
	})
}

// A loop gives each row an id of its own with PushID: the boxes keep
// their carets when rows come and go.
func Example_ids() {
	type item struct {
		key  int
		text string
	}
	items := []item{{1, "one"}, {2, "two"}}
	ui.Run(ui.Options{Title: "Ids"}, func(u *ui.Ctx) {
		for i := range items {
			u.PushID(items[i].key)
			u.Row(func() {
				u.Weight(1).TextBox("text", &items[i].text)
				if u.Button("Remove") {
					items = slices.Delete(items, i, i+1)
				}
			})
			u.PopID()
		}
	})
}

// A table records only its visible rows; the program sorts when asked.
func ExampleCtx_Table() {
	type file struct {
		name string
		size int
	}
	files := []file{{"a.txt", 120}, {"b.png", 34000}, {"c.go", 2100}}
	t := ui.Table{Columns: []ui.Column{
		{Title: "Name", Width: 200},
		{Title: "Size", Width: 80, Align: ui.AlignEnd},
	}, Multi: true}
	ui.Run(ui.Options{Title: "Files"}, func(u *ui.Ctx) {
		res := u.Table("files", &t, len(files), func(row, col int) {
			if col == 0 {
				u.Label(files[row].name)
			} else {
				u.Labelf("%d", files[row].size)
			}
		})
		if res.Sorted {
			slices.SortFunc(files, func(a, b file) int {
				d := strings.Compare(a.name, b.name)
				if t.SortCol == 1 {
					d = a.size - b.size
				}
				if t.Desc {
					d = -d
				}
				return d
			})
			t.ClearSelection()
		}
		u.Labelf("%d selected", len(t.SelectedRows()))
	})
}

// The editor edits a document the program keeps.
func ExampleCtx_Editor() {
	doc := ui.NewTextDoc("package main\n\nfunc main() {}\n")
	opts := ui.EditorOptions{LineNumbers: true, Wrap: true}
	ui.Run(ui.Options{Title: "Editor"}, func(u *ui.Ctx) {
		if u.Button("Upper case") {
			doc.ReplaceSelection(strings.ToUpper(doc.SelectedText()))
		}
		u.Editor("text", doc, &opts)
		a, c := doc.Selection()
		u.Labelf("line %d, %d characters selected", c.Line+1, len(doc.Range(min2(a, c))))
	})
}

func min2(a, b ui.Pos) (ui.Pos, ui.Pos) {
	if b.Less(a) {
		return b, a
	}
	return a, b
}

// A tree reads children only for the open items.
func ExampleCtx_Tree() {
	sel := ""
	ui.Run(ui.Options{Title: "Tree"}, func(u *ui.Ctx) {
		u.Tree("tree", &sel, func() {
			u.Expanded(true).TreeItem("fruit", "Fruit", func() {
				u.TreeItem("apple", "Apple", nil)
				u.TreeItem("pear", "Pear", nil)
			})
			u.TreeItem("veg", "Vegetables", func() {
				u.TreeItem("leek", "Leek", nil)
			})
		})
		u.Label("Selected: " + sel)
	})
}

// A canvas gives the pointer's input first, then a painter.
func ExampleCtx_Canvas() {
	var dots [][2]float64
	ui.Run(ui.Options{Title: "Dots"}, func(u *ui.Ctx) {
		p, in := u.Canvas("dots")
		if in.Pressed {
			dots = append(dots, [2]float64{in.X, in.Y})
		}
		w, h := p.Size()
		p.Rect(0, 0, w, h, 0, color.NRGBA{255, 255, 255, 255})
		for _, d := range dots {
			p.Circle(d[0], d[1], 5, color.NRGBA{200, 40, 40, 255})
		}
		p.Text(8, 8, fmt.Sprintf("%d dots: click to add", len(dots)), p.Theme().Text)
	})
}

// Menus and dialogs are closures as well.
func ExampleCtx_MenuBar() {
	about := false
	ui.Run(ui.Options{Title: "Menus"}, func(u *ui.Ctx) {
		u.MenuBar(func() {
			u.Menu("&File", func() {
				if u.MenuItem("E&xit", "Alt+F4") {
					u.Close()
				}
			})
			u.Menu("&Help", func() {
				if u.MenuItem("&About", "F1") {
					about = true
				}
			})
		})
		if u.Shortcut(ui.KeyF1, ui.Mods{}) {
			about = true
		}
		u.Message("about", "About", "A program made with the ui package.", &about)
	})
}
