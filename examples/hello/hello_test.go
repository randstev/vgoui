package hello

import (
	"testing"

	"github.com/randstev/vgoui/ui"
)

func TestHello(t *testing.T) {
	tt := ui.NewTester(ui.Options{Width: 320, Height: 160}, New())
	defer tt.Close()
	tt.Click("name")
	tt.Type("Ann")
	tt.Click("Greet")
	if !tt.Has("Hello, Ann!") {
		t.Fatal(tt.Dump())
	}
}
