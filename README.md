# vgoui

A desktop UI library in pure Go for Windows, Linux and macOS: no cgo, a
plain `go build`. The interface is **immediate-mode over a retained
frame**: the program describes everything from its own data in a view
function, the library keeps what the program should not have to.

```go
package main

import "github.com/randstev/vgoui/ui"

func main() {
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
```

## Install

```
go get github.com/randstev/vgoui@latest
```

Go 1.26 or newer; no C compiler. On Linux a program needs an X server (or
XWayland) and libX11 when it runs, not when it is built; Wayland alone is a
trial.

**Status**: before version 1.0 the API may change between minor versions
(0.1 to 0.2). [State](#state) tells what works on each system.

## Try it

In a clone of the repository:

```
go run .              the launcher of the examples
go run . showcase     one example: hello, showcase, data, charts, chat, logs, kanban,
                      tasks, notes, editor, paint, cad, desktop, files, scene, ide,
                      photos, wizard, mail
go run . -shot a.png cad   a picture of one, without a window
go test ./...         headless tests
go build -ldflags -H=windowsgui    a Windows build without a console window
```

**[AGENTS.md](AGENTS.md)** is the guide for writing programs, for people and
for AI assistants: the rules, the mistakes to avoid, every widget, recipes
(a test compiles them).

## The model

- **view** runs on every event, on the UI thread (the main goroutine).
  There are no widget objects: a widget call returns what happened to it
  in this pass (`if u.Button("OK")`) and edits the program's values
  through pointers (`&name`, `&checked`, `&sel`).
- **Containers take closures**, called at once and not kept, so they stay
  on the stack: `u.Row(func() { ... })`, `u.Grid(2, weights, ...)`,
  `u.Scroll(id, ...)`, `u.SplitH(id, &frac, left, right)`.
- **Settings of the next node** chain: `u.Weight(1).TextBox(...)`,
  `u.Size(40, 0).Label(...)`, `u.Align(ui.AlignEnd).Button(...)`.
- **Ids** hash the label (or the explicit id) with the id scope: the
  nearest interactive ancestor and `PushID`/`ID(i, f)` in loops. Rows and
  columns do not change the ids under them. `"Text##key"` shows `Text`
  with an id of its own.
- **Two trees.** Input is matched against the tree the user saw; view
  records a new one; then layout (measure bottom-up, place top-down) in
  the same pass. When a widget reports a change, view runs once more
  without the event, so the picture never lags behind the data.
- **State by id** (a caret, a scroll offset, a column of a combo) lives in
  a table; an id not seen in a run has its state dropped.
- **Damage.** The shown tree becomes a display list of hashed items; it is
  compared with the last drawn one, and only the rectangles of the items
  that changed are cleared and drawn again into the window's buffer.
- **Idle costs nothing**: no frame loop; the caret's timer runs only while
  a text box has the focus. Other goroutines change data and call
  `u.Wake()`.
- **Menus** are closures too: `u.MenuBar(func() { u.Menu("&File", func() {
  if u.MenuItem("&Open", "Ctrl+O") {...} }) })`; `Menu` inside a menu is
  a submenu, `u.ContextMenu(id, f)` after a widget opens on a right press.
  `&` marks the mnemonic (Alt+letter, the letter in an open menu); F10,
  the arrows, Enter and Escape work the menus.
- **Modal dialogs**: `u.Dialog(id, title, &open, func() {...})` returns
  Accept on Enter, Cancel on Escape; `u.Message`, `u.Confirm`, `u.Prompt`
  (a line of text). While one
  is shown nothing behind it takes input (shortcuts neither), Tab stays in
  it, the focus comes back when it closes; dialogs open in dialogs.
  Each is a window of the system, with a title bar, that may be dragged to
  another screen; with `ui.DialogsInside`, a panel inside the program's
  window.
  `u.CloseRequested()` lets view ask before the window closes.
- **`u.Enabled(false)`** dims the next widget and keeps input from it; on
  a container it disables everything inside.
- **Large data**: `u.List(id, count, &sel, func(i int) {...})` and
  `u.Table(id, &table, rows, func(row, col int) {...})` record only the
  visible rows (a million rows is about 50 nodes). A `ui.Table` value is
  the table's settings the user changes (column widths, the sort column
  and order, the selection, the cursor); `TableResult` tells the program
  to sort, that the selection changed, that a row was activated.
- **A chat**: `u.ScrollView(id, &scroller, f)` starts at the end and follows
  new messages there, keeps what the user reads in place while history
  loads above, tells `AtStart`/`AtEnd`, goes `ToEnd`; `u.Reveal()` scrolls to
  a message. Bubbles are a `Col` with a `Look` (fill, border, radius) and
  `MaxWidth`; `u.RichText(ui.Markup(s)...)` shows bold, code and links that
  are clicked, and is selected and copied; `u.Avatar`, `u.Badge`, `u.Stack`
  (a button over the feed), a `TextArea` that grows (`Lines`) and sends on
  Enter (`SubmitOnEnter`, `Submitted`), `Hovered`/`Clicked` of a row, a count
  on the program's icon (`SetBadge`). `go run . chat` is a messenger.
- **Logs, long histories**: `u.VirtualView(id, &scroller, count, key, row)`
  records only the rows in sight of millions, of any heights (measured as
  they show, the rest estimated), keeps the row at the top in place when rows
  above come, go or grow, follows the end, `RevealRow(i)`, `Rows()`.
  `u.ANSI(s)` gives the parts of a line with terminal colours, `u.RichLine`
  shows one line unwrapped, `ui.Highlight` lights what a search found.
  `go run . logs` is a log viewer of a million lines streaming.
- **A board**: items with a `DragSource` in a container are reordered by
  `u.DropIndex()` after it (what is dragged over it, where it would land,
  the size of a gap for it, dropped); `u.Glide(key)` makes a node glide to
  its new place, from one container to another too; `u.DragPreview(f)`
  carries the item itself under the pointer; scrolls move by themselves
  near their edges while something is dragged; `u.ScrollX` is a row that
  scrolls sideways; `u.ToastAction("Deleted", "Undo", f)`; a box that is
  `Focusable()` and `DoubleClicked()`. `go run . kanban` is a project board.
- **A tool with docking panels**: a `ui.Dock` is a tree of splits and groups
  of tabs, saved as JSON; `u.Dock(id, &dock, panel)` shows it, the user drags
  a tab to another group, to a side of one (a split) or of the whole dock,
  with a shade of where it goes; `Remove` and `Show` put a panel back where it
  was. `u.TabStrip` is the row of tabs of editors: too many scroll and are
  listed, pinned, changed (a dot), closed by the middle button, dragged to
  their place. `u.QuickPick` is a command palette over `ui.Fuzzy`, with
  `u.MatchLabel` for the letters matched; `u.KeyCapture` records a
  `ui.Chord`, shown as the system writes it. `go run . ide` is the shell of
  an IDE.
- **Photos**: `u.GridView` and `u.GridSections` show thousands of cells of
  one size, recording only the visible ones, by day under headers that stay
  on top; a `ui.Grid` keeps the selection (clicks, Ctrl, Shift, a lasso, the
  keys) and zooms with Ctrl and the wheel. `ui.ImageCache` loads pictures in
  goroutines, the visible first, drops what scrolled away and keeps a budget
  of bytes; `ui.ScaleImage` makes thumbnails. `u.ImageView` zooms and moves a
  picture (the wheel, a drag, two fingers, a double click); `u.Rating` is
  stars. `go run . photos` is a photo library with an editor.
- **Forms and languages**: `u.Invalid(msg)` before a field shows its error once
  the user left it (a red border, the message under it, told to screen
  readers); `u.FocusInvalid()` after the fields shows all and goes to the
  first. `u.Steps` for a wizard, `u.Mixed(on)` for a checkbox of some,
  `u.OnEnter()`/`u.OnEscape()` for the default buttons, "&" mnemonics,
  `u.KeyBox` for shortcuts. In Hebrew or Arabic (`ui.TextsFor("he")`) or
  with `u.SetRTL(true)` the window is mirrored. `go run . wizard`.
- **Mail**: `u.RichEditor(id, doc, opts)` edits a `ui.RichDoc` of formatted
  text (bold, italic, underlined, struck, code, links, headings, lists,
  quotes, pictures) with undo, a toolbar that shows the selection's format
  and HTML or Markdown in and out; read only it shows a mail. `u.Tokens(id,
  &list)` is a field of chips (addresses with initials, suggestions, wrong
  ones marked). `u.Multi(&sel).List(...)` chooses several rows (Ctrl, Shift),
  `u.Activated()` tells a double click; `Trailing` puts counts on tree items,
  and a `DropTarget` is lit under what is dragged. `go run . mail` is a mail
  client of 20 000 mails.
- **A data grid**: with `Column.Value` a `Table` sorts (by several keys),
  filters (a row of fields, a list of the values, conditions like `> 5` or
  `1..9`), groups (a panel to drag titles to), sums under the columns and in
  the groups, edits cells (text, numbers, choices, dates, check boxes),
  pins columns left and right, moves, hides and fits them; a spreadsheet's
  cells with copy and paste; check boxes, rows dragged, details under a row;
  its layout saved as JSON; CSV. `u.TableTree` is the same over a tree.
- **Charts**: `u.Chart(id, &ch, func(p *ui.Plot) {...})`: lines, areas,
  bars (grouped, stacked, of 100%, across), stream graphs, scatter, bubbles,
  histograms, box plots, violins, lollipops, dumbbells, waterfalls, pies,
  radars, heat maps, gauges; markets: candles (hollow, Heikin-Ashi), OHLC,
  volume, depth, panes under one X, a crosshair, a gapless time axis, the
  indicators (SMA, EMA, Bollinger, RSI, MACD...); treemaps, sunbursts and
  icicles that drill down, sankeys, funnels, chords; polar bars, roses and
  lines; calendars, Gantt charts, parallel coordinates, bullets, Marimekko,
  contours. Time, log and category scales; tooltips, a legend that hides
  series, zoom and pan, a menu that copies the picture and the data. The
  colours are told apart by those who see colours badly too; `go run .
  charts` shows them all.
- **Code**: `EditorOptions.Language` colours some 25 languages (comments and
  strings over many lines too); several carets, folding, brackets that pair
  and close, lines moved and commented, the ligatures of the code font.
- **Looks**: `Theme.WithDensity`, `WithAccent`, `Theme.Styles` of each kind
  of widget, `u.Look(style)` of one, `u.Themed(theme, f)` of a part,
  `ui.Themes()` by name, themes as JSON; `u.SetZoom`, `u.ZoomKeys`.
- **Trees**: `u.Tree(id, &selKey, func() { u.TreeItem(key, label,
  children) })`; an item's children run only while it is open, so a big
  tree (a disk) is read as the user opens it. `u.Expanded(true)` opens an
  item when it first appears.
- **Text documents**: `ui.TextDoc` is a program-owned multi-line text with
  a selection, undo/redo (typing merges into one step), find (case, whole
  word, backwards, wrapping) and replace-all. `u.Editor(id, doc, &opts)`
  edits it: line numbers, the current line, tabs or spaces, smart Home,
  word moves, Tab/Shift+Tab on a selection, the clipboard, double click
  for a word, a drag in the gutter for lines, both scroll bars, word wrap
  (`Wrap`: rows break after spaces, Up and Down move by rows), and a
  `Highlight` function that colours the visible lines only.
- **Drawing**: `p, in := u.Canvas(id)` returns the pointer's input and a
  painter: antialiased paths with curves, dashes, gradients, images and
  text, under any transform and clip. `p.Layer(key, f)` keeps what it drew
  until the key changes: a pointer moving over a drawing of 20 000 lines
  costs less than a millisecond. The same painter draws images
  (`ui.DrawImage`) and prints (`u.Print`).
- **Widgets of your own**: `w := u.Widget(id, spec)` gives a package outside
  the library what the built-in widgets have: the focus by Tab with a ring,
  the keys, the pointer held through a drag, the wheel, a natural size,
  the theme and the `Look` before it, mirroring right to left, screen
  readers (a role, a value, parts) and `Tester`; `ui.StateOf[T](u, key)`
  keeps its state by its id. `examples/widgetkit` makes eight that way.
- **The system**: the tray, notifications, hotkeys in any program,
  autostart, one copy of the program, the taskbar's progress, full screen,
  opacity, the screens, the dark theme of the desktop, files dragged both
  ways, images in the clipboard, keeping awake.
- **Text**: `u.Text(s)` is a paragraph that wraps to its width (the
  layout runs again when a paragraph gets another width); `u.Style(ui.Bold)`
  and `u.FontSize(px)` set the next widget's font.
- **Files and the clipboard**: `u.OpenFile`, `u.SaveFile`, `u.SelectFolder`
  show the system's dialogs and call back with the answer after the pass;
  `ui.SetClipboard`, `ui.Clipboard`; several formats at once (text and HTML,
  any MIME type) with `ui.SetClipboardItems`, `ui.ClipboardData`.
- **Tests** run without a display: `ui.NewTester` gives clicks by label,
  double clicks, modifiers held, typing, keys, the wheel, the picture.

## Text

On Windows text is drawn by the system (GDI with ClearType), from the
embedded fonts registered in memory with the process: small sizes are
hinted and sharp. A character the font lacks is drawn by the system's
interface font, which the system links further (Cyrillic and Greek are in
the embedded fonts; CJK comes from the system). Elsewhere, and in tests,
text is drawn by `golang.org/x/image/font` from the same fonts, so the
layout is the same. `ui.NativeText = false` turns the system's drawing off;
`ui.SystemFont = true` draws the interface in the system's own font (Segoe
UI) for a native look. `VGOUI_TEXT=system` or `VGOUI_TEXT=go` sets them for
the examples.

The fonts are Noto Sans and JetBrains Mono (regular, bold, italic; mono
for `ui.Mono` and the editor), under the SIL Open Font License, in
`ui/fonts`.

## Layout of the repository

| Path | What |
|---|---|
| `ui/` | the library: recording, ids, state, layout, widgets, painting, damage |
| `internal/platform/` | windows, the event loop, input, clipboard, IME, DPI, dialogs: Win32 through syscall, X11 and Cocoa through purego, Wayland (a trial) |
| `internal/canvas/` | a small pixel canvas used by the platform layer |
| `examples/` | `hello`, `showcase` (every widget), `data` (charts, a data grid, a tree in columns, themes), `charts` (a gallery of every kind of chart), `chat` (a messenger: bubbles, replies, reactions, a feed that keeps its place), `logs` (a log viewer: a million lines streaming, ANSI colours, filters, search, a timeline), `kanban` (a project board: cards dragged between columns, swimlanes, undo), `ide` (docked panels, editors in tabs, a command palette, shortcuts, REST and SQL), `photos` (a photo library: a grid of 10 000 by day, a viewer that zooms, an editor, an export), `wizard` (a setup and its settings: fields checked, steps, English, Russian and Hebrew mirrored), `widgets` (widgets of one's own from `examples/widgetkit`: a knob, chips, swatches, a range, a stepper, a sparkline), `mail` (a mail client: folders, conversations, a composer of formatted text with chips of addresses), `tasks`, `notes` (menus, dialogs), `editor` (tabs, files, find and replace, Go colouring), `paint` (a graphics editor), `cad` (drawings with layers, snapping, a command line, DXF), `desktop` (the tray, notifications and the rest of the system), `files` (a tree and a table over the disk), `scene` (three dimensions by OpenGL: a trial); `examples.Apps` is the list the launcher shows |
| `docs/` | [design.md](docs/design.md), the decisions and the rejected alternatives; [threats.md](docs/threats.md), the threat matrix |
| `main.go` | the launcher, or one example by name: the entry point for debugging |

## State

Windows, Linux (X11) and macOS (on an Apple processor) are tested in real
windows.

Screen readers are served on Windows (UI Automation), macOS (NSAccessibility)
and Linux (AT-SPI; `VGOUI_ACCESS=0` turns that off, `VGOUI_ACCESS=1` has it on
always). Hebrew and Arabic are shown right to left; emoji are in colour (but
on Windows for ARM64).

On macOS a notification comes from the Script Editor and a click on it is not
told, as the system takes them only from signed bundles.

On Linux the input methods of IBus and Fcitx 5 are talked to by D-Bus;
`VGOUI_IM=none` turns that off, `VGOUI_IM=ibus` or `fcitx` picks one.

The dialogs of files and of printing on Linux are those of the desktop
portal (xdg-desktop-portal); in KDE the files are asked by `kdialog`, and
without the portal by `zenity` or `kdialog`.

Wayland without X11 is a trial: `VGOUI_WAYLAND=1` asks for it, and it is used by
itself where there is no X server; `VGOUI_WAYLAND=0`: never. With it a program
cannot place its windows, keep one above the rest or take hotkeys
(`ErrNotSupported`).

On a Mac the menus of `MenuBar` are in the system's menu bar.

## License

[MIT](LICENSE). The embedded fonts are under the SIL Open Font License 1.1
([Noto Sans](ui/fonts/NotoSans-OFL.txt),
[JetBrains Mono](ui/fonts/JetBrainsMono-OFL.txt)): they are part of every
program built with the library, so pass their licenses on with it.
