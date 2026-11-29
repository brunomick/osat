package remote

import (
	"crypto/ed25519"
	"crypto/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func agentWithKey(t *testing.T) (agent.Agent, ssh.PublicKey) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	kr := agent.NewKeyring()
	if err := kr.Add(agent.AddedKey{PrivateKey: priv, Comment: "bruno@pc"}); err != nil {
		t.Fatal(err)
	}
	k, _ := ssh.NewPublicKey(pub)
	return kr, k
}

// El servidor ve las claves, pero firma solo con permiso y no puede cambiar nada del agente.
func TestConfirmAgent(t *testing.T) {
	ag, key := agentWithKey(t)
	var asked []string
	allow := false
	ca := &confirmAgent{ag: ag, allow: func(k ssh.PublicKey, comment string) bool {
		asked = append(asked, comment)
		return allow
	}}
	if keys, err := ca.List(); err != nil || len(keys) != 1 || keys[0].Comment != "bruno@pc" {
		t.Fatalf("List = %v, %v", keys, err)
	}
	if _, err := ca.Sign(key, []byte("datos")); err == nil {
		t.Fatal("sin permiso no debería firmar")
	}
	allow = true
	sig, err := ca.SignWithFlags(key, []byte("datos"), 0)
	if err != nil || key.Verify([]byte("datos"), sig) != nil {
		t.Fatalf("con permiso: %v", err)
	}
	if len(asked) != 2 || asked[0] != "bruno@pc" {
		t.Fatalf("preguntó %q", asked)
	}
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	for name, err := range map[string]error{
		"Add":       ca.Add(agent.AddedKey{PrivateKey: priv}),
		"Remove":    ca.Remove(key),
		"RemoveAll": ca.RemoveAll(),
		"Lock":      ca.Lock([]byte("x")),
		"Unlock":    ca.Unlock([]byte("x")),
	} {
		if err == nil {
			t.Errorf("%s: el servidor no debería poder cambiar el agente", name)
		}
	}
	if keys, _ := ag.List(); len(keys) != 1 {
		t.Fatal("el agente de esta PC cambió")
	}
}

// "Esta vez" vuelve a preguntar la próxima; "hasta cerrar la conexión" no; sin a quién preguntar, no.
func TestAllowSign(t *testing.T) {
	_, key := agentWithKey(t)
	var calls atomic.Int32
	answer := AgentAllowOnce
	s := &sharedClient{}
	if s.allowSign(key, "") {
		t.Fatal("sin a quién preguntar no se firma")
	}
	s.agentAsk = func(r AgentRequest) string {
		calls.Add(1)
		if r.Name != "web" || r.Host != "web.empresa" || r.Key != "ssh-ed25519" || r.Fingerprint != ssh.FingerprintSHA256(key) {
			t.Errorf("pedido = %+v", r)
		}
		return answer
	}
	s.agentName, s.agentHost = "web", "web.empresa"
	if !s.allowSign(key, "") || !s.allowSign(key, "") || calls.Load() != 2 {
		t.Fatalf("esta vez: %d preguntas", calls.Load())
	}
	answer = AgentDeny
	if s.allowSign(key, "") {
		t.Fatal("rechazada")
	}
	answer = AgentAllowSession
	if !s.allowSign(key, "") || !s.allowSign(key, "") || calls.Load() != 4 {
		t.Fatalf("hasta cerrar: %d preguntas", calls.Load())
	}
}

// Las firmas que llegan juntas no abren varias preguntas: esperan a la primera.
func TestAllowSignOneQuestionAtATime(t *testing.T) {
	_, key := agentWithKey(t)
	var calls atomic.Int32
	s := &sharedClient{agentAsk: func(AgentRequest) string {
		calls.Add(1)
		time.Sleep(50 * time.Millisecond)
		return AgentAllowSession
	}}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !s.allowSign(key, "") {
				t.Error("debería permitirse")
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("%d preguntas, quería 1", calls.Load())
	}
}

func TestAskAgent(t *testing.T) {
	reqs := make(chan AgentRequest, 4)
	m := NewManager(nil, nil, func(event string, data ...interface{}) {
		if event == "agent:confirm" {
			reqs <- data[0].(AgentRequest)
		}
	})
	for _, answer := range []string{AgentAllowOnce, AgentAllowSession, AgentDeny, "cualquier cosa"} {
		go func() {
			r := <-reqs
			m.AnswerAgent(r.ID, answer)
		}()
		want := answer
		if answer == "cualquier cosa" {
			want = AgentDeny
		}
		if got := m.askAgent(AgentRequest{Name: "web"}); got != want {
			t.Fatalf("con %q: %q", answer, got)
		}
	}
	// Sin respuesta, se rechaza.
	prev := agentConfirmTimeout
	agentConfirmTimeout = 50 * time.Millisecond
	t.Cleanup(func() { agentConfirmTimeout = prev })
	if got := m.askAgent(AgentRequest{}); got != AgentDeny {
		t.Fatalf("sin respuesta: %q", got)
	}
}
