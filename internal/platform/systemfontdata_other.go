//go:build !windows

package platform

// The system's text engine gets font files on Windows only: elsewhere the library's
// rasterizer draws them

func registerFontData(data []byte) (FontData, error) {
	return FontData{}, ErrSystemTextNotSupported
}

func openFontData(fd FontData, pixelSize float64) (SystemFont, error) {
	return nil, ErrSystemTextNotSupported
}
