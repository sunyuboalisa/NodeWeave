package registry

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http/httptest"
	"netdock/internal/control"
	"netdock/internal/signalclient"
	"strings"
	"testing"
)

func TestLatencyRows(t *testing.T) {
	r := &Registry{Dir: t.TempDir(), Tokens: []string{control.Token(), control.Token(), control.Token()}}
	srv := httptest.NewTLSServer(r)
	defer srv.Close()
	keys := []string{}
	for range r.Tokens {
		k, _ := ecdh.X25519().GenerateKey(rand.Reader)
		keys = append(keys, base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()))
	}
	syncRow := func(i int, row map[int]int, recent ...string) control.Snapshot {
		ticket := control.Ticket{Address: strings.TrimPrefix(srv.URL, "https://"), Root: srv.Certificate().Raw, Token: r.Tokens[i]}
		s, e := signalclient.SyncLatency(ticket, context.Background(), keys[i], row, recent...)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	syncRow(2, map[int]int{})
	syncRow(1, map[int]int{3: 1234, 1: 23, 2: 9}, "10.66.0.3")
	s := syncRow(0, map[int]int{})
	if len(s.RTT) != 1 || s.RTT[0] != [3]int{2, 3, 1234} {
		t.Fatal(s.RTT)
	}
	syncRow(1, map[int]int{})
	if len(syncRow(0, map[int]int{}).RTT) != 0 {
		t.Fatal("stale RTT")
	}
}
