package main

import (
	"context"
	"net/http/httptest"
	"netdock/internal/control"
	"netdock/internal/signalclient"
	"netdock/server/registry"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolatedCreator(t *testing.T) *App {
	a := &App{ctx: context.Background(), invite: filepath.Join(t.TempDir(), "invite.json")}
	a.once.Do(func() {})
	return a
}
func TestIsolatedCreator(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if e := os.Mkdir(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "NetDock"), 0700); e != nil {
		t.Fatal(e)
	}
	r := &registry.Registry{Dir: t.TempDir(), Tokens: make([]string, 4), AdminToken: control.Token()}
	if e := r.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	s := httptest.NewTLSServer(r)
	defer s.Close()
	server := control.Ticket{Address: strings.TrimPrefix(s.URL, "https://"), Root: s.Certificate().Raw}
	p, e := policy(context.Background(), server)
	if e != nil || p.Mode != "open" || p.Limit != 8 {
		t.Fatal(p, e)
	}
	a, b := isolatedCreator(t), isolatedCreator(t)
	owner, e := a.creator(server, true)
	if e != nil {
		t.Fatal(e)
	}
	room, e := signalclient.CreateOwned(owner, a.ctx, "rooms", "owned", "")
	if e != nil {
		t.Fatal(e)
	}
	server.Token = room.Code
	m := membership{ID: room.ID, Shared: server, Owner: room.Owner}
	if _, e = a.managementTicket(m); e != nil {
		t.Fatal(e)
	}
	if _, e = b.creator(server, true); e != nil {
		t.Fatal(e)
	}
	if _, e = b.managementTicket(m); e == nil {
		t.Fatal("other device granted ownership")
	}
	if control.OwnerID(m.Shared.Token) != "" {
		t.Fatal("invite includes management token")
	}
}
func TestLiveCreationSettings(t *testing.T) {
	addr := os.Getenv("NETDOCK_TEST_CREATION_ENDPOINT")
	if addr == "" {
		t.Skip()
	}
	a := isolatedCreator(t)
	preview, e := a.TestServer(addr)
	if e != nil || preview.Mode != "open" {
		t.Fatal(preview.Mode, e)
	}
	if _, e = a.SaveServer(addr, "invalid"); e == nil {
		t.Fatal("wrong pin")
	}
	s, e := a.SaveServer(addr, preview.Fingerprint)
	if e != nil || !s.Ready {
		t.Fatal(e)
	}
	got, e := a.CreationSettings()
	if e != nil || got.Address != addr || !got.Ready {
		t.Fatal(e)
	}
	t.Log("verified", got.Address, preview.Mode, preview.Limit)
}
