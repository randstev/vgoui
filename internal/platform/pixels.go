//go:build linux || windows

package platform

import (
	"image"
	"runtime"
	"sync"
	"unsafe"
)

// A frame of at least convertParallelPixels is converted in bands by up to
// convertMaxBands goroutines: one core doesn't use all the memory bandwidth
// the conversion is bound by. More than 3-4 gain nothing.
const (
	convertParallelPixels = 512 * 512
	convertMaxBands       = 4
)

// copyRGBAToBGRA copies the pixels of img in r to the same place of dst,
// whose rows are dstStride pixels long, converting RGBA to BGRA: the pixels
// of an XImage and of a Windows DIB. It returns once all of it is copied.
func copyRGBAToBGRA(dst []uint32, dstStride int, img *image.RGBA, r image.Rectangle) {
	width, height := r.Dx(), r.Dy()
	if width <= 0 || height <= 0 {
		return
	}
	bands := min(runtime.GOMAXPROCS(0), convertMaxBands, height)
	if width*height < convertParallelPixels || bands < 2 {
		copyRowsToBGRA(dst, dstStride, img, r)
		return
	}
	var wg sync.WaitGroup
	bandHeight := (height + bands - 1) / bands
	for y := r.Min.Y; y < r.Max.Y; y += bandHeight {
		wg.Go(func() {
			copyRowsToBGRA(dst, dstStride, img, image.Rect(r.Min.X, y, r.Max.X, min(y+bandHeight, r.Max.Y)))
		})
	}
	wg.Wait()
}

// copyRowsToBGRA is copyRGBAToBGRA on one goroutine. As little-
// endian integers, as all the Linux and Windows targets are: two pixels at a
// time as an uint64 where both rows are 8-byte aligned, else a pixel at a
// time.
func copyRowsToBGRA(dst []uint32, dstStride int, img *image.RGBA, r image.Rectangle) {
	width := r.Dx()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := img.Pix[y*img.Stride+r.Min.X*4 : y*img.Stride+r.Max.X*4]
		src := unsafe.Slice((*uint32)(unsafe.Pointer(&row[0])), width)
		out := dst[y*dstStride+r.Min.X : y*dstStride+r.Max.X]
		i := 0
		if (uintptr(unsafe.Pointer(&src[0]))|uintptr(unsafe.Pointer(&out[0])))%8 == 0 {
			pairs := width / 2
			src2 := unsafe.Slice((*uint64)(unsafe.Pointer(&src[0])), pairs)
			out2 := unsafe.Slice((*uint64)(unsafe.Pointer(&out[0])), pairs)
			for j, v := range src2 {
				out2[j] = v&0xFF00FF00FF00FF00 | (v&0x000000FF000000FF)<<16 | (v>>16)&0x000000FF000000FF
			}
			i = pairs * 2
		}
		for ; i < width; i++ {
			v := src[i]
			out[i] = v&0xFF00FF00 | (v&0xFF)<<16 | (v>>16)&0xFF
		}
	}
}
