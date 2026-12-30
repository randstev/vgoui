// Package hello is the smallest program: a text box, a button and a label.
//
//	go run . hello
package hello

import "github.com/randstev/vgoui/ui"

// New returns the view of one window with its own data
func New() func(u *ui.Ctx) {
	var name, greeting string
	return func(u *ui.Ctx) {
		u.Label("Name:")
		u.TextBox("name", &name)
		if u.Button("Greet") {
			greeting = "Hello, " + name + "!"
		}
		u.Label(greeting)
	}
}
