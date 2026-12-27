package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"netdock/internal/control"
	"netdock/internal/local"
	"netdock/internal/signalclient"
	"strings"
)

func checkLocalSubnet(cidr string) error { return checkLocalSubnetExcept(cidr, 0) }
func checkLocalSubnetExcept(cidr string, id int) error {
	p, e := control.ParseSubnet(cidr)
	if e != nil {
		return e
	}
	cards, e := net.Interfaces()
	if e != nil {
		return e
	}
	for _, c := range cards {
		if id != 0 && c.Name == fmt.Sprintf("NetDock-%d", id) {
			continue
		}
		if c.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, e := c.Addrs()
		if e != nil {
			return e
		}
		for _, v := range addrs {
			if a, ok := v.(*net.IPNet); ok {
				ones, _ := a.Mask.Size()
				if ip := a.IP.To4(); ip != nil {
					if p.Contains(netip.AddrFrom4([4]byte(ip))) || a.Contains(p.Addr().AsSlice()) {
						return fmt.Errorf("所选网段与本机网卡 %s (%s/%d) 重叠", c.Name, ip.String(), ones)
					}
				}
			}
		}
	}
	return nil
}

// A local note is keyed by the peer public key and never sent to the coordinator.
func (a *App) SetDeviceName(id int, peerKey, name string) error {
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
	name = strings.TrimSpace(name)
	if !control.ValidName(name) {
		return errors.New("昵称或备注最多 24 个字符，不能包含控制字符")
	}
	if peerKey == "" {
		t := m.Shared
		t.Token = fmt.Sprintf("%d.%s", id, m.Member)
		if _, e = signalclient.RoomRequest(t, a.ctx, "nickname", name); e != nil {
			return e
		}
		m.Nickname = name
	} else {
		st, e := local.Call(local.Message{Room: id, Action: "room-status"})
		if e != nil {
			return e
		}
		found := false
		for _, p := range st.Peers {
			if p.Key == peerKey {
				found = true
				break
			}
		}
		if !found {
			return errors.New("该设备已离开当前网络")
		}
		if m.Notes == nil {
			m.Notes = map[string]string{}
		}
		if name == "" {
			delete(m.Notes, peerKey)
		} else {
			m.Notes[peerKey] = name
		}
	}
	return saveJSON(a.roomFile(id), m)
}
