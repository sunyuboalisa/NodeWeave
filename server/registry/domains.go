package registry

import (
	"encoding/json"
	"errors"
	"net/http"
	"netdock/internal/control"
	"netdock/internal/dnsname"
	"os"
	"path/filepath"
	"strings"
)

func (r *Registry) readDomains() error {
	raw, e := os.ReadFile(filepath.Join(r.Dir, "domains.json"))
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	return json.Unmarshal(raw, &r.domains)
}
func (r *Registry) domainMap() map[string]string {
	out := map[string]string{}
	for slot, v := range r.domains {
		if slot > 0 && slot <= len(r.Tokens) {
			out[r.room.Address(slot)] = v
		}
	}
	return out
}
func (r *Registry) changeDomain(w http.ResponseWriter, q *http.Request, token string) {
	var v control.DNSChange
	if q.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, q.Body, 1024)).Decode(&v) != nil {
		w.WriteHeader(400)
		return
	}
	r.set.RLock()
	defer r.set.RUnlock()
	c := r.set.rooms[v.ID]
	if c == nil || !matches(v.Code, c.room.Code) {
		w.WriteHeader(410)
		return
	}
	c.members.RLock()
	defer c.members.RUnlock()
	slot := 0
	for i, t := range c.Tokens {
		if t != "" && c.room.Address(i+1) == v.IP && (matches(token, t) || (c.room.Owner != "" && canManage(c.room, token, r.AdminToken))) {
			slot = i + 1
			break
		}
	}
	if slot == 0 {
		w.WriteHeader(403)
		return
	}
	name := strings.ToLower(strings.TrimSpace(v.Label))
	if name != "" && !dnsname.ValidLabel(name) {
		w.WriteHeader(400)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.domains[slot] != v.Previous {
		w.WriteHeader(412)
		return
	}
	next := map[int]string{}
	for i, s := range c.domains {
		if i != slot {
			next[i] = s
		}
	}
	if name != "" {
		for i, t := range c.Tokens {
			if i == slot || t == "" {
				continue
			}
			other := next[i+1]
			if other == "" {
				other = strings.ToLower(strings.TrimSpace(c.names[c.room.Address(i+1)]))
			}
			if other == name {
				w.WriteHeader(409)
				return
			}
		}
		next[slot] = name
	}
	raw, _ := json.Marshal(next)
	if writeNew(filepath.Join(c.Dir, "domains.json"), raw) != nil {
		w.WriteHeader(500)
		return
	}
	c.domains = next
	w.WriteHeader(204)
}
