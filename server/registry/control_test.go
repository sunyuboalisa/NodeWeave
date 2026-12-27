package registry

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http/httptest"
	"netdock/internal/control"
	"netdock/internal/signalclient"
	"strings"
	"testing"
)

func TestHTTPSRegistry(t *testing.T) {
	r := &Registry{Dir: t.TempDir(), Tokens: []string{control.Token(), control.Token(), control.Token()}}
	srv := httptest.NewTLSServer(r)
	defer srv.Close()
	ticket := control.Ticket{Address: strings.TrimPrefix(srv.URL, "https://"), Root: srv.Certificate().Raw}
	ctx := context.Background()
	keys := []string{}
	for i, token := range r.Tokens {
		b := make([]byte, 32)
		rand.Read(b)
		b[31] &= 127
		keys = append(keys, base64.StdEncoding.EncodeToString(b))
		ticket.Token = token
		out, e := signalclient.Sync(ticket, ctx, keys[i])
		if e != nil || len(out.Peers) != i {
			t.Fatal(e, len(out.Peers))
		}
	}
	ticket.Token = control.Token()
	if _, e := signalclient.Sync(ticket, ctx, keys[0]); e == nil {
		t.Fatal("accepted unknown token")
	}
	ticket.Token = r.Tokens[0]
	if _, e := signalclient.Sync(ticket, ctx, keys[1]); e == nil {
		t.Fatal("allowed reassignment")
	}
	out, e := signalclient.Sync(ticket, ctx, keys[0])
	if e != nil || len(out.Peers) != 2 || out.Local != "10.66.0.1" {
		t.Fatal(e)
	}
	ticket.Token = r.Tokens[1]
	if _, e = signalclient.Sync(ticket, ctx, keys[1], "10.66.0.3"); e != nil {
		t.Fatal(e)
	}
	ticket.Token = r.Tokens[0]
	if one, e := signalclient.Sync(ticket, ctx, keys[0]); e != nil || len(one.Links) != 0 {
		t.Fatal("unconfirmed edge")
	}
	ticket.Token = r.Tokens[2]
	if _, e = signalclient.Sync(ticket, ctx, keys[2], "10.66.0.2"); e != nil {
		t.Fatal(e)
	}
	ticket.Token = r.Tokens[0]
	if both, e := signalclient.Sync(ticket, ctx, keys[0]); e != nil || len(both.Links) != 1 || both.Links[0] != [2]int{2, 3} {
		t.Fatal("missing mutual edge")
	}
}
