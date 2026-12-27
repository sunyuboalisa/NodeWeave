package registry

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"netdock/internal/control"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Registry struct {
	domains    map[int]string
	shares     map[int][]control.Share
	Policy     control.CreationPolicy
	names      map[string]string
	ServerIP   netip.Addr
	AdminToken string
	set        *roomSet
	room       control.Room
	members    sync.RWMutex
	mappings   map[int]mapping
	Dir        string
	Tokens     []string
	mu         sync.Mutex
	started    time.Time
	active     map[int]control.Node
	reports    map[int]map[int]bool
	latency    map[int]map[int]int
}

func (r *Registry) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	if r.route(w, q) {
		return
	}
	r.members.RLock()
	defer r.members.RUnlock()
	if q.Method != "POST" || q.URL.Path != "/v1/sync" {
		http.NotFound(w, q)
		return
	}
	slot := 0
	for i, t := range r.Tokens {
		if len(t) >= 32 && subtle.ConstantTimeCompare([]byte("Bearer "+t), []byte(q.Header.Get("Authorization"))) == 1 {
			slot = i + 1
		}
	}
	if slot == 0 || slot > 254 {
		w.WriteHeader(401)
		return
	}
	key, e := io.ReadAll(http.MaxBytesReader(w, q.Body, 64))
	raw, err := base64.StdEncoding.Strict().DecodeString(string(key))
	host, _, _ := net.SplitHostPort(q.RemoteAddr)
	ip, _ := netip.ParseAddr(host)
	if e != nil || err != nil || len(raw) != 32 || raw[31] > 127 || bytes.Equal(raw, make([]byte, 32)) || base64.StdEncoding.EncodeToString(raw) != string(key) || !ip.Unmap().Is4() {
		w.WriteHeader(400)
		return
	}
	pub, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		w.WriteHeader(400)
		return
	}
	probe, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		w.WriteHeader(500)
		return
	}
	if _, err = probe.ECDH(pub); err != nil {
		w.WriteHeader(400)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active == nil {
		r.active = map[int]control.Node{}
		r.started = time.Now()
	}
	// During restart allow a live peer to survive until its own heartbeat arrives.
	bound := map[string]string{}
	// A token can only bind to one public key, even after server restarts.
	for i := range r.Tokens {
		path := filepath.Join(r.Dir, fmt.Sprintf("slot-%d.pub", i+1))
		old, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			w.WriteHeader(500)
			return
		}
		if i+1 != slot && time.Since(r.started) < 45*time.Second {
			bound[r.room.Address(i+1)] = string(old)
		}
		if (slot == i+1) != bytes.Equal(old, key) {
			w.WriteHeader(409)
			return
		}
	}
	path := filepath.Join(r.Dir, fmt.Sprintf("slot-%d.pub", slot))
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if os.WriteFile(path, key, 0600) != nil {
			w.WriteHeader(500)
			return
		}
	}
	now := time.Now().Unix()
	self := control.Node{string(key), r.room.Address(slot), net.JoinHostPort(ip.Unmap().String(), strconv.Itoa(51820+r.room.ID)), now}
	r.active[slot] = self
	r.advertise(slot, q.Header.Get("X-NetDock-control.Share"))
	if r.reports == nil {
		r.reports = make(map[int]map[int]bool)
	}
	r.reports[slot] = map[int]bool{}
	offset := int(r.room.Subnet().Addr().As4()[3])
	report := q.Header.Get("X-NetDock-Recent")
	for _, v := range strings.Split(report, ",") {
		if n, e := strconv.Atoi(v); e == nil && n > offset && n-offset <= len(r.Tokens) && n-offset != slot {
			r.reports[slot][n-offset] = true
		}
	}
	out := control.Snapshot{MultiRoutes: true, Domains: r.domainMap(), Routing: true, RoomName: r.room.Name, Names: r.names, RoomID: r.room.ID, CIDR: r.room.Subnet().String(), Retain: bound, Local: self.IP, Peers: []control.Node{}}
	if q.Header.Get("X-NetDock-Probe") == "1" {
		out.Probe = r.challenge(slot, ip.Unmap())
	}
	for i := range r.Tokens {
		if p, ok := r.active[i+1]; ok && i+1 != slot && now-p.Seen < 60 {
			p.Seen = 0
			p.Endpoint = r.endpoint(i+1, p.Endpoint)
			out.Peers = append(out.Peers, p)
			r.offer(i+1, p, self.Key, &out)
		}
	}
	if r.latency == nil {
		r.latency = make(map[int]map[int]int)
	}
	delete(r.latency, slot)
	if q.Header.Get("X-NetDock-RTT") != "" {
		var row map[int]int
		if raw := q.Header.Get("X-NetDock-RTT"); len(raw) <= 8192 && json.Unmarshal([]byte(raw), &row) == nil {
			r.latency[slot] = map[int]int{}
			for dst, us := range row {
				dst -= offset
				if r.reports[slot][dst] && us > 0 && us <= 3000000 {
					r.latency[slot][dst] = us
				}
			}
		}
		for src, values := range r.latency {
			if src == slot || now-r.active[src].Seen >= 35 {
				continue
			}
			for dst, us := range values {
				if now-r.active[dst].Seen < 60 {
					out.RTT = append(out.RTT, [3]int{src + offset, dst + offset, us})
				}
			}
		}
	}
	// Show remote edges only when both active members report a recent handshake.
	if report != "" {
		for i, set := range r.reports {
			if i == slot || now-r.active[i].Seen >= 60 {
				continue
			}
			for j := range set {
				if i < j && j != slot && r.reports[j][i] && now-r.active[j].Seen < 60 {
					out.Links = append(out.Links, [2]int{i + offset, j + offset})
				}
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
