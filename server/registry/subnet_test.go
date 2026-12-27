package registry

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"netdock/internal/control"
	"netdock/internal/signalclient"
	"strings"
	"testing"
)

func TestCustomSubnetAndNames(t *testing.T) {
	ctx := context.Background()
	r := &Registry{AdminToken: control.Token(), Dir: t.TempDir(), Tokens: make([]string, 16)}
	if e := r.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewTLSServer(r)
	defer srv.Close()
	admin := control.Ticket{Address: strings.TrimPrefix(srv.URL, "https://"), Token: "owner." + control.Token(), Root: srv.Certificate().Raw}
	create := func(name, cidr string) (control.Room, error) {
		return signalclient.RoomRequest(admin, ctx, "rooms/cidr", fmt.Sprintf("{\"Name\":%q,\"CIDR\":%q}", name, cidr))
	}
	m, e := create("test", "192.168.81.128/30")
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"10.66.0.0/24", "192.168.81.0/24", "10.8.1.1/24", "8.8.8.0/24", "172.20.0.0/31", "10.1.2.0/33"} {
		if _, e := create("bad", v); e == nil {
			t.Fatal(v)
		}
	}
	share := admin
	share.Token = m.Code
	var users [2]control.Ticket
	var keys [2]string
	for i := range users {
		k, _ := ecdh.X25519().GenerateKey(rand.Reader)
		keys[i] = base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
		s := control.Token()
		if _, e = signalclient.RoomRequest(share, ctx, "join", s); e != nil {
			t.Fatal(e)
		}
		users[i] = admin
		users[i].Token = fmt.Sprintf("%d.%s", m.ID, s)
		v, e := signalclient.Sync(users[i], ctx, keys[i])
		if e != nil || v.Local != fmt.Sprintf("192.168.81.%d", 129+i) {
			t.Fatal(v.Local, e)
		}
	}
	if _, e = signalclient.RoomRequest(share, ctx, "join", control.Token()); e == nil {
		t.Fatal("broadcast assigned")
	}
	if _, e = signalclient.RoomRequest(share, ctx, "nickname", "fake"); e == nil {
		t.Fatal("shared code renamed device")
	}
	if _, e = signalclient.RoomRequest(users[0], ctx, "nickname", "书房电脑"); e != nil {
		t.Fatal(e)
	}
	a, b := "192.168.81.129", "192.168.81.130"
	change := func(tk control.Ticket, ip, name, old string, ok bool) {
		t.Helper()
		raw, _ := json.Marshal(control.DNSChange{ID: m.ID, Code: m.Code, IP: ip, Label: name, Previous: old})
		_, err := signalclient.RoomRequest(tk, ctx, "domain", string(raw))
		if (err == nil) != ok {
			t.Fatalf("%s %s %v", ip, name, err)
		}
	}
	change(share, a, "bad", "", false)
	change(users[1], a, "bad", "", false)
	change(users[0], a, "node-5", "", false)
	change(users[0], a, "Home", "", true)
	change(users[1], b, "home", "", false)
	change(admin, a, "stale", "", false)
	change(admin, a, "nas", "home", true)
	change(users[1], a, "", "nas", false)
	change(users[1], b, "studio", "", true)
	change(users[1], b, "", "studio", true)
	signalclient.SyncLatency(users[0], ctx, keys[0], map[int]int{130: 900}, b)
	v, e := signalclient.SyncLatency(users[1], ctx, keys[1], map[int]int{}, a)
	if e != nil || v.Domains[a] != "nas" || v.Domains[b] != "" || v.Names[a] != "书房电脑" || v.Names[b] != "" || len(v.RTT) != 1 || v.RTT[0] != [3]int{129, 130, 900} {
		t.Fatal(v.Names, v.RTT, e)
	}
	restart := &Registry{Dir: r.Dir, Tokens: r.Tokens}
	if e = restart.LoadRooms(); e != nil || restart.set.rooms[m.ID].domainMap()[a] != "nas" || restart.set.rooms[m.ID].names[a] != "书房电脑" {
		t.Fatal("restart", e)
	}
	if _, e = signalclient.RoomRequest(users[0], ctx, "nickname", ""); e != nil {
		t.Fatal(e)
	}
	v, e = signalclient.Sync(users[1], ctx, keys[1])
	if e != nil || v.Names[a] != "" {
		t.Fatal(e)
	}
}
