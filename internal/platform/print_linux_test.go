package platform

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestPrintPDF(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "a.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := headless.Load()
	headless.Store(true) // any thread is the UI thread
	defer headless.Store(old)
	var sizes [][2]int
	req := PrintRequest{Title: "Ж", MaxDPI: 72,
		PageCount: func(w, h int, dpi float64) int { return 3 },
		Render: func(page, w, h int, dpi float64) *image.RGBA {
			sizes = append(sizes, [2]int{w, h})
			if page == 1 {
				return nil // left out
			}
			img := image.NewRGBA(image.Rect(0, 0, w, h))
			img.SetRGBA(1, 1, color.RGBA{1, 2, 3, 255})
			return img
		}}
	if err := printPDF(f, req, printPaper{w: 254, h: 127, left: 25.4, top: 12.7, right: 25.4, bottom: 12.7}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(f.Name())
	if len(sizes) != 3 || sizes[0] != [2]int{576, 288} {
		t.Fatal(sizes)
	}
	s := string(data)
	for _, want := range []string{"%PDF-1.4", "/Count 2/", "/MediaBox[0 0 720.00 360.00]", "q 576.000 0 0 288.000 72.000 36.000 cm", "/Title<feff0416>", "%%EOF"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q", want)
		}
	}
	// the objects are where the table says
	m := regexp.MustCompile(`startxref\n(\d+)\n`).FindStringSubmatch(s)
	at, _ := strconv.Atoi(m[1])
	lines := strings.Split(s[at:], "\n")
	if lines[0] != "xref" {
		t.Fatal(lines[0])
	}
	n := 0
	for k, line := range lines[3:] {
		if !strings.HasSuffix(line, " n ") {
			break
		}
		off, _ := strconv.Atoi(line[:10])
		if want := strconv.Itoa(k+1) + " 0 obj\n"; !bytes.HasPrefix(data[off:], []byte(want)) {
			t.Errorf("the object %d is not at %d", k+1, off)
		}
		n++
	}
	if n != 3+2*4 {
		t.Error(n, "objects")
	}
}

func TestPrintPaper(t *testing.T) {
	v := func(x any) dbus.Variant { return dbus.MakeVariant(x) }
	if p := printPaperOf(nil); p.w != 210 || p.h != 297 || p.left != 6.35 {
		t.Error(p)
	}
	p := printPaperOf(map[string]dbus.Variant{"Width": v(100.0), "Height": v(200.0), "MarginTop": v(0.0), "MarginLeft": v(3.0), "Orientation": v("landscape")})
	if p.w != 200 || p.h != 100 || p.top != 0 || p.left != 3 {
		t.Error(p)
	}
	p = printPaperOf(map[string]dbus.Variant{"Width": v(100.0), "MarginLeft": v(90.0), "Height": v("?")})
	if p.w != 100 || p.h != 297 || p.left != 6.35 {
		t.Error(p)
	}
}
