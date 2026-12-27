package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"io"
	"net/http"
	"netdock/internal/control"
	"netdock/server/registry"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

type console struct {
	r        *registry.Registry
	addr     string
	started  time.Time
	mu       sync.Mutex
	sessions map[string]time.Time
}

func withConsole(r *registry.Registry, addr string) http.Handler {
	m := http.NewServeMux()
	c := &console{r: r, addr: addr, started: time.Now(), sessions: map[string]time.Time{}}
	m.Handle("/admin/", c)
	m.Handle("/", r)
	return m
}
func (c *console) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if q.TLS == nil {
		w.WriteHeader(403)
		return
	}
	path := strings.TrimPrefix(q.URL.Path, "/admin/")
	if q.Method == "GET" {
		if path == "" {
			path = "index.html"
		}
		mime := map[string]string{"index.html": "text/html", "app.css": "text/css", "app.js": "text/javascript"}[path]
		if mime == "" {
			w.WriteHeader(404)
			return
		}
		h.Set("Content-Type", mime+"; charset=utf-8")
		b, _ := assets.ReadFile("web/" + path)
		w.Write(b)
		return
	}
	if q.Method != "POST" || q.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(405)
		return
	}
	if origin := q.Header.Get("Origin"); origin != "" && origin != "https://"+q.Host {
		w.WriteHeader(403)
		return
	}
	h.Set("Content-Type", "application/json")
	key, ok := strings.CutPrefix(q.Header.Get("Authorization"), "Bearer ")
	if !ok || len(key) != 43 {
		w.WriteHeader(401)
		return
	}
	now := time.Now()
	c.mu.Lock()
	for k, t := range c.sessions {
		if !now.Before(t) {
			delete(c.sessions, k)
		}
	}
	if path == "login" {
		if subtle.ConstantTimeCompare([]byte(key), []byte(c.r.AdminToken)) != 1 {
			c.mu.Unlock()
			w.WriteHeader(401)
			return
		}
		if len(c.sessions) >= 64 {
			c.mu.Unlock()
			w.WriteHeader(429)
			return
		}
		id := control.Token()
		c.sessions[id] = now.Add(30 * time.Minute)
		c.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]string{"session": id})
		return
	}
	_, valid := c.sessions[key]
	if path == "logout" {
		delete(c.sessions, key)
	}
	c.mu.Unlock()
	if !valid {
		w.WriteHeader(401)
		return
	}
	switch path {
	case "logout":
		w.WriteHeader(204)
	case "overview":
		json.NewEncoder(w).Encode(struct {
			registry.Overview
			Address string
			Uptime  int64
		}{c.r.Overview(), c.addr, int64(time.Since(c.started).Seconds())})
	case "policy":
		var p control.CreationPolicy
		dec := json.NewDecoder(http.MaxBytesReader(w, q.Body, 16384))
		dec.DisallowUnknownFields()
		if dec.Decode(&p) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(c.r.SavePolicy(p))
	case "update", "destroy":
		q.URL.Path = "/v1/rooms/" + path
		c.r.ManageLegacy(w, q)
	default:
		w.WriteHeader(404)
	}
}
