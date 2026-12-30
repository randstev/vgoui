//go:build !windows

package platform

func systemHighContrast() (HighContrast, bool) { return HighContrast{}, false }
