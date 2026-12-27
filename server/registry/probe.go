package registry

import (
	"net"
	"net/netip"
	"netdock/internal/control"
	"time"
)

type mapping struct {
	expected     netip.Addr
	nonce        string
	issued, seen time.Time
	addr         netip.AddrPort
}

// Issue a one-use random challenge over the authenticated HTTPS session.
// Only accept the UDP source observed by the coordinator, never a claimed port.
func (r *Registry) challenge(slot int, ip netip.Addr) string {
	if r.mappings == nil {
		r.mappings = map[int]mapping{}
	}
	m := r.mappings[slot]
	if m.expected != ip {
		m = mapping{expected: ip}
	}
	m.nonce = control.Token()
	m.issued = time.Now()
	r.mappings[slot] = m
	return m.nonce
}
func (r *Registry) observe(src netip.AddrPort, nonce string) {
	if len(nonce) != 43 || src.Port() == 0 {
		return
	}
	if r.set != nil {
		r.set.RLock()
		for _, child := range r.set.rooms {
			child.observe(src, nonce)
		}
		r.set.RUnlock()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, m := range r.mappings {
		if m.expected == src.Addr() && m.nonce == nonce && time.Since(m.issued) < 20*time.Second {
			m.addr = src
			m.nonce = ""
			m.seen = time.Now()
			r.mappings[i] = m
			return
		}
	}
}
func (r *Registry) endpoint(slot int, fallback string) string {
	if m, ok := r.mappings[slot]; ok && m.addr.IsValid() && time.Since(m.seen) < 45*time.Second {
		return m.addr.String()
	}
	return fallback
}
func (r *Registry) ServeProbes(c *net.UDPConn) error {
	var buf [64]byte
	for {
		n, src, e := c.ReadFromUDPAddrPort(buf[:])
		if e != nil {
			return e
		}
		if n == 47 && string(buf[:4]) == "ND01" {
			r.observe(src, string(buf[4:n]))
		}
	}
}

// ObserveForwarded handles a probe from the authenticated Windows loopback bridge.
func (r *Registry) ObserveForwarded(src netip.AddrPort, nonce string) { r.observe(src, nonce) }
