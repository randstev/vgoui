package platform

import (
	"bufio"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"image"
	"io"
	"unicode/utf16"
)

// pdfPage is a page of a PDF: a picture on paper, in points (1/72 inch)
// from the corner at the left top
type pdfPage struct {
	paperW, paperH float64
	x, y, w, h     float64
	img            *image.RGBA // opaque
}

// pdfWriter writes a PDF of pictures, a page after another
type pdfWriter struct {
	w       *bufio.Writer
	at      int64
	offsets []int64 // of the objects, from 1
	pages   []int
	err     error
}

const (
	pdfCatalog = 1
	pdfPages   = 2
	pdfInfo    = 3
)

func newPDF(w io.Writer) *pdfWriter {
	p := &pdfWriter{w: bufio.NewWriterSize(w, 1<<16), offsets: make([]int64, pdfInfo)}
	p.print("%%PDF-1.4\n%%\xE2\xE3\xCF\xD3\n")
	return p
}

func (p *pdfWriter) Write(b []byte) (int, error) {
	if p.err != nil {
		return 0, p.err
	}
	n, err := p.w.Write(b)
	p.at += int64(n)
	p.err = err
	return n, err
}

func (p *pdfWriter) print(format string, args ...any) { fmt.Fprintf(p, format, args...) }

// new is the number of one more object
func (p *pdfWriter) new() int {
	p.offsets = append(p.offsets, 0)
	return len(p.offsets)
}

// object begins an object
func (p *pdfWriter) object(n int) {
	p.offsets[n-1] = p.at
	p.print("%d 0 obj\n", n)
}

func (p *pdfWriter) add(pg pdfPage) {
	page, contents, picture, length := p.new(), p.new(), p.new(), p.new()
	p.pages = append(p.pages, page)
	p.object(page)
	p.print("<</Type/Page/Parent %d 0 R/MediaBox[0 0 %.2f %.2f]/Resources<</XObject<</P %d 0 R>>>>/Contents %d 0 R>>\nendobj\n",
		pdfPages, pg.paperW, pg.paperH, picture, contents)
	draw := fmt.Sprintf("q %.3f 0 0 %.3f %.3f %.3f cm /P Do Q", pg.w, pg.h, pg.x, pg.paperH-pg.y-pg.h)
	p.object(contents)
	p.print("<</Length %d>>\nstream\n%s\nendstream\nendobj\n", len(draw), draw)

	w, h := pg.img.Rect.Dx(), pg.img.Rect.Dy()
	p.object(picture)
	p.print("<</Type/XObject/Subtype/Image/Width %d/Height %d/ColorSpace/DeviceRGB/BitsPerComponent 8/Filter/FlateDecode/Length %d 0 R>>\nstream\n",
		w, h, length)
	from := p.at
	z, _ := zlib.NewWriterLevel(p, zlib.BestSpeed)
	row := make([]byte, w*3)
	for y := range h {
		src := pg.img.Pix[y*pg.img.Stride:]
		for x := range w {
			copy(row[x*3:x*3+3], src[x*4:])
		}
		if _, err := z.Write(row); err != nil {
			break
		}
	}
	z.Close()
	size := p.at - from
	p.print("\nendstream\nendobj\n")
	p.object(length)
	p.print("%d\nendobj\n", size)
}

// close ends the PDF
func (p *pdfWriter) close(title string) error {
	p.object(pdfCatalog)
	p.print("<</Type/Catalog/Pages %d 0 R>>\nendobj\n", pdfPages)
	p.object(pdfPages)
	p.print("<</Type/Pages/Count %d/Kids[", len(p.pages))
	for _, n := range p.pages {
		p.print("%d 0 R ", n)
	}
	p.print("]>>\nendobj\n")
	p.object(pdfInfo)
	b := []byte{0xFE, 0xFF} // UTF-16, the upper byte first
	for _, u := range utf16.Encode([]rune(title)) {
		b = append(b, byte(u>>8), byte(u))
	}
	p.print("<</Title<%s>/Producer(vgoui)>>\nendobj\n", hex.EncodeToString(b))
	xref := p.at
	p.print("xref\n0 %d\n0000000000 65535 f \n", len(p.offsets)+1)
	for _, at := range p.offsets {
		p.print("%010d 00000 n \n", at)
	}
	p.print("trailer\n<</Size %d/Root %d 0 R/Info %d 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(p.offsets)+1, pdfCatalog, pdfInfo, xref)
	if p.err != nil {
		return p.err
	}
	return p.w.Flush()
}
