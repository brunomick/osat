package bridge

import (
	"encoding/json"
	"errors"
)

// Clusters de Kubernetes que el usuario compartió desde una pestaña de cluster.
// Claude solo puede mirar (con los secretos tapados por osat) y proponer
// acciones: una propuesta aparece en la pestaña y la corre la persona.
type Clusters interface {
	// ClusterCall corre una herramienta k8s_* con sus argumentos (JSON) y devuelve el texto para el modelo.
	ClusterCall(tool string, args json.RawMessage) (string, error)
}

// SetClusters conecta los clusters (lo llama App al arrancar).
func (s *Server) SetClusters(c Clusters) { s.clusters = c }

// KubeTools son las herramientas de Kubernetes. Ninguna cambia el cluster.
var KubeTools = []string{"k8s_list_clusters", "k8s_overview", "k8s_describe", "k8s_logs", "k8s_changes", "k8s_scan", "k8s_propose_change"}

const kubeNote = "Kubernetes clusters the user shared from an osat cluster tab are available through the k8s_* tools: start with k8s_list_clusters, then k8s_overview (apps grouped with their pods, services, URLs and problems), " +
	"k8s_changes (what changed recently: rollouts, restarts, warnings) and k8s_logs / k8s_describe to find the cause. osat hides secret values (environment variables, tokens) before you see them. " +
	"These tools never change the cluster: to fix something, call k8s_propose_change; the user sees the proposal in osat, with the exact kubectl command, and decides whether to run it. " +
	"The user may not be a Kubernetes expert: explain causes and fixes in plain language."

var clusterProp = obj{"type": "string", "description": "Cluster id from k8s_list_clusters."}
var nsProp = obj{"type": "string", "description": "Namespace (default: the cluster's current namespace)."}

func kubeProps(extra obj) obj {
	p := obj{"cluster": clusterProp, "namespace": nsProp}
	for k, v := range extra {
		p[k] = v
	}
	return p
}

var kubeToolDefs = []obj{
	{
		"name":        "k8s_list_clusters",
		"description": "List the Kubernetes clusters the user shared with you from osat (id, name, whether it is production, current namespace and the namespaces you can use).",
		"inputSchema": obj{"type": "object", "properties": obj{}},
		"annotations": hintRead,
	},
	{
		"name": "k8s_overview",
		"description": "Apps of a namespace, grouped the way a person thinks of them: each Deployment/StatefulSet/DaemonSet/CronJob/Job with its pods (status, restarts, node), services, URLs (ingress), disks (PVCs), " +
			"image version, memory limit and detected problems with a code (oom, crashloop, imagepull, config, pendingResources, pendingVolume, notReady, restarts, evicted, jobFailed, cronFailed...). JSON.",
		"inputSchema": obj{"type": "object", "required": []string{"cluster"}, "properties": kubeProps(nil)},
		"annotations": hintRead,
	},
	{
		"name":        "k8s_describe",
		"description": "kubectl describe of one object (pod, deployment, statefulset, daemonset, replicaset, service, ingress, cronjob, job, node, pvc, hpa, endpoints), including its recent events. Environment variable values are hidden. Secrets and ConfigMaps can't be described.",
		"inputSchema": obj{"type": "object", "required": []string{"cluster", "target"}, "properties": kubeProps(obj{
			"target": obj{"type": "string", "description": "kind/name, for example pod/api-7f9c-x2kq or deployment/api."},
		})},
		"annotations": hintRead,
	},
	{
		"name":        "k8s_logs",
		"description": "Recent logs of a pod (pod/NAME, optionally one container) or of all pods of a workload (deployment/NAME, statefulset/NAME, daemonset/NAME, job/NAME, prefixed with the pod name). previous=true gives the logs of the previous run (the one that crashed). Things that look like secrets are hidden.",
		"inputSchema": obj{"type": "object", "required": []string{"cluster", "target"}, "properties": kubeProps(obj{
			"target":    obj{"type": "string", "description": "pod/NAME or deployment/NAME, statefulset/NAME, daemonset/NAME, job/NAME."},
			"container": obj{"type": "string", "description": "Container name (pods with several containers)."},
			"previous":  obj{"type": "boolean", "description": "Logs of the previous (crashed) run."},
			"tail":      obj{"type": "integer", "description": "How many of the last lines (default 200, max 2000)."},
		})},
		"annotations": hintRead,
	},
	{
		"name":        "k8s_changes",
		"description": "Timeline of what changed in a namespace, newest first: rollouts (new ReplicaSets with their image), container restarts (reason and exit code), scaling and Warning events. Use it to answer 'what changed before this started?'.",
		"inputSchema": obj{"type": "object", "required": []string{"cluster"}, "properties": kubeProps(obj{
			"hours": obj{"type": "integer", "description": "How far back (default 24, max 336)."},
		})},
		"annotations": hintRead,
	},
	{
		"name": "k8s_scan",
		"description": "Health, security, reliability and cost review of a namespace: current problems, missing memory limits, :latest images, missing probes, single replicas, secrets as plain environment variables (only the variable name is reported), " +
			"privileged or root containers, LoadBalancer services, cert-manager certificates about to expire, node pressure and, if metrics-server is installed, CPU/memory requested vs used. JSON.",
		"inputSchema": obj{"type": "object", "required": []string{"cluster"}, "properties": kubeProps(nil)},
		"annotations": hintRead,
	},
	{
		"name": "k8s_propose_change",
		"description": "Propose a fix to the user. It does NOT run anything: osat shows the proposal in the cluster tab with your reason and the exact kubectl command, and the user decides. " +
			"Actions: restart (rollout restart of deployment/statefulset/daemonset), undo (back to the previous version, or to revision), scale (deployment/statefulset, replicas 0-100), " +
			"memory (set the memory limit of a container, e.g. 1Gi), runCron (run a cronjob now), deletePod (delete a pod so its controller recreates it).",
		"inputSchema": obj{"type": "object", "required": []string{"cluster", "action", "target", "reason"}, "properties": kubeProps(obj{
			"action":    obj{"type": "string", "enum": []string{"restart", "undo", "scale", "memory", "runCron", "deletePod"}},
			"target":    obj{"type": "string", "description": "kind/name: deployment/api, statefulset/db, daemonset/agent, cronjob/report, pod/api-7f9c-x2kq."},
			"container": obj{"type": "string", "description": "For memory: the container name."},
			"replicas":  obj{"type": "integer", "description": "For scale."},
			"memory":    obj{"type": "string", "description": "For memory: the new limit, e.g. 768Mi or 1Gi."},
			"revision":  obj{"type": "integer", "description": "For undo: the revision to go back to (default: the previous one)."},
			"reason":    obj{"type": "string", "description": "Plain-language explanation for the user: what you found and why this fixes it. Shown next to the proposal."},
		})},
		"annotations": hintRead,
	},
}

var errNoClusters = errors.New("no Kubernetes clusters are available")

func (s *Server) callKube(name string, raw json.RawMessage) (string, error) {
	if s.clusters == nil {
		return "", errNoClusters
	}
	return s.clusters.ClusterCall(name, raw)
}
