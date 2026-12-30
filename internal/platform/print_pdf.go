//go:build linux || darwin

package platform

import "os"

// printPaper is the paper, in mm
type printPaper struct{ w, h, left, top, right, bottom float64 }

// printPDF makes the document. The pages are drawn on the UI thread.
func printPDF(f *os.File, req PrintRequest, paper printPaper) error {
	const inch = 25.4
	dpi := req.MaxDPI
	if dpi <= 0 || dpi > 600 {
		dpi = 300
	}
	w := max(1, int((paper.w-paper.left-paper.right)/inch*dpi))
	h := max(1, int((paper.h-paper.top-paper.bottom)/inch*dpi))
	pt := func(mm float64) float64 { return mm / inch * 72 }
	count := 0
	RunOnUIThread(func() { count = req.PageCount(w, h, dpi) })
	pdf := newPDF(f)
	for page := range count {
		one := pdfPage{paperW: pt(paper.w), paperH: pt(paper.h), x: pt(paper.left), y: pt(paper.top),
			w: float64(w) / dpi * 72, h: float64(h) / dpi * 72}
		RunOnUIThread(func() { one.img = req.Render(page, w, h, dpi) })
		if one.img == nil || one.img.Rect.Empty() {
			continue
		}
		pdf.add(one)
	}
	return pdf.close(req.Title)
}
