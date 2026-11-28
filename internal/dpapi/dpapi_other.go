//go:build !windows

package dpapi

import "errors"

// Available dice si en este sistema hay DPAPI.
const Available = false

var errUnavailable = errors.New("DPAPI solo existe en Windows")

// Protect no hace nada fuera de Windows: quien llama mira Available y guarda los datos de otra forma.
func Protect(data, entropy []byte) ([]byte, error) { return nil, errUnavailable }

// Unprotect no puede abrir fuera de Windows lo que se protegió en Windows.
func Unprotect(data, entropy []byte) ([]byte, error) { return nil, errUnavailable }
