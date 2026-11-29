package remote

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"

	"osat/internal/portfwd"
	"osat/internal/store"
)

func TestExpandProxyCommand(t *testing.T) {
	for in, want := range map[string]string{
		"ssh -W %h:%p bastion":          "ssh -W web.empresa:2222 bastion",
		"nc -X connect -x p:3128 %h %p": "nc -X connect -x p:3128 web.empresa 2222",
		"ssh %r@gw":                     "ssh deploy@gw",
		"echo 100%% %x %":               "echo 100% %x %",
	} {
		if got := expandProxyCommand(in, "web.empresa", "2222", "deploy"); got != want {
			t.Errorf("expandProxyCommand(%q) = %q, quiero %q", in, got, want)
		}
	}
}

// saveConn guarda c en el store de la prueba.
func saveConn(t *testing.T, st *store.Store, c store.Connection) store.Connection {
	t.Helper()
	c, err := st.Save(store.ConnectionInput{Connection: c})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDialThroughSOCKS5Proxy(t *testing.T) {
	m, st := jumpRig(t)
	host, port := pwServer(t, "pw", nil)
	var dials atomic.Int32
	ln, err := portfwd.ListenSOCKS(0, func(ctx context.Context, addr string) (net.Conn, error) {
		dials.Add(1)
		return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ln.Close)
	c := saveConn(t, st, store.Connection{Name: "s", Host: host, Port: port, User: "u", AuthType: store.AuthPassword,
		Proxy: "socks5://127.0.0.1:" + strconv.Itoa(ln.Port())})
	client, err := dialTrusting(m, ConnectRequest{ConnectionID: c.ID, Secret: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	if dials.Load() == 0 {
		t.Fatal("la conexión no pasó por el proxy SOCKS")
	}
}

// httpProxy es un proxy HTTP que solo hace CONNECT. status distinto de 200 lo rechaza.
func httpProxy(t *testing.T, status int, connects *atomic.Int32) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				req, err := http.ReadRequest(bufio.NewReader(c))
				if err != nil || req.Method != http.MethodConnect {
					return
				}
				if status != http.StatusOK {
					fmt.Fprintf(c, "HTTP/1.1 %d %s\r\n\r\n", status, http.StatusText(status))
					return
				}
				dst, err := net.Dial("tcp", req.Host)
				if err != nil {
					fmt.Fprint(c, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
					return
				}
				defer dst.Close()
				connects.Add(1)
				fmt.Fprint(c, "HTTP/1.1 200 Connection established\r\n\r\n")
				go io.Copy(dst, c)
				io.Copy(c, dst)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestDialThroughHTTPProxy(t *testing.T) {
	m, st := jumpRig(t)
	host, port := pwServer(t, "pw", nil)
	var connects atomic.Int32
	ok := saveConn(t, st, store.Connection{Name: "h", Host: host, Port: port, User: "u", AuthType: store.AuthPassword,
		Proxy: "http://127.0.0.1:" + strconv.Itoa(httpProxy(t, http.StatusOK, &connects))})
	client, err := dialTrusting(m, ConnectRequest{ConnectionID: ok.ID, Secret: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	if connects.Load() == 0 {
		t.Fatal("la conexión no pasó por el proxy HTTP")
	}

	// Un proxy que pide autenticación: el error lo dice.
	denied := saveConn(t, st, store.Connection{Name: "h2", Host: host, Port: port, User: "u", AuthType: store.AuthPassword,
		Proxy: "http://127.0.0.1:" + strconv.Itoa(httpProxy(t, http.StatusProxyAuthRequired, &connects))})
	if _, err := dialTrusting(m, ConnectRequest{ConnectionID: denied.ID, Secret: "pw"}); err == nil || !strings.Contains(err.Error(), "407") {
		t.Fatalf("proxy que rechaza: %v", err)
	}
}

// TestProxyCommandHelper no es una prueba: es el programa que usan de ProxyCommand las pruebas de abajo (el mismo
// binario de las pruebas, con OSAT_PROXYCMD_HELPER=1). Conecta a host:puerto y pasa los datos por su entrada y su
// salida, como `nc`; con "fail" dice algo por stderr y termina.
func TestProxyCommandHelper(t *testing.T) {
	if os.Getenv("OSAT_PROXYCMD_HELPER") != "1" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	if len(args) == 1 && args[0] == "fail" {
		fmt.Fprintln(os.Stderr, "ncat: no hay ruta al host")
		os.Exit(1)
	}
	if len(args) != 2 {
		os.Exit(2)
	}
	conn, err := net.Dial("tcp", net.JoinHostPort(args[0], args[1]))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	go func() { io.Copy(conn, os.Stdin); conn.Close() }()
	io.Copy(os.Stdout, conn)
	os.Exit(0)
}

func TestDialThroughProxyCommand(t *testing.T) {
	m, st := jumpRig(t)
	host, port := pwServer(t, "pw", nil)
	t.Setenv("OSAT_PROXYCMD_HELPER", "1")
	exe := `"` + os.Args[0] + `" -test.run=TestProxyCommandHelper --`

	c := saveConn(t, st, store.Connection{Name: "pc", Host: host, Port: port, User: "u", AuthType: store.AuthPassword,
		ProxyCommand: exe + " %h %p"})
	client, err := dialTrusting(m, ConnectRequest{ConnectionID: c.ID, Secret: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	// La conexión anda de verdad: abre una sesión.
	if s, err := client.NewSession(); err == nil {
		s.Close()
	}
	client.Close()

	// Si el comando falla, el error trae lo que dijo.
	bad := saveConn(t, st, store.Connection{Name: "pc2", Host: host, Port: port, User: "u", AuthType: store.AuthPassword,
		ProxyCommand: exe + " fail"})
	if _, err := dialTrusting(m, ConnectRequest{ConnectionID: bad.ID, Secret: "pw"}); err == nil || !strings.Contains(err.Error(), "no hay ruta al host") {
		t.Fatalf("ProxyCommand que falla: %v", err)
	}
}

// legacyServer es un servidor SSH viejo: solo diffie-hellman-group1-sha1, aes128-cbc y una clave ssh-rsa con SHA-1.
func legacyServer(t *testing.T) (string, int) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	sha1Only, err := ssh.NewSignerWithAlgorithms(signer.(ssh.AlgorithmSigner), []string{ssh.KeyAlgoRSA})
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{
		Config: ssh.Config{KeyExchanges: []string{"diffie-hellman-group1-sha1"}, Ciphers: []string{"aes128-cbc"}},
		PasswordCallback: func(_ ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			if string(pw) == "pw" {
				return nil, nil
			}
			return nil, errors.New("contraseña incorrecta")
		},
	}
	cfg.AddHostKey(sha1Only)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
				if err != nil {
					nc.Close()
					return
				}
				go ssh.DiscardRequests(reqs)
				for nch := range chans {
					nch.Reject(ssh.Prohibited, "nada")
				}
			}()
		}
	}()
	a := ln.Addr().(*net.TCPAddr)
	return a.IP.String(), a.Port
}

func TestLegacyAlgorithms(t *testing.T) {
	m, st := jumpRig(t)
	host, port := legacyServer(t)
	modern := saveConn(t, st, store.Connection{Name: "viejo", Host: host, Port: port, User: "u", AuthType: store.AuthPassword})
	if _, err := dialTrusting(m, ConnectRequest{ConnectionID: modern.ID, Secret: "pw"}); err == nil {
		t.Fatal("sin la opción no debería poder conectar con un servidor que solo tiene algoritmos viejos")
	}
	modern.LegacyAlgorithms = true
	legacy := saveConn(t, st, modern)
	client, err := dialTrusting(m, ConnectRequest{ConnectionID: legacy.ID, Secret: "pw"})
	if err != nil {
		t.Fatalf("con algoritmos antiguos: %v", err)
	}
	client.Close()
}

// Con algoritmos antiguos, un servidor moderno igual negocia uno seguro (los viejos van al final de la lista).
func TestLegacyAlgorithmsPreferModern(t *testing.T) {
	cfg := &ssh.ClientConfig{}
	withLegacyAlgorithms(cfg)
	ok, old := ssh.SupportedAlgorithms(), ssh.InsecureAlgorithms()
	if cfg.KeyExchanges[0] != ok.KeyExchanges[0] || cfg.Ciphers[0] != ok.Ciphers[0] || cfg.HostKeyAlgorithms[0] != preferredHostKeyAlgos[0] {
		t.Fatalf("los seguros tienen que ir primero: %v / %v / %v", cfg.KeyExchanges, cfg.Ciphers, cfg.HostKeyAlgorithms)
	}
	if cfg.KeyExchanges[len(cfg.KeyExchanges)-1] != old.KeyExchanges[len(old.KeyExchanges)-1] {
		t.Fatalf("faltan los viejos al final: %v", cfg.KeyExchanges)
	}
}
