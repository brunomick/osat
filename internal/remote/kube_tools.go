package remote

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"osat/internal/applog"
	"osat/internal/i18n"
)

// ---------- logs ----------

// KubeLogRequest: Target "pod/x" (un pod, Container opcional) o "deployment/x",
// "statefulset/x", "daemonset/x" (todos sus pods, con el nombre del pod adelante).
type KubeLogRequest struct {
	Namespace string `json:"namespace"`
	Target    string `json:"target"`
	Container string `json:"container,omitempty"`
	Previous  bool   `json:"previous,omitempty"`
	Follow    bool   `json:"follow,omitempty"`
	Tail      int    `json:"tail,omitempty"`
}

func (k *Kube) logArgs(cl *kubeCluster, req KubeLogRequest) ([]string, error) {
	if !validKubeName(req.Namespace) {
		return nil, i18n.Err("remote.invalidNamespaceQ", req.Namespace)
	}
	kind, name, ok := strings.Cut(req.Target, "/")
	if !ok || !validKubeName(name) || (req.Container != "" && !validKubeName(req.Container)) {
		return nil, i18n.Err("kube.badName", req.Target)
	}
	tail := req.Tail
	if tail <= 0 || tail > 5000 {
		tail = 500
	}
	args := []string{"logs", "-n", req.Namespace, "--tail=" + strconv.Itoa(tail)}
	switch kind {
	case "pod":
		args = append(args, name)
		if req.Container != "" {
			args = append(args, "-c", req.Container)
		} else {
			args = append(args, "--all-containers")
		}
	case "deployment", "statefulset", "daemonset", "job":
		var o kObject
		if err := k.runJSON(cl, &o, "get", req.Target, "-n", req.Namespace, "-o", "json"); err != nil {
			return nil, err
		}
		sel := o.Spec.Selector.MatchLabels
		if len(sel) == 0 {
			return nil, i18n.Err("kube.noSelector", req.Target)
		}
		keys := make([]string, 0, len(sel))
		for k := range sel {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + "=" + sel[k]
		}
		args = append(args, "-l", strings.Join(parts, ","), "--prefix", "--all-containers", "--max-log-requests=20")
	default:
		return nil, i18n.Err("kube.badName", req.Target)
	}
	if req.Previous {
		args = append(args, "--previous")
	}
	if req.Follow {
		args = append(args, "-f")
	}
	return args, nil
}

// LogsStart empieza a mandar los logs como eventos "kube:log:<id>" (un arreglo de líneas
// cada tanto) y "kube:logend:<id>" (con el error, si lo hubo). Devuelve el id.
func (k *Kube) LogsStart(id string, req KubeLogRequest) (string, error) {
	cl, err := k.get(id)
	if err != nil {
		return "", err
	}
	args, err := k.logArgs(cl, req)
	if err != nil {
		return "", err
	}
	lid := id + ":" + uuid.NewString()[:8]
	ctx, cancel := context.WithCancel(context.Background())
	k.mu.Lock()
	k.logs[lid] = cancel
	k.mu.Unlock()
	go func() {
		defer applog.Recover("kubernetes: logs")
		var mu sync.Mutex
		var batch []string
		flush := func() {
			mu.Lock()
			b := batch
			batch = nil
			mu.Unlock()
			if len(b) > 0 {
				k.m.emit("kube:log:"+lid, b)
			}
		}
		tick := time.NewTicker(150 * time.Millisecond)
		done := make(chan struct{})
		go func() {
			for {
				select {
				case <-tick.C:
					flush()
				case <-done:
					return
				}
			}
		}()
		err := cl.r.stream(ctx, args, func(s string) {
			mu.Lock()
			batch = append(batch, s)
			mu.Unlock()
		})
		tick.Stop()
		close(done)
		flush()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		k.m.emit("kube:logend:"+lid, msg)
		k.mu.Lock()
		delete(k.logs, lid)
		k.mu.Unlock()
	}()
	return lid, nil
}

// LogsStop corta unos logs.
func (k *Kube) LogsStop(lid string) {
	k.mu.Lock()
	cancel := k.logs[lid]
	delete(k.logs, lid)
	k.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// logsText devuelve los logs como texto (para Claude), con los secretos tapados.
func (k *Kube) logsText(cl *kubeCluster, req KubeLogRequest) (string, error) {
	req.Follow = false
	args, err := k.logArgs(cl, req)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), kubeTimeout)
	defer cancel()
	out, err := cl.r.run(ctx, args...)
	if err != nil {
		return "", err
	}
	return RedactSecrets(string(out)), nil
}

// ---------- secretos ----------

var (
	secretKV   = regexp.MustCompile(`(?i)((?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|authorization|credentials?)["']?\s*[:=]\s*["']?)([^\s"',;&<\[(][^\s"',;&]*)`)
	bearer     = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]{8,}`)
	jwt        = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}`)
	awsKey     = regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)
	urlCreds   = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@]+:)[^@\s/]+@`)
	sensitiveN = regexp.MustCompile(`(?i)(pass|secret|token|key|credential|pwd|auth|cert|dsn|conn)`)
)

const hidden = "[oculto por osat]"

// RedactSecrets tapa lo que parece un secreto en un texto libre (logs). Cubre lo
// conocido, no todo.
func RedactSecrets(s string) string {
	s = bearer.ReplaceAllString(s, "${1}"+hidden)
	s = secretKV.ReplaceAllString(s, "${1}"+hidden)
	s = jwt.ReplaceAllString(s, hidden)
	s = awsKey.ReplaceAllString(s, hidden)
	s = urlCreds.ReplaceAllString(s, "${1}"+hidden+"@")
	return s
}

var envLine = regexp.MustCompile(`^(\s+)([A-Za-z_][A-Za-z0-9_.-]*):(\s+)(.*)$`)

// redactDescribe tapa los valores de las variables de entorno de un `kubectl describe`
// (las que vienen de un Secret o ConfigMap ya se muestran como referencia) y lo demás de RedactSecrets.
func redactDescribe(s string) string {
	lines := strings.Split(s, "\n")
	inEnv, envIndent := false, 0
	for i, l := range lines {
		trimmed := strings.TrimLeft(l, " ")
		indent := len(l) - len(trimmed)
		if strings.HasPrefix(trimmed, "Environment:") {
			inEnv, envIndent = true, indent
			continue
		}
		if inEnv {
			if trimmed == "" || indent <= envIndent {
				inEnv = false
			} else if m := envLine.FindStringSubmatch(l); m != nil {
				v := m[4]
				if !strings.HasPrefix(v, "<set to the key") && !strings.HasPrefix(v, "(v1:") && !strings.HasPrefix(v, "<") {
					lines[i] = m[1] + m[2] + ":" + m[3] + hidden
				}
				continue
			}
		}
	}
	return RedactSecrets(strings.Join(lines, "\n"))
}

// describeKinds: lo que Claude puede describir. Nunca secrets ni configmaps.
var describeKinds = map[string]bool{
	"pod": true, "deployment": true, "statefulset": true, "daemonset": true, "replicaset": true, "service": true,
	"ingress": true, "cronjob": true, "job": true, "node": true, "persistentvolumeclaim": true, "pvc": true,
	"horizontalpodautoscaler": true, "hpa": true, "endpoints": true,
}

func (k *Kube) describe(cl *kubeCluster, ns, target string) (string, error) {
	kind, name, ok := strings.Cut(strings.ToLower(target), "/")
	if !ok || !describeKinds[kind] || !validKubeName(name) {
		return "", i18n.Err("kube.cantDescribe", target)
	}
	args := []string{"describe", kind + "/" + name}
	if kind != "node" {
		if !validKubeName(ns) {
			return "", i18n.Err("remote.invalidNamespaceQ", ns)
		}
		args = append(args, "-n", ns)
	}
	ctx, cancel := context.WithTimeout(context.Background(), kubeTimeout)
	defer cancel()
	out, err := cl.r.run(ctx, args...)
	if err != nil {
		return "", err
	}
	return redactDescribe(string(out)), nil
}

// ---------- ¿qué cambió? ----------

// KubeChange es algo que pasó: un deploy, un reinicio, un aviso de Kubernetes.
type KubeChange struct {
	Time    string `json:"time"`
	Type    string `json:"type"` // rollout | restart | warning | scale | event
	Object  string `json:"object"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Count   int    `json:"count,omitempty"`
	Image   string `json:"image,omitempty"`
}

type kEvent struct {
	Metadata       kMeta `json:"metadata"`
	InvolvedObject struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
	} `json:"involvedObject"`
	Reason         string `json:"reason"`
	Message        string `json:"message"`
	Type           string `json:"type"`
	Count          int    `json:"count"`
	LastTimestamp  string `json:"lastTimestamp"`
	EventTime      string `json:"eventTime"`
	FirstTimestamp string `json:"firstTimestamp"`
	Series         *struct {
		Count            int    `json:"count"`
		LastObservedTime string `json:"lastObservedTime"`
	} `json:"series"`
}

// Changes arma la línea de tiempo de las últimas horas de un namespace.
func (k *Kube) Changes(id, ns string, hours int) ([]KubeChange, error) {
	cl, err := k.get(id)
	if err != nil {
		return nil, err
	}
	if !validKubeName(ns) {
		return nil, i18n.Err("remote.invalidNamespaceQ", ns)
	}
	if hours <= 0 || hours > 24*14 {
		hours = 24
	}
	var evs struct {
		Items []kEvent `json:"items"`
	}
	evErr := k.runJSON(cl, &evs, "get", "events", "-n", ns, "-o", "json")
	objs, _, err := k.fetch(cl, ns, []string{"replicasets", "pods"})
	if err != nil && evErr != nil {
		return nil, err
	}
	return buildChanges(evs.Items, objs, time.Now(), time.Duration(hours)*time.Hour), nil
}

var interestingNormal = map[string]bool{"ScalingReplicaSet": true, "SuccessfulRescale": true, "Killing": false, "SuccessfulCreate": false}

func buildChanges(evs []kEvent, objs []kObject, now time.Time, window time.Duration) []KubeChange {
	var out []KubeChange
	in := func(ts string) bool {
		t, err := time.Parse(time.RFC3339, ts)
		return err == nil && now.Sub(t) <= window
	}
	for _, e := range evs {
		ts := e.LastTimestamp
		if e.Series != nil && e.Series.LastObservedTime != "" {
			ts = e.Series.LastObservedTime
		}
		if ts == "" {
			ts = e.EventTime
		}
		if len(ts) > 20 && strings.Contains(ts, ".") { // eventTime trae microsegundos
			if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
				ts = t.UTC().Format(time.RFC3339)
			}
		}
		if !in(ts) {
			continue
		}
		typ := "event"
		switch {
		case e.Type == "Warning":
			typ = "warning"
		case e.Reason == "ScalingReplicaSet" || e.Reason == "SuccessfulRescale":
			typ = "scale"
		case !interestingNormal[e.Reason]:
			continue
		}
		count := e.Count
		if e.Series != nil && e.Series.Count > count {
			count = e.Series.Count
		}
		out = append(out, KubeChange{Time: ts, Type: typ, Object: strings.ToLower(e.InvolvedObject.Kind) + "/" + e.InvolvedObject.Name,
			Reason: e.Reason, Message: RedactSecrets(shorten(e.Message)), Count: count})
	}
	for _, o := range objs {
		switch o.Kind {
		case "ReplicaSet":
			owner := ""
			for _, r := range o.Metadata.OwnerReferences {
				if r.Kind == "Deployment" {
					owner = r.Name
				}
			}
			if owner == "" || !in(o.Metadata.CreationTimestamp) {
				continue
			}
			img := ""
			if len(o.Spec.Template.Spec.Containers) > 0 {
				img = o.Spec.Template.Spec.Containers[0].Image
			}
			out = append(out, KubeChange{Time: o.Metadata.CreationTimestamp, Type: "rollout", Object: "deployment/" + owner,
				Reason: "revision " + o.Metadata.Annotations["deployment.kubernetes.io/revision"], Image: img})
		case "Pod":
			for _, cs := range o.Status.ContainerStatuses {
				if t := cs.LastState.Terminated; t != nil && in(t.FinishedAt) {
					out = append(out, KubeChange{Time: t.FinishedAt, Type: "restart", Object: "pod/" + o.Metadata.Name,
						Reason: t.Reason, Message: fmt.Sprintf("%s · exit %d", cs.Name, t.ExitCode), Count: cs.RestartCount})
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	if len(out) > 300 {
		out = out[:300]
	}
	if out == nil {
		out = []KubeChange{}
	}
	return out
}

// ---------- escaneo ----------

// KubeFinding es algo que conviene revisar.
type KubeFinding struct {
	Severity  string            `json:"severity"` // bad | warn | info | save
	Code      string            `json:"code"`
	Object    string            `json:"object"`
	Container string            `json:"container,omitempty"`
	Params    map[string]string `json:"params,omitempty"`
}

type KubeScan struct {
	Namespace string        `json:"namespace"`
	Findings  []KubeFinding `json:"findings"`
	// CPU y memoria pedidas y usadas (si hay metrics-server), en milicores y bytes.
	CPURequested int64  `json:"cpuRequested"`
	CPUUsed      int64  `json:"cpuUsed"`
	MemRequested int64  `json:"memRequested"`
	MemUsed      int64  `json:"memUsed"`
	Metrics      bool   `json:"metrics"`
	At           string `json:"at"`
}

// Scan revisa un namespace: problemas, seguridad, confiabilidad y costo.
func (k *Kube) Scan(id, ns string) (KubeScan, error) {
	cl, err := k.get(id)
	if err != nil {
		return KubeScan{}, err
	}
	if !validKubeName(ns) {
		return KubeScan{}, i18n.Err("remote.invalidNamespaceQ", ns)
	}
	objs, _, err := k.fetch(cl, ns, overviewKinds)
	if err != nil {
		return KubeScan{}, err
	}
	now := time.Now()
	res := KubeScan{Namespace: ns, At: now.UTC().Format(time.RFC3339)}
	// Uso real (metrics-server), opcional.
	usage := map[string][2]int64{} // pod → cpu milicores, memoria bytes
	ctx, cancel := context.WithTimeout(context.Background(), kubeTimeout)
	if out, err := cl.r.run(ctx, "top", "pods", "-n", ns, "--no-headers"); err == nil {
		res.Metrics = true
		for _, l := range strings.Split(string(out), "\n") {
			f := strings.Fields(l)
			if len(f) >= 3 {
				usage[f[0]] = [2]int64{kubeCPU(f[1]), kubeMem(f[2])}
			}
		}
	}
	cancel()
	// Certificados de cert-manager, opcional.
	var certs struct {
		Items []struct {
			Metadata kMeta `json:"metadata"`
			Status   struct {
				NotAfter   string `json:"notAfter"`
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
					Reason string `json:"reason"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := k.runJSON(cl, &certs, "get", "certificates.cert-manager.io", "-n", ns, "-o", "json"); err == nil {
		for _, c := range certs.Items {
			obj := "certificate/" + c.Metadata.Name
			if t, err := time.Parse(time.RFC3339, c.Status.NotAfter); err == nil {
				days := int(t.Sub(now).Hours() / 24)
				if days < 0 {
					res.Findings = append(res.Findings, KubeFinding{Severity: "bad", Code: "certExpired", Object: obj, Params: map[string]string{"date": c.Status.NotAfter}})
				} else if days <= 14 {
					res.Findings = append(res.Findings, KubeFinding{Severity: "bad", Code: "certExpiring", Object: obj, Params: map[string]string{"days": strconv.Itoa(days)}})
				}
			}
			for _, cond := range c.Status.Conditions {
				if cond.Type == "Ready" && cond.Status == "False" {
					res.Findings = append(res.Findings, KubeFinding{Severity: "warn", Code: "certNotReady", Object: obj, Params: map[string]string{"reason": cond.Reason}})
				}
			}
		}
	}
	// Nodos, opcional (necesita permisos de todo el cluster).
	var nodes kList
	if err := k.runJSON(cl, &nodes, "get", "nodes", "-o", "json"); err == nil {
		for _, n := range nodes.Items {
			for _, c := range n.Status.Conditions {
				bad := (c.Type == "Ready" && c.Status != "True") || (c.Type != "Ready" && c.Status == "True" && strings.HasSuffix(c.Type, "Pressure"))
				if bad {
					res.Findings = append(res.Findings, KubeFinding{Severity: "bad", Code: "node" + c.Type, Object: "node/" + n.Metadata.Name})
				}
			}
		}
	}
	res.Findings = append(res.Findings, scanObjects(objs, usage, now, &res)...)
	sort.SliceStable(res.Findings, func(i, j int) bool { return sevRank(res.Findings[i].Severity) < sevRank(res.Findings[j].Severity) })
	if res.Findings == nil {
		res.Findings = []KubeFinding{}
	}
	slog.Info("kubernetes: escaneo", "cluster", cl.title, "ns", ns, "hallazgos", len(res.Findings))
	return res, nil
}

func sevRank(s string) int {
	switch s {
	case "bad":
		return 0
	case "warn":
		return 1
	case "save":
		return 2
	}
	return 3
}

// scanObjects aplica las reglas sobre las plantillas de pods y los pods.
func scanObjects(objs []kObject, usage map[string][2]int64, now time.Time, totals *KubeScan) []KubeFinding {
	var out []KubeFinding
	apps := buildApps(objs, now)
	for _, a := range apps {
		for _, p := range a.Problems {
			f := KubeFinding{Severity: p.Severity, Code: "problem." + p.Code, Object: a.ID, Container: p.Container, Params: map[string]string{}}
			if p.Limit != "" {
				f.Params["limit"] = p.Limit
			}
			if p.Count > 0 {
				f.Params["count"] = strconv.Itoa(p.Count)
			}
			if p.Pod != "" {
				f.Params["pod"] = p.Pod
			}
			out = append(out, f)
		}
	}
	podsOf := map[string][]string{}
	for _, a := range apps {
		for _, p := range a.Pods {
			podsOf[a.ID] = append(podsOf[a.ID], p.Name)
		}
	}
	for _, o := range objs {
		var tmpl kTemplate
		switch o.Kind {
		case "Deployment", "StatefulSet", "DaemonSet":
			tmpl = o.Spec.Template
		case "CronJob":
			tmpl = o.Spec.JobTemplate.Spec.Template
		case "Service":
			if o.Spec.Type == "LoadBalancer" {
				out = append(out, KubeFinding{Severity: "info", Code: "publicService", Object: "service/" + o.Metadata.Name})
			}
			continue
		default:
			continue
		}
		id := strings.ToLower(o.Kind) + "/" + o.Metadata.Name
		replicas := 1
		if o.Spec.Replicas != nil {
			replicas = *o.Spec.Replicas
		}
		if o.Kind == "Deployment" && replicas == 1 && roleOf(o.Kind, firstImage(tmpl)) == "app" {
			out = append(out, KubeFinding{Severity: "info", Code: "singleReplica", Object: id})
		}
		var cpuReq, memReq int64
		for _, c := range tmpl.Spec.Containers {
			if c.Resources.Limits["memory"] == "" {
				out = append(out, KubeFinding{Severity: "warn", Code: "noMemoryLimit", Object: id, Container: c.Name})
			}
			if v := imageVersion(c.Image); v == "latest" {
				out = append(out, KubeFinding{Severity: "warn", Code: "latestTag", Object: id, Container: c.Name, Params: map[string]string{"image": c.Image}})
			}
			if o.Kind != "CronJob" && len(c.LivenessProbe) == 0 && len(c.ReadinessProbe) == 0 {
				out = append(out, KubeFinding{Severity: "info", Code: "noProbes", Object: id, Container: c.Name})
			}
			for _, e := range c.Env {
				if e.Value != nil && *e.Value != "" && len(e.ValueFrom) == 0 && sensitiveN.MatchString(e.Name) {
					out = append(out, KubeFinding{Severity: "bad", Code: "secretInEnv", Object: id, Container: c.Name, Params: map[string]string{"name": e.Name}})
				}
			}
			if sc := c.SecurityContext; sc != nil {
				if sc.Privileged != nil && *sc.Privileged {
					out = append(out, KubeFinding{Severity: "warn", Code: "privileged", Object: id, Container: c.Name})
				}
				if sc.RunAsUser != nil && *sc.RunAsUser == 0 {
					out = append(out, KubeFinding{Severity: "warn", Code: "runAsRoot", Object: id, Container: c.Name})
				}
			}
			cpuReq += kubeCPU(c.Resources.Requests["cpu"])
			memReq += kubeMem(c.Resources.Requests["memory"])
		}
		if o.Kind == "CronJob" {
			continue
		}
		running := len(podsOf[id])
		totals.CPURequested += cpuReq * int64(running)
		totals.MemRequested += memReq * int64(running)
		if len(usage) == 0 || running == 0 {
			continue
		}
		var cpuUsed, memUsed int64
		for _, p := range podsOf[id] {
			cpuUsed += usage[p][0]
			memUsed += usage[p][1]
		}
		totals.CPUUsed += cpuUsed
		totals.MemUsed += memUsed
		req := cpuReq * int64(running)
		if req >= 500 && cpuUsed*5 < req {
			out = append(out, KubeFinding{Severity: "save", Code: "overCPU", Object: id, Params: map[string]string{
				"requested": fmtCPU(req), "used": fmtCPU(cpuUsed), "suggested": fmtCPU(suggestCPU(cpuUsed, running))}})
		}
		mreq := memReq * int64(running)
		if mreq >= 512<<20 && memUsed*4 < mreq {
			out = append(out, KubeFinding{Severity: "save", Code: "overMemory", Object: id, Params: map[string]string{
				"requested": fmtMem(mreq), "used": fmtMem(memUsed)}})
		}
	}
	return out
}

func firstImage(t kTemplate) string {
	if len(t.Spec.Containers) > 0 {
		return t.Spec.Containers[0].Image
	}
	return ""
}

// suggestCPU: el uso actual por pod con margen (x2), redondeado a 50m, mínimo 50m.
func suggestCPU(used int64, pods int) int64 {
	per := used / int64(max(pods, 1)) * 2
	per = int64(math.Ceil(float64(per)/50)) * 50
	return max(per, 50) * int64(pods)
}

// kubeCPU pasa "250m", "2", "0.5", "1500000n" a milicores.
func kubeCPU(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	switch {
	case strings.HasSuffix(s, "m"):
		v, _ := strconv.ParseFloat(strings.TrimSuffix(s, "m"), 64)
		return int64(v)
	case strings.HasSuffix(s, "n"):
		v, _ := strconv.ParseFloat(strings.TrimSuffix(s, "n"), 64)
		return int64(v / 1e6)
	case strings.HasSuffix(s, "u"):
		v, _ := strconv.ParseFloat(strings.TrimSuffix(s, "u"), 64)
		return int64(v / 1e3)
	}
	v, _ := strconv.ParseFloat(s, 64)
	return int64(v * 1000)
}

// kubeMem pasa "512Mi", "1G", "1048576" a bytes.
func kubeMem(s string) int64 {
	s = strings.TrimSpace(s)
	units := []struct {
		suf string
		mul float64
	}{{"Ki", 1 << 10}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40}, {"k", 1e3}, {"K", 1e3}, {"M", 1e6}, {"G", 1e9}, {"T", 1e12}}
	for _, u := range units {
		if strings.HasSuffix(s, u.suf) {
			v, _ := strconv.ParseFloat(strings.TrimSuffix(s, u.suf), 64)
			return int64(v * u.mul)
		}
	}
	v, _ := strconv.ParseFloat(s, 64)
	return int64(v)
}

func fmtCPU(m int64) string {
	if m >= 1000 && m%100 == 0 {
		return strconv.FormatFloat(float64(m)/1000, 'f', -1, 64)
	}
	return strconv.FormatInt(m, 10) + "m"
}

func fmtMem(b int64) string {
	switch {
	case b >= 1<<30:
		return strconv.FormatFloat(math.Round(float64(b)/(1<<30)*10)/10, 'f', -1, 64) + "Gi"
	case b >= 1<<20:
		return strconv.FormatInt(b>>20, 10) + "Mi"
	}
	return strconv.FormatInt(b>>10, 10) + "Ki"
}

// ---------- archivos dentro de un contenedor ----------

type KubeFile struct {
	Name     string `json:"name"`
	Dir      bool   `json:"dir"`
	Link     string `json:"link,omitempty"`
	Size     int64  `json:"size"`
	Mode     string `json:"mode"`
	Modified string `json:"modified"`
}

func validContainerPath(p string) bool {
	return strings.HasPrefix(p, "/") && !strings.ContainsAny(p, "\x00\n\r") && len(p) < 4096
}

func (k *Kube) execArgs(ns, pod, container string, cmd ...string) ([]string, error) {
	if !validKubeName(ns) || !validKubeName(pod) || (container != "" && !validKubeName(container)) {
		return nil, i18n.Err("kube.badName", pod)
	}
	args := []string{"exec", "-n", ns, pod}
	if container != "" {
		args = append(args, "-c", container)
	}
	return append(append(args, "--"), cmd...), nil
}

// Files lista una carpeta de un contenedor (con el ls del contenedor).
func (k *Kube) Files(id, ns, pod, container, dir string) ([]KubeFile, error) {
	cl, err := k.get(id)
	if err != nil {
		return nil, err
	}
	if !validContainerPath(dir) {
		return nil, i18n.Err("kube.badPath", dir)
	}
	args, err := k.execArgs(ns, pod, container, "ls", "-la", dir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), kubeTimeout)
	defer cancel()
	out, err := cl.r.run(ctx, args...)
	if err != nil {
		if strings.Contains(err.Error(), "executable file not found") || strings.Contains(err.Error(), "no such file or directory") && strings.Contains(err.Error(), "exec") {
			return nil, i18n.Err("kube.noTools")
		}
		return nil, err
	}
	return parseLs(string(out)), nil
}

// parseLs interpreta `ls -la` (GNU o busybox).
func parseLs(out string) []KubeFile {
	files := []KubeFile{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 9 || len(f[0]) < 10 {
			continue
		}
		name := strings.Join(f[8:], " ")
		kf := KubeFile{Mode: f[0], Dir: f[0][0] == 'd', Modified: strings.Join(f[5:8], " ")}
		kf.Size, _ = strconv.ParseInt(f[4], 10, 64)
		if f[0][0] == 'l' {
			if i := strings.Index(name, " -> "); i >= 0 {
				kf.Link = name[i+4:]
				name = name[:i]
			}
		}
		if name == "." || name == ".." {
			continue
		}
		kf.Name = name
		files = append(files, kf)
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].Dir != files[j].Dir {
			return files[i].Dir
		}
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
	return files
}

const maxReadFile = 1 << 20

// ReadFile lee (hasta 1 MiB) un archivo de texto de un contenedor.
func (k *Kube) ReadFile(id, ns, pod, container, p string) (string, error) {
	cl, err := k.get(id)
	if err != nil {
		return "", err
	}
	if !validContainerPath(p) {
		return "", i18n.Err("kube.badPath", p)
	}
	args, err := k.execArgs(ns, pod, container, "head", "-c", strconv.Itoa(maxReadFile+1), p)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), kubeTimeout)
	defer cancel()
	out, err := cl.r.run(ctx, args...)
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(out, 0) >= 0 {
		return "", i18n.Err("kube.binaryFile")
	}
	if len(out) > maxReadFile {
		out = append(out[:maxReadFile], []byte("\n…")...)
	}
	return string(out), nil
}

// Download copia un archivo del contenedor a la carpeta dir de esta PC. Devuelve la ruta.
func (k *Kube) Download(id, ns, pod, container, p, dir string) (string, error) {
	cl, err := k.get(id)
	if err != nil {
		return "", err
	}
	if !validContainerPath(p) {
		return "", i18n.Err("kube.badPath", p)
	}
	args, err := k.execArgs(ns, pod, container, "cat", p)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := cl.r.run(ctx, args...)
	if err != nil {
		return "", err
	}
	name := path.Base(p)
	dst := filepath.Join(dir, name)
	for i := 1; ; i++ {
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			break
		}
		ext := filepath.Ext(name)
		dst = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext))
	}
	if err := os.WriteFile(dst, out, 0o644); err != nil {
		return "", err
	}
	return dst, nil
}

// NodeAddresses devuelve las direcciones de un nodo (para buscar su conexión SSH).
func (k *Kube) NodeAddresses(id, node string) ([]string, error) {
	cl, err := k.get(id)
	if err != nil {
		return nil, err
	}
	if !validKubeName(node) {
		return nil, i18n.Err("kube.badName", node)
	}
	var n struct {
		Status struct {
			Addresses []struct {
				Type    string `json:"type"`
				Address string `json:"address"`
			} `json:"addresses"`
		} `json:"status"`
	}
	if err := k.runJSON(cl, &n, "get", "node", node, "-o", "json"); err != nil {
		return nil, err
	}
	out := []string{node}
	for _, a := range n.Status.Addresses {
		out = append(out, a.Address)
	}
	return out, nil
}
