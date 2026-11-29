package remote

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/pkg/sftp"

	"osat/internal/i18n"
)

// Permisos, dueño y grupo de un archivo del servidor (el diálogo de Permisos del explorador). El dueño y el grupo se
// cambian con `chown` del servidor, que entiende nombres (por SFTP solo se pueden dar números); casi siempre hace
// falta ser root, así que hay variante con sudo, como la de chmod.

// Ownership son el dueño y el grupo de un archivo: los números siempre; los nombres si el servidor deja correr
// comandos ("" si no).
type Ownership struct {
	UID   uint32 `json:"uid"`
	GID   uint32 `json:"gid"`
	User  string `json:"user"`
	Group string `json:"group"`
}

// Ownership devuelve el dueño y el grupo de p.
func (m *Manager) Ownership(id, p string) (Ownership, error) {
	cl, err := m.sftpOf(id)
	if err != nil {
		return Ownership{}, err
	}
	fi, err := cl.Stat(p)
	if err != nil {
		return Ownership{}, err
	}
	var o Ownership
	if st, ok := fi.Sys().(*sftp.FileStat); ok {
		o.UID, o.GID = st.UID, st.GID
	}
	if s, err := m.get(id); err == nil {
		if sh := s.shellOrNil(); sh.usable() {
			out, status, _, err := sh.runOut(context.Background(), "LC_ALL=C stat -c '%U:%G' -- "+shellQuote(p))
			if err == nil && status == 0 {
				if u, g, ok := strings.Cut(strings.TrimSpace(out), ":"); ok && u != "UNKNOWN" {
					o.User, o.Group = u, g
				}
			}
		}
	}
	return o, nil
}

// ownerName: un nombre de usuario o de grupo, o un número. Nada que la shell pueda interpretar.
var ownerName = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9._-]*\$?|[0-9]+)$`)

// chownSpec arma "dueño:grupo", "dueño" o ":grupo" para chown. Al menos uno de los dos.
func chownSpec(owner, group string) (string, error) {
	owner, group = strings.TrimSpace(owner), strings.TrimSpace(group)
	if owner == "" && group == "" {
		return "", i18n.Err("remote.chownNothing")
	}
	for _, n := range []string{owner, group} {
		if n != "" && (len(n) > 64 || !ownerName.MatchString(n)) {
			return "", i18n.Err("remote.chownBadName", n)
		}
	}
	if group == "" {
		return owner, nil
	}
	return owner + ":" + group, nil
}

// SetOwner cambia el dueño y/o el grupo de p con el chown del servidor. Si el servidor no lo permite, devuelve
// el error PERMISSION (el frontend ofrece hacerlo como root, SudoSetOwner).
func (m *Manager) SetOwner(id, p, owner, group string) error {
	spec, err := chownSpec(owner, group)
	if err != nil {
		return err
	}
	_, sh, err := m.sudoShell(id)
	if err != nil {
		return err
	}
	status, msg, err := sh.run(context.Background(), "LC_ALL=C chown -- "+shellQuote(spec)+" "+shellQuote(p))
	if err != nil {
		return err
	}
	if status != 0 {
		if strings.Contains(msg, "not permitted") || strings.Contains(msg, "Permission denied") {
			return newErr(CodePermission, "El servidor no te deja cambiar el dueño.", map[string]string{"kind": "save"})
		}
		return errorFromStderr(msg, status)
	}
	return nil
}

// SudoSetOwner es SetOwner como root.
func (m *Manager) SudoSetOwner(id, p, owner, group, password string) error {
	spec, err := chownSpec(owner, group)
	if err != nil {
		return err
	}
	s, sh, err := m.sudoShell(id)
	if err != nil {
		return err
	}
	cmd := sudoN + "chown -- " + shellQuote(spec) + " " + shellQuote(p)
	return sudoDo(sh, s.shared, password, func() (int, string, error) { return sh.run(context.Background(), cmd) }, nil)
}

// SudoChmod es Chmod como root (para un archivo de otro dueño).
func (m *Manager) SudoChmod(id, p string, mode uint32, password string) error {
	s, sh, err := m.sudoShell(id)
	if err != nil {
		return err
	}
	cmd := sudoN + "chmod " + strconv.FormatUint(uint64(mode&0o7777), 8) + " -- " + shellQuote(p)
	return sudoDo(sh, s.shared, password, func() (int, string, error) { return sh.run(context.Background(), cmd) }, nil)
}

// errorFromStderr: el mensaje del comando, acortado, o el código si no dijo nada.
func errorFromStderr(msg string, status int) error {
	if msg = strings.TrimSpace(msg); msg != "" {
		return i18n.Err("remote.commandSaid", shorten(msg))
	}
	return i18n.Err("remote.commandEnded", status)
}

// chmodErr marca el permiso denegado de un Chmod por SFTP con el código PERMISSION.
func chmodErr(err error) error {
	return permissionErr(err, "El servidor no te deja cambiar los permisos.", "save")
}
