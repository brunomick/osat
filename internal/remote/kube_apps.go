package remote

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"osat/internal/i18n"
)

// Vista "por aplicación": se juntan Deployments, StatefulSets, DaemonSets,
// CronJobs y Jobs con sus pods, servicios, ingress y discos, y los problemas de
// los pods se traducen a códigos (oom, crashloop, imagepull...) que el
// frontend explica en palabras simples. Nada de esto lleva valores de variables
// de entorno ni secretos.

// ---------- objetos de Kubernetes (solo lo que se usa) ----------

type kMeta struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace"`
	Labels            map[string]string `json:"labels"`
	Annotations       map[string]string `json:"annotations"`
	CreationTimestamp string            `json:"creationTimestamp"`
	OwnerReferences   []struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
	} `json:"ownerReferences"`
}

type kEnv struct {
	Name      string          `json:"name"`
	Value     *string         `json:"value"`
	ValueFrom json.RawMessage `json:"valueFrom"`
}

type kContainer struct {
	Name  string `json:"name"`
	Image string `json:"image"`
	Ports []struct {
		ContainerPort int    `json:"containerPort"`
		Name          string `json:"name"`
	} `json:"ports"`
	Env       []kEnv `json:"env"`
	Resources struct {
		Limits   map[string]string `json:"limits"`
		Requests map[string]string `json:"requests"`
	} `json:"resources"`
	LivenessProbe   json.RawMessage `json:"livenessProbe"`
	ReadinessProbe  json.RawMessage `json:"readinessProbe"`
	SecurityContext *struct {
		Privileged *bool  `json:"privileged"`
		RunAsUser  *int64 `json:"runAsUser"`
	} `json:"securityContext"`
}

type kPodSpec struct {
	Containers []kContainer `json:"containers"`
	NodeName   string       `json:"nodeName"`
	Volumes    []struct {
		Name string `json:"name"`
		PVC  *struct {
			ClaimName string `json:"claimName"`
		} `json:"persistentVolumeClaim"`
	} `json:"volumes"`
}

type kTemplate struct {
	Metadata kMeta    `json:"metadata"`
	Spec     kPodSpec `json:"spec"`
}

type kState struct {
	Waiting *struct {
		Reason  string `json:"reason"`
		Message string `json:"message"`
	} `json:"waiting"`
	Running *struct {
		StartedAt string `json:"startedAt"`
	} `json:"running"`
	Terminated *struct {
		Reason     string `json:"reason"`
		Message    string `json:"message"`
		ExitCode   int    `json:"exitCode"`
		FinishedAt string `json:"finishedAt"`
	} `json:"terminated"`
}

type kObject struct {
	Kind     string `json:"kind"`
	Metadata kMeta  `json:"metadata"`
	Spec     struct {
		Replicas *int `json:"replicas"`
		Selector struct {
			MatchLabels map[string]string `json:"matchLabels"`
		} `json:"selector"`
		Template kTemplate `json:"template"`
		// CronJob
		Schedule    string `json:"schedule"`
		Suspend     *bool  `json:"suspend"`
		JobTemplate struct {
			Spec struct {
				Template kTemplate `json:"template"`
			} `json:"spec"`
		} `json:"jobTemplate"`
		// Pod
		Containers []kContainer `json:"containers"`
		NodeName   string       `json:"nodeName"`
		// Service
		Type      string            `json:"type"`
		ClusterIP string            `json:"clusterIP"`
		SvcSel    map[string]string `json:"-"`
		Ports     []struct {
			Port       int             `json:"port"`
			Name       string          `json:"name"`
			NodePort   int             `json:"nodePort"`
			TargetPort json.RawMessage `json:"targetPort"`
		} `json:"ports"`
		// Ingress
		Rules []struct {
			Host string `json:"host"`
			HTTP *struct {
				Paths []struct {
					Path    string `json:"path"`
					Backend struct {
						Service *struct {
							Name string `json:"name"`
						} `json:"service"`
					} `json:"backend"`
				} `json:"paths"`
			} `json:"http"`
		} `json:"rules"`
		TLS []struct {
			Hosts []string `json:"hosts"`
		} `json:"tls"`
		// PVC
		Resources struct {
			Requests map[string]string `json:"requests"`
		} `json:"resources"`
		Volumes []struct {
			PVC *struct {
				ClaimName string `json:"claimName"`
			} `json:"persistentVolumeClaim"`
		} `json:"volumes"`
	} `json:"spec"`
	Status struct {
		Replicas          int    `json:"replicas"`
		ReadyReplicas     int    `json:"readyReplicas"`
		AvailableReplicas int    `json:"availableReplicas"`
		UpdatedReplicas   int    `json:"updatedReplicas"`
		NumberReady       int    `json:"numberReady"`
		DesiredScheduled  int    `json:"desiredNumberScheduled"`
		Phase             string `json:"phase"`
		Reason            string `json:"reason"`
		Message           string `json:"message"`
		PodIP             string `json:"podIP"`
		StartTime         string `json:"startTime"`
		LastScheduleTime  string `json:"lastScheduleTime"`
		LastSuccessful    string `json:"lastSuccessfulTime"`
		Active            json.RawMessage
		Succeeded         int `json:"succeeded"`
		Failed            int `json:"failed"`
		Conditions        []struct {
			Type    string `json:"type"`
			Status  string `json:"status"`
			Reason  string `json:"reason"`
			Message string `json:"message"`
		} `json:"conditions"`
		ContainerStatuses []struct {
			Name         string `json:"name"`
			Ready        bool   `json:"ready"`
			RestartCount int    `json:"restartCount"`
			Image        string `json:"image"`
			State        kState `json:"state"`
			LastState    kState `json:"lastState"`
		} `json:"containerStatuses"`
		Capacity map[string]string `json:"capacity"`
	} `json:"status"`
	raw json.RawMessage
}

// UnmarshalJSON guarda también el selector de los Service (spec.selector es un mapa ahí).
func (o *kObject) UnmarshalJSON(b []byte) error {
	type plain kObject
	if err := json.Unmarshal(b, (*plain)(o)); err != nil {
		return err
	}
	if o.Kind == "Service" {
		var s struct {
			Spec struct {
				Selector map[string]string `json:"selector"`
			} `json:"spec"`
		}
		_ = json.Unmarshal(b, &s)
		o.Spec.SvcSel = s.Spec.Selector
	}
	return nil
}

type kList struct {
	Items []kObject `json:"items"`
}

// ---------- lo que recibe el frontend ----------

// KubeProblem es un problema con un código que el frontend explica.
type KubeProblem struct {
	Code      string `json:"code"`
	Severity  string `json:"severity"` // "bad" | "warn"
	Pod       string `json:"pod,omitempty"`
	Container string `json:"container,omitempty"`
	// Detail es lo técnico (reason/mensaje de Kubernetes), en gris al lado.
	Detail string `json:"detail,omitempty"`
	Since  string `json:"since,omitempty"`
	Count  int    `json:"count,omitempty"`
	Limit  string `json:"limit,omitempty"`
	// Pods: todos los pods con el mismo problema (el primero está en Pod).
	Pods []string `json:"pods,omitempty"`
}

type KubePod struct {
	Name       string       `json:"name"`
	Phase      string       `json:"phase"`
	Ready      bool         `json:"ready"`
	Restarts   int          `json:"restarts"`
	Node       string       `json:"node"`
	IP         string       `json:"ip"`
	Started    string       `json:"started"`
	Containers []string     `json:"containers"`
	Ports      []int        `json:"ports"`
	Problem    *KubeProblem `json:"problem,omitempty"`
}

type KubeServicePort struct {
	Port     int    `json:"port"`
	Name     string `json:"name,omitempty"`
	NodePort int    `json:"nodePort,omitempty"`
}

type KubeService struct {
	Name  string            `json:"name"`
	Type  string            `json:"type"`
	Ports []KubeServicePort `json:"ports"`
}

type KubeDisk struct {
	Name   string `json:"name"`
	Size   string `json:"size"`
	Status string `json:"status"`
}

type KubeApp struct {
	ID         string        `json:"id"` // "deployment/api"
	Kind       string        `json:"kind"`
	Name       string        `json:"name"`
	Role       string        `json:"role"` // app | database | cache | queue | cron | job | daemon | pod
	Image      string        `json:"image"`
	Version    string        `json:"version"`
	Desired    int           `json:"desired"`
	Ready      int           `json:"ready"`
	Health     string        `json:"health"` // ok | warn | bad | idle
	Problems   []KubeProblem `json:"problems"`
	Pods       []KubePod     `json:"pods"`
	Services   []KubeService `json:"services"`
	URLs       []string      `json:"urls"`
	Disks      []KubeDisk    `json:"disks"`
	Containers []string      `json:"containers"`
	Schedule   string        `json:"schedule,omitempty"`
	Suspended  bool          `json:"suspended,omitempty"`
	LastRun    string        `json:"lastRun,omitempty"`
	LastOK     string        `json:"lastOk,omitempty"`
	MemLimit   string        `json:"memLimit,omitempty"`
	Created    string        `json:"created,omitempty"`
}

// KubeOverview es todo lo de un namespace.
type KubeOverview struct {
	Namespace string    `json:"namespace"`
	Apps      []KubeApp `json:"apps"`
	// Partial: algún tipo de objeto no se pudo listar (permisos).
	Partial []string `json:"partial,omitempty"`
	At      string   `json:"at"`
}

// kinds que se piden para la vista por aplicación.
var overviewKinds = []string{"deployments", "statefulsets", "daemonsets", "cronjobs", "jobs", "replicasets", "pods", "services", "ingresses", "persistentvolumeclaims"}

// Overview arma la vista por aplicación de un namespace.
func (k *Kube) Overview(id, ns string) (KubeOverview, error) {
	cl, err := k.get(id)
	if err != nil {
		return KubeOverview{}, err
	}
	if !validKubeName(ns) {
		return KubeOverview{}, i18n.Err("remote.invalidNamespaceQ", ns)
	}
	objs, partial, err := k.fetch(cl, ns, overviewKinds)
	if err != nil {
		return KubeOverview{}, err
	}
	apps := buildApps(objs, time.Now())
	return KubeOverview{Namespace: ns, Apps: apps, Partial: partial, At: time.Now().UTC().Format(time.RFC3339)}, nil
}

// fetch pide varios tipos juntos; si falla (por ejemplo, sin permiso para uno),
// los pide de a uno y anota los que no se pudieron.
func (k *Kube) fetch(cl *kubeCluster, ns string, kinds []string) ([]kObject, []string, error) {
	var l kList
	if err := k.runJSON(cl, &l, "get", strings.Join(kinds, ","), "-n", ns, "-o", "json"); err == nil {
		return l.Items, nil, nil
	}
	var all []kObject
	var partial []string
	var first error
	for _, kind := range kinds {
		var one kList
		if err := k.runJSON(cl, &one, "get", kind, "-n", ns, "-o", "json"); err != nil {
			partial = append(partial, kind)
			if first == nil {
				first = err
			}
			continue
		}
		all = append(all, one.Items...)
	}
	if len(partial) == len(kinds) {
		return nil, nil, first
	}
	return all, partial, nil
}

// imageVersion separa la etiqueta de la imagen ("repo/api:2.15.0" → "2.15.0").
func imageVersion(img string) string {
	if i := strings.Index(img, "@"); i >= 0 {
		d := img[i+1:]
		if len(d) > 19 {
			d = d[:19]
		}
		return d
	}
	slash := strings.LastIndex(img, "/")
	if i := strings.LastIndex(img, ":"); i > slash {
		return img[i+1:]
	}
	return "latest"
}

// roleOf adivina qué es por la imagen.
func roleOf(kind, img string) string {
	base := strings.ToLower(img)
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	if i := strings.IndexAny(base, ":@"); i >= 0 {
		base = base[:i]
	}
	switch {
	case containsAny(base, "postgres", "mysql", "mariadb", "mongo", "cockroach", "clickhouse", "cassandra", "elasticsearch", "opensearch", "timescale"):
		return "database"
	case containsAny(base, "redis", "memcached", "valkey", "keydb"):
		return "cache"
	case containsAny(base, "rabbitmq", "kafka", "nats", "activemq"):
		return "queue"
	}
	switch kind {
	case "CronJob":
		return "cron"
	case "Job":
		return "job"
	case "DaemonSet":
		return "daemon"
	case "Pod":
		return "pod"
	}
	return "app"
}

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// selects: todas las etiquetas de sel están en labels.
func selects(sel, labels map[string]string) bool {
	if len(sel) == 0 {
		return false
	}
	for k, v := range sel {
		if labels[k] != v {
			return false
		}
	}
	return true
}

// podProblem mira un pod y devuelve su peor problema (o nil).
func podProblem(p kObject, now time.Time) *KubeProblem {
	for _, cs := range p.Status.ContainerStatuses {
		w := cs.State.Waiting
		last := cs.LastState.Terminated
		pr := &KubeProblem{Pod: p.Metadata.Name, Container: cs.Name, Count: cs.RestartCount, Severity: "bad"}
		if w != nil {
			pr.Detail = strings.TrimSpace(w.Reason + " " + w.Message)
			switch w.Reason {
			case "CrashLoopBackOff":
				if last != nil && last.Reason == "OOMKilled" {
					pr.Code = "oom"
					pr.Limit = limitOf(p.Spec.Containers, cs.Name, "memory")
					pr.Since = last.FinishedAt
				} else {
					pr.Code = "crashloop"
					if last != nil {
						pr.Detail = fmt.Sprintf("CrashLoopBackOff · exit %d %s", last.ExitCode, last.Reason)
						pr.Since = last.FinishedAt
					}
				}
				return pr
			case "ImagePullBackOff", "ErrImagePull", "InvalidImageName":
				pr.Code = "imagepull"
				return pr
			case "CreateContainerConfigError", "CreateContainerError":
				pr.Code = "config"
				return pr
			}
		}
		if t := cs.State.Terminated; t != nil && t.Reason == "OOMKilled" {
			pr.Code, pr.Detail, pr.Since = "oom", "OOMKilled", t.FinishedAt
			pr.Limit = limitOf(p.Spec.Containers, cs.Name, "memory")
			return pr
		}
		// Reinicios recientes por memoria aunque ahora esté corriendo.
		if last != nil && last.Reason == "OOMKilled" && recent(last.FinishedAt, now, time.Hour) {
			pr.Code, pr.Detail, pr.Since, pr.Severity = "oom", "OOMKilled", last.FinishedAt, "warn"
			pr.Limit = limitOf(p.Spec.Containers, cs.Name, "memory")
			return pr
		}
	}
	switch p.Status.Phase {
	case "Pending":
		pr := &KubeProblem{Pod: p.Metadata.Name, Severity: "bad", Code: "pending"}
		for _, c := range p.Status.Conditions {
			if c.Type == "PodScheduled" && c.Status == "False" {
				pr.Detail = strings.TrimSpace(c.Reason + " " + c.Message)
				msg := strings.ToLower(c.Message)
				switch {
				case strings.Contains(msg, "persistentvolumeclaim") || strings.Contains(msg, "volume"):
					pr.Code = "pendingVolume"
				case strings.Contains(msg, "insufficient"):
					pr.Code = "pendingResources"
				default:
					pr.Code = "pendingNoNode"
				}
			}
		}
		if p.Metadata.CreationTimestamp != "" && !recent(p.Metadata.CreationTimestamp, now, 2*time.Minute) {
			return pr
		}
		if pr.Code != "pending" {
			return pr
		}
		return nil // recién creado: todavía arrancando
	case "Failed":
		if p.Status.Reason == "Evicted" {
			return &KubeProblem{Pod: p.Metadata.Name, Severity: "warn", Code: "evicted", Detail: shorten(p.Status.Message)}
		}
		return &KubeProblem{Pod: p.Metadata.Name, Severity: "warn", Code: "failed", Detail: shorten(p.Status.Reason + " " + p.Status.Message)}
	case "Running":
		for _, cs := range p.Status.ContainerStatuses {
			if !cs.Ready && cs.State.Running != nil && !recent(cs.State.Running.StartedAt, now, 2*time.Minute) {
				return &KubeProblem{Pod: p.Metadata.Name, Container: cs.Name, Severity: "warn", Code: "notReady", Detail: "Ready=False", Count: cs.RestartCount}
			}
		}
		for _, cs := range p.Status.ContainerStatuses {
			if cs.RestartCount >= 5 && cs.LastState.Terminated != nil && recent(cs.LastState.Terminated.FinishedAt, now, 24*time.Hour) {
				return &KubeProblem{Pod: p.Metadata.Name, Container: cs.Name, Severity: "warn", Code: "restarts", Count: cs.RestartCount,
					Detail: fmt.Sprintf("%s · exit %d", cs.LastState.Terminated.Reason, cs.LastState.Terminated.ExitCode), Since: cs.LastState.Terminated.FinishedAt}
			}
		}
	}
	return nil
}

func limitOf(cs []kContainer, name, res string) string {
	for _, c := range cs {
		if c.Name == name {
			return c.Resources.Limits[res]
		}
	}
	return ""
}

func recent(ts string, now time.Time, d time.Duration) bool {
	t, err := time.Parse(time.RFC3339, ts)
	return err == nil && now.Sub(t) < d
}

func podOf(p kObject, now time.Time) KubePod {
	kp := KubePod{Name: p.Metadata.Name, Phase: p.Status.Phase, Node: p.Spec.NodeName, IP: p.Status.PodIP, Started: p.Status.StartTime, Ready: p.Status.Phase == "Running"}
	for _, c := range p.Spec.Containers {
		kp.Containers = append(kp.Containers, c.Name)
		for _, port := range c.Ports {
			kp.Ports = append(kp.Ports, port.ContainerPort)
		}
	}
	for _, cs := range p.Status.ContainerStatuses {
		kp.Restarts += cs.RestartCount
		if !cs.Ready {
			kp.Ready = false
		}
	}
	if p.Status.Phase == "Succeeded" {
		kp.Ready = true
	}
	kp.Problem = podProblem(p, now)
	return kp
}

// buildApps junta todo en aplicaciones.
func buildApps(objs []kObject, now time.Time) []KubeApp {
	by := map[string][]kObject{}
	for _, o := range objs {
		by[o.Kind] = append(by[o.Kind], o)
	}
	// pod → dueño final (ReplicaSet → Deployment, Job → CronJob).
	rsOwner := map[string]string{}
	for _, rs := range by["ReplicaSet"] {
		for _, o := range rs.Metadata.OwnerReferences {
			if o.Kind == "Deployment" {
				rsOwner[rs.Metadata.Name] = o.Name
			}
		}
	}
	jobOwner := map[string]string{}
	for _, j := range by["Job"] {
		for _, o := range j.Metadata.OwnerReferences {
			if o.Kind == "CronJob" {
				jobOwner[j.Metadata.Name] = o.Name
			}
		}
	}
	appPods := map[string][]kObject{}
	loose := []kObject{}
	for _, p := range by["Pod"] {
		owner := ""
		for _, o := range p.Metadata.OwnerReferences {
			switch o.Kind {
			case "ReplicaSet":
				if d, ok := rsOwner[o.Name]; ok {
					owner = "deployment/" + d
				} else {
					owner = "replicaset/" + o.Name
				}
			case "StatefulSet":
				owner = "statefulset/" + o.Name
			case "DaemonSet":
				owner = "daemonset/" + o.Name
			case "Job":
				if c, ok := jobOwner[o.Name]; ok {
					owner = "cronjob/" + c
				} else {
					owner = "job/" + o.Name
				}
			}
		}
		if owner == "" {
			loose = append(loose, p)
			continue
		}
		appPods[owner] = append(appPods[owner], p)
	}

	var apps []KubeApp
	add := func(o kObject, kind string, tmpl kTemplate) *KubeApp {
		a := KubeApp{ID: strings.ToLower(kind) + "/" + o.Metadata.Name, Kind: kind, Name: o.Metadata.Name, Created: o.Metadata.CreationTimestamp,
			Problems: []KubeProblem{}, Pods: []KubePod{}, Services: []KubeService{}, URLs: []string{}, Disks: []KubeDisk{}, Containers: []string{}}
		for i, c := range tmpl.Spec.Containers {
			a.Containers = append(a.Containers, c.Name)
			if i == 0 {
				a.Image, a.Version = c.Image, imageVersion(c.Image)
				a.MemLimit = c.Resources.Limits["memory"]
			}
		}
		a.Role = roleOf(kind, a.Image)
		apps = append(apps, a)
		return &apps[len(apps)-1]
	}
	for _, d := range by["Deployment"] {
		a := add(d, "Deployment", d.Spec.Template)
		a.Desired = 1
		if d.Spec.Replicas != nil {
			a.Desired = *d.Spec.Replicas
		}
		a.Ready = d.Status.ReadyReplicas
	}
	for _, s := range by["StatefulSet"] {
		a := add(s, "StatefulSet", s.Spec.Template)
		a.Desired = 1
		if s.Spec.Replicas != nil {
			a.Desired = *s.Spec.Replicas
		}
		a.Ready = s.Status.ReadyReplicas
	}
	for _, d := range by["DaemonSet"] {
		a := add(d, "DaemonSet", d.Spec.Template)
		a.Desired, a.Ready = d.Status.DesiredScheduled, d.Status.NumberReady
	}
	for _, c := range by["CronJob"] {
		a := add(c, "CronJob", c.Spec.JobTemplate.Spec.Template)
		a.Schedule, a.LastRun, a.LastOK = c.Spec.Schedule, c.Status.LastScheduleTime, c.Status.LastSuccessful
		a.Suspended = c.Spec.Suspend != nil && *c.Spec.Suspend
	}
	for _, j := range by["Job"] {
		if _, ok := jobOwner[j.Metadata.Name]; ok {
			continue
		}
		a := add(j, "Job", j.Spec.Template)
		a.Desired, a.Ready = 1, j.Status.Succeeded
		if j.Status.Failed > 0 && j.Status.Succeeded == 0 {
			a.Problems = append(a.Problems, KubeProblem{Code: "jobFailed", Severity: "bad", Count: j.Status.Failed})
		}
	}
	for _, p := range loose {
		a := add(p, "Pod", kTemplate{Metadata: p.Metadata, Spec: kPodSpec{Containers: p.Spec.Containers}})
		a.Desired = 1
		appPods[a.ID] = []kObject{p}
	}
	// Jobs que fallaron de cada CronJob.
	cronFailed := map[string]int{}
	for _, j := range by["Job"] {
		if c, ok := jobOwner[j.Metadata.Name]; ok && j.Status.Failed > 0 && j.Status.Succeeded == 0 {
			if recent(j.Metadata.CreationTimestamp, now, 48*time.Hour) {
				cronFailed[c]++
			}
		}
	}

	for i := range apps {
		a := &apps[i]
		pods := appPods[a.ID]
		sort.Slice(pods, func(x, y int) bool { return pods[x].Metadata.Name < pods[y].Metadata.Name })
		labelsets := []map[string]string{}
		claims := map[string]bool{}
		for _, p := range pods {
			kp := podOf(p, now)
			a.Pods = append(a.Pods, kp)
			if kp.Problem != nil {
				a.Problems = mergeProblem(a.Problems, *kp.Problem)
			}
			labelsets = append(labelsets, p.Metadata.Labels)
			for _, v := range p.Spec.Volumes {
				if v.PVC != nil {
					claims[v.PVC.ClaimName] = true
				}
			}
		}
		if a.Kind == "Pod" {
			a.Ready = 0
			if len(a.Pods) > 0 && a.Pods[0].Ready {
				a.Ready = 1
			}
		}
		if a.Kind == "CronJob" && cronFailed[a.Name] > 0 {
			a.Problems = append(a.Problems, KubeProblem{Code: "cronFailed", Severity: "warn", Count: cronFailed[a.Name]})
		}
		// Servicios: por selector contra las etiquetas de sus pods (o de la plantilla).
		for _, s := range by["Service"] {
			match := false
			for _, ls := range labelsets {
				if selects(s.Spec.SvcSel, ls) {
					match = true
				}
			}
			if !match {
				for _, o := range objs {
					if strings.ToLower(o.Kind)+"/"+o.Metadata.Name == a.ID && selects(s.Spec.SvcSel, templateLabels(o)) {
						match = true
					}
				}
			}
			if !match {
				continue
			}
			ks := KubeService{Name: s.Metadata.Name, Type: s.Spec.Type, Ports: []KubeServicePort{}}
			for _, p := range s.Spec.Ports {
				ks.Ports = append(ks.Ports, KubeServicePort{Port: p.Port, Name: p.Name, NodePort: p.NodePort})
			}
			a.Services = append(a.Services, ks)
		}
		// URLs: ingress que apuntan a alguno de sus servicios.
		svc := map[string]bool{}
		for _, s := range a.Services {
			svc[s.Name] = true
		}
		seen := map[string]bool{}
		for _, ing := range by["Ingress"] {
			tls := map[string]bool{}
			for _, t := range ing.Spec.TLS {
				for _, h := range t.Hosts {
					tls[h] = true
				}
			}
			for _, r := range ing.Spec.Rules {
				if r.HTTP == nil || r.Host == "" {
					continue
				}
				for _, p := range r.HTTP.Paths {
					if p.Backend.Service != nil && svc[p.Backend.Service.Name] {
						scheme := "http://"
						if tls[r.Host] {
							scheme = "https://"
						}
						u := scheme + r.Host + strings.TrimSuffix(p.Path, "/")
						if !seen[u] {
							seen[u] = true
							a.URLs = append(a.URLs, u)
						}
					}
				}
			}
		}
		// Discos: los PVC de sus pods (o de un StatefulSet, por prefijo del nombre).
		for _, pvc := range by["PersistentVolumeClaim"] {
			if claims[pvc.Metadata.Name] || (a.Kind == "StatefulSet" && strings.HasSuffix(strings.TrimRight(pvc.Metadata.Name, "0123456789"), "-"+a.Name+"-")) {
				a.Disks = append(a.Disks, KubeDisk{Name: pvc.Metadata.Name, Size: pvc.Status.Capacity["storage"], Status: pvc.Status.Phase})
				if pvc.Status.Phase == "Pending" {
					a.Problems = append(a.Problems, KubeProblem{Code: "diskPending", Severity: "bad", Detail: pvc.Metadata.Name})
				}
			}
		}
		a.Health = health(*a)
	}
	sort.SliceStable(apps, func(i, j int) bool {
		ri, rj := healthRank(apps[i].Health), healthRank(apps[j].Health)
		if ri != rj {
			return ri < rj
		}
		return apps[i].Name < apps[j].Name
	})
	if apps == nil {
		apps = []KubeApp{}
	}
	return apps
}

// mergeProblem junta el mismo problema de varios pods en uno solo (con la lista de pods).
func mergeProblem(list []KubeProblem, p KubeProblem) []KubeProblem {
	for i := range list {
		q := &list[i]
		if q.Code == p.Code && q.Container == p.Container && q.Pod != "" {
			q.Pods = append(q.Pods, p.Pod)
			q.Count = max(q.Count, p.Count)
			if p.Since > q.Since {
				q.Since = p.Since
			}
			return list
		}
	}
	if p.Pod != "" {
		p.Pods = []string{p.Pod}
	}
	return append(list, p)
}

func templateLabels(o kObject) map[string]string {
	if o.Kind == "CronJob" {
		return o.Spec.JobTemplate.Spec.Template.Metadata.Labels
	}
	return o.Spec.Template.Metadata.Labels
}

func health(a KubeApp) string {
	bad, warn := false, false
	for _, p := range a.Problems {
		if p.Severity == "bad" {
			bad = true
		} else {
			warn = true
		}
	}
	switch a.Kind {
	case "CronJob":
		if bad {
			return "bad"
		}
		if warn {
			return "warn"
		}
		if a.Suspended {
			return "idle"
		}
		return "ok"
	case "Job":
		if bad {
			return "bad"
		}
		return "ok"
	}
	if a.Desired == 0 {
		return "idle"
	}
	if bad || a.Ready == 0 {
		return "bad"
	}
	if warn || a.Ready < a.Desired {
		return "warn"
	}
	return "ok"
}

func healthRank(h string) int {
	switch h {
	case "bad":
		return 0
	case "warn":
		return 1
	case "ok":
		return 2
	}
	return 3
}
