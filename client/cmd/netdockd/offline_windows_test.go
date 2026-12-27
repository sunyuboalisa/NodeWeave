package main

import (
	"errors"
	"netdock/internal/control"
	"netdock/internal/tunnel"
	"testing"
	"time"
)

func TestOffline(t *testing.T) {
	now := time.Now()
	m := manager{ticket: &control.Ticket{}, last: now}
	m.failed(errors.New("timeout"), now.Add(2*time.Hour))
	if m.ticket == nil || m.warning == "" {
		t.Fatal("lost offline session")
	}
	m.failed(errors.New("timeout"), now.Add(24*time.Hour))
	if m.ticket != nil {
		t.Fatal("expired")
	}
	m.ticket = &control.Ticket{}
	m.failed(control.ErrDenied, now)
	if m.ticket != nil {
		t.Fatal("rejected")
	}
}
func TestRestartRetention(t *testing.T) {
	snap := control.Snapshot{Retain: map[string]string{"a": "1", "b": "2", "c": "3"}}
	retainLive(&snap, []tunnel.Peer{{IP: "a", Key: "1", Handshake: 999}, {IP: "b", Key: "1", Handshake: 999}, {IP: "c", Key: "3", Handshake: 500}}, 1000)
	if len(snap.Peers) != 1 || snap.Peers[0].IP != "a" {
		t.Fatal(snap.Peers)
	}
}
