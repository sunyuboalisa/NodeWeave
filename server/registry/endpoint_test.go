package registry

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net"
	"net/http/httptest"
	"netdock/internal/control"
	"netdock/internal/signalclient"
	"strings"
	"testing"
	"time"
)

func TestEndpointExchange(t *testing.T) {
	reg := &Registry{Dir: t.TempDir(), Tokens: []string{control.Token(), control.Token()}}
	h := httptest.NewTLSServer(reg)
	defer h.Close()
	dst, e := net.ResolveUDPAddr("udp4", h.Listener.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	// Windows can reserve the TCP test port for UDP. Request a free UDP port separately.
	dst.Port = 0
	udp, e := net.ListenUDP("udp4", dst)
	if e != nil {
		t.Fatal(e)
	}
	defer udp.Close()
	dst = udp.LocalAddr().(*net.UDPAddr)
	go reg.ServeProbes(udp)
	ticket := control.Ticket{Address: strings.TrimPrefix(h.URL, "https://"), Token: reg.Tokens[0], Root: h.Certificate().Raw}
	pub := func() string {
		k, e := ecdh.X25519().GenerateKey(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
	}
	snap, e := signalclient.Sync(ticket, context.Background(), pub())
	if e != nil {
		t.Fatal(e)
	}
	c, e := net.DialUDP("udp4", nil, dst)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.Write([]byte("ND01" + snap.Probe)); e != nil {
		t.Fatal(e)
	}
	ticket.Token = reg.Tokens[1]
	key := pub()
	for i := 0; i < 20; i++ {
		next, e := signalclient.Sync(ticket, context.Background(), key)
		if e != nil {
			t.Fatal(e)
		}
		if len(next.Peers) == 1 && next.Peers[0].Endpoint == c.LocalAddr().String() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("observed UDP mapping did not reach peer")
}
