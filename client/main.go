package main

import (
	"context"

	"embed"

	"errors"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"log"
	"net"
	"netdock/internal/bootstrap"

	"netdock/internal/direct"
	"netdock/internal/identity"
	"netdock/internal/local"
	"netdock/internal/tunnel"
	"os"
	"path/filepath"
	"sync"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct {
	direct     direct.Engine
	engines    sync.Map
	roomsMu    sync.Mutex
	ctx        context.Context
	settingsMu sync.Mutex

	exiting bool
	once    sync.Once
	install sync.Mutex

	invite string
	err    error
}
type Adapter struct {
	Name string
	IP   string
	MTU  int
}

func (a *App) Interfaces() ([]Adapter, error) {
	result := []Adapter{}
	cards, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, card := range cards {
		if card.Flags&net.FlagUp == 0 || card.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := card.Addrs()
		if err != nil {
			return nil, err
		}
		for _, addr := range addresses {
			ip, ok := addr.(*net.IPNet)
			if ok && ip.IP.To4() != nil {
				result = append(result, Adapter{card.Name, ip.IP.String(), card.MTU})
			}
		}
	}
	return result, nil
}

// Each platform keeps its own persistent device identity.
func (a *App) load() {
	a.once.Do(func() {
		dir, e := identity.ProfileDir()
		if e != nil {
			a.err = e
			return
		}
		dir = filepath.Join(dir, "NetDock")
		if e = os.MkdirAll(dir, 0700); e != nil {
			a.err = e
			return
		}
		a.invite = filepath.Join(dir, "invite.json")
	})
}
func (a *App) EnsureService() error {
	if !a.install.TryLock() {
		return errors.New("正在启动后台服务")
	}
	defer a.install.Unlock()
	if a.exiting {
		return errors.New("正在退出")
	}
	a.load()
	if a.err != nil {
		return a.err
	}
	return bootstrap.Ensure()
}
func (a *App) Status() (tunnel.State, error) {
	return local.Call(local.Message{Action: "status"})
}
func main() {
	if bootstrap.HandleCommand(os.Args) {
		return
	}
	cleanup, err := startFrontend()
	if err != nil {
		log.Fatal(err)
	}
	defer cleanup()
	app := &App{}
	d := &desktop{app: app}
	o := &options.App{Title: "NodeWeave · 虚拟组网", Width: 980, Height: 800, MinWidth: 700, MinHeight: 480, AssetServer: &assetserver.Options{Assets: assets}, Bind: []interface{}{app}}
	d.configure(o)
	o.OnStartup = func(ctx context.Context) { app.ctx = ctx; d.startup(ctx); go app.directLoop(ctx) }
	if err := wails.Run(o); err != nil {
		log.Fatal(err)
	}
}
