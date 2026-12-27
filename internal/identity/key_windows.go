package identity

import (
	"errors"
	"golang.org/x/sys/windows"

	"os"
	"unsafe"
)

func ProfileDir() (string, error) { return os.UserCacheDir() }
func protect(b []byte, encrypt bool) ([]byte, error) {
	if len(b) == 0 || len(b) > 4096 {
		return nil, errors.New("invalid identity file")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	data := unsafe.Slice(out.Data, out.Size)
	defer clear(data)
	return append([]byte(nil), data...), nil
}
