package examples

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"

	"github.com/randstev/vgoui/ui"
)

// SHEET=file.png: all the pictures of the gallery on one sheet
func TestSheet(t *testing.T) {
	file := os.Getenv("SHEET")
	if file == "" {
		t.Skip()
	}
	const w, h, cols = 400, 250, 4
	sheet := image.NewRGBA(image.Rect(0, 0, cols*w, (len(Apps)+cols-1)/cols*h))
	for i := range Apps {
		img := ui.ScaleImage(Thumbnail(&Apps[i], os.Getenv("DARK") != ""), w-6, h-6, false)
		draw.Draw(sheet, img.Bounds().Add(image.Pt(i%cols*w+3, i/cols*h+3)), img, image.Point{}, draw.Src)
	}
	f, _ := os.Create(file)
	png.Encode(f, sheet)
	f.Close()
}
