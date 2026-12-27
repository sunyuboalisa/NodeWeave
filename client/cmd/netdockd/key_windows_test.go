package main

import (
	"context"
	"netdock/internal/local"
	"netdock/internal/tunnel"
	"testing"
)

func TestRejectMissingIdentity(t *testing.T) {
	m := manager{ctx: context.Background()}
	if _, e := m.handle(local.Message{Action: "start", Request: tunnel.Request{Role: "mesh"}}); e == nil {
		t.Fatal("accepted missing key")
	}
	if st, e := m.handle(local.Message{Action: "status"}); e != nil || st.Running {
		t.Fatal("unexpected session")
	}
}
