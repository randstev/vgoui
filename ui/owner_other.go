//go:build !windows

package ui

import (
	"os"
	"syscall"
)

// ownDir tells whether the folder is the user's own and closed to others
func ownDir(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid() && fi.Mode().Perm()&0o077 == 0
}
