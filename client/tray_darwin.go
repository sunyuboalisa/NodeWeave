package main

import (
	"context"
	"github.com/wailsapp/wails/v2/pkg/options"
	"netdock/internal/bootstrap"
)

func (d *desktop) startup(context.Context) {}
func (d *desktop) configure(o *options.App) {
	o.OnShutdown = func(context.Context) { _ = bootstrap.StopService() }
}

type desktop struct{ app *App }
