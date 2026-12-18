# minivpn en osat

Copia de [clncy/minivpn](https://github.com/clncy/minivpn) en el commit
`a40e8eb10ee7b9ca9d6b3ac9de8a5b7687865ea1`: el fork de
[ooni/minivpn](https://github.com/ooni/minivpn) del
[PR #76](https://github.com/ooni/minivpn/pull/76), que agrega `tls-auth`,
`tls-crypt` y `tls-crypt-v2`. osat la usa con un `replace` en su `go.mod`
(`github.com/ooni/minivpn => ./third_party/minivpn`); ver `docs/vpn.md`.

Licencia: GPL-3.0-or-later (`LICENSE`), como osat.

## Qué se copió

Solo lo que usan `pkg/tunnel` y `pkg/config` (más los paquetes de prueba
`internal/vpntest` e `internal/mocks`), con sus tests. Se dejaron afuera
`cmd/`, `examples/`, `extras/`, `obfs4/`, `pkg/tracex`, `scripts/` y `tests/`,
y `go mod tidy` sacó del `go.mod` las dependencias que solo usaban esos.

## Arreglos de osat

1. `internal/wire/packet.go` (`MarshalPacket`): los paquetes de datos
   (`P_DATA_V2`) salían vacíos. El PR pasó la serialización de
   `model.Packet.Bytes` a `wire.MarshalPacket` y se perdió la línea que escribía
   el contenido, así que el canal de datos no andaba (el handshake sí). Test:
   `TestMarshalPacketData`.
2. `internal/datachannel/controller.go` (`encryptAndEncodePayload`): en modo
   AEAD (AES-GCM) no se rellena. OpenVPN no rellena ni quita relleno en AEAD:
   los paquetes IP llegaban con bytes de más y el ping de keepalive (16 bytes)
   no se reconocía. Test: `Test_DataChannel_encryptAndEncodePayload_padding`.
3. `internal/datachannel/service.go`: los pings del servidor (cada 10 s) se
   imprimían en hexadecimal por la salida estándar; ahora van al log, en nivel
   debug.

Después, con la revisión del PR de osat (tests nuevos en `osat_test.go` de cada
paquete):

4. Canal de datos (`internal/datachannel`):
   - En CBC el ID del paquete iba después del byte de compresión (`comp-lzo no`,
     `compress stub`): ahora va primero, como en OpenVPN, y el relleno PKCS7
     cubre todo el texto (con `stub` pisaba el último byte del relleno).
   - Ventana anti-replay de 64 paquetes, en AEAD también (antes solo CBC, y
     descartaba los paquetes UDP que llegaban desordenados).
   - Lo que llega mal ya no hace `panic` (y se lleva puesto el proceso): HMAC
     inválido (el logger era `nil`), un paquete que no es de datos, un texto
     CBC que no es de bloques enteros, un texto descifrado sin el largo que
     pide el framing. Si se agota el contador de IDs, error en vez de mandar el
     ID 0.
   - No se registran las claves derivadas en el log.
   - Mandar a la TUN se corta al cerrar (antes `Close` podía quedar esperando).
5. Canal de control:
   - `internal/tlssession`: `tlsBio.Write` manda una copia (uTLS reusa su
     buffer) y parte los registros TLS en paquetes de control de hasta 1100
     bytes, como OpenVPN (`tls-mtu`): uno más grande, como el certificado del
     cliente con su cadena, el servidor lo descartaba y el handshake no
     terminaba; la respuesta de autenticación y el `PUSH_REPLY` se juntan aunque
     lleguen en varios registros TLS; se aceptan CAs intermedias que mande el
     servidor (sin volverlas raíz); `VerifyServerCert` (opción nueva) revisa el
     certificado del servidor después de la cadena (osat: `verify-x509-name`);
     los envíos de resultados no se bloquean si ya nadie espera.
   - `internal/session`: `Ready` se cierra en vez de mandar un valor (si el
     handshake vencía en ese momento, el cierre quedaba esperando para
     siempre); `RefreshReplayPacketID` da un ID de replay nuevo a cada
     transmisión (con `tls-auth`/`tls-crypt` el servidor descartaba los
     reenvíos).
   - `internal/reliabletransport`: solo se confirma (ACK) un paquete que se
     guarda; los reenvíos de paquetes que ya están o ya se entregaron no ocupan
     lugar; con la cola llena entra igual el siguiente de la secuencia (los que
     están ya se confirmaron); con la ventana de envío llena se espera en vez de
     perder el paquete; cada transmisión es una copia del paquete (con sus ACK
     y su ID de replay); las esperas se cortan al cerrar.
   - `internal/packetmuxer`: opciones nuevas `ServerAlive` (un paquete del
     servidor autenticado) y `ServerSoftReset` (el servidor de la sesión pide
     renegociar); con `tls-auth`/`tls-crypt`, un paquete de control repetido
     (mismo ID de replay) no cuenta.
6. `pkg/tunnel`: si `StartTUN` falla, se cierra la conexión.
7. `pkg/config` (el lector de `.ovpn` de minivpn, que osat no usa): `stat` con
   error, argumentos separados por tabulaciones, `cert`/`key` ausentes,
   `tls-crypt-v2`, rutas fuera de la carpeta, `comp-lzo` sin argumento,
   AES-192-GCM (no está implementado). `internal/bytesx`: un campo con bytes
   de más después del NUL.

## Dependencias

Se subieron `github.com/refraction-networking/utls` (1.3.1 → 1.8.2),
`github.com/klauspost/compress` (→ 1.21.0) y `github.com/andybalholm/brotli`
(→ 1.3.0), que tenían vulnerabilidades conocidas (GO-2025-3638, GO-2026-6865,
GO-2026-6888; el CI de osat corre `govulncheck`). utls 1.8 pide Go 1.25, así que
el `go` del `go.mod` pasó de 1.20 a 1.25, y con eso hubo que ajustar dos cosas
de los tests: `t.Errorf(diff)` → `t.Error(diff)` (lo marca `go vet`) y claves
RSA de 1024 bits en vez de 512 en `internal/tlssession` (Go ya no genera más
chicas).

## Límites que osat resuelve por fuera

En `internal/vpn/openvpn_tunnel.go`:

- No manda pings de keepalive: osat manda el ping de OpenVPN cada 10 s.
- No sabe renegociar las claves: osat se entera del pedido del servidor
  (`P_CONTROL_SOFT_RESET_V1`, por `ServerSoftReset`) y se vuelve a conectar.
- `tls-auth` firma siempre con `key-direction 1`: osat no acepta otra.
- Leía las claves de `tls-auth`, `tls-crypt` y `tls-crypt-v2` solo de un
  archivo: ahora, sin ruta, las toma de las opciones (`TLSAuth`, `TLSCrypt`,
  `TLSCryptV2`), y osat las pasa en memoria. `TLSMinVersion` ("1.3") hace fallar
  el handshake si se negocia menos (`tls-version-min 1.3`).
- Los errores del handshake TLS (usuario o contraseña rechazados, certificado
  inválido) quedan solo en el log y espera hasta el plazo: osat los toma del
  log y corta enseguida.

## Tests

Pasan todos (`go test ./...`), también en Windows: se arreglaron los tests que
no cerraban archivos temporales antes de que `t.TempDir` los borrara, el
`TestValue` de `internal/optional` (comparaba el texto exacto de un error de
`encoding/json`) y una carrera en `internal/networkio`. El `README.md` aclara
que los tests de integración (`make`, `tests/integration`) son del repositorio
original.
