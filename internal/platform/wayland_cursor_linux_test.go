//go:build linux

package platform

import (
	"image/color"
	"testing"
)

// Every cursor the library asks for is drawn: black, edged white, of the
// size of the scale, its hot spot in it
func TestDrawWlCursor(t *testing.T) {
	shapes := []uint32{1, 0xFFFF}
	for _, s := range wlCursorShapes {
		shapes = append(shapes, s)
	}
	for _, s := range wlEdgeCursors {
		shapes = append(shapes, s)
	}
	for _, scale := range []int{1, 2, 3} {
		for _, shape := range shapes {
			img, hx, hy := drawWlCursor(shape, scale)
			if size := wlCursorSize * scale; img.Rect.Dx() != size || img.Rect.Dy() != size {
				t.Fatalf("shape %d at %d: %v", shape, scale, img.Rect)
			}
			if hx < 0 || hy < 0 || hx >= wlCursorSize || hy >= wlCursorSize {
				t.Errorf("shape %d: hot spot %d,%d", shape, hx, hy)
			}
			var black, white int
			for i := 0; i < len(img.Pix); i += 4 {
				switch c := (color.RGBA{img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]}); {
				case c.R > c.A:
					t.Fatalf("shape %d: not premultiplied %v", shape, c)
				case c.A > 200 && c.R < 60:
					black++
				case c.A > 200 && c.R > 200:
					white++
				}
			}
			if black < 10*scale*scale || white < 10*scale*scale {
				t.Errorf("shape %d at %d: %d black, %d white pixels", shape, scale, black, white)
			}
			// Nothing touches the border: the edge has room
			for x := range img.Rect.Dx() {
				if img.RGBAAt(x, 0).A != 0 || img.RGBAAt(0, x).A != 0 {
					t.Errorf("shape %d at %d: drawn on the border", shape, scale)
					break
				}
			}
		}
	}
	if wlCursorScale(1) != 1 || wlCursorScale(1.25) != 2 || wlCursorScale(2) != 2 || wlCursorScale(0) != 1 {
		t.Error("cursor scales")
	}
}
