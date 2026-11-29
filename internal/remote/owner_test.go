package remote

import (
	"io"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestChownSpec(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"www-data", "www-data"}: "www-data:www-data",
		{"root", ""}:             "root",
		{"", "adm"}:              ":adm",
		{" 1000 ", "1000"}:       "1000:1000",
		{"machine$", ""}:         "machine$",
	} {
		if got, err := chownSpec(in[0], in[1]); err != nil || got != want {
			t.Errorf("chownSpec(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range [][2]string{{"", ""}, {"root; rm -rf /", ""}, {"", "$(id)"}, {"a b", ""}, {"-R", ""}, {"user:group", ""}} {
		if _, err := chownSpec(in[0], in[1]); err == nil {
			t.Errorf("chownSpec(%q) debería fallar", in)
		}
	}
}

// ownerServer simula chown y chmod en el servidor. Como root (sudo -n, sin contraseña) todo vale; como el
// usuario, chown a root no.
type ownerServer struct {
	mu   sync.Mutex
	cmds []string
}

func (f *ownerServer) run(cmd string, ch ssh.Channel) int {
	io.ReadAll(ch)
	f.mu.Lock()
	f.cmds = append(f.cmds, cmd)
	f.mu.Unlock()
	switch cmd {
	case `LC_ALL=C chown -- 'www-data:www' '/srv/it'\''s'`, sudoN + "chown -- 'root:root' '/srv/a'", sudoN + "chmod 755 -- '/srv/a'":
		return 0
	case "LC_ALL=C chown -- 'root' '/srv/a'":
		io.WriteString(ch.Stderr(), "chown: changing ownership of '/srv/a': Operation not permitted\n")
		return 1
	case "LC_ALL=C chown -- 'nadie' '/srv/a'":
		io.WriteString(ch.Stderr(), "chown: invalid user: 'nadie'\n")
		return 1
	}
	io.WriteString(ch.Stderr(), "comando inesperado\n")
	return 2
}

func TestSetOwner(t *testing.T) {
	f := &ownerServer{}
	m := newBridgeManager(t)
	t.Cleanup(m.CloseAll)
	m.register(&Session{ID: "srv", Kind: KindSFTP, ConnID: "c", shared: newSharedClient(execServer(t, f.run))})

	if err := m.SetOwner("srv", "/srv/it's", "www-data", "www"); err != nil {
		t.Fatalf("chown: %v", err)
	}
	// Sin permiso: el código PERMISSION (el frontend ofrece hacerlo como root).
	if err := m.SetOwner("srv", "/srv/a", "root", ""); !isCode(err, CodePermission) {
		t.Fatalf("sin permiso: %v", err)
	}
	// Otro error del servidor: su mensaje.
	if err := m.SetOwner("srv", "/srv/a", "nadie", ""); err == nil || !strings.Contains(err.Error(), "invalid user") {
		t.Fatalf("usuario que no existe: %v", err)
	}
	// Como root.
	if err := m.SudoSetOwner("srv", "/srv/a", "root", "root", ""); err != nil {
		t.Fatalf("chown como root: %v", err)
	}
	if err := m.SudoChmod("srv", "/srv/a", 0o40755, ""); err != nil { // el tipo de archivo no va a chmod
		t.Fatalf("chmod como root: %v", err)
	}
	// Un nombre que no es un nombre no llega al servidor.
	n := len(f.cmds)
	if err := m.SetOwner("srv", "/srv/a", "root;reboot", ""); err == nil || len(f.cmds) != n {
		t.Fatalf("nombre inválido: %v (%d comandos)", err, len(f.cmds)-n)
	}
}
