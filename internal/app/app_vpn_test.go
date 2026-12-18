package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"

	"osat/internal/store"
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
	if k, _ := a.store.ActiveVPN(); info.Active != vpn.KindOpenVPN || info.Status.Kind != vpn.KindOpenVPN || k != vpn.KindOpenVPN {
		t.Errorf("OpenVPN activa: %+v", info)
	}
	info, err = a.VpnSetActive(vpn.KindWireGuard)
	if err != nil {
		t.Fatal(err)
	}
	if k, _ := a.store.ActiveVPN(); info.Active != vpn.KindWireGuard || info.Status.Kind != vpn.KindWireGuard || k != vpn.KindWireGuard {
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
	if info, err = a.VpnSetActive(""); err != nil || info.Active != "" || info.Status.State != vpn.StateOff {
		t.Errorf("apagada: %+v, %v", info, err)
	}
}

// La contraseña guardada se reusa al volver a importar el .ovpn del mismo servidor, pero no se le da
// al servidor de un .ovpn nuevo: hay que escribirla de nuevo.
func TestOpenVPNPasswordOtherServer(t *testing.T) {
	a := newExportApp(t)
	defer vpn.Stop()
	files := testOpenVPNFiles(t)
	conf := "client\nremote 127.0.0.1 9\nca ca.crt\ncert cliente.crt\nkey cliente.key\ntls-auth ta.key 1\nauth-user-pass\n"
	if _, err := a.OpenVpnSave(conf, files, "ana", "secreta"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenVpnSave(conf, files, "ana", ""); err != nil {
		t.Fatalf("mismo servidor: %v", err)
	}
	if cfg, err := a.openVPNConfig(); err != nil || cfg.Password != "secreta" {
		t.Fatalf("mismo servidor: %+v, %v", cfg, err)
	}
	other := strings.Replace(conf, "127.0.0.1", "127.0.0.2", 1)
	if _, err := a.OpenVpnSave(other, files, "ana", ""); err == nil {
		t.Fatal("otro servidor: se reusó la contraseña")
	}
	if _, err := a.OpenVpnSave(conf+"verify-x509-name otro name\n", files, "ana", ""); err == nil {
		t.Fatal("otro verify-x509-name: se reusó la contraseña")
	}
	if _, err := a.OpenVpnSave(conf, files, "otro", ""); err == nil {
		t.Fatal("otro usuario: se reusó la contraseña")
	}
	noTA := strings.Replace(conf, "tls-auth ta.key 1\n", "", 1)
	if _, err := a.OpenVpnSave(noTA, files, "ana", ""); err == nil {
		t.Fatal("sin tls-auth: se reusó la contraseña")
	}
	otherFiles := testOpenVPNFiles(t) // otra CA, mismo remote
	if _, err := a.OpenVpnSave(conf, otherFiles, "ana", ""); err == nil {
		t.Fatal("otra CA: se reusó la contraseña")
	}
	if cfg, err := a.openVPNConfig(); err != nil || cfg.Remotes[0].Host != "127.0.0.1" {
		t.Fatalf("la configuración guardada cambió: %+v, %v", cfg, err)
	}
}

// Si no se puede guardar el cambio de VPN, sigue la de antes, en disco y andando; si no se puede
// borrar OpenVPN, sigue activada.
func TestVpnSelectionFailure(t *testing.T) {
	a := newExportApp(t)
	defer vpn.Stop()
	files := testOpenVPNFiles(t)
	if _, err := a.OpenVpnSave("client\nremote 127.0.0.1 9\nca ca.crt\ncert cliente.crt\nkey cliente.key\ntls-auth ta.key 1\n", files, "", ""); err != nil {
		t.Fatal(err)
	}
	priv := make([]byte, 32)
	rand.Read(priv)
	pub, _ := curve25519.X25519(priv, curve25519.Basepoint)
	if _, err := a.VpnSave("[Interface]\nPrivateKey = " + base64.StdEncoding.EncodeToString(priv) + "\nAddress = 10.9.0.2/32\n[Peer]\nPublicKey = " +
		base64.StdEncoding.EncodeToString(pub) + "\nEndpoint = 127.0.0.1:51820\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.VpnSetActive(vpn.KindOpenVPN); err != nil {
		t.Fatal(err)
	}
	active := func() string {
		k, err := a.store.ActiveVPN()
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	// No se puede guardar cuál está activada (el temporal de vpn-active es una carpeta): sigue
	// OpenVPN, guardada y andando.
	tmp := filepath.Join(a.store.Dir(), "vpn-active.tmp")
	if err := os.MkdirAll(filepath.Join(tmp, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	info, err := a.VpnSetActive(vpn.KindWireGuard)
	if err == nil {
		t.Fatal("no dio error")
	}
	if active() != vpn.KindOpenVPN || info.Active != vpn.KindOpenVPN || vpn.Current().Kind != vpn.KindOpenVPN {
		t.Errorf("después del error: %+v", info)
	}
	if _, err := a.VpnSetActive(""); err == nil || !vpn.Enabled() {
		t.Errorf("apagar sin poder guardar: err = %v, activada %v", err, vpn.Enabled())
	}
	os.RemoveAll(tmp)

	// openvpn.json no se puede borrar (pero se puede leer): OpenVPN sigue guardada, activada y andando.
	unblock := blockDelete(t, filepath.Join(a.store.Dir(), "openvpn.json"))
	info, err = a.OpenVpnDelete()
	if err == nil || !vpn.Enabled() || vpn.Current().Kind != vpn.KindOpenVPN {
		t.Errorf("borrar sin poder: err = %v, activada %v", err, vpn.Enabled())
	}
	// Lo que se muestra es OpenVPN activada, y una conexión no local va por el túnel (sin sesión con
	// el servidor: ErrDown), no directo.
	if !info.OpenVPN.Configured || info.Active != vpn.KindOpenVPN || info.Status.Kind != vpn.KindOpenVPN {
		t.Errorf("lo que se muestra: %+v", info)
	}
	if _, err := vpn.Dial(context.Background(), "tcp", "192.0.2.1:80"); !errors.Is(err, vpn.ErrDown) {
		t.Errorf("Dial = %v, quería ErrDown", err)
	}
	if cfg, err := a.openVPNConfig(); err != nil || cfg.Key == "" || active() != vpn.KindOpenVPN {
		t.Errorf("después de no poder borrar: %v, %q", err, active())
	}
	unblock()
	if _, err := a.OpenVpnDelete(); err != nil || vpn.Enabled() || active() != "" {
		t.Errorf("borrar: err = %v, activada %v", err, vpn.Enabled())
	}
	if _, err := os.Stat(filepath.Join(a.store.Dir(), "openvpn.json")); !os.IsNotExist(err) {
		t.Errorf("quedó openvpn.json: %v", err)
	}
}

// Si no se puede leer qué VPN está activada, al abrir osat queda activada y en error: nada sale
// directo hasta que se elija en Ajustes.
func TestVpnAutoStartUnreadable(t *testing.T) {
	a := newExportApp(t)
	defer vpn.Stop()
	if err := os.Mkdir(filepath.Join(a.store.Dir(), "vpn-active"), 0o700); err != nil {
		t.Fatal(err)
	}
	a.vpnAutoStart()
	if !vpn.Enabled() || vpn.Current().State != vpn.StateError {
		t.Fatalf("estado = %+v", vpn.Current())
	}
	// Se muestra como activada sin saber cuál (no como apagada), y se puede desactivar.
	if info := a.VpnGet(); info.Active != "" || !info.ActiveUnknown {
		t.Errorf("info = %+v", info)
	}
	if _, err := vpn.Dial(context.Background(), "tcp", "192.0.2.1:80"); !errors.Is(err, vpn.ErrDown) {
		t.Errorf("Dial = %v, quería ErrDown", err)
	}
}

// Sin vpn-active (osat de antes), borrar la VPN que estaba activada por su enabled también la apaga:
// la selección se lee antes de borrar la configuración.
func TestVpnDeleteLegacyActive(t *testing.T) {
	a := newExportApp(t)
	defer vpn.Stop()
	files := testOpenVPNFiles(t)
	if _, err := a.OpenVpnSave("client\nremote 127.0.0.1 9\nca ca.crt\ncert cliente.crt\nkey cliente.key\ntls-auth ta.key 1\n", files, "", ""); err != nil {
		t.Fatal(err)
	}
	ov := a.store.OpenVPN()
	ov.Enabled = true
	if err := a.store.SaveOpenVPN(ov, nil); err != nil {
		t.Fatal(err)
	}
	a.vpnAutoStart()
	if !vpn.Enabled() || vpn.Current().Kind != vpn.KindOpenVPN {
		t.Fatalf("no arrancó por el enabled de antes: %+v", vpn.Current())
	}
	if _, err := a.OpenVpnDelete(); err != nil || vpn.Enabled() {
		t.Errorf("borrar: err = %v, activada %v", err, vpn.Enabled())
	}
	if k, err := a.store.ActiveVPN(); k != "" || err != nil {
		t.Errorf("activada después de borrar: %q, %v", k, err)
	}
}

// Si al borrar OpenVPN queda el archivo de claves de una versión anterior, la VPN se borra y se
// desactiva igual, se avisa, y borrar de nuevo lo limpia.
func TestOpenVpnDeleteLeftover(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("hace falta poder impedir borrar un archivo y no el otro de la misma carpeta")
	}
	a := newExportApp(t)
	defer vpn.Stop()
	files := testOpenVPNFiles(t)
	if _, err := a.OpenVpnSave("client\nremote 127.0.0.1 9\nca ca.crt\ncert cliente.crt\nkey cliente.key\ntls-auth ta.key 1\n", files, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.VpnSetActive(vpn.KindOpenVPN); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(a.store.Dir(), "openvpn.secrets")
	if err := os.WriteFile(legacy, []byte("cifrado de antes"), 0o600); err != nil {
		t.Fatal(err)
	}
	unblock := blockDelete(t, legacy)
	info, err := a.OpenVpnDelete()
	if !errors.Is(err, store.ErrOpenVPNLeftover) || vpn.Enabled() || info.Active != "" || info.OpenVPN.Configured || !info.OpenVPN.Leftover {
		t.Errorf("borrar con lo de antes trabado: err = %v, activada %v, info %+v", err, vpn.Enabled(), info)
	}
	unblock()
	if info, err := a.OpenVpnDelete(); err != nil || info.OpenVPN.Leftover {
		t.Errorf("borrar de nuevo: err = %v, info %+v", err, info)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Errorf("quedó openvpn.secrets: %v", err)
	}
}

// Borrar la VPN que está andando la apaga aunque no se pueda guardar la selección (vpn-active no
// se puede escribir): su configuración ya no está.
func TestVpnDeleteRunningSelectionUnwritable(t *testing.T) {
	a := newExportApp(t)
	defer vpn.Stop()
	files := testOpenVPNFiles(t)
	if _, err := a.OpenVpnSave("client\nremote 127.0.0.1 9\nca ca.crt\ncert cliente.crt\nkey cliente.key\ntls-auth ta.key 1\n", files, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.VpnSetActive(vpn.KindOpenVPN); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(a.store.Dir(), "vpn-active.tmp")
	if err := os.MkdirAll(filepath.Join(tmp, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmp)
	if _, err := a.OpenVpnDelete(); err == nil || vpn.Enabled() {
		t.Errorf("borrar: err = %v, activada %v", err, vpn.Enabled())
	}
	// Y si vpn-active no se puede leer, se apaga igual la que está andando.
	os.RemoveAll(tmp)
	if _, err := a.OpenVpnSave("client\nremote 127.0.0.1 9\nca ca.crt\ncert cliente.crt\nkey cliente.key\ntls-auth ta.key 1\n", files, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.VpnSetActive(vpn.KindOpenVPN); err != nil {
		t.Fatal(err)
	}
	active := filepath.Join(a.store.Dir(), "vpn-active")
	os.Remove(active)
	os.MkdirAll(filepath.Join(active, "x"), 0o700)
	defer os.RemoveAll(active)
	if _, err := a.OpenVpnDelete(); vpn.Enabled() {
		t.Errorf("borrar con vpn-active ilegible: err = %v, activada %v", err, vpn.Enabled())
	}
}

// blockDelete hace que el archivo path no se pueda borrar (sí leer) hasta llamar a lo que devuelve:
// en Windows, teniéndolo abierto; en el resto, con su carpeta de solo lectura.
func blockDelete(t *testing.T, path string) func() {
	t.Helper()
	if runtime.GOOS == "windows" {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return func() { f.Close() }
	}
	if os.Geteuid() == 0 {
		t.Skip("como root los permisos no impiden borrar")
	}
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	return func() { os.Chmod(dir, 0o700) }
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
	// Dos archivos con el mismo nombre (de carpetas distintas, sin mirar mayúsculas): el .ovpn los
	// nombra igual, no se elige uno al azar.
	sub := filepath.Join(dir, "otra")
	os.Mkdir(sub, 0o700)
	if err := os.WriteFile(filepath.Join(sub, "CA.crt"), []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readVpnFiles([]string{write("ca.crt", 3), filepath.Join(sub, "CA.crt")}); err == nil {
		t.Error("nombres repetidos no dio error")
	}
	if _, err := (&App{}).VpnPickFiles("ipsec"); err == nil {
		t.Error("un tipo desconocido no dio error")
	}
}
