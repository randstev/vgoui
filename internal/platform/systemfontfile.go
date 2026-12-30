//go:build !darwin

package platform

// SystemFontFile is used on macOS only, where the system fonts are drawn by
// the library's rasterizer: elsewhere OpenSystemFont draws them
func SystemFontFile(name string, bold, italic bool) (path, postScriptName string, err error) {
	return "", "", ErrSystemTextNotSupported
}
