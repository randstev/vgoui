package ui

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

// The system's text drawn in strips, as a damaged part of a window is,
// is the text drawn at once
func TestNativeTextInParts(t *testing.T) {
	f := &fonts{native: true, faces: map[faceKey]*richFace{}, widths: map[widthKey]float64{}}
	for _, style := range []FontStyle{Regular, Bold, Italic, Mono, Bold | Italic} {
		for _, px := range []float64{11, 14, 21} {
			fc, ok := f.face(style, px).plainFace.(*nativeFace)
			if !ok {
				t.Skip("no system's text here")
			}
			const s = "fjÀ Wy, привет é 世界 (f)"
			if w := fc.advance(s); w < 50 {
				t.Fatalf("width %v", w)
			}
			if p := fc.positions(s, nil); len(p) != len([]rune(s))+1 || p[0] != 0 {
				t.Fatalf("%d positions of %d runes", len(p), len([]rune(s)))
			}
			col := color.NRGBA{20, 30, 40, 255}
			whole, parts := whiteCanvas(400, 60), whiteCanvas(400, 60)
			fc.draw(whole.img, s, col, 10, 10, whole.img.Rect)
			for x := 0; x < 400; x += 13 {
				for y := 0; y < 60; y += 17 {
					fc.draw(parts.img, s, col, 10, 10, image.Rect(x, y, x+13, y+17))
				}
			}
			if ink(whole.img) < 50 {
				t.Fatal("nothing drawn")
			}
			bad := image.Rectangle{}
			for y := range 60 {
				for x := range 400 {
					if whole.img.RGBAAt(x, y) != parts.img.RGBAAt(x, y) {
						bad = bad.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			if !bad.Empty() {
				t.Errorf("style %d size %v: differs in %v", style, px, bad)
			}
		}
	}
}

// A text on one color is kept and copied; it must be as one drawn anew
func TestNativeTextKept(t *testing.T) {
	f := &fonts{native: true, faces: map[faceKey]*richFace{}, widths: map[widthKey]float64{}}
	fc, ok := f.face(Regular, 14).plainFace.(*nativeFace)
	if !ok {
		t.Skip("no system's text here")
	}
	for _, col := range []color.NRGBA{{20, 30, 40, 255}, {200, 30, 40, 128}} {
		anew, kept, again := whiteCanvas(200, 40), whiteCanvas(200, 40), whiteCanvas(200, 40)
		anew.img.Pix[anew.img.PixOffset(11, 12)+1] = 254 // not of one color: under the text
		for _, cv := range []*canvas{anew, kept, again} {
			fc.draw(cv.img, "Kept text", col, 12, 10, cv.img.Rect)
		}
		for y := range 40 {
			for x := range 200 {
				a, k, g := anew.img.RGBAAt(x, y), kept.img.RGBAAt(x, y), again.img.RGBAAt(x, y)
				if k != g || a != k && !(x == 11 && y == 12) {
					t.Fatalf("at %d,%d: %v anew, %v kept, %v again", x, y, a, k, g)
				}
			}
		}
	}
}

func BenchmarkNativeText(b *testing.B) {
	f := &fonts{native: true, faces: map[faceKey]*richFace{}, widths: map[widthKey]float64{}}
	fc := f.face(Regular, 14)
	cv := whiteCanvas(800, 40)
	for b.Loop() {
		cv.fill(color.NRGBA{240, 240, 240, 255})
		fc.draw(cv.img, "The quick brown fox jumps over the lazy dog", color.NRGBA{0, 0, 0, 255}, 10, 10, cv.img.Rect)
	}
}

// Emoji are drawn in colour, on what is under them and in parts
func TestNativeEmoji(t *testing.T) {
	f := &fonts{native: true, faces: map[faceKey]*richFace{}, widths: map[widthKey]float64{}}
	fc := f.face(Regular, 28)
	if !fc.emoji {
		t.Skip("no emoji in colour here")
	}
	const s = "a 👍 שלום 👨‍👩‍👧"
	whole, parts := whiteCanvas(300, 60), whiteCanvas(300, 60)
	fc.draw(whole.img, s, color.NRGBA{0, 0, 0, 255}, 10, 10, whole.img.Rect)
	for x := 0; x < 300; x += 13 {
		fc.draw(parts.img, s, color.NRGBA{0, 0, 0, 255}, 10, 10, image.Rect(x, 0, x+13, 60))
	}
	if !bytes.Equal(whole.img.Pix, parts.img.Pix) {
		t.Fatal("the parts are not the whole")
	}
	yellow := 0
	for i := 0; i < len(whole.img.Pix); i += 4 {
		if p := whole.img.Pix[i:]; p[0] > 200 && p[1] > 140 && p[2] < 100 {
			yellow++
		}
	}
	if yellow < 100 {
		t.Fatalf("%d yellow pixels", yellow)
	}
	// a family is one picture as wide as a thumb
	if a, b := fc.advance("👍"), fc.advance("👨‍👩‍👧"); a < 20 || b > a*1.5 {
		t.Fatalf("%v and %v wide", a, b)
	}
}
