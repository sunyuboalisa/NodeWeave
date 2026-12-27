package tunnel

import (
	"net/netip"
	"testing"
)

func TestMappingGateways(t *testing.T) {
	real := netip.MustParsePrefix("192.168.88.0/24")
	blocked := []netip.Prefix{real}
	if p, e := choosePrefix(real, "", "x", nil); e != nil || p != real {
		t.Fatal(p, e)
	}
	for _, bad := range []string{real.String(), "10.12.0.0/16", "8.8.8.0/24"} {
		if _, e := choosePrefix(real, bad, "x", blocked); e == nil {
			t.Fatal(bad)
		}
	}
	r := &routedTun{local: netip.MustParseAddr("10.66.1.1")}
	for i, ip := range []string{"10.66.1.2", "10.66.1.3"} {
		p, e := choosePrefix(real, []string{"", "10.250.21.0/24"}[i], ip, blocked)
		if e != nil || p == real {
			t.Fatal(p, e)
		}
		blocked = append(blocked, p)
		r.maps = append(r.maps, mapping{real, p, netip.MustParseAddr(ip)})
	}
	for _, m := range r.maps {
		alias := m.alias.Addr().Next().Next()
		for _, proto := range []byte{6, 17} {
			b := make([]byte, 41)
			b[0] = 69
			b[9] = proto
			b[3] = 41
			b[32] = 80
			b[40] = 11
			copy(b[12:], r.local.AsSlice())
			copy(b[16:], alias.AsSlice())
			pkt := r.outbound(b)
			if addr(pkt, 16) != m.peer || addr(pkt[20:], 16).String() != "192.168.88.2" || checksum(pkt[:20], 0) != 0 {
				t.Fatal("wrong gateway")
			}
			inner := pkt[20:]
			copy(inner[12:], inner[16:20])
			copy(inner[16:], r.local.AsSlice())
			got := r.inbound(envelope(inner, m.peer, r.local, reply))
			if got == nil || addr(got, 12) != alias || checksum(got[:20], 0) != 0 || checksum(got[20:], uint32(^checksum(got[12:20], 0))+21+uint32(proto)) != 0 {
				t.Fatal("bad reply")
			}
			if r.inbound(envelope(inner, netip.MustParseAddr("10.66.1.4"), r.local, reply)) != nil {
				t.Fatal("wrong peer")
			}
		}
	}

}
