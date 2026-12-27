package main

import (
	"context"
	"crypto/ecdh"
	"errors"
	"netdock/internal/control"
	"netdock/internal/local"
	"netdock/internal/signalclient"
	"netdock/internal/tunnel"
	"netdock/internal/vdns"

	"sync"
	"time"
)

type manager struct {
	routing
	roomName        string
	gone            bool
	names           map[string]string
	room            int
	firewall        bool
	firewallWarning string
	ticking         sync.Mutex
	sync.Mutex
	ctx     context.Context
	service *tunnel.Service
	ticket  *control.Ticket
	last    time.Time
	warning string
	latency [][3]int
}

const offlineLimit = 24 * time.Hour

func retainLive(snap *control.Snapshot, peers []tunnel.Peer, now int64) {
	if len(snap.Retain) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, p := range snap.Peers {
		seen[p.IP] = true
	}
	for _, p := range peers {
		if !seen[p.IP] && p.Key != "" && snap.Retain[p.IP] == p.Key && p.Handshake > 0 && now >= p.Handshake && now-p.Handshake < 180 {
			snap.Peers = append(snap.Peers, control.Node{IP: p.IP, Key: p.Key, Endpoint: p.Endpoint})
		}
	}
}

func (m *manager) sync(background bool) error {
	ticket, service, share := m.ticket, m.service, m.plan.Shares
	if !m.serving {
		share = nil
	}
	st, e := m.service.Status()
	if e != nil {
		return e
	}
	now := time.Now().Unix()
	var recent []string
	for _, p := range st.Peers {
		if p.Handshake > 0 && now >= p.Handshake && now-p.Handshake < 180 {
			recent = append(recent, p.IP)
		}
	}
	// A slow coordinator must not stall status polling or manual disconnect.
	if background {
		m.Unlock()
	}
	row := measure(m.ctx, st.LocalIP, recent)
	snap, e := signalclient.SyncRoutes(*ticket, m.ctx, st.PublicKey, row, share, recent...)
	if background {
		m.Lock()
		if service != m.service || ticket != m.ticket {
			return nil
		}
	}
	m.latency = nil
	for dst, us := range row {
		m.latency = append(m.latency, [3]int{slot(st.LocalIP), dst, us})
	}
	if e != nil {
		return e
	}
	if snap.CIDR == "" {
		snap.RoomID = m.room
		snap.CIDR = control.DefaultCIDR(m.room)
	}
	if snap.RoomID != m.room {
		return errors.New("信令返回的网络与当前网段不一致")
	}
	changed := st.Running && st.CIDR != snap.CIDR
	if changed {
		if _, err := control.ParseSubnet(snap.CIDR); err != nil {
			return err
		}
		saved := m.plan
		m.clearRouting()
		m.plan = saved
		m.service.Stop()
		m.latency = nil
	} else {
		retainLive(&snap, st.Peers, now)
		if e = m.reconcile(st, &snap); e != nil {
			return e
		}
	}
	if e = m.service.Apply(snap); e != nil {
		if changed {
			m.stop()
			return errors.New("网段变更后无法连接，请解决冲突后重新连接：" + e.Error())
		}
		return e
	}
	if changed && m.room > 0 {
		m.configureFirewall(snap.Local, snap.CIDR)
	}
	m.features(snap)
	m.roomName = snap.RoomName
	m.latency = append(m.latency, snap.RTT...)
	m.names = snap.Names
	m.last = time.Now()
	m.restore()
	m.warning = ""
	if err := m.service.Probe(m.ticket.Address, snap.Probe); err != nil {
		m.warning = "公网端点探测不可用，仍会尝试直接连接：" + err.Error()
	}
	return nil
}
func (m *manager) tick() {
	m.Lock()
	defer m.Unlock()
	if m.ticket == nil {
		return
	}
	if e := m.sync(true); e != nil {
		m.failed(e, time.Now())
	}
}
func (m *manager) failed(e error, now time.Time) {
	m.warning = "同步失败：" + e.Error()
	if errors.Is(e, control.ErrRoomGone) {
		m.stop()
		m.gone = true
		m.warning = "原网络已失效，连接已断开"
		return
	}
	if m.service == nil && m.ticket == nil {
		return
	}
	if errors.Is(e, control.ErrDenied) || !now.Before(m.last.Add(offlineLimit)) {
		m.stop()
		m.warning += "。已停止隧道，请重新连接"
		return
	}
	m.warning += "。保留已有隧道，自动重试，离线有效至 " + m.last.Add(offlineLimit).Format("01-02 15:04:05")
}
func (m *manager) stop() {
	m.clearRouting()
	if m.service != nil {
		m.service.Stop()
	}
	if m.firewall {
		if roomFirewall(m.room, "", "") != nil {
			m.firewallWarning = "请检查 NetDock 网卡防火墙规则清理状态"
		} else {
			m.firewall = false
			m.firewallWarning = ""
		}
	}
	m.names = nil
	m.service = nil
	m.ticket = nil
	m.latency = nil
}
func (m *manager) handle(msg local.Message) (tunnel.State, error) {
	m.Lock()
	defer m.Unlock()
	var zero tunnel.State
	if m.ctx.Err() != nil {
		return zero, m.ctx.Err()
	}
	switch msg.Action {
	case "room-plan":
		return zero, m.changeRoute(msg)
	case "start":
		m.gone = false
		if m.service != nil {
			return zero, errors.New("请先停止现有隧道")
		}
		k, e := ecdh.X25519().NewPrivateKey(msg.Key)
		if e != nil {
			return zero, errors.New("设备身份无效")
		}
		m.service = tunnel.FromKey(tunnel.PlatformDriver{}, k)
		m.warning = ""
		if msg.Request.Role == "mesh" {
			if msg.Invite == nil {
				m.stop()
				return zero, errors.New("缺少邀请文件")
			}
			m.ticket = msg.Invite
			m.plan = msg.Plan
			e = m.sync(false)
		} else {
			e = errors.New("请使用信令邀请加入网络")
		}
		if e != nil {
			m.stop()
			m.gone = errors.Is(e, control.ErrRoomGone)
			return zero, e
		}
	case "refresh":
		if m.ticket != nil {
			if err := m.sync(false); err != nil {
				m.failed(err, time.Now())
				return zero, err
			}
		}
	case "stop":
		m.gone = false
		m.stop()
		m.warning = ""
	case "status":
	default:
		return zero, errors.New("未知操作")
	}
	var e error
	if m.service != nil {
		zero, e = m.service.Status()
	}
	if msg.Action == "start" && e == nil && zero.Running && m.room > 0 {
		m.configureFirewall(zero.LocalIP, zero.CIDR)
	}
	if dnsWarning == "" {
		zero.DNS = vdns.Local.Names(m.room)
	}
	zero.Domains = m.domains
	zero.Routing = m.supported
	zero.Offers = m.offers
	zero.Plan = m.plan
	if m.service != nil {
		zero.ActiveRoutes = m.service.ActiveRoutes()
	}
	zero.RouteWarning = m.routeWarning
	if m.service != nil {
		zero.Hosts = m.service.Hosts()
	}
	zero.RoomName = m.roomName
	zero.Retired = m.gone
	zero.Names = m.names
	zero.Multi = true
	zero.EndpointDiscovery = true
	zero.RTT = m.latency
	zero.Warning = m.warning + m.firewallWarning + dnsWarning
	return zero, e
}
func (m *manager) configureFirewall(ip, cidr string) {
	m.firewall = true
	m.firewallWarning = ""
	if roomFirewall(m.room, ip, cidr) != nil {
		m.firewallWarning = "新网卡的 TCP 51821 放行失败，测速或收件可能受限。"
	}
}
