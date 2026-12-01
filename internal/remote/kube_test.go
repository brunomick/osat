package remote

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Un namespace "pagos" como lo devolvería `kubectl get deploy,sts,...,pvc -o json`.
const kubeFixture = `{"items":[
 {"kind":"Deployment","metadata":{"name":"api","creationTimestamp":"2026-11-01T10:00:00Z","annotations":{"deployment.kubernetes.io/revision":"7"}},
  "spec":{"replicas":3,"selector":{"matchLabels":{"app":"api"}},"template":{"metadata":{"labels":{"app":"api"}},"spec":{"containers":[
   {"name":"api","image":"repo/api:2.14.1","ports":[{"containerPort":8080}],"resources":{"limits":{"memory":"512Mi"},"requests":{"cpu":"2","memory":"1Gi"}},
    "readinessProbe":{"httpGet":{"path":"/health"}},"env":[{"name":"DB_PASSWORD","value":"hunter2"},{"name":"LOG_LEVEL","value":"info"},{"name":"API_TOKEN","valueFrom":{"secretKeyRef":{"name":"s","key":"t"}}}]}]}}},
  "status":{"replicas":3,"readyReplicas":3}},
 {"kind":"Deployment","metadata":{"name":"worker","creationTimestamp":"2026-11-01T10:00:00Z"},
  "spec":{"replicas":2,"selector":{"matchLabels":{"app":"worker"}},"template":{"metadata":{"labels":{"app":"worker"}},"spec":{"containers":[
   {"name":"worker","image":"repo/worker:2.15.0","resources":{"limits":{"memory":"512Mi"}}}]}}},
  "status":{"replicas":2,"readyReplicas":0}},
 {"kind":"StatefulSet","metadata":{"name":"postgres"},
  "spec":{"replicas":1,"selector":{"matchLabels":{"app":"pg"}},"template":{"metadata":{"labels":{"app":"pg"}},"spec":{"containers":[{"name":"pg","image":"postgres:16"}]}}},
  "status":{"replicas":1,"readyReplicas":1}},
 {"kind":"CronJob","metadata":{"name":"reporte"},"spec":{"schedule":"0 3 * * *","jobTemplate":{"spec":{"template":{"metadata":{"labels":{"job":"rep"}},"spec":{"containers":[{"name":"r","image":"repo/rep:latest"}]}}}}},
  "status":{"lastScheduleTime":"2026-12-01T03:00:00Z","lastSuccessfulTime":"2026-12-01T03:18:00Z"}},
 {"kind":"ReplicaSet","metadata":{"name":"api-7f9c","creationTimestamp":"2026-11-30T09:00:00Z","annotations":{"deployment.kubernetes.io/revision":"7"},"ownerReferences":[{"kind":"Deployment","name":"api"}]},
  "spec":{"template":{"spec":{"containers":[{"name":"api","image":"repo/api:2.14.1"}]}}}},
 {"kind":"ReplicaSet","metadata":{"name":"worker-5b8d","creationTimestamp":"2026-12-01T14:02:00Z","annotations":{"deployment.kubernetes.io/revision":"12"},"ownerReferences":[{"kind":"Deployment","name":"worker"}]},
  "spec":{"template":{"spec":{"containers":[{"name":"worker","image":"repo/worker:2.15.0"}]}}}},
 {"kind":"Pod","metadata":{"name":"api-7f9c-a","labels":{"app":"api"},"ownerReferences":[{"kind":"ReplicaSet","name":"api-7f9c"}]},
  "spec":{"nodeName":"node-1","containers":[{"name":"api","image":"repo/api:2.14.1","ports":[{"containerPort":8080}]}]},
  "status":{"phase":"Running","podIP":"10.0.0.5","containerStatuses":[{"name":"api","ready":true,"restartCount":0,"state":{"running":{"startedAt":"2026-11-30T09:01:00Z"}}}]}},
 {"kind":"Pod","metadata":{"name":"worker-5b8d-q","labels":{"app":"worker"},"ownerReferences":[{"kind":"ReplicaSet","name":"worker-5b8d"}]},
  "spec":{"nodeName":"node-2","containers":[{"name":"worker","image":"repo/worker:2.15.0","resources":{"limits":{"memory":"512Mi"}}}]},
  "status":{"phase":"Running","containerStatuses":[{"name":"worker","ready":false,"restartCount":14,
   "state":{"waiting":{"reason":"CrashLoopBackOff","message":"back-off 5m0s"}},
   "lastState":{"terminated":{"reason":"OOMKilled","exitCode":137,"finishedAt":"2026-12-01T15:40:00Z"}}}]}},
 {"kind":"Pod","metadata":{"name":"postgres-0","labels":{"app":"pg"},"ownerReferences":[{"kind":"StatefulSet","name":"postgres"}]},
  "spec":{"nodeName":"node-1","containers":[{"name":"pg","image":"postgres:16"}],"volumes":[{"name":"data","persistentVolumeClaim":{"claimName":"data-postgres-0"}}]},
  "status":{"phase":"Running","containerStatuses":[{"name":"pg","ready":true,"restartCount":1,"state":{"running":{"startedAt":"2026-11-20T00:00:00Z"}}}]}},
 {"kind":"Pod","metadata":{"name":"debug","labels":{"run":"debug"},"creationTimestamp":"2026-12-01T10:00:00Z"},
  "spec":{"containers":[{"name":"debug","image":"busybox"}]},
  "status":{"phase":"Pending","conditions":[{"type":"PodScheduled","status":"False","reason":"Unschedulable","message":"0/3 nodes are available: 3 Insufficient memory."}]}},
 {"kind":"Service","metadata":{"name":"api"},"spec":{"type":"ClusterIP","selector":{"app":"api"},"ports":[{"port":80,"targetPort":8080}]}},
 {"kind":"Service","metadata":{"name":"postgres"},"spec":{"type":"LoadBalancer","selector":{"app":"pg"},"ports":[{"port":5432}]}},
 {"kind":"Ingress","metadata":{"name":"api"},"spec":{"tls":[{"hosts":["api.pagos.ejemplo.com"]}],"rules":[{"host":"api.pagos.ejemplo.com","http":{"paths":[{"path":"/","backend":{"service":{"name":"api"}}}]}}]}},
 {"kind":"PersistentVolumeClaim","metadata":{"name":"data-postgres-0"},"spec":{"resources":{"requests":{"storage":"50Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"50Gi"}}}
]}`

var kubeNow = time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC)

func fixtureObjects(t *testing.T) []kObject {
	t.Helper()
	var l kList
	if err := json.Unmarshal([]byte(kubeFixture), &l); err != nil {
		t.Fatal(err)
	}
	return l.Items
}

func appByID(apps []KubeApp, id string) *KubeApp {
	for i := range apps {
		if apps[i].ID == id {
			return &apps[i]
		}
	}
	return nil
}

func TestBuildApps(t *testing.T) {
	apps := buildApps(fixtureObjects(t), kubeNow)
	if len(apps) != 5 {
		t.Fatalf("aplicaciones: %d %+v", len(apps), apps)
	}
	// Las que tienen problemas van primero.
	if apps[0].Health != "bad" {
		t.Fatalf("primero va lo roto: %+v", apps[0])
	}
	api := appByID(apps, "deployment/api")
	if api == nil || api.Health != "ok" || api.Ready != 3 || api.Desired != 3 || api.Version != "2.14.1" || api.Role != "app" {
		t.Fatalf("api: %+v", api)
	}
	if len(api.Services) != 1 || api.Services[0].Name != "api" || len(api.URLs) != 1 || api.URLs[0] != "https://api.pagos.ejemplo.com" {
		t.Fatalf("api servicios/urls: %+v %+v", api.Services, api.URLs)
	}
	if len(api.Pods) != 1 || api.Pods[0].Node != "node-1" || !api.Pods[0].Ready {
		t.Fatalf("api pods: %+v", api.Pods)
	}
	w := appByID(apps, "deployment/worker")
	if w == nil || w.Health != "bad" || len(w.Problems) != 1 {
		t.Fatalf("worker: %+v", w)
	}
	if p := w.Problems[0]; p.Code != "oom" || p.Limit != "512Mi" || p.Count != 14 || p.Pod != "worker-5b8d-q" || len(p.Pods) != 1 {
		t.Fatalf("worker problema: %+v", p)
	}
	pg := appByID(apps, "statefulset/postgres")
	if pg == nil || pg.Role != "database" || len(pg.Disks) != 1 || pg.Disks[0].Size != "50Gi" || len(pg.Services) != 1 {
		t.Fatalf("postgres: %+v", pg)
	}
	cron := appByID(apps, "cronjob/reporte")
	if cron == nil || cron.Role != "cron" || cron.Schedule != "0 3 * * *" || cron.Health != "ok" {
		t.Fatalf("cron: %+v", cron)
	}
	dbg := appByID(apps, "pod/debug")
	if dbg == nil || len(dbg.Problems) != 1 || dbg.Problems[0].Code != "pendingResources" {
		t.Fatalf("pod suelto pendiente: %+v", dbg)
	}
}

func TestMergeProblem(t *testing.T) {
	var list []KubeProblem
	list = mergeProblem(list, KubeProblem{Code: "oom", Container: "w", Pod: "w-1", Count: 3, Since: "2026-12-01T10:00:00Z"})
	list = mergeProblem(list, KubeProblem{Code: "oom", Container: "w", Pod: "w-2", Count: 5, Since: "2026-12-01T11:00:00Z"})
	list = mergeProblem(list, KubeProblem{Code: "imagepull", Container: "w", Pod: "w-3"})
	if len(list) != 2 || strings.Join(list[0].Pods, ",") != "w-1,w-2" || list[0].Count != 5 || list[0].Since != "2026-12-01T11:00:00Z" {
		t.Fatalf("%+v", list)
	}
}

func TestPodProblemCodes(t *testing.T) {
	cases := map[string]string{
		`{"status":{"phase":"Pending","containerStatuses":[{"name":"c","state":{"waiting":{"reason":"ImagePullBackOff"}}}]}}`:                                                                                         "imagepull",
		`{"status":{"phase":"Pending","containerStatuses":[{"name":"c","state":{"waiting":{"reason":"CreateContainerConfigError","message":"secret \"x\" not found"}}}]}}`:                                            "config",
		`{"status":{"phase":"Running","containerStatuses":[{"name":"c","restartCount":3,"state":{"waiting":{"reason":"CrashLoopBackOff"}},"lastState":{"terminated":{"reason":"Error","exitCode":1}}}]}}`:             "crashloop",
		`{"metadata":{"creationTimestamp":"2026-12-01T10:00:00Z"},"status":{"phase":"Pending","conditions":[{"type":"PodScheduled","status":"False","message":"pod has unbound immediate PersistentVolumeClaims"}]}}`: "pendingVolume",
		`{"status":{"phase":"Failed","reason":"Evicted","message":"The node was low on resource: memory."}}`:                                                                                                          "evicted",
		`{"status":{"phase":"Running","containerStatuses":[{"name":"c","ready":false,"state":{"running":{"startedAt":"2026-12-01T10:00:00Z"}}}]}}`:                                                                    "notReady",
	}
	for raw, want := range cases {
		var p kObject
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		got := podProblem(p, kubeNow)
		if got == nil || got.Code != want {
			t.Errorf("%s: %+v, quería %s", raw, got, want)
		}
	}
	// Un pod recién creado y pendiente todavía está arrancando.
	var fresh kObject
	_ = json.Unmarshal([]byte(`{"metadata":{"creationTimestamp":"2026-12-01T15:59:30Z"},"status":{"phase":"Pending"}}`), &fresh)
	if p := podProblem(fresh, kubeNow); p != nil {
		t.Errorf("recién creado: %+v", p)
	}
}

func TestKubeActionArgs(t *testing.T) {
	ok := []struct {
		a    KubeAction
		want string
	}{
		{KubeAction{Action: "restart", Namespace: "pagos", Target: "deployment/api"}, "rollout restart deployment/api -n pagos"},
		{KubeAction{Action: "undo", Namespace: "pagos", Target: "deployment/api", Revision: 6}, "rollout undo deployment/api --to-revision=6 -n pagos"},
		{KubeAction{Action: "scale", Namespace: "pagos", Target: "statefulset/db", Replicas: 0}, "scale statefulset/db --replicas=0 -n pagos"},
		{KubeAction{Action: "memory", Namespace: "pagos", Target: "deployment/worker", Container: "worker", Memory: "1Gi"}, "set resources deployment/worker -c worker --limits=memory=1Gi -n pagos"},
		{KubeAction{Action: "deletePod", Namespace: "pagos", Target: "pod/worker-5b8d-q"}, "delete pod worker-5b8d-q --wait=false -n pagos"},
	}
	for _, c := range ok {
		args, err := c.a.args()
		if err != nil || strings.Join(args, " ") != c.want {
			t.Errorf("%+v: %q %v", c.a, strings.Join(args, " "), err)
		}
	}
	args, err := KubeAction{Action: "runCron", Namespace: "x", Target: "cronjob/reporte"}.args()
	if err != nil || args[0] != "create" || !strings.HasPrefix(args[2], "reporte-manual-") || args[3] != "--from=cronjob/reporte" {
		t.Errorf("runCron: %v %v", args, err)
	}
	bad := []KubeAction{
		{Action: "restart", Namespace: "pagos", Target: "pod/x"},
		{Action: "restart", Namespace: "Pagos; rm", Target: "deployment/api"},
		{Action: "restart", Namespace: "pagos", Target: "deployment/api --all"},
		{Action: "scale", Namespace: "pagos", Target: "deployment/api", Replicas: 500},
		{Action: "memory", Namespace: "pagos", Target: "deployment/api", Container: "api", Memory: "1Gi; ls"},
		{Action: "apply", Namespace: "pagos", Target: "deployment/api"},
		{Action: "runCron", Namespace: "pagos", Target: "deployment/api"},
	}
	for _, a := range bad {
		if _, err := a.args(); err == nil {
			t.Errorf("debería rechazar %+v", a)
		}
	}
}

func TestRedaction(t *testing.T) {
	desc := `Containers:
  api:
    Image:  repo/api:2.14.1
    Environment:
      DB_PASSWORD:  hunter2
      LOG_LEVEL:    info
      API_TOKEN:    <set to the key 't' in secret 's'>  Optional: false
      POD_IP:        (v1:status.podIP)
    Mounts:
      /data from data (rw)
Events:  <none>`
	got := redactDescribe(desc)
	if strings.Contains(got, "hunter2") || strings.Contains(got, "LOG_LEVEL:    info") {
		t.Fatalf("quedaron valores: %s", got)
	}
	if !strings.Contains(got, "<set to the key 't' in secret 's'>") || !strings.Contains(got, "(v1:status.podIP)") || !strings.Contains(got, "/data from data") {
		t.Fatalf("se tapó de más: %s", got)
	}
	logs := `connecting to postgres://app:s3cr3t@db:5432/x password=abc123 Authorization: Bearer abcdefghijkl token="zzz999" AKIAABCDEFGHIJKLMNOP`
	r := RedactSecrets(logs)
	for _, s := range []string{"s3cr3t", "abc123", "abcdefghijkl", "zzz999", "AKIAABCDEFGHIJKLMNOP"} {
		if strings.Contains(r, s) {
			t.Errorf("quedó %q en %s", s, r)
		}
	}
	if !strings.Contains(r, "postgres://app:") || !strings.Contains(r, "@db:5432") {
		t.Errorf("la URL se rompió: %s", r)
	}
}

func TestParseKubeconfig(t *testing.T) {
	raw := `{"current-context":"staging","clusters":[{"name":"c1","cluster":{"server":"https://1.2.3.4","certificate-authority-data":"DATA+OMITTED"}},{"name":"c2","cluster":{"server":"https://k8s.prod"}}],
	"contexts":[{"name":"staging","context":{"cluster":"c1","user":"u","namespace":"web"}},{"name":"prod-eks","context":{"cluster":"c2","user":"u2"}}],
	"users":[{"name":"u","user":{"token":"REDACTED"}}]}`
	list, err := parseKubeconfig([]byte(raw))
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	if list[0].Name != "prod-eks" || !list[0].Prod || list[0].Server != "https://k8s.prod" {
		t.Errorf("prod: %+v", list[0])
	}
	if list[1].Name != "staging" || list[1].Prod || !list[1].Current || list[1].Namespace != "web" {
		t.Errorf("staging: %+v", list[1])
	}
	for _, n := range []string{"production", "eks-prod-1", "PRD"} {
		if !looksProd(n) {
			t.Errorf("%s debería parecer producción", n)
		}
	}
	for _, n := range []string{"product-team-dev", "staging", "kind-local"} {
		if looksProd(n) {
			t.Errorf("%s no debería parecer producción", n)
		}
	}
}

func TestBuildChanges(t *testing.T) {
	evs := []kEvent{
		{InvolvedObject: struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		}{"Pod", "worker-5b8d-q"}, Reason: "BackOff", Message: "Back-off restarting failed container", Type: "Warning", Count: 40, LastTimestamp: "2026-12-01T15:41:00Z"},
		{Reason: "Pulled", Type: "Normal", LastTimestamp: "2026-12-01T15:00:00Z"},
		{Reason: "ScalingReplicaSet", Type: "Normal", Message: "Scaled up replica set worker-5b8d to 2", LastTimestamp: "2026-12-01T14:02:00Z"},
		{Reason: "BackOff", Type: "Warning", LastTimestamp: "2026-11-20T00:00:00Z"},
	}
	ch := buildChanges(evs, fixtureObjects(t), kubeNow, 24*time.Hour)
	var types []string
	for _, c := range ch {
		types = append(types, c.Type+":"+c.Object)
	}
	got := strings.Join(types, " ")
	want := "warning:pod/worker-5b8d-q restart:pod/worker-5b8d-q rollout:deployment/worker scale:/"
	if !strings.HasPrefix(got, "warning:pod/worker-5b8d-q restart:pod/worker-5b8d-q") || !strings.Contains(got, "rollout:deployment/worker") || strings.Contains(got, "rollout:deployment/api") {
		t.Fatalf("línea de tiempo: %s (quería algo como %s)", got, want)
	}
	for _, c := range ch {
		if c.Type == "rollout" && c.Image != "repo/worker:2.15.0" {
			t.Errorf("rollout sin imagen: %+v", c)
		}
	}
}

func TestScanObjects(t *testing.T) {
	var tot KubeScan
	usage := map[string][2]int64{"api-7f9c-a": {100, 300 << 20}}
	fs := scanObjects(fixtureObjects(t), usage, kubeNow, &tot)
	has := func(code, obj string) *KubeFinding {
		for i := range fs {
			if fs[i].Code == code && fs[i].Object == obj {
				return &fs[i]
			}
		}
		return nil
	}
	if f := has("secretInEnv", "deployment/api"); f == nil || f.Params["name"] != "DB_PASSWORD" || f.Severity != "bad" {
		t.Errorf("secreto en env: %+v", f)
	}
	for _, f := range fs {
		if f.Code == "secretInEnv" && f.Params["name"] != "DB_PASSWORD" {
			t.Errorf("no es un secreto: %+v", f)
		}
		for _, v := range f.Params {
			if strings.Contains(v, "hunter2") {
				t.Fatalf("el valor del secreto se filtró: %+v", f)
			}
		}
	}
	if has("problem.oom", "deployment/worker") == nil {
		t.Error("falta el problema de memoria del worker")
	}
	if has("noMemoryLimit", "statefulset/postgres") == nil {
		t.Error("falta: postgres sin límite de memoria")
	}
	if has("latestTag", "cronjob/reporte") == nil {
		t.Error("falta: imagen latest")
	}
	if has("publicService", "service/postgres") == nil {
		t.Error("falta: servicio LoadBalancer")
	}
	if f := has("overCPU", "deployment/api"); f == nil || f.Params["requested"] != "2" || f.Params["used"] != "100m" {
		t.Errorf("sobredimensionado: %+v", f)
	}
	if tot.CPURequested != 2000 || tot.CPUUsed != 100 {
		t.Errorf("totales: %+v", tot)
	}
}

func TestParseLs(t *testing.T) {
	gnu := "total 12\ndrwxr-xr-x 1 root root 4096 Dec  1 10:00 .\ndrwxr-xr-x 1 root root 4096 Dec  1 10:00 ..\n-rw-r--r-- 1 app app 1234 Nov 30 09:01 config file.yaml\nlrwxrwxrwx 1 root root 7 Jan  2  2026 bin -> usr/bin\ndrwxr-xr-x 2 root root 4096 Dec  1 10:00 logs\n"
	fs := parseLs(gnu)
	if len(fs) != 3 || fs[0].Name != "logs" || !fs[0].Dir || fs[1].Name != "bin" || fs[1].Link != "usr/bin" || fs[2].Name != "config file.yaml" || fs[2].Size != 1234 {
		t.Fatalf("ls: %+v", fs)
	}
}

func TestKubeHelpers(t *testing.T) {
	if kubeCPU("250m") != 250 || kubeCPU("2") != 2000 || kubeCPU("0.5") != 500 || kubeCPU("1500000n") != 1 {
		t.Error("kubeCPU")
	}
	if kubeMem("512Mi") != 512<<20 || kubeMem("1G") != 1e9 || kubeMem("") != 0 {
		t.Error("kubeMem")
	}
	if fmtCPU(2000) != "2" || fmtCPU(150) != "150m" || fmtMem(1<<30) != "1Gi" || fmtMem(300<<20) != "300Mi" {
		t.Error("fmt")
	}
	if kubeQuote("deployment/api") != "deployment/api" || kubeQuote("a b") != "'a b'" || kubeQuote("it's") != `'it'\''s'` {
		t.Error("kubeQuote")
	}
	if imageVersion("repo/api:2.15.0") != "2.15.0" || imageVersion("localhost:5000/api") != "latest" || imageVersion("busybox") != "latest" {
		t.Error("imageVersion")
	}
	if !validKubeContext("arn:aws:eks:us-east-1:123:cluster/prod") || validKubeContext("-x") || validKubeContext("a b") {
		t.Error("validKubeContext")
	}
	cl := &kubeCluster{kind: KubeLocal, context: "prod-eks"}
	if got := cl.commandLine([]string{"rollout", "restart", "deployment/api", "-n", "pagos"}); got != "kubectl --context prod-eks rollout restart deployment/api -n pagos" {
		t.Errorf("commandLine: %s", got)
	}
}
