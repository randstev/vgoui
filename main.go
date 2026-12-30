package main

import (
	"fmt"
	"os"

	"github.com/randstev/vgoui/examples"
	"github.com/randstev/vgoui/ui"
)

// Without arguments: the launcher of the examples. With the name of one
// (go run . showcase): only that example. With -shot file.png name: a
// picture of it, saved without a window.
//
// For debugging, by the environment:
//
//	VGOUI_DEBUG_IDS=1  print the labels of widgets with duplicate ids
//	VGOUI_SCALE=1.5    the scale of the screen on Linux, by hand
//	VGOUI_TEXT=system  the system's interface font (Segoe UI) for the text
//	VGOUI_TEXT=go      text drawn by Go, not by the system
func main() {
	switch os.Getenv("VGOUI_TEXT") {
	case "system":
		ui.SystemFont = true
	case "go":
		ui.NativeText = false
	}
	if len(os.Args) < 2 {
		examples.Thumbnails = true // the cards show pictures made by -shot
		examples.Run()
		return
	}
	if os.Args[1] == "-thumb" && len(os.Args) >= 4 { // a picture for the gallery
		if err := examples.SaveThumbnail(os.Args[2], os.Args[3], len(os.Args) > 4 && os.Args[4] == "-dark"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	name, shot := os.Args[1], ""
	if name == "-shot" && len(os.Args) == 4 {
		shot, name = os.Args[2], os.Args[3]
	}
	app := examples.Find(name)
	if app == nil {
		fmt.Fprintf(os.Stderr, "unknown example %q; available:\n", name)
		for _, a := range examples.Apps {
			fmt.Fprintf(os.Stderr, "  %-10s %s\n", a.Name, a.Description)
		}
		os.Exit(2)
	}
	if shot != "" {
		if err := examples.Shot(app, shot); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	examples.RunApp(app)
}
