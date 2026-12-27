package main

import (
	"context"
	_ "embed"
	"encoding/binary"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v2/pkg/options"
	"golang.org/x/sys/windows"
)

//go:embed tray.ico
var trayIcon []byte

var iconDLL = windows.NewLazySystemDLL("user32.dll")
var iconMessage = iconDLL.NewProc("SendMessageW")

// Delve builds lack Wails resources. Keep both icons alive across WebView reloads.
var windowIcons = sync.OnceValue(func() [2]uintptr {
	var icons [2]uintptr
	create := iconDLL.NewProc("CreateIconFromResourceEx")
	metrics := iconDLL.NewProc("GetSystemMetrics")
	// Read the image from the first ICO directory entry.
	offset := binary.LittleEndian.Uint32(trayIcon[18:])
	length := binary.LittleEndian.Uint32(trayIcon[14:])
	data := trayIcon[offset : offset+length]
	for kind, metric := range []uintptr{49, 11} { // SM_CXSMICON, SM_CXICON
		size, _, _ := metrics.Call(metric)
		icons[kind], _, _ = create.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, size, size, 0)
	}
	return icons
})

func setWindowIcons(hwnd uintptr) {
	for kind, icon := range windowIcons() {
		if icon != 0 {
			iconMessage.Call(hwnd, 0x80, uintptr(kind), icon)
		} // WM_SETICON
	}
}

var visitNetDockWindow = windows.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	if pid == windows.GetCurrentProcessId() {
		var name [64]uint16
		windows.GetClassName(windows.HWND(hwnd), &name[0], int32(len(name)))
		if windows.UTF16ToString(name[:]) == "wailsWindow" {
			setWindowIcons(hwnd)
		}
	}
	return 1
})

func configurePlatform(o *options.App) {
	o.OnDomReady = func(context.Context) { _ = windows.EnumWindows(visitNetDockWindow, nil) }
}
func trayAvailable() bool                             { return true }
func closeWithoutTray(*desktop, context.Context) bool { return false }
