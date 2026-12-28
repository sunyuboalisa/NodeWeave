package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"time"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"netdock/internal/direct"
	"netdock/internal/local"
	"netdock/internal/tunnel"
)

// The file service runs as the desktop user. Only listen on the live NetDock adapter.
func (a *App) directLoop(ctx context.Context) {
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	defer func() {
		a.direct.Update("", nil)
		a.engines.Range(func(_, v any) bool { v.(*direct.Engine).Update("", nil); return true })
	}()
	poll := func(id int, eng *direct.Engine) {
		action := "status"
		if id != 0 {
			action = "room-status"
		}
		st, err := local.Call(local.Message{Action: action, Room: id})
		if id > 0 {
			if active, ok := a.engines.Load(id); !ok || active != eng {
				eng.Update("", nil)
				return
			}
		}
		if err == nil && st.Running && adapterHas(id, st.LocalIP) {
			peers := map[string]string{}
			for _, p := range st.Peers {
				peers[p.IP] = p.Key
			}
			eng.Update(st.LocalIP, peers)
		} else {
			eng.Update("", nil)
		}
	}
	for {
		poll(0, &a.direct)
		a.engines.Range(func(k, v any) bool { poll(k.(int), v.(*direct.Engine)); return true })
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}
func adapterHas(id int, ip string) bool {
	addr, e := netip.ParseAddr(ip)
	if e != nil || !addr.Is4() || !addr.IsPrivate() {
		return false
	}
	if runtime.GOOS == "darwin" {
		cards, _ := net.Interfaces()
		for _, card := range cards {
			if strings.HasPrefix(card.Name, "utun") && cardHas(card, addr) {
				return true
			}
		}
		return false
	}
	card, e := net.InterfaceByName(tunnel.AdapterName(id))
	if e != nil {
		return false
	}
	return cardHas(*card, addr)
}
func cardHas(card net.Interface, addr netip.Addr) bool {
	list, e := card.Addrs()
	if e != nil {
		return false
	}
	for _, a := range list {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr() == addr {
			return true
		}
	}
	return false
}
func (a *App) Transfers() direct.Snapshot { return a.direct.Snapshot() }
func (a *App) target(ip string) *direct.Engine {
	eng := &a.direct
	a.engines.Range(func(_, v any) bool {
		candidate := v.(*direct.Engine)
		if candidate.HasPeer(ip) {
			eng = candidate
			return false
		}
		return true
	})
	return eng
}
func (a *App) Measure(ip string) error { return a.target(ip).Start(ip, "") }
func (a *App) SendFile(ip string) error {
	file, e := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "发送文件给 " + ip})
	if e != nil || file == "" {
		return e
	}
	return a.target(ip).Start(ip, file)
}
func (a *App) TransferAction(id int, action string) error {
	return a.RoomTransferAction(0, id, action)
}
func (a *App) RoomTransferAction(room, id int, action string) error {
	switch action {
	case "accept":
		dir, e := wr.OpenDirectoryDialog(a.ctx, wr.OpenDialogOptions{Title: "选择接收目录（不会覆盖同名文件）"})
		if e != nil || dir == "" {
			return e
		}
		return a.engine(room).Action(id, "answer", dir)
	case "reject":
		return a.engine(room).Action(id, "answer", "")
	case "cancel", "pause":
		return a.engine(room).Action(id, action, "")
	default:
		return errors.New("未知操作")
	}
}
