package control

import (
	"encoding/json"
	"testing"
)

func TestPausedProfile(t *testing.T) {
	p := Plan{Shares: []Share{{CIDR: "10.1.1.1/32"}}, Routes: []Offer{{CIDR: "10.1.2.0/24"}}, PausedShares: []Share{{CIDR: "10.1.3.0/24"}}, PausedRoutes: []Offer{{CIDR: "10.1.4.0/24"}}}
	raw, _ := json.Marshal(p)
	var q Plan
	if json.Unmarshal(raw, &q) != nil || len(q.PausedRoutes) != 1 || len(q.PausedShares) != 1 {
		t.Fatal("paused configuration lost")
	}
	live := q.Enabled()
	if len(live.Shares) != 1 || len(live.Routes) != 1 || len(live.PausedRoutes)+len(live.PausedShares) != 0 {
		t.Fatal("wrong runtime rules")
	}
}
