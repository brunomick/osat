package remote

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

// fakeRunner contesta como kubectl según el comando.
type fakeRunner struct {
	mu    sync.Mutex
	calls []string
	reply func(args []string) (string, error)
}

func (f *fakeRunner) run(_ context.Context, args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, strings.Join(args, " "))
	f.mu.Unlock()
	out, err := f.reply(args)
	return []byte(out), err
}

func (f *fakeRunner) stream(ctx context.Context, args []string, line func(string)) error {
	out, err := f.run(ctx, args...)
	for _, l := range strings.Split(string(out), "\n") {
		line(l)
	}
	return err
}

func (f *fakeRunner) close() {}

func newTestKube(t *testing.T, shared bool) (*Kube, *fakeRunner, *[]any) {
	t.Helper()
	var mu sync.Mutex
	var events []any
	m := &Manager{emit: func(ev string, data ...interface{}) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, ev)
		events = append(events, data...)
	}}
	fr := &fakeRunner{reply: func(args []string) (string, error) {
		line := strings.Join(args, " ")
		switch {
		case strings.HasPrefix(line, "config view --minify"):
			return "pagos", nil
		case strings.HasPrefix(line, "get namespaces"):
			return `{"items":[{"metadata":{"name":"pagos"}}]}`, nil
		case strings.HasPrefix(line, "describe"):
			return "Containers:\n  w:\n    Environment:\n      DB_PASSWORD:  hunter2\n", nil
		case strings.HasPrefix(line, "logs"):
			return "conectando con password=hunter2\nlisto", nil
		case strings.HasPrefix(line, "get "):
			return kubeFixture, nil
		}
		return "", nil
	}}
	k := &Kube{m: m, clusters: map[string]*kubeCluster{}, logs: map[string]context.CancelFunc{}, fwds: map[string]*kubeFwd{}}
	k.clusters["c1"] = &kubeCluster{id: "c1", kind: KubeLocal, context: "prod-eks", title: "prod-eks", prod: true, shared: shared, r: fr}
	return k, fr, &events
}

func call(t *testing.T, k *Kube, tool string, args map[string]any) (string, error) {
	t.Helper()
	b, _ := json.Marshal(args)
	return k.ClusterCall(tool, b)
}

func TestClusterCallNeedsSharing(t *testing.T) {
	k, fr, _ := newTestKube(t, false)
	out, err := call(t, k, "k8s_list_clusters", nil)
	if err != nil || !strings.Contains(out, "No clusters are shared") {
		t.Fatalf("lista sin compartir: %q %v", out, err)
	}
	if _, err := call(t, k, "k8s_overview", map[string]any{"cluster": "c1"}); err == nil || !strings.Contains(err.Error(), "not shared") {
		t.Fatalf("un cluster sin compartir no se puede mirar: %v", err)
	}
	if len(fr.calls) != 0 {
		t.Fatalf("no debería haber corrido kubectl: %v", fr.calls)
	}
}

func TestClusterCallTools(t *testing.T) {
	k, fr, events := newTestKube(t, true)
	out, err := call(t, k, "k8s_list_clusters", nil)
	if err != nil || !strings.Contains(out, "id=c1") || !strings.Contains(out, "[PRODUCTION]") || !strings.Contains(out, "current namespace: pagos") {
		t.Fatalf("lista: %q %v", out, err)
	}
	out, err = call(t, k, "k8s_overview", map[string]any{"cluster": "c1"})
	if err != nil || !strings.Contains(out, `"code": "oom"`) || strings.Contains(out, "hunter2") {
		t.Fatalf("overview: %v %s", err, out)
	}
	out, err = call(t, k, "k8s_describe", map[string]any{"cluster": "c1", "target": "pod/worker-5b8d-q"})
	if err != nil || strings.Contains(out, "hunter2") || !strings.Contains(out, hidden) {
		t.Fatalf("describe: %q %v", out, err)
	}
	if _, err := call(t, k, "k8s_describe", map[string]any{"cluster": "c1", "target": "secret/db"}); err == nil {
		t.Fatal("no se pueden describir Secrets")
	}
	out, err = call(t, k, "k8s_logs", map[string]any{"cluster": "c1", "target": "pod/worker-5b8d-q", "previous": true})
	if err != nil || strings.Contains(out, "hunter2") || !strings.Contains(out, "listo") {
		t.Fatalf("logs: %q %v", out, err)
	}
	out, err = call(t, k, "k8s_scan", map[string]any{"cluster": "c1"})
	if err != nil || !strings.Contains(out, "secretInEnv") || strings.Contains(out, "hunter2") {
		t.Fatalf("scan: %v %s", err, out)
	}
	// Proponer no corre nada: llega a la pestaña como evento, con el comando exacto.
	before := len(fr.calls)
	out, err = call(t, k, "k8s_propose_change", map[string]any{"cluster": "c1", "action": "memory", "target": "deployment/worker", "container": "worker", "memory": "1Gi",
		"reason": "Se queda sin memoria desde la versión 2.15.0"})
	if err != nil || !strings.Contains(out, "kubectl --context prod-eks set resources deployment/worker -c worker --limits=memory=1Gi -n pagos") {
		t.Fatalf("propuesta: %q %v", out, err)
	}
	for _, c := range fr.calls[before:] {
		if strings.HasPrefix(c, "set ") {
			t.Fatalf("la propuesta corrió el cambio: %s", c)
		}
	}
	found := false
	for i, e := range *events {
		if e == "kube:proposal:c1" {
			p := (*events)[i+1].(KubeProposal)
			found = p.Action.Memory == "1Gi" && p.Action.Reason != ""
		}
	}
	if !found {
		t.Fatalf("no llegó la propuesta: %v", *events)
	}
	if _, err := call(t, k, "k8s_propose_change", map[string]any{"cluster": "c1", "action": "memory", "target": "deployment/worker", "container": "worker", "memory": "1Gi; rm -rf /", "reason": "una razón larga"}); err == nil {
		t.Fatal("una propuesta inválida se rechaza")
	}
	if _, err := call(t, k, "k8s_propose_change", map[string]any{"cluster": "c1", "action": "restart", "target": "deployment/api"}); err == nil {
		t.Fatal("una propuesta sin razón se rechaza")
	}
}
