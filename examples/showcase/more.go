package showcase

import (
	"fmt"
	"image/color"
	"time"

	"github.com/randstev/vgoui/ui"
)

// more is the data of the pages Controls and Layout
type more struct {
	wifi, bold, italic bool
	view               int
	secret, notes      string
	city               string
	col                color.NRGBA
	day                time.Time
	tags               []string
	bin                []string
	details            bool
	tab                int
	docs               []string
	pop                bool
	busy               bool
}

func newMore() more {
	return more{wifi: true, col: color.NRGBA{0x2F, 0x6F, 0xE4, 255}, details: true,
		day: time.Date(2026, 1, 15, 0, 0, 0, 0, time.Local), notes: "Several lines\nof text.",
		tags: []string{"red", "green", "blue", "white", "black"}, docs: []string{"One", "Two", "Three"}}
}

var cities = []string{"Amsterdam", "Berlin", "Lisbon", "London", "Madrid", "Oslo", "Paris", "Prague", "Rome", "Vienna"}

func (a *app) controls(u *ui.Ctx) {
	m := &a.more
	u.Weight(1).Scroll("controls", func() {
		u.Grid(2, []float64{0, 1}, func() {
			u.Label("Switch:")
			u.Switch("Wi-Fi", &m.wifi)
			u.Label("Buttons:")
			u.Wrap(func() {
				if u.Primary().Icon(ui.IconSave).Button("Save") {
					u.Toast("Saved")
				}
				if u.Icon(ui.IconTrash).Button("Delete") {
					u.Toast("Deleted")
				}
				if u.ToggleButton("Pressed", m.busy) {
					m.busy = !m.busy
				}
				u.Link("A link")
			})
			u.Label("Icons:")
			u.Row(func() {
				if u.IconToggle(ui.IconPen, "Pen", m.bold) {
					m.bold = !m.bold
				}
				if u.IconToggle(ui.IconStar, "Star", m.italic) {
					m.italic = !m.italic
				}
				u.Color(color.NRGBA{0xE4, 0x6F, 0x2F, 255}).IconLabel(ui.IconBell)
				u.Color(color.NRGBA{0xE4, 0x6F, 0x2F, 255}).Label("in a colour")
			})
			u.Label("Segments:")
			u.Segments("view", &m.view, []string{"Day", "Week", "Month"})
			u.Label("Password:")
			u.Placeholder("At least 8 letters").Password("secret", &m.secret)
			u.Label("Suggestions:")
			u.Placeholder("A city").Suggest("city", &m.city, cities)
			u.Label("Several lines:")
			u.Size(0, 70).TextArea("notes", &m.notes)
			u.Label("Colour:")
			u.ColorButton("col", &m.col)
			u.Label("Date:")
			u.DateButton("day", &m.day)
			u.Label("Busy:")
			u.Row(func() {
				if m.busy {
					u.Spinner()
					u.Weight(1).Progress(-1)
				} else {
					u.Label("The button Pressed shows it")
				}
			})
		})
	})
}

func (a *app) layout(u *ui.Ctx) {
	m := &a.more
	if changed, closed := u.TabBar("docs", &m.tab, m.docs); closed >= 0 {
		m.docs = append(m.docs[:closed:closed], m.docs[closed+1:]...)
		m.tab = max(0, min(m.tab, len(m.docs)-1))
	} else if changed {
		u.Toast("Opened " + m.docs[m.tab])
	}
	u.Foldout("Details", &m.details, func() {
		u.Text("What is inside is recorded only while it is open.")
	})
	u.Group("Drag a colour to the box, or between the colours to sort them", func() {
		u.Wrap(func() {
			for i, t := range m.tags {
				u.ID(i, func() {
					u.Button(t)
					u.DragSource(i, t)
					if p, ok := u.DropTarget(); ok {
						from := p.(int)
						m.tags[from], m.tags[i] = m.tags[i], m.tags[from]
					}
				})
			}
		})
		u.Size(0, 60).Group("", func() { u.Labelf("The box: %v", m.bin) })
		if p, ok := u.DropTarget(); ok {
			from := p.(int)
			m.bin = append(m.bin, m.tags[from])
			m.tags = append(m.tags[:from:from], m.tags[from+1:]...)
		}
	})
	u.Row(func() {
		if u.Button("A popover") {
			m.pop = !m.pop
		}
		u.Popover("pop", &m.pop, func() {
			u.Label("Any widgets can be here")
			u.Switch("Wi-Fi", &m.wifi)
		})
		u.Label(fmt.Sprintf("Wi-Fi is %v", m.wifi))
	})
	u.Spacer()
}
