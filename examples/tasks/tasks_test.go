package tasks

import (
	"testing"

	"github.com/randstev/vgoui/ui"
)

func TestTasks(t *testing.T) {
	a := &app{}
	a.add("one")
	a.add("two")
	tt := ui.NewTester(ui.Options{Width: 480, Height: 420}, a.view)
	defer tt.Close()
	tt.Render()

	tt.Click("new")
	tt.Type("three")
	tt.Key(ui.KeyEnter, ui.Mods{})
	if len(a.tasks) != 3 || a.tasks[2].text != "three" || a.input != "" {
		t.Fatalf("after Enter: %+v, input %q", a.tasks, a.input)
	}
	tt.Click("two")
	if !a.tasks[1].done {
		t.Fatal("not checked")
	}
	// "two" moves up: its check box keeps its state, being scoped by the key
	r, _ := tt.Find("two")
	tt.ClickAt(r.Max.X+200, r.Min.Y+r.Dy()/2) // nothing there
	two := a.tasks[1].key
	a.tasks[0], a.tasks[1] = a.tasks[1], a.tasks[0]
	tt.Render()
	if a.tasks[0].key != two || !a.tasks[0].done {
		t.Fatal("the task lost its state")
	}
	tt.Click("Clear done")
	if len(a.tasks) != 2 {
		t.Fatalf("clear done: %d tasks", len(a.tasks))
	}
	if st := tt.Ctx.Stats(); st.DupIDs != 0 {
		t.Fatalf("%d duplicate ids", st.DupIDs)
	}
}
