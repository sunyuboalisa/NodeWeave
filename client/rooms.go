package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"netdock/internal/control"
	"netdock/internal/direct"
	"netdock/internal/identity"
	"netdock/internal/local"
	"netdock/internal/signalclient"
	"netdock/internal/tunnel"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

type RoomView struct {
	CanManage                    bool
	ID                           int
	Name, Server, CIDR, Nickname string
	Notes                        map[string]string
	State                        tunnel.State
	Pending                      int
}
type membership struct {
	Plan           control.Plan
	Owner          string
	ID             int
	Name           string
	Shared         control.Ticket
	Member         string
	CIDR, Nickname string
	Notes          map[string]string
}
type roomInvite struct {
	ID     int
	Ticket control.Ticket
}

func encodeRoom(m membership) string {
	raw, _ := json.Marshal(roomInvite{m.ID, m.Shared})
	return "ND1-" + base64.RawURLEncoding.EncodeToString(raw)
}
func decodeRoom(code string) (roomInvite, error) {
	var x roomInvite
	code = strings.TrimSpace(code)
	if len(code) > 4096 || !strings.HasPrefix(code, "ND1-") {
		return x, errors.New("请粘贴完整的 ND1- 邀请码")
	}
	b, e := base64.RawURLEncoding.Strict().DecodeString(code[4:])
	if e != nil || json.Unmarshal(b, &x) != nil || x.ID < 1 || x.ID > 254 || len(x.Ticket.Token) != 43 {
		return x, errors.New("邀请码格式错误")
	}
	return x, validateTicket(x.Ticket)
}
func (a *App) roomFile(id int) string {
	return filepath.Join(filepath.Dir(a.invite), fmt.Sprintf("room-%03d.json", id))
}
func (a *App) membership(id int) (membership, error) {
	var m membership
	if id < 1 || id > 254 {
		return m, errors.New("网络编号无效")
	}
	raw, e := os.ReadFile(a.roomFile(id))
	if e != nil {
		return m, e
	}
	if json.Unmarshal(raw, &m) != nil || m.ID != id || len(m.Member) != 43 {
		return m, errors.New("网络配置损坏")
	}
	if m.CIDR == "" {
		m.CIDR = control.DefaultCIDR(m.ID)
	}
	return m, nil
}
func (a *App) RoomCode(id int) (string, error) {
	a.load()
	if a.err != nil {
		return "", a.err
	}
	m, e := a.membership(id)
	if e != nil {
		return "", e
	}
	return encodeRoom(m), nil
}
func (a *App) Rooms() ([]RoomView, error) {
	a.load()
	if a.err != nil {
		return nil, a.err
	}
	paths, e := filepath.Glob(filepath.Join(filepath.Dir(a.invite), "room-???.json"))
	if e != nil {
		return nil, e
	}

	out := []RoomView{}
	for _, p := range paths {
		var id int
		if _, e = fmt.Sscanf(filepath.Base(p), "room-%d.json", &id); e != nil {
			continue
		}
		m, e := a.membership(id)
		if e != nil {
			return nil, e
		}
		st, e := local.Call(local.Message{Room: id, Action: "room-status"})
		if e != nil {
			return nil, e
		}
		if st.Running && st.RoomName != "" && (st.RoomName != m.Name || st.CIDR != m.CIDR) {
			a.roomsMu.Lock()
			current, err := a.membership(id)
			if err == nil && current.Shared.Token == m.Shared.Token && current.Name == m.Name && current.CIDR == m.CIDR {
				current.Name = st.RoomName
				current.CIDR = st.CIDR
				err = saveJSON(a.roomFile(id), current)
				m = current
			}
			a.roomsMu.Unlock()
			if err != nil {
				continue
			}
		}
		st.Plan.PausedShares = m.Plan.PausedShares
		st.Plan.PausedRoutes = m.Plan.PausedRoutes
		engine := a.engine(id)
		pending := 0
		for _, j := range engine.Snapshot().Jobs {
			if j.Pending {
				pending++
			}
		}
		_, authErr := a.managementTicket(m)
		out = append(out, RoomView{CanManage: authErr == nil, ID: id, Name: m.Name, Server: m.Shared.Address, CIDR: m.CIDR, Nickname: m.Nickname, Notes: m.Notes, State: st, Pending: pending})
	}
	return out, nil
}
func (a *App) CreateRoom(name string) (int, error) { return a.CreateRoomCIDR(name, "") }
func (a *App) CreateRoomCIDR(name, cidr string) (int, error) {
	a.load()
	if a.err != nil {
		return 0, a.err
	}
	server, e := a.serverTicket()
	if e != nil {
		return 0, e
	}
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 32 {
		return 0, errors.New("请输入 1 至 32 个字符的网络名称")
	}
	action, body := "rooms", name
	if cidr = strings.TrimSpace(cidr); cidr != "" {
		if e := checkLocalSubnet(cidr); e != nil {
			return 0, e
		}
		raw, _ := json.Marshal(map[string]string{"Name": name, "CIDR": cidr})
		action, body = "rooms/cidr", string(raw)
	}
	owner, e := a.creator(server, true)
	if e != nil {
		return 0, e
	}
	info, e := signalclient.RoomRequest(owner, a.ctx, action, body)
	if e != nil {
		return 0, e
	}
	if info.Owner != control.OwnerID(owner.Token) {
		return 0, errors.New("服务器未确认创建者身份")
	}
	server.Token = info.Code
	return a.enroll(roomInvite{info.ID, server})
}
func (a *App) JoinRoom(code string) (int, error) {
	a.load()
	if a.err != nil {
		return 0, a.err
	}
	x, e := decodeRoom(code)
	if e != nil {
		return 0, e
	}
	return a.enroll(x)
}
func (a *App) enroll(x roomInvite) (int, error) {
	a.roomsMu.Lock()
	defer a.roomsMu.Unlock()
	m, e := a.membership(x.ID)
	if e == nil {
		if m.Shared.Token != x.Ticket.Token || m.Shared.Address != x.Ticket.Address {
			return 0, errors.New("该网段已分配给另一网络，请更换网络编号")
		}
		return x.ID, a.SetRoom(x.ID, true)
	}
	if !errors.Is(e, os.ErrNotExist) {
		return 0, e
	}
	secret := control.Token()
	info, e := signalclient.RoomRequest(x.Ticket, a.ctx, "join", secret)
	if e != nil {
		return 0, e
	}
	if info.ID != x.ID || info.Code != x.Ticket.Token {
		return 0, errors.New("网络标识不匹配")
	}
	m = membership{Owner: info.Owner, ID: info.ID, Name: info.Name, Shared: x.Ticket, Member: secret, CIDR: info.CIDR}
	if e = saveJSON(a.roomFile(m.ID), m); e != nil {
		return 0, e
	}
	return m.ID, a.SetRoom(m.ID, true)
}
func (a *App) SetRoom(id int, on bool) error {
	a.load()
	if a.err != nil {
		return a.err
	}
	m, e := a.membership(id)
	if e != nil {
		return e
	}
	msg := local.Message{Room: id, Action: "room-stop"}
	if on {
		st, e := local.Call(local.Message{Room: id, Action: "room-status"})
		if e != nil {
			return errors.New("请先升级本机后台服务")
		}
		if st.Running {
			return nil
		}
		if e = validateTicket(m.Shared); e != nil {
			return e
		}
		key, e := identity.Load(a.roomFile(id) + ".dpapi")
		if e != nil {
			return e
		}
		msg.Key = key.Bytes()
		defer clear(msg.Key)
		t := m.Shared
		t.Token = fmt.Sprintf("%d.%s", id, m.Member)
		msg.Action = "room-start"
		msg.Request.Role = "mesh"
		msg.Invite = &t
		msg.Plan = m.Plan.Enabled()
	}
	_, e = local.Call(msg)
	if e == nil {
		a.engine(id)
	}
	return e
}
func (a *App) SaveRoutes(id int, next control.Plan) error {
	a.load()
	if a.err != nil {
		return a.err
	}
	if id < 1 || id > 254 {
		return errors.New("网络编号无效")
	}
	a.roomsMu.Lock()
	defer a.roomsMu.Unlock()
	m, e := a.membership(id)
	if e != nil {
		return e
	}
	st, e := local.Call(local.Message{Room: id, Action: "room-status"})
	if e != nil {
		return e
	}
	if !st.Routing || !st.Running {
		return errors.New("请先连接新版网络")
	}
	if len(next.PausedRoutes)+len(next.Routes) > 16 || len(next.PausedShares)+len(next.Shares) > 16 {
		return errors.New("每个网络最多保存 16 条共享和 16 条接入（含已暂停）")
	}
	for _, o := range slices.Concat(next.Routes, next.PausedRoutes) {
		if o.Mapping != "" {
			p, err := control.ParseRoute(o.Mapping)
			real, re := control.ParseRoute(o.CIDR)
			if err != nil || re != nil || real.Bits() != p.Bits() {
				return errors.New("映射必须是与目标前缀长度相同的私有 IPv4 网段")
			}
		}
	}
	for i, o := range next.PausedRoutes {
		if slices.Contains(next.Routes, o) || slices.Contains(next.PausedRoutes[:i], o) || (!slices.Contains(m.Plan.Routes, o) && !slices.Contains(m.Plan.PausedRoutes, o) && !o.Authorized(st.Offers)) {
			return errors.New("接入记录已变化，请刷新后重试")
		}
	}
	for _, o := range next.Routes {
		if slices.Contains(m.Plan.PausedRoutes, o) && !o.Authorized(st.Offers) {
			return errors.New("网关离线或授权已变更，无法恢复原路由")
		}
	}
	for _, s := range next.PausedShares {
		if e := control.ValidateShares([]control.Share{s}, netip.Prefix{}); e != nil {
			return e
		}
	}
	for _, s := range next.Shares {
		for _, k := range s.Members {
			known := false
			for _, p := range st.Peers {
				if p.Key == k {
					known = true
				}
			}
			for _, old := range slices.Concat(st.Plan.Shares, m.Plan.PausedShares) {
				if old.CIDR == s.CIDR && old.Protocol == s.Protocol && old.Ports == s.Ports {
					for _, v := range old.Members {
						if v == k {
							known = true
						}
					}
				}
			}
			if !known {
				return errors.New("授权成员已离线，请重新选择")
			}
		}
	}
	apply := func(plan control.Plan) error {
		_, err := local.Call(local.Message{Room: id, Action: "room-plan", Plan: plan})
		return err
	}
	if reflect.DeepEqual(next.Enabled(), st.Plan.Enabled()) {
		m.Plan = next
		return saveJSON(a.roomFile(id), m)
	}
	if e = apply(next.Enabled()); e != nil {
		return e
	}
	m.Plan = next
	if e = saveJSON(a.roomFile(id), m); e != nil {
		return errors.Join(e, apply(st.Plan))
	}
	if _, e = local.Call(local.Message{Room: id, Action: "room-refresh"}); e != nil {
		return errors.New("配置已保存，等待信令同步：" + e.Error())
	}
	return nil
}
func (a *App) engine(id int) *direct.Engine {
	if id == 0 {
		return &a.direct
	}
	if id < 0 || id > 254 {
		return &direct.Engine{}
	}
	v, _ := a.engines.LoadOrStore(id, &direct.Engine{})
	return v.(*direct.Engine)
}
func (a *App) RoomTransfers(id int) direct.Snapshot { return a.engine(id).Snapshot() }
