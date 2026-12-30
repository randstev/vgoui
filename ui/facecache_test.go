package ui

import "testing"

// The faces of sizes that change all the time are not kept for ever
func TestFacesBounded(t *testing.T) {
	f := &fonts{faces: map[faceKey]*richFace{}, widths: map[widthKey]float64{}}
	for i := range 2000 {
		f.width("Zoom", 0, 8+float64(i)/4)
	}
	if len(f.faces) > maxFaces {
		t.Error(len(f.faces), "faces kept")
	}
}
