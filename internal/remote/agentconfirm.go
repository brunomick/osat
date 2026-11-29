package remote

import (
	"bytes"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// Reenvío del agente con confirmación: el servidor puede pedirle al agente de esta PC que firme (para entrar a
// otro servidor, hacer un git push…), pero cada firma la tiene que permitir la persona, una vez o hasta que se
// cierre la conexión. Así, root en el servidor no puede usar tus claves sin que te enteres. El servidor tampoco
// puede agregar, borrar ni bloquear claves del agente.

// AgentRequest viaja al frontend en el evento "agent:confirm".
type AgentRequest struct {
	ID          string `json:"id"`
	Name        string `json:"name"` // la conexión
	Host        string `json:"host"`
	Key         string `json:"key"` // el comentario de la clave en el agente (o su tipo)
	Fingerprint string `json:"fingerprint"`
}

// Respuestas a "agent:confirm" (AnswerAgent).
const (
	AgentAllowOnce    = "once"
	AgentAllowSession = "session"
	AgentDeny         = "deny"
)

// agentConfirmTimeout: sin respuesta, la firma se rechaza (el comando del servidor no queda esperando para siempre).
var agentConfirmTimeout = 2 * time.Minute

var (
	errAgentDenied  = errors.New("osat: la persona no permitió usar la clave")
	errAgentRefused = errors.New("osat: el servidor no puede cambiar las claves del agente")
)

// askAgent emite "agent:confirm" y espera la respuesta (AnswerAgent). Sin respuesta, rechaza.
func (m *Manager) askAgent(req AgentRequest) string {
	req.ID = uuid.NewString()
	ch := make(chan []string, 1)
	m.mu.Lock()
	m.prompts[req.ID] = ch
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.prompts, req.ID)
		m.mu.Unlock()
	}()
	m.emit("agent:confirm", req)
	select {
	case ans := <-ch:
		if len(ans) == 1 && (ans[0] == AgentAllowOnce || ans[0] == AgentAllowSession) {
			return ans[0]
		}
	case <-time.After(agentConfirmTimeout):
	}
	return AgentDeny
}

// AnswerAgent entrega la respuesta a un "agent:confirm": AgentAllowOnce, AgentAllowSession o AgentDeny.
func (m *Manager) AnswerAgent(id, decision string) { m.AnswerPrompt(id, []string{decision}) }

// allowSign pregunta (si hace falta) si el servidor de s puede firmar con key. Las preguntas de una conexión van
// de a una: si la primera se permite hasta cerrar la conexión, las que esperaban pasan sin preguntar.
func (s *sharedClient) allowSign(key ssh.PublicKey, comment string) bool {
	s.agentAskMu.Lock()
	defer s.agentAskMu.Unlock()
	s.mu.Lock()
	all, ask, name, host := s.agentAll, s.agentAsk, s.agentName, s.agentHost
	s.mu.Unlock()
	if all {
		return true
	}
	if ask == nil {
		return false
	}
	if comment == "" {
		comment = key.Type()
	}
	d := ask(AgentRequest{Name: name, Host: host, Key: comment, Fingerprint: ssh.FingerprintSHA256(key)})
	slog.Info("reenvío del agente: firma", "host", host, "fingerprint", ssh.FingerprintSHA256(key), "decision", d)
	if d == AgentAllowSession {
		s.mu.Lock()
		s.agentAll = true
		s.mu.Unlock()
	}
	return d != AgentDeny
}

// confirmAgent es el agente de esta PC tal como lo ve el servidor: lista las claves, firma solo con permiso y no
// deja cambiar nada.
type confirmAgent struct {
	ag    agent.Agent
	allow func(key ssh.PublicKey, comment string) bool
}

func (a *confirmAgent) List() ([]*agent.Key, error) { return a.ag.List() }

func (a *confirmAgent) comment(key ssh.PublicKey) string {
	keys, err := a.ag.List()
	if err != nil {
		return ""
	}
	want := key.Marshal()
	for _, k := range keys {
		if bytes.Equal(k.Marshal(), want) {
			return k.Comment
		}
	}
	return ""
}

func (a *confirmAgent) Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error) {
	if !a.allow(key, a.comment(key)) {
		return nil, errAgentDenied
	}
	return a.ag.Sign(key, data)
}

func (a *confirmAgent) SignWithFlags(key ssh.PublicKey, data []byte, flags agent.SignatureFlags) (*ssh.Signature, error) {
	if !a.allow(key, a.comment(key)) {
		return nil, errAgentDenied
	}
	if ext, ok := a.ag.(agent.ExtendedAgent); ok {
		return ext.SignWithFlags(key, data, flags)
	}
	if flags != 0 { // rsa-sha2-256/512: sin SignWithFlags, el agente firmaría con SHA-1
		return nil, errors.New("el agente de esta PC no puede firmar con esos algoritmos")
	}
	return a.ag.Sign(key, data)
}

func (a *confirmAgent) Add(agent.AddedKey) error       { return errAgentRefused }
func (a *confirmAgent) Remove(ssh.PublicKey) error     { return errAgentRefused }
func (a *confirmAgent) RemoveAll() error               { return errAgentRefused }
func (a *confirmAgent) Lock([]byte) error              { return errAgentRefused }
func (a *confirmAgent) Unlock([]byte) error            { return errAgentRefused }
func (a *confirmAgent) Signers() ([]ssh.Signer, error) { return nil, errAgentRefused }

// Extension: las extensiones (session-bind@openssh.com…) no se reenvían al agente de esta PC.
func (a *confirmAgent) Extension(string, []byte) ([]byte, error) {
	return nil, agent.ErrExtensionUnsupported
}
