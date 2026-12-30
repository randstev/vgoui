//go:build !windows

package ui

import "time"

var clockStart = time.Now()

// clock is a monotonic time for measuring short spans
func clock() time.Duration { return time.Since(clockStart) }
