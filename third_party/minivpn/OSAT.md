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
- No sabe renegociar las claves: osat detecta el pedido del servidor
  (`P_CONTROL_SOFT_RESET_V1`) y se vuelve a conectar.
- Lee las claves de `tls-auth`, `tls-crypt` y `tls-crypt-v2` solo de un
  archivo: osat las escribe en uno temporal mientras dura el handshake.
- Los errores del handshake TLS (usuario o contraseña rechazados, certificado
  inválido) quedan solo en el log y espera hasta el plazo: osat los toma del
  log y corta enseguida.

## Tests

Fallan igual que en el fork original (no por los arreglos):

- En Windows, algunos de `internal/datachannel`, `internal/tlssession` y
  `pkg/config`: no cierran archivos temporales antes de que `t.TempDir` los
  borre. En Linux pasan.
- `TestValue` de `internal/optional`: compara el texto exacto de un error de
  `encoding/json`, que cambió en versiones nuevas de Go.
