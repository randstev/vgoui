package chat

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/ui"
)

// A history of 100 000 messages stays quick: the feed records only the
// messages in sight, keeps its place as more come and as the user scrolls
func TestLongHistory(t *testing.T) {
	a, tt := tester(t, 1100, 760)
	tt.Click("Clara Diaz")
	c := a.cur
	texts := []string{"Lunch?", "See you at **noon**", "The report is at https://go.dev/doc", "ok",
		"I pushed a fix: the table now keeps its scroll place when rows are added above. Could you try it on Windows and Linux?"}
	var msgs []message
	start := at.Add(-100_000 * time.Minute)
	for k := range 100_000 {
		msgs = append(msgs, message{id: a.id(), from: k % 2 * 5, at: start.Add(time.Duration(k) * time.Minute),
			text: fmt.Sprintf("%d: %s", k, texts[k%len(texts)]), read: true})
	}
	c.msgs = append(msgs, c.msgs...)
	c.feed.ToEnd()
	tt.Ctx.Wake()
	tt.Settle()
	if !c.feed.AtEnd() {
		t.Fatal("not at the end")
	}
	tt.Move(700, 400)
	runs0 := tt.Ctx.Stats().Runs
	t0 := time.Now()
	const n = 60
	for k := range n {
		switch k % 3 {
		case 0:
			tt.Wheel(4)
		case 1:
			tt.Wheel(-2)
		default:
			a.arrive(c, message{id: a.id(), from: 5, at: at, text: "more"})
			tt.Ctx.Wake()
			tt.Settle()
		}
		tt.Render()
	}
	per := time.Since(t0) / n
	st := tt.Ctx.Stats()
	t.Logf("%v an event with its picture, %d runs of view; the last: view %v, layout %v, %d nodes",
		per, st.Runs-runs0, st.View, st.Layout, st.Nodes)
	if st.Nodes > 2000 {
		t.Fatalf("%d nodes: the whole history recorded", st.Nodes)
	}
	if per > 100*time.Millisecond {
		t.Fatalf("%v an event", per)
	}
	// to a message far up, by the search
	tt.Key(ui.KeyF, ui.Mods{Ctrl: true})
	tt.Type("12345: ")
	tt.Key(ui.KeyEnter, ui.Mods{})
	found := false
	for _, l := range strings.Split(tt.Dump(), "\n") {
		if strings.Contains(l, `rich-text "12345: `) {
			found = true
		}
	}
	if !found || a.flash == 0 {
		t.Fatalf("the message found is not shown (flash %d)", a.flash)
	}
	shot(t, tt, "long-history")
}
