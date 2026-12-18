package store

import (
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
	for _, p := range []string{s.openVPNPath(), s.openVPNSecretsPath()} {
		b, _ := os.ReadFile(p)
		if strings.Contains(string(b), "CLAVE") || strings.Contains(string(b), "secreta") {
			t.Errorf("un secreto quedó sin cifrar en %s", p)
		}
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
