//go:build traysmoke

package main

import (
	"fyne.io/systray"
	"runtime"
	"testing"
	"time"
)

func TestTraySmoke(t *testing.T) {
	done := make(chan struct{})
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.Run(func() {
			systray.SetIcon(trayIcon)
			systray.SetTooltip("NetDock · 托盘测试")
			systray.AddMenuItem("NetDock", "托盘测试")
			close(ready)
		}, func() {})
		close(done)
	}()
	select {
	case <-ready:
	case <-time.After(4 * time.Second):
		t.Fatal("tray not ready")
	}
	systray.Quit()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("tray not removed")
	}
}
