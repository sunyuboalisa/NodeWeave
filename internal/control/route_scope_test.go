package control

import "testing"

func TestOfferScope(t *testing.T) {
	a := Offer{"192.168.88.0/24", "peer", "10.1.1.2", "tcp", "443", ""}
	for cidr, want := range map[string]bool{a.CIDR: true, "192.168.88.2/32": true, "192.168.89.2/32": false, "192.168.88.0/23": false, "bad": false} {
		b := a
		b.CIDR = cidr
		if b.Authorized([]Offer{a}) != want {
			t.Fatal(cidr)
		}
		b.Key = "other"
		if b.Authorized([]Offer{a}) {
			t.Fatal("key")
		}
		b.Key = a.Key
		b.Ports = "*"
		if b.Authorized([]Offer{a}) {
			t.Fatal("ports")
		}
	}
}
