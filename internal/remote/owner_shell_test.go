//go:build shelltest && !windows

package remote

import (
	"os"
	"os/user"
	"path/filepath"
	"testing"
)

// Ownership contra un servidor con sh y stat de verdad: los números por SFTP y los nombres por stat.
// Uso: go test -tags shelltest -run TestOwnershipShell ./internal/remote/ -v
func TestOwnershipShell(t *testing.T) {
	_, c, cl := startTestServer(t, "real", 0)
	m := newBridgeManager(t)
	t.Cleanup(m.CloseAll)
	m.register(&Session{ID: "srv", Kind: KindSFTP, ConnID: "c", sftp: cl, shared: newSharedClient(c)})

	p := filepath.ToSlash(filepath.Join(t.TempDir(), "it's.txt"))
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	o, err := m.Ownership("srv", p)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := user.Current()
	if int(o.UID) != os.Getuid() || int(o.GID) != os.Getgid() || o.User != u.Username || o.Group == "" {
		t.Fatalf("Ownership = %+v (soy %s, %d:%d)", o, u.Username, os.Getuid(), os.Getgid())
	}
	// Cambiar el grupo al propio siempre está permitido.
	if err := m.SetOwner("srv", p, "", o.Group); err != nil {
		t.Fatalf("chown al grupo propio: %v", err)
	}
}
