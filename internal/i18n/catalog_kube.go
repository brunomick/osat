package i18n

// Textos de Kubernetes (internal/remote/kube*.go).
func init() {
	for k, v := range map[string]entry{
		"kube.noKubectl": {
			es: "no se encontró kubectl en esta PC. Instalalo (https://kubernetes.io/docs/tasks/tools/) y volvé a intentar",
			en: "kubectl wasn't found on this PC. Install it (https://kubernetes.io/docs/tasks/tools/) and try again",
		},
		"kube.authPluginMissing": {
			es: "falta el programa que usa tu kubeconfig para iniciar sesión (aws, gke-gcloud-auth-plugin, kubelogin…): %s",
			en: "the program your kubeconfig uses to sign in (aws, gke-gcloud-auth-plugin, kubelogin…) is missing: %s",
		},
		"kube.loginExpired": {
			es: "la sesión con el cluster venció o no es válida: volvé a iniciar sesión (por ejemplo, aws sso login o gcloud auth login) (%s)",
			en: "your session with the cluster expired or isn't valid: sign in again (for example, aws sso login or gcloud auth login) (%s)",
		},
		"kube.forbidden": {
			es: "tu usuario del cluster no tiene permiso para esto: %s",
			en: "your cluster user isn't allowed to do this: %s",
		},
		"kube.unreachable": {
			es: "no se pudo llegar al cluster. Si es privado, configurá un bastión para este contexto (%s)",
			en: "couldn't reach the cluster. If it's private, set up a bastion for this context (%s)",
		},
		"kube.badName":      {es: "nombre no válido: %q", en: "invalid name: %q"},
		"kube.noContext":    {es: "el contexto %q ya no está en el kubeconfig", en: "the context %q is no longer in the kubeconfig"},
		"kube.noBastion":    {es: "este contexto no tiene un bastión configurado", en: "this context has no bastion set up"},
		"kube.badKind":      {es: "origen de cluster desconocido: %q", en: "unknown cluster source: %q"},
		"kube.closed":       {es: "la conexión con el cluster se cerró: volvé a abrir la pestaña", en: "the connection to the cluster was closed: open the tab again"},
		"kube.badAction":    {es: "la acción %q no se puede hacer sobre %q", en: "the action %q can't be done on %q"},
		"kube.badReplicas":  {es: "cantidad de copias no válida: %d (de 0 a 100)", en: "invalid number of copies: %d (0 to 100)"},
		"kube.badMemory":    {es: "cantidad de memoria no válida: %q (por ejemplo 512Mi o 1Gi)", en: "invalid amount of memory: %q (for example 512Mi or 1Gi)"},
		"kube.noSelector":   {es: "%s no tiene un selector de pods", en: "%s has no pod selector"},
		"kube.cantDescribe": {es: "no se puede describir %q (los Secrets y ConfigMaps no se muestran)", en: "%q can't be described (Secrets and ConfigMaps aren't shown)"},
		"kube.badPath":      {es: "ruta no válida: %q", en: "invalid path: %q"},
		"kube.noTools": {
			es: "este contenedor no tiene herramientas para mirar archivos (es una imagen mínima, sin ls ni shell)",
			en: "this container has no tools to look at files (it's a minimal image, without ls or a shell)",
		},
		"kube.binaryFile": {es: "es un archivo binario: bajalo para abrirlo", en: "it's a binary file: download it to open it"},
		"kube.shellEnded": {
			es: "la terminal del contenedor terminó enseguida: puede que no tenga shell (imagen mínima) o que no tengas permiso para kubectl exec",
			en: "the container terminal ended right away: it may have no shell (minimal image) or you may not be allowed to use kubectl exec",
		},
		"kube.badPort": {es: "puerto no válido: %d", en: "invalid port: %d"},
	} {
		catalog[k] = v
	}
}
