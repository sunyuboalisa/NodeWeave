package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"net"
	"net/http/httptest"
	"netdock/internal/control"
	"netdock/internal/local"
	"netdock/server/registry"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowsTwoRooms(t *testing.T) {
	if os.Getenv("NETDOCK_LIVE_ROOM_TEST") != "1" {
		t.Skip()
	}
	r := &registry.Registry{AdminToken: control.Token(), Dir: t.TempDir(), Tokens: []string{control.Token(), control.Token()}}
	if e := r.LoadRooms(); e != nil {
		t.Fatal(e)
	}
	ip := os.Getenv("NETDOCK_TEST_ADDRESS")
	server := httptest.NewUnstartedServer(r)
	server.Listener.Close()
	l, e := net.Listen("tcp4", ip+":0")
	if e != nil {
		t.Fatal(e)
	}
	server.Listener = l
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cert := &x509.Certificate{SerialNumber: big.NewInt(5), NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP(ip)}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.StartTLS()
	defer server.Close()
	// Bind the temporary TLS server to the LAN address using a certificate with a matching SAN.
	ticket := control.Ticket{Address: strings.TrimPrefix(server.URL, "https://"), Root: server.Certificate().Raw}
	a := &App{ctx: context.Background(), invite: filepath.Join(t.TempDir(), "invite.json")}
	a.once.Do(func() {})
	if e := saveJSON(a.serverFile(), ticket); e != nil {
		t.Fatal(e)
	}
	for i := 1; i <= 2; i++ {
		st, e := local.Call(local.Message{Action: "room-status", Room: i})
		if e != nil || st.Running || !st.Multi {
			t.Fatal("cannot run live test", e)
		}
	}
	for i := 1; i <= 2; i++ {
		id, e := a.CreateRoomCIDR(fmt.Sprintf("isolated-%d", i), fmt.Sprintf("10.217.%d.128/28", i))
		if e != nil || id != i {
			t.Fatal(id, e)
		}
		defer a.SetRoom(id, false)
		code, e := a.RoomCode(id)
		if e != nil {
			t.Fatal(e)
		}
		if n, e := a.JoinRoom(code); e != nil || n != id {
			t.Fatal(n, e)
		}
	}
	rows, e := a.Rooms()
	if e != nil || len(rows) != 2 {
		t.Fatal(e)
	}
	for _, v := range rows {
		t.Log(v.State.LocalIP, v.State.Warning)
		if v.State.LocalIP != fmt.Sprintf("10.217.%d.129", v.ID) || !v.State.Running || !adapterHas(v.ID, v.State.LocalIP) || strings.Contains(v.State.Warning, "51821") {
			t.Fatal(v.State.Warning)
		}
		c, e := net.Listen("tcp4", v.State.LocalIP+":51821")
		if e != nil {
			if conn, err := net.DialTimeout("tcp4", v.State.LocalIP+":51821", time.Second); err != nil {
				t.Fatal(e)
			} else {
				conn.Close()
			}
		} else {
			c.Close()
		}
	}
	if e = a.EditRoom(1, rows[0].Name, rows[0].CIDR, "renamed", "10.217.3.128/28"); e != nil {
		t.Fatal(e)
	}
	rows, e = a.Rooms()
	if e != nil || rows[0].State.LocalIP != "10.217.3.129" || rows[0].Name != "renamed" || !adapterHas(1, rows[0].State.LocalIP) {
		t.Fatal("edit failed", e)
	}
	t.Log("changed address", rows[0].State.LocalIP)
	if e = a.DestroyRoom(1, "renamed", rows[0].CIDR, "renamed"); e != nil {
		t.Fatal(e)
	}
	time.Sleep(300 * time.Millisecond)
	rows, e = a.Rooms()
	if e != nil || len(rows) != 1 || rows[0].ID != 2 || !rows[0].State.Running || !adapterHas(2, rows[0].State.LocalIP) {
		t.Fatal("stop isolation", e)
	}
}
