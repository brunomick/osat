package remote

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// Herramientas k8s_* del puente con Claude Code (internal/bridge/kube.go). Solo
// ven los clusters compartidos desde su pestaña, y nunca cambian nada: una
// propuesta llega a la pestaña como evento "kube:proposal:<cluster>".

// KubeProposal es una acción que propuso Claude, con el comando exacto.
type KubeProposal struct {
	ID      string     `json:"id"`
	Action  KubeAction `json:"action"`
	Command string     `json:"command"`
	At      string     `json:"at"`
}

func (k *Kube) shared(id string) (*kubeCluster, error) {
	cl, err := k.get(id)
	k.mu.Lock()
	ok := err == nil && cl.shared
	k.mu.Unlock()
	if !ok {
		return nil, errors.New("that cluster is not shared: use k8s_list_clusters and ask the user to share the cluster from its osat tab")
	}
	return cl, nil
}

// ClusterCall implementa bridge.Clusters.
func (k *Kube) ClusterCall(tool string, raw json.RawMessage) (string, error) {
	var a struct {
		Cluster   string `json:"cluster"`
		Namespace string `json:"namespace"`
		Target    string `json:"target"`
		Container string `json:"container"`
		Previous  bool   `json:"previous"`
		Tail      int    `json:"tail"`
		Hours     int    `json:"hours"`
		Action    string `json:"action"`
		Replicas  int    `json:"replicas"`
		Memory    string `json:"memory"`
		Revision  int    `json:"revision"`
		Reason    string `json:"reason"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}
	}
	if tool == "k8s_list_clusters" {
		return k.listShared(), nil
	}
	cl, err := k.shared(a.Cluster)
	if err != nil {
		return "", err
	}
	if a.Namespace == "" {
		ns, err := k.namespaces(cl)
		if err != nil {
			return "", err
		}
		a.Namespace = ns.Current
	}
	slog.Info("kubernetes: herramienta de Claude", "tool", tool, "cluster", cl.title, "ns", a.Namespace, "target", a.Target)
	switch tool {
	case "k8s_overview":
		ov, err := k.Overview(cl.id, a.Namespace)
		if err != nil {
			return "", err
		}
		return toJSON(ov)
	case "k8s_describe":
		return k.describe(cl, a.Namespace, a.Target)
	case "k8s_logs":
		tail := a.Tail
		if tail <= 0 {
			tail = 200
		}
		tail = min(tail, 2000)
		out, err := k.logsText(cl, KubeLogRequest{Namespace: a.Namespace, Target: a.Target, Container: a.Container, Previous: a.Previous, Tail: tail})
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(out) == "" {
			return "(no log lines)", nil
		}
		return out, nil
	case "k8s_changes":
		ch, err := k.Changes(cl.id, a.Namespace, a.Hours)
		if err != nil {
			return "", err
		}
		return toJSON(ch)
	case "k8s_scan":
		sc, err := k.Scan(cl.id, a.Namespace)
		if err != nil {
			return "", err
		}
		return toJSON(sc)
	case "k8s_propose_change":
		if len(strings.TrimSpace(a.Reason)) < 10 {
			return "", errors.New("reason is required: explain to the user in plain language what you found and why this fixes it")
		}
		act := KubeAction{Action: a.Action, Namespace: a.Namespace, Target: a.Target, Container: a.Container, Replicas: a.Replicas, Memory: a.Memory, Revision: a.Revision, Reason: strings.TrimSpace(a.Reason)}
		args, err := act.args()
		if err != nil {
			return "", err
		}
		p := KubeProposal{ID: fmt.Sprintf("%d", nowNano()), Action: act, Command: cl.commandLine(args), At: nowRFC3339()}
		k.m.emit("kube:proposal:"+cl.id, p)
		return "Proposed. The user sees it in the osat cluster tab with your reason and this command, and decides whether to run it:\n" + p.Command, nil
	}
	return "", fmt.Errorf("unknown tool %s", tool)
}

func (k *Kube) listShared() string {
	k.mu.Lock()
	var list []*kubeCluster
	for _, cl := range k.clusters {
		if cl.shared {
			list = append(list, cl)
		}
	}
	k.mu.Unlock()
	if len(list) == 0 {
		return "No clusters are shared. Ask the user to open the cluster in osat and turn on sharing with Claude in its tab."
	}
	var b strings.Builder
	for _, cl := range list {
		ns, err := k.namespaces(cl)
		fmt.Fprintf(&b, "id=%s  %s", cl.id, cl.title)
		if cl.prod {
			b.WriteString("  [PRODUCTION]")
		}
		if err == nil {
			fmt.Fprintf(&b, "  current namespace: %s  namespaces: %s", ns.Current, strings.Join(ns.Names, ", "))
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func toJSON(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", " ")
	return string(b), err
}

func nowNano() int64     { return time.Now().UnixNano() }
func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
