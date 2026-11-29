package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"

	"osat/internal/i18n"
)

// GeneratedKey es una clave SSH nueva: dónde quedó la privada y la pública para llevar al servidor.
type GeneratedKey struct {
	Path      string `json:"path"`
	PublicKey string `json:"publicKey"` // una línea, como va en authorized_keys
}

// GenerateSSHKey crea una clave ed25519 en ~/.ssh/name (y name.pub), con passphrase si se da una, como
// `ssh-keygen -t ed25519`. Nunca pisa un archivo que ya exista.
func (a *App) GenerateSSHKey(name, passphrase string) (GeneratedKey, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return GeneratedKey{}, err
	}
	return generateKey(filepath.Join(home, ".ssh"), name, passphrase, keyComment())
}

// keyComment es el comentario de la clave, como el de ssh-keygen: usuario@equipo.
func keyComment() string {
	name := "osat"
	if u, err := user.Current(); err == nil && u.Username != "" {
		name = u.Username
		if i := strings.LastIndexAny(name, `\/`); i >= 0 { // DOMINIO\usuario en Windows
			name = name[i+1:]
		}
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		return name + "@" + h
	}
	return name
}

func generateKey(dir, name, passphrase, comment string) (GeneratedKey, error) {
	name = strings.TrimSpace(name)
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `\/:*?"<>|`) || strings.HasPrefix(name, ".") ||
		strings.HasSuffix(name, ".pub") {
		return GeneratedKey{}, i18n.Err("app.keyBadName", name)
	}
	path := filepath.Join(dir, name)
	for _, p := range []string{path, path + ".pub"} {
		if _, err := os.Lstat(p); err == nil {
			return GeneratedKey{}, i18n.Err("app.keyExists", p)
		} else if !errors.Is(err, os.ErrNotExist) {
			return GeneratedKey{}, err
		}
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return GeneratedKey{}, err
	}
	var block *pem.Block
	if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, comment, []byte(passphrase))
	} else {
		block, err = ssh.MarshalPrivateKey(priv, comment)
	}
	if err != nil {
		return GeneratedKey{}, err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return GeneratedKey{}, err
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
	if comment != "" {
		line += " " + comment
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return GeneratedKey{}, err
	}
	// O_EXCL: si en el medio apareció un archivo con ese nombre, no se pisa.
	if err := writeNew(path, pem.EncodeToMemory(block), 0o600); err != nil {
		return GeneratedKey{}, err
	}
	if err := writeNew(path+".pub", []byte(line+"\n"), 0o644); err != nil {
		os.Remove(path)
		return GeneratedKey{}, err
	}
	return GeneratedKey{Path: path, PublicKey: line}, nil
}

func writeNew(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}
