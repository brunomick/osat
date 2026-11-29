package store

import (
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestParseProxy(t *testing.T) {
	ok := map[string]struct {
		kind ProxyKind
		addr string
	}{
		"socks5://127.0.0.1:1080":      {ProxySOCKS5, "127.0.0.1:1080"},
		"socks5h://proxy.empresa:1080": {ProxySOCKS5, "proxy.empresa:1080"},
		"SOCKS://p:9050/":              {ProxySOCKS5, "p:9050"},
		"http://proxy.empresa:3128":    {ProxyHTTP, "proxy.empresa:3128"},
		" http://[::1]:8080 ":          {ProxyHTTP, "[::1]:8080"},
	}
	for raw, want := range ok {
		kind, addr, err := ParseProxy(raw)
		if err != nil || kind != want.kind || addr != want.addr {
			t.Errorf("ParseProxy(%q) = %q %q %v", raw, kind, addr, err)
		}
	}
	for _, raw := range []string{
		"", "proxy:3128", "https://p:443", "socks4://p:1080", "http://p", "http://p:0", "http://p:99999",
		"http://p:3128/ruta", "http://p:3128?x=1",
		"http://usuario:clave@p:3128", // los secretos no van a connections.json
		"socks5://usuario@p:1080",
	} {
		if _, _, err := ParseProxy(raw); err == nil {
			t.Errorf("ParseProxy(%q) debería fallar", raw)
		}
	}
}

// Una sola forma de llegar: salto, ProxyCommand o proxy.
func TestSaveRoute(t *testing.T) {
	keyring.MockInit()
	s := newTestStore(t)
	base := Connection{Name: "sw", Host: "10.0.0.2", User: "admin", AuthType: AuthPassword}

	c := base
	c.ProxyCommand = "  ssh -W %h:%p bastion  "
	got, err := s.Save(ConnectionInput{Connection: c})
	if err != nil || got.ProxyCommand != "ssh -W %h:%p bastion" {
		t.Fatalf("ProxyCommand: %+v, %v", got, err)
	}
	c = base
	c.Proxy, c.LegacyAlgorithms = "socks5://127.0.0.1:1080", true
	if got, err := s.Save(ConnectionInput{Connection: c}); err != nil || got.Proxy != "socks5://127.0.0.1:1080" || !got.LegacyAlgorithms {
		t.Fatalf("Proxy: %+v, %v", got, err)
	}

	bastion, err := s.Save(ConnectionInput{Connection: Connection{Name: "bastion", Host: "b", User: "u", AuthType: AuthPassword}})
	if err != nil {
		t.Fatal(err)
	}
	c = base
	c.JumpID = bastion.ID
	if _, err := s.Save(ConnectionInput{Connection: c}); err != nil {
		t.Fatalf("solo el salto: %v", err)
	}
	for name, c := range map[string]Connection{
		"salto y ProxyCommand":       {JumpID: bastion.ID, ProxyCommand: "nc %h %p"},
		"salto y proxy":              {JumpID: bastion.ID, Proxy: "http://p:3128"},
		"ProxyCommand y proxy":       {ProxyCommand: "nc %h %p", Proxy: "http://p:3128"},
		"proxy inválido":             {Proxy: "p:3128"},
		"ProxyCommand en dos líneas": {ProxyCommand: "nc %h %p\nrm -rf /"},
	} {
		c.Name, c.Host, c.User, c.AuthType = base.Name, base.Host, base.User, base.AuthType
		if _, err := s.Save(ConnectionInput{Connection: c}); err == nil {
			t.Errorf("%s: debería fallar", name)
		} else if name != "proxy inválido" && name != "ProxyCommand en dos líneas" && !strings.Contains(err.Error(), "Proxy Jump, ProxyCommand") {
			t.Errorf("%s: falla por otra cosa: %v", name, err)
		}
	}

	// En RDP, VNC y MongoDB no aplican: se limpian.
	c = base
	c.Protocol, c.Port, c.ProxyCommand, c.Proxy, c.LegacyAlgorithms = ProtoRDP, 3389, "nc %h %p", "http://p:3128", true
	if got, err := s.Save(ConnectionInput{Connection: c}); err != nil || got.ProxyCommand != "" || got.Proxy != "" || got.LegacyAlgorithms {
		t.Fatalf("RDP: %+v, %v", got, err)
	}
}
