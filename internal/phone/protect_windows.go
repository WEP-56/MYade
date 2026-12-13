package phone

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

// DPAPI binds the server identity and trust records to the current Windows
// account. Never fall back to a plaintext store on cryptographic failure.
func protect(b []byte, encrypt bool) ([]byte, error) {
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
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
func seal(b []byte) ([]byte, error)   { return protect(b, true) }
func unseal(b []byte) ([]byte, error) { return protect(b, false) }
