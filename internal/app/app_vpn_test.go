package app

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"

	"osat/internal/vpn"
)

// testOpenVPNFiles arma los archivos que da un servidor OpenVPN: CA, certificado y clave del
// cliente y la clave de tls-auth.
func testOpenVPNFiles(t *testing.T) map[string]string {
	t.Helper()
	pemOf := func(typ string, b []byte) string { return string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: b})) }
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "ca"}, IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, caTpl, caTpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, _ := x509.ParseCertificate(caDER)
	cliKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cliTpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "cliente"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	cliDER, err := x509.CreateCertificate(rand.Reader, cliTpl, caCert, &cliKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalPKCS8PrivateKey(cliKey)
	ta := make([]byte, 256)
	rand.Read(ta)
	return map[string]string{
		"ca.crt":      pemOf("CERTIFICATE", caDER),
		"cliente.crt": pemOf("CERTIFICATE", cliDER),
		"cliente.key": pemOf("PRIVATE KEY", keyDER),
		"ta.key":      "-----BEGIN OpenVPN Static key V1-----\n" + hex.EncodeToString(ta) + "\n-----END OpenVPN Static key V1-----\n",
	}
}

// El recorrido de Ajustes → VPN: importar el .ovpn con sus archivos, editar el texto que muestra
// osat (sin secretos) y activar una u otra VPN.
func TestOpenVPNSettingsFlow(t *testing.T) {
	a := newExportApp(t)
	defer vpn.Stop()
	files := testOpenVPNFiles(t)
	conf := "client\r\nremote 127.0.0.1 9\r\nca ca.crt\r\ncert cliente.crt\r\nkey cliente.key\r\ntls-auth ta.key 1\r\nauth-user-pass\r\n"

	if _, err := a.OpenVpnSave(conf, files, "ana", ""); err == nil {
		t.Fatal("auth-user-pass sin contraseña no dio error")
	}
	info, err := a.OpenVpnSave(conf, files, " ana ", "secreta")
	if err != nil {
		t.Fatal(err)
	}
	o := info.OpenVPN
	if !o.Configured || !o.NeedsAuth || o.Username != "ana" || info.Active != "" || info.WireGuard.Configured {
		t.Errorf("info = %+v", info)
	}
	keyLine := strings.Split(files["cliente.key"], "\n")[1]
	if strings.Contains(o.Conf, keyLine) || strings.Contains(o.Conf, "secreta") || !strings.Contains(o.Conf, "<key>\n</key>") {
		t.Errorf("el texto que ve el frontend tiene secretos:\n%s", o.Conf)
	}

	// Guardar el texto que muestra osat (bloques vacíos, sin contraseña) conserva los secretos.
	info, err = a.OpenVpnSave(o.Conf+"\nverb 3", nil, "ana", "")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := a.openVPNConfig()
	if err != nil || cfg.Key == "" || cfg.TLSAuth == "" || cfg.Password != "secreta" {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
	// Sacar un bloque vacío deja de usar ese secreto.
	info, err = a.OpenVpnSave(strings.Replace(info.OpenVPN.Conf, "<tls-auth>\n</tls-auth>", "", 1), nil, "ana", "otra")
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := a.openVPNConfig(); err != nil || cfg.TLSAuth != "" || cfg.Password != "otra" {
		t.Fatalf("config = %+v, %v", cfg, err)
	}

	// Con las dos configuradas se activa una por vez.
	priv := make([]byte, 32)
	rand.Read(priv)
	pub, _ := curve25519.X25519(priv, curve25519.Basepoint)
	wg := "[Interface]\nPrivateKey = " + base64.StdEncoding.EncodeToString(priv) + "\nAddress = 10.9.0.2/32\n[Peer]\nPublicKey = " +
		base64.StdEncoding.EncodeToString(pub) + "\nEndpoint = 127.0.0.1:51820\n"
	if _, err := a.VpnSave(wg); err != nil {
		t.Fatal(err)
	}
	info, err = a.VpnSetActive(vpn.KindOpenVPN)
	if err != nil {
		t.Fatal(err)
	}
	if info.Active != vpn.KindOpenVPN || info.Status.Kind != vpn.KindOpenVPN || a.store.VPN().Enabled || !a.store.OpenVPN().Enabled {
		t.Errorf("OpenVPN activa: %+v", info)
	}
	info, err = a.VpnSetActive(vpn.KindWireGuard)
	if err != nil {
		t.Fatal(err)
	}
	if info.Active != vpn.KindWireGuard || info.Status.Kind != vpn.KindWireGuard || !a.store.VPN().Enabled || a.store.OpenVPN().Enabled {
		t.Errorf("WireGuard activa: %+v", info)
	}
	// Borrar la que no está activada no apaga la otra.
	if info, err = a.OpenVpnDelete(); err != nil || info.OpenVPN.Configured || info.Active != vpn.KindWireGuard || vpn.Current().State == vpn.StateOff {
		t.Errorf("después de borrar OpenVPN: %+v, %v", info, err)
	}
	if _, err := a.VpnSetActive(vpn.KindOpenVPN); err == nil {
		t.Error("activar OpenVPN sin configurar no dio error")
	}
	if _, err := a.VpnSetActive("ipsec"); err == nil {
		t.Error("un tipo desconocido no dio error")
	}
	if info, err = a.VpnSetActive(""); err != nil || info.Active != "" || info.Status.State != vpn.StateOff || a.store.VPN().Enabled {
		t.Errorf("apagada: %+v, %v", info, err)
	}
}

// Los archivos elegidos en el selector se devuelven por nombre (sin la carpeta); uno enorme no se lee.
func TestReadVpnFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, size int) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(strings.Repeat("a", size)), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	got, err := readVpnFiles([]string{write("perfil.ovpn", 10), write("ca.crt", 3)})
	if err != nil || len(got) != 2 || got["perfil.ovpn"] != strings.Repeat("a", 10) || got["ca.crt"] != "aaa" {
		t.Errorf("readVpnFiles = %v, %v", got, err)
	}
	// Un .p12 (binario) va en base64, como en el bloque <pkcs12>.
	bin := []byte{0x30, 0x82, 0xff, 0x00, 0xfe}
	p12 := filepath.Join(dir, "cliente.p12")
	if err := os.WriteFile(p12, bin, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readVpnFiles([]string{p12}); err != nil || got["cliente.p12"] != base64.StdEncoding.EncodeToString(bin) {
		t.Errorf("binario = %v, %v", got, err)
	}
	if got, err := readVpnFiles(nil); err != nil || len(got) != 0 {
		t.Errorf("sin archivos (cancelado) = %v, %v", got, err)
	}
	if _, err := readVpnFiles([]string{write("enorme.ovpn", vpnFileMax+1)}); err == nil {
		t.Error("un archivo enorme no dio error")
	}
	if _, err := (&App{}).VpnPickFiles("ipsec"); err == nil {
		t.Error("un tipo desconocido no dio error")
	}
}
