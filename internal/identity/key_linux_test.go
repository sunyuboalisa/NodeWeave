package identity

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxIdentity(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	if err := os.Mkdir(filepath.Join(d, "NetDock"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(d, "NetDock", "test.key")
	a, e := Load(path)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Load(path)
	if e != nil || !a.Equal(b) {
		t.Fatal("unstable device key", e)
	}
	for _, p := range []string{path, filepath.Join(d, "NetDock", "wrapping.key")} {
		s, e := os.Stat(p)
		if e != nil || s.Mode().Perm() != 0600 {
			t.Fatal("unsafe permissions", e)
		}
	}
	data, _ := os.ReadFile(path)
	if bytes.Contains(data, a.Bytes()) {
		t.Fatal("plaintext key")
	}
	data[0] ^= 1
	if _, e := Unseal(data); e == nil {
		t.Fatal("corrupt key accepted")
	}
}
