package store

import (
	"net"
	"net/url"
	"strconv"
	"strings"

	"osat/internal/i18n"
)

// Cómo se llega a un servidor SSH: directo, por un salto (JumpID), con un ProxyCommand o por un proxy SOCKS o
// HTTP. Como en OpenSSH, son excluyentes.

// ProxyKind es el tipo de proxy de Connection.Proxy.
type ProxyKind string

const (
	ProxySOCKS5 ProxyKind = "socks5" // el proxy resuelve el nombre del servidor (como socks5h de curl)
	ProxyHTTP   ProxyKind = "http"   // HTTP CONNECT
)

// ParseProxy lee un proxy "socks5://host:puerto" o "http://host:puerto" (también "socks5h://" y "socks://").
// No acepta usuario ni contraseña: irían a parar a connections.json, que nunca guarda secretos.
func ParseProxy(raw string) (ProxyKind, string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return "", "", i18n.Err("data.proxyFormat")
	}
	if u.User != nil {
		return "", "", i18n.Err("data.proxyNoCredentials")
	}
	var kind ProxyKind
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h", "socks":
		kind = ProxySOCKS5
	case "http":
		kind = ProxyHTTP
	default:
		return "", "", i18n.Err("data.proxyFormat")
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil || host == "" {
		return "", "", i18n.Err("data.proxyFormat")
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return "", "", i18n.Err("data.proxyFormat")
	}
	return kind, net.JoinHostPort(host, port), nil
}

// validateRoute limpia ProxyCommand y Proxy y comprueba que haya una sola forma de llegar.
func validateRoute(c *Connection) error {
	c.ProxyCommand = strings.TrimSpace(c.ProxyCommand)
	c.Proxy = strings.TrimSpace(c.Proxy)
	if strings.ContainsAny(c.ProxyCommand, "\r\n") {
		return i18n.Err("data.proxyCommandOneLine")
	}
	n := 0
	for _, set := range []bool{c.JumpID != "", c.ProxyCommand != "", c.Proxy != ""} {
		if set {
			n++
		}
	}
	if n > 1 {
		return i18n.Err("data.oneRoute")
	}
	if c.Proxy != "" {
		if _, _, err := ParseProxy(c.Proxy); err != nil {
			return err
		}
	}
	return nil
}
