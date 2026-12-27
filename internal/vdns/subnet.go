package vdns

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"strings"
)

type Subnet struct {
	Real, Access netip.Prefix
	Gateway      netip.Addr
}

func (z *Zone) SetSubnets(id int, routes []Subnet) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.routes == nil {
		z.routes = map[int][]Subnet{}
	}
	if len(routes) == 0 {
		delete(z.routes, id)
	} else {
		z.routes[id] = routes
	}
}
func (z *Zone) lookupSubnet(name string) string {
	first, rest, ok := strings.Cut(name, ".")
	if !ok || !strings.HasPrefix(first, "ip-") {
		return ""
	}
	ip, e := netip.ParseAddr(strings.ReplaceAll(first[3:], "-", "."))
	if e != nil || !ip.Is4() {
		return ""
	}
	for room, list := range z.routes {
		for _, r := range list {
			if !r.Real.Contains(ip) || rest != fmt.Sprintf("via-%d.n%d.netdock", r.Gateway.As4()[3], room) {
				continue
			}
			var a [4]byte
			binary.BigEndian.PutUint32(a[:], binary.BigEndian.Uint32(ip.AsSlice())^binary.BigEndian.Uint32(r.Real.Addr().AsSlice())^binary.BigEndian.Uint32(r.Access.Addr().AsSlice()))
			return netip.AddrFrom4(a).String()
		}
	}
	return ""
}
