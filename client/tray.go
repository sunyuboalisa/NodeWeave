//go:build !darwin

package main

import (
	"context"

	"fyne.io/systray"
	"github.com/wailsapp/wails/v2/pkg/options"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"netdock/internal/bootstrap"
	"runtime"
	"sync/atomic"
)

type desktop struct {
	app             *App
	ready, quitting atomic.Bool
	ctx             atomic.Pointer[context.Context]
}

func (d *desktop) show() {
	if p := d.ctx.Load(); p != nil {
		wr.WindowShow(*p)
		wr.WindowUnminimise(*p)
	}
}
func (d *desktop) startup(ctx context.Context) {
	d.ctx.Store(&ctx)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.SetOnTapped(func() { go d.show() })
		systray.Run(func() {
			systray.SetIcon(trayIcon)
			systray.SetTooltip("NetDock · 单击打开，右键完全退出")
			open := systray.AddMenuItem("打开 NetDock", "显示主窗口")
			systray.AddSeparator()
			exit := systray.AddMenuItem("完全退出（断开组网并停止服务）", "停止本机 NetDock 服务并退出")
			d.ready.Store(true)
			go func() {
				for {
					select {
					case <-ctx.Done():
						return
					case <-open.ClickedCh:
						d.show()
					case <-exit.ClickedCh:
						exit.Disable()
						systray.SetTooltip("NetDock · 正在停止服务")
						// Serialize shutdown with first launch, including a pending UAC prompt.
						d.app.install.Lock()
						d.app.exiting = true
						err := bootstrap.StopService()
						if err != nil {
							d.app.exiting = false
						}
						d.app.install.Unlock()
						if err != nil {
							d.show()
							exit.Enable()
							systray.SetTooltip("NetDock · 服务尚未确认停止")
							_, _ = wr.MessageDialog(ctx, wr.MessageDialogOptions{Type: wr.ErrorDialog, Title: "未能完全退出", Message: err.Error() + "。客户端已保留，请重试。"})
							continue
						}
						d.quitting.Store(true)
						wr.Quit(ctx)
						return
					}
				}
			}()
		}, func() { d.ready.Store(false) })
	}()
}
func (d *desktop) beforeClose(ctx context.Context) bool {
	if d.quitting.Load() {
		return false
	}
	if !d.ready.Load() || !trayAvailable() {
		return closeWithoutTray(d, ctx)
	}
	wr.WindowHide(ctx)
	return true
}
func (d *desktop) shutdown(context.Context) {
	if d.ready.Load() {
		systray.Quit()
	}
}
func (d *desktop) configure(o *options.App) {
	configurePlatform(o)
	o.OnStartup = d.startup
	o.OnBeforeClose = d.beforeClose
	o.OnShutdown = d.shutdown
	o.SingleInstanceLock = &options.SingleInstanceLock{UniqueId: "b7ca4c1f-36e5-4673-8445-75168fa5e289", OnSecondInstanceLaunch: func(options.SecondInstanceData) { d.show() }}
}

