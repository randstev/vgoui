package data

import (
	"os"
	"strings"
	"testing"

	"github.com/randstev/vgoui/ui"
)

func open(t *testing.T) (*app, *ui.Tester) {
	a := newApp()
	tt := ui.NewTester(ui.Options{Width: 1100, Height: 720}, a.view)
	t.Cleanup(tt.Close)
	return a, tt
}

func shot(t *testing.T, tt *ui.Tester, name string) {
	if dir := os.Getenv("SHOTS"); dir != "" {
		tt.SavePNG(dir + "/" + name + ".png")
	}
}

func TestDashboard(t *testing.T) {
	a, tt := open(t)
	if !tt.Has("Revenue by region") && !tt.Has("sales") {
		t.Fatal("no charts\n", tt.Dump())
	}
	shot(t, tt, "data-sales")
	tt.Click("Orders")
	if a.grid.Shown() != 2000 {
		t.Fatal(a.grid.Shown())
	}
	tt.Click("search")
	tt.Type("Tea North")
	if n := a.grid.Shown(); n == 0 || n > 400 {
		t.Fatal("search", n)
	}
	for _, r := range a.grid.ShownRows() {
		if o := a.orders[r]; o.product != "Tea" && !strings.Contains(o.customer+o.status, "Tea") || o.region != "North" && o.product != "North" {
			t.Fatalf("%+v", o)
		}
	}
	tt.Click("Group by region")
	shot(t, tt, "data-orders")
	a.grid.Search = ""
	tt.Click("Projects")
	if !tt.Has("Website") || !tt.Has("Design") {
		t.Fatal("no tree\n", tt.Dump())
	}
	tt.Click("Expand all")
	shot(t, tt, "data-projects")
	// the themes and the densities
	for k := range a.themes {
		a.theme = k
		a.density = k % 4
		tt.Ctx.Wake()
		tt.Settle()
	}
	shot(t, tt, "data-theme")
	if tt.Ctx.Theme().Dark != a.themes[len(a.themes)-1].Theme.Dark {
		t.Fatal("the theme")
	}
}
