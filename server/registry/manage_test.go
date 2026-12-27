package registry

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"netdock/internal/control"
	"netdock/internal/signalclient"
	"strings"
	"testing"
)

func TestRoomLifecycle(t *testing.T) {
	ctx := context.Background()
	root := &Registry{Dir: t.TempDir(), AdminToken: control.Token(), Tokens: make([]string, 6)}
	if e := root.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewTLSServer(root)
	defer srv.Close()
	admin := control.Ticket{Address: strings.TrimPrefix(srv.URL, "https://"), Root: srv.Certificate().Raw, Token: "owner." + control.Token()}
	create := func(name string) control.Room {
		v, e := signalclient.RoomRequest(admin, ctx, "rooms", name)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	a, b := create("one"), create("two")
	shared := admin
	shared.Token = a.Code
	var first control.Ticket
	for i := 0; i < 3; i++ {
		secret := control.Token()
		if _, e := signalclient.RoomRequest(shared, ctx, "join", secret); e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			first = shared
			first.Token = fmt.Sprintf("%d.%s", a.ID, secret)
		}
	}
	key, _ := ecdh.X25519().GenerateKey(rand.Reader)
	pub := base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
	if _, e := signalclient.Sync(first, ctx, pub); e != nil {
		t.Fatal(e)
	}
	if _, e := signalclient.RoomRequest(first, ctx, "nickname", "device"); e != nil {
		t.Fatal(e)
	}
	change := func(auth control.Ticket, old control.Room, name, cidr, confirm string) (control.Room, error) {
		raw, _ := json.Marshal(control.RoomChange{ID: old.ID, Code: old.Code, PreviousName: old.Name, PreviousCIDR: old.CIDR, Name: name, CIDR: cidr, Confirm: confirm})
		action := "rooms/update"
		if confirm != "" {
			action = "rooms/destroy"
		}
		return signalclient.RoomRequest(auth, ctx, action, string(raw))
	}
	for _, v := range []struct {
		auth                control.Ticket
		name, cidr, confirm string
	}{
		{first, "new", a.CIDR, ""}, {shared, "", "", a.Name}, {admin, b.Name, a.CIDR, ""}, {admin, "ok", b.CIDR, ""}, {admin, "ok", "10.88.0.0/30", ""}, {admin, "", "", "wrong"},
	} {
		if _, e := change(v.auth, a, v.name, v.cidr, v.confirm); e == nil {
			t.Fatal("invalid operation accepted")
		}
	}
	renamed, e := change(admin, a, "new", a.CIDR, "")
	if e != nil || renamed.Code != a.Code {
		t.Fatal(e)
	}
	if _, e = change(admin, a, "", "", a.Name); e == nil {
		t.Fatal("stale confirmation")
	}
	updated, e := change(admin, renamed, "new", "10.88.0.128/28", "")
	if e != nil {
		t.Fatal(e)
	}
	s, e := signalclient.Sync(first, ctx, pub)
	if e != nil || s.RoomName != "new" || s.Local != "10.88.0.129" || s.Names[s.Local] != "device" {
		t.Fatal(s.Local, e)
	}
	reload := func() *Registry {
		x := &Registry{Dir: root.Dir, Tokens: root.Tokens}
		if e := x.LoadRooms(); e != nil {
			t.Fatal(e)
		}
		return x
	}
	if reload().set.rooms[a.ID].names[s.Local] != "device" {
		t.Fatal("lost name")
	}
	if _, e = change(admin, updated, "", "", updated.Name); e != nil {
		t.Fatal(e)
	}
	if reload().set.rooms[a.ID] != nil || reload().set.rooms[b.ID] == nil {
		t.Fatal("wrong network deleted")
	}
	if _, e = signalclient.Sync(first, ctx, pub); !errors.Is(e, control.ErrRoomGone) {
		t.Fatal("not revoked", e)
	}
	if _, e = signalclient.RoomRequest(shared, ctx, "join", control.Token()); e == nil {
		t.Fatal("old invitation accepted")
	}
	next := create(updated.Name)
	if next.ID != a.ID || next.Code == a.Code {
		t.Fatal("reuse")
	}
	if _, e = change(admin, updated, "", "", updated.Name); !errors.Is(e, control.ErrRoomGone) {
		t.Fatal("stale request applied to new room")
	}
}
