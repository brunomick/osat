package remote

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pkg/sftp"

	"osat/internal/bridge"
)

// Transferencias que pide el puente MCP (ver bridge.go): suben y bajan archivos por la conexión
// SSH de una terminal compartida, con un canal SFTP propio que se cierra junto con la terminal.
// Usan la misma maquinaria que las del explorador, así que se ven y se cancelan en el panel de
// transferencias.

var errNotSSH = errors.New("file transfers only work in SSH terminals: this one is a shell on the user's PC or a MongoDB shell")

// transferSFTP abre (la primera vez) el canal SFTP de una terminal SSH.
func (s *Session) transferSFTP() (*sftp.Client, error) {
	s.xferMu.Lock()
	defer s.xferMu.Unlock()
	if s.xferClosed {
		return nil, errNotShared
	}
	if s.xferSFTP != nil {
		return s.xferSFTP, nil
	}
	if s.shared.isLost() {
		return nil, errors.New("the SSH connection of this terminal was lost")
	}
	cl, err := sftp.NewClient(s.shared.client,
		sftp.UseConcurrentWrites(true),
		sftp.UseConcurrentReads(true),
		sftp.MaxConcurrentRequestsPerFile(64),
	)
	if err != nil {
		return nil, fmt.Errorf("the server does not allow SFTP, so files cannot be transferred: %w", err)
	}
	s.xferSFTP = cl
	return cl, nil
}

func (s *Session) closeTransferSFTP() {
	s.xferMu.Lock()
	defer s.xferMu.Unlock()
	s.xferClosed = true
	if s.xferSFTP != nil {
		s.xferSFTP.Close()
		s.xferSFTP = nil
	}
}

// transferSession es la terminal compartida id, si es SSH, con su canal SFTP.
func (m *Manager) transferSession(id string) (*sftp.Client, error) {
	s, err := m.sharedSession(id)
	if err != nil {
		return nil, err
	}
	if s.mongo || s.shared == nil {
		return nil, errNotSSH
	}
	return s.transferSFTP()
}

// remoteAbs resuelve p en el servidor: relativa (o con ~/) es desde la carpeta de inicio.
func remoteAbs(cl *sftp.Client, p string) (string, error) {
	p = strings.TrimSpace(p)
	switch {
	case p == "" || p == "~":
		p = "."
	case strings.HasPrefix(p, "~/"):
		p = p[2:]
	}
	if path.IsAbs(p) {
		return path.Clean(p), nil
	}
	home, err := cl.Getwd()
	if err != nil {
		return "", fmt.Errorf("could not get the home folder on the server: %w", err)
	}
	return path.Join(home, p), nil
}

func localAbs(p string) (string, error) {
	p = strings.TrimSpace(p)
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("%q is not an absolute path on the user's PC: give the full path", p)
	}
	return filepath.Clean(p), nil
}

// tooBig dice por qué total supera maxBytes (0 = sin límite).
func tooBig(total, maxBytes int64) error {
	if maxBytes > 0 && total > maxBytes {
		return fmt.Errorf("refused: the files add up to %s, more than the %s limit per transfer set in osat (Settings, MCP bridge). Ask the user to raise the limit or to transfer them by hand",
			bridge.FormatBytes(total), bridge.FormatBytes(maxBytes))
	}
	return nil
}

// conflict pasa el error de conflicto de upload/download al del puente.
func conflict(err error) error {
	var e *Error
	if errors.As(err, &e) && e.Code == CodeConflict {
		return &bridge.ConflictError{Names: strings.Split(e.Data["names"], "\n")}
	}
	return err
}

func policyOf(onConflict string) (string, error) {
	switch onConflict {
	case "", ConflictAsk:
		return ConflictAsk, nil
	case ConflictOverwrite, ConflictSkip:
		return onConflict, nil
	}
	return "", fmt.Errorf("on_conflict must be ask, overwrite or skip, not %q", onConflict)
}

// TerminalUpload sube archivos o carpetas de esta PC a remoteDir, en el servidor de la terminal
// compartida id. Con on_conflict "ask" (el de siempre) no sube nada si algo ya existe.
func (m *Manager) TerminalUpload(id string, localPaths []string, remoteDir, onConflict string, maxBytes int64) ([]string, error) {
	policy, err := policyOf(onConflict)
	if err != nil {
		return nil, err
	}
	if len(localPaths) == 0 {
		return nil, errors.New("local_paths is empty")
	}
	cl, err := m.transferSession(id)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(localPaths))
	var total int64
	for i, p := range localPaths {
		if paths[i], err = localAbs(p); err != nil {
			return nil, err
		}
		n, err := localSize(paths[i])
		if err != nil {
			return nil, err
		}
		total += n
	}
	if err := tooBig(total, maxBytes); err != nil {
		return nil, err
	}
	dir, err := remoteAbs(cl, remoteDir)
	if err != nil {
		return nil, err
	}
	if st, err := cl.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("remote_dir %q is not a folder on the server", dir)
	}
	ids, err := m.upload(id, cl, paths, dir, policy)
	return ids, conflict(err)
}

// TerminalDownload baja archivos o carpetas del servidor de la terminal compartida id a localDir,
// en esta PC (si no existe, se crea).
func (m *Manager) TerminalDownload(id string, remotePaths []string, localDir, onConflict string, maxBytes int64) ([]string, error) {
	policy, err := policyOf(onConflict)
	if err != nil {
		return nil, err
	}
	if len(remotePaths) == 0 {
		return nil, errors.New("remote_paths is empty")
	}
	dir, err := localAbs(localDir)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		return nil, fmt.Errorf("local_dir %q is a file, not a folder", dir)
	}
	cl, err := m.transferSession(id)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(remotePaths))
	var total int64
	for i, p := range remotePaths {
		if paths[i], err = remoteAbs(cl, p); err != nil {
			return nil, err
		}
		n, err := remoteSize(cl, paths[i])
		if err != nil {
			return nil, err
		}
		total += n
	}
	if err := tooBig(total, maxBytes); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	ids, err := m.download(id, cl, paths, dir, policy)
	return ids, conflict(err)
}

// localSize suma los archivos de p (un archivo o una carpeta).
func localSize(p string) (int64, error) {
	var total int64
	err := filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			fi, err := d.Info()
			if err != nil {
				return err
			}
			total += fi.Size()
		}
		return nil
	})
	return total, err
}

// remoteSize suma los archivos de p en el servidor.
func remoteSize(cl *sftp.Client, p string) (int64, error) {
	var total int64
	w := cl.Walk(p)
	for w.Step() {
		if err := w.Err(); err != nil {
			return 0, err
		}
		if w.Stat().Mode().IsRegular() {
			total += w.Stat().Size()
		}
	}
	return total, nil
}

// TransferStates devuelve el estado de las transferencias ids (las que ya no están se omiten).
func (m *Manager) TransferStates(ids []string) []bridge.TransferState {
	out := make([]bridge.TransferState, 0, len(ids))
	for _, id := range ids {
		tr := m.transfers.get(id)
		if tr == nil {
			continue
		}
		tr.mu.Lock()
		info := tr.info
		tr.mu.Unlock()
		out = append(out, bridge.TransferState{
			ID: info.ID, Name: info.Name, Direction: info.Direction, Source: info.Source, Target: info.Target,
			Status: info.Status, Error: info.Error, Total: info.Total, Done: tr.done.Load(),
		})
	}
	return out
}
