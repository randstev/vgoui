# Writing programs with vgoui

All that is needed to write a desktop program with package `github.com/randstev/vgoui/ui`
(pure Go, no cgo; Windows, Linux, macOS). Every `go` block here is compiled
by a test, so what it shows is how the library is now. `go doc github.com/randstev/vgoui/ui
Ctx.Table` tells more about one function; `examples/` has whole programs.

## A program

```go
package main

import "github.com/randstev/vgoui/ui"

type app struct {
	name     string
	greeting string
}

func (a *app) view(u *ui.Ctx) {
	u.Label("Name:")
	u.TextBox("name", &a.name)
	if u.Button("Greet") {
		a.greeting = "Hello, " + a.name + "!"
	}
	u.Label(a.greeting)
}

func main() {
	a := &app{}
	ui.Run(ui.Options{Title: "Hello", Width: 320, Height: 160}, a.view)
}
```

Build: `go build`; on Windows `go build -ldflags -H=windowsgui` for no
console.

One program may be a server and a window: importing `ui` opens and loads nothing, so on a
machine without a display (no X11, no Wayland, not even libX11) all but the windows works.
`ui.Run` there returns an error, `ui.CanOpen()` asks beforehand:

```go
func main() {
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		serve() // never calls ui
		return
	}
	if err := ui.Run(ui.Options{Title: "Client"}, view); err != nil {
		os.Exit(1) // no display; the reason is on stderr already
	}
}

func serve()            {}
func view(u *ui.Ctx) { u.Label("Hello") }
```

The server part calls nothing of `ui` from goroutines: what waits for the UI thread (the
clipboard, the tray) would wait for ever, as no window runs its loop.

For a server build with `CGO_ENABLED=0`: with cgo the program asks for the glibc of the
machine it was built on or a newer one. On Alpine the same program starts once there is
a link, made by root (x86-64), from the loader of glibc it asks for to the one of musl:

```sh
mkdir -p /lib64 && ln -s /lib/ld-musl-x86_64.so.1 /lib64/ld-linux-x86-64.so.2
```

## The rules

1. **view describes the whole window from the program's data**, and runs on
   every event (a key, a move of the pointer). There are no widget objects
   to keep, to update or to connect: change the data, and the next run shows it.
2. **A widget call returns what happened** to it: `if u.Button("OK") {...}`.
   It edits the program's values through pointers: `&a.name`.
3. **view must be quick and without side effects of its own.** No file reads,
   requests or sleeps in it, except inside an `if` of a widget, and long ones
   in a goroutine. It may run up to three times for one event.
4. **Only the UI thread touches the data view reads.** A goroutine brings its
   result with `ui.Post(func() { a.data = x; u.Wake() })`. `ui.Post` runs a
   function on the UI thread; `u.Wake()` runs view again.
5. **Ids.** A widget is known by its label or id and the ids around it. In a
   loop wrap each row with `u.ID(i, func() {...})`, or `u.PushID(key)` (an int;
   `u.PushIDString(key)` for a string) ... `u.PopID()`, with a key that stays with
   the row when rows move. Two buttons with
   one label: `"Delete##2"` shows `Delete`.
6. **Settings of the next widget chain before it**: `u.Weight(1).TextBox(...)`,
   `u.Enabled(ok).Primary().Button("Save")`.
7. **Questions about the last widget come after it**: `u.Focused()`,
   `u.Hovered()`, `u.Clicked()`, `u.DoubleClicked()`, `u.Submitted()`, `u.Focus()`, `u.SelectAll()`
   (a text box focused with its text selected, as an address bar on Ctrl+L), `u.Reveal()`,
   `u.Tooltip("...")`, `u.ContextMenu(...)`, `u.DragSource(...)`, `u.DropIndex()`, `u.Popover(...)`.
8. Sizes are logical pixels; the screen's scale is handled.

## Mistakes to avoid

- The shortcut of `MenuItem("&Save", "Ctrl+S")` is only shown: also check
  `u.Shortcut(ui.KeyS, ui.Mods{Ctrl: true})`, each run of view.
  `Ctrl` means Cmd on a Mac (where Ctrl itself works too).
- `Dialog`, `Message`, `Confirm`, `Prompt`, `Popover` are called on every run,
  not inside the `if` of the button: they look at `*open` themselves.
- A dialog is a window of its own, with a title bar; its cross gives
  `DialogCancel`. `Options{Dialogs: ui.DialogsInside}` or `u.SetDialogs(ui.DialogsInside)`
  shows it inside the window, as in tests.
- After `Dialog` accepts, set `open = false` yourself. `Confirm`, `Prompt`
  and `Message` close by themselves.
- A widget made `Enabled(false)` loses the keyboard focus; it does not get it back by itself.
- A `Label` whose text changes is fine; a `Button`, `Checkbox` or `TextBox`
  whose label or id changes is another widget, and loses its focus.
- A custom close: `CloseRequested` is true once; then nothing closes until
  `u.Close()`. `MinimizeRequested` likewise: then `u.Hide()` (to the tray) or
  `u.Minimize()`.
- To open a window from a widget: `ui.Post(func() { ui.Open(opts, view) })`.
- A `Scroll`, `List`, `Table`, `Tree`, `Editor`, `Canvas`, `SplitH` takes the free
  space by itself; others take it with `Weight(1)`. A `Row` in a column is as
  high as its children: `u.Weight(1).Row(...)` for one that fills the window.
- A `List` in a `Scroll` has no height of its own: give it `Size(0, 200)`.
- `List`, `Table` and `GridView` call the row (cell) function for the visible ones only.
- `u.WakeIn(d)` is called in every run (a clock), not once.
- A screen reader names a field by the `Label` before it (or its `Placeholder`),
  an `IconButton` by its tip: give them.
- `ImageChanged(img, rect)` after drawing on an `*image.RGBA` that is shown. A program
  that makes a new picture for each frame (in a goroutine, say) tells
  `ImageFollows(img, prev, rect)`: drawn in the place of `prev`, only that part is drawn.
- A `Table`, a `Chart` live in the program's data, not in view: they keep what the
  user did (widths, sort, filters, zoom).
- A `Table` with `Column.Value` sorts, filters, groups and sums by itself, and asks the
  values again when the number of rows changes: after changing values in place, `t.Refresh()`.
  The rows given to `cell` and in the selection stay the program's, wherever they are shown.
- On a Mac `MenuBar` is in the system's menu bar (`Options{Menus: ui.MenuInWindow}` keeps
  it in the window); a pick makes `MenuItem` true as ever. A key with Cmd goes to the
  widgets and `Shortcut` first, then to the items.

## Layout

```go
u.Grid(2, []float64{0, 1}, func() { // a form: the second column grows
	u.Label("Name:")
	u.TextBox("name", &s)
	u.Label("Volume:")
	u.Row(func() {
		u.Weight(1).Slider("volume", &f, 0, 100, 1)
		u.Size(40, 0).Labelf("%.0f", f)
	})
})
u.Spacer() // takes the free space: what follows is at the bottom
u.Row(func() {
	u.Spacer()
	u.Button("Cancel")
	u.Primary().Button("OK")
})
```

| Call | What it makes |
|---|---|
| `Col(f)`, `Row(f)`, `Grid(cols, weights, f)`, `Wrap(f)` | a column, a row, a table of cells, a row that goes on below |
| `Group(title, f)`, `Foldout(label, &open, f)` | a frame with a title, a part that folds |
| `Scroll(id, f)`, `ScrollXY(id, f)` | a column that scrolls |
| `ScrollX(id, f)` | a row that scrolls sideways, its children as high as it: a board |
| `ScrollView(id, &scroller, f)` | one the program moves and asks: to the end, at the start; a feed, a log |
| `VirtualView(id, &scroller, count, key, row)` | the same over millions of rows of any heights: only those in sight are recorded |
| `Stack(f)` | layers: a button over a feed, a mark over a picture |
| `SplitH(id, &frac, left, right)`, `SplitV` | two parts with a handle between |
| `Tabs(id, &sel, names)` | a row of tabs; then `switch sel` |
| `TabBar(id, &sel, names) (changed, closed)` | tabs of documents with crosses |
| `TabStrip(id, &sel, tabs) TabStripResult` | tabs of editors: too many scroll and are listed, pinned, changed, dragged |
| `Dock(id, &dock, panel) DockResult` | panels in groups of tabs and splits, docked by dragging their tabs |
| `MenuBar`, `Toolbar`, `StatusBar` | across the window: first, next, last |
| `Spacer()`, `Space(px)`, `Separator()` | free space, some space, a line |

Before a node: `Weight(k)` its share of the free space, `Size(w, h)` (0: its own),
`Align(ui.AlignStart/Center/End/Fill)` across, `Padding(px)`, `Spacing(px)` of a
container, `MaxWidth(px)`, `Enabled(false)`. `WindowPadding(0)` for a window without a margin.
A `Col`, `Row`, `Wrap` or `Grid` with a `Look{Fill, Border, Radius, FillHover}` is a panel:
a card, a bubble; `Hovered()` and `Clicked()` after it tell of the pointer in it.

## Widgets

| Call | Result |
|---|---|
| `Label(s)`, `Labelf(format, ...)` | |
| `Text(s)` | a paragraph that wraps |
| `RichText(parts...)`, `ui.Markup(s)` | the link clicked; bold, code, links in a paragraph, selectable |
| `Link(s)` | clicked; see `ui.OpenURL` |
| `Button(s)`, `IconButton(icon, tip)` | clicked |
| `ToggleButton(s, on)`, `IconToggle(icon, tip, on)` | clicked; the program flips `on` |
| `Checkbox(s, &b)`, `Switch(s, &b)` | changed |
| `Radio(s, &n, value)`, `Segments(id, &n, names)`, `Combo(id, &n, names)` | changed |
| `Slider(id, &f, lo, hi, step)`, `Number(id, &f, lo, hi, step)` | changed |
| `TextBox(id, &s)`, `Password(id, &s)`, `TextArea(id, &s)`, `Suggest(id, &s, items)` | changed |
| `ColorButton(id, &col)`, `ColorPicker`, `DateButton(id, &time)`, `Calendar` | changed |
| `Editor(id, doc, &opts)` | changed; over a `ui.TextDoc` |
| `RichEditor(id, doc, &opts)` | `RichResult`: changed, the link clicked; over a `ui.RichDoc` (bold, lists, links, quotes) |
| `Tokens(id, &list)` | changed; chips of a `ui.TokenList`: addresses, tags |
| `List(id, count, &sel, row)`, `Table(id, &t, rows, cell)`, `TableTree(id, &t, children, cell)`, `Tree(id, &key, f)` | see below |
| `Chart(id, &ch, f)`, `Sparkline(values)` | `ChartResult`: hovered, clicked, zoomed |
| `Progress(0..1)`, `Progress(-1)`, `Spinner()` | |
| `Image(img)`, `IconLabel(icon)`, `Canvas(id)` | |
| `Avatar(name, img)`, `Badge(text)` | a picture or initials in a circle; a count in a pill |
| `KeyCapture(id, &chord)`, `MatchLabel(text, at)` | changed: the keys pressed in it; a label with the letters of a search in bold |
| `QuickPick(id, &pick, items)` | the item picked, -1: a command palette at the top of the window |
| `GridView(id, &grid, count, cell)`, `GridSections(id, &grid, sections, head, cell)` | `GridResult`: thousands of cells of one size, pictures; see Photos |
| `ImageView(id, &view, img)` | a picture that zooms and moves: the painter and input of its canvas |
| `Rating(id, &n, most)` | changed; stars |
| `Steps(id, &cur, names)` | changed: the steps of a wizard, done ones gone back to |
| `KeyBox(id, &key, &mods)`, `FieldLabel(s)` | changed: a shortcut pressed; the label of the next field, `"&Name:"` |

Before a widget: `Icon(icon)` and `Primary()` of a button, `Color(col)` of a text,
`Style(ui.Bold|ui.Italic|ui.Mono)`, `FontSize(px)`, `Placeholder(s)` of a field,
`Lines(lo, hi)` (a `TextArea` as high as its text) and `SubmitOnEnter()` of a `TextArea`,
`Look(ui.WidgetStyle{...})` of anything; of forms `Invalid(msg)`, `Required()`, `Mixed(on)`,
`OnEnter()`, `OnEscape()`, `AccessName(s)`, `AccessDescription(s)` (see below).
`Multi(&listSelection)` of a `List`, `Trailing(s)` of a `TreeItem` (a count; `Icon`, `Color`,
`Style` too), `Look(ui.WidgetStyle{...})` of anything.
Icons are the constants `ui.IconSave`, `ui.IconAdd`... (`go doc github.com/randstev/vgoui/ui Icon`).
Colours of the theme: `u.Theme().Accent`, `.DimText`...

## Recipes

### A list, a table, a tree

```go
type person struct {
	name string
	age  int
}

var people []person
var sel int
var table = ui.Table{Columns: []ui.Column{
	{Title: "Name", Width: 200},
	{Title: "Age", Width: 60, Align: ui.AlignEnd},
}, Multi: true}

func sortPeople() {
	slices.SortStableFunc(people, func(x, y person) int {
		d := strings.Compare(x.name, y.name)
		if table.SortCol == 1 {
			d = x.age - y.age
		}
		if table.Desc {
			d = -d
		}
		return d
	})
}

func view(u *ui.Ctx) {
	if u.List("list", len(people), &sel, func(i int) { u.Label(people[i].name) }) {
		// the selection changed
	}
	res := u.Table("table", &table, len(people), func(row, col int) {
		switch col {
		case 0:
			u.Label(people[row].name)
		case 1:
			u.Labelf("%d", people[row].age)
		}
	})
	if res.Sorted {
		sortPeople()
	}
	if res.Activated { // a double click or Enter
		u.Toast(people[table.Cursor].name)
	}
	u.ContextMenu("menu", func() {
		if u.MenuItem("&Delete", "Del") {
			for _, row := range slices.Backward(table.SelectedRows()) {
				people = slices.Delete(people, row, row+1)
			}
			table.ClearSelection()
		}
	})
}

var key string

func tree(u *ui.Ctx) {
	u.Tree("tree", &key, func() {
		u.Expanded(true).TreeItem("a", "Animals", func() { // run only while open
			u.TreeItem("a/cat", "Cat", nil)
			u.TreeItem("a/dog", "Dog", nil)
		})
	})
}
```

### A data grid, a tree in columns

```go
type item struct {
	name  string
	price float64
	group string
	kids  []int
}

var items []item
var roots []int
var grid = ui.Table{Multi: true, FilterRow: true, GroupPanel: true, Checks: true, Columns: []ui.Column{
	{Title: "Name", Width: 160, Pin: ui.PinLeft, Value: func(r int) any { return items[r].name },
		Set: func(r int, v any) error { items[r].name = v.(string); return nil }}, // editable: F2, a double click
	{Title: "Group", Value: func(r int) any { return items[r].group }},
	{Title: "Price", Align: ui.AlignEnd, Sum: ui.SumTotal, Grow: 1, Edit: ui.EditNumber,
		Value:  func(r int) any { return items[r].price },
		Set:    func(r int, v any) error { items[r].price = v.(float64); return nil },
		Format: func(v any) string { return fmt.Sprintf("%.2f", v) },
		Style:  func(r int) ui.CellStyle { return ui.CellStyle{Bar: items[r].price / 100} }},
}}

func data(u *ui.Ctx) {
	u.Placeholder("Search").TextBox("search", &grid.Search) // each word in a cell
	res := u.Table("grid", &grid, len(items), nil)          // nil: the values are shown
	if res.Edited {
		save()
	}
	u.Labelf("%d shown", grid.Shown())
	layout := grid.Layout() // widths, order, pins, sort, filters: SetLayout next time
	_ = layout
	// the same table over a tree: children(-1) are the rows at the top
	u.TableTree("tree", &grid, func(r int) []int {
		if r < 0 {
			return roots
		}
		return items[r].kids
	}, nil)
}

func save() {}
```

The user sorts by a title (Shift for one more key), resizes and moves the titles,
and its menu filters (`"> 5"`, `"=abc"`, `"1..9"`, a list of the values), groups,
pins, sizes to fit and hides. `Cells: true` is a spreadsheet: a cell cursor, ranges,
Ctrl+C and Ctrl+V as tab-separated text. Also `RowDrag` (`res.Moved`), `Detail`
(a row opens to more), `RowStyle`, `Lines`, `Stripes`, `Export(',')` for CSV.

### Charts

```go
var sales = ui.Chart{Title: "Sales", X: ui.Axis{Categories: []string{"Q1", "Q2", "Q3", "Q4"}}}
var trend = ui.Chart{Title: "Visitors", X: ui.Axis{Time: true}}

func charts(u *ui.Ctx, days []time.Time, visits, mobile []float64) {
	res := u.Chart("sales", &sales, func(p *ui.Plot) {
		p.Bars("2024", []float64{12, 19, 7, 15}).Values()
		p.Bars("2025", []float64{15, 21, 9, 18})
	})
	if res.Clicked {
		u.Toast(fmt.Sprintf("%s %s", res.Series, sales.X.Categories[res.Index]))
	}
	u.Chart("trend", &trend, func(p *ui.Plot) {
		xs := ui.Times(days)
		p.Line("Desktop", xs, visits).Fill()
		p.Line("Mobile", xs, mobile).Smooth()
		p.LineY(1500, "Target")
	})
	u.Sparkline(visits) // a small line, for a cell or a figure
}
```

Also `Area` (`.Stack`), `Range`, `Scatter`, `Bubbles`, `Histogram`, `Candles`, `Boxes`,
`Waterfall`, `Pie` (`.Donut`), `Radar`, `HeatMap`, `Gauge`, `Lollipop`, `Dumbbell`, `Violin`;
`BandX`, `BandY`, `LineX`, `Note`. `Axis`: `Log`, `Min`/`Max`, `Format`, `Inverse`, `Right`;
`Chart.Y2` with `.OnY2()`. A series: `.Color`, `.Width`, `.Dashed`, `.Smooth`, `.Step`,
`.Marker(ui.MarkerDiamond, 5)`, `.Format(f)` of its values, `.FillOpacity(0.4)`, `.Values()`.
A chart: `Stacking: ui.StackPercent` (or `StackCenter`, a stream graph), `Palette`, `Legend`,
`Tooltip`, `Horizontal`. Crowded categories are written aslant. The user points for the
values, clicks the legend to hide a series, zooms with the wheel, drags, Shift+drags a box,
double-clicks for all (the zoom stays within the data; Y fits what is shown, `KeepY` keeps it
all); its menu copies the picture and the data. NaN and ±Inf leave a gap.
`go run . charts` is a gallery of every kind with what it can be set to.

### Markets

```go
type stock struct {
	t, o, h, l, c, vol []float64 // t: seconds, ui.Times
	chart              ui.Chart
}

func newStock() *stock {
	s := &stock{}
	s.chart = ui.Chart{Title: "ACME", Crosshair: ui.CrosshairSnap, FitY: true,
		X: ui.Axis{Time: true, Gapless: true}, // trading days evenly: no nights, no weekends
		Y: ui.Axis{Right: true, Format: func(v float64) string { return fmt.Sprintf("%.2f", v) }}}
	return s
}

func (s *stock) view(u *ui.Ctx) {
	_, lo, hi := ui.Bollinger(s.c, 20, 2)
	macd, signal, hist := ui.MACD(s.c, 12, 26, 9)
	u.Chart("stock", &s.chart, func(p *ui.Plot) {
		p.Range("Bollinger", s.t, lo, hi)
		p.Candles("ACME", s.t, s.o, s.h, s.l, s.c).LastValue(true) // or .Hollow(), p.OHLC
		p.Line("SMA 50", s.t, ui.SMA(s.c, 50))
		p.Pane(0.15, ui.Axis{Title: "Volume"}) // a plot under, the same X
		p.Volume("Volume", s.t, s.vol, s.o, s.c)
		p.Pane(0.2, ui.Axis{Title: "RSI 14", Min: 0, Max: 100})
		p.BandY(30, 70, "")
		p.Line("RSI", s.t, ui.RSI(s.c, 14))
		p.Pane(0.2, ui.Axis{Title: "MACD"})
		p.Columns("Histogram", s.t, hist) // green up, red down
		p.Line("MACD", s.t, macd)
		p.Line("Signal", s.t, signal)
	})
}
```

`Pane(share, y)` starts a plot under the others: what follows goes into it; the wheel and the
drags move all together, the labels of X are under the last, the tooltip lists all the series
at the X. Indicators are pure (NaN while they warm up): `SMA`, `EMA`, `WMA`, `Bollinger`, `RSI`,
`MACD`, `Stochastic`, `ATR`, `TrueRange`, `VWAP` (by days with times: its `Line` with `.Sessions()`
breaks where a day starts, no jump across the night), `HeikinAshi` (candles
of its own). `.Colors(up, down)` of candles, volume, columns; `.Overlay(0.2)` puts a series (the
volume) at the foot of its plot on a hidden scale; `.LastValue(line)` writes the last value on
the scale. `p.Bids`, `p.Asks`: a depth chart of an order book. Candles are as wide as the room
between their xs, on whole pixels; thousands become lines from the low to the high.

### More charts

```go
type more struct {
	disk                     *ui.ChartNode // a tree: a leaf has a Value, a group the sum of its Children
	tree, flows, wind, plan  ui.Chart
	cal, cars, kpis          ui.Chart
	days                     []time.Time
	counts                   []float64
	tasks                    []ui.Task
	axes                     []string
	records                  [][]float64
}

func (m *more) view(u *ui.Ctx) {
	res := u.Chart("tree", &m.tree, func(p *ui.Plot) {
		p.Treemap("Disk", m.disk).DrillDown() // or p.Sunburst, p.Icicle; .Levels(2)
	})
	if res.Clicked && res.Node != nil { // Esc or Backspace: a level up
		u.Toast(res.Node.Name)
	}
	u.Chart("flows", &m.flows, func(p *ui.Plot) {
		p.Sankey("Energy", []ui.Flow{{From: "Gas", To: "Power", Value: 40}, {From: "Power", To: "Homes", Value: 25}})
	})
	u.Chart("wind", &m.wind, func(p *ui.Plot) {
		p.Polar(ui.PolarOptions{Compass: true})
		p.Rose("Calm", []float64{3, 5, 2, 8, 6, 4, 7, 5}).Stack("w")
		p.Rose("Strong", []float64{1, 2, 1, 4, 3, 1, 2, 2}).Stack("w")
	})
	u.Chart("cal", &m.cal, func(p *ui.Plot) {
		p.Calendar("Commits", m.days, m.counts, ui.CalendarOptions{FirstDay: time.Monday})
	})
	u.Chart("plan", &m.plan, func(p *ui.Plot) {
		p.Gantt("Plan", m.tasks, ui.GanttOptions{Today: time.Now(), List: true})
	})
	u.Chart("cars", &m.cars, func(p *ui.Plot) {
		p.Parallel("Cars", m.axes, m.records, ui.ParallelOptions{Color: m.axes[0]})
	})
	u.Chart("kpis", &m.kpis, func(p *ui.Plot) {
		p.Bullets("KPI", []ui.Bullet{{Name: "Revenue", Value: 270, Target: 250, Ranges: []float64{150, 225, 300}}})
	})
}
```

Trees: `Treemap`, `Sunburst`, `Icicle` over a `*ui.ChartNode` (`.DrillDown()`, `.Levels(n)`,
`.ByHeat(format)` colours by `Node.Heat`; `Chart.DrillTo`, `DrillPath`; `res.Node`). Flows:
`Sankey([]ui.Flow)` (cycles left out), `Funnel(labels, values)` (`.Pyramid()`), `Chord(matrix)`;
`.Nodes(names...)` orders them. Polar: `p.Polar(opts)` then `PolarBars`, `Rose`, `PolarLine`,
`PolarDots`; X is the angle (categories or degrees), Y the radius. Time: `Calendar` (a year a
block, `CalendarOptions` of colours, levels, the first weekday), `Gantt` (`Task` with `Group`,
`Progress`, `Milestone`, `After`). More: `Parallel`, `Bullets`, `Marimekko(segments, values)`,
`Contour(name, xs, ys, z, levels)`. The words they show are of `ui.Texts`.

### Code

```go
func code(u *ui.Ctx, doc *ui.TextDoc, path string) {
	u.Editor("code", doc, &ui.EditorOptions{
		Language: ui.LanguageFor(path), // Go, Python, SQL, JSON, HTML... or a ui.Language of one's own
		LineNumbers: true, Folding: true, AutoClose: true, MatchBrackets: true,
		Occurrences: true, Ligatures: true,
	})
}
```

Several carets: Alt+click, Ctrl+D (the next place of the word), Ctrl+Shift+L (all),
Ctrl+Alt+Up/Down; Escape leaves one. Alt+Up/Down moves lines, Shift+Alt copies them,
Ctrl+Shift+K deletes, Ctrl+/ comments, Ctrl+Shift+[ and ] fold. `doc.Selections()`,
`doc.SetSelections`, `doc.Fold(line, on)`, `doc.FoldAll`.

### Themes, density, zoom

```go
func looks(u *ui.Ctx, dark bool) {
	t := ui.LightTheme().WithDensity(ui.DensityCompact).WithAccent(color.NRGBA{0x8A, 0x3F, 0xD1, 255})
	t.Styles.Button.Radius = 12 // every button
	u.SetTheme(t)
	u.Look(ui.WidgetStyle{Fill: u.Theme().Danger, Text: color.NRGBA{255, 255, 255, 255}}).Button("Delete")
	u.Padding(8).Themed(ui.DarkTheme(), func() { // a part in a theme of its own
		u.Label("A dark panel")
	})
	u.ZoomKeys() // Ctrl + and -, Ctrl+0; or u.SetZoom(1.25), Options.Zoom
}
```

`ui.Themes()` are the library's themes by name (Nord, Solarized, Dracula...); a `Theme`
is saved and read as JSON with `"#rrggbb"` colours. `Options.Adjust` changes the
desktop's theme of `SystemTheme`.

### Menus, shortcuts, dialogs, files

```go
type app struct {
	path    string
	doc     *ui.TextDoc
	lose    bool
	about   bool
	options bool
	wrap    bool
}

var textFiles = []ui.FileFilter{{Name: "Text", Patterns: []string{"*.txt"}}}

func (a *app) open(u *ui.Ctx) {
	// the answer comes later, on the UI thread
	u.OpenFile(ui.FileDialog{Title: "Open", Filters: textFiles}, func(paths []string, err error) {
		if err != nil || len(paths) == 0 { // none: cancelled
			return
		}
		if b, err := os.ReadFile(paths[0]); err == nil {
			a.path = paths[0]
			a.doc.SetText(string(b))
			a.doc.MarkSaved()
		}
	})
}

func (a *app) view(u *ui.Ctx) {
	u.MenuBar(func() {
		u.Menu("&File", func() {
			if u.MenuItem("&Open…", "Ctrl+O") {
				a.open(u)
			}
			u.MenuSeparator()
			if u.MenuItem("&Options…", "") {
				a.options = true
			}
		})
		u.Menu("&View", func() { u.MenuCheck("&Wrap", "", &a.wrap) })
	})
	if u.Shortcut(ui.KeyO, ui.Mods{Ctrl: true}) {
		a.open(u)
	}
	u.Editor("text", a.doc, &ui.EditorOptions{LineNumbers: true, Wrap: a.wrap})
	u.StatusBar(func() { u.Label(a.path) })

	if files, ok := u.Dropped(); ok { // dragged to the window
		a.path = files[0]
	}
	if u.CloseRequested() {
		if a.doc.Modified() {
			a.lose = true
		} else {
			u.Close()
		}
	}
	// the dialogs: called always, shown while open
	if u.Confirm("lose", "Unsaved", "Lose the changes?", "Lose", "Cancel", &a.lose) == ui.DialogAccept {
		u.Close()
	}
	u.Message("about", "About", "A text editor", &a.about)
	if a.options {
		r := u.Dialog("options", "Options", &a.options, func() {
			u.Checkbox("Wrap long lines", &a.wrap)
			if u.Primary().Button("Close") {
				a.options = false
			}
		})
		if r != ui.DialogNone { // Enter or Escape
			a.options = false
		}
	}
}
```

### Forms, validation, languages

```go
type form struct {
	name, mail string
	all        bool
	parts      [2]bool
	page       int
	lang       int
}

func (f *form) view(u *ui.Ctx) {
	u.Steps("steps", &f.page, []string{"Account", "Parts", "Done"}) // a click goes back
	u.FieldLabel("&Name *") // Alt+N goes to the field after it
	err := ""
	if f.name == "" {
		err = "Enter your name"
	}
	u.Required().Invalid(err).TextBox("name", &f.name) // shown once left, or by FocusInvalid
	u.FieldLabel("&Mail")
	u.Invalid(mailError(f.mail)).Placeholder("name@example.com").TextBox("mail", &f.mail)
	some := f.parts[0] != f.parts[1]
	if u.Mixed(some).Checkbox("&All parts", &f.all) { // a click on a mixed one: on
		f.parts = [2]bool{f.all, f.all}
	}
	if u.Combo("lang", &f.lang, []string{"English", "Русский", "עברית"}) {
		ui.SetTexts(ui.TextsFor([]string{"en", "ru", "he"}[f.lang])) // Hebrew mirrors the windows
	}
	u.Row(func() {
		u.Spacer()
		if u.OnEscape().Button("Cancel") { // Escape no widget took
			u.Close()
		}
		if u.OnEnter().Primary().Button("&Next") && !u.FocusInvalid() { // Enter; Alt+N
			f.page++
			u.Announce("Step 2 of 3") // for screen readers
		}
	})
}

func mailError(s string) string {
	if !strings.Contains(s, "@") {
		return "Enter an address like name@example.com"
	}
	return ""
}
```

`Invalid(msg)` before a field ("" is valid): once the user left the field, or after
`FocusInvalid` (the button after the fields: shows all, focuses the first, says it), the
border is red, `msg` is under the field and screen readers hear it is invalid with `msg`.
`AllValid()` tells whether no field so far was invalid: `u.Enabled(u.AllValid())`.
"&" in a `Button`, `Checkbox`, `Radio`, `Switch`, `ToggleButton`, `FieldLabel` is a mnemonic
(Alt and the letter, underlined while Alt is held; not on a Mac in a text field: Option types
there); "&&" is "&". `ui.PasswordStrength(s)` is 0..4 for a meter; show or hide a password
by `Password` or `TextBox` of the same id, the focus stays. `u.KeyBox` takes a shortcut,
`ui.ShortcutText(k, m)` writes one. `AccessName`, `AccessDescription` name a widget for screen
readers when no `Label` before it does ("Name *" is read "Name").
**Right to left**: `ui.TextsFor("he")` or `"ar"` (`Texts.RightToLeft`), or `u.SetRTL(true)`,
mirror the window: rows from the right, a grid's first column on the right, the bar of a
scroll on the left, check boxes, sliders, progress, switches and arrows (`IconLeft`, `IconUndo`...)
turned, menus open to the left; Left and Right swap in tabs, segments, sliders, steps, trees
and menus; texts keep their order, fields put theirs on the right. Tables, editors, canvases
and charts stay left to right inside. `u.RTL()` tells. The built-in font has no Hebrew or
Arabic: the system's fonts are used (in tests only with `VGOUI_FALLBACK=1`).
`go run . wizard` is a setup wizard and its settings in English, Russian and Hebrew.

### Work in the background

```go
type app struct {
	busy   bool
	result string
	err    error
}

func (a *app) load(u *ui.Ctx, url string) {
	a.busy = true
	go func() {
		res, err := fetch(url) // slow
		ui.Post(func() {       // on the UI thread
			a.busy, a.result, a.err = false, res, err
			u.Wake()
		})
	}()
}

func (a *app) view(u *ui.Ctx) {
	if u.Enabled(!a.busy).Button("Load") {
		a.load(u, "https://go.dev")
	}
	if a.busy {
		u.Progress(-1)
	} else if a.err != nil {
		u.Text("Error: " + a.err.Error())
	} else {
		u.Text(a.result)
	}
}

func fetch(url string) (string, error) { return url, nil }

// a clock
func clock(u *ui.Ctx) {
	u.Label(time.Now().Format("15:04:05"))
	u.WakeIn(time.Second)
}
```

`u.Done()` is a channel closed with the window: stop goroutines by it.

### Drawing

```go
type app struct {
	points  []float64
	version int
	angle   float64
}

func (a *app) view(u *ui.Ctx) {
	p, in := u.Canvas("board") // the input first, then draw
	w, h := p.Size()
	if in.Pressed || in.Down && (in.DX != 0 || in.DY != 0) {
		a.points = append(a.points, in.X, in.Y)
		a.version++
	}
	p.Rect(0, 0, w, h, 4, p.Theme().Field)
	// what is heavy is drawn again only when its key changes
	p.Layer(a.version, func(p *ui.Painter) {
		p.Polyline(2, p.Theme().Accent, a.points...)
	})
	var t ui.Path
	t.MoveTo(-20, 0)
	t.CubicTo(-10, -30, 10, 30, 20, 0)
	a.angle = float64(u.Animate().UnixMilli()%6283) / 1000 // keeps view running
	p.Save()
	p.Translate(w/2, h/2)
	p.Rotate(a.angle)
	p.Stroke(&t, ui.Stroke{Width: 3}, color.NRGBA{0xE4, 0x6F, 0x2F, 255})
	p.Restore()
	p.TextIn(0, 0, w, h, "Draw here", p.Theme().DimText, ui.AlignCenter)
	u.SetCursor(ui.CursorCross)
}
```

Also: `Gradient`, `Circle`, `StrokeRect`, `StrokeCircle`, `Line`, `DashLine`, `Polygon`,
`Arc`, `Fill(path)`, `Image`, `Icon`, `Clip`, `Scale`, `MeasureText`. y goes down; angles are in
radians. A negative width of a line is in pixels whatever the scale. `in` also has
`Wheel`, `WheelX` (sideways), `WheelFine`, `WheelFineX` (with the parts a touchpad tells), `ScrollX`, `ScrollY` (the pixels to
scroll by, of a touchpad that tells them), `RightPress`, `MiddleDown`, `DoubleClick`, `Mods`,
`BackPress`/`BackReleased`, `ForwardPress`/`ForwardReleased` (the side buttons of a mouse; off a canvas
`u.BackButton()`, `u.ForwardButton()` are true once on their release, as a browser goes back);
`Pinch`, `PanX`, `PanY` of two fingers; `Pen`, `Eraser`, `Pressure`. A chart, a game
board or any widget of one's own is a `Canvas`. Off the screen:
`ui.DrawImage(w, h, scale, f)`. `u.GLView(id, key, draw)` is a `Canvas` with a picture of OpenGL under what is
drawn (package `github.com/randstev/vgoui/gl`; a trial; see `examples/scene`). Where `u.Underlays()` is true (a Mac),
`p.Underlay(ui.Underlay{Surface: ioSurface, Keep: owner}, x, y, w, h)` shows a picture that is in the memory
of the graphics (a frame of video) under the window's own, scaled by the system, without drawing it;
elsewhere draw it with `Image`.

### Drag and drop, a popover, typed letters

```go
func view(u *ui.Ctx) {
	for i := range items {
		u.ID(i, func() {
			u.Button(items[i])
			u.DragSource(i, items[i]) // the payload, the label by the pointer
			if from, ok := u.DropTarget(); ok {
				k := from.(int)
				items[k], items[i] = items[i], items[k]
			}
		})
	}
	if u.Button("Options") {
		open = !open
	}
	u.Popover("options", &open, func() { u.Checkbox("On", &on) })
	if s, ok := u.Typed(); ok { // no text box has the focus
		search += s
	}
}

var items = []string{"a", "b"}
var open, on bool
var search string
```

A text of your own on a canvas (a label edited in place in a drawing) takes the input method too: call
`u.TextInput` after the canvas in every pass in which it is edited, with the caret; the text comes from
`u.Typed`, the keys from `u.Shortcut`. It returns what is being composed, to draw at the caret.

```go
func view(u *ui.Ctx) {
	p, _ := u.Canvas("page")
	if s, ok := u.Typed(); ok {
		label += s
	}
	if r := []rune(label); len(r) > 0 && u.Shortcut(ui.KeyBackspace, ui.Mods{}) {
		label = string(r[:len(r)-1])
	}
	w, h := p.MeasureText(label, 0, 0)
	composing, _ := u.TextInput(10+w, 10, h)
	p.Text(10, 10, label+composing, p.Theme().Text)
}

var label string
```

### Widgets of your own

A package outside `ui` makes a widget as good as the library's: `u.Widget(id, spec)` records a node
that takes the pointer, the focus (Tab, a click, a ring), the keys and the wheel; it is laid out by
its natural size, painted with the theme and the `Look` before it, mirrored right to left, told to
screen readers and found by `Tester`. `ui.StateOf[T](u, key)` keeps its state by its id.

```go
package dial

import (
	"math"
	"strconv"

	"github.com/randstev/vgoui/ui"
)

type dialState struct{ from float64 } // the value where a drag began

// Dial is a knob of *v in 0..100: a drag up, the wheel, the arrows. True when it changed.
func Dial(u *ui.Ctx, id string, v *float64) bool {
	w := u.Widget(id, ui.WidgetSpec{Width: 48, Height: 48, Focusable: true, Wheel: true, Drags: true})
	st := ui.StateOf[dialState](u, id) // kept while the widget is shown, by its id
	old := *v
	if w.In.Pressed {
		st.from = *v
	} else if w.In.Down { // the pointer is its own until the release, inside or out
		*v = st.from + (w.In.PressY - w.In.Y)
	}
	*v += float64(w.In.Wheel)
	switch {
	case w.Key(ui.KeyUp), w.Key(ui.KeyRight): // right to left Left and Right are swapped for it
		*v++
	case w.Key(ui.KeyDown), w.Key(ui.KeyLeft):
		*v--
	}
	if x, ok := w.AccessSet(); ok { // a screen reader set it
		*v = x
	}
	*v = math.Max(0, math.Min(100, math.Round(*v)))
	sz, _ := w.Size() // its box: the painter draws in it, after the input
	th := w.Theme()   // with the Look before it; dimmed when disabled
	w.Arc(sz/2, sz/2, sz/2-3, 0.75*math.Pi, 0.75*math.Pi+1.5*math.Pi**v/100, 4, th.Accent)
	w.TextIn(0, 0, sz, sz, strconv.Itoa(int(*v)), th.Text, ui.AlignCenter)
	w.Access(ui.Access{Role: ui.RoleSlider, Min: 0, Max: 100, Num: *v}) // named by the Label before it
	return *v != old
}

// SearchField is made of other widgets: a scope of ids of its own, a state, the questions on its frame.
func SearchField(u *ui.Ctx, id string, s *string) (submitted bool) {
	u.PushIDString(id)
	defer u.PopID()
	lit := ui.StateOf[bool](u, "lit")
	border := u.Theme().Border
	if *lit {
		border = u.Theme().Accent
	}
	u.Look(ui.WidgetStyle{Border: border, Radius: 13}).Row(func() {
		u.Weight(1).Placeholder("Search").TextBox("text", s)
		submitted = u.Submitted()
		if *s != "" && u.IconButton(ui.IconClose, "Clear") {
			*s = ""
		}
	})
	if u.FocusInside() != *lit { // the frame follows the focus: once more
		*lit = !*lit
		u.Changed()
	}
	return submitted
}
```

`WidgetSpec`: `Width`, `Height` (natural; `u.MeasureText` for one by a text), `FillX` (as wide as its
column), `FillY`, `Grow` (its share of the free space); `Focusable`, `Wheel`, `Drags` (a finger drags
it, not scrolls), `Cursor`, `KeepLTR` (a chart: not mirrored). `w.In` is a `CanvasInput` with
`Clicked` (without a drag), `Dragging`, `PressX`/`PressY`: X is mirrored right to left, as the drawing
is; `w.Unmirrored(x, y, w, h, f)` keeps a check mark as it is. `w.Key(k)`, `w.Typed()`, `w.Activated()`
(a click, Space, Enter) take what they report. `w.FocusRing()` tells whether to ring the focus (asking
it means the widget draws its own). `w.AccessPart(access, x, y, w, h)` tells of a part (a chip, a
swatch): `Tester.Click("Red")` finds it. Settings before it and questions after it (`Focused`,
`Hovered`, `Clicked`, `Tooltip`, `ContextMenu`, `Popover`, `DragSource`) are as of any widget;
`u.Animate()` runs it again for a frame. `examples/widgetkit` is a library of eight such widgets
(a knob, chips, swatches, a range with two thumbs, a stepper, a sparkline, a ring, a search field),
and `go run . widgets` shows them.

### A chat

```go
type msg struct {
	id   int // stays with the message: its rows keep their place
	mine bool
	text string
}

type chat struct {
	msgs  []msg
	draft string
	feed  ui.Scroller // End: it starts at the end and follows new messages there
	older int         // pages of history to load
	jump  int         // the message to show
}

func newChat() *chat { return &chat{feed: ui.Scroller{End: true}} }

func (c *chat) view(u *ui.Ctx) {
	th := u.Theme()
	u.Weight(1).Stack(func() { // the feed, and a button over it
		u.Padding(10).ScrollView("feed", &c.feed, func() {
			for _, m := range c.msgs {
				u.ID(m.id, func() {
					look := ui.WidgetStyle{Fill: th.Field, Radius: 14}
					if m.mine {
						look = ui.WidgetStyle{Fill: th.Accent, Text: th.AccentText, Accent: th.AccentText, Radius: 14}
					}
					u.Row(func() {
						if m.mine {
							u.Spacer()
						} else {
							u.Size(32, 32).Avatar("Ann Lee", nil)
						}
						u.MaxWidth(420).Look(look).Padding(8).Col(func() { // a bubble
							if link := u.RichText(ui.Markup(m.text)...); link != "" {
								ui.OpenURL(link) // check the scheme first if others wrote it: openLink in examples/chat
							}
						})
						u.ContextMenu("msg", func() {
							if u.MenuItem("&Copy", "") {
								ui.SetClipboard(m.text)
							}
						})
					})
					if m.id == c.jump {
						u.Reveal() // scrolled to the middle
						c.jump = 0
					}
				})
			}
		})
		if !c.feed.AtEnd() {
			u.Align(ui.AlignEnd).Padding(16).Col(func() {
				if u.Look(ui.WidgetStyle{Fill: th.Field, Border: th.Border, Radius: 18}).IconButton(ui.IconDown, "Latest") {
					c.feed.ToEnd()
				}
			})
		}
	})
	if c.feed.AtStart() && c.older > 0 { // the history above: what is read stays in place
		c.older--
		c.msgs = append([]msg{{id: -len(c.msgs) - 1, text: "older"}}, c.msgs...)
	}
	u.Row(func() {
		u.Weight(1).Lines(1, 6).SubmitOnEnter().Placeholder("Message").TextArea("draft", &c.draft)
		if u.Submitted() && c.draft != "" { // Enter; Shift+Enter breaks the line
			c.msgs = append(c.msgs, msg{id: len(c.msgs) + 1, mine: true, text: c.draft})
			c.draft = ""
			c.feed.ToEnd()
		}
	})
	u.SetBadge("2") // unread, on the icon of the program
}
```

What a `ScrollView` keeps in place are the rows recorded under an `ID`: give each message
one. `Hovered()` after a row tells whether the pointer is on it (a toolbar of the message,
from the next run), `Clicked()` after a quote or a picture that it was clicked. The user
selects text in a `RichText` and copies it with Ctrl+C; `u.SelectedText()` is it, for a
menu. `List` rows are as high as their content (an avatar and two lines). `go run . chat`
is a whole messenger.

### Logs: a million rows

```go
type line struct {
	seq  uint64 // stays with the line: the key of its row
	text string // with the colours of a terminal: "\x1b[31mfailed\x1b[0m"
	more []string
}

type console struct {
	lines []line
	shown []int // the lines that pass the filter
	open  map[uint64]bool
	wrap  bool
	find  string
	feed  ui.Scroller // End: it follows the end until the user scrolls up
}

func (c *console) view(u *ui.Ctx) {
	if u.Shortcut(ui.KeyF3, ui.Mods{}) {
		c.feed.RevealRow(len(c.shown) / 2) // shown in the middle, at the next run
	}
	key := func(i int) uint64 { return c.lines[c.shown[i]].seq } // keys that grow: found quickest
	u.Spacing(0).VirtualView("log", &c.feed, len(c.shown), key, func(i int) {
		l := &c.lines[c.shown[i]]
		parts := u.ANSI(l.text) // its parts in colours readable on the theme
		if k := strings.Index(ui.StripANSI(l.text), c.find); c.find != "" && k >= 0 {
			parts = ui.Highlight(parts, [][]int{{k, k + len(c.find)}}, u.Theme().Warning)
		}
		u.Row(func() {
			if len(l.more) > 0 && u.Size(16, 16).IconButton(ui.IconRight, "More") {
				c.open[l.seq] = !c.open[l.seq] // the row gets higher: what is read stays
			}
			if c.wrap {
				u.Weight(1).Style(ui.Mono).RichText(parts...)
			} else {
				u.Weight(1).Style(ui.Mono).RichLine(parts...) // one line, cut at its end
			}
		})
		if c.open[l.seq] {
			for _, m := range l.more {
				u.Style(ui.Mono).Label(m)
			}
		}
	})
	first, last := c.feed.Rows() // in sight: for a "line 5 of 9"
	u.Labelf("%d–%d of %d", first+1, last+1, len(c.shown))
}
```

A `VirtualView` records only the rows in sight, each in a column of its own under the ID of
its key. It measures them as they are shown and takes the others to be as high as the
average; what is at the top stays in place when rows above it are added, removed or grow, and
with `End` it follows the end (`AtEnd`, `ToEnd`, `AtStart` as a `ScrollView`). Its bar moves
through the rows in proportion to their number; it takes the focus for the arrows and the
pages. A pass over a million rows takes some microseconds. Lines come from goroutines in
batches by `ui.Post`; filter and search a million in a goroutine too. `u.ANSI` turns the
escapes of a terminal into parts, `ui.StripANSI` takes them out to search, `ui.Highlight`
lights what was found. `go run . logs` is a whole log viewer; the chat's feed is one too.
### A board

```go
type card struct {
	id    int
	title string
}

type board struct {
	cols    [][]*card
	drops   []ui.Drop // of the last run: where a gap shows
	editing int
	text    string
}

func (b *board) view(u *ui.Ctx) {
	b.drops = slices.Grow(b.drops, len(b.cols))[:len(b.cols)]
	u.ScrollX("board", func() { // the columns, sideways
		for k := range b.cols {
			u.ID(k, func() {
				u.Size(260, 0).Col(func() { // as high as the board
					u.Scroll("cards", func() { b.cards(u, k) })
				})
				d := u.DropIndex() // what is dragged over the column, where it would land
				if cd, ok := d.Payload.(*card); ok && d.Dropped {
					b.move(cd, k, d.At)
				}
				b.drops[k] = d
			})
		}
	})
	u.DragPreview(func() { // the card in the hand
		if cd, ok := u.Dragging().(*card); ok {
			u.Look(ui.WidgetStyle{Fill: u.Theme().Field}).Padding(8).Col(func() { u.Text(cd.title) })
		}
	})
}

func (b *board) cards(u *ui.Ctx, k int) {
	d, n := b.drops[k], 0 // n counts the cards but the one dragged
	gap := func() {
		if _, ok := d.Payload.(*card); ok && d.At == n {
			u.Size(0, d.Size.Y).Look(ui.WidgetStyle{Fill: u.Theme().Selection}).Col(func() {})
		}
	}
	for _, cd := range b.cols[k] {
		if u.Dragging() == cd {
			continue // in the hand: it leaves its place
		}
		gap()
		n++
		u.ID(cd.id, func() {
			u.Glide(cd.id).Look(ui.WidgetStyle{Fill: u.Theme().Field}).Padding(8).Col(func() {
				if b.editing == cd.id {
					u.TextBox("title", &b.text)
					if u.Submitted() {
						cd.title, b.editing = b.text, 0
					}
					return
				}
				u.Text(cd.title)
			})
			u.Focusable()        // a click or Tab, then Focused and Shortcut
			u.DragSource(cd, "") // "": the DragPreview shows it
			if u.DoubleClicked() || u.Focused() && u.Shortcut(ui.KeyF2, ui.Mods{}) {
				b.editing, b.text = cd.id, cd.title
			}
			if u.Focused() && u.Shortcut(ui.KeyDelete, ui.Mods{}) {
				was := slices.Clone(b.cols[k])
				b.cols[k] = slices.DeleteFunc(b.cols[k], func(x *card) bool { return x == cd })
				u.ToastAction("Card deleted", "Undo", func() { b.cols[k] = was })
			}
		})
	}
	gap()
}

// move takes the card out of its column and puts it at the place at of the column k
func (b *board) move(cd *card, k, at int) {
	for j := range b.cols {
		b.cols[j] = slices.DeleteFunc(b.cols[j], func(x *card) bool { return x == cd })
	}
	b.cols[k] = slices.Insert(b.cols[k], min(at, len(b.cols[k])), cd)
}
```

`DropIndex` after a container counts the items with a `DragSource` in it (deeper too, but
not those in an item: the cards of a column that is dragged as a whole), along the way they
lie, the one dragged left out: remove it, insert it at `At`. Several containers may be under
the pointer: look at the type of the payload. While an item is dragged near the edge of a
`Scroll`, `ScrollXY`, `ScrollX` or `ScrollView`, that scrolls by itself; the drag goes on when
the item leaves its place. `Glide(key)` before a node moves it from where it was shown to its
new place in a moment (about 200 ms); the key follows it from one container to another; what
a scroll or the window's size moves does not glide. A press on a label with a tooltip in an
item drags the item. `go run . kanban` has it all: columns dragged too, swimlanes, filters,
the keyboard (Space picks a card up, arrows move it), undo.
### A tool with docking panels

```go
type tool struct {
	dock    ui.Dock // saved as JSON: json.Marshal(&t.dock), and back
	pick    ui.QuickPick
	keys    map[string]ui.Chord // the user's shortcuts, saved as "Ctrl+Shift+P"
	changed map[string]bool
}

func newTool() *tool {
	t := &tool{keys: map[string]ui.Chord{}, changed: map[string]bool{}}
	t.dock = ui.Dock{Root: &ui.DockNode{Frac: 0.25,
		A: &ui.DockNode{Tabs: []string{"files", "search"}},
		B: &ui.DockNode{Vertical: true, Frac: 0.7,
			A: &ui.DockNode{Area: "editors", Tabs: []string{"main.go", "go.mod"}},
			B: &ui.DockNode{Tabs: []string{"terminal"}}}}}
	t.dock.Tab = func(name string) ui.Tab { // how its tab looks
		return ui.Tab{Title: name, Dirty: t.changed[name], Pinned: name == "go.mod"}
	}
	t.dock.Accept = func(name, area string) bool { // editors among editors only
		return (area == "editors") == strings.HasSuffix(name, ".go")
	}
	t.dock.Menu = func(u *ui.Ctx, name string) { // the context menu of a tab
		if u.MenuItem("&Close", "") {
			t.dock.Remove(name)
		}
	}
	return t
}

func (t *tool) view(u *ui.Ctx) {
	if u.Pressed(t.chord("palette", ui.Chord{Key: ui.KeyP, Mods: ui.Mods{Ctrl: true, Shift: true}})) {
		t.pick.Open = true
	}
	res := u.Dock("dock", &t.dock, func(name string) {
		switch name {
		case "": // the editors' group left empty
			u.Label("No file is open")
		case "terminal":
			u.Label("$")
		default:
			u.Label(name)
		}
	})
	if res.Closed != "" { // its cross: the program closes it, or asks first
		t.dock.Remove(res.Closed) // Show puts it back where it was
	}
	if res.Changed {
		// moved, chosen, resized: save the layout
	}
	items := []ui.PickItem{{Label: "View: Show Terminal", Keys: "Ctrl+`"}, {Label: "File: Save", Keys: "Ctrl+S"}}
	switch u.QuickPick("palette", &t.pick, items) { // fuzzy: "vst" finds the first
	case 0:
		t.dock.Show("terminal")
	}
	k := t.keys["save"]
	if u.Placeholder("None").KeyCapture("save keys", &k) { // the user presses the keys
		t.keys["save"] = k
	}
	if score, at := ui.Fuzzy("fsv", "File: Save"); score > 0 {
		u.MatchLabel("File: Save", at) // F, S, v in bold
	}
}

func (t *tool) chord(id string, def ui.Chord) ui.Chord {
	if k, ok := t.keys[id]; ok {
		return k
	}
	return def
}
```

The user drags a tab within its strip, into another group, to a side of a group (a
split) or of the whole dock (by its edge); a shade shows where it goes. A group of an
`Area` that loses its last tab stays (the panel `""`); others go. `d.Add(name, near)`
opens a panel by another or in an area, `d.Move(name, to, ui.DockRight)` docks it as
a drag would, `d.Current("editors")` is the editor worked in, `d.Clean(known)` after
a layout is read. A panel's widgets keep their ids wherever it is docked. Two windows
over the same data: each its own `Dock`; one wakes the other after a change.
`TabStrip` alone: its result says which tab to close (`Closed`), to move (`From`,
`To`), the right-clicked one (`Menu`) for a `ContextMenu` after it.
`ui.ParseChord("Ctrl+,")`, `k.String()` (saved), `k.Shown()` (Cmd on a Mac); a
`KeyCapture` with the focus takes the keys before any `Shortcut`. After an `Editor`,
`u.ShownLines()` are the lines it shows and `u.ScrollTo(line)` scrolls it: a minimap.
`go run . ide` is the shell of an IDE.
### Photos

```go
type library struct {
	ids    []int // the photos shown, by day
	days   []int // how many a day
	grid   ui.Grid
	viewer ui.ImageView
	thumbs *ui.ImageCache // NewImageCache(96<<20, 0): in the program's data
	open   int            // the photo of the viewer, -1 none
	stars  []int
}

func (l *library) thumb(u *ui.Ctx, id int) image.Image {
	size := int(150 * u.PixelScale()) // sharp on the screen
	return l.thumbs.Get(u, [2]int{id, size}, func(ctx context.Context) (image.Image, error) {
		img, err := decode(ctx, id) // in a goroutine; cancelled when it scrolled away
		if err != nil {
			return nil, err
		}
		return ui.ScaleImage(img, size, size, true), nil // a square from the middle
	})
}

func (l *library) view(u *ui.Ctx) {
	if l.open >= 0 {
		l.viewer.Margin = 8
		p, in := u.ImageView("viewer", &l.viewer, l.thumb(u, l.ids[l.open])) // wheel, drag, pinch, double click
		if in.Hovered {
			x, y := l.viewer.ToView(0, 0) // the picture's corner in the view: to draw over it
			p.Circle(x, y, 4, u.Theme().Accent)
		}
		u.Labelf("%.0f%%", l.viewer.Percent())
		if u.Shortcut(ui.KeyEsc, ui.Mods{}) {
			l.open = -1
		}
		return
	}
	l.grid.CellW, l.grid.CellH, l.grid.Multi, l.grid.Lasso = 150, 150, true, true
	l.grid.ZoomMin, l.grid.ZoomMax = 60, 400 // Ctrl and the wheel, two fingers
	res := u.GridSections("grid", &l.grid, l.days, func(s int) { // a header that stays on top
		u.Style(ui.Bold).Labelf("Day %d", s)
		u.Spacer()
		if u.Link("Select") {
			l.grid.Select(0, true)
		}
	}, func(i int) { // a cell: layers, as in a Stack
		if img := l.thumb(u, l.ids[i]); img != nil {
			u.Image(img)
		} else {
			u.Look(ui.WidgetStyle{Fill: u.Theme().Field}).Col(func() {}) // while it loads
		}
		u.Align(ui.AlignEnd).Padding(4).Badge("RAW")
	})
	if n := l.grid.SelectedCount(); n > 0 {
		u.DragSource(l.grid.Selection(), fmt.Sprintf("%d photos", n)) // from a selected cell
	}
	if res.Activated { // Enter, a double click
		l.open = l.grid.Cursor
	}
	if l.grid.Cursor >= 0 && l.grid.Cursor < len(l.stars) {
		u.Rating("stars", &l.stars[l.grid.Cursor], 5)
	}
}

func decode(ctx context.Context, id int) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 600, 400)), ctx.Err()
}
```

A `Grid` keeps the selection (`IsSelected`, `Selection`, `Select`, `SelectOnly`, `SelectAll`,
`ClearSelection`) and the cursor; the cells widen to fill a row. The user clicks, Ctrl- and
Shift-clicks, drags a lasso (with Ctrl: more), moves with the arrows, Page and Home keys (Shift:
a range), Ctrl+A, Esc; a drag from a selected cell is the `DragSource`'s. `res.First`,
`res.Last` are the cells shown, `res.Hover` the one under the pointer; `grid.ScrollTo(i)`.
An `ImageCache` loads the most recently asked first, drops what is no longer asked for, keeps
what fits in its bytes, the least recently used going first; `Peek` gives a picture without
asking (a smaller one while a larger loads), `Forget` one whose file changed. `ImageView` keeps
`Zoom` (0: fit), the middle `X`, `Y`; `Fit()`, `Actual()` (100%), `ZoomAt`, `ToImage`; `NoDrag`
leaves the left button to the program (the handles of a crop). `go run . photos` is a whole
photo library with an editor.
### Mail

```go
type mail struct {
	to      ui.TokenList // the chips of the addresses
	body    *ui.RichDoc  // formatted text: d.HTML(), d.SetHTML(s), d.Markdown(), d.Text()
	read    *ui.RichDoc  // a mail received, shown
	folder  string
	cursor  int
	chosen  ui.ListSelection // several rows: Ctrl, Shift, Ctrl+A
	subject []string
}

func newMail() *mail {
	m := &mail{body: ui.NewRichDoc(""), read: &ui.RichDoc{}, folder: "inbox"}
	m.read.SetHTML(`<p>Hello <b>Ann</b>, see <a href="https://go.dev">this</a>:</p><ul><li>one</li></ul>`)
	m.to.Avatars = true
	m.to.Suggest = func(s string) []string { return []string{"Ann Lee <ann@example.com>"} }
	m.to.Valid = func(s string) bool { return strings.Contains(s, "@") } // a wrong one is red
	return m
}

func (m *mail) view(u *ui.Ctx) {
	u.Tree("folders", &m.folder, func() {
		u.Icon(ui.IconInbox).Style(ui.Bold).Trailing("12").TreeItem("inbox", "Inbox", nil)
		if p, ok := u.DropTarget(); ok { // lit while rows are dragged over it
			m.move(p.([]int), "inbox")
		}
	})
	u.Multi(&m.chosen).List("mails", len(m.subject), &m.cursor, func(i int) {
		u.Label(m.subject[i])
		u.DragSource(m.chosen.Rows(), "mails") // pressed on a chosen row, they go together
	})
	if u.Activated() { // a double click or Enter on m.cursor
		u.Toast(m.subject[m.cursor])
	}
	u.IconButton(ui.IconMoreV, "More")
	u.DropMenu("more", func() { // opens under the button when it is clicked
		if u.MenuItem("&Archive", "E") {
			m.move(m.chosen.Rows(), "archive")
		}
	})
	if r := u.RichEditor("read", m.read, &ui.RichOptions{ReadOnly: true, Fit: true}); r.Link != "" {
		ui.OpenURL(r.Link) // check the scheme first, a mail may link to a file: openLink in examples/mail
	}
	u.Placeholder("To").Tokens("to", &m.to)
	d := m.body
	if u.IconToggle(ui.IconBold, "Bold", d.Has(ui.FormatBold)) { // the toolbar shows the selection
		d.Toggle(ui.FormatBold)
	}
	if u.IconToggle(ui.IconList, "List", d.Block() == ui.BlockBullet) {
		d.ToggleBlock(ui.BlockBullet)
	}
	if u.RichEditor("body", d, nil).Changed {
		_ = d.HTML() // a draft to save
	}
	if files, ok := u.DroppedHere(); ok { // dropped on the editor
		_ = files
	}
}

func (m *mail) move(rows []int, folder string) {}
```

A `TokenList` turns what is typed into chips at `,` or `;`, Enter, Tab or when the field loses
the focus; a paste of several addresses makes several (`ui.SplitTokens` cuts them, not inside
quotes or `<>`); Backspace in the empty field chooses the last chip, again deletes it. A
`RichEditor` has the keys of a text field and Ctrl+B, I, U, Ctrl+Shift+X (struck), 7 and 8
(lists), 9 (a quote), Ctrl+Alt+1, 2, 0 (headings, text), Shift+Enter (a line break); `- `,
`1. `, `> ` typed start a list or a quote, Tab moves an item in. A `RichDoc` also has
`SetFormat`, `SetLink`, `Link`, `SetColor`, `ClearFormat`, `SetBlock`, `Indent`,
`InsertText`, `InsertLink`, `InsertImage(src, alt)` (`ImageFor` gives the pictures, also of
`<img>`), `Append(block, parts...)`, `AppendDoc(other, quote)` (a reply), `Undo`, `Redo`,
`Modified`. Copied text is plain for other programs and keeps its styles when pasted back.
`go run . mail` is a whole mail client.

### The system

```go
func main() {
	// one copy: the second gives its arguments to the first and leaves
	var win *ui.Ctx
	if !ui.SingleInstance("my-program", func(args []string) {
		if win != nil {
			win.Show()
		}
	}) {
		return
	}
	var tray *ui.Tray
	ui.Run(ui.Options{Title: "Tray", SystemTheme: true, Remember: "my-program"}, func(u *ui.Ctx) {
		if win == nil { // the first run
			win = u
			icon := ui.DrawImage(32, 32, 1, func(p *ui.Painter) {
				p.Circle(16, 16, 15, color.NRGBA{0x2F, 0x6F, 0xE4, 255})
			})
			var err error
			if tray, err = ui.NewTray(icon, "My program"); err == nil {
				tray.OnClick(u.Show)
				tray.SetMenu(
					ui.TrayItem{Text: "Show", OnClick: u.Show},
					ui.TrayItem{}, // a line
					ui.TrayItem{Text: "Quit", OnClick: u.Close})
			}
			ui.Hotkey(ui.KeyF9, ui.Mods{Ctrl: true, Shift: true}, u.Show)
		}
		if u.CloseRequested() {
			if tray != nil {
				u.Hide() // it lives in the tray
			} else {
				u.Close()
			}
		}
		if u.Button("Notify") {
			ui.Notify("Done", "The work is done", u.Show)
		}
	})
}
```

| | |
|---|---|
| Tray, notifications | `NewTray`, `Notify(title, text, onClick)`, `u.RequestAttention`, `u.SetTaskbarProgress`, `u.SetBadge` (a count on the icon), `u.Toast`, `u.ToastAction(text, "Undo", f)`, `u.Beep` |
| Start, power | `SetAutostart(name, on, args...)`, `Autostart`, `SingleInstance`, `KeepAwake` |
| Shutting down | `u.SessionEnding()` is true once when Windows ends or the user logs out of a Mac: save drafts. `u.HoldShutdown("Not saved")`, in every run while there is something to lose, stops it and shows why |
| Keys anywhere | `Hotkey(key, mods, f) (stop, err)`; `ErrHotkeyTaken` |
| Files, the browser | `u.OpenFile`, `u.SaveFile`, `u.SelectFolder`, `OpenURL`, `RevealFile`, `u.Dropped`, `u.DroppedHere`, `u.DragFiles` |
| Clipboard | `Clipboard`, `SetClipboard`, `ClipboardImage`, `SetClipboardImage`; several formats at once: `SetClipboardHTML(html, text)`, `ClipboardHTML`, `SetClipboardItems(ui.ClipboardItem{MIME, Data}...)`, `ClipboardFormats`, `ClipboardData(mime)` (`MIMEText`, `MIMEHTML`, `MIMEPNG`, any other MIME type) |
| The window | `u.SetTitle`, `Hide`, `Show`, `Minimize`, `Maximize`, `Restore`, `SetFullscreen`, `SetAlwaysOnTop`, `SetOpacity`, `MoveWindow`, `ResizeWindow`, `WindowPos`, `WindowSize`, `Active` |
| The theme, screens | `Options.SystemTheme`, `u.FollowSystemTheme`, `SystemDark`, `u.SetTheme(ui.DarkTheme())`, `Screens`, `SystemLanguage` |
| Languages | `SetTexts(TextsFor(SystemLanguage()))`: the words of the library itself (OK, Cancel, Copy, the calendar); English at the start, Russian known |
| Printing | `u.Print(title, pages, draw, done)` with the painter of a canvas |

What a system lacks returns `ErrNotSupported`: check errors. On Linux some need a
desktop service (the tray: StatusNotifierItem).

### Tests without a screen

```go
func TestGreet(t *testing.T) {
	a := &app{}
	tt := ui.NewTester(ui.Options{Width: 400, Height: 300}, a.view)
	defer tt.Close()
	tt.Click("name") // by the label, the text or the id
	tt.Type("Ann")
	tt.Key(ui.KeyEnter, ui.Mods{})
	if !tt.Has("Hello, Ann!") {
		t.Fatal(tt.Dump()) // the window as text
	}
	tt.SavePNG(filepath.Join(t.TempDir(), "window.png"))
}

type app struct{ name, greeting string }

func (a *app) view(u *ui.Ctx) {
	u.TextBox("name", &a.name)
	if u.Focused() && u.Shortcut(ui.KeyEnter, ui.Mods{}) {
		a.greeting = "Hello, " + a.name + "!"
	}
	u.Label(a.greeting)
}
```

Also `Drag`, `Wheel`, `Touch(points...)`, `Badge`, `GridCell(id, i)`, `EndSession`, `DoubleClickAt`, `RightClickAt`, `Drop(files)`, `Resize`, `Find`;
`RenderDialog`, `CloseDialog` (its cross) for a dialog with a window of its own (`Dialogs: ui.DialogsWindows`);
`Answer(paths...)` for the next file dialog, `RequestClose`, `RequestMinimize`, `TrayClick`, `TrayPick`, `Hotkey`,
`Notification`, `Opened`, `SystemDark` for what comes from the system. `Settle` runs what `ui.Post` and `Wake` left, `Tick` the timers. **Check what you
wrote like this**: `Dump` prints every widget with its place, and the picture shows the
rest; `AccessTree` is what a screen reader is told (roles, names, states: `invalid`,
`required`, `mixed`...), `Said` what it was told to say. `go run . -shot out.png cad` makes a picture of an example.

## The library itself

| Path | What |
|---|---|
| `ui/ctx.go` | windows, events, a pass: input, view, layout, paint |
| `ui/tree.go`, `ui/layout.go` | nodes, ids; measuring and placing |
| `ui/widgets.go`, `controls.go`, `pickers.go`, `overlay.go`, `menu.go`, `dialog.go`, `table.go`, `treeview.go`, `textbox.go`, `editor.go` | the widgets: recording and input |
| `ui/scrollview.go`, `paragraph.go`, `box.go`, `stack.go`, `avatar.go`, `next_more.go` | what a chat needs: the scroll that keeps its place, rich text, panels, layers, avatars and badges, `MaxWidth`, `Lines`, `Submitted` |
| `ui/paint.go`, `controlspaint.go` | nodes to a display list; what changed (damage) |
| `ui/raster.go`, `pathraster.go`, `goface.go`, `fonts.go` | pixels and text |
| `ui/canvas.go`, `path.go`, `image.go` | drawing for programs |
| `ui/glview.go`, `gl/` | a picture of OpenGL in a window (a trial) |
| `ui/table.go`, `tablemodel.go`, `tablepaint.go`, `tablemenu.go` | the data grid: input, values (sort, filter, group, tree, sums), layout, the menus |
| `ui/chart.go`, `chartdraw.go` | charts: the series and the input; the scales, the panes and the marks |
| `ui/chartfin.go`, `indicators.go` | charts of markets: candles, volume, depth, the gapless axis, the crosshair; the indicators |
| `ui/chartextra.go`, `charttree.go`, `chartflow.go`, `chartpolar.go`, `charttime.go`, `chartmore.go` | the kinds of their own (`seriesOwn`): lollipops, violins; treemaps, sunbursts; sankeys, funnels, chords; polar; calendars, Gantt; parallel, bullets, Marimekko, contours |
| `ui/editmore.go`, `lang.go`, `ligatures.go` | the editor of code: carets, brackets, lines; the languages; the ligatures of the font |
| `ui/style.go`, `zoom.go` | the looks of widgets, densities, themes by name, JSON; the zoom |
| `ui/nativemenu.go` | the menu bar of a Mac |
| `ui/touch.go`, `ui/compose.go` | fingers and pens; text of an input method |
| `ui/richdoc.go`, `ui/richedit.go`, `ui/tokens.go`, `ui/listmulti.go`, `ui/treemore.go` | formatted text: the document (HTML, Markdown) and its editor; chips of addresses; several rows of a list; the icons and counts of a tree, lit drop targets |
| `ui/bidi.go`, `ui/richtext.go` | Hebrew and Arabic, emoji in colour: the pieces of a text |
| `ui/virtualview.go`, `ui/ansi.go` | a scroll view of millions of rows of any heights; the escapes of a terminal, one line of parts |
| `ui/access.go`, `accessdump.go` | the window told to screen readers; `Tester.AccessTree` |
| `ui/forms.go`, `steps.go`, `keybox.go` | fields checked (`Invalid`), mnemonics, `OnEnter`, `Announce`, names for readers; the steps of a wizard; a shortcut field |
| `ui/rtl.go`, `texts_rtl.go` | windows mirrored right to left: the layout, the painting, the pointer, the keys; Hebrew and Arabic words |
| `ui/dialogwin.go` | dialogs in windows of their own |
| `ui/popout.go` | menus and lists beyond the window, in windows of their own |
| `ui/system.go` | the tray, notifications and the rest of the system |
| `ui/custom.go` | widgets of one's own: `Widget`, `StateOf`, their layout, painting, readers |
| `ui/dock.go`, `tabstrip.go`, `quickpick.go`, `fuzzy.go`, `keycapture.go`, `editorview.go` | docking, the tabs of editors, the palette, fuzzy matching, shortcuts recorded, the lines an editor shows |
| `internal/platform/` | Win32 (syscall), X11 and Cocoa (purego), Wayland (`wayland_*.go`, a trial: `VGOUI_WAYLAND=1`); `headless.go` for tests; on a Mac frames go through IOSurfaces (`present_darwin.go`; `VGOUI_PRESENT=drawrect` the way before) |

Checks: `go test ./...`; `GOOS=linux go vet ./ui ./internal/...` and the same for
`darwin` ("possible misuse of unsafe.Pointer" is expected); `go test -bench . ./ui`.
On a Mac `VGOUI_NATIVE=1 go test ./internal/platform` also opens real windows for a moment.
Printing is checked by printing to PDF: that is enough, a real printer is not needed.
