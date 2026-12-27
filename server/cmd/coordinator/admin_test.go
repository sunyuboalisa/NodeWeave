package main

import (
	"context"
	"netdock/internal/signalclient"
	"netdock/server/registry"

	"net/http/httptest"
	"netdock/internal/control"

	"strings"
	"testing"
)

func TestIndependentAdmin(t *testing.T) {
	r := &registry.Registry{AdminToken: control.Token(), Dir: t.TempDir(), Tokens: make([]string, 2)}
	if e := r.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewTLSServer(r)
	defer srv.Close()
	ticket := control.Ticket{Address: strings.TrimPrefix(srv.URL, "https://"), Token: r.AdminToken, Root: srv.Certificate().Raw}
	ticket.Token = "owner." + control.Token()
	room, e := signalclient.RoomRequest(ticket, context.Background(), "rooms", "separate")
	if e != nil {
		t.Fatal(e)
	}
	ticket.Token = room.Code
	if _, e = signalclient.RoomRequest(ticket, context.Background(), "admin/check", ""); e == nil {
		t.Fatal("shared code granted admin")
	}
}
