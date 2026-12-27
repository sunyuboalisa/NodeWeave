package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"netdock/internal/control"
	"netdock/internal/local"
	"netdock/internal/signalclient"
)

func (a *App) SetDomain(id int, ip, label, previous string) error {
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
	st, e := local.Call(local.Message{Room: id, Action: "room-status"})
	if e != nil || !st.Running || st.Domains == nil {
		return errors.New("请连接支持域名管理的网络")
	}
	t := m.Shared
	if ip == st.LocalIP {
		t.Token = fmt.Sprintf("%d.%s", id, m.Member)
	} else {
		t, e = a.managementTicket(m)
		if e != nil || !sameServer(t, m.Shared) {
			return errors.New("只有创建者可修改其他设备的域名")
		}
	}
	raw, _ := json.Marshal(control.DNSChange{ID: id, Code: m.Shared.Token, IP: ip, Label: label, Previous: previous})
	if _, e = signalclient.RoomRequest(t, a.ctx, "domain", string(raw)); e != nil {
		return e
	}
	if _, e = local.Call(local.Message{Room: id, Action: "room-refresh"}); e != nil {
		return errors.New("已保存，等待后台同步")
	}
	return nil
}
