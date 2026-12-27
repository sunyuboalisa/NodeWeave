package registry

import (
	"encoding/json"
	"netdock/internal/control"
	"slices"
)

func (r *Registry) advertise(slot int, raw string) {
	if r.shares == nil {
		r.shares = map[int][]control.Share{}
	}
	delete(r.shares, slot)
	var a []control.Share
	if len(raw) > 0 && len(raw) <= 12288 && json.Unmarshal([]byte(raw), &a) == nil && control.ValidateShares(a, r.room.Subnet()) == nil {
		r.shares[slot] = a
	}
}
func (r *Registry) offer(slot int, peer control.Node, key string, out *control.Snapshot) {
	for _, s := range r.shares[slot] {
		if slices.Contains(s.Members, key) {
			out.Offers = append(out.Offers, control.Offer{s.CIDR, peer.Key, peer.IP, s.Protocol, s.Ports, ""})
		}
	}
}
