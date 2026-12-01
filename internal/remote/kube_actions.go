package remote

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"osat/internal/i18n"
)

// Acciones sobre un cluster. Son pocas y cerradas (no hay "aplicar YAML"): así
// se pueden explicar, mostrar el comando exacto antes de correrlo y validar
// cada parámetro. Claude solo puede proponerlas; las corre la persona.

// KubeAction es una acción pedida (o propuesta por Claude).
type KubeAction struct {
	Action    string `json:"action"` // restart | undo | scale | memory | runCron | deletePod
	Namespace string `json:"namespace"`
	Target    string `json:"target"` // "deployment/api", "cronjob/x", "pod/y"
	Container string `json:"container,omitempty"`
	Replicas  int    `json:"replicas,omitempty"`
	Memory    string `json:"memory,omitempty"` // "1Gi"
	Revision  int    `json:"revision,omitempty"`
	// Reason: por qué la propone Claude (solo en propuestas).
	Reason string `json:"reason,omitempty"`
}

// args arma los argumentos de kubectl, validando todo.
func (a KubeAction) args() ([]string, error) {
	if !validKubeName(a.Namespace) {
		return nil, i18n.Err("remote.invalidNamespaceQ", a.Namespace)
	}
	kind, name, ok := strings.Cut(a.Target, "/")
	if !ok || !validKubeName(name) {
		return nil, i18n.Err("kube.badName", a.Target)
	}
	ns := []string{"-n", a.Namespace}
	workload := kind == "deployment" || kind == "statefulset" || kind == "daemonset"
	switch a.Action {
	case "restart":
		if !workload {
			return nil, i18n.Err("kube.badAction", a.Action, a.Target)
		}
		return append([]string{"rollout", "restart", a.Target}, ns...), nil
	case "undo":
		if !workload {
			return nil, i18n.Err("kube.badAction", a.Action, a.Target)
		}
		out := []string{"rollout", "undo", a.Target}
		if a.Revision > 0 {
			out = append(out, "--to-revision="+strconv.Itoa(a.Revision))
		}
		return append(out, ns...), nil
	case "scale":
		if kind != "deployment" && kind != "statefulset" {
			return nil, i18n.Err("kube.badAction", a.Action, a.Target)
		}
		if a.Replicas < 0 || a.Replicas > 100 {
			return nil, i18n.Err("kube.badReplicas", a.Replicas)
		}
		return append([]string{"scale", a.Target, "--replicas=" + strconv.Itoa(a.Replicas)}, ns...), nil
	case "memory":
		if !workload {
			return nil, i18n.Err("kube.badAction", a.Action, a.Target)
		}
		if !kubeQty.MatchString(a.Memory) || !validKubeName(a.Container) {
			return nil, i18n.Err("kube.badMemory", a.Memory)
		}
		return append([]string{"set", "resources", a.Target, "-c", a.Container, "--limits=memory=" + a.Memory}, ns...), nil
	case "runCron":
		if kind != "cronjob" {
			return nil, i18n.Err("kube.badAction", a.Action, a.Target)
		}
		job := name
		if len(job) > 40 {
			job = job[:40]
		}
		job = strings.TrimRight(job, "-.") + "-manual-" + strconv.FormatInt(time.Now().Unix()%1000000, 10)
		return append([]string{"create", "job", job, "--from=" + a.Target}, ns...), nil
	case "deletePod":
		if kind != "pod" {
			return nil, i18n.Err("kube.badAction", a.Action, a.Target)
		}
		return append([]string{"delete", "pod", name, "--wait=false"}, ns...), nil
	}
	return nil, i18n.Err("kube.badAction", a.Action, a.Target)
}

// ActionPreview devuelve el comando exacto que se va a correr.
func (k *Kube) ActionPreview(id string, a KubeAction) (string, error) {
	cl, err := k.get(id)
	if err != nil {
		return "", err
	}
	args, err := a.args()
	if err != nil {
		return "", err
	}
	return cl.commandLine(args), nil
}

// commandLine es cómo lo escribiría la persona en una terminal.
func (cl *kubeCluster) commandLine(args []string) string {
	q := make([]string, 0, len(args)+2)
	q = append(q, "kubectl")
	if cl.kind != KubeServer && cl.context != "" {
		q = append(q, "--context", kubeQuote(cl.context))
	}
	for _, a := range args {
		q = append(q, kubeQuote(a))
	}
	return strings.Join(q, " ")
}

// ActionRun corre la acción y devuelve lo que dijo kubectl.
func (k *Kube) ActionRun(id string, a KubeAction) (string, error) {
	cl, err := k.get(id)
	if err != nil {
		return "", err
	}
	args, err := a.args()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), kubeTimeout)
	defer cancel()
	out, err := cl.r.run(ctx, args...)
	slog.Info("kubernetes: acción", "cluster", cl.title, "action", a.Action, "target", a.Target, "ns", a.Namespace, "err", err)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// KubeRevision es una versión anterior de un Deployment (para volver atrás).
type KubeRevision struct {
	Revision int    `json:"revision"`
	Image    string `json:"image"`
	Created  string `json:"created"`
	Current  bool   `json:"current"`
}

// Revisions lista las versiones de un Deployment, de la más nueva a la más vieja.
func (k *Kube) Revisions(id, ns, name string) ([]KubeRevision, error) {
	cl, err := k.get(id)
	if err != nil {
		return nil, err
	}
	if !validKubeName(ns) || !validKubeName(name) {
		return nil, i18n.Err("kube.badName", name)
	}
	var l kList
	if err := k.runJSON(cl, &l, "get", "replicasets", "-n", ns, "-o", "json"); err != nil {
		return nil, err
	}
	var d kObject
	if err := k.runJSON(cl, &d, "get", "deployment/"+name, "-n", ns, "-o", "json"); err != nil {
		return nil, err
	}
	return revisionsOf(l.Items, name, d.Metadata.Annotations["deployment.kubernetes.io/revision"]), nil
}

func revisionsOf(rss []kObject, deploy, current string) []KubeRevision {
	out := []KubeRevision{}
	for _, rs := range rss {
		owned := false
		for _, o := range rs.Metadata.OwnerReferences {
			if o.Kind == "Deployment" && o.Name == deploy {
				owned = true
			}
		}
		if !owned {
			continue
		}
		rev, _ := strconv.Atoi(rs.Metadata.Annotations["deployment.kubernetes.io/revision"])
		img := ""
		if len(rs.Spec.Template.Spec.Containers) > 0 {
			img = rs.Spec.Template.Spec.Containers[0].Image
		}
		out = append(out, KubeRevision{Revision: rev, Image: img, Created: rs.Metadata.CreationTimestamp, Current: fmt.Sprint(rev) == current})
	}
	sortRevisions(out)
	return out
}

func sortRevisions(r []KubeRevision) {
	for i := 1; i < len(r); i++ {
		for j := i; j > 0 && r[j].Revision > r[j-1].Revision; j-- {
			r[j], r[j-1] = r[j-1], r[j]
		}
	}
}
