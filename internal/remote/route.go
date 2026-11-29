package remote

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"

	"osat/internal/i18n"
	"osat/internal/store"
	"osat/internal/vpn"
)

// openRoute abre la conexión TCP al servidor de c (addr = host:puerto) por el camino que tiene configurado: un
// ProxyCommand, un proxy SOCKS5 o HTTP, o directo (por la VPN de osat si está activa). El salto (JumpID) no pasa por
// acá: lo maneja Dial con via.
func openRoute(c store.Connection, addr string) (net.Conn, error) {
	switch {
	case c.ProxyCommand != "":
		return proxyCommandConn(c.ProxyCommand, c.Host, strconv.Itoa(c.Port), c.User)
	case c.Proxy != "":
		kind, proxyAddr, err := store.ParseProxy(c.Proxy)
		if err != nil {
			return nil, err
		}
		if kind == store.ProxyHTTP {
			return httpConnect(proxyAddr, addr)
		}
		return socks5Dial(proxyAddr, addr)
	}
	return vpn.DialTimeout("tcp", addr, dialTimeout)
}

// vpnDialer abre las conexiones al proxy igual que las directas (por la VPN de osat si está activa).
type vpnDialer struct{}

func (vpnDialer) Dial(network, addr string) (net.Conn, error) {
	return vpn.DialTimeout(network, addr, dialTimeout)
}

func (vpnDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return vpn.DialTimeout(network, addr, dialTimeout)
}

// socks5Dial llega a addr por el proxy SOCKS5. El nombre del servidor lo resuelve el proxy (como socks5h).
func socks5Dial(proxyAddr, addr string) (net.Conn, error) {
	d, err := proxy.SOCKS5("tcp", proxyAddr, nil, vpnDialer{})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	conn, err := d.(proxy.ContextDialer).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, i18n.Err("remote.proxyFailed", proxyAddr, err)
	}
	return conn, nil
}

// httpConnect llega a addr con un CONNECT por el proxy HTTP.
func httpConnect(proxyAddr, addr string) (net.Conn, error) {
	conn, err := vpn.DialTimeout("tcp", proxyAddr, dialTimeout)
	if err != nil {
		return nil, i18n.Err("remote.proxyFailed", proxyAddr, err)
	}
	_ = conn.SetDeadline(time.Now().Add(dialTimeout))
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: addr}, Host: addr, Header: http.Header{}}
	if err := req.Write(conn); err != nil {
		conn.Close()
		return nil, i18n.Err("remote.proxyFailed", proxyAddr, err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		conn.Close()
		return nil, i18n.Err("remote.proxyFailed", proxyAddr, err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		conn.Close()
		return nil, i18n.Err("remote.proxyFailed", proxyAddr, errors.New(resp.Status))
	}
	_ = conn.SetDeadline(time.Time{})
	if br.Buffered() > 0 { // el servidor SSH ya mandó su saludo junto con la respuesta del proxy
		return &bufferedConn{Conn: conn, r: br}, nil
	}
	return conn, nil
}

// bufferedConn lee primero lo que quedó en el bufio.Reader de la respuesta del proxy.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// proxyCommandConn corre el ProxyCommand (con la shell del sistema, como OpenSSH) y usa su entrada y su salida
// como la conexión con el servidor. %h, %p y %r se reemplazan por el host, el puerto y el usuario; %% es un %.
func proxyCommandConn(command, host, port, user string) (net.Conn, error) {
	line := expandProxyCommand(command, host, port, user)
	cmd := shellCommand(line)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := &tailBuffer{max: 2048}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, i18n.Err("remote.proxyCommandFailed", err)
	}
	slog.Info("ProxyCommand iniciado", "host", host, "port", port)
	pc := &cmdConn{cmd: cmd, stdin: stdin, stdout: stdout, stderr: stderr, done: make(chan struct{}),
		addr: cmdAddr(net.JoinHostPort(host, port))}
	go func() {
		pc.waitErr = cmd.Wait()
		close(pc.done)
	}()
	return pc, nil
}

// expandProxyCommand reemplaza %h, %p, %r y %% como OpenSSH. Los demás %x quedan tal cual.
func expandProxyCommand(command, host, port, user string) string {
	var b strings.Builder
	for i := 0; i < len(command); i++ {
		if command[i] != '%' || i+1 == len(command) {
			b.WriteByte(command[i])
			continue
		}
		i++
		switch command[i] {
		case 'h':
			b.WriteString(host)
		case 'p':
			b.WriteString(port)
		case 'r':
			b.WriteString(user)
		case '%':
			b.WriteByte('%')
		default:
			b.WriteByte('%')
			b.WriteByte(command[i])
		}
	}
	return b.String()
}

// cmdConn es la conexión por un ProxyCommand: lo que se escribe va a su entrada y lo que imprime es lo que
// manda el servidor. Cerrarla termina el comando.
type cmdConn struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	stderr  *tailBuffer
	once    sync.Once
	done    chan struct{}
	waitErr error
	addr    cmdAddr
}

func (c *cmdConn) Read(p []byte) (int, error) {
	n, err := c.stdout.Read(p)
	if err == io.EOF {
		// El comando terminó: lo que dijo por stderr explica por qué (no encontró el host, se negó a conectar…).
		select {
		case <-c.done:
		case <-time.After(time.Second):
		}
		if msg := strings.TrimSpace(c.stderr.String()); msg != "" {
			return n, i18n.Err("remote.proxyCommandEnded", msg)
		}
	}
	return n, err
}

func (c *cmdConn) Write(p []byte) (int, error) { return c.stdin.Write(p) }

func (c *cmdConn) Close() error {
	c.once.Do(func() {
		c.stdin.Close()
		select {
		case <-c.done:
		case <-time.After(2 * time.Second):
			_ = c.cmd.Process.Kill()
			<-c.done
		}
	})
	return nil
}

// cmdAddr es la dirección de una conexión por ProxyCommand: la del servidor (host:puerto). knownhosts la
// verifica además del nombre; como no se sabe a qué IP llegó el comando, es la misma que el nombre.
type cmdAddr string

func (cmdAddr) Network() string  { return "proxycommand" }
func (a cmdAddr) String() string { return string(a) }

func (c *cmdConn) LocalAddr() net.Addr  { return c.addr }
func (c *cmdConn) RemoteAddr() net.Addr { return c.addr }

// Una tubería no tiene deadlines: el handshake se corta cerrando la conexión (ver handshakeClock).
var errNoDeadline = errors.New("la conexión por ProxyCommand no admite deadlines")

func (c *cmdConn) SetDeadline(time.Time) error      { return errNoDeadline }
func (c *cmdConn) SetReadDeadline(time.Time) error  { return errNoDeadline }
func (c *cmdConn) SetWriteDeadline(time.Time) error { return errNoDeadline }

// tailBuffer guarda lo último que escribió el comando por stderr (como mucho max bytes).
type tailBuffer struct {
	mu  sync.Mutex
	max int
	b   []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > t.max {
		t.b = t.b[len(t.b)-t.max:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}
