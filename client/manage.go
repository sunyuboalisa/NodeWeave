package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"netdock/internal/control"
	"netdock/internal/local"
	"netdock/internal/signalclient"
	"os"
	"strings"
)

func sameServer(t, other control.Ticket) bool {
	return t.Address == other.Address && bytes.Equal(t.Root, other.Root)
}

func (a *App) EditRoom(id int, previous, oldCIDR, name, cidr string) error {
	return a.manage(id, previous, oldCIDR, name, cidr, "", false)
}
func (a *App) DestroyRoom(id int, previous, oldCIDR, confirm string) error {
	return a.manage(id, previous, oldCIDR, "", "", confirm, true)
}
func (a *App) manage(id int, previous, oldCIDR, name, cidr, confirm string, destroy bool) error {
	a.load()
	if a.err != nil {
		return a.err
	}
	a.roomsMu.Lock()
	defer a.roomsMu.Unlock()
	m, e := a.membership(id)
	if e != nil {
		return e
	}
	admin, e := a.managementTicket(m)
	if e != nil {
		return e
	}
	if !sameServer(admin, m.Shared) {
		return errors.New("当前管理员凭据不属于此网络的信令服务器")
	}
	if previous != m.Name || oldCIDR != m.CIDR {
		return errors.New("网络已更新，请重新打开管理面板")
	}
	name = strings.TrimSpace(name)
	cidr = strings.TrimSpace(cidr)
	action := "rooms/update"
	if destroy {
		if confirm != m.Name || confirm == "" {
			return errors.New("需输入完整网络名称")
		}
		action = "rooms/destroy"
	} else {
		if name == "" || len([]rune(name)) > 32 {
			return errors.New("网络名称应为 1 至 32 个字符")
		}
		if cidr != m.CIDR {
			if e = checkLocalSubnetExcept(cidr, id); e != nil {
				return e
			}
		}
	}
	change := control.RoomChange{ID: id, Code: m.Shared.Token, PreviousName: previous, PreviousCIDR: oldCIDR, Name: name, CIDR: cidr, Confirm: confirm}
	raw, _ := json.Marshal(change)
	next, e := signalclient.RoomRequest(admin, a.ctx, action, string(raw))
	if e != nil {
		return e
	}
	if destroy {
		return a.clearRoom(id)
	}
	if next.ID != id || next.Code != m.Shared.Token {
		return errors.New("服务端返回了错误的网络")
	}
	m.Name = next.Name
	m.CIDR = next.CIDR
	if e = saveJSON(a.roomFile(id), m); e != nil {
		return e
	}
	st, e := local.Call(local.Message{Room: id, Action: "room-status"})
	if e != nil || !st.Running {
		return nil
	}
	if _, e = local.Call(local.Message{Room: id, Action: "room-refresh"}); e != nil {
		return errors.New("网络已保存，等待后台同步：" + e.Error())
	}
	return nil
}

// Only clear a retired network after server confirmation. Preserve unrelated profiles.
func (a *App) clearRoom(id int) error {
	if _, e := local.Call(local.Message{Room: id, Action: "room-stop"}); e != nil {
		return e
	}
	a.engine(id).Update("", nil)
	a.engines.Delete(id)
	path := a.roomFile(id)
	if e := os.Remove(path + ".dpapi"); e != nil && !os.IsNotExist(e) {
		return e
	}
	return os.Remove(path)
}
func (a *App) RemoveRetiredRoom(id int) error {
	a.load()
	if a.err != nil {
		return a.err
	}
	a.roomsMu.Lock()
	defer a.roomsMu.Unlock()
	m, e := a.membership(id)
	if e != nil {
		return e
	}
	_, e = signalclient.RoomRequest(m.Shared, a.ctx, "rooms/info", "")
	if errors.Is(e, control.ErrRoomGone) {
		return a.clearRoom(id)
	}
	if e != nil {
		return e
	}
	return errors.New("网络仍然有效，不能移除")
}
