package main

import (
	"errors"
	"net/netip"
	"netdock/internal/control"
	"netdock/internal/local"
	"netdock/internal/tunnel"
	"netdock/internal/vdns"
	"reflect"
	"slices"
	"strings"
	"time"
)

type routing struct {
	domains            map[string]string
	plan               control.Plan
	active, offers     []control.Offer
	supported, serving bool
	routeWarning       string
}

func (m *manager) clearRouting() {
	if m.service != nil {
		for _, o := range m.active {
			m.service.Route(m.room, o, false)
		}
		m.service.Publish(nil)
	}
	m.routing = routing{}
	vdns.Local.SetSubnets(m.room, nil)
	vdns.Local.Update(m.room, nil, nil)
}
func (m *manager) reconcile(st tunnel.State, snap *control.Snapshot) error {
	defer m.routeDNS()
	for _, o := range slices.Clone(m.active) {
		if o.Authorized(snap.Offers) && slices.Contains(m.plan.Routes, o) && slices.ContainsFunc(snap.Peers, func(p control.Node) bool { return p.IP == o.IP && p.Key == o.Key }) {
			continue
		}
		if e := m.service.Route(m.room, o, false); e != nil {
			m.stop()
			return e
		}
		m.active = slices.DeleteFunc(m.active, func(a control.Offer) bool { return a == o })
	}
	if len(st.Peers) != len(snap.Peers) || !snap.MultiRoutes {
		m.serving = false
	}
	for i, p := range st.Peers {
		if i >= len(snap.Peers) || p.Key != snap.Peers[i].Key || p.IP != snap.Peers[i].IP {
			m.serving = false
			break
		}
	}
	if !m.serving && st.Running {
		m.service.Publish(nil)
	}
	return nil
}
func (m *manager) enable(o control.Offer) error {
	if !o.Authorized(m.offers) || time.Since(m.last) > 60*time.Second {
		return errors.New("网关未授权或已离线")
	}
	_, e := control.ParseRoute(o.CIDR)
	if e != nil {
		return e
	}
	addr, _ := netip.ParseAddrPort(m.ticket.Address)

	if e = m.service.Route(m.room, o, true, addr.Addr()); e != nil {
		return e
	}
	m.active = append(m.active, o)
	return nil
}
func (m *manager) routeDNS() {
	var list []vdns.Subnet
	if m.service != nil {
		for _, o := range m.service.ActiveRoutes() {
			real := netip.MustParsePrefix(o.CIDR)
			access := real
			if o.Mapping != "" {
				access = netip.MustParsePrefix(o.Mapping)
			}
			list = append(list, vdns.Subnet{Real: real, Access: access, Gateway: netip.MustParseAddr(o.IP)})
		}
	}
	vdns.Local.SetSubnets(m.room, list)
}
func (m *manager) restore() {
	defer m.routeDNS()
	m.routeWarning = ""
	if !m.supported {
		return
	}
	if !m.serving && len(m.plan.Shares) > 0 {
		if e := m.service.Publish(m.plan.Shares); e != nil {
			m.routeWarning = "共享未启用：" + e.Error()
		} else {
			m.serving = true
		}
	}
	for _, o := range m.plan.Routes {
		if !slices.Contains(m.active, o) && o.Authorized(m.offers) {
			if e := m.enable(o); e != nil {
				m.routeWarning = o.CIDR + " · " + e.Error()
			}
		}
	}
}
func (m *manager) features(snap control.Snapshot) {
	m.offers = snap.Offers
	m.supported = snap.MultiRoutes
	ips := []string{snap.Local}
	for _, p := range snap.Peers {
		ips = append(ips, p.IP)
	}
	m.domains = snap.Domains
	labels := map[string]string{}
	reserved := map[string]bool{}
	for _, n := range snap.Domains {
		reserved[n] = true
	}
	for ip, n := range snap.Names {
		if !reserved[strings.ToLower(strings.TrimSpace(n))] {
			labels[ip] = n
		}
	}
	for ip, n := range snap.Domains {
		labels[ip] = n
	}
	vdns.Local.Update(m.room, ips, labels)
}

func (m *manager) changeRoute(msg local.Message) error {
	if m.service == nil || m.ticket == nil || !m.supported {
		return errors.New("请先连接支持多子网的网络")
	}
	defer m.routeDNS()
	next := msg.Plan
	if len(next.Routes) > 16 {
		return errors.New("最多启用 16 条路由")
	}
	sharesChanged := !slices.EqualFunc(next.Shares, m.plan.Shares, func(a, b control.Share) bool { return reflect.DeepEqual(a, b) })
	add := []control.Offer{}
	remove := []control.Offer{}
	for _, o := range next.Routes {
		if !slices.Contains(m.plan.Routes, o) {
			add = append(add, o)
		}
	}
	for _, o := range m.active {
		if !slices.Contains(next.Routes, o) {
			remove = append(remove, o)
		}
	}
	if len(add) > 1 || len(remove) > 1 || sharesChanged && len(add)+len(remove) > 0 {
		return errors.New("请逐条调整路由")
	}
	if sharesChanged {
		if e := m.service.Publish(next.Shares); e != nil {
			return e
		}
		m.serving = len(next.Shares) > 0
	}
	if len(add) == 1 && (!add[0].Authorized(m.offers) || time.Since(m.last) > 60*time.Second) {
		return errors.New("目标超出网关授权范围或网关已离线")
	}
	for _, o := range remove {
		if e := m.service.Route(m.room, o, false); e != nil {
			m.stop()
			return e
		}
		m.active = slices.DeleteFunc(m.active, func(v control.Offer) bool { return v == o })
	}
	for _, o := range add {
		if e := m.enable(o); e != nil {
			if len(remove) == 1 {
				if rollback := m.enable(remove[0]); rollback != nil {
					m.routeWarning = "原路由待恢复：" + rollback.Error()
					return errors.Join(e, rollback)
				}
			}
			return e
		}
	}
	m.plan = next
	m.routeWarning = ""
	return nil
}
