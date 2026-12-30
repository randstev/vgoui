//go:build !amd64 && !arm64

package platform

const c_WM_GETOBJECT = 0x003D

func (c *nativeWindow) getObject(wParam, lParam uintptr) (uintptr, bool) { return 0, false }

func (c *nativeWindow) closeAccess() {}

func (c *nativeWindow) AccessChanged(ev AccessEvent, id uint64, text string) {}

func (c *nativeWindow) AccessWanted() bool { return false }
