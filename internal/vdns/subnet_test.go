package vdns

import (
	"net/netip"
	"testing"
)

func TestSubnetDNS(t *testing.T) {
	var z Zone
	z.SetSubnets(1, []Subnet{{netip.MustParsePrefix("192.168.88.0/24"), netip.MustParsePrefix("10.200.1.0/24"), netip.MustParseAddr("10.66.1.2")}})
	name := "ip-192-168-88-2.via-2.n1.netdock"
	if z.lookupSubnet(name) != "10.200.1.2" || z.lookupSubnet("ip-192-168-88-2.via-3.n1.netdock") != "" {
		t.Fatal("scope")
	}
	z.SetSubnets(1, nil)
	if z.lookupSubnet(name) != "" {
		t.Fatal("stale")
	}
}
