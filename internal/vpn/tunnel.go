package vpn

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"

	"osat/internal/i18n"
)

// defaultKeepalive se usa si el .conf no indica PersistentKeepalive: hace que el
// handshake salga apenas se activa la VPN (así se sabe enseguida si el servidor
// contesta) y mantiene abierto el NAT del router.
const defaultKeepalive = 25

// Cuánto se espera el primer handshake antes de decir que el servidor no
// contesta, y cuánto vale uno: WireGuard renueva cada 2 minutos mientras hay
// tráfico (el keepalive lo genera), así que uno de hace más de 3 ya es viejo.
const (
	handshakeWait = 15 * time.Second
	handshakeLife = 3 * time.Minute
)

// ErrDown: la VPN está activada pero el túnel no está levantado. La conexión
// falla en vez de salir directo por la red del equipo.
var ErrDown = i18n.Err("vpn.down")

type tunnel struct {
	dev     *device.Device
	net     *netstack.Net
	noDNS   bool // el .conf no trae DNS: los nombres se resuelven con el del sistema
	started time.Time
	address string
	server  string
}

// start levanta el túnel con cfg.
func start(cfg Config) (*tunnel, error) {
	addrs := make([]netip.Addr, len(cfg.Addresses))
	for i, p := range cfg.Addresses {
		addrs[i] = p.Addr()
	}
	tdev, tnet, err := netstack.CreateNetTUN(addrs, cfg.DNS, cfg.MTU)
	if err != nil {
		return nil, i18n.Err("vpn.startFailed", err)
	}
	ipc, err := ipcConfig(cfg)
	if err != nil {
		tdev.Close()
		return nil, err
	}
	logger := &device.Logger{
		Verbosef: device.DiscardLogf,
		Errorf: func(format string, args ...any) {
			slog.Debug("wireguard: " + fmt.Sprintf(format, args...))
		},
	}
	dev := device.NewDevice(tdev, conn.NewDefaultBind(), logger)
	if err := dev.IpcSet(ipc); err != nil {
		dev.Close()
		return nil, i18n.Err("vpn.startFailed", err)
	}
	if err := dev.Up(); err != nil {
		dev.Close()
		return nil, i18n.Err("vpn.startFailed", err)
	}
	return &tunnel{
		dev:     dev,
		net:     tnet,
		noDNS:   len(cfg.DNS) == 0,
		started: time.Now(),
		address: cfg.Addresses[0].Addr().String(),
		server:  cfg.Peers[0].Endpoint,
	}, nil
}

// ipcConfig arma la configuración en el formato de wireguard-go (claves en
// hexadecimal, endpoints como IP:puerto).
func ipcConfig(cfg Config) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "private_key=%s\n", hex.EncodeToString(cfg.PrivateKey))
	for _, p := range cfg.Peers {
		ep, err := resolveEndpoint(p.Endpoint, "")
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "public_key=%s\n", hex.EncodeToString(p.PublicKey))
		if p.PresharedKey != nil {
			fmt.Fprintf(&b, "preshared_key=%s\n", hex.EncodeToString(p.PresharedKey))
		}
		fmt.Fprintf(&b, "endpoint=%s\n", ep)
		ka := p.Keepalive
		if ka == 0 {
			ka = defaultKeepalive
		}
		fmt.Fprintf(&b, "persistent_keepalive_interval=%d\n", ka)
		allowed := p.AllowedIPs
		if len(allowed) == 0 {
			allowed = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")}
		}
		for _, a := range allowed {
			fmt.Fprintf(&b, "allowed_ip=%s\n", a)
		}
	}
	return b.String(), nil
}

// resolveEndpoint pasa "host:puerto" a "IP:puerto" con el DNS del sistema (hace
// falta para llegar al servidor de la VPN). family ("4" o "6") pide esa familia de
// IP; sin familia, prefiere IPv4, que es lo que tienen casi todas las redes.
func resolveEndpoint(ep, family string) (string, error) {
	host, port, err := splitHostPort(ep)
	if err != nil {
		return "", i18n.Err("vpn.badEndpoint", ep)
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return netip.AddrPortFrom(a, port).String(), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip"+family, host)
	if err != nil || len(ips) == 0 {
		return "", i18n.Err("vpn.endpointLookup", host, err)
	}
	pick := ips[0]
	for _, ip := range ips {
		if ip.Unmap().Is4() {
			pick = ip
			break
		}
	}
	return netip.AddrPortFrom(pick.Unmap(), port).String(), nil
}

func (t *tunnel) close() { t.dev.Close() }

func (t *tunnel) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	return dialNet(ctx, t.net, t.noDNS, network, addr)
}

// dialNet abre una conexión por la pila de red del túnel. Con noDNS (la configuración no trae DNS)
// los nombres se resuelven con el DNS del sistema.
func dialNet(ctx context.Context, tnet *netstack.Net, noDNS bool, network, addr string) (net.Conn, error) {
	if noDNS {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if _, err := netip.ParseAddr(host); err != nil {
			ips, err := net.DefaultResolver.LookupHost(ctx, host)
			if err != nil {
				return nil, err
			}
			addr = net.JoinHostPort(ips[0], port)
		}
	}
	return tnet.DialContext(ctx, network, addr)
}

// lastHandshake es el handshake más reciente con algún servidor (cero si no hubo).
func (t *tunnel) lastHandshake() time.Time {
	s, err := t.dev.IpcGet()
	if err != nil {
		return time.Time{}
	}
	var last int64
	for _, l := range strings.Split(s, "\n") {
		if v, ok := strings.CutPrefix(l, "last_handshake_time_sec="); ok {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > last {
				last = n
			}
		}
	}
	if last == 0 {
		return time.Time{}
	}
	return time.Unix(last, 0)
}

// status es el estado del túnel WireGuard: activo si hubo handshake hace poco.
func (t *tunnel) status() Status {
	s := Status{Kind: KindWireGuard, Address: t.address, Server: t.server}
	hs := t.lastHandshake()
	switch {
	case !hs.IsZero() && time.Since(hs) < handshakeLife:
		s.State = StateOn
		s.LastHandshake = hs.Unix()
	case time.Since(t.started) < handshakeWait:
		s.State = StateConnecting
	default:
		s.State = StateNoResponse
	}
	return s
}

// ---------- Estado global ----------

// Tipos de VPN (Status.Kind).
const (
	KindWireGuard = "wireguard"
	KindOpenVPN   = "openvpn"
)

// backend es un túnel levantado: WireGuard (tunnel) u OpenVPN (ovpnTunnel).
type backend interface {
	dial(ctx context.Context, network, addr string) (net.Conn, error)
	status() Status
	close()
}

var (
	mu      sync.Mutex
	cur     backend // nil si no hay túnel levantado
	curKind string  // de qué tipo es la VPN activada
	wanted  bool    // la VPN está activada (aunque el túnel haya fallado)
	lastErr error   // por qué falló el túnel, si wanted y cur == nil
)

// Start activa la VPN WireGuard con cfg (si ya había un túnel, lo reemplaza). Aunque
// falle, la VPN queda activada: las conexiones dan error en vez de salir
// directo, hasta que se desactive.
func Start(cfg Config) error {
	return startBackend(KindWireGuard, func() (backend, error) {
		if err := cfg.validate(); err != nil {
			return nil, err
		}
		t, err := start(cfg)
		if err != nil {
			return nil, err
		}
		slog.Info("VPN activada", "kind", KindWireGuard, "server", t.server, "address", t.address)
		return t, nil
	})
}

// StartOpenVPN activa la VPN OpenVPN con cfg, como Start. La conexión con el servidor sigue en
// segundo plano (Current dice cómo va): acá solo falla si la configuración no sirve.
func StartOpenVPN(cfg OpenVPNConfig) error {
	return startBackend(KindOpenVPN, func() (backend, error) {
		if err := cfg.validate(); err != nil {
			return nil, err
		}
		t := startOpenVPN(cfg)
		slog.Info("VPN activada", "kind", KindOpenVPN, "server", cfg.Remotes[0].String())
		return t, nil
	})
}

// Fail deja activada la VPN kind pero en error, con err como motivo: para cuando la configuración
// guardada no se puede usar. Las conexiones fallan en vez de salir directo.
func Fail(kind string, err error) {
	startBackend(kind, func() (backend, error) { return nil, err })
}

func startBackend(kind string, open func() (backend, error)) error {
	mu.Lock()
	defer mu.Unlock()
	if cur != nil {
		cur.close()
		cur = nil
	}
	wanted, curKind = true, kind
	b, err := open()
	if err != nil {
		lastErr = err
		slog.Warn("no se pudo levantar la VPN", "kind", kind, "err", err)
		return err
	}
	cur, lastErr = b, nil
	return nil
}

// Stop desactiva la VPN: las conexiones nuevas vuelven a salir directo. Las que
// ya estaban abiertas por el túnel se cortan.
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if cur != nil {
		cur.close()
		cur = nil
		slog.Info("VPN desactivada")
	}
	wanted, curKind, lastErr = false, "", nil
}

// Enabled dice si la VPN está activada (aunque el túnel haya fallado: en ese
// caso Dial da error). Para los programas aparte (el cliente de Escritorio
// remoto de Windows, mongosh), que no usan Dial: osat les da un puerto local
// que sale por el túnel.
func Enabled() bool {
	mu.Lock()
	defer mu.Unlock()
	return wanted
}

// Dial abre una conexión: por el túnel si la VPN está activada, directo si no.
// Los destinos de esta PC (localhost, 127.0.0.0/8, ::1) salen siempre directo:
// por el túnel no llegarían (p. ej. a un kubectl port-forward local).
func Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	mu.Lock()
	t, w := cur, wanted
	mu.Unlock()
	if !w || isLoopback(addr) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	if t == nil {
		return nil, ErrDown
	}
	c, err := t.dial(ctx, network, addr)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, i18n.Err("vpn.dialTimeout", addr)
		}
		return nil, i18n.Err("vpn.dialFailed", addr, err)
	}
	return c, nil
}

// isLoopback dice si addr ("host:puerto") es esta PC.
func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

// DialTimeout es Dial con un plazo, como net.DialTimeout.
func DialTimeout(network, addr string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return Dial(ctx, network, addr)
}

// Estados de la VPN (Status.State).
const (
	StateOff        = "off"
	StateConnecting = "connecting" // recién activada, esperando el primer handshake
	StateOn         = "on"         // hubo handshake hace poco
	StateNoResponse = "noResponse" // activada, pero el servidor no contesta
	StateError      = "error"      // activada, pero el túnel no se pudo levantar
)

// Status es el estado de la VPN para mostrar.
type Status struct {
	State         string `json:"state"`
	Kind          string `json:"kind,omitempty"` // KindWireGuard o KindOpenVPN (vacío si está desactivada)
	Error         string `json:"error,omitempty"`
	Address       string `json:"address,omitempty"` // IP dentro del túnel
	Server        string `json:"server,omitempty"`  // servidor de la configuración
	LastHandshake int64  `json:"lastHandshake,omitempty"`
}

// Current devuelve el estado de la VPN.
func Current() Status {
	mu.Lock()
	t, k, w, e := cur, curKind, wanted, lastErr
	mu.Unlock()
	switch {
	case !w:
		return Status{State: StateOff}
	case t == nil:
		msg := ""
		if e != nil {
			msg = e.Error()
		}
		return Status{State: StateError, Kind: k, Error: msg}
	}
	return t.status()
}
