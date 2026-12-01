package remote

import (
	"bufio"
	"context"
	"encoding/base64"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"osat/internal/applog"
	"osat/internal/i18n"
	"osat/internal/localterm"
	"osat/internal/portfwd"
	"osat/internal/vt"
)

// ---------- terminal dentro de un contenedor ----------

// podShell entra con bash si el contenedor lo tiene, si no con sh.
const podShell = "if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi"

// OpenShell abre una pestaña de terminal dentro de un contenedor (kubectl exec -it).
func (k *Kube) OpenShell(id, ns, pod, container string, cols, rows int) (SessionInfo, error) {
	cl, err := k.get(id)
	if err != nil {
		return SessionInfo{}, err
	}
	if !validKubeName(ns) || !validKubeName(pod) || (container != "" && !validKubeName(container)) {
		return SessionInfo{}, i18n.Err("kube.badName", pod)
	}
	args := []string{"exec", "-it", "-n", ns, pod}
	if container != "" {
		args = append(args, "-c", container)
	}
	args = append(args, "--", "sh", "-c", podShell)
	title := pod
	if cols <= 0 {
		cols = 120
	}
	if rows <= 0 {
		rows = 32
	}
	if cl.kind == KubeServer {
		c, _ := k.m.store.Get(cl.sshCon)
		if err := cl.ssh.acquire(); err != nil {
			return SessionInfo{}, err
		}
		s, err := k.m.startShellCmd(cl.ssh, c, cols, rows, false, (&sshRunner{}).line(args))
		if err != nil {
			cl.ssh.release()
			return SessionInfo{}, err
		}
		s.title = title
		slog.Info("kubernetes: terminal en el contenedor", "cluster", cl.title, "pod", pod)
		return SessionInfo{ID: s.ID, Kind: KindTerminal, ConnID: c.ID, Title: title}, nil
	}
	lr := cl.local
	env := append([]string{"PATH=" + pathWith(lr.bin)}, lr.env...)
	p, err := localterm.StartProgramEnv("kubectl", lr.bin, lr.args(args), env, cols, rows)
	if err != nil {
		return SessionInfo{}, err
	}
	s := &Session{ID: uuid.NewString(), Kind: KindTerminal, ConnID: LocalConnID, name: title, local: p, stdin: p,
		ready: make(chan struct{}), screen: vt.New(cols, rows), title: title}
	k.m.register(s)
	slog.Info("kubernetes: terminal en el contenedor", "cluster", cl.title, "pod", pod)
	dataEvt := "term:data:" + s.ID
	read := make(chan struct{})
	started := time.Now()
	go func() {
		defer close(read)
		defer applog.Recover("kubernetes: terminal")
		select {
		case <-s.ready:
		case <-time.After(5 * time.Second):
		}
		buf := make([]byte, 32*1024)
		for {
			n, err := p.Read(buf)
			if n > 0 {
				s.screen.Write(buf[:n])
				k.m.emit(dataEvt, base64.StdEncoding.EncodeToString(buf[:n]))
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer applog.Recover("kubernetes: fin de la terminal")
		p.Wait()
		time.Sleep(150 * time.Millisecond)
		p.Close()
		<-read
		msg := ""
		if time.Since(started) < 10*time.Second {
			msg = i18n.T("kube.shellEnded")
		}
		k.m.emit("term:exit:"+s.ID, msg)
		k.m.Close(s.ID)
	}()
	return SessionInfo{ID: s.ID, Kind: KindTerminal, ConnID: LocalConnID, Title: title}, nil
}

func pathWith(bin string) string {
	return filepath.Dir(bin) + string(os.PathListSeparator) + os.Getenv("PATH")
}

// ---------- reenvío de puertos ----------

// KubeForward es un reenvío de un pod o servicio a un puerto de esta PC.
type KubeForward struct {
	ID        string `json:"id"`
	Namespace string `json:"namespace"`
	Target    string `json:"target"`
	Port      int    `json:"port"`
	LocalPort int    `json:"localPort"`
	Status    string `json:"status"` // running | error
	Error     string `json:"error,omitempty"`
}

type kubeFwd struct {
	KubeForward
	cluster string
	stop    func()
}

// ForwardStart reenvía target:port (pod/x, service/x, deployment/x) a 127.0.0.1:localPort
// (0 o un puerto ocupado = el primero libre desde port).
func (k *Kube) ForwardStart(id, ns, target string, port, localPort int) (KubeForward, error) {
	cl, err := k.get(id)
	if err != nil {
		return KubeForward{}, err
	}
	kind, name, ok := strings.Cut(target, "/")
	if !validKubeName(ns) || !ok || !validKubeName(name) || (kind != "pod" && kind != "service" && kind != "svc" && kind != "deployment" && kind != "statefulset") {
		return KubeForward{}, i18n.Err("kube.badName", target)
	}
	if port < 1 || port > 65535 {
		return KubeForward{}, i18n.Err("kube.badPort", port)
	}
	if localPort <= 0 {
		localPort = port
	}
	localPort = portfwd.FreePort(localPort)
	f := &kubeFwd{KubeForward: KubeForward{ID: uuid.NewString(), Namespace: ns, Target: target, Port: port, LocalPort: localPort, Status: "running"}, cluster: id}
	notify := func() { k.m.emit("kube:fwd:" + id) }
	fail := func(msg string) {
		k.mu.Lock()
		if f.Status == "running" {
			f.Status, f.Error = "error", msg
		}
		k.mu.Unlock()
		notify()
	}

	if cl.kind == KubeServer {
		ctx, cancel := context.WithTimeout(context.Background(), kubeTimeout)
		pf, remotePort, err := startPortForward(ctx, cl.ssh.client, ns, target, port)
		cancel()
		if err != nil {
			return KubeForward{}, err
		}
		client := cl.ssh.client
		ln, err := portfwd.Listen(localPort, func(ctx context.Context) (net.Conn, error) {
			return client.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(remotePort)))
		})
		if err != nil {
			pf.stop()
			return KubeForward{}, err
		}
		f.stop = func() { ln.Close(); pf.stop() }
		go func() {
			<-pf.done
			ln.Close()
			fail(kubeEnded(pf))
		}()
	} else {
		lr := cl.local
		ctx, cancel := context.WithCancel(context.Background())
		c := lr.cmd(ctx, []string{"port-forward", "-n", ns, target, strconv.Itoa(localPort) + ":" + strconv.Itoa(port), "--address", "127.0.0.1"})
		out, err := c.StdoutPipe()
		if err != nil {
			cancel()
			return KubeForward{}, err
		}
		var errMu sync.Mutex
		var errTail []string
		c.Stderr = &lineWriter{fn: func(s string) {
			if s = strings.TrimSpace(s); s == "" {
				return
			}
			errMu.Lock()
			errTail = append(errTail, s)
			if len(errTail) > 5 {
				errTail = errTail[1:]
			}
			errMu.Unlock()
		}}
		if err := c.Start(); err != nil {
			cancel()
			return KubeForward{}, err
		}
		ready := make(chan struct{})
		var once sync.Once
		go func() {
			sc := bufio.NewScanner(out)
			for sc.Scan() {
				if strings.Contains(sc.Text(), "Forwarding from") {
					once.Do(func() { close(ready) })
				}
			}
		}()
		exited := make(chan error, 1)
		go func() { exited <- c.Wait() }()
		select {
		case <-ready:
		case err := <-exited:
			cancel()
			errMu.Lock()
			msg := strings.Join(errTail, " ")
			errMu.Unlock()
			return KubeForward{}, kubeError(msg, err)
		case <-time.After(kubeTimeout):
			cancel()
			return KubeForward{}, i18n.Err("remote.kubectlTookTooLongTo")
		}
		f.stop = cancel
		go func() {
			err := <-exited
			if ctx.Err() != nil {
				return
			}
			errMu.Lock()
			msg := strings.Join(errTail, " ")
			errMu.Unlock()
			fail(kubeError(msg, err).Error())
		}()
	}
	k.mu.Lock()
	k.fwds[f.ID] = f
	k.mu.Unlock()
	slog.Info("kubernetes: reenvío", "cluster", cl.title, "target", target, "port", port, "local", localPort)
	return f.KubeForward, nil
}

// ForwardStop detiene un reenvío.
func (k *Kube) ForwardStop(fid string) {
	k.mu.Lock()
	f := k.fwds[fid]
	delete(k.fwds, fid)
	k.mu.Unlock()
	if f != nil {
		f.stop()
		k.m.emit("kube:fwd:" + f.cluster)
	}
}

// Forwards lista los reenvíos de un cluster.
func (k *Kube) Forwards(id string) []KubeForward {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := []KubeForward{}
	for _, f := range k.fwds {
		if f.cluster == id {
			out = append(out, f.KubeForward)
		}
	}
	return out
}
