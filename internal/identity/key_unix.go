//go:build linux || darwin

package identity

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

func ProfileDir() (string, error) { return os.UserConfigDir() }

// Local user-only wrapping key. Never copy Windows identities into Linux.
func protect(b []byte, encrypt bool) ([]byte, error) {
	dir, e := ProfileDir()
	if e != nil {
		return nil, e
	}
	path := filepath.Join(dir, "NetDock", "wrapping.key")
	key, e := os.ReadFile(path)
	if encrypt && errors.Is(e, os.ErrNotExist) {
		key = make([]byte, 32)
		rand.Read(key)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		_, e = f.Write(key)
		ce := f.Close()
		if e == nil {
			e = ce
		}
	}
	if e != nil {
		return nil, e
	}
	defer clear(key)
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	a, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return nil, e
	}
	if encrypt {
		return a.Seal(nil, nil, b, nil), nil
	}
	return a.Open(nil, nil, b, nil)
}
