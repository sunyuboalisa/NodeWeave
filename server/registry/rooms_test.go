package registry

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"netdock/internal/control"
	"netdock/internal/signalclient"
	"strings"
	"testing"
)

func TestIndependentRooms(t *testing.T) {
	ctx := context.Background()
	root := &Registry{AdminToken: control.Token(), Dir: t.TempDir(), Tokens: []string{control.Token(), control.Token()}}
	if e := root.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewTLSServer(root)
	defer srv.Close()
	admin := control.Ticket{Address: strings.TrimPrefix(srv.URL, "https://"), Token: root.AdminToken, Root: srv.Certificate().Raw}
	other := admin
	other.Token = root.Tokens[0]
	if _, e := signalclient.RoomRequest(other, ctx, "rooms", "bad"); e == nil {
		t.Fatal("unprivileged create")
	}
	if _, e := signalclient.RoomRequest(admin, ctx, "admin/check", ""); e != nil {
		t.Fatal(e)
	}
	if _, e := signalclient.Sync(admin, ctx, "bad"); e == nil {
		t.Fatal("admin should not sync")
	}
	admin.Token = "owner." + control.Token()
	makeRoom := func(name string) control.Room {
		v, e := signalclient.RoomRequest(admin, ctx, "rooms", name)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	a, b := makeRoom("home"), makeRoom("work")
	if a.ID == b.ID || a.Code == b.Code || makeRoom("home") != a {
		t.Fatal("room identity")
	}
	enroll := func(room control.Room, secret string) control.Ticket {
		v := admin
		v.Token = room.Code
		info, e := signalclient.RoomRequest(v, ctx, "join", secret)
		if e != nil || info != room {
			t.Fatal(info.ID, e)
		}
		v.Token = fmt.Sprintf("%d.%s", room.ID, secret)
		return v
	}
	secret := control.Token()
	a1 := enroll(a, secret)
	enroll(a, secret)
	a2 := enroll(a, control.Token())
	b1 := enroll(b, control.Token())
	bad := admin
	bad.Token = a.Code
	if _, e := signalclient.RoomRequest(bad, ctx, "join", control.Token()); e == nil {
		t.Fatal("capacity ignored")
	}
	pub := func() string {
		k, _ := ecdh.X25519().GenerateKey(rand.Reader)
		return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
	}
	k1, k2, k3 := pub(), pub(), pub()
	sync := func(v control.Ticket, k string) control.Snapshot {
		s, e := signalclient.Sync(v, ctx, k)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	x := sync(a1, k1)
	y := sync(b1, k3)
	if x.Local != "10.66.1.1" || y.Local != "10.66.2.1" || len(y.Peers) != 0 {
		t.Fatal("subnet leak")
	}
	root.observe(netip.MustParseAddrPort("127.0.0.1:53211"), x.Probe)
	s := sync(a2, k2)
	if len(s.Peers) != 1 || s.Peers[0].Key != k1 || s.Peers[0].Endpoint != "127.0.0.1:53211" {
		t.Fatal("incorrect peers or UDP mapping")
	}
	if len(sync(b1, k3).Peers) != 0 || len(sync(other, pub()).Peers) != 0 {
		t.Fatal("peer leak")
	}
	swapped := a1
	swapped.Token = "2." + secret
	if _, e := signalclient.Sync(swapped, ctx, k1); e == nil {
		t.Fatal("cross-room credential")
	}
	if _, e := signalclient.Sync(a1, ctx, k2); e == nil {
		t.Fatal("key mismatch accepted")
	}
	srv.CloseClientConnections()
	restarted := &Registry{Dir: root.Dir, Tokens: root.Tokens}
	if e := restarted.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	srv2 := httptest.NewTLSServer(restarted)
	defer srv2.Close()
	a2.Address = strings.TrimPrefix(srv2.URL, "https://")
	a2.Root = srv2.Certificate().Raw
	if sync(a2, k2).Local != "10.66.1.2" {
		t.Fatal("lost membership")
	}
}
