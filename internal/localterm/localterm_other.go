//go:build !windows

package localterm

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/creack/pty"

	"osat/internal/i18n"
	"osat/internal/sandbox"
)

// detect ofrece primero la shell del usuario ($SHELL) y después las conocidas
// de /etc/shells (bash, zsh, fish, sh) que estén instaladas, sin repetir.
func detect() []Shell {
	if !sandbox.Flatpak() {
		return detectFrom("/etc/shells", os.Getenv("SHELL"), false)
	}
	// Flatpak pone SHELL=/bin/sh en el sandbox: la del usuario es la de su línea en el /etc/passwd del sistema.
	userShell := os.Getenv("SHELL")
	if u, err := user.Current(); err == nil {
		if s := loginShell(sandbox.HostPath("/etc/passwd"), u.Username); s != "" {
			userShell = s
		}
	}
	return detectFrom(sandbox.HostPath("/etc/shells"), userShell, true)
}

// loginShell es la shell de inicio de sesión de user en el archivo passwd (vacía si no está).
func loginShell(passwd, user string) string {
	b, err := os.ReadFile(passwd)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Split(line, ":"); len(f) == 7 && f[0] == user {
			return strings.TrimSpace(f[6])
		}
	}
	return ""
}

// detectFrom ofrece primero userShell y después las conocidas de shellsFile. host: son las del sistema y se
// abren afuera del sandbox de Flatpak, donde no se ven sus programas; se ofrecen sin comprobar que estén
// instaladas.
func detectFrom(shellsFile, userShell string, host bool) []Shell {
	installed := executable
	if host {
		installed = func(string) bool { return true }
	}
	var out []Shell
	seen := map[string]bool{}
	add := func(p string) {
		name := filepath.Base(p)
		if !filepath.IsAbs(p) || seen[name] || !installed(p) {
			return
		}
		seen[name] = true
		// Como shell de inicio de sesión (-l), igual que la Terminal de macOS: lee ~/.profile.
		out = append(out, Shell{ID: name, Name: name, path: p, args: []string{"-l"}})
	}
	add(userShell)
	known := map[string]bool{"bash": true, "zsh": true, "fish": true, "sh": true}
	if b, err := os.ReadFile(shellsFile); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if p := strings.TrimSpace(line); known[filepath.Base(p)] {
				add(p)
			}
		}
	}
	add("/bin/sh") // siempre está, aunque falte /etc/shells
	return out
}

func executable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
}

type proc struct {
	cmd  *exec.Cmd
	pty  *os.File
	done chan struct{} // se cierra cuando la shell termina
	once sync.Once
	err  error
}

func start(sh Shell, dir string, cols, rows int) (Proc, error) {
	cmd := exec.Command(sh.path, sh.args...)
	cmd.Dir = dir
	// PWD: exec solo lo agrega si no se le pasa Env.
	cmd.Env = append(append(os.Environ(), "TERM=xterm-256color", "PWD="+dir), sh.env...)
	// En Flatpak la shell corre en el sistema (flatpak-spawn --host) y la pty no es la terminal de control
	// de este lado: así la toma la shell de allá, y andan Ctrl+C, Ctrl+Z, sudo y el cambio de tamaño.
	cmd = sandbox.Host(cmd)
	attrs := &syscall.SysProcAttr{Setsid: true, Setctty: !sandbox.Flatpak()}
	f, err := pty.StartWithAttrs(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}, attrs)
	if err != nil {
		return nil, i18n.Err("remote.couldnTOpenSV", sh.Name, err)
	}
	p := &proc{cmd: cmd, pty: f, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

func (p *proc) Read(b []byte) (int, error)  { return p.pty.Read(b) }
func (p *proc) Write(b []byte) (int, error) { return p.pty.Write(b) }
func (p *proc) Wait()                       { <-p.done }

func (p *proc) Resize(cols, rows int) error {
	return pty.Setsize(p.pty, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

// Close termina la shell (y lo que haya lanzado en su grupo, como al cerrar una
// ventana de terminal) y cierra la consola. Se hace una sola vez.
func (p *proc) Close() error {
	p.once.Do(func() {
		select {
		case <-p.done: // ya terminó: su pid podría ser de otro proceso
		default:
			// pty.Start la deja como líder de su sesión: su grupo tiene su pid.
			_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGHUP)
		}
		p.err = p.pty.Close()
	})
	return p.err
}
