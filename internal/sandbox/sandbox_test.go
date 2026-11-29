package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// inFlatpak hace de cuenta que osat corre como Flatpak (crea el /.flatpak-info de mentira).
func inFlatpak(t *testing.T) {
	t.Helper()
	f := filepath.Join(t.TempDir(), ".flatpak-info")
	if err := os.WriteFile(f, []byte("[Application]\nname=io.github.brunomick.osat\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := flatpakInfo
	flatpakInfo = f
	t.Cleanup(func() { flatpakInfo = old })
}

func outsideFlatpak(t *testing.T) {
	t.Helper()
	old := flatpakInfo
	flatpakInfo = filepath.Join(t.TempDir(), "no-existe")
	t.Cleanup(func() { flatpakInfo = old })
}

func TestHostOutside(t *testing.T) {
	outsideFlatpak(t)
	cmd := exec.Command("/bin/bash", "-l")
	cmd.Dir = "/home/ana"
	got := Host(cmd)
	if !slices.Equal(got.Args, []string{"/bin/bash", "-l"}) || got.Dir != "/home/ana" {
		t.Fatalf("fuera de Flatpak cambió el comando: %q en %q", got.Args, got.Dir)
	}
}

func TestHostInside(t *testing.T) {
	inFlatpak(t)
	t.Setenv("TERM", "dumb") // que TERM=xterm-256color no venga ya del entorno
	cmd := exec.Command("/bin/bash", "-l")
	cmd.Dir = "/home/ana"
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "PWD=/home/ana")
	got := Host(cmd)
	want := []string{"flatpak-spawn", "--host", "--directory=/home/ana", "--env=TERM=xterm-256color", "--env=PWD=/home/ana", "/bin/bash", "-l"}
	if !slices.Equal(got.Args, want) {
		t.Fatalf("args = %q\nquería  %q", got.Args, want)
	}
	if got.Dir != "" {
		t.Fatalf("la carpeta es del sistema, no del sandbox: Dir = %q", got.Dir)
	}
}

func TestHostPath(t *testing.T) {
	outsideFlatpak(t)
	if got := HostPath("/etc/shells"); got != "/etc/shells" {
		t.Fatalf("fuera de Flatpak: %q", got)
	}
	inFlatpak(t)
	if got := HostPath("/etc/shells"); got != "/run/host/etc/shells" {
		t.Fatalf("en Flatpak: %q", got)
	}
}
