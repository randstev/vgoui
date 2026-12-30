package ui

import (
	"syscall"
	"time"
	"unsafe"
)

// The system's interrupt time behind time.Now ticks every half
// millisecond or more on Windows: the performance counter times a pass.
var (
	procQPC  = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceCounter")
	procQPF  = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceFrequency")
	qpcFreq  int64
	qpcNow   int64 // the UI thread's
	qpcStart = time.Now()
)

// clock is a monotonic time for measuring short spans
func clock() time.Duration {
	if qpcFreq == 0 {
		procQPF.Call(uintptr(unsafe.Pointer(&qpcFreq)))
		if qpcFreq == 0 {
			qpcFreq = -1
		}
	}
	if qpcFreq < 0 {
		return time.Since(qpcStart)
	}
	procQPC.Call(uintptr(unsafe.Pointer(&qpcNow)))
	return time.Duration(float64(qpcNow) / float64(qpcFreq) * 1e9)
}
