package main

import (
	"net"
	"testing"
)

func TestInterfaces(t *testing.T) {
	rows, err := (&App{}).Interfaces()
	if err != nil || rows == nil {
		t.Fatalf("invalid snapshot: %v", err)
	}
	for _, r := range rows {
		ip := net.ParseIP(r.IP)
		if ip.To4() == nil || ip.IsLoopback() || r.Name == "" {
			t.Error("invalid adapter")
		}
	}
	t.Logf("%d addresses", len(rows))
}
