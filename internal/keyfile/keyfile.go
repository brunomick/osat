// Package keyfile guarda y lee las claves privadas que osat copia en su carpeta de datos (keys\, al importar un
// .osat que las trae). En Windows van protegidas con DPAPI, como la clave de las credenciales de los sitios: si
// alguien se lleva el disco (sin BitLocker), no las puede leer, también las que no tienen passphrase. Fuera de
// Windows quedan como siempre, solo legibles por la persona (0600), igual que las de ~/.ssh.
//
// Un archivo protegido empieza con magic; uno sin esa marca (una clave de ~/.ssh, o una copiada antes de esto) se
// lee tal cual, así que Read sirve para cualquier ruta de clave.
package keyfile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

	"osat/internal/dpapi"
	"osat/internal/i18n"
)

const magic = "osat-protected-key 1\n"

var entropy = []byte("osat-ssh-key")

// Seal devuelve lo que se guarda en el archivo de una clave: protegida en Windows, tal cual en el resto.
func Seal(key []byte) ([]byte, error) {
	if !dpapi.Available {
		return append([]byte(nil), key...), nil
	}
	p, err := dpapi.Protect(key, entropy)
	if err != nil {
		return nil, err
	}
	return append([]byte(magic), p...), nil
}

// Open devuelve la clave guardada en data (lo que dio Seal, o una clave sin proteger).
func Open(data []byte) ([]byte, error) {
	if !bytes.HasPrefix(data, []byte(magic)) {
		return data, nil
	}
	key, err := dpapi.Unprotect(data[len(magic):], entropy)
	if err != nil {
		// Vino de otra PC o cuenta, o el perfil de Windows se restauró: hay que volver a importarla.
		return nil, i18n.Err("keyfile.unreadable")
	}
	return key, nil
}

// Read lee la clave de path, abriéndola si está protegida.
func Read(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Open(data)
}

// Write guarda key en path, protegida (ver Seal), sin dejar nunca el archivo a medio escribir.
func Write(path string, key []byte) error {
	data, err := Seal(key)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// SealDir protege las claves de dir que todavía están sin proteger (las copiadas por versiones anteriores de osat).
// Osat la llama al arrancar con su carpeta keys\. Sin DPAPI no hace nada.
func SealDir(dir string) error {
	if !dpapi.Available {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) == ".tmp" {
			continue
		}
		p := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if bytes.HasPrefix(data, []byte(magic)) {
			continue
		}
		if err := Write(p, data); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
