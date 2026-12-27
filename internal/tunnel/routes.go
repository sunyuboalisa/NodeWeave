package tunnel

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"netdock/internal/control"
	"slices"
	"sync"
)

var routeLock sync.Mutex

func (s *Service) Hosts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.live.(wireSession)
	if !ok || w.router == nil {
		return nil
	}
	var out []string
	for _, ip := range w.router.seen.list() {
		a, _ := netip.ParseAddr(ip)
		for _, o := range s.routes {
			p := accessPrefix(o)
			if p.Contains(a) {
				out = append(out, ip)
				break
			}
		}
	}
	w.router.mu.RLock()
	defer w.router.mu.RUnlock()
	for _, g := range w.router.gateways {
		out = append(out, g.seen.list()...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
func (s *Service) Publish(list []control.Share) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.live.(wireSession)
	if !ok || w.router == nil {
		return errors.New("网络未连接")
	}
	if e := control.ValidateShares(list, netip.MustParsePrefix(s.state.CIDR)); e != nil {
		return e
	}
	var next []*gateway
	defer func() {
		if next != nil {
			(&routedTun{gateways: next}).swap(nil)
		}
	}()
	for _, rule := range list {
		prefix, _ := control.ParseRoute(rule.CIDR)
		source, e := localSource(prefix)
		if e != nil {
			return e
		}
		if prefix.Bits() == 32 && source == prefix.Addr() {
			return errors.New("不能共享网关自身地址")
		}
		allowed := map[netip.Addr]bool{}
		for _, p := range s.state.Peers {
			if slices.Contains(rule.Members, p.Key) {
				allowed[netip.MustParseAddr(p.IP)] = true
			}
		}
		if len(allowed) == 0 {
			continue
		}
		for _, via := range []netip.Addr{{}, w.router.local} {
			g, e := newGateway(prefix, source, allowed, w.router.packets, via)
			if e != nil {
				return e
			}
			g.rule = rule
			next = append(next, g)
		}
	}
	w.router.swap(next)
	next = nil
	return nil
}
func (s *Service) Route(id int, o control.Offer, on bool, reserved ...netip.Addr) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	routeLock.Lock()
	defer routeLock.Unlock()
	w, ok := s.live.(wireSession)
	if !ok || w.router == nil {
		return errors.New("网络未连接")
	}
	prefix, e := control.ParseRoute(o.CIDR)
	if e != nil {
		return e
	}
	if on {
		blocked, e := occupied()
		if e != nil {
			return e
		}
		blocked = append(blocked, netip.MustParsePrefix(s.state.CIDR))
		for _, a := range reserved {
			if a.Is4() {
				blocked = append(blocked, netip.PrefixFrom(a, 32))
			}
		}
		for _, p := range s.state.Peers {
			a, _ := netip.ParseAddrPort(p.Endpoint)
			if a.Addr().Is4() {
				blocked = append(blocked, netip.PrefixFrom(a.Addr(), 32))
			}
		}
		for _, v := range s.routes {
			if v.Key == o.Key && prefix.Overlaps(netip.MustParsePrefix(v.CIDR)) {
				return errors.New("同一网关已接入重叠目标")
			}
			blocked = append(blocked, accessPrefix(v))
		}
		chosen, e := choosePrefix(prefix, o.Mapping, o.Key, blocked)
		if e != nil {
			return e
		}
		o.Mapping = ""
		if chosen != prefix {
			o.Mapping = chosen.String()
		}
		prefix = chosen
	} else {
		found := false
		for _, v := range s.routes {
			match := v
			match.Mapping = o.Mapping
			if match == o {
				o = v
				prefix = accessPrefix(v)
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	for _, p := range s.state.Peers {
		if o.Key != p.Key || p.IP != o.IP {
			continue
		}
		key, _ := base64.StdEncoding.DecodeString(p.Key)
		base := fmt.Sprintf("public_key=%x\nupdate_only=true\nreplace_allowed_ips=true\nallowed_ip=%s/32\n", key, p.IP)
		prev := base
		next := []control.Offer{}
		for _, v := range s.routes {
			if v.Key == p.Key && v.Mapping == "" {
				prev += "allowed_ip=" + v.CIDR + "\n"
			}
			if !on && o == v {
				continue
			}
			if v.Key == p.Key && v.Mapping == "" {
				base += "allowed_ip=" + v.CIDR + "\n"
			}
			next = append(next, v)
		}
		if !on {
			s.routes = next
			w.router.setMappings(next)
			err := systemRoute(id, prefix, false)
			if e = w.IpcSet(base); e != nil {
				return e
			}
			return err
		}
		if o.Mapping == "" {
			base += "allowed_ip=" + prefix.String() + "\n"
		}
		if e = w.IpcSet(base); e != nil {
			return e
		}
		if e = systemRoute(id, prefix, true); e != nil {
			w.IpcSet(prev)
			return e
		}
		s.routes = append(next, o)
		w.router.setMappings(s.routes)
		return nil
	}
	return errors.New("网关不在线")
}
