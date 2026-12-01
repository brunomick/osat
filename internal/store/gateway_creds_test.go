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
