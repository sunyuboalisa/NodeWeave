package registry

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"netdock/internal/control"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

type roomSet struct {
	sync.RWMutex
	rooms map[int]*Registry
}

func (r *Registry) LoadRooms() error {
	if err := r.loadPolicy(); err != nil {
		return err
	}
	if err := defaults(&r.Policy); err != nil {
		return err
	}
	r.set = &roomSet{rooms: map[int]*Registry{}}
	for i := 1; i <= 254; i++ {
		dir := filepath.Join(r.Dir, fmt.Sprintf("room-%d", i))
		raw, e := os.ReadFile(filepath.Join(dir, "room.json"))
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		var meta control.Room
		if json.Unmarshal(raw, &meta) != nil || meta.ID != i || (meta.Owner != "" && !control.ValidID(meta.Owner)) || len(meta.Code) != 43 {
			return fmt.Errorf("invalid room %d", i)
		}
		if meta.CIDR == "" {
			meta.CIDR = control.DefaultCIDR(i)
		}
		if p, e := control.ParseSubnet(meta.CIDR); e != nil || !r.available(p) {
			return fmt.Errorf("网络 %d 网段无效或重叠", i)
		}
		child := &Registry{Dir: dir, room: meta, Tokens: make([]string, meta.Capacity(len(r.Tokens)))}
		for j := range child.Tokens {
			b, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("member-%d", j+1)))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil || len(b) != 43 {
				return fmt.Errorf("invalid room %d member %d", i, j+1)
			}
			child.Tokens[j] = fmt.Sprintf("%d.%s", i, b)
		}
		if e := child.readDomains(); e != nil {
			return e
		}
		if e := child.readNames(); e != nil {
			return e
		}
		r.set.rooms[i] = child
	}
	return nil
}
func matches(a, b string) bool {
	return len(b) >= 32 && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func (r *Registry) route(w http.ResponseWriter, q *http.Request) bool {
	if r.set == nil {
		return false
	}
	if q.URL.Path == "/v1/creation" && q.Method == "GET" {
		r.set.RLock()
		defer r.set.RUnlock()
		json.NewEncoder(w).Encode(control.CreationPolicy{Mode: r.Policy.Mode, Limit: r.Policy.Limit})
		return true
	}
	token, ok := strings.CutPrefix(q.Header.Get("Authorization"), "Bearer ")
	if !ok {
		w.WriteHeader(401)
		return true
	}
	switch q.URL.Path {
	case "/v1/domain":
		r.changeDomain(w, q, token)
		return true
	case "/v1/rooms/update", "/v1/rooms/destroy":
		r.manageRoom(w, q, token)
		return true
	case "/v1/rooms/info":
		if q.Method != "POST" {
			w.WriteHeader(405)
			return true
		}
		r.set.RLock()
		defer r.set.RUnlock()
		for _, c := range r.set.rooms {
			if matches(token, c.room.Code) {
				json.NewEncoder(w).Encode(c.room)
				return true
			}
		}
		w.WriteHeader(410)
		return true
	case "/v1/rooms", "/v1/rooms/cidr", "/v1/admin/check":
		if q.Method != "POST" || (q.URL.Path == "/v1/admin/check" && !matches(token, r.AdminToken)) {
			w.WriteHeader(403)
			return true
		}
		if q.URL.Path == "/v1/admin/check" {
			w.WriteHeader(204)
			return true
		}
		owner := control.OwnerID(token)
		r.set.RLock()
		allowed := r.canCreate(owner, q.Header.Get("X-NetDock-Admin"))
		r.set.RUnlock()
		if !allowed {
			w.WriteHeader(403)
			return true
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, q.Body, 512))
		name := strings.TrimSpace(string(b))
		cidr := ""
		if q.URL.Path == "/v1/rooms/cidr" {
			var spec struct{ Name, CIDR string }
			if json.Unmarshal(b, &spec) != nil {
				w.WriteHeader(400)
				return true
			}
			name = strings.TrimSpace(spec.Name)
			cidr = strings.TrimSpace(spec.CIDR)
			if _, err := control.ParseSubnet(cidr); err != nil {
				w.WriteHeader(400)
				return true
			}
		}
		if e != nil || name == "" || len([]rune(name)) > 32 || strings.ContainsAny(name, "\r\n\x00") {
			w.WriteHeader(400)
			return true
		}
		r.set.Lock()
		defer r.set.Unlock()
		if !r.canCreate(owner, q.Header.Get("X-NetDock-Admin")) {
			w.WriteHeader(403)
			return true
		}
		count := 0
		for _, child := range r.set.rooms {
			if child.room.Owner == owner {
				count++
			}
			if child.room.Name == name {
				if child.room.Owner != owner {
					w.WriteHeader(409)
					return true
				}
				if cidr != "" && cidr != child.room.CIDR {
					w.WriteHeader(409)
					return true
				}
				json.NewEncoder(w).Encode(child.room)
				return true
			}
		}
		if count >= r.Policy.Limit {
			w.WriteHeader(429)
			return true
		}
		for i := 1; i <= 254; i++ {
			if r.set.rooms[i] != nil {
				continue
			}
			dir := filepath.Join(r.Dir, fmt.Sprintf("room-%d", i))
			prefix := r.allocate(cidr)
			if prefix == "" {
				w.WriteHeader(409)
				return true
			}
			m := control.Room{Owner: owner, ID: i, Name: name, Code: control.Token(), CIDR: prefix}
			raw, _ := json.Marshal(m)
			if os.MkdirAll(dir, 0700) != nil || writeNew(filepath.Join(dir, "room.json"), raw) != nil {
				w.WriteHeader(500)
				return true
			}
			r.set.rooms[i] = &Registry{Dir: dir, room: m, Tokens: make([]string, m.Capacity(len(r.Tokens)))}
			json.NewEncoder(w).Encode(m)
			return true
		}
		w.WriteHeader(422)
		return true
	case "/v1/join":
		if q.Method != "POST" {
			w.WriteHeader(405)
			return true
		}
		r.set.RLock()
		defer r.set.RUnlock()
		for _, child := range r.set.rooms {
			if matches(token, child.room.Code) {
				child.enroll(w, q)
				return true
			}
		}
		w.WriteHeader(403)
		return true
	case "/v1/sync", "/v1/nickname":
		prefix, _, found := strings.Cut(token, ".")
		if !found {
			return false
		}
		id, e := strconv.Atoi(prefix)
		r.set.RLock()
		child := r.set.rooms[id]
		defer r.set.RUnlock()
		if e != nil || child == nil {
			w.WriteHeader(401)
			return true
		}
		if q.URL.Path == "/v1/nickname" {
			child.rename(w, q, token)
		} else {
			child.ServeHTTP(w, q)
		}
		return true
	}
	return false
}
func writeNew(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".room-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func (r *Registry) enroll(w http.ResponseWriter, q *http.Request) {
	b, e := io.ReadAll(http.MaxBytesReader(w, q.Body, 43))
	if e != nil || len(b) != 43 || strings.Trim(string(b), "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") != "" {
		w.WriteHeader(400)
		return
	}
	token := fmt.Sprintf("%d.%s", r.room.ID, b)
	r.members.Lock()
	defer r.members.Unlock()
	free := -1
	for i, t := range r.Tokens {
		if matches(token, t) {
			json.NewEncoder(w).Encode(r.room)
			return
		}
		if t == "" && free < 0 {
			free = i
		}
	}
	if free < 0 {
		w.WriteHeader(422)
		return
	}
	if writeNew(filepath.Join(r.Dir, fmt.Sprintf("member-%d", free+1)), b) != nil {
		w.WriteHeader(500)
		return
	}
	r.Tokens[free] = token
	json.NewEncoder(w).Encode(r.room)
}
