package registry

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"netdock/internal/control"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type NetworkSummary struct {
	ID, Members, Online, Capacity int
	Name, CIDR, Revision          string
	Legacy                        bool
}
type Overview struct {
	Networks []NetworkSummary
	Policy   control.CreationPolicy
	Capacity int
}

func revision(m control.Room) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(m.Code))) }
func (r *Registry) Overview() Overview {
	r.set.RLock()
	defer r.set.RUnlock()
	out := Overview{Policy: r.Policy, Capacity: len(r.Tokens), Networks: []NetworkSummary{}}
	now := time.Now().Unix()
	for id, c := range r.set.rooms {
		v := NetworkSummary{ID: id, Name: c.room.Name, CIDR: c.room.CIDR, Legacy: c.room.Owner == "", Capacity: len(c.Tokens)}
		if v.Legacy {
			v.Revision = revision(c.room)
		}
		c.members.RLock()
		c.mu.Lock()
		for i, t := range c.Tokens {
			if t != "" {
				v.Members++
				if now-c.active[i+1].Seen < 60 {
					v.Online++
				}
			}
		}
		c.mu.Unlock()
		c.members.RUnlock()
		out.Networks = append(out.Networks, v)
	}
	sort.Slice(out.Networks, func(i, j int) bool { return out.Networks[i].ID < out.Networks[j].ID })
	return out
}
func (r *Registry) policyFile() string { return filepath.Join(r.Dir, "creation-policy.json") }
func (r *Registry) loadPolicy() error {
	b, e := os.ReadFile(r.policyFile())
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	var p control.CreationPolicy
	if json.Unmarshal(b, &p) != nil || p.Mode == "" || p.Limit < 1 {
		return errors.New("invalid creation policy")
	}
	r.Policy = p
	return nil
}
func (r *Registry) SavePolicy(p control.CreationPolicy) int {
	if p.Mode == "" || p.Limit < 1 || len(p.Allowed) > 254 || defaults(&p) != nil {
		return 400
	}
	r.set.Lock()
	defer r.set.Unlock()
	b, _ := json.Marshal(p)
	if writeNew(r.policyFile(), b) != nil {
		return 500
	}
	r.Policy = p
	return 204
}

// Web sessions can only edit networks predating device ownership.
func (r *Registry) ManageLegacy(w http.ResponseWriter, q *http.Request) {
	r.changeRoom(w, q, r.AdminToken, true)
}
