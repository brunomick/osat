package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestGenerateKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".ssh") // todavía no existe: se crea
	k, err := generateKey(dir, "id_ed25519_web", "", "bruno@pc")
	if err != nil {
		t.Fatal(err)
	}
	if k.Path != filepath.Join(dir, "id_ed25519_web") || !strings.HasPrefix(k.PublicKey, "ssh-ed25519 ") || !strings.HasSuffix(k.PublicKey, " bruno@pc") {
		t.Fatalf("clave = %+v", k)
	}
	priv, _ := os.ReadFile(k.Path)
	signer, err := ssh.ParsePrivateKey(priv)
	if err != nil {
		t.Fatalf("la privada no se lee como la de ssh-keygen: %v", err)
	}
	pubFile, _ := os.ReadFile(k.Path + ".pub")
	pub, comment, _, _, err := ssh.ParseAuthorizedKey(pubFile)
	if err != nil || comment != "bruno@pc" || string(pub.Marshal()) != string(signer.PublicKey().Marshal()) {
		t.Fatalf(".pub = %q, %v", pubFile, err)
	}

	// Nunca pisa: ni la privada ni la .pub.
	if _, err := generateKey(dir, "id_ed25519_web", "", ""); err == nil {
		t.Fatal("pisó una clave existente")
	}
	os.WriteFile(filepath.Join(dir, "solo_pub.pub"), []byte("x"), 0o644)
	if _, err := generateKey(dir, "solo_pub", "", ""); err == nil {
		t.Fatal("pisó una .pub existente")
	}
	if after, _ := os.ReadFile(k.Path); string(after) != string(priv) {
		t.Fatal("la clave cambió")
	}
}

func TestGenerateKeyWithPassphrase(t *testing.T) {
	k, err := generateKey(t.TempDir(), "con_frase", "una frase larga", "")
	if err != nil {
		t.Fatal(err)
	}
	priv, _ := os.ReadFile(k.Path)
	if _, err := ssh.ParsePrivateKey(priv); err == nil {
		t.Fatal("sin la passphrase no debería abrirse")
	}
	if _, err := ssh.ParsePrivateKeyWithPassphrase(priv, []byte("una frase larga")); err != nil {
		t.Fatalf("con la passphrase: %v", err)
	}
}

func TestGenerateKeyBadNames(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"", "  ", "../fuera", `sub\clave`, "sub/clave", ".oculta", "clave.pub", "a:b", "x*y"} {
		if _, err := generateKey(dir, name, "", ""); err == nil {
			t.Errorf("%q debería rechazarse", name)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("quedaron archivos: %v", entries)
	}
}
