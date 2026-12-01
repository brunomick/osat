package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"

	"osat/internal/i18n"
)

// DefaultCreds son las credenciales por defecto: las usan las conexiones con
// UseDefaultCreds y, si les falta, las que no tienen usuario o contraseña
// propios. Se guardan en defaults.json; la contraseña, en el keyring.
type DefaultCreds struct {
	User      string `json:"user"`
	Domain    string `json:"domain,omitempty"` // solo RDP
	HasSecret bool   `json:"hasSecret"`

	// Gateway por defecto (solo RDP): lo usan las conexiones con UseDefaultGateway. Sin GatewayUser, el gateway
	// usa las mismas credenciales que el equipo; su contraseña va al keyring (defaultGatewaySecretID).
	Gateway          string `json:"gateway,omitempty"`
	GatewayUser      string `json:"gatewayUser,omitempty"`
	GatewayDomain    string `json:"gatewayDomain,omitempty"`
	GatewayHasSecret bool   `json:"gatewayHasSecret,omitempty"`
}

// DefaultCredsInput es lo que envía el frontend. Secret vacío + KeepSecret=true
// conserva la contraseña guardada. Lo mismo GatewaySecret y KeepGatewaySecret con la del gateway por defecto.
type DefaultCredsInput struct {
	DefaultCreds
	Secret            string `json:"secret"`
	KeepSecret        bool   `json:"keepSecret"`
	GatewaySecret     string `json:"gatewaySecret"`
	KeepGatewaySecret bool   `json:"keepGatewaySecret"`
}

// defaultSecretID es la entrada del keyring de la contraseña por defecto (no choca con los uuid de las conexiones).
const defaultSecretID = "default-credentials"

// defaultGatewaySecretID es la entrada del keyring de la contraseña del gateway por defecto.
const defaultGatewaySecretID = "default-gateway"

func (s *Store) defaultsPath() string { return filepath.Join(s.dir, "defaults.json") }

func (s *Store) loadDefaults() error {
	b, err := os.ReadFile(s.defaultsPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &s.defaults); err != nil {
		return i18n.Err("data.invalidDefaultsJsonV", err)
	}
	return nil
}

func (s *Store) saveDefaultsLocked() error {
	b, err := json.MarshalIndent(s.defaults, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.defaultsPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.defaultsPath())
}

// Defaults devuelve las credenciales por defecto (sin la contraseña).
func (s *Store) Defaults() DefaultCreds {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.defaults
}

// SaveDefaults guarda las credenciales por defecto y su contraseña en el keyring.
func (s *Store) SaveDefaults(in DefaultCredsInput) (DefaultCreds, error) {
	d := DefaultCreds{User: strings.TrimSpace(in.User), Domain: strings.TrimSpace(in.Domain),
		Gateway: strings.TrimSpace(in.Gateway), GatewayUser: strings.TrimSpace(in.GatewayUser), GatewayDomain: strings.TrimSpace(in.GatewayDomain)}
	if d.Gateway == "" { // sin gateway no hay credenciales del gateway
		d.GatewayUser, d.GatewayDomain, in.GatewaySecret, in.KeepGatewaySecret = "", "", "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case in.Secret != "":
		if err := keyring.Set(keyringService, defaultSecretID, in.Secret); err != nil {
			return DefaultCreds{}, i18n.Err("data.couldnTSaveTheSecret", err)
		}
		d.HasSecret = true
	case in.KeepSecret:
		d.HasSecret = s.defaults.HasSecret
	default:
		deleteSecret(keyringService, defaultSecretID)
	}
	switch {
	case in.GatewaySecret != "":
		if err := keyring.Set(keyringService, defaultGatewaySecretID, in.GatewaySecret); err != nil {
			return DefaultCreds{}, i18n.Err("data.couldnTSaveTheSecret", err)
		}
		d.GatewayHasSecret = true
	case in.KeepGatewaySecret:
		d.GatewayHasSecret = s.defaults.GatewayHasSecret
	default:
		deleteSecret(keyringService, defaultGatewaySecretID)
	}
	s.defaults = d
	return d, s.saveDefaultsLocked()
}

// DefaultGatewaySecret lee la contraseña del gateway por defecto ("" si no hay).
func (s *Store) DefaultGatewaySecret() string {
	if !s.Defaults().GatewayHasSecret {
		return ""
	}
	v, err := keyring.Get(keyringService, defaultGatewaySecretID)
	if err != nil {
		return ""
	}
	return v
}

// DefaultSecret lee la contraseña por defecto ("" si no hay).
func (s *Store) DefaultSecret() string {
	if !s.Defaults().HasSecret {
		return ""
	}
	v, err := keyring.Get(keyringService, defaultSecretID)
	if err != nil {
		return ""
	}
	return v
}

// WithDefaults devuelve c con el usuario (y el dominio, en RDP) por defecto
// donde corresponde: siempre si usa las credenciales por defecto, y si no,
// solo los que le faltan. Con UseDefaultGateway, también el gateway por defecto con
// sus credenciales (Gateway vacío si ya no hay uno).
func (s *Store) WithDefaults(c Connection) Connection {
	if c.Protocol == ProtoVNC || c.Protocol == ProtoMongo {
		return c // VNC no tiene usuario; el de MongoDB es el de la cadena de conexión
	}
	d := s.Defaults()
	if d.User != "" && (c.UseDefaultCreds || c.User == "") {
		c.User = d.User
	}
	if c.Protocol == ProtoRDP && d.Domain != "" && (c.UseDefaultCreds || c.Domain == "") {
		c.Domain = d.Domain
	}
	if c.Protocol == ProtoRDP && c.UseDefaultGateway {
		c.Gateway, c.GatewayUser, c.GatewayDomain, c.GatewayUseDefaultCreds = d.Gateway, d.GatewayUser, d.GatewayDomain, false
	}
	return c
}

// SecretFor devuelve la contraseña con la que conectar c: la por defecto si
// la usa, si no la suya y, si no tiene, la por defecto. Para una clave o el
// agente no hay contraseña por defecto (el secreto sería la passphrase).
func (s *Store) SecretFor(c Connection) string {
	if c.Protocol == ProtoMongo { // solo la suya: la por defecto es de los servidores
		if c.HasSecret {
			return s.Secret(c.ID)
		}
		return ""
	}
	if c.UseDefaultCreds {
		return s.DefaultSecret()
	}
	if c.HasSecret {
		if v := s.Secret(c.ID); v != "" {
			return v
		}
	}
	if c.AuthType == AuthPassword || c.Protocol == ProtoVNC {
		return s.DefaultSecret()
	}
	return ""
}

// SetUseDefaultCreds marca (o desmarca) las conexiones del grupo group y sus
// subgrupos ("" = todas) para que usen las credenciales por defecto. Devuelve cuántas cambiaron.
func (s *Store) SetUseDefaultCreds(group string, on bool) (int, error) {
	group = NormalizeGroup(group)
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id, c := range s.conns {
		if group != "" && !isWithin(c.Group, group) || c.UseDefaultCreds == on || c.Protocol == ProtoMongo {
			continue
		}
		c.UseDefaultCreds = on
		if on && c.Protocol != ProtoVNC && c.Protocol != ProtoRDP {
			c.AuthType, c.KeyPath = AuthPassword, "" // SSH: la por defecto es una contraseña
		}
		s.conns[id] = c
		n++
	}
	if n == 0 {
		return 0, nil
	}
	return n, s.saveLocked()
}
