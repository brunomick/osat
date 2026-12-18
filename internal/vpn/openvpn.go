package vpn

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"

	"software.sslmate.com/src/go-pkcs12"

	"osat/internal/i18n"
)

// OpenVPNConfig es lo que osat usa de un archivo .ovpn. Lo que no hace falta para que osat salga
// por el túnel (rutas, scripts, redirect-gateway, etc.) se ignora, como los comandos de wg-quick.
type OpenVPNConfig struct {
	Remotes    []OpenVPNRemote // se prueban en orden
	CA         string
	Cert       string // con los extra-certs, si hay
	Key        string
	TLSAuth    string
	KeyDir     int // key-direction de tls-auth; -1 si no se indica
	TLSCrypt   string
	TLSCryptV2 string
	Cipher     string
	Auth       string
	Compress   string // "" (sin compresión), "stub" o "lzo-no"
	NeedsAuth  bool   // auth-user-pass: el servidor pide usuario y contraseña
	Username   string
	Password   string
	DNS        []netip.Addr // dhcp-option DNS del .ovpn; vacío: los nombres se resuelven con el DNS del sistema
	MTU        int          // 0: ovpnDefaultMTU
	// verify-x509-name: el certificado del servidor tiene que ser este. VerifyType es "subject" (el
	// sujeto entero, como lo escribe OpenVPN), "name" (el CN) o "name-prefix" (el CN empieza así).
	VerifyName string
	VerifyType string
	// tls-version-min: "1.3" si el .ovpn lo exige ("" para 1.2 o menos, que minivpn ya cumple).
	TLSMinVersion string
}

// OpenVPNRemote es un servidor (remote) del .ovpn.
type OpenVPNRemote struct {
	Host   string
	Port   string
	Proto  string // "udp" o "tcp"
	Family string // "4" o "6" si el proto lo fija (udp6, tcp4-client…); "" cualquiera
}

func (r OpenVPNRemote) String() string {
	return net.JoinHostPort(r.Host, r.Port) + " (" + strings.ToUpper(r.Proto) + ")"
}

// Lo que acepta minivpn. AES-192-GCM no: minivpn lo lista pero no lo implementa.
var (
	ovpnCiphers = []string{"AES-256-GCM", "AES-128-GCM", "AES-256-CBC", "AES-192-CBC", "AES-128-CBC"}
	ovpnAuths   = []string{"SHA1", "SHA256", "SHA512"}
)

// ovpnDefaultCipher se usa si el .ovpn no dice ni cipher ni data-ciphers: es el primero de la lista
// por defecto de OpenVPN 2.5+.
const ovpnDefaultCipher = "AES-256-GCM"

// Bloques del .ovpn con secretos: osat los guarda cifrados aparte y en el texto quedan vacíos.
var ovpnSecretTags = []string{"key", "tls-auth", "tls-crypt", "tls-crypt-v2"}

// Opciones que apuntan a un archivo (o a un bloque <opción> con [inline]).
var ovpnFileOptions = map[string]bool{
	"ca": true, "cert": true, "key": true, "extra-certs": true, "pkcs12": true,
	"tls-auth": true, "tls-crypt": true, "tls-crypt-v2": true, "auth-user-pass": true,
}

// ParseOpenVPN lee el texto de un .ovpn con todo adentro (bloques <ca>, <cert>, etc.). user y pass
// son las credenciales de auth-user-pass si el .ovpn no las trae en un bloque <auth-user-pass>.
func ParseOpenVPN(text, user, pass string) (OpenVPNConfig, error) {
	c := OpenVPNConfig{KeyDir: -1}
	var (
		defPort, defProto string
		defFamily         string
		cipher            string
		dataCiphers       []string
		x                 ovpnExtra
		tag               string // bloque abierto
		body              strings.Builder
		inline            = map[string]bool{} // opciones con [inline]: tiene que estar su bloque
		blocks            = map[string]bool{} // bloques que trae
	)
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	line := 0
	for sc.Scan() {
		line++
		l := strings.TrimSpace(sc.Text())
		if tag != "" {
			if l == "</"+tag+">" {
				if err := c.setBlock(tag, body.String(), &x); err != nil {
					return OpenVPNConfig{}, err
				}
				blocks[tag] = true
				tag = ""
				body.Reset()
				continue
			}
			body.WriteString(l + "\n")
			continue
		}
		if t, ok := ovpnOpenTag(l); ok {
			tag = t
			continue
		}
		f := ovpnFields(l)
		if len(f) == 0 {
			continue
		}
		k, args := strings.ToLower(strings.TrimPrefix(f[0], "--")), f[1:]
		arg := func(i int) string {
			if i < len(args) {
				return args[i]
			}
			return ""
		}
		bad := func() error { return i18n.Err("vpn.badValue", line, k) }
		switch k {
		case "remote":
			if len(args) == 0 || len(args) > 3 {
				return OpenVPNConfig{}, bad()
			}
			r := OpenVPNRemote{Host: args[0], Port: arg(1)}
			if len(args) == 3 {
				p, fam, ok := ovpnProto(args[2])
				if !ok {
					return OpenVPNConfig{}, bad()
				}
				r.Proto, r.Family = p, fam
			}
			c.Remotes = append(c.Remotes, r)
		case "proto":
			p, fam, ok := ovpnProto(arg(0))
			if !ok {
				return OpenVPNConfig{}, bad()
			}
			defProto, defFamily = p, fam
		case "port", "rport":
			defPort = arg(0)
		case "dev", "dev-type":
			if strings.HasPrefix(strings.ToLower(arg(0)), "tap") {
				return OpenVPNConfig{}, i18n.Err("vpn.ovpnUnsupported", "dev tap")
			}
		case "cipher":
			cipher = strings.ToUpper(arg(0))
		case "data-ciphers", "ncp-ciphers":
			for _, s := range strings.Split(arg(0), ":") {
				if s = strings.TrimSpace(s); s != "" {
					dataCiphers = append(dataCiphers, strings.ToUpper(s))
				}
			}
		case "auth":
			c.Auth = strings.ToUpper(arg(0))
			if !contains(ovpnAuths, c.Auth) {
				return OpenVPNConfig{}, i18n.Err("vpn.ovpnAuthDigest", arg(0), strings.Join(ovpnAuths, ", "))
			}
		case "compress":
			switch strings.ToLower(arg(0)) {
			case "", "stub":
				c.Compress = "stub" // "compress" sin algoritmo es el stub de OpenVPN
			default:
				return OpenVPNConfig{}, i18n.Err("vpn.ovpnCompression", l)
			}
		case "comp-lzo":
			if strings.ToLower(arg(0)) != "no" {
				return OpenVPNConfig{}, i18n.Err("vpn.ovpnCompression", l)
			}
			c.Compress = "lzo-no"
		case "key-direction":
			d, err := strconv.Atoi(arg(0))
			if err != nil || d < 0 || d > 1 {
				return OpenVPNConfig{}, bad()
			}
			c.KeyDir = d
		case "dhcp-option":
			// Solo IPv4: minivpn no levanta IPv6 dentro del túnel.
			if strings.EqualFold(arg(0), "DNS") {
				if a, err := netip.ParseAddr(arg(1)); err == nil && a.Is4() {
					c.DNS = append(c.DNS, a)
				}
			}
		case "tun-mtu":
			n, err := strconv.Atoi(arg(0))
			if err != nil || n < 576 || n > 65535 {
				return OpenVPNConfig{}, bad()
			}
			c.MTU = n
		case "tls-version-min":
			switch arg(0) {
			case "1.0", "1.1", "1.2": // minivpn ya exige TLS 1.2
			case "1.3":
				c.TLSMinVersion = "1.3"
			default:
				return OpenVPNConfig{}, bad()
			}
		case "verify-x509-name":
			if len(args) == 0 || len(args) > 2 || args[0] == "" {
				return OpenVPNConfig{}, bad()
			}
			c.VerifyName, c.VerifyType = args[0], "subject" // el tipo por defecto de OpenVPN
			if len(args) == 2 {
				c.VerifyType = strings.ToLower(args[1])
			}
			if c.VerifyType != "subject" && c.VerifyType != "name" && c.VerifyType != "name-prefix" {
				return OpenVPNConfig{}, bad()
			}
		case "secret", "http-proxy", "socks-proxy", "fragment":
			return OpenVPNConfig{}, i18n.Err("vpn.ovpnUnsupported", k)
		default:
			if !ovpnFileOptions[k] {
				continue // el resto no aplica
			}
			if k == "auth-user-pass" {
				c.NeedsAuth = true
			}
			if a := arg(0); a != "" && a != "[inline]" {
				return OpenVPNConfig{}, i18n.Err("vpn.ovpnMissingFile", a, k)
			}
			if arg(0) == "[inline]" && k != "auth-user-pass" { // auth-user-pass [inline] sin bloque: los campos
				inline[k] = true
			}
			if k == "tls-auth" && arg(1) != "" {
				d, err := strconv.Atoi(arg(1))
				if err != nil || d < 0 || d > 1 {
					return OpenVPNConfig{}, bad()
				}
				c.KeyDir = d
			}
			if k != "auth-user-pass" && arg(0) == "" {
				return OpenVPNConfig{}, bad()
			}
		}
	}
	if err := sc.Err(); err != nil { // una línea de más de 1 MiB: no se leyó entero
		return OpenVPNConfig{}, i18n.Err("vpn.ovpnUnreadable", err)
	}
	if tag != "" {
		return OpenVPNConfig{}, i18n.Err("vpn.ovpnUnclosed", tag)
	}
	for k := range inline {
		if !blocks[k] {
			return OpenVPNConfig{}, i18n.Err("vpn.ovpnMissingBlock", k)
		}
	}

	if defPort == "" {
		defPort = "1194"
	}
	if defProto == "" {
		defProto = "udp" // el de OpenVPN
	}
	for i := range c.Remotes {
		r := &c.Remotes[i]
		if r.Port == "" {
			r.Port = defPort
		}
		if r.Proto == "" {
			r.Proto, r.Family = defProto, defFamily
		}
		if n, err := strconv.Atoi(r.Port); err != nil || n < 1 || n > 65535 {
			return OpenVPNConfig{}, i18n.Err("vpn.ovpnBadRemote", net.JoinHostPort(r.Host, r.Port))
		}
	}

	// Cifrado: minivpn no negocia (no manda IV_CIPHERS): usa uno fijo y el servidor lo acepta si está
	// en su data-ciphers. Se toma el primero que minivpn soporte de data-ciphers, si no cipher.
	switch {
	case len(dataCiphers) > 0:
		for _, d := range dataCiphers {
			if contains(ovpnCiphers, d) {
				c.Cipher = d
				break
			}
		}
		if c.Cipher == "" {
			return OpenVPNConfig{}, i18n.Err("vpn.ovpnCipher", strings.Join(dataCiphers, ":"), strings.Join(ovpnCiphers, ", "))
		}
	case cipher != "":
		if !contains(ovpnCiphers, cipher) {
			return OpenVPNConfig{}, i18n.Err("vpn.ovpnCipher", cipher, strings.Join(ovpnCiphers, ", "))
		}
		c.Cipher = cipher
	default:
		c.Cipher = ovpnDefaultCipher
	}
	if c.Auth == "" {
		c.Auth = "SHA1" // el de OpenVPN
	}
	// El .p12 trae el certificado del cliente, su clave y la CA (lo que venga en <cert>, <key> o <ca> pesa más).
	// Como OpenVPN: los demás certificados del .p12 son la CA si el .ovpn no trae <ca>; si trae, van
	// en la cadena del cliente (por si son intermedios).
	if x.p12Cert != "" && c.Cert == "" && c.Key == "" {
		c.Cert, c.Key = x.p12Cert, x.p12Key
		if c.CA != "" && x.p12CA != "" {
			c.Cert += "\n" + x.p12CA
		}
	}
	if c.CA == "" {
		c.CA = x.p12CA
	}
	if c.Cert != "" && x.extraCerts != "" {
		c.Cert += "\n" + x.extraCerts // la cadena del certificado del cliente
	}
	if c.NeedsAuth && c.Username == "" && c.Password == "" {
		c.Username, c.Password = strings.TrimSpace(user), pass
	}
	if !c.NeedsAuth {
		c.Username, c.Password = "", ""
	}
	return c, c.validate()
}

// ovpnExtra es lo que se junta de los bloques y se resuelve al final del .ovpn.
type ovpnExtra struct {
	extraCerts             string
	p12CA, p12Cert, p12Key string
}

// setBlock guarda el contenido de un bloque <tag>…</tag>.
func (c *OpenVPNConfig) setBlock(tag, body string, x *ovpnExtra) error {
	body = strings.TrimSpace(body)
	switch tag {
	case "connection", "secret":
		return i18n.Err("vpn.ovpnUnsupported", "<"+tag+">")
	case "ca", "cert", "key", "extra-certs", "pkcs12", "tls-auth", "tls-crypt", "tls-crypt-v2", "auth-user-pass":
	default:
		return nil // <dh>, <http-proxy-user-pass>, etc.: no aplican
	}
	if body == "" {
		return i18n.Err("vpn.ovpnEmptyBlock", tag)
	}
	switch tag {
	case "ca":
		c.CA = body
	case "cert":
		c.Cert = body
	case "extra-certs":
		x.extraCerts = body
	case "pkcs12":
		var err error
		if x.p12CA, x.p12Cert, x.p12Key, err = ovpnPKCS12(body); err != nil {
			return err
		}
	case "key":
		c.Key = body
	case "tls-auth":
		c.TLSAuth = body
	case "tls-crypt":
		c.TLSCrypt = body
	case "tls-crypt-v2":
		c.TLSCryptV2 = body
	case "auth-user-pass":
		u, p, _ := strings.Cut(body, "\n")
		c.NeedsAuth, c.Username, c.Password = true, strings.TrimSpace(u), strings.TrimSpace(p)
	}
	return nil
}

// validate revisa lo que minivpn no revisa (con algunos datos inválidos hace panic).
func (c OpenVPNConfig) validate() error {
	if len(c.Remotes) == 0 {
		return i18n.Err("vpn.ovpnNoRemote")
	}
	for _, r := range c.Remotes {
		if r.Host == "" || (r.Proto != "udp" && r.Proto != "tcp") {
			return i18n.Err("vpn.ovpnBadRemote", r.Host)
		}
		if n, err := strconv.Atoi(r.Port); err != nil || n < 1 || n > 65535 {
			return i18n.Err("vpn.ovpnBadRemote", net.JoinHostPort(r.Host, r.Port))
		}
	}
	if !contains(ovpnCiphers, c.Cipher) {
		return i18n.Err("vpn.ovpnCipher", c.Cipher, strings.Join(ovpnCiphers, ", "))
	}
	if !contains(ovpnAuths, c.Auth) {
		return i18n.Err("vpn.ovpnAuthDigest", c.Auth, strings.Join(ovpnAuths, ", "))
	}
	if c.Compress != "" && c.Compress != "stub" && c.Compress != "lzo-no" {
		return i18n.Err("vpn.ovpnCompression", c.Compress)
	}
	if c.CA == "" {
		return i18n.Err("vpn.ovpnNoCA")
	}
	if !x509.NewCertPool().AppendCertsFromPEM([]byte(c.CA)) {
		return i18n.Err("vpn.ovpnBadCA")
	}
	if (c.Cert == "") != (c.Key == "") {
		return i18n.Err("vpn.ovpnCertKey")
	}
	if c.Key != "" {
		if strings.Contains(c.Key, "ENCRYPTED") {
			return i18n.Err("vpn.ovpnEncryptedKey")
		}
		if _, err := tls.X509KeyPair([]byte(c.Cert), []byte(c.Key)); err != nil {
			return i18n.Err("vpn.ovpnBadCert", err)
		}
	}
	if c.Cert == "" && !c.NeedsAuth {
		return i18n.Err("vpn.ovpnNoClientAuth")
	}
	if c.NeedsAuth && (c.Username == "" || c.Password == "") {
		return i18n.Err("vpn.ovpnNeedsUserPass")
	}
	n := 0
	for _, k := range []string{c.TLSAuth, c.TLSCrypt, c.TLSCryptV2} {
		if k != "" {
			n++
		}
	}
	if n > 1 {
		return i18n.Err("vpn.ovpnControlKeys")
	}
	if c.TLSAuth != "" {
		if _, err := ovpnStaticKey(c.TLSAuth); err != nil {
			return i18n.Err("vpn.ovpnBadStaticKey", "tls-auth")
		}
		// minivpn firma tls-auth siempre como cliente (dirección 1) y con SHA1. Sin key-direction
		// OpenVPN usa la misma clave en los dos sentidos, que tampoco es lo que hace minivpn.
		if c.KeyDir != 1 {
			return i18n.Err("vpn.ovpnKeyDirection")
		}
		if c.Auth != "SHA1" {
			return i18n.Err("vpn.ovpnTLSAuthDigest", c.Auth)
		}
	}
	if c.TLSCrypt != "" {
		if _, err := ovpnStaticKey(c.TLSCrypt); err != nil {
			return i18n.Err("vpn.ovpnBadStaticKey", "tls-crypt")
		}
	}
	if c.TLSCryptV2 != "" {
		if _, err := ovpnCryptV2Key(c.TLSCryptV2); err != nil {
			return i18n.Err("vpn.ovpnBadStaticKey", "tls-crypt-v2")
		}
	}
	return nil
}

const (
	ovpnStaticBegin  = "-----BEGIN OpenVPN Static key V1-----"
	ovpnStaticEnd    = "-----END OpenVPN Static key V1-----"
	ovpnCryptV2Begin = "-----BEGIN OpenVPN tls-crypt-v2 client key-----"
	ovpnCryptV2End   = "-----END OpenVPN tls-crypt-v2 client key-----"
)

// ovpnStaticKey devuelve la clave de tls-auth o tls-crypt en el formato que lee minivpn (sin los
// comentarios que agrega openvpn --genkey, que minivpn no saltea). Tiene que tener 256 bytes.
func ovpnStaticKey(s string) (string, error) {
	data, err := ovpnArmored(s, ovpnStaticBegin, ovpnStaticEnd)
	if err != nil {
		return "", err
	}
	b, err := hex.DecodeString(data)
	if err != nil || len(b) != 256 {
		return "", strconv.ErrSyntax
	}
	return ovpnStaticBegin + "\n" + data + "\n" + ovpnStaticEnd + "\n", nil
}

// ovpnCryptV2Key es como ovpnStaticKey para la clave de cliente de tls-crypt-v2: base64, con las
// cuatro claves (256 bytes) y la clave envuelta del servidor después.
func ovpnCryptV2Key(s string) (string, error) {
	data, err := ovpnArmored(s, ovpnCryptV2Begin, ovpnCryptV2End)
	if err != nil {
		return "", err
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(b) <= 256 {
		return "", strconv.ErrSyntax
	}
	return ovpnCryptV2Begin + "\n" + data + "\n" + ovpnCryptV2End + "\n", nil
}

// ovpnArmored devuelve lo que hay entre begin y end, sin espacios ni saltos de línea.
func ovpnArmored(s, begin, end string) (string, error) {
	var b strings.Builder
	in, done := false, false
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case l == begin:
			in = true
		case l == end:
			done = in
			in = false
		case in:
			b.WriteString(strings.Join(strings.Fields(l), ""))
		}
	}
	if !done || b.Len() == 0 {
		return "", strconv.ErrSyntax
	}
	return b.String(), nil
}

// ovpnPKCS12 saca de un .p12 en base64 (el contenido de <pkcs12>, como en OpenVPN) los certificados de
// la CA, el del cliente y su clave privada, en PEM. Solo sin contraseña: como las claves cifradas, una
// contraseña habría que pedirla cada vez.
func ovpnPKCS12(b64 string) (ca, cert, key string, err error) {
	data, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(b64), ""))
	if err != nil {
		return "", "", "", i18n.Err("vpn.ovpnBadP12", err)
	}
	k, crt, cas, err := pkcs12.DecodeChain(data, "")
	if errors.Is(err, pkcs12.ErrIncorrectPassword) {
		return "", "", "", i18n.Err("vpn.ovpnP12Password")
	}
	if err != nil {
		return "", "", "", i18n.Err("vpn.ovpnBadP12", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return "", "", "", i18n.Err("vpn.ovpnBadP12", err)
	}
	enc := func(typ string, b []byte) string {
		return strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: b})))
	}
	var cs []string
	for _, c := range cas {
		cs = append(cs, enc("CERTIFICATE", c.Raw))
	}
	return strings.Join(cs, "\n"), enc("CERTIFICATE", crt.Raw), enc("PRIVATE KEY", der), nil
}

// ExpandOpenVPNPKCS12 cambia el bloque <pkcs12> del .ovpn por los bloques <ca>, <cert> y <key> que salen
// de él (los que el .ovpn ya trae quedan), para guardarlo como los demás: la clave, entre los secretos.
func ExpandOpenVPNPKCS12(text string) (string, error) {
	has := map[string]bool{}
	for _, l := range strings.Split(text, "\n") {
		if t, ok := ovpnOpenTag(strings.TrimSpace(l)); ok {
			has[t] = true
		}
	}
	if !has["pkcs12"] {
		return text, nil
	}
	var out, body []string
	tag := ""
	for _, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		if tag == "pkcs12" {
			if l != "</pkcs12>" {
				body = append(body, l)
				continue
			}
			ca, cert, key, err := ovpnPKCS12(strings.Join(body, "\n"))
			if err != nil {
				return "", err
			}
			// Como en ParseOpenVPN: los demás certificados son la CA, o la cadena del cliente si ya hay <ca>.
			if !has["ca"] && ca != "" {
				out = append(out, "<ca>", ca, "</ca>")
			} else if has["ca"] && ca != "" {
				cert += "\n" + ca
			}
			if !has["cert"] && !has["key"] {
				out = append(out, "<cert>", cert, "</cert>", "<key>", key, "</key>")
			}
			tag, body = "", nil
			continue
		}
		if tag != "" {
			if l == "</"+tag+">" {
				tag = ""
			}
			out = append(out, raw)
			continue
		}
		if t, ok := ovpnOpenTag(l); ok {
			tag = t
			if t != "pkcs12" {
				out = append(out, raw)
			}
			continue
		}
		if f := ovpnFields(l); len(f) > 0 && strings.EqualFold(strings.TrimPrefix(f[0], "--"), "pkcs12") {
			continue // pkcs12 [inline]: el bloque ya no está
		}
		out = append(out, raw)
	}
	if tag == "pkcs12" { // sin cerrar: ParseOpenVPN lo marca
		return text, nil
	}
	return strings.Join(out, "\n"), nil
}

// verifyServer es verify-x509-name: el certificado del servidor (der, ya validado contra la CA)
// tiene que ser el que dice el .ovpn. Si no, el handshake se corta antes de mandarle el usuario y
// la contraseña.
func (c OpenVPNConfig) verifyServer(der []byte) error {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	var ok bool
	got := cert.Subject.CommonName
	switch c.VerifyType {
	case "name":
		ok = got == c.VerifyName
	case "name-prefix":
		ok = strings.HasPrefix(got, c.VerifyName)
	default:
		got = ovpnSubject(cert)
		ok = got == c.VerifyName
	}
	if !ok {
		return fmt.Errorf("verify-x509-name: el servidor es %q y el .ovpn pide %q", got, c.VerifyName)
	}
	return nil
}

// ovpnSubjectNames son los nombres cortos (los de OpenSSL) de los atributos del sujeto.
var ovpnSubjectNames = map[string]string{
	"2.5.4.3": "CN", "2.5.4.4": "SN", "2.5.4.5": "serialNumber", "2.5.4.6": "C", "2.5.4.7": "L",
	"2.5.4.8": "ST", "2.5.4.9": "street", "2.5.4.10": "O", "2.5.4.11": "OU", "2.5.4.12": "title",
	"2.5.4.15": "businessCategory", "2.5.4.17": "postalCode", "2.5.4.41": "name", "2.5.4.42": "GN", "2.5.4.43": "initials",
	"2.5.4.44": "generationQualifier", "2.5.4.46": "dnQualifier", "2.5.4.65": "pseudonym",
	"2.5.4.97": "organizationIdentifier", "1.2.840.113549.1.9.1": "emailAddress",
	"0.9.2342.19200300.100.1.1": "UID", "0.9.2342.19200300.100.1.25": "DC",
	"1.3.6.1.4.1.311.60.2.1.1": "jurisdictionL", "1.3.6.1.4.1.311.60.2.1.2": "jurisdictionST",
	"1.3.6.1.4.1.311.60.2.1.3": "jurisdictionC",
}

// ovpnSubject escribe el sujeto del certificado como OpenVPN para verify-x509-name (X509_NAME_print_ex
// con XN_FLAG_SEP_CPLUS_SPC | XN_FLAG_FN_SN): "C=AR, ST=…, CN=…", en el orden del certificado y sin
// escapar las comas de los valores (OpenVPN 2.7 escribe "O=Example, Inc.").
func ovpnSubject(cert *x509.Certificate) string {
	var seq pkix.RDNSequence
	if _, err := asn1.Unmarshal(cert.RawSubject, &seq); err != nil {
		return cert.Subject.String()
	}
	rdns := make([]string, 0, len(seq))
	for _, rdn := range seq {
		atvs := make([]string, 0, len(rdn))
		for _, atv := range rdn {
			k := ovpnSubjectNames[atv.Type.String()]
			if k == "" {
				k = atv.Type.String()
			}
			atvs = append(atvs, k+"="+fmt.Sprint(atv.Value))
		}
		rdns = append(rdns, strings.Join(atvs, " + "))
	}
	return strings.Join(rdns, ", ")
}

// ---------- Archivos y secretos ----------

// ovpnMaxSize es el tamaño máximo del .ovpn con los archivos que nombra adentro.
const ovpnMaxSize = 4 << 20

// InlineOpenVPNFiles mete en el .ovpn, como bloques, los archivos a los que apunta (ca ca.crt,
// tls-auth ta.key 1, auth-user-pass pass.txt…) que estén en files (nombre del archivo → contenido).
// Las rutas se comparan por el nombre del archivo, sin la carpeta y sin distinguir mayúsculas (dos
// archivos que así se llaman igual son un error). Los que no están quedan como estaban
// (ParseOpenVPN avisa cuál falta).
func InlineOpenVPNFiles(text string, files map[string]string) (string, error) {
	byName := map[string]string{}
	for name, content := range files {
		k := OpenVPNFileKey(name)
		if _, dup := byName[k]; dup {
			return "", i18n.Err("vpn.ovpnDupFile", baseName(name))
		}
		byName[k] = content
	}
	// Se cuenta todo lo que va al resultado antes de agregarlo (también los bloques que ya traía y
	// el mismo archivo nombrado muchas veces).
	size := 0
	var out []string
	add := func(lines ...string) error {
		for _, l := range lines {
			if size += len(l) + 1; size > ovpnMaxSize {
				return i18n.Err("vpn.ovpnTooBig", ovpnMaxSize>>20)
			}
		}
		out = append(out, lines...)
		return nil
	}
	tag := ""
	for _, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		if tag != "" {
			if l == "</"+tag+">" {
				tag = ""
			}
			if err := add(raw); err != nil {
				return "", err
			}
			continue
		}
		if t, ok := ovpnOpenTag(l); ok {
			tag = t
			if err := add(raw); err != nil {
				return "", err
			}
			continue
		}
		f := ovpnFields(l)
		if len(f) >= 2 {
			k := strings.ToLower(strings.TrimPrefix(f[0], "--"))
			if content, ok := byName[OpenVPNFileKey(f[1])]; ok && ovpnFileOptions[k] && f[1] != "[inline]" {
				if k == "tls-auth" && len(f) >= 3 {
					if err := add("key-direction " + f[2]); err != nil {
						return "", err
					}
				}
				if err := add("<"+k+">", strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n")), "</"+k+">"); err != nil {
					return "", err
				}
				continue
			}
		}
		if err := add(raw); err != nil {
			return "", err
		}
	}
	return strings.Join(out, "\n"), nil
}

// OpenVPNFileKey es cómo se comparan los nombres de los archivos importados: sin la carpeta y sin
// distinguir mayúsculas, solo de la A a la Z (igual que el frontend, que los junta con la misma regla).
func OpenVPNFileKey(name string) string {
	b := []byte(baseName(name))
	for i, ch := range b {
		if 'A' <= ch && ch <= 'Z' {
			b[i] = ch + ('a' - 'A')
		}
	}
	return string(b)
}

// SplitOpenVPNSecrets separa los secretos del .ovpn: devuelve el texto con los bloques <key>,
// <tls-auth>, <tls-crypt> y <tls-crypt-v2> vacíos, su contenido (los bloques que ya venían vacíos
// no aparecen) y el usuario y la contraseña de un bloque <auth-user-pass>, que se cambia por la
// línea auth-user-pass.
func SplitOpenVPNSecrets(text string) (pub string, secrets map[string]string, user, pass string) {
	secrets = map[string]string{}
	var out []string
	var body, block []string // block: las líneas del bloque tal como vinieron, desde la que lo abre
	tag := ""
	for _, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		if tag != "" {
			if l != "</"+tag+">" {
				body = append(body, l)
				block = append(block, raw)
				continue
			}
			content := strings.TrimSpace(strings.Join(body, "\n"))
			switch {
			case tag == "auth-user-pass":
				u, p, _ := strings.Cut(content, "\n")
				user, pass = strings.TrimSpace(u), strings.TrimSpace(p)
				out = append(out, "auth-user-pass")
			case contains(ovpnSecretTags, tag):
				if content != "" {
					secrets[tag] = content
				}
				out = append(out, "<"+tag+">", "</"+tag+">")
			case tag == "http-proxy-user-pass":
				// credenciales de un proxy, que osat no usa: no se guardan
			default:
				if tag == "ca" || tag == "cert" || tag == "extra-certs" {
					block = withoutPrivateKeys(block) // un PEM con certificado y clave: la clave va en <key>
				}
				out = append(out, block...)
				out = append(out, raw)
			}
			tag, body, block = "", nil, nil
			continue
		}
		if t, ok := ovpnOpenTag(l); ok {
			tag, block = t, []string{raw}
			continue
		}
		out = append(out, raw)
	}
	if tag != "" { // bloque sin cerrar: queda como estaba (ParseOpenVPN lo marca)
		out = append(out, block...)
	}
	return strings.Join(out, "\n"), secrets, user, pass
}

// withoutPrivateKeys saca de las líneas de un bloque las claves privadas en PEM (BEGIN … PRIVATE
// KEY … END …), que no se guardan sin cifrar: en un .ovpn la clave va en <key> (OpenVPN no la toma
// de <cert>).
func withoutPrivateKeys(lines []string) []string {
	var out []string
	in := false
	for _, raw := range lines {
		l := strings.TrimSpace(raw)
		switch {
		case !in && strings.HasPrefix(l, "-----BEGIN ") && strings.HasSuffix(l, "PRIVATE KEY-----"):
			in = true
		case in:
			if strings.HasPrefix(l, "-----END ") {
				in = false
			}
		default:
			out = append(out, raw)
		}
	}
	return out
}

// FillOpenVPNSecrets vuelve a llenar los bloques vacíos de un texto de SplitOpenVPNSecrets.
func FillOpenVPNSecrets(pub string, secrets map[string]string) string {
	lines := strings.Split(pub, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		out = append(out, lines[i])
		t, ok := ovpnOpenTag(strings.TrimSpace(lines[i]))
		if ok && contains(ovpnSecretTags, t) && i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "</"+t+">" && secrets[t] != "" {
			out = append(out, secrets[t])
		}
	}
	return strings.Join(out, "\n")
}

// UsedOpenVPNSecrets dice qué bloques con secretos tiene el texto (lleno o vacío).
func UsedOpenVPNSecrets(pub string) map[string]bool {
	used := map[string]bool{}
	for _, l := range strings.Split(pub, "\n") {
		if t, ok := ovpnOpenTag(strings.TrimSpace(l)); ok && contains(ovpnSecretTags, t) {
			used[t] = true
		}
	}
	return used
}

// OpenVPNNeedsAuth dice si el .ovpn pide usuario y contraseña (auth-user-pass).
func OpenVPNNeedsAuth(text string) bool {
	tag := ""
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if tag != "" {
			if l == "</"+tag+">" {
				tag = ""
			}
			continue
		}
		if t, ok := ovpnOpenTag(l); ok {
			if t == "auth-user-pass" {
				return true
			}
			tag = t
			continue
		}
		if f := ovpnFields(l); len(f) > 0 && strings.EqualFold(strings.TrimPrefix(f[0], "--"), "auth-user-pass") {
			return true
		}
	}
	return false
}

// ovpnOpenTag dice si la línea abre un bloque (<ca>, <tls-crypt-v2>…).
func ovpnOpenTag(l string) (string, bool) {
	if len(l) < 3 || l[0] != '<' || l[len(l)-1] != '>' || l[1] == '/' {
		return "", false
	}
	t := strings.ToLower(l[1 : len(l)-1])
	for _, r := range t {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return "", false
		}
	}
	return t, true
}

// ovpnFields separa una línea del .ovpn en palabras, como OpenVPN: con comillas ("…" con \ para
// escapar, '…' tal cual) y hasta un # o ; que empiece una palabra (comentario).
func ovpnFields(l string) []string {
	var out []string
	var cur strings.Builder
	started := false
	var quote byte
	for i := 0; i < len(l); i++ {
		ch := l[i]
		switch {
		case quote == '"' && ch == '\\' && i+1 < len(l):
			i++
			cur.WriteByte(l[i])
		case quote != 0 && ch == quote:
			quote = 0
		case quote != 0:
			cur.WriteByte(ch)
		case ch == '"' || ch == '\'':
			quote, started = ch, true
		case ch == ' ' || ch == '\t':
			if started {
				out = append(out, cur.String())
				cur.Reset()
				started = false
			}
		case !started && (ch == '#' || ch == ';'):
			return out
		case ch == '\\' && i+1 < len(l):
			i++
			cur.WriteByte(l[i])
			started = true
		default:
			cur.WriteByte(ch)
			started = true
		}
	}
	if started {
		out = append(out, cur.String())
	}
	return out
}

// ovpnProto pasa las variantes de proto (udp4, tcp6-client…) a "udp" o "tcp" y la familia de IP
// que fijan ("4", "6" o "" si cualquiera).
func ovpnProto(p string) (proto, family string, ok bool) {
	p = strings.TrimSuffix(strings.ToLower(p), "-client")
	switch p {
	case "udp", "udp4", "udp6", "tcp", "tcp4", "tcp6":
		return p[:3], p[3:], true
	}
	return "", "", false
}

// baseName es el nombre del archivo sin la carpeta (con / o \).
func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
