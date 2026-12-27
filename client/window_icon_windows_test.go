package main

import (
	"golang.org/x/sys/windows"
	"runtime"
	"testing"
	"unsafe"
)

func TestWindowIcons(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := windows.UTF16PtrFromString("STATIC")
	hwnd, _, err := iconDLL.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0x80000000, 0, 0, 1, 1, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer iconDLL.NewProc("DestroyWindow").Call(hwnd)
	setWindowIcons(hwnd)
	for kind, want := range windowIcons() {
		got, _, _ := iconMessage.Call(hwnd, 0x7f, uintptr(kind), 0) // WM_GETICON
		if want == 0 || got != want {
			t.Fatalf("icon %d: got %x, want %x", kind, got, want)
		}
	}
}
