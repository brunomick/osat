package app

import "osat/internal/remote"

// Kubernetes: contextos del kubeconfig de esta PC, servidores con kubectl y las
// pestañas de cluster (internal/remote/kube*.go).

func (a *App) KubeContexts() remote.KubeContexts { return a.kube.Contexts() }

func (a *App) KubeSetContextPrefs(name, via string, prod bool) error {
	return a.kube.SetContextPrefs(name, via, prod)
}

func (a *App) KubeKubeconfig() string              { return a.kube.Kubeconfig() }
func (a *App) KubeSetKubeconfig(path string) error { return a.kube.SetKubeconfig(path) }
func (a *App) KubeAddServer(connID string, add, prod bool) error {
	return a.kube.AddServer(connID, add, prod)
}

func (a *App) KubeOpen(req remote.KubeOpenRequest) (remote.KubeCluster, error) {
	return a.kube.Open(req)
}
func (a *App) KubeClose(id string)                    { a.kube.Close(id) }
func (a *App) KubeSetShared(id string, on bool) error { return a.kube.SetShared(id, on) }

func (a *App) KubeOverview(id, ns string) (remote.KubeOverview, error) {
	return a.kube.Overview(id, ns)
}
func (a *App) KubeChanges(id, ns string, hours int) ([]remote.KubeChange, error) {
	return a.kube.Changes(id, ns, hours)
}
func (a *App) KubeScan(id, ns string) (remote.KubeScan, error) { return a.kube.Scan(id, ns) }
func (a *App) KubeRevisions(id, ns, name string) ([]remote.KubeRevision, error) {
	return a.kube.Revisions(id, ns, name)
}

func (a *App) KubeActionPreview(id string, act remote.KubeAction) (string, error) {
	return a.kube.ActionPreview(id, act)
}
func (a *App) KubeActionRun(id string, act remote.KubeAction) (string, error) {
	return a.kube.ActionRun(id, act)
}

func (a *App) KubeLogsStart(id string, req remote.KubeLogRequest) (string, error) {
	return a.kube.LogsStart(id, req)
}
func (a *App) KubeLogsStop(logID string) { a.kube.LogsStop(logID) }

func (a *App) KubeOpenShell(id, ns, pod, container string, cols, rows int) (remote.SessionInfo, error) {
	return a.kube.OpenShell(id, ns, pod, container, cols, rows)
}

func (a *App) KubeForwardStart(id, ns, target string, port, localPort int) (remote.KubeForward, error) {
	return a.kube.ForwardStart(id, ns, target, port, localPort)
}
func (a *App) KubeForwardStop(fid string)                  { a.kube.ForwardStop(fid) }
func (a *App) KubeForwards(id string) []remote.KubeForward { return a.kube.Forwards(id) }

func (a *App) KubeFiles(id, ns, pod, container, dir string) ([]remote.KubeFile, error) {
	return a.kube.Files(id, ns, pod, container, dir)
}
func (a *App) KubeReadFile(id, ns, pod, container, path string) (string, error) {
	return a.kube.ReadFile(id, ns, pod, container, path)
}

// KubeDownload pregunta dónde guardar y baja el archivo del contenedor. "" = se canceló.
func (a *App) KubeDownload(id, ns, pod, container, path string) (string, error) {
	dir, err := a.PickDownloadDir()
	if err != nil || dir == "" {
		return "", err
	}
	return a.kube.Download(id, ns, pod, container, path, dir)
}

func (a *App) KubeNodeAddresses(id, node string) ([]string, error) {
	return a.kube.NodeAddresses(id, node)
}
