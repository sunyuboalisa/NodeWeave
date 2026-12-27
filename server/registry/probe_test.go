package registry

import (
	"net/netip"
	"testing"
)

func TestProbe(t *testing.T) {
	r := new(Registry)
	addr := netip.MustParseAddrPort("192.0.2.1:45678")
	nonce := r.challenge(1, addr.Addr())
	r.observe(netip.MustParseAddrPort("192.0.2.2:45678"), nonce)
	if r.endpoint(1, "") != "" {
		t.Fatal("accepted different IP")
	}
	r.observe(addr, nonce)
	r.observe(netip.MustParseAddrPort("192.0.2.1:1111"), nonce)
	if r.endpoint(1, "") != addr.String() {
		t.Fatal("invalid mapping or replay")
	}
}
