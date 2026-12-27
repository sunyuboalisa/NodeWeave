//go:build dev && signaltest

package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net"
	"net/http"
	"netdock/internal/control"
	"os"
	"testing"
	"time"
)

func TestManagedSignal(t *testing.T) {
	t.Setenv("NETDOCK_COORDINATOR", "1")
	t.Setenv("NETDOCK_MANAGE_VITE", "1")
	closeSession, e := startFrontend()
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if closeSession != nil {
			closeSession()
		}
	}()
	var ticket control.Ticket
	b, e := os.ReadFile("../network/invite-1.json")
	if e != nil {
		t.Fatal(e)
	}
	if json.Unmarshal(b, &ticket) != nil {
		t.Fatal("invalid invite")
	}
	cert, e := x509.ParseCertificate(ticket.Root)
	if e != nil {
		t.Fatal(e)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	c := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}, DisableKeepAlives: true}}
	res, e := c.Post("https://"+ticket.Address+"/v1/sync", "text/plain", nil)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal(res.Status)
	}
	t.Log("TLS verified; no-token request:", res.Status)
	closeSession()
	closeSession = nil
	for _, addr := range []string{ticket.Address, "127.0.0.1:5173"} {
		for i := 0; i < 40; i++ {
			conn, e := net.DialTimeout("tcp", addr, 100*time.Millisecond)
			if e != nil {
				break
			}
			conn.Close()
			if i == 39 {
				t.Fatal("still listening", addr)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}
