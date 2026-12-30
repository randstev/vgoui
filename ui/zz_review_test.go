// Regression tests of a review: each was a bug, fixed since (the
// comments tell what it was)

package ui

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// Tests of the review of 2026-12-12: each shows a bug found; they fail
// until it is fixed.

func allocDuring(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// layout.go wrap: a word wider than the line is cut by measuring every
// prefix from the longest down, for every line: cubic. A 4000-letter word
// (a URL, a hash, base64 in an error Message) takes seconds a pass; 8000
// took 85 s.
func TestReviewWrapLongWordCubic(t *testing.T) {
	word := strings.Repeat("abcdefghij", 400)
	st := time.Now()
	tt := NewTester(Options{Width: 200, Height: 200}, func(u *Ctx) { u.Text(word) })
	tt.Close()
	if d := time.Since(st); d > time.Second {
		t.Errorf("a paragraph of one word of 4000 letters: %v", d)
	}
}

// fonts.go key: int(px*4+0.5) of FontSize(+Inf) is MaxInt64 on arm64 (MinInt64,
// so 4, on amd64): a face of that size, and the rasterizer panics
func TestReviewFontSizeInf(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panic: %v", r)
		}
	}()
	tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) { u.FontSize(math.Inf(1)).Label("a") })
	defer tt.Close()
	tt.Render()
}

// goface.go maskOf: a letter's mask is made whole, whatever the clip: the
// memory grows as the square of FontSize (12000: 84 MB for one "W" in a
// window of 300x200; 1e5: some 6 GB)
func TestReviewFontSizeHugeAlloc(t *testing.T) {
	n := allocDuring(func() {
		tt := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) { u.FontSize(12000).Label("W") })
		tt.Render()
		tt.Close()
	})
	if n > 32<<20 {
		t.Errorf("one letter in a small window: %d MB", n>>20)
	}
}

// On a Mac the system's bar keeps the menus of a closed window: nothing
// takes them away when their window closes, and the other window, without
// a MenuBar, never sets the bar again
func TestReviewNativeBarOfClosedWindow(t *testing.T) {
	var bar []*platform.NativeMenu
	nativeMenus, setNativeBar = true, func(_ string, m []*platform.NativeMenu) bool { bar = m; return true }
	defer func() { nativeMenus, setNativeBar = false, platform.SetNativeMenuBar }()
	a := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) {
		u.MenuBar(func() { u.Menu("&File", func() { u.MenuItem("&Quit", "") }) })
	})
	b := NewTester(Options{Width: 300, Height: 200}, func(u *Ctx) { u.Label("other") })
	defer b.Close()
	a.Close()
	b.ClickAt(5, 5)
	b.Settle()
	if len(bar) != 0 {
		t.Errorf("the bar still shows the closed window's menus: %q (owner closed: %v)", bar[0].Title, nativeOwner == a.Ctx)
	}
}

// valImage is an image.Image by value, with a slice in it: not comparable
type valImage struct{ pix []uint8 }

func (valImage) ColorModel() color.Model { return color.RGBAModel }
func (valImage) Bounds() image.Rectangle { return image.Rect(0, 0, 4, 4) }
func (valImage) At(x, y int) color.Color { return color.RGBA{255, 0, 0, 255} }

// The window keeps its images in a map by the image.Image itself: one of a
// type that cannot be compared (a struct with a slice, by value) panics
// The window keeps its images in a map by the image.Image itself: one of a
// type that cannot be compared (a struct with a slice, by value) panics
func TestReviewUnhashableImage(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panic: %v", r)
		}
	}()
	img := valImage{make([]uint8, 64)}
	tt := NewTester(Options{Width: 100, Height: 100}, func(u *Ctx) {
		u.Size(20, 20).Image(img)
	})
	defer tt.Close()
	tt.Render()
}
