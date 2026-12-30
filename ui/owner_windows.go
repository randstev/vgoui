package ui

import "os"

// ownDir: on Windows the temporary folder is the user's own already
func ownDir(fi os.FileInfo) bool { return true }
