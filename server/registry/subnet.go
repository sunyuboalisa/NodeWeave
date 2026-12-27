package registry

import (
	"fmt"
	"net/netip"
	"netdock/internal/control"
)

func (r *Registry) available(p netip.Prefix) bool {
	if p.Overlaps(netip.MustParsePrefix(control.DefaultCIDR(0))) || p.Contains(r.ServerIP) {
		return false
	}
	for _, c := range r.set.rooms {
		if p.Overlaps(c.room.Subnet()) {
			return false
		}
	}
	return true
}
func (r *Registry) allocate(requested string) string {
	if requested != "" {
		p, e := control.ParseSubnet(requested)
		if e != nil || !r.available(p) {
			return ""
		}
		return p.String()
	}
	for i := 1; i <= 254; i++ {
		p := netip.MustParsePrefix(control.DefaultCIDR(i))
		if r.available(p) {
			return p.String()
		}
	}
	for i := 1; i <= 254; i++ {
		p := netip.MustParsePrefix(fmt.Sprintf("10.67.%d.0/24", i))
		if r.available(p) {
			return p.String()
		}
	}
	return ""
}
