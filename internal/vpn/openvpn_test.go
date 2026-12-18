package vpn

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ooni/minivpn/pkg/config"
	"software.sslmate.com/src/go-pkcs12"

	"osat/internal/i18n"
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
	want := []OpenVPNRemote{{"vpn1.example.com", "1194", "udp", ""}, {"203.0.113.7", "443", "tcp", ""}}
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
		"sin key-direction":    r + pki + "<tls-auth>\n" + ta + "\n</tls-auth>\n",
		"[inline] sin bloque":  r + pki + "tls-crypt [inline]\n",
		"verify-x509-name":     r + pki + "verify-x509-name servidor cn\n",
		"línea de 2 MiB":       r + pki + "# " + strings.Repeat("x", 2<<20) + "\n",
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
	// tls-auth con otro digest: llega a esa validación (con key-direction 1, que también se exige).
	_, err := ParseOpenVPN("auth SHA256\nkey-direction 1\n"+r+pki+"<tls-auth>\n"+ta+"\n</tls-auth>\n", "", "")
	if want := i18n.Err("vpn.ovpnTLSAuthDigest", "SHA256"); err == nil || err.Error() != want.Error() {
		t.Errorf("tls-auth con SHA256: err = %v, quería %v", err, want)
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
	full, err := InlineOpenVPNFiles(conf, files)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseOpenVPN(full, "", "")
	if err != nil {
		t.Fatalf("%v\n%s", err, full)
	}
	if c.KeyDir != 1 || c.TLSAuth == "" || c.Username != "ana" || c.Password != "secreta" || !c.NeedsAuth {
		t.Errorf("config = %+v", c)
	}
	// Sin el archivo, avisa cuál falta.
	part, err := InlineOpenVPNFiles(conf, map[string]string{"ca.crt": ca})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ParseOpenVPN(part, "", "")
	if err == nil || !strings.Contains(err.Error(), "cliente.crt") {
		t.Errorf("sin los archivos: err = %v", err)
	}
	// Dos archivos que se llaman igual (sin mirar mayúsculas): no se elige uno al azar.
	if _, err := InlineOpenVPNFiles(conf, map[string]string{"ca.crt": ca, "CA.crt": ca}); err == nil {
		t.Error("nombres repetidos: no dio error")
	}
	// El mismo archivo nombrado muchas veces no arma un .ovpn gigante.
	big := "remote vpn.example.com\n" + strings.Repeat("ca ca.crt\n", 10)
	if _, err := InlineOpenVPNFiles(big, map[string]string{"ca.crt": strings.Repeat("x", 512<<10)}); err == nil {
		t.Error("demasiado grande: no dio error")
	}
	// Ni con bloques que ya trae el .ovpn (un <dh> que después se ignora).
	line := strings.Repeat("x", 900<<10)
	dh := "remote vpn.example.com\n<dh>\n" + strings.Repeat(line+"\n", 5) + "</dh>\n"
	if _, err := InlineOpenVPNFiles(dh, nil); err == nil {
		t.Error("bloques grandes: no dio error")
	}
}

// proto udp6, tcp4-client…: la familia de IP sigue hasta la conexión con el servidor.
func TestParseOpenVPNFamily(t *testing.T) {
	ca, cert, key := testPKI(t)
	pki := "<ca>\n" + ca + "</ca>\n<cert>\n" + cert + "</cert>\n<key>\n" + key + "</key>\n"
	c, err := ParseOpenVPN("proto udp6\nremote a.example.com\nremote b.example.com 443 tcp4-client\nremote c.example.com 80 tcp\n"+pki, "", "")
	if err != nil {
		t.Fatal(err)
	}
	want := []OpenVPNRemote{{"a.example.com", "1194", "udp", "6"}, {"b.example.com", "443", "tcp", "4"}, {"c.example.com", "80", "tcp", ""}}
	for i, r := range want {
		if c.Remotes[i] != r {
			t.Errorf("remote %d = %+v, want %+v", i, c.Remotes[i], r)
		}
	}
}

// testServerCert es un certificado de servidor con el sujeto en este orden (como el de un servidor
// de OpenVPN hecho con easy-rsa).
func testServerCert(t *testing.T, rdns ...[2]string) []byte {
	t.Helper()
	oids := map[string]asn1.ObjectIdentifier{
		"C": {2, 5, 4, 6}, "ST": {2, 5, 4, 8}, "L": {2, 5, 4, 7}, "O": {2, 5, 4, 10}, "OU": {2, 5, 4, 11},
		"CN": {2, 5, 4, 3}, "emailAddress": {1, 2, 840, 113549, 1, 9, 1},
	}
	var seq pkix.RDNSequence
	for _, kv := range rdns {
		seq = append(seq, pkix.RelativeDistinguishedNameSET{{Type: oids[kv[0]], Value: kv[1]}})
	}
	raw, err := asn1.Marshal(seq)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), RawSubject: raw, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// El sujeto se escribe como OpenVPN: testdata/subject-openvpn27.crt (de una CA de prueba) con lo que
// imprimió OpenVPN 2.7 al validarlo (VERIFY OK): coma sin escapar en el valor, businessCategory y un
// RDN con dos atributos.
func TestOvpnSubjectLikeOpenVPN(t *testing.T) {
	b, err := os.ReadFile("testdata/subject-openvpn27.crt")
	if err != nil {
		t.Fatal(err)
	}
	blk, _ := pem.Decode(b)
	cert, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	const want = "C=AR, O=Example, Inc., businessCategory=Private Organization, serialNumber=7 + CN=esc"
	if got := ovpnSubject(cert); got != want {
		t.Errorf("ovpnSubject = %q\nOpenVPN:       %q", got, want)
	}
}

// verify-x509-name: el servidor tiene que ser el que dice el .ovpn (si no, no recibe la contraseña).
func TestOpenVPNVerifyServer(t *testing.T) {
	der := testServerCert(t, [2]string{"C", "AR"}, [2]string{"ST", "Santa Fe"}, [2]string{"L", "Reconquista"},
		[2]string{"O", "UTN"}, [2]string{"emailAddress", "tic@example.edu.ar"}, [2]string{"CN", "UTNServer"})
	for _, tc := range []struct {
		name, typ string
		ok        bool
	}{
		{"C=AR, ST=Santa Fe, L=Reconquista, O=UTN, emailAddress=tic@example.edu.ar, CN=UTNServer", "subject", true},
		{"C=AR, ST=Santa Fe, L=Reconquista, O=UTN, CN=UTNServer", "subject", false},
		{"CN=UTNServer", "subject", false},
		{"UTNServer", "name", true},
		{"UTNServe", "name", false},
		{"UTN", "name-prefix", true},
		{"Otro", "name-prefix", false},
	} {
		c := OpenVPNConfig{VerifyName: tc.name, VerifyType: tc.typ}
		if err := c.verifyServer(der); (err == nil) != tc.ok {
			t.Errorf("%s %q: err = %v", tc.typ, tc.name, err)
		}
	}

	// Del .ovpn (con comillas, como lo escribe OpenVPN) a las opciones de minivpn.
	conf, _, _, _, _ := testOVPN(t)
	c, err := ParseOpenVPN(conf+`verify-x509-name "C=AR, ST=Santa Fe, L=Reconquista, O=UTN, emailAddress=tic@example.edu.ar, CN=UTNServer"`+"\n", "", "")
	if err != nil {
		t.Fatal(err)
	}
	o, err := c.minivpnOptions(c.Remotes[0])
	if err != nil {
		t.Fatal(err)
	}
	if c.VerifyType != "subject" || o.VerifyServerCert == nil || o.VerifyServerCert(der) != nil {
		t.Errorf("VerifyType %q, VerifyServerCert %v", c.VerifyType, o.VerifyServerCert != nil)
	}
	other := testServerCert(t, [2]string{"CN", "UTNServer"})
	if o.VerifyServerCert(other) == nil {
		t.Error("otro servidor de la misma CA: aceptado")
	}
	c, _ = ParseOpenVPN(conf+"verify-x509-name UTN name-prefix\n", "", "")
	if c.VerifyName != "UTN" || c.VerifyType != "name-prefix" {
		t.Errorf("name-prefix: %q %q", c.VerifyName, c.VerifyType)
	}
}

// Las credenciales de un proxy (<http-proxy-user-pass>, que osat no usa) no se guardan en el texto.
func TestSplitOpenVPNProxyCreds(t *testing.T) {
	pub, secrets, _, _ := SplitOpenVPNSecrets("remote vpn.example.com\n<http-proxy-user-pass>\nana\nsecreta\n</http-proxy-user-pass>\nverb 3")
	if strings.Contains(pub, "secreta") || strings.Contains(pub, "http-proxy-user-pass") || len(secrets) != 0 || !strings.Contains(pub, "verb 3") {
		t.Errorf("texto que se guarda:\n%s", pub)
	}
	// Los nombres de los archivos se comparan sin mirar mayúsculas A-Z, nada más (como el frontend).
	if OpenVPNFileKey(`C:\x\CA.Crt`) != "ca.crt" || OpenVPNFileKey("İ.crt") == OpenVPNFileKey("i̇.crt") {
		t.Error("OpenVPNFileKey")
	}
}

// Un archivo de certificado que trae también la clave (PEM combinado, como cert y key del mismo
// archivo): la clave no queda sin cifrar en el texto que se guarda.
func TestSplitOpenVPNKeyInCert(t *testing.T) {
	ca, cert, key := testPKI(t)
	conf := "remote vpn.example.com\n<ca>\n" + ca + "</ca>\n<cert>\n" + cert + key + "</cert>\n<key>\n" + key + "</key>\n"
	pub, secrets, _, _ := SplitOpenVPNSecrets(conf)
	if strings.Contains(pub, "PRIVATE KEY") || secrets["key"] == "" || !strings.Contains(pub, "BEGIN CERTIFICATE") {
		t.Fatalf("texto que se guarda:\n%s", pub)
	}
	if _, err := ParseOpenVPN(FillOpenVPNSecrets(pub, secrets), "", ""); err != nil {
		t.Fatal(err)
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
	o, err := c.minivpnOptions(c.Remotes[1])
	if err != nil {
		t.Fatal(err)
	}
	if o.Remote != "203.0.113.7" || o.Port != "443" || o.Proto.String() != "tcp" || o.Cipher != "AES-256-GCM" || o.Compress != "stub" {
		t.Errorf("opciones = %+v", o)
	}
	// La clave de tls-auth va en memoria, sin los comentarios: nada en disco.
	if o.Username != "" || len(o.Cert) == 0 || len(o.Key) == 0 || o.TLSAuthPath != "" || o.TLSCryptPath != "" || len(o.TLSCrypt) != 0 {
		t.Errorf("opciones = %+v", o)
	}
	if b := string(o.TLSAuth); !strings.HasPrefix(b, ovpnStaticBegin+"\n") || strings.Contains(b, "#") {
		t.Errorf("clave de tls-auth:\n%s", b)
	}
	if o.TLSMinVersion != "" {
		t.Errorf("TLSMinVersion = %q", o.TLSMinVersion)
	}
	c13, err := ParseOpenVPN(conf+"tls-version-min 1.3 or-highest\n", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if o, _ := c13.minivpnOptions(c13.Remotes[0]); o.TLSMinVersion != "1.3" {
		t.Errorf("tls-version-min 1.3: %q", o.TLSMinVersion)
	}
	if _, err := ParseOpenVPN(conf+"tls-version-min 1.4\n", "", ""); err == nil {
		t.Error("tls-version-min 1.4: no dio error")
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

// minivpn no sabe renegociar: la conexión se entera de lo que manda el servidor y de cuándo pide
// renegociar por minivpn, que los avisa después de autenticar el paquete. Lo que llega por el socket
// sin más (cualquiera puede mandar un datagrama) no cuenta.
func TestOvpnConnHooks(t *testing.T) {
	c := newOvpnConn()
	server, client := net.Pipe()
	defer server.Close()
	c.Conn = client
	o := &config.OpenVPNOptions{}
	c.hook(o)
	go server.Write([]byte{3 << 3, 0, 0}) // parece un P_CONTROL_SOFT_RESET_V1
	if _, err := c.Read(make([]byte, 16)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.reneg:
		t.Fatal("aviso de renegociar por bytes sin autenticar")
	default:
	}
	if !c.got.Load() || !c.lastRecv().IsZero() {
		t.Fatalf("got %v, lastRecv %v", c.got.Load(), c.lastRecv())
	}
	o.ServerAlive()
	if c.lastRecv().IsZero() {
		t.Fatal("ServerAlive no cuenta")
	}
	o.ServerSoftReset()
	o.ServerSoftReset() // dos veces: no hace panic
	select {
	case <-c.reneg:
	default:
		t.Fatal("ServerSoftReset sin aviso")
	}
}

// Con la VPN OpenVPN activada y sin sesión, Dial falla (no sale directo); con una configuración que
// no sirve queda en error.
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
		// Sin <ca> en el .ovpn, los demás certificados del .p12 son la CA y no van en la cadena del
		// cliente (como en OpenVPN): un certificado de más agranda el handshake.
		if c.CA != strings.TrimSpace(ca) || strings.Count(c.Cert, "BEGIN CERTIFICATE") != 1 || c.Key == "" {
			t.Errorf("%s: config = %+v", name, c)
		}
		// Como archivo aparte, al importar: queda como <ca>, <cert> y <key> (la clave, entre los secretos).
		conf := "remote vpn.example.com 1194\npkcs12 cliente.p12\ntls-crypt ta.key\n"
		inl, err := InlineOpenVPNFiles(conf, map[string]string{"cliente.p12": p12, "ta.key": ta})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		full, err := ExpandOpenVPNPKCS12(inl)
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
	// Los demás certificados del .p12 siguen en la cadena del cliente (los intermedios que el servidor
	// puede necesitar), aunque la CA sea otra.
	if n := strings.Count(c.Cert, "BEGIN CERTIFICATE"); n != 2 {
		t.Errorf("cadena del cliente con %d certificados, quería 2", n)
	}
	full, err := ExpandOpenVPNPKCS12("remote vpn.example.com\n<ca>\n" + otherCA + "</ca>\n<pkcs12>\n" + p12 + "\n</pkcs12>\n")
	if err != nil || strings.Count(full, "<ca>") != 1 || strings.Count(full, "BEGIN CERTIFICATE") != 3 {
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
