package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"netdock/internal/control"
	"netdock/internal/signalclient"
	"netdock/server/registry"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConsole(t *testing.T) {
	r := &registry.Registry{Dir: t.TempDir(), AdminToken: control.Token(), Tokens: make([]string, 4)}
	legacy := control.Room{ID: 1, Name: "legacy", CIDR: "10.66.1.0/24", Code: control.Token()}
	dir := filepath.Join(r.Dir, "room-1")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(legacy)
	if e := os.WriteFile(filepath.Join(dir, "room.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	if e := r.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	s := httptest.NewTLSServer(withConsole(r, "example"))
	defer s.Close()
	owner := control.Ticket{Address: strings.TrimPrefix(s.URL, "https://"), Root: s.Certificate().Raw, Token: "owner." + control.Token()}
	room, e := signalclient.RoomRequest(owner, context.Background(), "rooms", "mine")
	if e != nil {
		t.Fatal(e)
	}
	call := func(path, key string, body any, status int) []byte {
		t.Helper()
		data, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", s.URL+"/admin/"+path, bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		res, e := s.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != status {
			t.Fatalf("%s status %d", path, res.StatusCode)
		}
		for _, secret := range []string{r.AdminToken, legacy.Code, room.Code, owner.Token} {
			if bytes.Contains(b, []byte(secret)) {
				t.Fatal("secret exposure")
			}
		}
		return b
	}
	call("login", room.Code, nil, 401)
	call("overview", r.AdminToken, nil, 401)
	var v struct{ Session string }
	json.Unmarshal(call("login", r.AdminToken, nil, 200), &v)
	var d registry.Overview
	json.Unmarshal(call("overview", v.Session, nil, 200), &d)
	if len(d.Networks) != 2 || !d.Networks[0].Legacy || d.Networks[1].Legacy {
		t.Fatal("overview")
	}
	call("policy", v.Session, control.CreationPolicy{Mode: "open", Limit: -1}, 400)
	call("policy", v.Session, control.CreationPolicy{Mode: "private", PrivateID: room.Owner, Limit: 2}, 204)
	call("destroy", v.Session, control.RoomChange{ID: room.ID, Code: room.Code, PreviousName: room.Name, PreviousCIDR: room.CIDR, Confirm: room.Name}, 403)
	m := control.RoomChange{ID: 1, Code: d.Networks[0].Revision, PreviousName: legacy.Name, PreviousCIDR: legacy.CIDR, Name: "updated", CIDR: legacy.CIDR}
	call("update", v.Session, m, 204)
	m.PreviousName = m.Name
	call("destroy", v.Session, m, 400)
	m.Confirm = m.Name
	call("destroy", v.Session, m, 204)
	call("logout", v.Session, nil, 204)
	call("overview", v.Session, nil, 401)
	fresh := &registry.Registry{Dir: r.Dir, Tokens: make([]string, 4)}
	if e := fresh.LoadRooms(); e != nil || fresh.Policy.PrivateID != room.Owner || fresh.Policy.Mode != "private" || len(fresh.Overview().Networks) != 1 {
		t.Fatal("restart", e)
	}
}
