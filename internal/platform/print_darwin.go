package platform

import (
	"fmt"
	"os"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Printing on macOS: the panel of the system tells the printer and the
// paper, the library makes a PDF of pictures of the pages, and PDFKit
// prints it (or saves it, as the panel was asked).

// HasPrintDialog reports whether the system has a print dialog of its own
func HasPrintDialog() bool { return true }

// PrintWithDialog shows the print panel and prints the document as the user
// chose there
func PrintWithDialog(owner Window, req PrintRequest) error {
	if IsHeadless() {
		return ErrNoPrinting
	}
	var err error
	RunOnUIThread(func() {
		withAutoreleasePool(func() { err = printWithPanel(req) })
	})
	return err
}

var (
	selSharedPrintInfo  = objc.RegisterName("sharedPrintInfo")
	selCopy             = objc.RegisterName("copy")
	selPrintPanel       = objc.RegisterName("printPanel")
	selSetPrintOptions  = objc.RegisterName("setOptions:")
	selRunWithPrintInfo = objc.RegisterName("runModalWithPrintInfo:")
)

func printWithPanel(req PrintRequest) error {
	info := objc.ID(objc.GetClass("NSPrintInfo")).Send(selSharedPrintInfo).Send(selCopy)
	defer info.Send(selRelease)
	panel := objc.ID(objc.GetClass("NSPrintPanel")).Send(selPrintPanel)
	const copies, pageRange, paperSize, orientation = 1 << 0, 1 << 1, 1 << 2, 1 << 3
	panel.Send(selSetPrintOptions, uint(copies|pageRange|paperSize|orientation))
	ok := objc.Send[int](panel, selRunWithPrintInfo, info) == nsModalResponseOK
	wakeEventLoop() // see runPanel
	if !ok {
		return ErrPrintCanceled
	}
	return printByInfo(info, req)
}

var (
	pdfKitOnce sync.Once
	pdfKitErr  error
)

// printByInfo prints the document as an NSPrintInfo tells
func printByInfo(info objc.ID, req PrintRequest) error {
	pdfKitOnce.Do(func() {
		_, pdfKitErr = purego.Dlopen("/System/Library/Frameworks/PDFKit.framework/PDFKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	})
	if pdfKitErr != nil {
		return fmt.Errorf("%w: %v", ErrNoPrinting, pdfKitErr)
	}
	f, err := os.CreateTemp("", "vgoui-*.pdf")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := printPDF(f, req, printPaperOfInfo(info)); err != nil {
		return err
	}

	url := objc.ID(clsNSURL).Send(selFileURLWithPath, goStringToNS(f.Name()))
	doc := objc.ID(objc.GetClass("PDFDocument")).Send(selAlloc).Send(objc.RegisterName("initWithURL:"), url)
	if doc == 0 {
		return fmt.Errorf("%w: the pages were not read", ErrNoPrinting)
	}
	defer doc.Send(selRelease)
	// the pages are of the paper's size: not scaled, not turned
	const scaleNone = 0
	op := doc.Send(objc.RegisterName("printOperationForPrintInfo:scalingMode:autoRotate:"), info, scaleNone, false)
	if op == 0 {
		return ErrNoPrinting
	}
	op.Send(objc.RegisterName("setShowsPrintPanel:"), false)
	if req.Title != "" {
		op.Send(objc.RegisterName("setJobTitle:"), goStringToNS(req.Title))
	}
	if !objc.Send[bool](op, objc.RegisterName("runOperation")) {
		return fmt.Errorf("platform: the document was not printed")
	}
	return nil
}

// printPaperOfInfo is the paper of an NSPrintInfo, which has it in points
func printPaperOfInfo(info objc.ID) printPaper {
	size := objc.Send[nsSize](info, objc.RegisterName("paperSize"))
	area := objc.Send[nsRect](info, objc.RegisterName("imageablePageBounds")) // y from the bottom
	const mm = 25.4 / 72
	p := printPaper{w: size.Width * mm, h: size.Height * mm,
		left: area.Origin.X * mm, bottom: area.Origin.Y * mm,
		right: (size.Width - area.Origin.X - area.Size.Width) * mm,
		top:   (size.Height - area.Origin.Y - area.Size.Height) * mm}
	if p.w < 20 || p.h < 20 {
		p.w, p.h = 210, 297
	}
	// no closer to the edge than elsewhere: a panel that only saves has no margins
	const margin = 6.35
	for _, m := range []*float64{&p.left, &p.right, &p.top, &p.bottom} {
		*m = max(*m, margin)
	}
	if p.left+p.right > p.w*0.8 || p.top+p.bottom > p.h*0.8 {
		p.left, p.right, p.top, p.bottom = margin, margin, margin, margin
	}
	return p
}
