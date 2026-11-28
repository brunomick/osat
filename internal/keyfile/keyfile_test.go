package keyfile

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"osat/internal/dpapi"
)

const pem = "-----BEGIN OPENSSH PRIVATE KEY-----\nsecreto-sin-passphrase\n-----END OPENSSH PRIVATE KEY-----\n"

func TestWriteAndRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "id_ed25519-abcd")
	if err := Write(p, []byte(pem)); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	if dpapi.Available {
		// En el disco no queda la clave a la vista.
		if bytes.Contains(raw, []byte("secreto")) || !bytes.HasPrefix(raw, []byte(magic)) {
			t.Fatalf("en Windows tiene que quedar protegida: %q", raw)
		}
	} else if string(raw) != pem {
		t.Fatalf("fuera de Windows queda tal cual: %q", raw)
	}
	if got, err := Read(p); err != nil || string(got) != pem {
		t.Fatalf("Read = %q, %v", got, err)
	}
	if _, err := os.Stat(p + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("quedó el archivo temporal")
	}
}

// Una clave sin proteger (de ~/.ssh, o copiada por una versión anterior) se lee tal cual.
func TestReadPlain(t *testing.T) {
	p := filepath.Join(t.TempDir(), "id_rsa")
	os.WriteFile(p, []byte(pem), 0o600)
	if got, err := Read(p); err != nil || string(got) != pem {
		t.Fatalf("Read = %q, %v", got, err)
	}
}

// Un archivo protegido que no se puede abrir (otra PC o cuenta) da un error, no basura.
func TestReadUnreadable(t *testing.T) {
	p := filepath.Join(t.TempDir(), "id_rsa")
	os.WriteFile(p, []byte(magic+"esto no es DPAPI"), 0o600)
	if got, err := Read(p); err == nil {
		t.Fatalf("debería fallar, dio %q", got)
	}
}

// SealDir protege las claves sin proteger, deja como están las ya protegidas y lo que no es un archivo.
func TestSealDir(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "vieja-1234")
	os.WriteFile(plain, []byte(pem), 0o600)
	sealed := filepath.Join(dir, "nueva-5678")
	if err := Write(sealed, []byte("otra clave")); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(sealed)
	os.Mkdir(filepath.Join(dir, "carpeta"), 0o700)

	if err := SealDir(dir); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(plain)
	if dpapi.Available && bytes.Contains(raw, []byte("secreto")) {
		t.Fatal("la clave vieja tiene que quedar protegida")
	}
	if !dpapi.Available && string(raw) != pem {
		t.Fatal("sin DPAPI no se toca")
	}
	if got, err := Read(plain); err != nil || string(got) != pem {
		t.Fatalf("la vieja después de protegerla: %q, %v", got, err)
	}
	if after, _ := os.ReadFile(sealed); !bytes.Equal(before, after) {
		t.Fatal("una ya protegida no se vuelve a escribir")
	}
	if err := SealDir(filepath.Join(dir, "no-existe")); err != nil {
		t.Fatalf("sin carpeta keys no hay nada que hacer: %v", err)
	}
}
