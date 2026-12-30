package platform

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sync/atomic"

	"github.com/godbus/dbus/v5"
)

// Printing on Linux: the desktop portal shows the dialog of the desktop,
// tells the paper the user chose and takes a PDF, which the library makes
// of pictures of the pages.

// HasPrintDialog reports whether the system has a print dialog of its own
func HasPrintDialog() bool { return true }

// PrintWithDialog shows the print dialog of the desktop and prints the
// document on the printer the user chose
func PrintWithDialog(owner Window, req PrintRequest) error {
	if IsHeadless() {
		return ErrNoPrinting
	}
	parent := portalParent(owner)
	if p, ok := owner.(*nativeWindow); ok && p != nil { // no input meanwhile, as of withHelper
		atomic.AddInt32(&p.platform.modalChildCount, 1)
		defer atomic.AddInt32(&p.platform.modalChildCount, -1)
	}
	return serving(func() error { return printByPortal(parent, req) })
}

// printByPortal is not on the UI thread
func printByPortal(parent string, req PrintRequest) error {
	results, err := portalRequest("Print.PreparePrint", func(options map[string]dbus.Variant) []any {
		none := map[string]dbus.Variant{}
		return []any{parent, req.Title, none, none, options}
	})
	if err != nil {
		return printError(err)
	}
	setup, _ := results["page-setup"].Value().(map[string]dbus.Variant)
	paper := printPaperOf(setup)
	token, _ := results["token"].Value().(uint32)

	f, err := os.CreateTemp("", "vgoui-*.pdf")
	if err != nil {
		return err
	}
	defer f.Close()
	os.Remove(f.Name()) // the portal has it open
	if err := printPDF(f, req, paper); err != nil {
		return err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	_, err = portalRequest("Print.Print", func(options map[string]dbus.Variant) []any {
		options["token"] = dbus.MakeVariant(token)
		return []any{parent, req.Title, dbus.UnixFD(f.Fd()), options}
	})
	return printError(err)
}

func printError(err error) error {
	switch {
	case errors.Is(err, errPortalCancelled):
		return ErrPrintCanceled
	case errors.Is(err, errNoPortal):
		return fmt.Errorf("%w: %v", ErrNoPrinting, err)
	}
	return err
}

// printPaperOf is the paper of a page-setup of the portal
func printPaperOf(setup map[string]dbus.Variant) printPaper {
	mm := func(name string, other float64) float64 {
		v, ok := setup[name].Value().(float64)
		if !ok || math.IsNaN(v) || v < 0 || v > 5000 {
			return other
		}
		return v
	}
	const margin = 6.35 // 1/4 inch
	p := printPaper{mm("Width", 210), mm("Height", 297), mm("MarginLeft", margin), mm("MarginTop", margin),
		mm("MarginRight", margin), mm("MarginBottom", margin)}
	if p.w < 20 || p.h < 20 {
		p.w, p.h = 210, 297
	}
	// The sizes are of the paper standing, the margins of the page as it is read
	if o, _ := setup["Orientation"].Value().(string); o == "landscape" || o == "reverse_landscape" {
		p.w, p.h = p.h, p.w
	}
	if p.left+p.right > p.w*0.8 || p.top+p.bottom > p.h*0.8 {
		p.left, p.right, p.top, p.bottom = margin, margin, margin, margin
	}
	return p
}
