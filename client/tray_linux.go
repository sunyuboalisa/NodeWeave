package main

import (
	"context"
	_ "embed"
	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"netdock/internal/bootstrap"
)

//go:embed packaging/linux/netdock.png
var trayIcon []byte

func configurePlatform(o *options.App) {
	o.Linux = &linux.Options{Icon: trayIcon, ProgramName: "netdock", WebviewGpuPolicy: linux.WebviewGpuPolicyNever}
}
func trayAvailable() bool {
	c, e := dbus.SessionBus()
	if e != nil {
		return false
	}
	var ok bool
	return c.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.kde.StatusNotifierWatcher").Store(&ok) == nil && ok
}
func closeWithoutTray(d *desktop, ctx context.Context) bool {
	d.app.install.Lock()
	defer d.app.install.Unlock()
	d.app.exiting = true
	if e := bootstrap.StopService(); e != nil {
		d.app.exiting = false
		wr.MessageDialog(ctx, wr.MessageDialogOptions{Type: wr.ErrorDialog, Title: "停止后台失败", Message: e.Error()})
		return true
	}
	return false
}
