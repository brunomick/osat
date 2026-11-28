package store

import "osat/internal/dpapi"

// La clave de las credenciales de los sitios (credvault.go) se guarda protegida con DPAPI: solo la puede abrir
// la misma cuenta de Windows en esta PC.

var keyEntropy = []byte("osat-site-credentials")

func protectKey(key []byte) ([]byte, error) { return dpapi.Protect(key, keyEntropy) }

func unprotectKey(b []byte) ([]byte, error) { return dpapi.Unprotect(b, keyEntropy) }
