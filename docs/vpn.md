# VPN integrada (WireGuard y OpenVPN)

Una VPN que usa solo osat: con la VPN activa, las conexiones de osat salen por el
túnel y el resto del equipo no cambia. Se pueden tener configuradas una WireGuard
y una OpenVPN, pero se usa una por vez.

## Cómo funciona

- `internal/vpn`: el túnel corre dentro del proceso, con la pila de red de gVisor
  (`tun/netstack` de `wireguard-go`). No instala drivers ni pide permisos de
  administrador.
  - **WireGuard**: `wireguard-go` (`tunnel.go`).
  - **OpenVPN**: minivpn (`openvpn_tunnel.go`; ver *OpenVPN* más abajo), que
    entrega paquetes IP que van a la misma pila de gVisor.
- `vpn.Dial` / `vpn.DialTimeout` reemplazan al `net.Dial` directo en SSH/SFTP
  (`internal/remote/dial.go`), RDP, VNC, RD Gateway y el actualizador. Con salto
  por bastión, el bastión se alcanza por la VPN y el resto va por SSH.
- Los programas aparte, que abren sus conexiones por su cuenta, reciben un
  puerto local que osat lleva por el túnel (`vpn.Enabled`):
  - **Cliente de Escritorio remoto de Windows** (`app_rdpnative.go`): se conecta
    a `127.0.0.1:<puerto>` y osat reenvía al equipo con `vpn.Dial`.
  - **mongosh** (`internal/remote/mongo.go`): un proxy SOCKS local
    (`proxyHost`/`proxyPort`) que sale con `vpn.Dial`. Las búsquedas DNS de
    `mongodb+srv://` las hace mongosh con el DNS del sistema.
- **Falla cerrado**: con la VPN activada y el túnel caído (o OpenVPN todavía
  conectando), `Dial` devuelve `vpn.ErrDown`; nunca sale directo. La excepción
  son los destinos de esta PC (`localhost`, `127.0.0.0/8`, `::1`): salen siempre
  directo, porque por el túnel no llegarían (p. ej. mongosh a un
  `kubectl port-forward` local). Las redes privadas (10/8, 172.16/12,
  192.168/16) siguen yendo por la VPN.
- DNS: los nombres se resuelven con el DNS de la configuración (`DNS` del
  `.conf`, `dhcp-option DNS` del `.ovpn`), dentro del túnel; así, lo único que
  sale por fuera es la búsqueda del servidor de la VPN. Si la configuración no
  trae DNS, los nombres de los destinos también se resuelven con el DNS del
  sistema, por fuera del túnel (las conexiones sí van por el túnel).
- WireGuard: si el `.conf` no indica `PersistentKeepalive`, se usa 25 s: el
  handshake sale al activar (así se sabe si el servidor contesta) y el NAT queda
  abierto.

## OpenVPN

- minivpn es el fork de [ooni/minivpn](https://github.com/ooni/minivpn) del
  [PR #76](https://github.com/ooni/minivpn/pull/76) (`tls-auth`, `tls-crypt` y
  `tls-crypt-v2`), copiado en `third_party/minivpn` (con un `replace` en
  `go.mod`) con arreglos: ver `third_party/minivpn/OSAT.md`.
- `ParseOpenVPN` (`openvpn.go`) lee el `.ovpn` con todo adentro y revisa lo que
  minivpn no revisa (con algunos datos inválidos hace `panic`). Lo que no hace
  falta para salir por el túnel (rutas, scripts, `redirect-gateway`…) se ignora.
  - `remote` (varios: se prueban en orden), `proto` y `port`; por defecto UDP y
    1194. `udp6`, `tcp4-client`, etc. fijan la familia de IP con que se busca y
    se conecta el servidor.
  - Certificado de cliente (`<cert>`/`<key>`, más `<extra-certs>`, o un `.p12`
    sin contraseña: `pkcs12` o `<pkcs12>` en base64, que trae también la CA)
    y/o `auth-user-pass`. La CA es obligatoria (`<ca>` o la del `.p12`).
  - `tls-auth` (solo con `key-direction 1` y `auth SHA1`: minivpn firma siempre
    así; sin `key-direction` no se acepta), `tls-crypt` o `tls-crypt-v2`. Una
    opción con `[inline]` tiene que traer su bloque.
  - Cifrado: minivpn no negocia (no manda `IV_CIPHERS`): usa uno fijo, que el
    servidor acepta si está en su `data-ciphers`. Se toma el primero soportado de
    `data-ciphers`, si no `cipher`, si no `AES-256-GCM`. Soportados: AES-GCM
    (128/256) y AES-CBC (128/192/256); `auth` SHA1, SHA256 o SHA512.
  - Compresión: solo `compress`/`compress stub` y `comp-lzo no`.
  - No se admiten: `dev tap`, `<connection>`, `secret` (clave estática),
    proxies, `fragment`, claves privadas o `.p12` con contraseña. IPv6 dentro
    del túnel tampoco (los `dhcp-option DNS` IPv6 se ignoran).
  - El certificado del servidor se valida contra la CA (con los intermedios que
    mande el servidor) y tiene que ser de servidor (`ServerAuth`, si declara el
    uso). `verify-x509-name` se cumple (`subject`, como lo escribe OpenVPN,
    `name` o `name-prefix`): osat se lo pasa a minivpn (`VerifyServerCert`) y un
    servidor con otro nombre corta el handshake antes de recibir el usuario y la
    contraseña.
- Al importar se eligen el `.ovpn` y los archivos que nombra
  (`InlineOpenVPNFiles`): `ca ca.crt`, `tls-auth ta.key 1`,
  `auth-user-pass credenciales.txt`… quedan como bloques adentro. Los archivos
  se eligen con el selector del sistema (`VpnPickFiles`); los binarios (el
  `.p12`) viajan en base64. Al guardar, el `.p12` se convierte en `<ca>`,
  `<cert>` y `<key>` (`ExpandOpenVPNPKCS12`), así la clave queda entre los
  secretos como las demás. La contraseña guardada se reusa al guardar de nuevo
  solo si el servidor (los `remote` y la CA) es el mismo.
- La conexión con el servidor sigue en segundo plano (`StartOpenVPN` solo falla
  si la configuración no sirve): conectando, activa, no contesta o error.
  - minivpn deja los errores del handshake TLS solo en su log y espera hasta el
    plazo: osat los toma de ahí (`ovpnLogger`) y corta enseguida. Usuario o
    contraseña rechazados no se reintentan.
  - minivpn no manda pings de keepalive: osat manda el ping de OpenVPN cada
    10 s.
  - minivpn no sabe renegociar las claves: si el servidor lo pide (`reneg-sec`,
    por defecto una hora), osat se vuelve a conectar. También si la conexión se
    corta o el servidor no manda nada por un minuto. minivpn avisa las dos cosas
    (`ServerSoftReset`, `ServerAlive`) recién después de autenticar el paquete:
    un datagrama de cualquiera no las imita. Si la IP no cambia, la pila de red
    sigue y las conexiones abiertas aguantan el corte.
  - Si hay varios `remote`, cada reintento prueba el siguiente.
- MTU de la pila de red: 1400 (o el `tun-mtu`, si es menor), para que un paquete
  con lo que agrega OpenVPN entre en 1500 sin fragmentarse.

### Probar contra un servidor

`TestOpenVPNServer` (`internal/vpn/openvpn_test.go`) no corre en CI: con
`OSAT_OPENVPN_TEST_CONF` (un `.ovpn` con todo adentro),
`OSAT_OPENVPN_TEST_DIAL` (un `host:puerto` TCP del otro lado del túnel que
mande algo apenas se conecta, como el banner de SSH: la prueba lo lee) y, si
hace falta, `OSAT_OPENVPN_TEST_USER`/`_PASS`, conecta y abre conexiones por el
túnel. Con `OSAT_OPENVPN_TEST_WAIT=75s` espera y vuelve a probar (para los pings
y la renegociación, con `reneg-sec 30` en el servidor).

## Qué no pasa por la VPN

Terminales locales, reenvíos hacia esta PC y el navegador integrado (WebView2).

Tampoco las conexiones con **RD Gateway** abiertas con el cliente de Escritorio
remoto de Windows: el control habla HTTPS con el gateway por su cuenta y no se
lo puede mandar por un puerto local (no le coincidiría el certificado). Con
IronRDP (opción del cliente del sistema apagada) el gateway sí va por la VPN.

## Guardado

- WireGuard: `vpn.json` en la carpeta de datos, con el `.conf` sin `PrivateKey`.
  La clave privada, en el llavero del sistema (`osat` / `vpn-private-key`).
- OpenVPN: `openvpn.json`, con el `.ovpn` con los bloques `<key>`, `<tls-auth>`,
  `<tls-crypt>` y `<tls-crypt-v2>` vacíos y el usuario. Esos bloques y la
  contraseña van en el mismo archivo (`secrets`), cifrados con AES-256-GCM, así
  la configuración y sus secretos se guardan y se borran juntos, en una sola
  escritura; la clave, en el llavero (`osat` / `openvpn-secrets-key`). No van
  directo al llavero porque el de Windows no guarda más de 2560 bytes por
  entrada.
  - Al guardar, un bloque vacío conserva lo guardado y uno que no está deja de
    usarse; la contraseña vacía conserva la guardada si el servidor y el usuario
    son los mismos (los `remote`, la CA, el `verify-x509-name` y la clave de
    `tls-auth`/`tls-crypt`/`tls-crypt-v2`).
  - Una clave privada dentro de `<cert>` (un PEM con certificado y clave) no se
    guarda en el texto: la clave va en `<key>`, como en OpenVPN.
  - Un `.p12` con más certificados: como en OpenVPN, son la CA si el `.ovpn` no
    trae `<ca>`; si trae, van en la cadena que presenta el cliente (por si son
    intermedios).
  - Las claves de `tls-auth`/`tls-crypt`/`tls-crypt-v2` se le pasan a minivpn en
    memoria: no se escriben en disco.
  - `tls-version-min 1.3` se cumple (el handshake falla si se negocia menos);
    con 1.2 o menos no cambia nada: minivpn ya exige TLS 1.2.
  - `<http-proxy-user-pass>` (osat no usa proxies) no se guarda.
- Se activa una sola: cuál, en `vpn-active` (`wireguard`, `openvpn` o vacío),
  así elegir es una sola escritura. La que quedó activada se vuelve a activar
  al abrir osat; si `vpn-active` no se puede leer, la VPN queda activada y en
  error (nada sale directo; la interfaz la muestra activada sin saber cuál)
  hasta elegir en Ajustes. Sin `vpn-active` (osat de antes) sale del `enabled`
  de `vpn.json`. Borrar la VPN activada la desactiva (se mira cuál era antes de
  borrar).

## Interfaz

- Botón (escudo) en la cabecera del sidebar, entre snippets y ajustes: activa o
  desactiva. Solo aparece con una VPN configurada (sin ninguna, se configura en
  Ajustes → VPN). Con las dos configuradas y apagadas, un menú debajo del botón
  pregunta cuál activar. Color según el estado: verde activa, amarillo
  conectando, rojo si no contesta o no levantó.
- Ajustes → VPN: cuál está activa, y un recuadro por VPN para pegar o importar
  la configuración, guardarla y borrarla (OpenVPN, con usuario y contraseña si
  el `.ovpn` tiene `auth-user-pass`).

## Pendiente

- Navegador integrado por la VPN (SOCKS local + `--proxy-server` de WebView2).
- Botón en la vista de Android.
- Varias VPN de cada tipo o una por conexión.
- OpenVPN: renegociar sin reconectar, negociar el cifrado y verificar
  `remote-cert-tls` (dentro de minivpn).
