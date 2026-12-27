package identity

import (
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"os"
)

func Seal(data []byte) ([]byte, error)   { return protect(data, true) }
func Unseal(data []byte) ([]byte, error) { return protect(data, false) }
func Load(path string) (*ecdh.PrivateKey, error) {
	b, e := os.ReadFile(path)
	if e == nil {
		raw, e := protect(b, false)
		if e != nil {
			return nil, e
		}
		defer clear(raw)
		return ecdh.X25519().NewPrivateKey(raw)
	}
	if !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	k, e := ecdh.X25519().GenerateKey(rand.Reader)
	if e != nil {
		return nil, e
	}
	b, e = protect(k.Bytes(), true)
	if e != nil {
		return nil, e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return nil, e
	}
	_, e = f.Write(b)
	closeErr := f.Close()
	if e != nil {
		return nil, e
	}
	return k, closeErr
}
