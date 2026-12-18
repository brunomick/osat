package vpn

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
	"strings"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// testPKI arma una CA y un certificado de cliente firmado por ella (PEM).
func testPKI(t *testing.T) (ca, cert, key string) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "CA de prueba"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTpl, caTpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	cliKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cliTpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "cliente"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	caCert, _ := x509.ParseCertificate(caDER)
	cliDER, err := x509.CreateCertificate(rand.Reader, cliTpl, caCert, &cliKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(cliKey)
	if err != nil {
		t.Fatal(err)
	}
	enc := func(typ string, b []byte) string { return string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: b})) }
	return enc("CERTIFICATE", caDER), enc("CERTIFICATE", cliDER), enc("PRIVATE KEY", keyDER)
}

// testStaticKey es una clave como la de openvpn --genkey (con sus comentarios).
func testStaticKey(t *testing.T) string {
	t.Helper()
	b := make([]byte, 256)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	h := hex.EncodeToString(b)
	var lines []string
	for i := 0; i < len(h); i += 32 {
		lines = append(lines, h[i:i+32])
	}
	return "#\n# 2048 bit OpenVPN static key\n#\n" + ovpnStaticBegin + "\n" + strings.Join(lines, "\n") + "\n" + ovpnStaticEnd
}

func testCryptV2Key(t *testing.T) string {
	t.Helper()
	b := make([]byte, 256+300)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	s := base64.StdEncoding.EncodeToString(b)
	var lines []string
	for i := 0; i < len(s); i += 64 {
		lines = append(lines, s[i:min(i+64, len(s))])
	}
	return ovpnCryptV2Begin + "\n" + strings.Join(lines, "\n") + "\n" + ovpnCryptV2End
}

// testOVPN es un .ovpn típico de un servidor propio, con todo adentro.
func testOVPN(t *testing.T) (conf, ca, cert, key, ta string) {
	ca, cert, key = testPKI(t)
	ta = testStaticKey(t)
	conf = `# generado por el servidor
client
dev tun
proto udp
remote vpn1.example.com 1194
remote 203.0.113.7 443 tcp-client
resolv-retry infinite
nobind
persist-key
persist-tun
remote-cert-tls server
data-ciphers CHACHA20-POLY1305:AES-256-GCM
cipher AES-256-CBC
auth SHA1
key-direction 1
dhcp-option DNS 10.8.0.1
dhcp-option DNS fd00::1
redirect-gateway def1
script-security 2
up /etc/openvpn/update-resolv-conf
verb 3
<ca>
` + ca + `</ca>
<cert>
` + cert + `</cert>
<key>
` + key + `</key>
<tls-auth>
` + ta + `
</tls-auth>
<dh>
cualquier cosa
</dh>
`
	return
}

func TestParseOpenVPN(t *testing.T) {
	conf, _, _, _, _ := testOVPN(t)
	c, err := ParseOpenVPN(conf, "", "")
	if err != nil {
		t.Fatal(err)
	}
	want := []OpenVPNRemote{{"vpn1.example.com", "1194", "udp"}, {"203.0.113.7", "443", "tcp"}}
	if len(c.Remotes) != 2 || c.Remotes[0] != want[0] || c.Remotes[1] != want[1] {
		t.Errorf("Remotes = %+v", c.Remotes)
	}
	if c.Cipher != "AES-256-GCM" || c.Auth != "SHA1" || c.KeyDir != 1 || c.Compress != "" {
		t.Errorf("Cipher %q Auth %q KeyDir %d Compress %q", c.Cipher, c.Auth, c.KeyDir, c.Compress)
	}
	if len(c.DNS) != 1 || c.DNS[0].String() != "10.8.0.1" { // el IPv6 se ignora
		t.Errorf("DNS = %v", c.DNS)
	}
	if c.TLSAuth == "" || c.CA == "" || c.Cert == "" || c.Key == "" || c.NeedsAuth {
		t.Errorf("faltan datos: %+v", c)
	}
	if got := c.Remotes[1].String(); got != "203.0.113.7:443 (TCP)" {
		t.Errorf("String = %q", got)
	}
}

func TestParseOpenVPNDefaults(t *testing.T) {
	ca, cert, key := testPKI(t)
	base := "remote vpn.example.com\n<ca>\n" + ca + "</ca>\n<cert>\n" + cert + "</cert>\n<key>\n" + key + "</key>\n"
	c, err := ParseOpenVPN(base, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if r := c.Remotes[0]; r.Port != "1194" || r.Proto != "udp" {
		t.Errorf("remote = %+v", r)
	}
	if c.Cipher != ovpnDefaultCipher || c.Auth != "SHA1" {
		t.Errorf("Cipher %q Auth %q", c.Cipher, c.Auth)
	}
	for conf, cipher := range map[string]string{
		"cipher aes-128-cbc\n":                        "AES-128-CBC",
		"data-ciphers AES-128-GCM:AES-256-GCM\n":      "AES-128-GCM",
		"ncp-ciphers AES-256-CBC\ncipher AES-128-CBC": "AES-256-CBC",
	} {
		c, err := ParseOpenVPN(base+conf, "", "")
		if err != nil || c.Cipher != cipher {
			t.Errorf("%q: Cipher %q, err %v", conf, c.Cipher, err)
		}
	}
	for conf, comp := range map[string]string{"compress\n": "stub", "compress stub\n": "stub", "comp-lzo no\n": "lzo-no"} {
		c, err := ParseOpenVPN(base+conf, "", "")
		if err != nil || c.Compress != comp {
			t.Errorf("%q: Compress %q, err %v", conf, c.Compress, err)
		}
	}
	c, err = ParseOpenVPN("port 443\nproto tcp\n"+base, "", "")
	if err != nil || c.Remotes[0].Port != "443" || c.Remotes[0].Proto != "tcp" {
		t.Errorf("port/proto: %+v, %v", c.Remotes, err)
	}
	// Solo usuario y contraseña, sin certificado de cliente.
	userOnly := "remote vpn.example.com 1194\nauth-user-pass\n<ca>\n" + ca + "</ca>\n"
	if _, err := ParseOpenVPN(userOnly, "", ""); err == nil {
		t.Error("auth-user-pass sin credenciales no dio error")
	}
	c, err = ParseOpenVPN(userOnly, " ana ", "secreta")
	if err != nil || !c.NeedsAuth || c.Username != "ana" || c.Password != "secreta" {
		t.Errorf("auth-user-pass: %+v, %v", c, err)
	}
	// Sin auth-user-pass, las credenciales no se usan.
	c, err = ParseOpenVPN(base, "ana", "secreta")
	if err != nil || c.Username != "" || c.Password != "" {
		t.Errorf("credenciales sin auth-user-pass: %+v, %v", c, err)
	}
}

func TestParseOpenVPNErrors(t *testing.T) {
	ca, cert, key := testPKI(t)
	ta := testStaticKey(t)
	pki := "<ca>\n" + ca + "</ca>\n<cert>\n" + cert + "</cert>\n<key>\n" + key + "</key>\n"
	r := "remote vpn.example.com 1194\n"
	encKey := "-----BEGIN ENCRYPTED PRIVATE KEY-----\nMIIB\n-----END ENCRYPTED PRIVATE KEY-----\n"
	for name, conf := range map[string]string{
		"sin remote":           pki,
		"tap":                  "dev tap\n" + r + pki,
		"proto raro":           "proto sctp\n" + r + pki,
		"puerto":               "remote vpn.example.com 99999\n" + pki,
		"archivo que falta":    r + "ca ca.crt\n<cert>\n" + cert + "</cert>\n<key>\n" + key + "</key>\n",
		"comp-lzo":             "comp-lzo\n" + r + pki,
		"compress lz4":         "compress lz4-v2\n" + r + pki,
		"cifrado":              "cipher BF-CBC\n" + r + pki,
		"data-ciphers":         "data-ciphers CHACHA20-POLY1305\n" + r + pki,
		"auth":                 "auth SHA384\n" + r + pki,
		"bloque sin cerrar":    r + "<ca>\n" + ca,
		"bloque vacío":         r + pki + "<tls-auth>\n</tls-auth>\n",
		"sin ca":               r + "<cert>\n" + cert + "</cert>\n<key>\n" + key + "</key>\n",
		"ca inválida":          r + "<ca>\nhola\n</ca>\n<cert>\n" + cert + "</cert>\n<key>\n" + key + "</key>\n",
		"cert sin key":         r + "<ca>\n" + ca + "</ca>\n<cert>\n" + cert + "</cert>\n",
		"key cifrada":          r + "<ca>\n" + ca + "</ca>\n<cert>\n" + cert + "</cert>\n<key>\n" + encKey + "</key>\n",
		"sin identificarse":    r + "<ca>\n" + ca + "</ca>\n",
		"dos claves":           r + pki + "<tls-auth>\n" + ta + "\n</tls-auth>\n<tls-crypt>\n" + ta + "\n</tls-crypt>\n",
		"key-direction 0":      r + pki + "key-direction 0\n<tls-auth>\n" + ta + "\n</tls-auth>\n",
		"tls-auth con SHA256":  "auth SHA256\n" + r + pki + "<tls-auth>\n" + ta + "\n</tls-auth>\n",
		"clave estática corta": r + pki + "<tls-crypt>\n" + ovpnStaticBegin + "\nabcd\n" + ovpnStaticEnd + "\n</tls-crypt>\n",
		"tls-crypt-v2 corta":   r + pki + "<tls-crypt-v2>\n" + ovpnCryptV2Begin + "\nAAAA\n" + ovpnCryptV2End + "\n</tls-crypt-v2>\n",
		"connection":           r + pki + "<connection>\nremote otro 1194\n</connection>\n",
		"pkcs12":               r + "pkcs12 cliente.p12\n",
		"proxy":                r + pki + "http-proxy proxy.example.com 8080\n",
	} {
		if _, err := ParseOpenVPN(conf, "", ""); err == nil {
			t.Errorf("%s: no dio error", name)
		}
	}
	// tls-crypt y tls-crypt-v2 válidas.
	for _, conf := range []string{
		r + pki + "<tls-crypt>\n" + ta + "\n</tls-crypt>\n",
		r + pki + "<tls-crypt-v2>\n" + testCryptV2Key(t) + "\n</tls-crypt-v2>\n",
		r + pki + "tls-auth [inline] 1\n<tls-auth>\n" + ta + "\n</tls-auth>\n",
	} {
		if _, err := ParseOpenVPN(conf, "", ""); err != nil {
			t.Errorf("válida: %v", err)
		}
	}
}

// El .ovpn que apunta a archivos (lo que da easy-rsa o un panel) más los archivos importados junto
// con él queda con todo adentro.
func TestInlineOpenVPNFiles(t *testing.T) {
	ca, cert, key := testPKI(t)
	ta := testStaticKey(t)
	conf := strings.Join([]string{
		"client",
		"remote vpn.example.com 1194 udp",
		"ca ca.crt",
		`cert C:\\Users\\ana\\OpenVPN\\cliente.crt`,
		`key "/home/ana/mis claves/cliente.key"`,
		"tls-auth ta.key 1",
		"auth-user-pass credenciales.txt",
	}, "\n")
	files := map[string]string{
		"CA.crt":           ca,
		"cliente.crt":      cert,
		"cliente.key":      key,
		"ta.key":           strings.ReplaceAll(ta, "\n", "\r\n"),
		"credenciales.txt": "ana\nsecreta\n",
		"otro.txt":         "no se usa",
	}
	full := InlineOpenVPNFiles(conf, files)
	c, err := ParseOpenVPN(full, "", "")
	if err != nil {
		t.Fatalf("%v\n%s", err, full)
	}
	if c.KeyDir != 1 || c.TLSAuth == "" || c.Username != "ana" || c.Password != "secreta" || !c.NeedsAuth {
		t.Errorf("config = %+v", c)
	}
	// Sin el archivo, avisa cuál falta.
	_, err = ParseOpenVPN(InlineOpenVPNFiles(conf, map[string]string{"ca.crt": ca}), "", "")
	if err == nil || !strings.Contains(err.Error(), "cliente.crt") {
		t.Errorf("sin los archivos: err = %v", err)
	}
}

// Los secretos salen del texto que se guarda y se muestra, y vuelven a entrar para usarlo.
func TestOpenVPNSecretsRoundTrip(t *testing.T) {
	conf, _, _, key, ta := testOVPN(t)
	conf += "<auth-user-pass>\nana\nsecreta\n</auth-user-pass>\n"
	pub, secrets, user, pass := SplitOpenVPNSecrets(conf)
	keyBody := strings.Split(key, "\n")[1]
	taBody := strings.Split(ta, "\n")[5]
	for _, s := range []string{keyBody, taBody, "secreta"} {
		if strings.Contains(pub, s) {
			t.Errorf("el texto sin secretos tiene %q", s)
		}
	}
	if !strings.Contains(pub, "<key>\n</key>") || !strings.Contains(pub, "<tls-auth>\n</tls-auth>") || !OpenVPNNeedsAuth(pub) {
		t.Errorf("texto sin secretos:\n%s", pub)
	}
	if !strings.Contains(pub, "<dh>\ncualquier cosa\n</dh>") {
		t.Errorf("los bloques que no son secretos tienen que quedar:\n%s", pub)
	}
	if user != "ana" || pass != "secreta" || !strings.Contains(secrets["key"], keyBody) || !strings.Contains(secrets["tls-auth"], taBody) {
		t.Errorf("secretos = %v, %q, %q", secrets, user, pass)
	}
	used := UsedOpenVPNSecrets(pub)
	if !used["key"] || !used["tls-auth"] || used["tls-crypt"] {
		t.Errorf("UsedOpenVPNSecrets = %v", used)
	}
	if _, err := ParseOpenVPN(pub, user, pass); err == nil {
		t.Error("el texto sin secretos no tendría que servir solo")
	}
	c, err := ParseOpenVPN(FillOpenVPNSecrets(pub, secrets), user, pass)
	if err != nil {
		t.Fatal(err)
	}
	if c.Key == "" || c.TLSAuth == "" || c.Username != "ana" {
		t.Errorf("config = %+v", c)
	}
	// Volver a separar un texto ya separado no pierde nada.
	pub2, secrets2, _, _ := SplitOpenVPNSecrets(pub)
	if pub2 != pub || len(secrets2) != 0 {
		t.Errorf("segunda vez: %v\n%s", secrets2, pub2)
	}
}

func TestOvpnFields(t *testing.T) {
	for in, want := range map[string]string{
		`remote vpn.example.com 1194 # comentario`: "remote|vpn.example.com|1194",
		`; todo comentario`:                        "",
		`key "mis claves/cliente.key"`:             "key|mis claves/cliente.key",
		`ca 'C:\certs\ca.crt'`:                     `ca|C:\certs\ca.crt`,
		`cert C:\\certs\\cliente.crt`:              `cert|C:\certs\cliente.crt`,
		"auth-user-pass\tclave#1.txt":              "auth-user-pass|clave#1.txt",
	} {
		if got := strings.Join(ovpnFields(in), "|"); got != want {
			t.Errorf("%q = %q, quería %q", in, got, want)
		}
	}
}

// Las claves de tls-auth van a un archivo temporal (minivpn solo las lee de ahí), sin los comentarios.
func TestMinivpnOptions(t *testing.T) {
	conf, _, _, _, _ := testOVPN(t)
	c, err := ParseOpenVPN(conf+"compress stub\n", "", "")
	if err != nil {
		t.Fatal(err)
	}
	o, cleanup, err := c.minivpnOptions(c.Remotes[1])
	if err != nil {
		t.Fatal(err)
	}
	if o.Remote != "203.0.113.7" || o.Port != "443" || o.Proto.String() != "tcp" || o.Cipher != "AES-256-GCM" || o.Compress != "stub" {
		t.Errorf("opciones = %+v", o)
	}
	if o.Username != "" || len(o.Cert) == 0 || len(o.Key) == 0 || o.TLSAuthPath == "" || o.TLSCryptPath != "" {
		t.Errorf("opciones = %+v", o)
	}
	b, err := os.ReadFile(o.TLSAuthPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), ovpnStaticBegin+"\n") || strings.Contains(string(b), "#") {
		t.Errorf("archivo de la clave:\n%s", b)
	}
	cleanup()
	if _, err := os.Stat(o.TLSAuthPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("el archivo temporal quedó: %v", err)
	}
}

// El logger se queda con el error del handshake TLS (minivpn solo lo deja en el log) y corta la espera.
func TestOvpnLogger(t *testing.T) {
	failed := 0
	l := &ovpnLogger{fail: func() { failed++ }}
	l.Warnf("datachannel: %s", "error decrypting")
	l.Warnf("%s: %s", "tlssession: worker", "server says: bad auth")
	l.Warn("openvpn handshake error: context canceled")
	l.Warnf("%s: %s", "tlssession: worker", "worker is shutting down")
	if l.failure() != "server says: bad auth" || failed != 1 {
		t.Errorf("failure = %q, fail llamado %d veces", l.failure(), failed)
	}
	if err := describeOvpnErr(errors.New("x"), l, nil); !errors.Is(err, errOvpnAuthFailed) {
		t.Errorf("describeOvpnErr = %v", err)
	}
}

// Con la VPN OpenVPN activada y sin sesión, Dial falla (no sale directo); con una configuración que
// no sirve queda en error.
// minivpn no sabe renegociar: la conexión avisa cuando el servidor lo pide (P_CONTROL_SOFT_RESET_V1),
// mirando el opcode de cada paquete, también con TCP, donde un paquete puede llegar en partes.
func TestOvpnConnSoftReset(t *testing.T) {
	renegotiating := func(c *ovpnConn) bool {
		select {
		case <-c.reneg:
			return true
		default:
			return false
		}
	}
	udp := &ovpnConn{reneg: make(chan struct{})}
	for _, op := range []byte{7, 8, 4, 5, 9} { // los del handshake, los de datos y los ACK
		udp.watch([]byte{op << 3, 1, 2})
	}
	if renegotiating(udp) {
		t.Fatal("UDP: aviso sin soft reset")
	}
	udp.watch([]byte{ovpnSoftReset<<3 | 1, 0, 0})
	if !renegotiating(udp) {
		t.Fatal("UDP: sin aviso")
	}

	// TCP: [largo][paquete]... partido en lecturas que no coinciden con los paquetes. Un byte de
	// datos igual al opcode del soft reset no tiene que contar.
	stream := []byte{0, 3, 4 << 3, ovpnSoftReset << 3, ovpnSoftReset << 3, 0, 2, 9 << 3, 0}
	tcp := &ovpnConn{reneg: make(chan struct{}), stream: true}
	for _, part := range [][]byte{stream[:1], stream[1:4], stream[4:6], stream[6:]} {
		tcp.watch(part)
	}
	if renegotiating(tcp) {
		t.Fatal("TCP: aviso sin soft reset")
	}
	tcp.watch([]byte{0})
	tcp.watch([]byte{1, ovpnSoftReset << 3})
	if !renegotiating(tcp) {
		t.Fatal("TCP: sin aviso")
	}
}

func TestOpenVPNFailsClosed(t *testing.T) {
	if err := StartOpenVPN(OpenVPNConfig{}); err == nil {
		t.Fatal("StartOpenVPN con una configuración vacía no dio error")
	}
	if s := Current(); s.State != StateError || s.Kind != KindOpenVPN || s.Error == "" {
		t.Errorf("Current = %+v", s)
	}
	Stop()

	conf, _, _, _, _ := testOVPN(t)
	conf = strings.Replace(conf, "remote vpn1.example.com 1194", "remote 127.0.0.1 9", 1) // nadie contesta
	c, err := ParseOpenVPN(conf, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := StartOpenVPN(c); err != nil {
		t.Fatal(err)
	}
	defer Stop()
	if s := Current(); s.State != StateConnecting || s.Kind != KindOpenVPN || s.Server != "127.0.0.1:9 (UDP)" {
		t.Errorf("Current = %+v", s)
	}
	if _, err := DialTimeout("tcp", "10.8.0.1:22", time.Second); !errors.Is(err, ErrDown) {
		t.Errorf("Dial sin sesión: err = %v, quería ErrDown", err)
	}
	Stop()
	if s := Current(); s.State != StateOff {
		t.Errorf("Current = %+v", s)
	}
}

// De punta a punta contra un servidor OpenVPN de verdad (no corre en CI): OSAT_OPENVPN_TEST_CONF es
// un .ovpn con todo adentro (más OSAT_OPENVPN_TEST_USER y _PASS si pide auth-user-pass) y
// OSAT_OPENVPN_TEST_DIAL, un host:puerto TCP del otro lado del túnel.
func TestOpenVPNServer(t *testing.T) {
	path, target := os.Getenv("OSAT_OPENVPN_TEST_CONF"), os.Getenv("OSAT_OPENVPN_TEST_DIAL")
	if path == "" || target == "" {
		t.Skip("sin OSAT_OPENVPN_TEST_CONF y OSAT_OPENVPN_TEST_DIAL")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseOpenVPN(string(b), os.Getenv("OSAT_OPENVPN_TEST_USER"), os.Getenv("OSAT_OPENVPN_TEST_PASS"))
	if err != nil {
		t.Fatal(err)
	}
	if err := StartOpenVPN(c); err != nil {
		t.Fatal(err)
	}
	defer Stop()
	deadline := time.Now().Add(40 * time.Second)
	for Current().State != StateOn {
		if time.Now().After(deadline) {
			t.Fatalf("no conectó: %+v", Current())
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Logf("conectada: %+v", Current())
	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		conn, err := Dial(ctx, "tcp", target)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		buf := make([]byte, 256)
		n, err := conn.Read(buf)
		conn.Close()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s respondió: %q", target, buf[:n])
	}
	if d := os.Getenv("OSAT_OPENVPN_TEST_WAIT"); d != "" {
		// Para probar los pings y la reconexión: la sesión tiene que seguir (o volver) después de esperar.
		wait, err := time.ParseDuration(d)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(wait)
		deadline := time.Now().Add(2 * time.Minute)
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			conn, err := Dial(ctx, "tcp", target)
			cancel()
			if err == nil {
				conn.Close()
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("después de %s: %v (%+v)", wait, err, Current())
			}
			time.Sleep(time.Second)
		}
		t.Logf("después de %s: %+v", wait, Current())
	}
}

// testP12 arma un .p12 (en base64, como el bloque <pkcs12>) con el certificado y la clave de testPKI.
func testP12(t *testing.T, enc *pkcs12.Encoder, password string) (p12, ca string) {
	t.Helper()
	ca, certPEM, keyPEM := testPKI(t)
	parse := func(s string) []byte {
		b, _ := pem.Decode([]byte(s))
		return b.Bytes
	}
	cert, err := x509.ParseCertificate(parse(certPEM))
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(parse(ca))
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.ParsePKCS8PrivateKey(parse(keyPEM))
	if err != nil {
		t.Fatal(err)
	}
	data, err := enc.Encode(key, cert, []*x509.Certificate{caCert}, password)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(data), ca
}

// El certificado, la clave y la CA pueden venir en un .p12 (pkcs12 cliente.p12 o un bloque <pkcs12>).
func TestOpenVPNPKCS12(t *testing.T) {
	ta := testStaticKey(t)
	for name, enc := range map[string]*pkcs12.Encoder{"moderno": pkcs12.Modern, "sin cifrar": pkcs12.Passwordless} {
		p12, ca := testP12(t, enc, "")
		// Pegado en el .ovpn.
		c, err := ParseOpenVPN("remote vpn.example.com 1194\n<pkcs12>\n"+p12+"\n</pkcs12>\n", "", "")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.CA != strings.TrimSpace(ca) || c.Cert == "" || c.Key == "" {
			t.Errorf("%s: config = %+v", name, c)
		}
		// Como archivo aparte, al importar: queda como <ca>, <cert> y <key> (la clave, entre los secretos).
		conf := "remote vpn.example.com 1194\npkcs12 cliente.p12\ntls-crypt ta.key\n"
		full, err := ExpandOpenVPNPKCS12(InlineOpenVPNFiles(conf, map[string]string{"cliente.p12": p12, "ta.key": ta}))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(full, "pkcs12") || !strings.Contains(full, "<ca>") || !strings.Contains(full, "<key>") {
			t.Errorf("%s: texto expandido:\n%s", name, full)
		}
		pub, secrets, _, _ := SplitOpenVPNSecrets(full)
		if secrets["key"] == "" || strings.Contains(pub, "PRIVATE KEY") {
			t.Errorf("%s: la clave del .p12 no quedó entre los secretos", name)
		}
		if _, err := ParseOpenVPN(FillOpenVPNSecrets(pub, secrets), "", ""); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// La CA del .ovpn pesa más que la del .p12.
	p12, _ := testP12(t, pkcs12.Modern, "")
	otherCA, _, _ := testPKI(t)
	c, err := ParseOpenVPN("remote vpn.example.com\n<ca>\n"+otherCA+"</ca>\n<pkcs12>\n"+p12+"\n</pkcs12>\n", "", "")
	if err != nil || c.CA != strings.TrimSpace(otherCA) {
		t.Errorf("CA del .ovpn: %v", err)
	}
	full, err := ExpandOpenVPNPKCS12("remote vpn.example.com\n<ca>\n" + otherCA + "</ca>\n<pkcs12>\n" + p12 + "\n</pkcs12>\n")
	if err != nil || strings.Count(full, "<ca>") != 1 {
		t.Errorf("expandir con <ca>: %v\n%s", err, full)
	}
	// Con contraseña, o roto, avisa.
	withPass, _ := testP12(t, pkcs12.Modern, "secreta")
	for name, p := range map[string]string{"con contraseña": withPass, "roto": "AAAA", "no es base64": "%%%"} {
		if _, err := ParseOpenVPN("remote vpn.example.com\n<pkcs12>\n"+p+"\n</pkcs12>\n", "", ""); err == nil {
			t.Errorf("%s: no dio error", name)
		}
		if _, err := ExpandOpenVPNPKCS12("remote vpn.example.com\n<pkcs12>\n" + p + "\n</pkcs12>\n"); err == nil {
			t.Errorf("%s: expandir no dio error", name)
		}
	}
	if _, err := ParseOpenVPN("remote vpn.example.com\n<pkcs12>\n"+withPass+"\n</pkcs12>\n", "", ""); err == nil || !strings.Contains(err.Error(), "contraseña") {
		t.Errorf("con contraseña: err = %v", err)
	}
	// Un .ovpn sin <pkcs12> no cambia.
	if got, err := ExpandOpenVPNPKCS12("remote x\n<ca>\nA\n</ca>"); err != nil || got != "remote x\n<ca>\nA\n</ca>" {
		t.Errorf("sin pkcs12: %q, %v", got, err)
	}
}
