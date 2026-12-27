package registry

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"netdock/internal/control"
	"os"
	"path/filepath"
	"strings"
)

func (r *Registry) storeNames(names map[string]string) error {
	bySlot := map[int]string{}
	for i := range r.Tokens {
		if s := names[r.room.Address(i+1)]; s != "" {
			bySlot[i+1] = s
		}
	}
	b, e := json.Marshal(bySlot)
	if e != nil {
		return e
	}
	return writeNew(filepath.Join(r.Dir, "names-by-slot.json"), b)
}
func (r *Registry) readNames() error {
	if b, err := os.ReadFile(filepath.Join(r.Dir, "names-by-slot.json")); err == nil {
		var bySlot map[int]string
		if e := json.Unmarshal(b, &bySlot); e != nil {
			return e
		}
		r.names = map[string]string{}
		for i, s := range bySlot {
			if i > 0 && i <= len(r.Tokens) {
				r.names[r.room.Address(i)] = s
			}
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	raw, e := os.ReadFile(filepath.Join(r.Dir, "nicknames.json"))
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	return json.Unmarshal(raw, &r.names)
}
func (r *Registry) rename(w http.ResponseWriter, q *http.Request, token string) {
	if q.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	r.members.RLock()
	defer r.members.RUnlock()
	slot := 0
	for i, v := range r.Tokens {
		if matches(token, v) {
			slot = i + 1
			break
		}
	}
	if slot == 0 {
		w.WriteHeader(403)
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, q.Body, 96))
	name := strings.TrimSpace(string(raw))
	if e != nil || !control.ValidName(name) {
		w.WriteHeader(400)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	next := map[string]string{}
	for ip, v := range r.names {
		next[ip] = v
	}
	ip := r.room.Address(slot)

	if name == "" {
		delete(next, ip)
	} else {
		next[ip] = name
	}
	if r.storeNames(next) != nil {
		w.WriteHeader(500)
		return
	}
	r.names = next
	w.WriteHeader(204)
}
