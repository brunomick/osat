package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestVPNSaveLoadDelete(t *testing.T) {
	keyring.MockInit()
	s := newTestStore(t)
	if v := s.VPN(); v.Conf != "" || v.Enabled {
		t.Fatalf("sin VPN guardada: %+v", v)
	}
	if err := s.SaveVPN(VPN{Conf: "[Interface]\nAddress = 10.0.0.2/32", Enabled: true}, "CLAVE="); err != nil {
		t.Fatal(err)
	}
	if v := s.VPN(); !v.Enabled || !strings.Contains(v.Conf, "10.0.0.2") {
		t.Errorf("VPN = %+v", v)
	}
	if s.VPNKey() != "CLAVE=" {
		t.Errorf("VPNKey = %q", s.VPNKey())
	}
	// La clave no queda en el archivo.
	b, _ := os.ReadFile(s.vpnPath())
	if strings.Contains(string(b), "CLAVE=") {
		t.Errorf("la clave quedó en vpn.json: %s", b)
	}
	// Guardar sin clave conserva la del keyring.
	if err := s.SaveVPN(VPN{Conf: "x", Enabled: false}, ""); err != nil {
		t.Fatal(err)
	}
	if s.VPNKey() != "CLAVE=" {
		t.Errorf("VPNKey después de guardar sin clave = %q", s.VPNKey())
	}
	if err := s.DeleteVPN(); err != nil {
		t.Fatal(err)
	}
	if v := s.VPN(); v.Conf != "" || s.VPNKey() != "" {
		t.Errorf("después de borrar: %+v, clave %q", v, s.VPNKey())
	}
}

// Si no se puede escribir openvpn.json, vuelven los secretos de antes: nunca la configuración vieja
// con los secretos nuevos.
func TestOpenVPNSaveFailureKeepsPair(t *testing.T) {
	keyring.MockInit()
	s := newTestStore(t)
	if err := s.SaveOpenVPN(OpenVPN{Conf: "remote a\n<key>\n</key>"}, map[string]string{"key": "vieja"}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.openVPNPath()+".tmp", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveOpenVPN(OpenVPN{Conf: "remote b\n<key>\n</key>"}, map[string]string{"key": "nueva"}); err == nil {
		t.Fatal("no dio error")
	}
	sec, err := s.OpenVPNSecrets()
	if err != nil || sec["key"] != "vieja" || s.OpenVPN().Conf != "remote a\n<key>\n</key>" {
		t.Errorf("después del error: %q %v, %q", sec["key"], err, s.OpenVPN().Conf)
	}
}

func TestOpenVPNSaveLoadDelete(t *testing.T) {
	keyring.MockInit()
	s := newTestStore(t)
	if v := s.OpenVPN(); v.Conf != "" || v.Enabled {
		t.Fatalf("sin VPN guardada: %+v", v)
	}
	if sec, err := s.OpenVPNSecrets(); err != nil || len(sec) != 0 {
		t.Fatalf("sin secretos: %v, %v", sec, err)
	}
	// Una clave RSA de 4096 bits no entra en una entrada del keyring de Windows: va al archivo cifrado.
	big := "-----BEGIN PRIVATE KEY-----\n" + strings.Repeat("CLAVE", 800) + "\n-----END PRIVATE KEY-----"
	sec := map[string]string{"key": big, "password": "secreta"}
	if err := s.SaveOpenVPN(OpenVPN{Conf: "remote vpn.example.com\n<key>\n</key>", Username: "ana", Enabled: true}, sec); err != nil {
		t.Fatal(err)
	}
	if v := s.OpenVPN(); !v.Enabled || v.Username != "ana" || !strings.Contains(v.Conf, "vpn.example.com") {
		t.Errorf("OpenVPN = %+v", v)
	}
	got, err := s.OpenVPNSecrets()
	if err != nil || got["key"] != big || got["password"] != "secreta" {
		t.Fatalf("secretos = %v, %v", got, err)
	}
	b, _ := os.ReadFile(s.openVPNPath())
	if strings.Contains(string(b), "CLAVE") || strings.Contains(string(b), "secreta") || !strings.Contains(string(b), `"secrets"`) {
		t.Errorf("openvpn.json:\n%s", b)
	}
	// Guardar sin secretos los conserva; con secretos, se reemplazan (con la misma clave del keyring).
	k1, _ := secretGet(keyringService, openVPNKeyID)
	if err := s.SaveOpenVPN(OpenVPN{Conf: "x", Enabled: false}, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.OpenVPNSecrets(); got["password"] != "secreta" {
		t.Errorf("después de guardar sin secretos: %v", got)
	}
	if err := s.SaveOpenVPN(OpenVPN{Conf: "x"}, map[string]string{"password": "otra"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.OpenVPNSecrets(); got["password"] != "otra" || got["key"] != "" {
		t.Errorf("después de reemplazar: %v", got)
	}
	if k2, _ := secretGet(keyringService, openVPNKeyID); k2 != k1 {
		t.Error("cambió la clave del keyring")
	}
	// Sin la clave del keyring, los secretos no se pueden leer (y se avisa).
	secretDelete(keyringService, openVPNKeyID)
	if _, err := s.OpenVPNSecrets(); err == nil {
		t.Error("sin la clave del keyring no dio error")
	}
	if err := s.DeleteOpenVPN(); err != nil {
		t.Fatal(err)
	}
	if v := s.OpenVPN(); v.Conf != "" {
		t.Errorf("después de borrar: %+v", v)
	}
	if sec, err := s.OpenVPNSecrets(); err != nil || len(sec) != 0 {
		t.Errorf("secretos después de borrar: %v, %v", sec, err)
	}
}

// Los secretos de versiones de prueba anteriores (en openvpn.secrets, aparte) se leen y pasan a
// openvpn.json al guardar.
func TestOpenVPNLegacySecrets(t *testing.T) {
	keyring.MockInit()
	s := newTestStore(t)
	if err := s.SaveOpenVPN(OpenVPN{Conf: "remote a", Enabled: true}, map[string]string{"key": "k"}); err != nil {
		t.Fatal(err)
	}
	f, _ := s.readOpenVPN()
	os.WriteFile(s.openVPNLegacySecretsPath(), f.Secrets, 0o600)
	f.Secrets = nil
	b, _ := json.Marshal(f)
	os.WriteFile(s.openVPNPath(), b, 0o600)
	if sec, err := s.OpenVPNSecrets(); err != nil || sec["key"] != "k" {
		t.Fatalf("secretos aparte: %v, %v", sec, err)
	}
	if err := s.SaveOpenVPN(OpenVPN{Conf: "remote a"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.openVPNLegacySecretsPath()); !os.IsNotExist(err) {
		t.Errorf("quedó openvpn.secrets: %v", err)
	}
	if sec, err := s.OpenVPNSecrets(); err != nil || sec["key"] != "k" {
		t.Fatalf("después de guardar: %v, %v", sec, err)
	}
}

// Si el keyring falla (no es que no haya clave), no se crea otra: lo ya cifrado quedaría ilegible.
func TestOpenVPNKeyringError(t *testing.T) {
	keyring.MockInit()
	s := newTestStore(t)
	if err := s.SaveOpenVPN(OpenVPN{Conf: "remote a"}, map[string]string{"key": "k"}); err != nil {
		t.Fatal(err)
	}
	k1, _ := secretGet(keyringService, openVPNKeyID)
	keyring.MockInitWithError(errors.New("keyring no disponible"))
	if err := s.SaveOpenVPN(OpenVPN{Conf: "remote a"}, map[string]string{"key": "otra"}); err == nil {
		t.Fatal("no dio error")
	}
	keyring.MockInit()
	secretSet(keyringService, openVPNKeyID, k1)
	if sec, err := s.OpenVPNSecrets(); err != nil || sec["key"] != "k" {
		t.Errorf("secretos: %v, %v", sec, err)
	}
}

// Un enabled de WireGuard con otro campo roto se respeta igual (sin vpn-active).
func TestActiveVPNLegacyPartial(t *testing.T) {
	keyring.MockInit()
	s := newTestStore(t)
	os.WriteFile(s.vpnPath(), []byte(`{"conf": 3, "enabled": true}`), 0o600)
	if k, err := s.ActiveVPN(); k != "wireguard" || err != nil {
		t.Errorf("ActiveVPN = %q, %v", k, err)
	}
}

// Qué VPN está activada: un solo archivo. Sin él, sale de los Enabled de antes; si no se puede leer,
// es un error (no "ninguna").
func TestActiveVPN(t *testing.T) {
	keyring.MockInit()
	s := newTestStore(t)
	if k, err := s.ActiveVPN(); k != "" || err != nil {
		t.Fatalf("sin nada: %q, %v", k, err)
	}
	s.SaveOpenVPN(OpenVPN{Conf: "remote a", Enabled: true}, nil)
	if k, err := s.ActiveVPN(); k != "openvpn" || err != nil {
		t.Fatalf("Enabled de antes: %q, %v", k, err)
	}
	s.SaveVPN(VPN{Conf: "[Interface]", Enabled: true}, "")
	if k, _ := s.ActiveVPN(); k != "wireguard" {
		t.Fatalf("las dos con Enabled: %q", k)
	}
	for _, k := range []string{"openvpn", "", "wireguard"} {
		if err := s.SetActiveVPN(k); err != nil {
			t.Fatal(err)
		}
		if got, err := s.ActiveVPN(); got != k || err != nil {
			t.Fatalf("SetActiveVPN(%q): %q, %v", k, got, err)
		}
	}
	os.WriteFile(s.activeVPNPath(), []byte("ipsec"), 0o600)
	if _, err := s.ActiveVPN(); err == nil {
		t.Error("un valor raro no dio error")
	}
	os.Remove(s.activeVPNPath())
	os.Mkdir(s.activeVPNPath(), 0o700) // no se puede leer
	if _, err := s.ActiveVPN(); err == nil {
		t.Error("sin poder leerlo no dio error")
	}
}
