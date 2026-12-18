package vpn

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ooni/minivpn/pkg/config"
	ovpntunnel "github.com/ooni/minivpn/pkg/tunnel"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"

	"osat/internal/i18n"
)

// El túnel OpenVPN usa minivpn (el fork con tls-auth, tls-crypt y tls-crypt-v2; ver go.mod), que
// hace el protocolo en espacio de usuario y entrega paquetes IP. Esos paquetes van a la misma pila
// de red de gVisor que usa WireGuard (tun/netstack): no hay drivers ni cambios en la red del equipo.
//
// minivpn no manda pings de keepalive ni sabe renegociar las claves (el servidor lo pide cada
// reneg-sec, por defecto una hora, y si no se hace la sesión termina muriendo). Por eso osat manda
// los pings y conecta de nuevo apenas el servidor pide renegociar, o si la sesión se corta o el
// servidor deja de mandar algo. Si la IP no cambia, la pila de red sigue y las conexiones abiertas
// aguantan el corte. Lo que manda el servidor y el pedido de renegociar los avisa minivpn (el fork
// de osat) recién después de autenticar el paquete: un datagrama cualquiera no los imita.

const (
	ovpnHandshakeTimeout = 30 * time.Second
	ovpnPingEvery        = 10 * time.Second
	// Sin recibir nada del servidor por este tiempo la sesión se da por caída. Los servidores mandan
	// pings (keepalive 10 120 en la configuración de ejemplo de OpenVPN), así que no pasa estando bien.
	ovpnDeadAfter    = time.Minute
	ovpnWriteTimeout = 5 * time.Second
	ovpnRetryMin     = 5 * time.Second
	ovpnRetryMax     = time.Minute
	// MTU de la pila de red: más chico que el tun-mtu 1500 de OpenVPN para que un paquete TCP, con lo
	// que agrega OpenVPN, entre en un datagrama de 1500 sin fragmentarse (lo que hace mssfix).
	ovpnDefaultMTU = 1400
)

// ovpnPing es el ping de OpenVPN: un paquete de datos con este contenido.
var ovpnPing = []byte{0x2A, 0x18, 0x7B, 0xF3, 0x64, 0x1E, 0xB4, 0xCB, 0x07, 0xED, 0x2D, 0x0A, 0x98, 0x1F, 0xC7, 0x48}

var (
	// errOvpnNoResponse: el servidor no contesta o se cortó la sesión (estado noResponse).
	errOvpnNoResponse = i18n.Err("vpn.ovpnNoResponse")
	// errOvpnAuthFailed: el servidor rechazó el usuario y la contraseña. No se reintenta (OpenVPN
	// tampoco): repetir podría bloquear la cuenta.
	errOvpnAuthFailed = i18n.Err("vpn.ovpnAuthFailed")
)

type ovpnTunnel struct {
	cfg    OpenVPNConfig
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	sess    *ovpnSession // nil mientras no hay sesión
	link    *ovpnLink    // la pila de red; nil hasta la primera sesión
	server  OpenVPNRemote
	lastErr error // por qué no hay sesión (nil: todavía conectando)
}

// ovpnLink es la pila de red de gVisor con la IP que dio el servidor.
type ovpnLink struct {
	dev  tun.Device
	net  *netstack.Net
	addr netip.Addr
}

// ovpnSession es una conexión con el servidor.
type ovpnSession struct {
	tun     *ovpntunnel.TUN
	conn    *ovpnConn
	link    *ovpnLink
	closing chan struct{} // se cierra cuando minivpn terminó de cerrar
	retired atomic.Bool   // se cerró: lo que todavía llegue no va a la pila de red (puede ser de la siguiente)
}

func startOpenVPN(cfg OpenVPNConfig) *ovpnTunnel {
	ctx, cancel := context.WithCancel(context.Background())
	t := &ovpnTunnel{cfg: cfg, ctx: ctx, cancel: cancel, server: cfg.Remotes[0]}
	go t.run()
	return t
}

// close corta el túnel. run cierra la sesión y la pila de red al terminar.
func (t *ovpnTunnel) close() { t.cancel() }

func (t *ovpnTunnel) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	t.mu.Lock()
	s := t.sess
	t.mu.Unlock()
	if s == nil {
		return nil, ErrDown
	}
	return dialNet(ctx, s.link.net, len(t.cfg.DNS) == 0, network, addr)
}

func (t *ovpnTunnel) status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := Status{Kind: KindOpenVPN, Server: t.server.String()}
	switch {
	case t.sess != nil:
		s.State, s.Address = StateOn, t.sess.link.addr.String()
	case t.lastErr == nil:
		s.State = StateConnecting
	case errors.Is(t.lastErr, errOvpnNoResponse):
		s.State = StateNoResponse
	default:
		s.State, s.Error = StateError, t.lastErr.Error()
	}
	return s
}

// run conecta y, cada vez que la sesión se cae, vuelve a conectar (probando los servidores del
// .ovpn en orden), hasta que se corte el túnel.
func (t *ovpnTunnel) run() {
	defer func() {
		t.mu.Lock()
		l := t.link
		t.link = nil
		t.mu.Unlock()
		if l != nil {
			l.dev.Close()
		}
	}()
	wait := ovpnRetryMin
	for i := 0; ; i++ {
		r := t.cfg.Remotes[i%len(t.cfg.Remotes)]
		t.mu.Lock()
		t.server = r
		t.mu.Unlock()
		s, err := t.connect(r)
		if t.ctx.Err() != nil {
			if s != nil {
				s.close()
			}
			return
		}
		if err != nil {
			t.setErr(err)
			slog.Warn("VPN OpenVPN: no se pudo conectar", "server", r.String(), "err", err)
			if errors.Is(err, errOvpnAuthFailed) {
				return
			}
			select {
			case <-t.ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(wait*2, ovpnRetryMax)
			continue
		}
		wait = ovpnRetryMin
		why := t.serve(s)
		if t.ctx.Err() != nil {
			return
		}
		t.setErr(errOvpnNoResponse)
		slog.Warn("VPN OpenVPN: se cortó la sesión; conectando de nuevo", "server", r.String(), "why", why)
	}
}

func (t *ovpnTunnel) setErr(err error) {
	t.mu.Lock()
	t.lastErr = err
	t.mu.Unlock()
}

// connect hace el handshake con el servidor r y deja la pila de red lista con la IP que da.
func (t *ovpnTunnel) connect(r OpenVPNRemote) (s *ovpnSession, err error) {
	opts, cleanup, err := t.cfg.minivpnOptions(r)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	defer func() {
		// minivpn hace panic con algunos datos que no espera: que no se lleve puesto a osat.
		if p := recover(); p != nil {
			s, err = nil, i18n.Err("vpn.ovpnHandshake", fmt.Sprint(p))
		}
	}()
	ctx, cancel := context.WithTimeout(t.ctx, ovpnHandshakeTimeout)
	defer cancel()
	log := &ovpnLogger{fail: cancel}
	d := &ovpnDialer{next: newOvpnConn(), family: r.Family}
	d.next.hook(opts)
	tn, err := ovpntunnel.Start(ctx, d, config.NewConfig(config.WithOpenVPNOptions(opts), config.WithLogger(log)))
	if err != nil {
		return nil, describeOvpnErr(err, log, d.conn)
	}
	d.conn.alive() // el handshake terminó bien
	ip, perr := netip.ParseAddr(tn.LocalAddr().String())
	if perr != nil || !ip.Is4() {
		go tn.Close()
		return nil, i18n.Err("vpn.ovpnNoAddress")
	}
	link, err := t.linkFor(ip)
	if err != nil {
		go tn.Close()
		return nil, err
	}
	return &ovpnSession{tun: tn, conn: d.conn, link: link, closing: make(chan struct{})}, nil
}

// describeOvpnErr arma un error que se entienda a partir de lo que pasó en el handshake (minivpn
// devuelve un error genérico y deja el motivo en el log).
func describeOvpnErr(err error, log *ovpnLogger, c *ovpnConn) error {
	cause := log.failure()
	switch {
	case strings.Contains(cause, "bad auth"):
		return errOvpnAuthFailed
	case cause != "":
		return i18n.Err("vpn.ovpnHandshake", cause)
	case c == nil: // no se llegó a abrir la conexión (el nombre del servidor no existe, TCP rechazado…)
		return i18n.Err("vpn.ovpnDialFailed", err)
	case !c.got.Load(): // no contestó nada
		return errOvpnNoResponse
	}
	return i18n.Err("vpn.ovpnHandshake", err)
}

// linkFor devuelve la pila de red para la IP ip: la de la sesión anterior si la IP es la misma (así
// las conexiones abiertas siguen) o una nueva.
func (t *ovpnTunnel) linkFor(ip netip.Addr) (*ovpnLink, error) {
	t.mu.Lock()
	old := t.link
	t.mu.Unlock()
	if old != nil && old.addr == ip {
		return old, nil
	}
	mtu := ovpnDefaultMTU
	if t.cfg.MTU > 0 && t.cfg.MTU < mtu {
		mtu = t.cfg.MTU
	}
	dev, tnet, err := netstack.CreateNetTUN([]netip.Addr{ip}, t.cfg.DNS, mtu)
	if err != nil {
		return nil, i18n.Err("vpn.startFailed", err)
	}
	l := &ovpnLink{dev: dev, net: tnet, addr: ip}
	go t.pumpOut(l)
	t.mu.Lock()
	t.link = l
	t.mu.Unlock()
	if old != nil {
		old.dev.Close() // con otra IP las conexiones viejas ya no sirven
	}
	return l, nil
}

// serve mueve los paquetes de la sesión hasta que se corta y dice por qué.
func (t *ovpnTunnel) serve(s *ovpnSession) string {
	t.mu.Lock()
	t.sess, t.lastErr = s, nil
	t.mu.Unlock()
	slog.Info("VPN OpenVPN conectada", "server", t.server.String(), "address", s.link.addr.String())
	defer func() {
		t.mu.Lock()
		t.sess = nil
		t.mu.Unlock()
		s.close()
	}()
	go s.pumpIn()
	tick := time.NewTicker(ovpnPingEvery)
	defer tick.Stop()
	for {
		select {
		case <-t.ctx.Done():
			return "off"
		case <-s.conn.failed:
			return "connection closed"
		case <-s.conn.reneg:
			return "renegotiation"
		case <-tick.C:
			if time.Since(s.conn.lastRecv()) > ovpnDeadAfter {
				return "no data from the server"
			}
			if err := s.write(ovpnPing); err != nil {
				return "ping: " + err.Error()
			}
		}
	}
}

// pumpOut lleva los paquetes que salen de la pila de red a la sesión. Sin sesión se descartan (TCP
// los vuelve a mandar).
func (t *ovpnTunnel) pumpOut(l *ovpnLink) {
	bufs, sizes := [][]byte{make([]byte, 65535)}, []int{0}
	for {
		n, err := l.dev.Read(bufs, sizes, 0)
		if err != nil {
			return
		}
		if n == 0 {
			continue
		}
		t.mu.Lock()
		s := t.sess
		t.mu.Unlock()
		if s != nil && s.link == l {
			s.write(bufs[0][:sizes[0]])
		}
	}
}

// write manda un paquete IP por la sesión.
func (s *ovpnSession) write(p []byte) error {
	// Copia: minivpn sigue usando el slice después de que Write vuelve.
	pkt := append([]byte(nil), p...)
	s.tun.SetWriteDeadline(time.Now().Add(ovpnWriteTimeout))
	_, err := s.tun.Write(pkt)
	return err
}

// pumpIn lleva los paquetes que llegan del servidor a la pila de red.
func (s *ovpnSession) pumpIn() {
	buf := make([]byte, 65535)
	for {
		n, err := s.tun.Read(buf) // un paquete por vez: el buffer alcanza para el más grande
		if err != nil {
			break
		}
		if n > 0 && !s.retired.Load() {
			s.link.dev.Write([][]byte{buf[:n]}, 0) // gVisor copia el paquete
		}
	}
	// Al cerrar, minivpn puede quedar esperando que alguien lea un último paquete (Close espera a sus
	// workers): se sigue leyendo, y descartando, hasta que termine de cerrar.
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); {
		select {
		case <-s.closing:
			return
		default:
		}
		if _, err := s.tun.Read(buf); err != nil {
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// close cierra la sesión sin esperar (minivpn espera a sus workers).
func (s *ovpnSession) close() {
	s.retired.Store(true)
	go func() {
		s.tun.Close()
		close(s.closing)
	}()
}

// minivpnOptions arma las opciones de minivpn para el servidor r. Las claves de tls-auth,
// tls-crypt y tls-crypt-v2 minivpn solo las lee de un archivo: van a uno temporal (solo para esta
// cuenta) que cleanup borra cuando terminó el handshake.
func (c OpenVPNConfig) minivpnOptions(r OpenVPNRemote) (o *config.OpenVPNOptions, cleanup func(), err error) {
	o = &config.OpenVPNOptions{
		Remote:   r.Host,
		Port:     r.Port,
		Proto:    config.Proto(r.Proto),
		CA:       []byte(c.CA),
		Cipher:   c.Cipher,
		Auth:     c.Auth,
		Compress: config.CompressionEmpty,
	}
	switch c.Compress {
	case "stub":
		o.Compress = config.CompressionStub
	case "lzo-no":
		o.Compress = config.CompressionLZONo
	}
	if c.Cert != "" {
		o.Cert, o.Key = []byte(c.Cert), []byte(c.Key)
	}
	if c.NeedsAuth {
		o.Username, o.Password = c.Username, c.Password
	}
	if c.VerifyName != "" {
		o.VerifyServerCert = c.verifyServer
	}
	cleanup = func() {}
	var key string
	var path *string
	switch {
	case c.TLSAuth != "":
		key, err = ovpnStaticKey(c.TLSAuth)
		path = &o.TLSAuthPath
	case c.TLSCrypt != "":
		key, err = ovpnStaticKey(c.TLSCrypt)
		path = &o.TLSCryptPath
	case c.TLSCryptV2 != "":
		key, err = ovpnCryptV2Key(c.TLSCryptV2)
		path = &o.TLSCryptV2Path
	default:
		return o, cleanup, nil
	}
	if err != nil {
		return nil, nil, i18n.Err("vpn.startFailed", err)
	}
	dir, err := os.MkdirTemp("", "osat-ovpn-")
	if err != nil {
		return nil, nil, i18n.Err("vpn.startFailed", err)
	}
	cleanup = func() { os.RemoveAll(dir) }
	*path = filepath.Join(dir, "key")
	if err := os.WriteFile(*path, []byte(key), 0o600); err != nil {
		cleanup()
		return nil, nil, i18n.Err("vpn.startFailed", err)
	}
	return o, cleanup, nil
}

// ---------- Conexión con el servidor ----------

// ovpnDialer abre la conexión con el servidor (directo, no por la VPN, con la familia de IP que fija
// el proto del .ovpn) y la guarda en conn para ver qué pasa con ella.
type ovpnDialer struct {
	next   *ovpnConn // la conexión que va a ser conn (ya enganchada a las opciones de minivpn)
	family string
	conn   *ovpnConn // nil si no se llegó a conectar
}

func (d *ovpnDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	ep, err := resolveEndpoint(addr, d.family) // sin familia, prefiere IPv4, como WireGuard
	if err != nil {
		return nil, err
	}
	c, err := (&net.Dialer{}).DialContext(ctx, network+d.family, ep)
	if err != nil {
		return nil, err
	}
	d.next.Conn = c
	d.conn = d.next
	return d.conn, nil
}

// ovpnConn es la conexión con el servidor: avisa si falla, cuándo llegó algo del servidor y si pide
// renegociar las claves (minivpn no avisa ninguna de las tres).
type ovpnConn struct {
	net.Conn
	got       atomic.Bool  // llegó algo (para explicar un handshake que falla; puede no ser del servidor)
	last      atomic.Int64 // UnixNano del último paquete del servidor (autenticado por minivpn)
	failed    chan struct{}
	failOnce  sync.Once
	reneg     chan struct{}
	renegOnce sync.Once
}

func newOvpnConn() *ovpnConn {
	return &ovpnConn{failed: make(chan struct{}), reneg: make(chan struct{})}
}

// hook engancha la conexión a lo que avisa minivpn de los paquetes del servidor.
func (c *ovpnConn) hook(o *config.OpenVPNOptions) {
	o.ServerAlive = c.alive
	o.ServerSoftReset = func() { c.renegOnce.Do(func() { close(c.reneg) }) }
}

func (c *ovpnConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b) // la lee solo minivpn, desde una goroutine
	if n > 0 {
		c.got.Store(true)
	}
	if err != nil {
		c.failOnce.Do(func() { close(c.failed) })
	}
	return n, err
}

func (c *ovpnConn) alive() { c.last.Store(time.Now().UnixNano()) }

func (c *ovpnConn) lastRecv() time.Time {
	if n := c.last.Load(); n != 0 {
		return time.Unix(0, n)
	}
	return time.Time{}
}

// ---------- Log de minivpn ----------

// ovpnLogger pasa el log de minivpn al de osat en nivel debug (lo que empuja el servidor puede traer
// un auth-token). Además se queda con el error del handshake TLS: minivpn lo deja solo en el log
// (usuario o contraseña rechazados, certificado que no valida…) y sigue esperando hasta el plazo.
type ovpnLogger struct {
	mu    sync.Mutex
	cause string // el primer error del handshake TLS
	fail  func() // corta la espera del handshake
}

// ovpnTLSWarn empieza los avisos de minivpn con el error del handshake TLS.
const ovpnTLSWarn = "tlssession: worker: "

func (l *ovpnLogger) Debug(msg string) {
	if strings.Contains(msg, "auth-token") { // lo que empuja el servidor: el token es una credencial
		msg = "(opciones del servidor con auth-token: no se registran)"
	}
	slog.Debug("openvpn: " + msg)
}
func (l *ovpnLogger) Debugf(f string, v ...any) { l.Debug(fmt.Sprintf(f, v...)) }
func (l *ovpnLogger) Info(msg string)           { l.Debug(msg) }
func (l *ovpnLogger) Warnf(f string, v ...any)  { l.Warn(fmt.Sprintf(f, v...)) }
func (l *ovpnLogger) Infof(f string, v ...any)  { l.Debug(fmt.Sprintf(f, v...)) }

func (l *ovpnLogger) Warn(msg string) {
	l.Debug(msg)
	if !strings.HasPrefix(msg, ovpnTLSWarn) {
		return
	}
	l.mu.Lock()
	first := l.cause == ""
	if first {
		l.cause = strings.TrimPrefix(msg, ovpnTLSWarn)
	}
	l.mu.Unlock()
	if first && l.fail != nil {
		l.fail()
	}
}

func (l *ovpnLogger) failure() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cause
}
