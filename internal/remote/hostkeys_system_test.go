package remote

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func newHostKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// hostKeysWithSystem arma HostKeys con un known_hosts de osat vacío y uno "de OpenSSH" con lines.
func hostKeysWithSystem(t *testing.T, lines string) (*HostKeys, string) {
	t.Helper()
	dir := t.TempDir()
	h, err := NewHostKeys(filepath.Join(dir, "known_hosts"))
	if err != nil {
		t.Fatal(err)
	}
	h.system = filepath.Join(dir, "ssh_known_hosts")
	if err := os.WriteFile(h.system, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	return h, h.system
}

func check(t *testing.T, h *HostKeys, hostport string, key ssh.PublicKey) error {
	t.Helper()
	cb, err := h.Callback()
	if err != nil {
		t.Fatal(err)
	}
	return cb(hostport, &net.TCPAddr{IP: net.IPv4(10, 0, 0, 5), Port: 22}, key)
}

func errCode(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Un servidor en el que ya se confió con ssh (está en ~/.ssh/known_hosts) no vuelve a preguntar.
func TestSystemKnownHostsTrusted(t *testing.T) {
	key := newHostKey(t)
	h, sys := hostKeysWithSystem(t, knownhosts.Line([]string{"web.empresa"}, key)+"\n")
	before, _ := os.ReadFile(sys)
	if err := check(t, h, "web.empresa:22", key); err != nil {
		t.Fatalf("la clave del known_hosts de OpenSSH tendría que valer: %v", err)
	}
	// Otro servidor sigue siendo desconocido.
	if err := check(t, h, "otro:22", key); errCode(err) != CodeHostKeyUnknown {
		t.Fatalf("otro servidor: %v", err)
	}
	if err := h.Trust("otro:22", ssh.FingerprintSHA256(key)); err != nil {
		t.Fatal(err)
	}
	// osat nunca escribe en el de OpenSSH: lo aceptado va al suyo.
	if after, _ := os.ReadFile(sys); string(after) != string(before) {
		t.Fatal("se modificó el known_hosts de OpenSSH")
	}
	if err := check(t, h, "otro:22", key); err != nil {
		t.Fatalf("después de aceptarla: %v", err)
	}
}

// OpenSSH suele guardar los nombres con hash (HashKnownHosts yes).
func TestSystemKnownHostsHashed(t *testing.T) {
	key := newHostKey(t)
	salt := make([]byte, 20)
	rand.Read(salt)
	mac := hmac.New(sha1.New, salt)
	mac.Write([]byte("[db.empresa]:2222"))
	hashed := "|1|" + base64.StdEncoding.EncodeToString(salt) + "|" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	h, _ := hostKeysWithSystem(t, hashed+" "+string(ssh.MarshalAuthorizedKey(key)))
	if err := check(t, h, "db.empresa:2222", key); err != nil {
		t.Fatalf("con hash: %v", err)
	}
}

// Si la clave cambió respecto de la que conoce ssh, osat avisa como ssh. Aceptar el cambio la guarda en el de osat.
func TestSystemKnownHostsMismatch(t *testing.T) {
	old, now := newHostKey(t), newHostKey(t)
	h, _ := hostKeysWithSystem(t, knownhosts.Line([]string{"web.empresa"}, old)+"\n")
	err := check(t, h, "web.empresa:22", now)
	if errCode(err) != CodeHostKeyMismatch {
		t.Fatalf("una clave distinta de la de OpenSSH tiene que avisar: %v", err)
	}
	if err := h.Trust("web.empresa:22", ssh.FingerprintSHA256(now)); err != nil {
		t.Fatal(err)
	}
	if err := check(t, h, "web.empresa:22", now); err != nil {
		t.Fatalf("aceptada la nueva: %v", err)
	}
	// Y solo se piden algoritmos de los tipos conocidos (de los dos archivos).
	if algos := h.Algorithms("web.empresa:22"); len(algos) != 1 || algos[0] != ssh.KeyAlgoED25519 {
		t.Fatalf("Algorithms = %v", algos)
	}
}

// Un known_hosts de OpenSSH que no se entiende no impide conectar: se usa solo el de osat.
func TestSystemKnownHostsBroken(t *testing.T) {
	key := newHostKey(t)
	h, _ := hostKeysWithSystem(t, "esto no es un known_hosts\n@cert-authority\n")
	if err := check(t, h, "web.empresa:22", key); errCode(err) != CodeHostKeyUnknown {
		t.Fatalf("con el de OpenSSH roto: %v", err)
	}
	// Sin el archivo de OpenSSH, igual.
	h.system = filepath.Join(t.TempDir(), "no-existe")
	if err := check(t, h, "web.empresa:22", key); errCode(err) != CodeHostKeyUnknown {
		t.Fatalf("sin el de OpenSSH: %v", err)
	}
}
