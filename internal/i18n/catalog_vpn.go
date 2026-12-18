package i18n

// Textos de internal/vpn (VPN WireGuard y OpenVPN integradas).
func init() {
	for k, v := range map[string]entry{
		"vpn.badLine":         {es: "línea %d: no es una línea válida de un archivo de WireGuard", en: "line %d: not a valid line of a WireGuard file"},
		"vpn.badValue":        {es: "línea %d: el valor de %s no es válido", en: "line %d: the value of %s is not valid"},
		"vpn.noPrivateKey":    {es: "falta PrivateKey en [Interface]", en: "PrivateKey is missing in [Interface]"},
		"vpn.noAddress":       {es: "falta Address en [Interface]", en: "Address is missing in [Interface]"},
		"vpn.noPeer":          {es: "falta la sección [Peer] con el servidor", en: "the [Peer] section with the server is missing"},
		"vpn.incompletePeer":  {es: "a un [Peer] le falta PublicKey o Endpoint", en: "a [Peer] is missing PublicKey or Endpoint"},
		"vpn.badEndpoint":     {es: "%q no es un Endpoint válido (servidor:puerto)", en: "%q is not a valid Endpoint (server:port)"},
		"vpn.endpointLookup":  {es: "no se pudo encontrar el servidor de la VPN %s: %v", en: "couldn't find the VPN server %s: %v"},
		"vpn.startFailed":     {es: "no se pudo levantar la VPN: %v", en: "couldn't start the VPN: %v"},
		"vpn.down":            {es: "la VPN está activada pero no está conectada: la conexión no sale para no hacerlo por fuera de la VPN", en: "the VPN is on but not connected: the connection is blocked so it doesn't go outside the VPN"},
		"vpn.dialTimeout":     {es: "%s no contestó a través de la VPN", en: "%s didn't answer through the VPN"},
		"vpn.dialFailed":      {es: "no se pudo llegar a %s a través de la VPN: %v", en: "couldn't reach %s through the VPN: %v"},
		"vpn.notConfigured":   {es: "todavía no hay una VPN configurada", en: "no VPN is configured yet"},
		"vpn.saveFailed":      {es: "no se pudo guardar la VPN: %v", en: "couldn't save the VPN: %v"},
		"vpn.unknownKind":     {es: "tipo de VPN desconocido: %q", en: "unknown VPN type: %q"},
		"vpn.pickFiles":       {es: "Elegí los archivos de la VPN", en: "Choose the VPN files"},
		"vpn.filterWireGuard": {es: "Configuración de WireGuard", en: "WireGuard configuration"},
		"vpn.filterOpenVPN":   {es: "Configuración de OpenVPN, certificados y claves", en: "OpenVPN configuration, certificates and keys"},
		"vpn.fileTooBig":      {es: "%s es demasiado grande para ser un archivo de VPN", en: "%s is too big to be a VPN file"},

		// OpenVPN (minivpn).
		"vpn.ovpnNotConfigured":     {es: "todavía no hay una VPN OpenVPN configurada", en: "no OpenVPN VPN is configured yet"},
		"vpn.ovpnUnsupported":       {es: "%s no está soportado en la VPN OpenVPN de osat", en: "%s isn't supported by osat's OpenVPN VPN"},
		"vpn.ovpnCompression":       {es: "la compresión no está soportada (%s): en el servidor y en el .ovpn tiene que estar apagada, o ser compress stub o comp-lzo no", en: "compression isn't supported (%s): it has to be off on the server and in the .ovpn, or be compress stub or comp-lzo no"},
		"vpn.ovpnAuthDigest":        {es: "auth %s no está soportado (se puede usar %s)", en: "auth %s isn't supported (supported: %s)"},
		"vpn.ovpnCipher":            {es: "el cifrado %s no está soportado (se puede usar %s)", en: "the cipher %s isn't supported (supported: %s)"},
		"vpn.ovpnMissingFile":       {es: "falta el archivo %s (%s): importalo junto con el .ovpn", en: "the file %s (%s) is missing: import it together with the .ovpn"},
		"vpn.ovpnUnclosed":          {es: "el bloque <%s> no está cerrado", en: "the <%s> block isn't closed"},
		"vpn.ovpnEmptyBlock":        {es: "el bloque <%s> está vacío: pegá o importá el .ovpn completo", en: "the <%s> block is empty: paste or import the full .ovpn"},
		"vpn.ovpnNoRemote":          {es: "falta remote con el servidor", en: "remote with the server is missing"},
		"vpn.ovpnBadRemote":         {es: "%q no es un remote válido (servidor y puerto)", en: "%q is not a valid remote (server and port)"},
		"vpn.ovpnNoCA":              {es: "falta el certificado de la CA (<ca>)", en: "the CA certificate (<ca>) is missing"},
		"vpn.ovpnBadCA":             {es: "el certificado de la CA (<ca>) no es válido", en: "the CA certificate (<ca>) is not valid"},
		"vpn.ovpnCertKey":           {es: "el certificado del cliente (<cert>) va con su clave privada (<key>): falta uno de los dos", en: "the client certificate (<cert>) goes with its private key (<key>): one of them is missing"},
		"vpn.ovpnBadP12":            {es: "el archivo PKCS#12 (.p12) no es válido: %v", en: "the PKCS#12 file (.p12) is not valid: %v"},
		"vpn.ovpnP12Password":       {es: "el archivo PKCS#12 (.p12) tiene contraseña y eso no está soportado: exportalo sin contraseña o usá el certificado y la clave en PEM", en: "the PKCS#12 file (.p12) is password-protected, which isn't supported: export it without a password or use the certificate and key in PEM"},
		"vpn.ovpnEncryptedKey":      {es: "la clave privada (<key>) está protegida con contraseña y eso no está soportado: sacale la contraseña (openssl pkey -in cliente.key -out cliente-sin-clave.key)", en: "the private key (<key>) is password-protected, which isn't supported: remove the password (openssl pkey -in client.key -out client-nopass.key)"},
		"vpn.ovpnBadCert":           {es: "el certificado o la clave privada del cliente no son válidos: %v", en: "the client certificate or private key is not valid: %v"},
		"vpn.ovpnNoClientAuth":      {es: "falta con qué identificarse: el certificado del cliente (<cert> y <key>) o auth-user-pass", en: "there's nothing to authenticate with: the client certificate (<cert> and <key>) or auth-user-pass"},
		"vpn.ovpnNeedsUserPass":     {es: "el servidor pide usuario y contraseña (auth-user-pass): completalos", en: "the server asks for a username and password (auth-user-pass): fill them in"},
		"vpn.ovpnControlKeys":       {es: "va una sola de tls-auth, tls-crypt y tls-crypt-v2", en: "only one of tls-auth, tls-crypt and tls-crypt-v2 can be used"},
		"vpn.ovpnBadStaticKey":      {es: "la clave de %s no es válida", en: "the %s key is not valid"},
		"vpn.ovpnKeyDirection":      {es: "tls-auth con key-direction 0 no está soportado: del lado del cliente va 1", en: "tls-auth with key-direction 0 isn't supported: the client side uses 1"},
		"vpn.ovpnTLSAuthDigest":     {es: "tls-auth solo funciona con auth SHA1 (el .ovpn dice auth %s)", en: "tls-auth only works with auth SHA1 (the .ovpn says auth %s)"},
		"vpn.ovpnNoResponse":        {es: "el servidor no contesta", en: "the server isn't answering"},
		"vpn.ovpnAuthFailed":        {es: "el servidor rechazó el usuario o la contraseña", en: "the server rejected the username or password"},
		"vpn.ovpnDialFailed":        {es: "no se pudo conectar con el servidor: %v", en: "couldn't connect to the server: %v"},
		"vpn.ovpnHandshake":         {es: "falló la conexión con el servidor OpenVPN: %v", en: "the connection with the OpenVPN server failed: %v"},
		"vpn.ovpnNoAddress":         {es: "el servidor no dio una dirección IPv4 para el túnel", en: "the server didn't assign an IPv4 address for the tunnel"},
		"vpn.ovpnSecretsUnreadable": {es: "no se pudieron leer las claves guardadas de la VPN OpenVPN (%v): importá el .ovpn de nuevo", en: "couldn't read the saved OpenVPN keys (%v): import the .ovpn again"},
	} {
		catalog[k] = v
	}
}
