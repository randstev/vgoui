//go:build !darwin

package platform

func setNativeMenuBar(appName string, menus []*NativeMenu) bool {
	return false
}
