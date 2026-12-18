package remote

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pkg/sftp"

	"osat/internal/bridge"
	"osat/internal/vt"
)

// termRig: un Manager con la terminal SSH compartida "t", cuyo canal SFTP de transferencias es un
// servidor en memoria (cl).
func termRig(t *testing.T) (*Manager, *Session, *sftp.Client) {
	t.Helper()
	m := newBridgeManager(t)
	cl := memSFTP(t)
	s := &Session{ID: "t", Kind: KindTerminal, ConnID: "c", screen: vt.New(80, 24), shared: newSharedClient(forwardingServer(t)), xferSFTP: cl}
	s.sharedWith.Store(true)
	m.register(s)
	if err := cl.MkdirAll("/srv"); err != nil {
		t.Fatal(err)
	}
	return m, s, cl
}

func waitAll(t *testing.T, m *Manager, ids []string) {
	t.Helper()
	for _, id := range ids {
		if info := waitTransfer(t, m, id); info.Status != StatusDone {
			t.Fatalf("transferencia %s: %s %s", info.Name, info.Status, info.Error)
		}
	}
}

func writeLocalFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTerminalUploadFilesAndFolders(t *testing.T) {
	m, _, cl := termRig(t)
	dir := t.TempDir()
	writeLocalFile(t, filepath.Join(dir, "a.txt"), "hola")
	writeLocalFile(t, filepath.Join(dir, "d", "b.txt"), "chau")
	paths := []string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "d")}

	ids, err := m.TerminalUpload("t", paths, "/srv", "", 0)
	if err != nil || len(ids) != 2 {
		t.Fatalf("ids=%v err=%v", ids, err)
	}
	waitAll(t, m, ids)
	if get(t, cl, "/srv/a.txt") != "hola" || get(t, cl, "/srv/d/b.txt") != "chau" {
		t.Fatal("no subió lo pedido")
	}
	if st := m.TransferStates(ids); len(st) != 2 || st[0].Status != StatusDone || st[0].Direction != DirUp {
		t.Fatalf("estados: %+v", st)
	}

	// Lo mismo otra vez: ya existe, no sube nada y dice qué.
	writeLocalFile(t, filepath.Join(dir, "a.txt"), "nuevo")
	_, err = m.TerminalUpload("t", paths, "/srv", "ask", 0)
	var ce *bridge.ConflictError
	if !errors.As(err, &ce) || !slices.Equal(ce.Names, []string{"a.txt", "d"}) {
		t.Fatalf("conflicto: %v", err)
	}
	if get(t, cl, "/srv/a.txt") != "hola" {
		t.Fatal("pisó sin permiso")
	}
	if ids, err := m.TerminalUpload("t", paths, "/srv", "skip", 0); err != nil || len(ids) != 0 {
		t.Fatalf("omitir: ids=%v err=%v", ids, err)
	}
	ids, err = m.TerminalUpload("t", paths[:1], "/srv", "overwrite", 0)
	if err != nil {
		t.Fatal(err)
	}
	waitAll(t, m, ids)
	if get(t, cl, "/srv/a.txt") != "nuevo" {
		t.Fatal("no pisó")
	}
}

func TestTerminalDownloadCreatesTheFolderAndResolvesFromHome(t *testing.T) {
	m, _, cl := termRig(t)
	put(t, cl, "/srv/r.log", "linea")
	dest := filepath.Join(t.TempDir(), "nueva", "carpeta")

	home, _ := cl.Getwd()
	rel := strings.TrimPrefix("/srv/r.log", strings.TrimSuffix(home, "/")+"/")
	ids, err := m.TerminalDownload("t", []string{"~/" + rel}, dest, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	waitAll(t, m, ids)
	if b, err := os.ReadFile(filepath.Join(dest, "r.log")); err != nil || string(b) != "linea" {
		t.Fatalf("bajado: %q %v", b, err)
	}
	if _, err := m.TerminalDownload("t", []string{"/srv/r.log"}, dest, "", 0); !errors.As(err, new(*bridge.ConflictError)) {
		t.Fatalf("conflicto: %v", err)
	}
}

func TestTerminalTransferLimitsAndChecks(t *testing.T) {
	m, s, cl := termRig(t)
	dir := t.TempDir()
	writeLocalFile(t, filepath.Join(dir, "a.txt"), "12345")
	put(t, cl, "/srv/big", "123456")

	if _, err := m.TerminalUpload("t", []string{filepath.Join(dir, "a.txt")}, "/srv", "", 4); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("límite al subir: %v", err)
	}
	if _, err := m.TerminalDownload("t", []string{"/srv/big"}, dir, "", 5); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("límite al bajar: %v", err)
	}
	if _, err := m.TerminalUpload("t", []string{"a.txt"}, "/srv", "", 0); err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("ruta local relativa: %v", err)
	}
	if _, err := m.TerminalUpload("t", []string{filepath.Join(dir, "a.txt")}, "/no/existe", "", 0); err == nil {
		t.Fatal("subió a una carpeta que no existe")
	}
	if _, err := m.TerminalUpload("t", []string{filepath.Join(dir, "a.txt")}, "/srv", "pisar", 0); err == nil {
		t.Fatal("aceptó un on_conflict desconocido")
	}

	s.sharedWith.Store(false)
	if _, err := m.TerminalUpload("t", []string{filepath.Join(dir, "a.txt")}, "/srv", "", 0); !errors.Is(err, errNotShared) {
		t.Fatalf("no compartida: %v", err)
	}
	s.sharedWith.Store(true)

	local := &Session{ID: "l", Kind: KindTerminal, screen: vt.New(80, 24)}
	local.sharedWith.Store(true)
	m.register(local)
	if _, err := m.TerminalDownload("l", []string{"/srv/big"}, dir, "", 0); !errors.Is(err, errNotSSH) {
		t.Fatalf("terminal local: %v", err)
	}

	// Cerrada la terminal, no se vuelve a abrir el canal. (Otra terminal: cerrar el cliente en
	// memoria de "t" con los pipes abiertos se queda esperando, ver memSFTP.)
	closed := &Session{ID: "c2", Kind: KindTerminal, ConnID: "c", screen: vt.New(80, 24), shared: newSharedClient(forwardingServer(t))}
	closed.sharedWith.Store(true)
	m.register(closed)
	m.Close("c2")
	if _, err := closed.transferSFTP(); err == nil {
		t.Fatal("abrió el canal de una terminal cerrada")
	}
}
