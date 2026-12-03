package app

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"osat/internal/remote"
)

func newBridgeApp(t *testing.T, dir string) *App {
	t.Helper()
	a := &App{mgr: remote.NewManager(nil, nil, func(string, ...interface{}) {})}
	a.initBridge(dir)
	t.Cleanup(a.bridge.srv.Stop)
	return a
}

func TestBridgeIsOffTheFirstTimeAndKeepsItsTokenAndChoice(t *testing.T) {
	dir := t.TempDir()

	// Primera vez (no hay bridge.json): apagado, sin abrir ningún puerto, hasta que el usuario lo encienda.
	first := newBridgeApp(t, dir)
	if st := first.BridgeStatus(); st.Enabled {
		t.Fatalf("la primera vez debería arrancar apagado: %+v", st)
	}
	if running, _ := first.bridge.srv.Running(); running {
		t.Fatal("apagado no debería escuchar en ningún puerto")
	}
	st, err := first.BridgeSetEnabled(true)
	if err != nil || !st.Enabled || st.Token == "" || st.Port == 0 {
		t.Fatalf("encenderlo: %+v, %v", st, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bridge.json")); err != nil {
		t.Fatalf("el token tiene que quedar guardado al encenderlo: %v", err)
	}
	first.bridge.srv.Stop()

	// Al reiniciar: sigue encendido y con el mismo token (si no, habría que volver a agregarlo a Claude Code).
	second := newBridgeApp(t, dir)
	if st2 := second.BridgeStatus(); !st2.Enabled || st2.Token != st.Token {
		t.Fatalf("debería conservar el token: antes %q, ahora %+v", st.Token, st2)
	}

	// Si el usuario lo apaga, queda apagado en los siguientes arranques.
	if _, err := second.BridgeSetEnabled(false); err != nil {
		t.Fatal(err)
	}
	third := newBridgeApp(t, dir)
	if st3 := third.BridgeStatus(); st3.Enabled {
		t.Fatalf("apagado por el usuario: no debería volver a encenderse solo: %+v", st3)
	}
	// Y se puede volver a encender con el mismo token.
	if st4, err := third.BridgeSetEnabled(true); err != nil || !st4.Enabled || st4.Token != st.Token {
		t.Fatalf("encender de nuevo: %+v, %v", st4, err)
	}
}

// Si el puerto de siempre está ocupado al arrancar, el puente usa otro solo por
// esa vez: el guardado no cambia, así el comando ya agregado a Claude Code
// vuelve a funcionar en el próximo arranque.
func TestBridgeKeepsItsPreferredPortWhenBusy(t *testing.T) {
	old := bridgeStartWait
	bridgeStartWait = 50 * time.Millisecond
	t.Cleanup(func() { bridgeStartWait = old })

	dir := t.TempDir()
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := busy.Addr().(*net.TCPAddr).Port
	saved, _ := json.Marshal(bridgeSettings{Enabled: true, Port: port, Token: "tok"})
	if err := os.WriteFile(filepath.Join(dir, "bridge.json"), saved, 0o600); err != nil {
		t.Fatal(err)
	}

	a := newBridgeApp(t, dir)
	st := a.BridgeStatus()
	if !st.Enabled || st.Port == port || st.PreferredPort != port {
		t.Fatalf("debería usar otro puerto sin olvidar el de siempre (%d): %+v", port, st)
	}
	var file bridgeSettings
	data, _ := os.ReadFile(filepath.Join(dir, "bridge.json"))
	if err := json.Unmarshal(data, &file); err != nil || file.Port != port {
		t.Fatalf("el puerto guardado debe seguir siendo %d: %+v (%v)", port, file, err)
	}

	// Cuando se libera, el próximo arranque vuelve al de siempre.
	a.bridge.srv.Stop()
	busy.Close()
	b := newBridgeApp(t, dir)
	if st := b.BridgeStatus(); st.Port != port || st.PreferredPort != port {
		t.Fatalf("debería volver al puerto de siempre: %+v", st)
	}
}

// Si el puerto se libera enseguida (la instancia anterior terminando de
// cerrarse), se lo espera en vez de pasarse a otro.
func TestBridgeWaitsForThePreferredPortToFree(t *testing.T) {
	dir := t.TempDir()
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := busy.Addr().(*net.TCPAddr).Port
	saved, _ := json.Marshal(bridgeSettings{Enabled: true, Port: port, Token: "tok"})
	os.WriteFile(filepath.Join(dir, "bridge.json"), saved, 0o600)
	time.AfterFunc(400*time.Millisecond, func() { busy.Close() })

	a := newBridgeApp(t, dir)
	if st := a.BridgeStatus(); st.Port != port {
		t.Fatalf("debería esperar y usar %d: %+v", port, st)
	}
}

// La config de opencode trae el servidor con su token y las reglas del modo,
// con el comodín primero: en opencode gana la última regla que coincide.
func TestBridgeOpencodeConfig(t *testing.T) {
	a := newBridgeApp(t, t.TempDir())
	st, err := a.BridgeSetEnabled(true)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		MCP map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			OAuth   *bool             `json:"oauth"`
			Headers map[string]string `json:"headers"`
		} `json:"mcp"`
		Permission json.RawMessage `json:"permission"`
	}
	if err := json.Unmarshal([]byte(st.OpencodeConfig), &cfg); err != nil {
		t.Fatalf("no es JSON: %v\n%s", err, st.OpencodeConfig)
	}
	srv := cfg.MCP["osat"]
	if srv.Type != "remote" || srv.URL != st.URL || srv.OAuth == nil || *srv.OAuth || srv.Headers["Authorization"] != "Bearer "+st.Token {
		t.Fatalf("servidor mal armado: %s", st.OpencodeConfig)
	}
	perm := string(cfg.Permission)
	star := strings.Index(perm, `"osat_*": "ask"`)
	if star < 0 || star > strings.Index(perm, `"osat_list_terminals": "allow"`) ||
		strings.Contains(perm, `"osat_run_command"`) {
		t.Fatalf("en modo ask: todo pregunta salvo lo que lee, comodín primero: %s", perm)
	}

	st, _ = a.BridgeSetMode("auto")
	if !strings.Contains(st.OpencodeConfig, `"osat_*": "allow"`) || strings.Contains(st.OpencodeConfig, `"ask"`) {
		t.Fatalf("en modo auto todo se permite: %s", st.OpencodeConfig)
	}
}

// La config de Codex trae el servidor con su token, un tiempo por herramienta
// que alcance para run_command (hasta 120 s) y la aprobación según el modo:
// todo pregunta salvo lo que solo lee.
func TestBridgeCodexConfig(t *testing.T) {
	a := newBridgeApp(t, t.TempDir())
	st, err := a.BridgeSetEnabled(true)
	if err != nil {
		t.Fatal(err)
	}
	c := st.CodexConfig
	for _, want := range []string{
		"[mcp_servers.osat]\n",
		`url = "` + st.URL + `"`,
		`http_headers = { "Authorization" = "Bearer ` + st.Token + `" }`,
		"tool_timeout_sec = 150",
		`default_tools_approval_mode = "prompt"`,
		"[mcp_servers.osat.tools.list_terminals]\napproval_mode = \"approve\"",
		"[mcp_servers.osat.tools.read_terminal]\napproval_mode = \"approve\"",
		"[mcp_servers.osat.tools.run_readonly_command]\napproval_mode = \"approve\"",
	} {
		if !strings.Contains(c, want) {
			t.Errorf("falta %q en:\n%s", want, c)
		}
	}
	if strings.Contains(c, "run_command]") {
		t.Errorf("run_command tiene que quedar en el default (prompt):\n%s", c)
	}

	st, _ = a.BridgeSetMode("auto")
	if !strings.Contains(st.CodexConfig, `default_tools_approval_mode = "approve"`) || strings.Contains(st.CodexConfig, "prompt") {
		t.Fatalf("en modo auto no se pregunta nada:\n%s", st.CodexConfig)
	}
}

// El modo se guarda, cambia las reglas de permisos y arranca en "ask".
func TestBridgeModeIsSavedAndChangesTheRules(t *testing.T) {
	dir := t.TempDir()
	a := newBridgeApp(t, dir)
	st, err := a.BridgeSetEnabled(true)
	if err != nil || st.Mode != "ask" || !strings.Contains(st.Permissions, `"ask"`) {
		t.Fatalf("debería arrancar con permisos: %+v", st)
	}
	st, err = a.BridgeSetMode("auto")
	if err != nil || st.Mode != "auto" {
		t.Fatalf("auto: %+v, %v", st, err)
	}
	if strings.Contains(st.Permissions, `"ask"`) || !strings.Contains(st.Permissions, "mcp__osat__run_command") ||
		!strings.Contains(st.Permissions, "mcp__osat__send_input") || !strings.Contains(st.Permissions, "mcp__osat__interrupt") {
		t.Fatalf("en modo auto las reglas tienen que permitir todo: %s", st.Permissions)
	}
	if _, err := a.BridgeSetMode("cualquiera"); err == nil {
		t.Fatal("un modo desconocido tiene que dar error")
	}
	a.bridge.srv.Stop()

	// Se conserva al reiniciar.
	b := newBridgeApp(t, dir)
	if st := b.BridgeStatus(); st.Mode != "auto" {
		t.Fatalf("debería seguir en auto: %+v", st)
	}
	if st, err := b.BridgeSetMode("ask"); err != nil || st.Mode != "ask" || !strings.Contains(st.Permissions, `"ask"`) {
		t.Fatalf("volver a ask: %+v, %v", st, err)
	}
}
