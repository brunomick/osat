package remote

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"

	"osat/internal/i18n"
	"osat/internal/portfwd"
)

// Kubernetes con un "motor" kubectl que puede correr en tres lugares:
//
//   - local: el kubectl de esta PC con su kubeconfig (un contexto).
//   - bastion: el kubectl de esta PC, pero saliendo por un proxy SOCKS que osat
//     lleva por una conexión SSH guardada (para clusters con el API server privado).
//   - server: el kubectl de un servidor, por SSH (como el reenvío de k8s.go).
//
// Cada pestaña de cluster abre su propio "cluster" (KubeOpen) y lo cierra al
// cerrarse (KubeClose). Todo lo que llega a la línea de comandos se valida antes.

// Tipos de origen.
const (
	KubeLocal   = "local"
	KubeBastion = "bastion"
	KubeServer  = "server"
)

const kubeTimeout = 30 * time.Second

var errNoLocalKubectl = i18n.Err("kube.noKubectl")

// FindKubectl busca kubectl en el PATH y donde lo dejan los instaladores más
// comunes (las apps de macOS no heredan el PATH de la terminal). Variable para los tests.
var FindKubectl = func() (string, error) {
	if p, err := exec.LookPath("kubectl"); err == nil {
		return p, nil
	}
	for _, p := range kubectlCandidates() {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, nil
		}
	}
	return "", errNoLocalKubectl
}

func kubectlCandidates() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		out := []string{filepath.Join(home, ".rd", "bin", "kubectl.exe")}
		if d := os.Getenv("ProgramFiles"); d != "" {
			out = append(out, filepath.Join(d, "Docker", "Docker", "resources", "bin", "kubectl.exe"))
		}
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			out = append(out, filepath.Join(d, "Microsoft", "WinGet", "Links", "kubectl.exe"))
		}
		return out
	case "darwin":
		return []string{"/opt/homebrew/bin/kubectl", "/usr/local/bin/kubectl", filepath.Join(home, ".rd", "bin", "kubectl")}
	default:
		return []string{"/usr/bin/kubectl", "/usr/local/bin/kubectl", "/snap/bin/kubectl", filepath.Join(home, ".local", "bin", "kubectl")}
	}
}

// ---------- validación ----------

var (
	kubeName    = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$`)
	kubeContext = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:@/+=-]{0,252}$`)
	kubeQty     = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?(Ki|Mi|Gi|Ti|k|M|G|T|m)?$`)
)

func validKubeName(s string) bool    { return kubeName.MatchString(s) }
func validKubeContext(s string) bool { return kubeContext.MatchString(s) }

// ---------- el motor ----------

// kubeRunner corre kubectl en algún lado.
type kubeRunner interface {
	// run corre kubectl args y devuelve lo que imprimió (stdout).
	run(ctx context.Context, args ...string) ([]byte, error)
	// stream corre kubectl args y pasa cada línea a line hasta que termina o se cancela ctx.
	stream(ctx context.Context, args []string, line func(string)) error
	close()
}

// localRunner corre el kubectl de esta PC.
type localRunner struct {
	bin        string
	context    string // --context
	kubeconfig string // --kubeconfig (vacío = el de siempre)
	env        []string
	cleanup    []func()
}

func (r *localRunner) args(args []string) []string {
	var base []string
	if r.kubeconfig != "" {
		base = append(base, "--kubeconfig", r.kubeconfig)
	}
	if r.context != "" {
		base = append(base, "--context", r.context)
	}
	return append(base, args...)
}

func (r *localRunner) cmd(ctx context.Context, args []string) *exec.Cmd {
	c := exec.CommandContext(ctx, r.bin, r.args(args)...)
	c.Env = append(os.Environ(), r.env...)
	// Los plugins de login (aws, gke-gcloud-auth-plugin, kubelogin) se buscan en el PATH: sumamos la carpeta de kubectl.
	c.Env = append(c.Env, "PATH="+filepath.Dir(r.bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	hideWindow(c)
	return c
}

func (r *localRunner) run(ctx context.Context, args ...string) ([]byte, error) {
	var out, errOut bytes.Buffer
	c := r.cmd(ctx, args)
	c.Stdout, c.Stderr = &out, &errOut
	err := c.Run()
	if ctx.Err() != nil {
		return nil, i18n.Err("remote.kubectlTookTooLongTo")
	}
	if err != nil {
		return nil, kubeError(errOut.String(), err)
	}
	return out.Bytes(), nil
}

func (r *localRunner) stream(ctx context.Context, args []string, line func(string)) error {
	c := r.cmd(ctx, args)
	var errOut bytes.Buffer
	c.Stderr = &errOut
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	scanLines(out, line)
	err = c.Wait()
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return kubeError(errOut.String(), err)
	}
	return nil
}

func (r *localRunner) close() {
	for _, f := range r.cleanup {
		f()
	}
}

// sshRunner corre el kubectl de un servidor por SSH.
type sshRunner struct {
	shared *sharedClient
	conn   string // nombre de la conexión, para los errores
}

func (r *sshRunner) line(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = kubeQuote(a)
	}
	return "kubectl " + strings.Join(q, " ")
}

func (r *sshRunner) run(ctx context.Context, args ...string) ([]byte, error) {
	out, err := kubectlOut(ctx, r.shared.client, r.line(args))
	return []byte(out), err
}

func (r *sshRunner) stream(ctx context.Context, args []string, line func(string)) error {
	sess, err := r.shared.client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	// Con una PTY, al cerrar la sesión kubectl recibe el aviso y termina en el servidor.
	if err := sess.RequestPty("xterm", 24, 400, ssh.TerminalModes{ssh.ECHO: 0, ssh.OPOST: 0}); err != nil {
		return err
	}
	out, err := sess.StdoutPipe()
	if err != nil {
		return err
	}
	if err := sess.Start(r.line(args)); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			sess.Close()
		case <-done:
		}
	}()
	scanLines(out, line)
	close(done)
	err = sess.Wait()
	if ctx.Err() != nil {
		return nil
	}
	var ee *ssh.ExitError
	if errors.As(err, &ee) && ee.ExitStatus() == 127 {
		return errNoKubectl
	}
	return err
}

func (r *sshRunner) close() { r.shared.release() }

func scanLines(rd io.Reader, line func(string)) {
	sc := bufio.NewScanner(rd)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line(strings.TrimRight(sc.Text(), "\r"))
	}
}

// kubeQuote pone s entre comillas simples para sh.
func kubeQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.=/:,@") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// kubeError traduce lo que dijo kubectl a algo que se entienda.
func kubeError(stderr string, err error) error {
	msg := strings.TrimSpace(stderr)
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "executable file not found") || strings.Contains(low, "exec plugin") && strings.Contains(low, "not found"):
		return i18n.Err("kube.authPluginMissing", shorten(msg))
	case strings.Contains(low, "token has expired") || strings.Contains(low, "expired") && strings.Contains(low, "token") ||
		strings.Contains(low, "unauthorized") || strings.Contains(low, "you must be logged in"):
		return i18n.Err("kube.loginExpired", shorten(msg))
	case strings.Contains(low, "forbidden"):
		return i18n.Err("kube.forbidden", shorten(msg))
	case strings.Contains(low, "unable to connect to the server") || strings.Contains(low, "connection refused") ||
		strings.Contains(low, "i/o timeout") || strings.Contains(low, "no such host"):
		return i18n.Err("kube.unreachable", shorten(msg))
	}
	if msg != "" {
		return errors.New(shorten(msg))
	}
	return err
}

// ---------- contextos del kubeconfig ----------

// KubeContext es un contexto del kubeconfig de esta PC. Nunca lleva credenciales.
type KubeContext struct {
	Name      string `json:"name"`
	Cluster   string `json:"cluster"`
	Server    string `json:"server"`
	Namespace string `json:"namespace"`
	User      string `json:"user"`
	Current   bool   `json:"current"`
	// Prod: parece (o se marcó como) producción.
	Prod bool `json:"prod"`
	// Via: id de la conexión SSH por la que se llega (bastión). Vacío = directo.
	Via string `json:"via,omitempty"`
}

// KubeContexts es lo que muestra la barra lateral.
type KubeContexts struct {
	Contexts []KubeContext `json:"contexts"`
	// Servers: conexiones SSH agregadas como cluster (su kubectl).
	Servers []KubeServerEntry `json:"servers"`
	// Kubectl: dónde está el kubectl de esta PC (vacío = no está).
	Kubectl string `json:"kubectl"`
	// Error: por qué no se pudo leer el kubeconfig (si hay kubectl).
	Error string `json:"error,omitempty"`
}

type KubeServerEntry struct {
	ConnID string `json:"connId"`
	Name   string `json:"name"`
	Prod   bool   `json:"prod"`
}

var prodName = regexp.MustCompile(`(?i)(^|[^a-z])(prod|prd|production|produccion|live)([^a-z]|$)`)

// looksProd: el nombre sugiere producción.
func looksProd(name string) bool { return prodName.MatchString(name) }

// parseKubeconfig lee la salida de `kubectl config view -o json` (que oculta los datos sensibles).
func parseKubeconfig(raw []byte) ([]KubeContext, error) {
	var cfg struct {
		Current  string `json:"current-context"`
		Clusters []struct {
			Name    string `json:"name"`
			Cluster struct {
				Server string `json:"server"`
			} `json:"cluster"`
		} `json:"clusters"`
		Contexts []struct {
			Name    string `json:"name"`
			Context struct {
				Cluster   string `json:"cluster"`
				Namespace string `json:"namespace"`
				User      string `json:"user"`
			} `json:"context"`
		} `json:"contexts"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	servers := map[string]string{}
	for _, c := range cfg.Clusters {
		servers[c.Name] = c.Cluster.Server
	}
	out := make([]KubeContext, 0, len(cfg.Contexts))
	for _, c := range cfg.Contexts {
		out = append(out, KubeContext{
			Name: c.Name, Cluster: c.Context.Cluster, Server: servers[c.Context.Cluster],
			Namespace: c.Context.Namespace, User: c.Context.User, Current: c.Name == cfg.Current,
			Prod: looksProd(c.Name) || looksProd(c.Context.Cluster),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ---------- ajustes (kube.json) ----------

// KubeSettings: lo que osat recuerda de los clusters. No hay secretos.
type KubeSettings struct {
	Kubeconfig string                     `json:"kubeconfig,omitempty"`
	Contexts   map[string]KubeContextPref `json:"contexts,omitempty"`
	Servers    []string                   `json:"servers,omitempty"` // conexiones SSH agregadas como cluster
	ServerProd map[string]bool            `json:"serverProd,omitempty"`
}

type KubeContextPref struct {
	Via  string `json:"via,omitempty"`
	Prod *bool  `json:"prod,omitempty"`
}

// ---------- Kube ----------

// Kube maneja los clusters abiertos. Lo crea App con NewKube.
type Kube struct {
	m    *Manager
	path string

	mu       sync.Mutex
	settings KubeSettings
	clusters map[string]*kubeCluster
	logs     map[string]context.CancelFunc
	fwds     map[string]*kubeFwd
}

type kubeCluster struct {
	id      string
	kind    string
	context string
	connID  string
	title   string
	prod    bool
	shared  bool
	r       kubeRunner
	// para abrir terminales: el binario local y su entorno, o la conexión SSH.
	local  *localRunner
	ssh    *sharedClient
	sshCon string
}

// NewKube arma el manejador con los ajustes guardados en path (kube.json).
func NewKube(m *Manager, path string) *Kube {
	k := &Kube{m: m, path: path, clusters: map[string]*kubeCluster{}, logs: map[string]context.CancelFunc{}, fwds: map[string]*kubeFwd{}}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &k.settings); err != nil {
			slog.Warn("kubernetes: kube.json no se pudo interpretar", "err", err)
		}
	}
	return k
}

func (k *Kube) saveLocked() error {
	b, err := json.MarshalIndent(k.settings, "", "  ")
	if err != nil {
		return err
	}
	tmp := k.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, k.path)
}

// Contexts lista los contextos del kubeconfig de esta PC y los servidores agregados.
func (k *Kube) Contexts() KubeContexts {
	k.mu.Lock()
	set := k.settings
	k.mu.Unlock()
	res := KubeContexts{Contexts: []KubeContext{}, Servers: []KubeServerEntry{}}
	for _, id := range set.Servers {
		if c, ok := k.m.store.Get(id); ok {
			res.Servers = append(res.Servers, KubeServerEntry{ConnID: id, Name: c.Name, Prod: set.ServerProd[id] || looksProd(c.Name)})
		}
	}
	bin, err := FindKubectl()
	if err != nil {
		return res
	}
	res.Kubectl = bin
	r := &localRunner{bin: bin, kubeconfig: set.Kubeconfig}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := r.run(ctx, "config", "view", "-o", "json")
	if err != nil {
		res.Error = err.Error()
		return res
	}
	list, err := parseKubeconfig(raw)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	for i := range list {
		if p, ok := set.Contexts[list[i].Name]; ok {
			list[i].Via = p.Via
			if p.Prod != nil {
				list[i].Prod = *p.Prod
			}
		}
	}
	res.Contexts = list
	return res
}

// SetContextPrefs guarda por dónde se llega a un contexto (bastión) y si es producción.
func (k *Kube) SetContextPrefs(name, via string, prod bool) error {
	if !validKubeContext(name) {
		return i18n.Err("kube.badName", name)
	}
	if via != "" {
		if _, ok := k.m.store.Get(via); !ok {
			return newErr(CodeConnGone, "conexión inexistente", map[string]string{"connId": via})
		}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.settings.Contexts == nil {
		k.settings.Contexts = map[string]KubeContextPref{}
	}
	p := prod
	k.settings.Contexts[name] = KubeContextPref{Via: via, Prod: &p}
	return k.saveLocked()
}

// SetKubeconfig cambia el kubeconfig que se usa (vacío = el de siempre).
func (k *Kube) SetKubeconfig(path string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.settings.Kubeconfig = strings.TrimSpace(path)
	return k.saveLocked()
}

// Kubeconfig devuelve el kubeconfig elegido (vacío = el de siempre).
func (k *Kube) Kubeconfig() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.settings.Kubeconfig
}

// AddServer agrega (o quita) una conexión SSH como cluster (con su kubectl).
func (k *Kube) AddServer(connID string, add bool, prod bool) error {
	if _, ok := k.m.store.Get(connID); add && !ok {
		return newErr(CodeConnGone, "conexión inexistente", map[string]string{"connId": connID})
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	list := k.settings.Servers[:0:0]
	for _, id := range k.settings.Servers {
		if id != connID {
			list = append(list, id)
		}
	}
	if k.settings.ServerProd == nil {
		k.settings.ServerProd = map[string]bool{}
	}
	delete(k.settings.ServerProd, connID)
	if add {
		list = append(list, connID)
		if prod {
			k.settings.ServerProd[connID] = true
		}
	}
	k.settings.Servers = list
	return k.saveLocked()
}

// KubeOpenRequest: Kind local (Context), bastion (Context + la conexión de Via) o server (ConnectionID).
type KubeOpenRequest struct {
	ConnectRequest
	Kind    string `json:"kind"`
	Context string `json:"context"`
}

// KubeCluster es lo que recibe la pestaña al abrir.
type KubeCluster struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Context    string   `json:"context"`
	Title      string   `json:"title"`
	Prod       bool     `json:"prod"`
	Namespace  string   `json:"namespace"`
	Namespaces []string `json:"namespaces"`
}

// Open conecta con un cluster y lista sus namespaces.
func (k *Kube) Open(req KubeOpenRequest) (KubeCluster, error) {
	cl := &kubeCluster{id: uuid.NewString(), kind: req.Kind, context: req.Context}
	switch req.Kind {
	case KubeLocal, KubeBastion:
		if !validKubeContext(req.Context) {
			return KubeCluster{}, i18n.Err("kube.badName", req.Context)
		}
		bin, err := FindKubectl()
		if err != nil {
			return KubeCluster{}, err
		}
		ctxs := k.Contexts()
		var found *KubeContext
		for i := range ctxs.Contexts {
			if ctxs.Contexts[i].Name == req.Context {
				found = &ctxs.Contexts[i]
			}
		}
		if found == nil {
			return KubeCluster{}, i18n.Err("kube.noContext", req.Context)
		}
		lr := &localRunner{bin: bin, context: req.Context, kubeconfig: k.Kubeconfig()}
		cl.title, cl.prod = req.Context, found.Prod
		if req.Kind == KubeBastion {
			if found.Via == "" {
				return KubeCluster{}, i18n.Err("kube.noBastion")
			}
			req.ConnectionID = found.Via
			client, c, err := k.m.dial(req.ConnectRequest)
			if err != nil {
				return KubeCluster{}, err
			}
			ln, err := portfwd.ListenSOCKS(0, sshDialAddr(client))
			if err != nil {
				client.Close()
				return KubeCluster{}, err
			}
			proxy := fmt.Sprintf("socks5://127.0.0.1:%d", ln.Port())
			lr.env = []string{"HTTPS_PROXY=" + proxy, "HTTP_PROXY=" + proxy, "NO_PROXY=", "no_proxy="}
			lr.cleanup = []func(){ln.Close, func() { client.Close() }}
			cl.connID = c.ID
			slog.Info("kubernetes: abierto por bastión", "context", req.Context, "via", c.Name)
		} else {
			slog.Info("kubernetes: abierto", "context", req.Context)
		}
		cl.r, cl.local = lr, lr
	case KubeServer:
		client, c, err := k.m.dial(req.ConnectRequest)
		if err != nil {
			return KubeCluster{}, err
		}
		sh := newSharedClient(client)
		cl.r = &sshRunner{shared: sh, conn: c.Name}
		cl.ssh, cl.sshCon, cl.connID = sh, c.ID, c.ID
		k.mu.Lock()
		cl.prod = k.settings.ServerProd[c.ID] || looksProd(c.Name)
		k.mu.Unlock()
		cl.title = c.Name
		slog.Info("kubernetes: abierto con el kubectl del servidor", "conn", c.Name)
	default:
		return KubeCluster{}, i18n.Err("kube.badKind", req.Kind)
	}
	ns, err := k.namespaces(cl)
	if err != nil {
		cl.r.close()
		return KubeCluster{}, err
	}
	k.mu.Lock()
	k.clusters[cl.id] = cl
	k.mu.Unlock()
	return KubeCluster{ID: cl.id, Kind: cl.kind, Context: cl.context, Title: cl.title, Prod: cl.prod, Namespace: ns.Current, Namespaces: ns.Names}, nil
}

func (k *Kube) namespaces(cl *kubeCluster) (K8sNamespaces, error) {
	ctx, cancel := context.WithTimeout(context.Background(), kubeTimeout)
	defer cancel()
	res := K8sNamespaces{Current: "default"}
	if out, err := cl.r.run(ctx, "config", "view", "--minify", "-o", "jsonpath={..namespace}"); err == nil && strings.TrimSpace(string(out)) != "" {
		res.Current = strings.TrimSpace(string(out))
	}
	out, err := cl.r.run(ctx, "get", "namespaces", "-o", "json")
	if err != nil {
		// Sin permiso para listar namespaces: se trabaja con el del contexto.
		if strings.Contains(strings.ToLower(err.Error()), "forbidden") || strings.Contains(strings.ToLower(err.Error()), "permiso") {
			res.Names = []string{res.Current}
			return res, nil
		}
		return res, err
	}
	res.Names, err = parseNamespaces(string(out))
	return res, err
}

func (k *Kube) get(id string) (*kubeCluster, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	cl, ok := k.clusters[id]
	if !ok {
		return nil, i18n.Err("kube.closed")
	}
	return cl, nil
}

// Close cierra el cluster de una pestaña y todo lo que abrió (logs, reenvíos).
func (k *Kube) Close(id string) {
	k.mu.Lock()
	cl, ok := k.clusters[id]
	delete(k.clusters, id)
	var stops []func()
	for lid, cancel := range k.logs {
		if strings.HasPrefix(lid, id+":") {
			stops = append(stops, cancel)
			delete(k.logs, lid)
		}
	}
	for fid, f := range k.fwds {
		if f.cluster == id {
			stops = append(stops, f.stop)
			delete(k.fwds, fid)
		}
	}
	k.mu.Unlock()
	for _, s := range stops {
		s()
	}
	if ok {
		cl.r.close()
	}
}

// CloseAll cierra todo (al salir de osat).
func (k *Kube) CloseAll() {
	k.mu.Lock()
	ids := make([]string, 0, len(k.clusters))
	for id := range k.clusters {
		ids = append(ids, id)
	}
	k.mu.Unlock()
	for _, id := range ids {
		k.Close(id)
	}
}

// SetShared comparte (o deja de compartir) el cluster con Claude Code.
func (k *Kube) SetShared(id string, on bool) error {
	cl, err := k.get(id)
	if err != nil {
		return err
	}
	k.mu.Lock()
	cl.shared = on
	k.mu.Unlock()
	slog.Info("kubernetes: compartido con Claude", "cluster", cl.title, "on", on)
	return nil
}

// runJSON corre kubectl y decodifica la salida JSON en v.
func (k *Kube) runJSON(cl *kubeCluster, v any, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), kubeTimeout)
	defer cancel()
	out, err := cl.r.run(ctx, args...)
	if err != nil {
		return err
	}
	return json.Unmarshal(out, v)
}
