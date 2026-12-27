package main

import (
	"netdock/internal/control"
	"testing"
)

func TestSignalAddress(t *testing.T) {
	for _, s := range []string{"0.0.0.0:9443", "127.0.0.1:443", "192.168.0.1:0"} {
		if _, e := endpoint(s); e == nil {
			t.Fatal(s)
		}
	}
	if _, e := endpoint("192.168.0.1:9443"); e != nil {
		t.Fatal(e)
	}
	if validateTicket(control.Ticket{Address: "192.168.0.1:9443", Root: []byte("bad")}) == nil {
		t.Fatal("invalid certificate accepted")
	}
}
