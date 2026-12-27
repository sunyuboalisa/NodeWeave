package registry

import (
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"netdock/internal/control"
	"testing"
)

func TestSelectiveRoute(t *testing.T) {
	r := Registry{room: control.Room{ID: 1}}
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	raw, _ := json.Marshal([]control.Share{{"192.168.12.0/24", []string{key}, "tcp", "8080"}})
	r.advertise(1, string(raw))
	var out control.Snapshot
	r.offer(1, control.Node{}, "other", &out)
	if len(out.Offers) != 0 {
		t.Fatal("unauthorized offer")
	}
	r.offer(1, control.Node{}, key, &out)
	if len(out.Offers) != 1 {
		t.Fatal("missing offer")
	}
	r.advertise(1, "")
	r.offer(1, control.Node{}, key, &out)
	if len(out.Offers) != 1 {
		t.Fatal("stale offer")
	}
}
func TestRoutePolicy(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	key2 := base64.StdEncoding.EncodeToString(append([]byte{1}, make([]byte, 31)...))
	a := control.Share{"192.168.88.2/32", []string{key}, "tcp", "80,8080"}
	b := control.Share{"192.168.89.0/24", []string{key}, "udp", "53"}
	c := control.Share{a.CIDR, []string{key2}, "udp", "*"}
	block := netip.MustParsePrefix("10.66.1.0/24")
	if control.ValidateShares([]control.Share{a, b, c}, block) != nil || !a.Allows("tcp", 8080) || a.Allows("udp", 8080) || a.Allows("tcp", 81) || !c.Allows("udp", 42) {
		t.Fatal("policy")
	}
	for _, bad := range []control.Share{a, {"192.168.88.0/24", a.Members, "tcp", "*"}, {"10.66.1.4/32", a.Members, "both", "*"}, {"8.8.8.8/32", a.Members, "both", "*"}, {"192.168.12.1/32", a.Members, "tcp", "65536"}} {
		if control.ValidateShares([]control.Share{a, bad}, block) == nil {
			t.Fatal("accepted", bad)
		}
	}
	raw, _ := json.Marshal([]control.Share{a, b, c})
	r := Registry{room: control.Room{ID: 1}}
	r.advertise(1, string(raw))
	var out control.Snapshot
	r.offer(1, control.Node{}, key, &out)
	if len(out.Offers) != 2 || out.Offers[0].Ports != a.Ports || out.Offers[1].Protocol != "udp" {
		t.Fatal(out.Offers)
	}
}
