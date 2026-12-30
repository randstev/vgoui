// Package tasks is a to-do list: rows come and go, so each row's ids are
// scoped by the task's stable key, not by its position.
//
//	go run . tasks
package tasks

import (
	"fmt"

	"github.com/randstev/vgoui/ui"
)

type task struct {
	key  int // stable: the ids of the row's widgets follow the task when rows move
	text string
	done bool
}

type app struct {
	tasks   []task
	nextKey int
	input   string
	filter  int // 0 all, 1 active, 2 done
}

var filters = []string{"All", "Active", "Done"}

// New returns the view of one window with its own list
func New() func(u *ui.Ctx) {
	a := &app{}
	for _, s := range []string{"Write the layout", "Add menus", "Try it on Linux"} {
		a.add(s)
	}
	return a.view
}

func (a *app) add(s string) {
	a.tasks = append(a.tasks, task{key: a.nextKey, text: s})
	a.nextKey++
}

func (a *app) view(u *ui.Ctx) {
	u.Row(func() {
		u.Weight(1).TextBox("new", &a.input)
		add := u.Button("Add")
		if (add || u.Shortcut(ui.KeyEnter, ui.Mods{})) && a.input != "" {
			a.add(a.input)
			a.input = ""
		}
	})
	u.Row(func() {
		for i, f := range filters {
			u.Radio(f, &a.filter, i)
		}
		u.Spacer()
		left := 0
		for _, t := range a.tasks {
			if !t.done {
				left++
			}
		}
		u.Labelf("%d left", left)
	})
	u.Separator()
	remove := -1
	moveUp := -1
	u.Scroll("tasks", func() {
		for i := range a.tasks {
			t := &a.tasks[i]
			if a.filter == 1 && t.done || a.filter == 2 && !t.done {
				continue
			}
			u.PushID(t.key)
			u.Row(func() {
				u.Checkbox(t.text+"##done", &t.done)
				u.Spacer()
				if i > 0 && u.Button("Up") {
					moveUp = i
				}
				if u.Button("Delete") {
					remove = i
				}
			})
			u.PopID()
		}
		if len(a.tasks) == 0 {
			u.Label("Nothing to do.")
		}
	})
	if moveUp > 0 {
		a.tasks[moveUp-1], a.tasks[moveUp] = a.tasks[moveUp], a.tasks[moveUp-1]
	}
	if remove >= 0 {
		a.tasks = append(a.tasks[:remove], a.tasks[remove+1:]...)
	}
	u.Separator()
	u.Row(func() {
		if u.Button("Clear done") {
			kept := a.tasks[:0]
			for _, t := range a.tasks {
				if !t.done {
					kept = append(kept, t)
				}
			}
			a.tasks = kept
		}
		u.Spacer()
		u.Label(fmt.Sprintf("%d tasks", len(a.tasks)))
	})
}
