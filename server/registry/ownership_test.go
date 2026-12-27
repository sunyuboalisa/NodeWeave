package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"netdock/internal/control"
	"netdock/internal/signalclient"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreationOwnership(t *testing.T) {
	r := &Registry{Dir: t.TempDir(), AdminToken: control.Token(), Tokens: make([]string, 4), Policy: control.CreationPolicy{Limit: 1}}
	if e := r.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	s := httptest.NewTLSServer(r)
	defer s.Close()
	ctx := context.Background()
	a := control.Ticket{Address: strings.TrimPrefix(s.URL, "https://"), Root: s.Certificate().Raw, Token: "owner." + control.Token()}
	b := a
	b.Token = "owner." + control.Token()
	m, e := signalclient.RoomRequest(a, ctx, "rooms", "home")
	if e != nil || m.Owner != control.OwnerID(a.Token) {
		t.Fatal(e)
	}
	if _, e = signalclient.RoomRequest(b, ctx, "rooms", "home"); e == nil {
		t.Fatal("name disclosed invite")
	}
	if _, e = signalclient.RoomRequest(a, ctx, "rooms", "more"); e == nil {
		t.Fatal("ignored limit")
	}
	data, e := os.ReadFile(filepath.Join(r.Dir, "room-1", "room.json"))
	if e != nil || bytes.Contains(data, []byte(a.Token)) {
		t.Fatal("secret in metadata")
	}
	if e = r.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	secret := control.Token()
	member := a
	member.Token = m.Code
	if _, e = signalclient.RoomRequest(member, ctx, "join", secret); e != nil {
		t.Fatal(e)
	}
	edit := func(token, action string) error {
		q := a
		q.Token = token
		raw, _ := json.Marshal(control.RoomChange{ID: m.ID, Code: m.Code, PreviousName: m.Name, PreviousCIDR: m.CIDR, Name: "safe", CIDR: m.CIDR, Confirm: m.Name})
		_, e := signalclient.RoomRequest(q, ctx, "rooms/"+action, string(raw))
		return e
	}
	for _, tok := range []string{r.AdminToken, b.Token, m.Code, m.Owner, "owner." + m.Owner, "1." + secret} {
		for _, action := range []string{"update", "destroy"} {
			if edit(tok, action) == nil {
				t.Fatal("unauthorized", action)
			}
		}
	}
	if e = edit(a.Token, "update"); e != nil {
		t.Fatal(e)
	}
	m.Name = "safe"
	if e = edit(a.Token, "destroy"); e != nil {
		t.Fatal(e)
	}
	r.Policy.Mode = "authorized"
	r.Policy.Allowed = []string{control.OwnerID(a.Token)}
	if _, e = signalclient.RoomRequest(b, ctx, "rooms", "blocked"); e == nil {
		t.Fatal("unauthorized device")
	}
	if _, e = signalclient.RoomRequest(a, ctx, "rooms", "allowed"); e != nil {
		t.Fatal(e)
	}
	r.Policy.Mode = "private"
	if _, e = signalclient.RoomRequest(b, ctx, "rooms", "priv"); e == nil {
		t.Fatal("private")
	}
	if _, e = signalclient.CreateOwned(b, ctx, "rooms", "priv", r.AdminToken); e != nil {
		t.Fatal(e)
	}
	if !canManage(control.Room{}, r.AdminToken, r.AdminToken) || canManage(control.Room{}, a.Token, r.AdminToken) {
		t.Fatal("legacy")
	}
}
