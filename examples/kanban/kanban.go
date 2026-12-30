// Package kanban is a project board: boards of columns of cards with
// labels, people, due dates, checklists and comments. Cards and columns
// move by dragging, the others gliding aside, the board and the columns
// scrolling by themselves near their edges; or by the keyboard. Cards are
// filtered and grouped in swimlanes; undo and redo go through it all.
//
//	go run . kanban
package kanban

import (
	"fmt"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

const colW = 272 // the width of a column

// what is dragged
type (
	cardDrag  struct{ id int }
	colDrag   struct{ id int }
	checkDrag struct{ id int }
)

type app struct {
	u      *ui.Ctx
	boards []*board
	cur    int
	nextID int
	hist   history
	clock  func() time.Time

	f        filters
	labelSel int // in the combo: 0 all
	whoSel   int
	group    int // 0 none, 1 swimlanes by assignee, 2 by priority
	dark     bool

	drops   map[int]ui.Drop // of the cards, by column (or cell of a swimlane)
	colDrop ui.Drop         // of the columns

	// the card or column whose title is edited in place
	editing, editCol int
	editText         string
	editFocus        bool
	adding           int // the column whose field of a new card is open
	addText          string
	addFocus         bool
	addingCol        bool
	newCol           string
	menuCol          int // the column whose menu is open

	// the keyboard
	focused, wantFocus int // the card with the focus; the one to give it
	lifted             int // the card picked up by Space
	liftSnap           *board
	status             string

	// the card open in a dialog
	detail     int
	detailOpen bool
	detailSnap *board
	editDesc   bool
	descText   string
	newCheck   string
	newComment string
	checkDrop  ui.Drop
}

// New returns the view of a board window
func New() func(u *ui.Ctx) {
	return newApp(time.Now).view
}

func newApp(clock func() time.Time) *app {
	a := &app{clock: clock, drops: map[int]ui.Drop{}, f: filters{label: -1, person: -1}}
	a.boards, a.nextID = sample(clock())
	return a
}

func (a *app) now() time.Time { return a.clock() }
func (a *app) board() *board  { return a.boards[a.cur] }
func (a *app) newID() int     { a.nextID++; return a.nextID }

// --- History ---------------------------------------------------------------------------

// save keeps the board as it is before a change
func (a *app) save(what string) { a.saveState(a.board().clone(), what) }

func (a *app) saveState(b *board, what string) {
	a.hist.undo = append(a.hist.undo, snapshot{a.cur, b, what})
	if len(a.hist.undo) > 200 {
		a.hist.undo = a.hist.undo[1:]
	}
	a.hist.redo = nil
}

func (a *app) undo() {
	a.step(&a.hist.undo, &a.hist.redo, "Undone")
}

func (a *app) redo() {
	a.step(&a.hist.redo, &a.hist.undo, "Redone")
}

func (a *app) step(from, to *[]snapshot, verb string) {
	if len(*from) == 0 {
		return
	}
	s := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, snapshot{s.board, a.boards[s.board].clone(), s.what})
	a.boards[s.board] = s.state
	a.cur = s.board
	a.lifted, a.liftSnap = 0, nil
	a.status = verb + ": " + s.what
	if a.u != nil {
		a.u.Changed()
	}
}

// --- The window ---------------------------------------------------------------------------

func (a *app) applyTheme(u *ui.Ctx) {
	t := ui.LightTheme()
	if a.dark {
		t = ui.DarkTheme()
	}
	u.SetTheme(t.WithAccent(color.NRGBA{0x4F, 0x5B, 0xD5, 255}))
}

func (a *app) view(u *ui.Ctx) {
	if a.u == nil {
		a.u = u
		a.dark = ui.SystemDark() // as the desktop, at first
		a.applyTheme(u)
	}
	u.WindowPadding(0)
	b := a.board()
	u.SetTitle(b.name + " - Board")
	a.globalKeys(u)
	a.toolbar(u)
	u.Separator()
	a.focused = 0
	if a.group == 0 {
		a.columns(u, b)
	} else {
		a.lanes(u, b)
	}
	a.cardKeys(u, b)
	u.StatusBar(func() {
		u.Color(u.Theme().DimText).Label(plural(b.count(), "card"))
		if a.f.on() {
			n := 0
			for _, c := range b.cols {
				for _, cd := range c.cards {
					if cd.matches(a.f) {
						n++
					}
				}
			}
			u.Color(u.Theme().DimText).Labelf("%d shown", n)
		}
		u.Spacer()
		if a.status != "" {
			u.Label(a.status)
		} else {
			u.Color(u.Theme().DimText).Label("Arrows: move between cards  Space: pick up  Enter: open  F2: rename  Del: delete")
		}
	})
	u.DragPreview(func() {
		switch d := u.Dragging().(type) {
		case cardDrag:
			if c := b.card(d.id); c != nil {
				a.cardFace(u, b.columnOf(c), c, true)
			}
		case colDrag:
			if c := b.column(d.id); c != nil {
				a.columnFace(u, c)
			}
		}
	})
	a.detailDialog(u, b)
}

func (b *board) columnOf(c *card) *column {
	col, _ := b.find(c.id)
	return col
}

func (a *app) globalKeys(u *ui.Ctx) {
	ctrl := ui.Mods{Ctrl: true}
	if u.Shortcut(ui.KeyZ, ctrl) {
		a.undo()
	}
	if u.Shortcut(ui.KeyZ, ui.Mods{Ctrl: true, Shift: true}) || u.Shortcut(ui.KeyY, ctrl) {
		a.redo()
	}
}

func (a *app) toolbar(u *ui.Ctx) {
	th := u.Theme()
	u.Padding(8).Spacing(8).Wrap(func() {
		names := make([]string, len(a.boards))
		for k, b := range a.boards {
			names[k] = b.name
		}
		if u.Size(170, 0).Combo("board", &a.cur, names) {
			a.lifted, a.editing, a.editCol, a.adding = 0, 0, 0, 0
		}
		if u.IconButton(ui.IconAdd, "New board") {
			a.boards = append(a.boards, &board{name: fmt.Sprintf("Board %d", len(a.boards)+1), cols: []*column{
				{id: a.newID(), title: "To do"}, {id: a.newID(), title: "Doing"}, {id: a.newID(), title: "Done"}}})
			a.cur = len(a.boards) - 1
		}
		u.Size(200, 0).Placeholder("Filter cards (Ctrl+F)").TextBox("search", &a.f.text)
		if u.Shortcut(ui.KeyF, ui.Mods{Ctrl: true}) {
			u.Focus()
		}
		lbl := []string{"All labels"}
		for _, l := range labels {
			lbl = append(lbl, l.name)
		}
		u.Size(130, 0).Combo("label", &a.labelSel, lbl)
		a.f.label = a.labelSel - 1
		who := append([]string{"Everyone"}, people...)
		u.Size(140, 0).Combo("person", &a.whoSel, who)
		a.f.person = a.whoSel - 1
		if a.f.on() && u.IconButton(ui.IconClose, "Clear the filters") {
			a.f.text, a.labelSel, a.whoSel = "", 0, 0
		}
		u.Size(190, 0).Combo("group", &a.group, []string{"No swimlanes", "Swimlanes by assignee", "Swimlanes by priority"})
		if u.Enabled(len(a.hist.undo) > 0).IconButton(ui.IconUndo, "Undo (Ctrl+Z)") {
			a.undo()
		}
		if u.Enabled(len(a.hist.redo) > 0).IconButton(ui.IconRedo, "Redo (Ctrl+Shift+Z)") {
			a.redo()
		}
		icon := ui.IconMoon
		if a.dark {
			icon = ui.IconSun
		}
		if u.IconButton(icon, "Dark theme") {
			a.dark = !a.dark
			a.applyTheme(u)
		}
		_ = th
	})
}

// --- Colours ---------------------------------------------------------------------------------

func mix(x, y color.NRGBA, k float64) color.NRGBA {
	m := func(p, q uint8) uint8 { return uint8(float64(p) + (float64(q)-float64(p))*k + 0.5) }
	return color.NRGBA{m(x.R, y.R), m(x.G, y.G), m(x.B, y.B), 255}
}

func (a *app) boardBack(th ui.Theme) color.NRGBA { return mix(th.Background, th.Accent, 0.05) }

func (a *app) columnBack(th ui.Theme) color.NRGBA {
	if th.Dark {
		return mix(th.Background, th.Text, 0.06)
	}
	return mix(th.Background, th.Text, 0.05)
}

func (a *app) cardBack(th ui.Theme) color.NRGBA {
	if th.Dark {
		return mix(th.Background, th.Text, 0.13)
	}
	return th.Field
}

func (a *app) gap(u *ui.Ctx, w, h int) {
	th := u.Theme()
	u.Size(w, h).Look(ui.WidgetStyle{Fill: mix(a.columnBack(th), th.Accent, 0.12), Border: mix(a.columnBack(th), th.Accent, 0.55), Radius: 8}).Col(func() {})
}

// --- The columns ------------------------------------------------------------------------------

func (a *app) columns(u *ui.Ctx, b *board) {
	th := u.Theme()
	cd, colDragged := u.Dragging().(colDrag)
	u.Look(ui.WidgetStyle{Fill: a.boardBack(th), Radius: -1}).Weight(1).Col(func() {
		u.Padding(12).Spacing(12).ScrollX("columns", func() {
			k := 0 // the columns but the one dragged
			gap := func() {
				if _, ok := a.colDrop.Payload.(colDrag); ok && a.colDrop.At == k {
					a.gap(u, a.colDrop.Size.X, 0)
				}
			}
			for _, col := range b.cols {
				if colDragged && cd.id == col.id {
					continue // in the hand
				}
				gap()
				k++
				u.ID(col.id, func() { a.column(u, b, col) })
			}
			gap()
			a.addColumn(u, b)
		})
	})
	a.colDrop = u.DropIndex()
	if _, ok := a.colDrop.Payload.(colDrag); !ok {
		a.colDrop = ui.Drop{}
	} else if a.colDrop.Dropped {
		a.moveColumn(b, a.colDrop.Payload.(colDrag).id, a.colDrop.At)
		a.colDrop = ui.Drop{}
	}
}

func (a *app) moveColumn(b *board, id, at int) {
	k := slices.IndexFunc(b.cols, func(c *column) bool { return c.id == id })
	if k < 0 {
		return
	}
	if at == k {
		return
	}
	a.save("Move column")
	b = a.board()
	col := b.cols[k]
	b.cols = slices.Delete(b.cols, k, k+1)
	b.cols = slices.Insert(b.cols, min(at, len(b.cols)), col)
}

func (a *app) column(u *ui.Ctx, b *board, col *column) {
	th := u.Theme()
	shown := a.shownOf(col)
	over := col.wip > 0 && len(col.cards) > col.wip
	look := ui.WidgetStyle{Fill: a.columnBack(th), Radius: 10}
	if over {
		look.Border = th.Danger
	}
	u.Glide(col.id).Size(colW, 0).Look(look).Padding(8).Spacing(8).Col(func() {
		a.columnHead(u, b, col, shown)
		u.Spacing(8).Scroll("cards", func() { a.cardList(u, b, col, shown, col.id, -1) })
		a.addCard(u, b, col)
	})
	u.DragSource(colDrag{col.id}, "")
	a.dropCards(u, b, col, shown, col.id, -1)
}

// dropCards takes the cards dropped on the container just added: in the
// column, in the place of the cards shown there; in a swimlane, the lane
// too
func (a *app) dropCards(u *ui.Ctx, b *board, col *column, shown []*card, key, lane int) {
	d := u.DropIndex()
	cd, ok := d.Payload.(cardDrag)
	if !ok {
		delete(a.drops, key)
		return
	}
	a.drops[key] = d
	if d.Dropped {
		delete(a.drops, key)
		a.moveCard(cd.id, col.id, shown, d.At, lane)
	}
}

// shownOf are the cards of the column that pass the filters
func (a *app) shownOf(col *column) []*card {
	if !a.f.on() {
		return col.cards
	}
	var out []*card
	for _, c := range col.cards {
		if c.matches(a.f) {
			out = append(out, c)
		}
	}
	return out
}

func (a *app) columnHead(u *ui.Ctx, b *board, col *column, shown []*card) {
	th := u.Theme()
	u.Spacing(6).Row(func() {
		if a.editCol == col.id {
			u.Weight(1).TextBox("coltitle", &a.editText)
			if a.editFocus {
				u.Focus()
				a.editFocus = false
			} else if !u.Focused() {
				a.renameColumn(col) // clicked elsewhere
			}
			if u.Submitted() {
				a.renameColumn(col)
			}
			if u.Focused() && u.Shortcut(ui.KeyEsc, ui.Mods{}) {
				a.editCol = 0
			}
			return
		}
		u.Space(4)
		u.Style(ui.Bold).Label(col.title)
		u.Tooltip("Double-click to rename; drag to move the column")
		if u.DoubleClicked() {
			a.editCol, a.editText, a.editFocus = col.id, col.title, true
		}
		count := fmt.Sprint(len(col.cards))
		if len(shown) != len(col.cards) {
			count = fmt.Sprintf("%d of %d", len(shown), len(col.cards))
		}
		badge := ui.WidgetStyle{Fill: mix(a.columnBack(th), th.Text, 0.12), Text: th.DimText}
		if col.wip > 0 {
			count = fmt.Sprintf("%d / %d", len(col.cards), col.wip)
			switch {
			case len(col.cards) > col.wip:
				badge = ui.WidgetStyle{Fill: th.Danger, Text: textOn(th.Danger)}
			case len(col.cards) == col.wip:
				badge = ui.WidgetStyle{Fill: th.Warning, Text: textOn(th.Warning)}
			}
		}
		u.Look(badge).Badge(count)
		if col.wip > 0 {
			u.Tooltip(fmt.Sprintf("Work in progress: at most %d cards", col.wip))
		}
		u.Spacer()
		if u.IconButton(ui.IconMoreV, "Column menu") {
			if a.menuCol == col.id {
				a.menuCol = 0
			} else {
				a.menuCol = col.id
			}
		}
		open := a.menuCol == col.id
		u.Popover("colmenu", &open, func() {
			u.Style(ui.Bold).Label(col.title)
			u.Row(func() {
				u.Label("Limit of cards")
				w := float64(col.wip)
				if u.Size(90, 0).Number("wip", &w, 0, 50, 1) {
					a.save("Change the limit")
					a.board().column(col.id).wip = int(w)
				}
			})
			u.Color(th.DimText).Label("0: no limit")
			u.Separator()
			if u.Icon(ui.IconEdit).Button("Rename") {
				a.editCol, a.editText, a.editFocus = col.id, col.title, true
				open = false
			}
			if u.Icon(ui.IconTrash).Button("Delete the column") {
				a.save("Delete column")
				nb := a.board()
				nb.cols = slices.DeleteFunc(nb.cols, func(c *column) bool { return c.id == col.id })
				open = false
				u.ToastAction(fmt.Sprintf("Column %q deleted", col.title), "Undo", a.undo)
			}
		})
		if !open && a.menuCol == col.id {
			a.menuCol = 0
		}
	})
	if col.wip > 0 && len(col.cards) > col.wip {
		u.Color(th.Danger).Labelf("Over the limit of %d", col.wip)
	}
}

func (a *app) renameColumn(col *column) {
	t := strings.TrimSpace(a.editText)
	if t != "" && t != col.title {
		a.save("Rename column")
		a.board().column(col.id).title = t
	}
	a.editCol = 0
}

// cardList shows the cards, the one dragged out, a gap where it would land
func (a *app) cardList(u *ui.Ctx, b *board, col *column, shown []*card, key, lane int) {
	d := a.drops[key]
	_, dragging := d.Payload.(cardDrag)
	dr, _ := u.Dragging().(cardDrag)
	k := 0 // the cards but the one dragged
	gap := func() {
		if dragging && d.At == k {
			a.gap(u, 0, d.Size.Y)
		}
	}
	for _, c := range shown {
		if dr.id == c.id {
			continue // in the hand
		}
		gap()
		k++
		u.ID(c.id, func() { a.cardView(u, b, col, c) })
	}
	gap()
	if len(shown) == 0 && !dragging && lane < 0 {
		th := u.Theme()
		u.Align(ui.AlignCenter).Color(th.DimText).Label("No cards")
	}
}

func (a *app) addCard(u *ui.Ctx, b *board, col *column) {
	th := u.Theme()
	if a.adding != col.id {
		if u.Align(ui.AlignFill).Look(ui.WidgetStyle{Fill: a.columnBack(th), NoBorder: true, Text: th.DimText}).Icon(ui.IconAdd).Button("Add a card") {
			a.adding, a.addText, a.addFocus = col.id, "", true
		}
		return
	}
	u.Placeholder("Card title").TextBox("newcard", &a.addText)
	if a.addFocus {
		u.Focus()
		a.addFocus = false
	}
	if u.Focused() && u.Shortcut(ui.KeyEsc, ui.Mods{}) {
		a.adding = 0
	}
	add := u.Submitted()
	u.Row(func() {
		if u.Primary().Button("Add card") {
			add = true
		}
		if u.IconButton(ui.IconClose, "Cancel") {
			a.adding = 0
		}
	})
	if add && strings.TrimSpace(a.addText) != "" {
		a.save("Add card")
		c := &card{id: a.newID(), title: strings.TrimSpace(a.addText)}
		nc := a.board().column(col.id)
		nc.cards = append(nc.cards, c)
		a.addText, a.addFocus = "", true // the next one
		if nc.wip > 0 && len(nc.cards) > nc.wip {
			u.Toast(fmt.Sprintf("%s holds %d cards, over its limit of %d", nc.title, len(nc.cards), nc.wip))
		}
	}
}

func (a *app) addColumn(u *ui.Ctx, b *board) {
	th := u.Theme()
	u.Size(colW, 0).Align(ui.AlignStart).Look(ui.WidgetStyle{Fill: mix(a.boardBack(th), th.Text, 0.04), Radius: 10}).Padding(8).Col(func() {
		if !a.addingCol {
			if u.Align(ui.AlignFill).Look(ui.WidgetStyle{Fill: mix(a.boardBack(th), th.Text, 0.04), NoBorder: true}).Icon(ui.IconAdd).Button("Add a column") {
				a.addingCol, a.newCol, a.addFocus = true, "", true
			}
			return
		}
		u.Placeholder("Column title").TextBox("newcol", &a.newCol)
		if a.addFocus {
			u.Focus()
			a.addFocus = false
		}
		if u.Focused() && u.Shortcut(ui.KeyEsc, ui.Mods{}) {
			a.addingCol = false
		}
		add := u.Submitted()
		u.Row(func() {
			if u.Primary().Button("Add column") {
				add = true
			}
			if u.IconButton(ui.IconClose, "Cancel") {
				a.addingCol = false
			}
		})
		if add && strings.TrimSpace(a.newCol) != "" {
			a.save("Add column")
			nb := a.board()
			nb.cols = append(nb.cols, &column{id: a.newID(), title: strings.TrimSpace(a.newCol)})
			a.addingCol = false
		}
	})
}

// columnFace is the picture of a column in the hand
func (a *app) columnFace(u *ui.Ctx, col *column) {
	th := u.Theme()
	u.Look(ui.WidgetStyle{Fill: a.columnBack(th), Border: th.Accent, Radius: 10}).Padding(8).Spacing(8).Col(func() {
		u.Row(func() {
			u.Space(4)
			u.Style(ui.Bold).Label(col.title)
			u.Look(ui.WidgetStyle{Fill: mix(a.columnBack(th), th.Text, 0.12), Text: th.DimText}).Badge(fmt.Sprint(len(col.cards)))
		})
		for k, c := range col.cards {
			if k == 4 {
				u.Color(th.DimText).Labelf("and %d more", len(col.cards)-k)
				break
			}
			a.cardFace(u, col, c, false)
		}
	})
}

// --- A card ---------------------------------------------------------------------------------

func (a *app) cardView(u *ui.Ctx, b *board, col *column, c *card) {
	titleDbl := false
	a.cardBody(u, col, c, false, &titleDbl)
	u.Focusable()
	u.DragSource(cardDrag{c.id}, "")
	if u.Focused() {
		a.focused = c.id
	}
	if a.wantFocus == c.id {
		u.Focus()
		u.Reveal()
		a.wantFocus = 0
	}
	if !titleDbl && u.DoubleClicked() {
		a.openDetail(c.id)
	}
}

// cardFace is the card as it is shown, without input: in the hand
func (a *app) cardFace(u *ui.Ctx, col *column, c *card, lifted bool) {
	a.cardBody(u, col, c, lifted, nil)
}

func (a *app) cardBody(u *ui.Ctx, col *column, c *card, lifted bool, titleDbl *bool) {
	th := u.Theme()
	now := a.now()
	look := ui.WidgetStyle{Fill: a.cardBack(th), Border: mix(a.cardBack(th), th.Text, 0.14), Radius: 8}
	if titleDbl != nil {
		look.FillHover = mix(a.cardBack(th), th.Accent, 0.06)
	}
	if lifted || a.lifted == c.id {
		look.Border = th.Accent
		look.Fill = mix(a.cardBack(th), th.Accent, 0.08)
	}
	u.Glide(c.id).Look(look).Padding(10).Spacing(6).Col(func() {
		if len(c.labels) > 0 {
			u.Spacing(4).Wrap(func() {
				for _, l := range c.labels {
					u.Look(ui.WidgetStyle{Fill: labels[l].col, Text: textOn(labels[l].col)}).Badge(labels[l].name)
				}
			})
		}
		if titleDbl != nil && a.editing == c.id {
			u.TextBox("title", &a.editText)
			if a.editFocus {
				u.Focus()
				a.editFocus = false
			} else if !u.Focused() {
				a.renameCard(c.id)
			}
			if u.Submitted() {
				a.renameCard(c.id)
				a.wantFocus = c.id
			}
			if u.Focused() && u.Shortcut(ui.KeyEsc, ui.Mods{}) {
				a.editing, a.wantFocus = 0, c.id
			}
		} else {
			u.Text(c.title)
			if titleDbl != nil && u.DoubleClicked() {
				*titleDbl = true
				a.startRename(c)
			}
		}
		_, checks := c.done()
		if c.prio == 0 && c.due.IsZero() && checks == 0 && c.desc == "" && len(c.comments) == 0 && len(c.people) == 0 {
			return
		}
		u.Spacing(8).Row(func() {
			a.priority(u, c.prio)
			if !c.due.IsZero() {
				a.dueBadge(u, c.due, now, col)
			}
			if d, n := c.done(); n > 0 {
				col := th.DimText
				if d == n {
					col = th.Success
				}
				u.Spacing(3).Row(func() {
					u.Color(col).Size(14, 14).IconLabel(ui.IconChecks)
					u.Color(col).FontSize(th.FontSize*0.9).Labelf("%d/%d", d, n)
				})
				u.Tooltip("Checklist")
			}
			if c.desc != "" {
				u.Color(th.DimText).Size(14, 14).IconLabel(ui.IconText)
				u.Tooltip("Has a description")
			}
			if n := len(c.comments); n > 0 {
				u.Spacing(3).Row(func() {
					u.Color(th.DimText).Size(14, 14).IconLabel(ui.IconMessage)
					u.Color(th.DimText).FontSize(th.FontSize * 0.9).Label(fmt.Sprint(n))
				})
			}
			u.Spacer()
			u.Spacing(2).Row(func() {
				for _, p := range c.people {
					u.Size(22, 22).Avatar(people[p], nil)
					u.Tooltip(people[p])
				}
			})
		})
	})
}

func (a *app) priority(u *ui.Ctx, p int) {
	th := u.Theme()
	switch p {
	case 4:
		u.Color(th.Danger).Size(16, 16).IconLabel(ui.IconWarning)
	case 3:
		u.Color(th.Warning).Size(16, 16).IconLabel(ui.IconUp)
	case 2:
		u.Color(th.Accent).Size(16, 16).IconLabel(ui.IconUp)
	case 1:
		u.Color(th.DimText).Size(16, 16).IconLabel(ui.IconDown)
	default:
		return
	}
	u.Tooltip("Priority: " + priorities[p])
}

func (a *app) dueBadge(u *ui.Ctx, due, now time.Time, col *column) {
	th := u.Theme()
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	days := int(due.Sub(today).Hours() / 24)
	if due.Before(today) {
		days = -1
	}
	text := due.Format("Jan 2")
	finished := col != nil && strings.EqualFold(col.title, "Done")
	look := ui.WidgetStyle{Fill: mix(a.cardBack(th), th.Text, 0.07), Text: th.DimText}
	tip := "Due " + due.Format("Monday, January 2")
	switch {
	case finished:
	case days < 0:
		look = ui.WidgetStyle{Fill: th.Danger, Text: textOn(th.Danger)}
		tip += ": late"
	case days <= 1:
		look = ui.WidgetStyle{Fill: th.Warning, Text: textOn(th.Warning)}
		tip += ": soon"
	}
	u.Look(look).Badge(text)
	u.Tooltip(tip)
}

func (a *app) startRename(c *card) {
	a.editing, a.editText, a.editFocus = c.id, c.title, true
}

func (a *app) renameCard(id int) {
	t := strings.TrimSpace(a.editText)
	if c := a.board().card(id); c != nil && t != "" && t != c.title {
		a.save("Rename card")
		a.board().card(id).title = t
	}
	a.editing = 0
}

// --- Moving cards ------------------------------------------------------------------------------

// moveCard puts the card in the column at the place at among the cards
// shown there (the card itself left out); lane >= 0 sets its swimlane
func (a *app) moveCard(id, colID int, shown []*card, at, lane int) {
	b := a.board()
	from, k := b.find(id)
	to := b.column(colID)
	if from == nil || to == nil {
		return
	}
	others := slices.DeleteFunc(slices.Clone(shown), func(c *card) bool { return c.id == id })
	// where in the column: before the card shown at at, or after the last shown
	place := func(cards []*card) int {
		if at < len(others) {
			if i := slices.Index(cards, others[at]); i >= 0 {
				return i
			}
		}
		if len(others) > 0 {
			if i := slices.Index(cards, others[len(others)-1]); i >= 0 {
				return i + 1
			}
		}
		return len(cards)
	}
	rest := slices.Delete(slices.Clone(from.cards), k, k+1)
	target := to.cards
	if to == from {
		target = rest
	}
	p := place(target)
	if to == from && p == k && lane < 0 {
		return // where it was
	}
	a.save("Move card")
	b = a.board() // the same; the history has the copy
	from, k = b.find(id)
	c := from.cards[k]
	from.cards = slices.Delete(from.cards, k, k+1)
	to.cards = slices.Insert(to.cards, min(p, len(to.cards)), c)
	if lane >= 0 {
		a.setLane(c, lane)
	}
	if from != to {
		c.comments = append(c.comments, comment{-1, fmt.Sprintf("You moved this card from %s to %s", from.title, to.title), a.now()})
		if to.wip > 0 && len(to.cards) > to.wip && a.u != nil {
			a.u.Toast(fmt.Sprintf("%s holds %d cards, over its limit of %d", to.title, len(to.cards), to.wip))
		}
	}
	a.status = fmt.Sprintf("Moved %q to %s, %d of %d", c.title, to.title, slices.Index(to.cards, c)+1, len(to.cards))
}

// --- Swimlanes -----------------------------------------------------------------------------------

type lane struct {
	key  int
	name string
	of   func(c *card) bool
}

func (a *app) laneList() []lane {
	var out []lane
	if a.group == 1 {
		for p, name := range people {
			out = append(out, lane{p, name, func(c *card) bool { return len(c.people) > 0 && c.people[0] == p }})
		}
		out = append(out, lane{len(people), "Unassigned", func(c *card) bool { return len(c.people) == 0 }})
		return out
	}
	for p := len(priorities) - 1; p >= 0; p-- {
		out = append(out, lane{p, priorities[p], func(c *card) bool { return c.prio == p }})
	}
	return out
}

func (a *app) setLane(c *card, key int) {
	if a.group == 1 {
		if key >= len(people) {
			c.people = nil
			return
		}
		c.people = slices.DeleteFunc(c.people, func(p int) bool { return p == key })
		c.people = slices.Insert(c.people, 0, key)
		return
	}
	c.prio = key
}

func (a *app) lanes(u *ui.Ctx, b *board) {
	th := u.Theme()
	lanes := a.laneList()
	u.Look(ui.WidgetStyle{Fill: a.boardBack(th), Radius: -1}).Weight(1).Col(func() {
		u.Padding(12).ScrollXY("lanes", func() {
			u.Spacing(12).Row(func() {
				u.Size(150, 0).Label("")
				for _, col := range b.cols {
					u.ID(col.id, func() {
						u.Size(colW, 0).Look(ui.WidgetStyle{Fill: a.columnBack(th), Radius: 8}).Padding(8).Row(func() {
							u.Style(ui.Bold).Label(col.title)
							u.Spacer()
							u.Look(ui.WidgetStyle{Fill: mix(a.columnBack(th), th.Text, 0.12), Text: th.DimText}).Badge(fmt.Sprint(len(col.cards)))
						})
					})
				}
			})
			for li, ln := range lanes {
				u.ID(1000+li, func() {
					n := 0
					for _, col := range b.cols {
						for _, c := range a.shownOf(col) {
							if ln.of(c) {
								n++
							}
						}
					}
					u.Separator()
					u.Spacing(12).Row(func() {
						u.Size(150, 0).Align(ui.AlignStart).Spacing(6).Padding(4).Col(func() {
							u.Spacing(6).Row(func() {
								if a.group == 1 && ln.key < len(people) {
									u.Size(24, 24).Avatar(ln.name, nil)
								} else if a.group == 2 {
									a.priority(u, ln.key)
								}
								u.Style(ui.Bold).Label(ln.name)
							})
							u.Color(th.DimText).Label(plural(n, "card"))
						})
						for _, col := range b.cols {
							u.ID(col.id, func() {
								var shown []*card
								for _, c := range a.shownOf(col) {
									if ln.of(c) {
										shown = append(shown, c)
									}
								}
								key := col.id*1000 + li
								u.Size(colW, 0).Align(ui.AlignFill).Look(ui.WidgetStyle{Fill: a.columnBack(th), Radius: 8}).Padding(6).Spacing(8).Col(func() {
									a.cardList(u, b, col, shown, key, ln.key)
									u.Space(24) // room to drop in
								})
								a.dropCards(u, b, col, shown, key, ln.key)
							})
						}
					})
				})
			}
		})
	})
}

// --- The keyboard ----------------------------------------------------------------------------------

// order are the ids of the cards shown, column by column, as they are seen
func (a *app) order(b *board) [][]int {
	var out [][]int
	for _, col := range b.cols {
		var ids []int
		if a.group == 0 {
			for _, c := range a.shownOf(col) {
				ids = append(ids, c.id)
			}
		} else {
			for _, ln := range a.laneList() {
				for _, c := range a.shownOf(col) {
					if ln.of(c) {
						ids = append(ids, c.id)
					}
				}
			}
		}
		out = append(out, ids)
	}
	return out
}

func (a *app) cardKeys(u *ui.Ctx, b *board) {
	id := a.focused
	if id == 0 && a.lifted != 0 {
		id = a.lifted
	}
	if id == 0 || a.editing != 0 {
		return
	}
	none := ui.Mods{}
	c := b.card(id)
	if c == nil {
		return
	}
	dir := [2]int{}
	switch {
	case u.Shortcut(ui.KeyUp, none):
		dir = [2]int{0, -1}
	case u.Shortcut(ui.KeyDown, none):
		dir = [2]int{0, 1}
	case u.Shortcut(ui.KeyLeft, none):
		dir = [2]int{-1, 0}
	case u.Shortcut(ui.KeyRight, none):
		dir = [2]int{1, 0}
	case u.Shortcut(ui.KeySpace, none):
		if a.lifted == 0 {
			a.lifted, a.liftSnap = id, b.clone()
			col, k := b.find(id)
			a.status = fmt.Sprintf("Picked up %q in %s, %d of %d. Arrows move it, Space drops, Esc cancels", c.title, col.title, k+1, len(col.cards))
		} else {
			a.dropLifted()
		}
		return
	case u.Shortcut(ui.KeyEnter, none):
		if a.lifted != 0 {
			a.dropLifted()
		} else {
			a.openDetail(id)
		}
		return
	case u.Shortcut(ui.KeyEsc, none):
		if a.lifted != 0 {
			a.boards[a.cur] = a.liftSnap
			a.lifted, a.liftSnap = 0, nil
			a.status = "Move cancelled"
			a.wantFocus = id
		}
		return
	case u.Shortcut(ui.KeyF2, none):
		a.startRename(c)
		return
	case u.Shortcut(ui.KeyDelete, none), u.Shortcut(ui.KeyBackspace, none):
		a.deleteCard(u, id)
		return
	default:
		return
	}
	if a.lifted == id {
		a.moveLifted(b, id, dir)
		return
	}
	// the focus to the card beside
	ord := a.order(b)
	ci, ri := -1, -1
	for x, ids := range ord {
		if k := slices.Index(ids, id); k >= 0 {
			ci, ri = x, k
		}
	}
	if ci < 0 {
		return
	}
	if dir[1] != 0 {
		if k := ri + dir[1]; k >= 0 && k < len(ord[ci]) {
			a.wantFocus = ord[ci][k]
		}
		return
	}
	for x := ci + dir[0]; x >= 0 && x < len(ord); x += dir[0] {
		if len(ord[x]) > 0 {
			a.wantFocus = ord[x][min(ri, len(ord[x])-1)]
			return
		}
	}
}

// moveLifted moves the card picked up by the keyboard
func (a *app) moveLifted(b *board, id int, dir [2]int) {
	col, k := b.find(id)
	ci := slices.Index(b.cols, col)
	c := col.cards[k]
	switch {
	case dir[1] != 0:
		j := k + dir[1]
		for j >= 0 && j < len(col.cards) && !col.cards[j].matches(a.f) {
			j += dir[1] // over the cards not shown
		}
		if j < 0 || j >= len(col.cards) {
			return
		}
		col.cards = slices.Delete(col.cards, k, k+1)
		col.cards = slices.Insert(col.cards, j, c)
	default:
		x := ci + dir[0]
		if x < 0 || x >= len(b.cols) {
			return
		}
		to := b.cols[x]
		col.cards = slices.Delete(col.cards, k, k+1)
		to.cards = slices.Insert(to.cards, min(k, len(to.cards)), c)
		col = to
	}
	k = slices.Index(col.cards, c)
	a.status = fmt.Sprintf("%q: %s, %d of %d", c.title, col.title, k+1, len(col.cards))
	a.wantFocus = id
}

func (a *app) dropLifted() {
	id := a.lifted
	if a.liftSnap != nil {
		a.saveState(a.liftSnap, "Move card")
	}
	a.lifted, a.liftSnap = 0, nil
	b := a.board()
	if col, k := b.find(id); col != nil {
		a.status = fmt.Sprintf("Dropped %q in %s, %d of %d", col.cards[k].title, col.title, k+1, len(col.cards))
		if col.wip > 0 && len(col.cards) > col.wip && a.u != nil {
			a.u.Toast(fmt.Sprintf("%s holds %d cards, over its limit of %d", col.title, len(col.cards), col.wip))
		}
	}
	a.wantFocus = id
}

func (a *app) deleteCard(u *ui.Ctx, id int) {
	b := a.board()
	col, k := b.find(id)
	if col == nil {
		return
	}
	// the focus goes to the card below, or above
	ord := a.order(b)
	for _, ids := range ord {
		if j := slices.Index(ids, id); j >= 0 {
			switch {
			case j+1 < len(ids):
				a.wantFocus = ids[j+1]
			case j > 0:
				a.wantFocus = ids[j-1]
			}
		}
	}
	title := col.cards[k].title
	a.save("Delete card")
	col.cards = slices.Delete(col.cards, k, k+1)
	a.lifted = 0
	u.ToastAction(fmt.Sprintf("Card %q deleted", ellipsis(title, 32)), "Undo", func() {
		a.undo()
		a.wantFocus = id
	})
}

func ellipsis(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// --- The card in a dialog ------------------------------------------------------------------------------

func (a *app) openDetail(id int) {
	a.detail, a.detailOpen, a.detailSnap = id, true, a.board().clone()
	a.editDesc, a.newCheck, a.newComment = false, "", ""
}

func (a *app) closeDetail() {
	a.detailOpen = false
	if a.detailSnap != nil {
		was := a.detailSnap.card(a.detail)
		now := a.board().card(a.detail)
		if was != nil && now != nil && !reflect.DeepEqual(*was, *now) {
			a.saveState(a.detailSnap, "Edit card")
		}
	}
	a.detailSnap = nil
	a.wantFocus = a.detail
}

func (a *app) detailDialog(u *ui.Ctx, b *board) {
	if !a.detailOpen {
		return
	}
	c := b.card(a.detail)
	if c == nil {
		a.detailOpen = false
		return
	}
	col, _ := b.find(c.id)
	th := u.Theme()
	w, h := u.WindowSize()
	r := u.Dialog("card", c.title, &a.detailOpen, func() {
		u.Size(min(640, w-60), min(600, h-120)).Spacing(12).Scroll("detail", func() {
			u.Weight(1).Style(ui.Bold).FontSize(th.FontSize*1.3).TextBox("dtitle", &c.title)
			u.Color(th.DimText).Labelf("In %s", col.title)
			u.Grid(2, []float64{0, 1}, func() {
				u.Color(th.DimText).Label("Labels")
				u.Spacing(4).Wrap(func() {
					for k, l := range labels {
						on := slices.Contains(c.labels, k)
						look := ui.WidgetStyle{Fill: l.col, Text: textOn(l.col)}
						if !on {
							look = ui.WidgetStyle{Fill: mix(th.Background, l.col, 0.15), Text: mix(th.Text, l.col, 0.5)}
						}
						u.ID(k, func() {
							u.Look(look).Badge(l.name)
							u.Tooltip(map[bool]string{true: "Remove", false: "Add"}[on] + " the label")
							if u.Clicked() {
								if on {
									c.labels = slices.DeleteFunc(c.labels, func(x int) bool { return x == k })
								} else {
									c.labels = append(c.labels, k)
									slices.Sort(c.labels)
								}
							}
						})
					}
				})
				u.Color(th.DimText).Label("Assignees")
				u.Spacing(4).Wrap(func() {
					for p, name := range people {
						on := slices.Contains(c.people, p)
						look := ui.WidgetStyle{Radius: 14, FillHover: mix(th.Background, th.Accent, 0.1)}
						if on {
							look.Fill, look.Border = mix(th.Background, th.Accent, 0.16), th.Accent
						}
						u.ID(p, func() {
							u.Look(look).Padding(3).Spacing(6).Row(func() {
								u.Size(22, 22).Avatar(name, nil)
								u.Label(strings.Fields(name)[0])
								u.Space(4)
							})
							if u.Clicked() {
								if on {
									c.people = slices.DeleteFunc(c.people, func(x int) bool { return x == p })
								} else {
									c.people = append(c.people, p)
								}
							}
						})
					}
				})
				u.Color(th.DimText).Label("Due")
				u.Row(func() {
					if c.due.IsZero() {
						if u.Icon(ui.IconCalendar).Button("Set a due date") {
							c.due = a.now().AddDate(0, 0, 7)
						}
						return
					}
					u.DateButton("due", &c.due)
					a.dueBadge(u, c.due, a.now(), col)
					if u.IconButton(ui.IconClose, "No due date") {
						c.due = time.Time{}
					}
				})
				u.Color(th.DimText).Label("Priority")
				u.Row(func() {
					u.Size(150, 0).Combo("prio", &c.prio, priorities)
					a.priority(u, c.prio)
				})
			})
			u.Separator()
			u.Row(func() {
				u.Style(ui.Bold).Label("Description")
				u.Spacer()
				if !a.editDesc && u.Icon(ui.IconEdit).Button("Edit") {
					a.editDesc, a.descText = true, c.desc
				}
			})
			if a.editDesc {
				u.Lines(4, 12).TextArea("desc", &a.descText)
				u.Color(th.DimText).Label("**bold**, *italic*, `code`, links")
				u.Row(func() {
					if u.Primary().Button("Save") {
						c.desc, a.editDesc = a.descText, false
					}
					if u.Button("Cancel") {
						a.editDesc = false
					}
				})
			} else if c.desc == "" {
				u.Color(th.DimText).Label("No description")
			} else {
				u.ID(c.id, func() { u.RichText(ui.Markup(c.desc)...) })
			}
			u.Separator()
			a.checklist(u, c)
			u.Separator()
			a.activity(u, c)
		})
		u.Row(func() {
			if u.Icon(ui.IconTrash).Button("Delete card") {
				a.closeDetail()
				a.deleteCard(u, c.id)
				a.detailOpen = false
			}
			u.Spacer()
			if u.Primary().Button("Close") {
				a.closeDetail()
			}
		})
	})
	if r != ui.DialogNone || !a.detailOpen && a.detailSnap != nil {
		a.closeDetail()
	}
}

func (a *app) checklist(u *ui.Ctx, c *card) {
	th := u.Theme()
	d, n := c.done()
	u.Row(func() {
		u.Style(ui.Bold).Label("Checklist")
		if n > 0 {
			u.Color(th.DimText).Labelf("%d of %d", d, n)
		}
	})
	if n > 0 {
		u.Progress(float64(d) / float64(n))
	}
	u.Spacing(2).Col(func() {
		drop := a.checkDrop
		_, dragging := drop.Payload.(checkDrag)
		line := func(k int) {
			if dragging && drop.At == k {
				u.Size(0, 2).Look(ui.WidgetStyle{Fill: th.Accent, Radius: -1}).Col(func() {})
			}
		}
		k := 0
		dr, _ := u.Dragging().(checkDrag)
		for i := range c.check {
			if i >= len(c.check) {
				break // one was removed
			}
			it := &c.check[i]
			if dr.id != it.id {
				line(k)
				k++
			}
			u.ID(it.id, func() {
				look := ui.WidgetStyle{Radius: 6, FillHover: mix(th.Background, th.Text, 0.05)}
				if dr.id == it.id {
					look.Fill = mix(th.Background, th.Accent, 0.12)
				}
				u.Look(look).Padding(2).Spacing(6).Row(func() {
					u.Color(th.DimText).Size(14, 14).IconLabel(ui.IconMove)
					u.Weight(1).Checkbox(it.text, &it.done)
					if u.IconButton(ui.IconClose, "Remove the item") {
						c.check = slices.Delete(c.check, i, i+1)
					}
				})
				u.DragSource(checkDrag{it.id}, it.text)
			})
		}
		line(k)
	})
	a.checkDrop = u.DropIndex()
	if cd, ok := a.checkDrop.Payload.(checkDrag); !ok {
		a.checkDrop = ui.Drop{}
	} else if a.checkDrop.Dropped {
		k := slices.IndexFunc(c.check, func(x checkItem) bool { return x.id == cd.id })
		if k >= 0 {
			it := c.check[k]
			c.check = slices.Delete(c.check, k, k+1)
			c.check = slices.Insert(c.check, min(a.checkDrop.At, len(c.check)), it)
		}
		a.checkDrop = ui.Drop{}
	}
	u.Row(func() {
		u.Weight(1).Placeholder("Add an item").TextBox("newcheck", &a.newCheck)
		add := u.Submitted()
		if u.Enabled(strings.TrimSpace(a.newCheck) != "").Button("Add") || add && strings.TrimSpace(a.newCheck) != "" {
			c.check = append(c.check, checkItem{id: a.newID(), text: strings.TrimSpace(a.newCheck)})
			a.newCheck = ""
		}
	})
}

func (a *app) activity(u *ui.Ctx, c *card) {
	th := u.Theme()
	u.Style(ui.Bold).Label("Activity")
	u.Spacing(8).Row(func() {
		u.Align(ui.AlignStart).Size(28, 28).Avatar("You", nil)
		u.Weight(1).Placeholder("Write a comment").Lines(1, 4).SubmitOnEnter().TextArea("comment", &a.newComment)
		send := u.Submitted()
		if u.Align(ui.AlignStart).Enabled(strings.TrimSpace(a.newComment) != "").Button("Comment") || send {
			if t := strings.TrimSpace(a.newComment); t != "" {
				c.comments = append(c.comments, comment{-2, t, a.now()})
			}
			a.newComment = ""
		}
	})
	for k := len(c.comments) - 1; k >= 0; k-- {
		m := c.comments[k]
		u.ID(k, func() {
			if m.who == -1 {
				u.Spacing(8).Row(func() {
					u.Space(6)
					u.Color(th.DimText).Size(16, 16).IconLabel(ui.IconForward)
					u.Weight(1).Color(th.DimText).Text(m.text + "  ·  " + ago(m.at, a.now()))
				})
				return
			}
			name := "You"
			if m.who >= 0 {
				name = people[m.who]
			}
			u.Spacing(8).Row(func() {
				u.Align(ui.AlignStart).Size(28, 28).Avatar(name, nil)
				u.Weight(1).Spacing(2).Col(func() {
					u.Spacing(8).Row(func() {
						u.Style(ui.Bold).Label(name)
						u.Color(th.DimText).Label(ago(m.at, a.now()))
					})
					u.Look(ui.WidgetStyle{Fill: mix(th.Background, th.Text, 0.05), Radius: 8}).Padding(8).Col(func() {
						u.RichText(ui.Markup(m.text)...)
					})
				})
			})
		})
	}
}

func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return fmt.Sprintf("%d %ss", n, s)
}

// textOn is a colour of text that reads on the fill
func textOn(fill color.NRGBA) color.NRGBA {
	if 0.299*float64(fill.R)+0.587*float64(fill.G)+0.114*float64(fill.B) > 165 {
		return color.NRGBA{0x1E, 0x1E, 0x22, 255}
	}
	return color.NRGBA{255, 255, 255, 255}
}

func ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return t.Format("Jan 2")
}
