package store

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"

	"osat/internal/i18n"
)

// OpenVPN es la VPN OpenVPN guardada en openvpn.json: el .ovpn sin los secretos (los bloques
// <key>, <tls-auth>, <tls-crypt> y <tls-crypt-v2> quedan vacíos) y el usuario de auth-user-pass.
//
// Los secretos (esos bloques y la contraseña) van en el mismo archivo, cifrados con AES-256-GCM, y
// la clave en el keyring: en el keyring de Windows no entran (no guarda más de 2560 bytes por
// entrada y una clave privada RSA de 4096 bits ya pasa). Al estar en el mismo archivo, la
// configuración y sus secretos se guardan y se borran juntos, de una vez.
type OpenVPN struct {
	Conf     string `json:"conf"`
	Username string `json:"username,omitempty"`
	// Enabled es de las versiones de antes de vpn-active (ver ActiveVPN): solo se lee si no está.
	Enabled bool `json:"enabled,omitempty"`
}

// openVPNFile es lo que hay en openvpn.json.
type openVPNFile struct {
	OpenVPN
	Secrets []byte `json:"secrets,omitempty"` // nonce + secretos cifrados (en el JSON, en base64)
}

// openVPNKeyID es la entrada del keyring con la clave de los secretos.
const openVPNKeyID = "openvpn-secrets-key"

// openVPNAAD ata los secretos cifrados a su uso.
var openVPNAAD = []byte("osat-openvpn-secrets")

func (s *Store) openVPNPath() string { return filepath.Join(s.dir, "openvpn.json") }

// openVPNLegacySecretsPath es donde guardaban los secretos versiones de prueba anteriores (aparte de
// openvpn.json): se lee si openvpn.json no los trae y se borra al guardar.
func (s *Store) openVPNLegacySecretsPath() string { return filepath.Join(s.dir, "openvpn.secrets") }

// readOpenVPN lee openvpn.json (vacío, sin error, si no hay). Los secretos que todavía estén en el
// archivo aparte quedan en Secrets.
func (s *Store) readOpenVPN() (openVPNFile, error) {
	var f openVPNFile
	b, err := os.ReadFile(s.openVPNPath())
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, err
	}
	if len(f.Secrets) == 0 {
		legacy, err := os.ReadFile(s.openVPNLegacySecretsPath())
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return f, err
		}
		f.Secrets = legacy
	}
	return f, nil
}

// OpenVPN devuelve la VPN OpenVPN guardada (Conf vacío si no hay o no se puede leer: qué VPN está
// activada no sale de acá, ver ActiveVPN).
func (s *Store) OpenVPN() OpenVPN {
	s.mu.RLock()
	defer s.mu.RUnlock()
	f, _ := s.readOpenVPN()
	return f.OpenVPN
}

// OpenVPNSecrets devuelve los secretos guardados (vacío si no hay ninguno).
func (s *Store) OpenVPNSecrets() (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]string{}
	f, err := s.readOpenVPN()
	if err != nil {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", err)
	}
	if len(f.Secrets) == 0 {
		return out, nil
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
	if len(f.Secrets) < n {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", errors.New("openvpn.json"))
	}
	plain, err := g.Open(nil, f.Secrets[:n], f.Secrets[n:], openVPNAAD)
	if err != nil {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", err)
	}
	if err := json.Unmarshal(plain, &out); err != nil {
		return nil, i18n.Err("vpn.ovpnSecretsUnreadable", err)
	}
	return out, nil
}

// SaveOpenVPN guarda la VPN y, si secrets no es nil, reemplaza los secretos guardados (con nil se
// conservan). La configuración y los secretos se escriben juntos, en un solo archivo: si falla,
// queda lo que había.
func (s *Store) SaveOpenVPN(v OpenVPN, secrets map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.readOpenVPN()
	if err != nil {
		return err // sin poder leer lo guardado no se pisa (se perderían los secretos)
	}
	f := openVPNFile{OpenVPN: v, Secrets: old.Secrets}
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
		f.Secrets = g.Seal(nonce, nonce, plain, openVPNAAD)
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(s.openVPNPath(), b); err != nil {
		return err
	}
	os.Remove(s.openVPNLegacySecretsPath()) // ya están en openvpn.json
	return nil
}

// ErrOpenVPNLeftover: la VPN OpenVPN se borró, pero quedó el archivo de secretos de una versión de
// prueba anterior (openvpn.secrets) con su clave en el keyring. Volver a borrar lo intenta de nuevo.
var ErrOpenVPNLeftover = errors.New("openvpn.secrets")

// DeleteOpenVPN borra la VPN OpenVPN con sus secretos (están en el mismo archivo, así que se van
// juntos). Si falla, queda todo como estaba. La clave del keyring se borra después: si quedara, no
// descifra nada. Si lo único que falla es borrar el archivo aparte de antes, la VPN ya no está y
// devuelve ErrOpenVPNLeftover.
func (s *Store) DeleteOpenVPN() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.openVPNPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(s.openVPNLegacySecretsPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Err("vpn.ovpnLeftover", fmt.Errorf("%w: %v", ErrOpenVPNLeftover, err))
	}
	deleteSecret(keyringService, openVPNKeyID)
	return nil
}

// OpenVPNLeftover dice si quedó el archivo de secretos de una versión de prueba anterior sin la
// VPN (un borrado que no pudo con él): se puede volver a borrar.
func (s *Store) OpenVPNLeftover() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, errConf := os.Stat(s.openVPNPath())
	_, errLegacy := os.Stat(s.openVPNLegacySecretsPath())
	return errors.Is(errConf, os.ErrNotExist) && errLegacy == nil
}

// openVPNKey lee la clave de los secretos del keyring. Con create, si no hay ninguna la crea; si hay
// una o no se puede leer (el keyring falla), no: se pisaría la clave de lo ya cifrado.
func openVPNKey(create bool) ([]byte, error) {
	v, err := secretGet(keyringService, openVPNKeyID)
	if err == nil {
		if key, err := base64.StdEncoding.DecodeString(v); err == nil && len(key) == 32 {
			return key, nil
		}
		return nil, errors.New(openVPNKeyID)
	}
	if !create || !errors.Is(err, keyring.ErrNotFound) {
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

// ---------- VPN activada ----------

// Las VPN que puede haber activadas (los mismos valores que vpn.KindWireGuard y vpn.KindOpenVPN).
const (
	activeWireGuard = "wireguard"
	activeOpenVPN   = "openvpn"
)

func (s *Store) activeVPNPath() string { return filepath.Join(s.dir, "vpn-active") }

// ActiveVPN dice qué VPN está activada ("wireguard", "openvpn" o "" si ninguna): un solo archivo,
// vpn-active, así elegir una es una sola escritura. Si no está (osat de antes), sale de los
// Enabled de cada VPN. Si no se puede leer, devuelve el error: no es lo mismo que ninguna (con la
// VPN activada, las conexiones no tienen que salir directo).
func (s *Store) ActiveVPN() (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, err := os.ReadFile(s.activeVPNPath())
	if err == nil {
		switch k := string(b); k {
		case "", activeWireGuard, activeOpenVPN:
			return k, nil
		default:
			return "", errors.New("vpn-active: " + k)
		}
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	// Solo el campo enabled: un error en otro campo no lo esconde.
	var wg struct {
		Enabled bool `json:"enabled"`
	}
	if b, err := os.ReadFile(s.vpnPath()); err == nil && json.Unmarshal(b, &wg) == nil && wg.Enabled {
		return activeWireGuard, nil
	}
	ov, err := s.readOpenVPN()
	if err != nil {
		return "", err
	}
	if ov.Enabled {
		return activeOpenVPN, nil
	}
	return "", nil
}

// SetActiveVPN guarda qué VPN está activada (ver ActiveVPN).
func (s *Store) SetActiveVPN(kind string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeAtomic(s.activeVPNPath(), []byte(kind))
}
