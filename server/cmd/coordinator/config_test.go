package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	raw := `{"listenIP":"192.168.10.5","advertiseIP":"192.168.10.5","port":9443,"nodes":4,"dataDir":"dev"}`
	load := func(s string) (config, error) {
		if e := os.WriteFile(p, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
		return readConfig(p)
	}
	c, e := load(raw)
	if e != nil || c.DataDir != filepath.Join(dir, "dev") || c.address() != "192.168.10.5:9443" {
		t.Fatal(c, e)
	}
	if c.compatible(c.address(), 4) != nil || c.compatible(c.address(), 3) == nil || c.compatible("192.168.10.5:8443", 4) == nil {
		t.Fatal("mismatch not detected")
	}
	for _, s := range []string{raw + "{}", strings.Replace(raw, "9443", "0", 1), strings.Replace(raw, "9443", "65536", 1), strings.Replace(raw, "nodes", "node", 1), strings.ReplaceAll(raw, "192.168.10.5", "0.0.0.0"), strings.Replace(raw, ":4,", ":255,", 1)} {
		if _, err := load(s); err == nil {
			t.Fatal("accepted", s)
		}
	}
}

func TestStandalone(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "coordinator.exe")
	if out, e := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); e != nil {
		t.Fatal(string(out), e)
	}
	write := func(port string) {
		cfg := "{\"listenIP\":\"127.0.0.1\",\"advertiseIP\":\"192.168.1.10\",\"port\":" + port + ",\"nodes\":3,\"dataDir\":\"testnet\"}"
		if e := os.WriteFile(filepath.Join(dir, "coordinator.json"), []byte(cfg), 0600); e != nil {
			t.Fatal(e)
		}
	}
	run := func() error { cmd := exec.Command(exe, "-check-only"); cmd.Dir = t.TempDir(); return cmd.Run() }
	write("9443")
	if e := run(); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(dir, "testnet", "admin.json")
	if _, err := os.Stat(filepath.Join(dir, "testnet", "invite-1.json")); !os.IsNotExist(err) {
		t.Fatal("unexpected legacy dependency")
	}
	before, e := os.ReadFile(path)
	if e != nil || !bytes.Contains(before, []byte("192.168.1.10:9443")) {
		t.Fatal("wrong ticket", e)
	}
	if e := run(); e != nil {
		t.Fatal(e)
	}
	write("9555")
	if run() == nil {
		t.Fatal("accepted incompatible port")
	}
	after, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("ticket changed")
	}
}
