package direct

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var kernel = windows.NewLazySystemDLL("kernel32.dll")
var counter = kernel.NewProc("QueryPerformanceCounter")
var frequency = kernel.NewProc("QueryPerformanceFrequency")

func ticks() int64 {
	var n int64
	counter.Call(uintptr(unsafe.Pointer(&n)))
	return n
}
func seconds(n int64) float64 {
	var hz int64
	frequency.Call(uintptr(unsafe.Pointer(&hz)))
	return float64(max(n, 1)) / float64(hz)
}
