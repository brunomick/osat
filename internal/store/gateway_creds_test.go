package store

import "testing"

// El gateway usa las credenciales por defecto con su tilde, las suyas con usuario propio y, si no, las del equipo.
func TestGatewayCreds(t *testing.T) {
	s := newDefaultsStore(t)
	if _, err := s.SaveDefaults(DefaultCredsInput{DefaultCreds: DefaultCreds{User: "def", Domain: "CORP"}, Secret: "pw-def"}); err != nil {
		t.Fatal(err)
	}
	base := Connection{Host: "srv", User: "admin", Domain: "LOCAL", Protocol: ProtoRDP, Gateway: "gw.x.com"}
	same := mustSaveConn(t, s, base, "pw-srv")

	own := base
	own.GatewayUser, own.GatewayDomain = " gwuser ", "GWDOM"
	ownC, err := s.Save(ConnectionInput{Connection: own, Secret: "pw-srv", GatewaySecret: "pw-gw"})
	if err != nil {
		t.Fatal(err)
	}
	if !ownC.GatewayHasSecret || ownC.GatewayUser != "gwuser" {
		t.Fatalf("guardada = %+v", ownC)
	}

	noPw := base
	noPw.GatewayUser = "gwuser"
	noPwC := mustSaveConn(t, s, noPw, "pw-srv")

	def := base
	def.GatewayUseDefaultCreds = true
	defC := mustSaveConn(t, s, def, "pw-srv")

	for _, tc := range []struct {
		name                 string
		c                    Connection
		user, domain, secret string
		separate             bool
	}{
		{"mismas que el equipo", same, "admin", "LOCAL", "pw-srv", false},
		{"propias", ownC, "gwuser", "GWDOM", "pw-gw", true},
		{"propias sin contraseña", noPwC, "gwuser", "", "", true},
		{"por defecto", defC, "def", "CORP", "pw-def", true},
	} {
		c := s.WithDefaults(tc.c)
		u, d, sec, sep := s.GatewayCreds(c, s.SecretFor(c))
		if u != tc.user || d != tc.domain || sec != tc.secret || sep != tc.separate {
			t.Errorf("%s: = %q %q %q %v, quería %q %q %q %v", tc.name, u, d, sec, sep, tc.user, tc.domain, tc.secret, tc.separate)
		}
	}
}

// La contraseña del gateway se conserva con KeepGatewaySecret, se borra sin él, al quitar el gateway y al borrar.
func TestGatewaySecretLifecycle(t *testing.T) {
	s := newDefaultsStore(t)
	c := Connection{Host: "srv", User: "admin", Protocol: ProtoRDP, Gateway: "gw", GatewayUser: "g"}
	c, err := s.Save(ConnectionInput{Connection: c, GatewaySecret: "pw-gw"})
	if err != nil {
		t.Fatal(err)
	}
	gwSecret := func(c Connection) string { _, _, v, _ := s.GatewayCreds(c, ""); return v }

	c, _ = s.Save(ConnectionInput{Connection: c, KeepGatewaySecret: true})
	if !c.GatewayHasSecret || gwSecret(c) != "pw-gw" {
		t.Fatalf("KeepGatewaySecret debería conservarla: %+v", c)
	}
	c, _ = s.Save(ConnectionInput{Connection: c})
	if c.GatewayHasSecret || gwSecret(c) != "" {
		t.Fatalf("sin KeepGatewaySecret debería borrarse: %+v", c)
	}

	if err := s.SetGatewaySecret(c.ID, "otra"); err != nil {
		t.Fatal(err)
	}
	c, _ = s.Get(c.ID)
	if gwSecret(c) != "otra" {
		t.Fatal("SetGatewaySecret no la guardó")
	}

	noGw := c
	noGw.Gateway = ""
	noGw, _ = s.Save(ConnectionInput{Connection: noGw, KeepGatewaySecret: true})
	if noGw.GatewayHasSecret || noGw.GatewayUser != "" {
		t.Fatalf("sin gateway no quedan credenciales del gateway: %+v", noGw)
	}
	if _, err := secretGet(keyringService, gatewaySecretID(c.ID)); err == nil {
		t.Fatal("la contraseña del gateway debería haberse borrado del keyring")
	}

	c.Gateway = "gw"
	c, _ = s.Save(ConnectionInput{Connection: c, GatewaySecret: "pw"})
	if err := s.Delete(c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := secretGet(keyringService, gatewaySecretID(c.ID)); err == nil {
		t.Fatal("borrar la conexión debería borrar la contraseña del gateway")
	}
}

// Con UseDefaultGateway la conexión toma el gateway por defecto y sus credenciales (o, sin usuario, las del
// equipo); no se puede elegir si no hay uno, y la contraseña pedida al conectar se guarda en la por defecto.
func TestDefaultGateway(t *testing.T) {
	s := newDefaultsStore(t)
	conn := Connection{Host: "srv", User: "admin", Protocol: ProtoRDP, UseDefaultGateway: true, Gateway: "manual"}
	if _, err := s.Save(ConnectionInput{Connection: conn}); err == nil {
		t.Fatal("sin gateway por defecto no debería guardarse")
	}
	if _, err := s.SaveDefaults(DefaultCredsInput{DefaultCreds: DefaultCreds{Gateway: " gw.corp ", GatewayUser: "gwuser", GatewayDomain: "CORP"}, GatewaySecret: "pw-gw"}); err != nil {
		t.Fatal(err)
	}
	c := mustSaveConn(t, s, conn, "pw-srv")
	if c.Gateway != "" {
		t.Fatalf("con el gateway por defecto no queda el manual: %+v", c)
	}
	w := s.WithDefaults(c)
	if w.Gateway != "gw.corp" {
		t.Fatalf("WithDefaults: %+v", w)
	}
	if u, d, sec, sep := s.GatewayCreds(w, "pw-srv"); u != "gwuser" || d != "CORP" || sec != "pw-gw" || !sep {
		t.Fatalf("GatewayCreds = %q %q %q %v", u, d, sec, sep)
	}

	// KeepGatewaySecret conserva la contraseña al editar los valores por defecto.
	if d, _ := s.SaveDefaults(DefaultCredsInput{DefaultCreds: s.Defaults(), KeepGatewaySecret: true}); !d.GatewayHasSecret || s.DefaultGatewaySecret() != "pw-gw" {
		t.Fatalf("KeepGatewaySecret: %+v", d)
	}
	if err := s.SetGatewaySecret(c.ID, "otra"); err != nil || s.DefaultGatewaySecret() != "otra" {
		t.Fatalf("SetGatewaySecret con el gateway por defecto: %v %q", err, s.DefaultGatewaySecret())
	}

	// Sin usuario del gateway por defecto, las del equipo.
	if _, err := s.SaveDefaults(DefaultCredsInput{DefaultCreds: DefaultCreds{Gateway: "gw.corp"}}); err != nil {
		t.Fatal(err)
	}
	if u, _, sec, sep := s.GatewayCreds(s.WithDefaults(c), "pw-srv"); u != "admin" || sec != "pw-srv" || sep {
		t.Fatalf("sin usuario = %q %q %v", u, sec, sep)
	}
	if s.DefaultGatewaySecret() != "" {
		t.Fatal("sin KeepGatewaySecret la contraseña del gateway por defecto debería borrarse")
	}

	// Sin gateway por defecto, WithDefaults deja el gateway vacío (al conectar es un error, no una conexión directa).
	if _, err := s.SaveDefaults(DefaultCredsInput{}); err != nil {
		t.Fatal(err)
	}
	if w := s.WithDefaults(c); w.Gateway != "" || !w.UseDefaultGateway {
		t.Fatalf("sin gateway por defecto: %+v", w)
	}
}
