package registry

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"netdock/internal/control"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func (r *Registry) manageRoom(w http.ResponseWriter, q *http.Request, token string) {
	r.changeRoom(w, q, token, false)
}
// Hold the set lock through the commit. Sync, enrollment, probes and nickname
// changes hold its read lock, so none can write into a reused room directory.
func (r *Registry) changeRoom(w http.ResponseWriter, q *http.Request, token string, legacy bool) {
	if q.Method != "POST" {
		w.WriteHeader(403)
		return
	}
	var v control.RoomChange
	if json.NewDecoder(http.MaxBytesReader(w, q.Body, 2048)).Decode(&v) != nil {
		w.WriteHeader(400)
		return
	}
	r.set.Lock()
	defer r.set.Unlock()
	c := r.set.rooms[v.ID]
	if legacy && c != nil {
		if c.room.Owner != "" || !matches(v.Code, revision(c.room)) {
			w.WriteHeader(403)
			return
		}
		v.Code = c.room.Code
	}
	if c == nil || !matches(v.Code, c.room.Code) {
		w.WriteHeader(410)
		return
	}
	if !canManage(c.room, token, r.AdminToken) {
		w.WriteHeader(403)
		return
	}
	if v.PreviousName != c.room.Name || v.PreviousCIDR != c.room.CIDR {
		w.WriteHeader(412)
		return
	}
	if q.URL.Path == "/v1/rooms/destroy" {
		if v.Confirm != c.room.Name {
			w.WriteHeader(400)
			return
		}
		// Atomically retire all slot files before permitting ID reuse.
		retired := filepath.Join(r.Dir, ".retired-"+control.Token())
		if os.Rename(c.Dir, retired) != nil {
			w.WriteHeader(500)
			return
		}
		delete(r.set.rooms, v.ID)
		if os.RemoveAll(retired) != nil {
			w.WriteHeader(507)
			return
		}
		w.WriteHeader(204)
		return
	}
	next := c.room
	next.Name = strings.TrimSpace(v.Name)
	next.CIDR = strings.TrimSpace(v.CIDR)
	p, e := control.ParseSubnet(next.CIDR)
	if e != nil || next.Name == "" || !utf8.ValidString(next.Name) || len([]rune(next.Name)) > 32 || strings.ContainsAny(next.Name, "\r\n\x00") {
		w.WriteHeader(400)
		return
	}
	if p.Contains(r.ServerIP) || p.Overlaps(netip.MustParsePrefix(control.DefaultCIDR(0))) {
		w.WriteHeader(409)
		return
	}
	for _, other := range r.set.rooms {
		if other != c && (other.room.Name == next.Name || other.room.Subnet().Overlaps(p)) {
			w.WriteHeader(409)
			return
		}
	}
	size := next.Capacity(len(r.Tokens))
	for i, t := range c.Tokens {
		if i >= size && t != "" {
			w.WriteHeader(422)
			return
		}
	}
	changed := next.CIDR != c.room.CIDR
	if changed {
		if err := c.storeNames(c.names); err != nil {
			w.WriteHeader(500)
			return
		}
	}
	raw, _ := json.Marshal(next)
	if writeNew(filepath.Join(c.Dir, "room.json"), raw) != nil {
		w.WriteHeader(500)
		return
	}
	if changed {
		names := map[string]string{}
		for i := 1; i <= size; i++ {
			if n := c.names[c.room.Address(i)]; n != "" {
				names[next.Address(i)] = n
			}
		}
		tokens := make([]string, size)
		copy(tokens, c.Tokens)
		c.Tokens = tokens
		c.names = names
		c.active = nil
		c.shares = nil
		c.reports = nil
		c.latency = nil
		c.mappings = nil
	}
	c.room = next
	if legacy {
		w.WriteHeader(204)
		return
	}
	json.NewEncoder(w).Encode(next)
}
