package platform

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"testing"
)

// A picture whose header claims a size beyond the limits is refused by it
func TestClipboardImageSizeBounded(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeClipboardPNG(b.Bytes()); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]uint32{{1<<15 + 1, 1}, {1, 1<<15 + 1}, {1 << 14, 1 << 14}} {
		data := bytes.Clone(b.Bytes())
		// the signature, the length and "IHDR", then the width and the height
		binary.BigEndian.PutUint32(data[16:], size[0])
		binary.BigEndian.PutUint32(data[20:], size[1])
		binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
		if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != int(size[0]) {
			t.Fatalf("the test makes a bad header: %v", err)
		}
		if _, err := DecodeClipboardPNG(data); !errors.Is(err, ErrClipboardImageTooLarge) {
			t.Errorf("%v: %v", size, err)
		}
	}
}
