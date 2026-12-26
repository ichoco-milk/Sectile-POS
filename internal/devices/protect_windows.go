package devices

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// protect encrypts a secret so that only this user of Windows, in this PC, can read it.
func protect(secret []byte) ([]byte, error) {
	return convert(secret, func(in, out *windows.DataBlob) error {
		return windows.CryptProtectData(in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func unprotect(protected []byte) ([]byte, error) {
	return convert(protected, func(in, out *windows.DataBlob) error {
		return windows.CryptUnprotectData(in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func convert(content []byte, call func(in, out *windows.DataBlob) error) ([]byte, error) {
	if len(content) == 0 {
		return nil, windows.ERROR_INVALID_DATA
	}
	in := windows.DataBlob{Size: uint32(len(content)), Data: &content[0]}
	var out windows.DataBlob
	if err := call(&in, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
