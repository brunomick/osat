// firmar firma el SHA256SUMS de una Release con la clave privada de osat (ed25519), para que el
// actualizador (internal/updater, verify.go) instale solo lo que publicó el autor. Lo corre el workflow
// de release:
//
//	OSAT_SIGNING_KEY=<clave> go run ./internal/updater/firmar dist/SHA256SUMS   # escribe dist/SHA256SUMS.sig
//
// Para crear un par de claves nuevo (una sola vez; la clave pública va en verify.go):
//
//	go run ./internal/updater/firmar -nueva archivo-de-la-clave-privada
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "firmar:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 2 && args[0] == "-nueva" {
		return newKey(args[1])
	}
	if len(args) != 1 {
		return errors.New("uso: firmar SHA256SUMS  |  firmar -nueva archivo-de-la-clave-privada")
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("OSAT_SIGNING_KEY")))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("OSAT_SIGNING_KEY tiene que tener la clave privada (la semilla de 32 bytes en base64)")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	sig := ed25519.Sign(ed25519.NewKeyFromSeed(seed), data)
	return os.WriteFile(args[0]+".sig", []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0o644)
}

// newKey guarda la clave privada en path (sin mostrarla) e imprime la pública.
func newKey(path string) error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // nunca pisa una clave existente
	if err != nil {
		return err
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(priv.Seed()) + "\n"); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Println("clave pública:", base64.StdEncoding.EncodeToString(pub))
	return nil
}
