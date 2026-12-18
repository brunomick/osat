package store

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"osat/internal/i18n"
)

// OpenVPN es la VPN OpenVPN guardada en openvpn.json: el .ovpn sin los secretos (los bloques
// <key>, <tls-auth>, <tls-crypt> y <tls-crypt-v2> quedan vacíos), el usuario de auth-user-pass y si
// está activada.
//
// Los secretos (esos bloques y la contraseña) van en openvpn.secrets cifrados con AES-256-GCM, y la
// clave en el keyring: en el keyring de Windows no entran (no guarda más de 2560 bytes por entrada
// y una clave privada RSA de 4096 bits ya pasa).
type OpenVPN struct {
	Conf     string `json:"conf"`
	Username string `json:"username,omitempty"`
	Enabled  bool   `json:"enabled"`
}

// openVPNKeyID es la entrada del keyring con la clave de openvpn.secrets.
const openVPNKeyID = "openvpn-secrets-key"

// openVPNAAD ata el archivo cifrado a su uso.
var openVPNAAD = []byte("osat-openvpn-secrets")

func (s *Store) openVPNPath() string        { return filepath.Join(s.dir, "openvpn.json") }
func (s *Store) openVPNSecretsPath() string { return filepath.Join(s.dir, "openvpn.secrets") }

// OpenVPN devuelve la VPN OpenVPN guardada (Conf vacío si no hay).
func (s *Store) OpenVPN() OpenVPN {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var v OpenVPN
	if b, err := os.ReadFile(s.openVPNPath()); err == nil {
		json.Unmarshal(b, &v)
	}
	return v
}

// OpenVPNSecrets devuelve los secretos guardados (vacío si no hay ninguno).
func (s *Store) OpenVPNSecrets() (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]string{}
	b, err := os.ReadFile(s.openVPNSecretsPath())
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", err)
	}
	key, err := openVPNKey(false)
	if err != nil {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", err)
	}
	g, err := gcmOf(key)
	if err != nil {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", err)
	}
	n := g.NonceSize()
	if len(b) < n {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", errors.New("openvpn.secrets"))
	}
	plain, err := g.Open(nil, b[:n], b[n:], openVPNAAD)
	if err != nil {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", err)
	}
	if err := json.Unmarshal(plain, &out); err != nil {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", err)
	}
	return out, nil
}

// SaveOpenVPN guarda la VPN y, si secrets no es nil, reemplaza los secretos guardados. Si falla,
// quedan la configuración y los secretos que había: nunca una mezcla de los viejos con los nuevos.
func (s *Store) SaveOpenVPN(v OpenVPN, secrets map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, prevErr := os.ReadFile(s.openVPNSecretsPath())
	if secrets != nil {
		plain, err := json.Marshal(secrets)
		if err != nil {
			return err
		}
		key, err := openVPNKey(true)
		if err != nil {
			return i18n.Err("data.couldnTSaveTheSecret", err)
		}
		g, err := gcmOf(key)
		if err != nil {
			return err
		}
		nonce := make([]byte, g.NonceSize())
		if _, err := rand.Read(nonce); err != nil {
			return err
		}
		if err := writeAtomic(s.openVPNSecretsPath(), g.Seal(nonce, nonce, plain, openVPNAAD)); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err == nil {
		err = writeAtomic(s.openVPNPath(), b)
	}
	if err != nil && secrets != nil { // vuelven los secretos de antes (la clave del keyring es la misma)
		if prevErr == nil {
			writeAtomic(s.openVPNSecretsPath(), prev)
		} else if errors.Is(prevErr, os.ErrNotExist) {
			os.Remove(s.openVPNSecretsPath())
		}
	}
	return err
}

// DeleteOpenVPN borra la VPN OpenVPN y sus secretos. Primero la configuración: si eso falla, queda
// todo como estaba (y se puede seguir usando). Los secretos que no se puedan borrar después no los
// usa nadie (el próximo guardado los reemplaza).
func (s *Store) DeleteOpenVPN() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.openVPNPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(s.openVPNSecretsPath()); err == nil || errors.Is(err, os.ErrNotExist) {
		deleteSecret(keyringService, openVPNKeyID)
	}
	return nil
}

// openVPNKey lee la clave de openvpn.secrets del keyring. Con create, si no hay una (o no sirve)
// la crea: se reusa la que hay para que un archivo ya escrito no quede con otra clave.
func openVPNKey(create bool) ([]byte, error) {
	v, err := secretGet(keyringService, openVPNKeyID)
	if err == nil {
		if key, err := base64.StdEncoding.DecodeString(v); err == nil && len(key) == 32 {
			return key, nil
		}
		err = errors.New(openVPNKeyID)
	}
	if !create {
		return nil, err
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := secretSet(keyringService, openVPNKeyID, base64.StdEncoding.EncodeToString(key)); err != nil {
		return nil, err
	}
	return key, nil
}

// writeAtomic escribe el archivo (solo para esta cuenta) sin dejarlo a medias.
func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
