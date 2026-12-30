package ui

import "testing"

// All of a 4K window drawn anew, at 150%: a resize, a change of the theme
func BenchmarkFull4K(b *testing.B) {
	on := false
	var rows [40]string
	tt := NewTester(Options{Width: 2560, Height: 1440}, func(u *Ctx) {
		u.Grid(6, []float64{1, 1, 1, 1, 1, 1}, func() {
			for i := range rows {
				u.ID(i, func() {
					u.Label("A label of some length")
					u.TextBox("box", &rows[i])
					u.Button("A button")
					u.Checkbox("A check box", &on)
					u.Label("Another label")
					u.Progress(0.4)
				})
			}
		})
	})
	defer tt.Close()
	tt.w.MoveToScreen(1.5)
	tt.Render()
	for b.Loop() {
		tt.Ctx.themeChange = true
		tt.w.Paint()
	}
}
