package identity

import (
	"bytes"

	"os"
	"path/filepath"
	"testing"
)

func TestPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test")
	a, e := Load(path)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Load(path)
	if e != nil || !a.Equal(b) {
		t.Fatal("identity changed", e)
	}
	blob, _ := os.ReadFile(path)
	if bytes.Contains(blob, a.Bytes()) {
		t.Fatal("plaintext identity")
	}
}
