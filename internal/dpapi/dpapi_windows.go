// Package dpapi protege datos con DPAPI de Windows: solo los puede abrir la misma cuenta de Windows en esta PC.
// Fuera de Windows no hay DPAPI (ver dpapi_other.go).
package dpapi

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Available dice si en este sistema hay DPAPI.
const Available = true

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func takeBlob(out windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...)
}

// Protect cifra data. entropy separa los usos: lo protegido con una no se abre con otra.
func Protect(data, entropy []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(data), nil, blob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return takeBlob(out), nil
}

// Unprotect abre lo que cifró Protect con la misma entropy.
func Unprotect(data, entropy []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(data), nil, blob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return takeBlob(out), nil
}
