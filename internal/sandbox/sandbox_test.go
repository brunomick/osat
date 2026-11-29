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
	t.Setenv("TERM", "xterm-256color") // aunque el sandbox ya la tenga: la shell del sistema no la hereda
	cmd := exec.Command("/bin/bash", "-l")
	cmd.Dir = "/home/ana"
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "PWD=/home/ana")
	got := Host(cmd)
	want := []string{"flatpak-spawn", "--host", "--watch-bus", "--directory=/home/ana", "--env=TERM=xterm-256color", "--env=PWD=/home/ana", "/bin/bash", "-l"}
	if !slices.Equal(got.Args, want) {
		t.Fatalf("args = %q\nquería  %q", got.Args, want)
	}
	if got.Dir != "" {
		t.Fatalf("la carpeta es del sistema, no del sandbox: Dir = %q", got.Dir)
	}
}

// En Flatpak, XDG_CONFIG_HOME apunta a ~/.var/app/...: osat sigue usando la del sistema, para tener las
// mismas conexiones que con el .deb.
func TestConfigDirFlatpak(t *testing.T) {
	inFlatpak(t)
	t.Setenv("HOME", "/home/ana")
	t.Setenv("XDG_CONFIG_HOME", "/home/ana/.var/app/io.github.brunomick.osat/config")
	t.Setenv("HOST_XDG_CONFIG_HOME", "")
	if got, err := ConfigDir(); err != nil || got != "/home/ana/.config" {
		t.Fatalf("ConfigDir() = %q, %v", got, err)
	}
	// Si el sistema tiene su propia XDG_CONFIG_HOME, Flatpak la pasa como HOST_XDG_CONFIG_HOME.
	t.Setenv("HOST_XDG_CONFIG_HOME", "/datos/config")
	if got, err := ConfigDir(); err != nil || got != "/datos/config" {
		t.Fatalf("con HOST_XDG_CONFIG_HOME: %q, %v", got, err)
	}
}

func TestConfigDirOutside(t *testing.T) {
	outsideFlatpak(t)
	want, _ := os.UserConfigDir()
	if got, err := ConfigDir(); err != nil || got != want {
		t.Fatalf("ConfigDir() = %q, %v; quería %q", got, err, want)
	}
}

// La papelera y los datos del usuario son los del sistema, no ~/.var/app/<id>/data.
func TestDataHome(t *testing.T) {
	inFlatpak(t)
	t.Setenv("HOME", "/home/ana")
	t.Setenv("XDG_DATA_HOME", "/home/ana/.var/app/io.github.brunomick.osat/data")
	t.Setenv("HOST_XDG_DATA_HOME", "")
	if got := DataHome(); got != "/home/ana/.local/share" {
		t.Fatalf("en Flatpak: %q", got)
	}
	t.Setenv("HOST_XDG_DATA_HOME", "/datos/share")
	if got := DataHome(); got != "/datos/share" {
		t.Fatalf("con HOST_XDG_DATA_HOME: %q", got)
	}
	outsideFlatpak(t)
	t.Setenv("XDG_DATA_HOME", "/xdg/share")
	if got := DataHome(); got != "/xdg/share" {
		t.Fatalf("fuera de Flatpak con XDG_DATA_HOME: %q", got)
	}
	t.Setenv("XDG_DATA_HOME", "relativa")
	if got := DataHome(); got != "/home/ana/.local/share" {
		t.Fatalf("fuera de Flatpak, XDG_DATA_HOME relativa: %q", got)
	}
}

// Los scripts de mongosh los lee el mongosh del sistema: en Flatpak no pueden ir al /tmp del sandbox.
func TestTempDir(t *testing.T) {
	outsideFlatpak(t)
	if got := TempDir(); got != "" {
		t.Fatalf("fuera de Flatpak: %q", got)
	}
	inFlatpak(t)
	t.Setenv("HOME", "/home/ana")
	t.Setenv("HOST_XDG_CACHE_HOME", "")
	if got := TempDir(); got != "/home/ana/.cache/osat" {
		t.Fatalf("en Flatpak: %q", got)
	}
	t.Setenv("HOST_XDG_CACHE_HOME", "/datos/cache")
	if got := TempDir(); got != "/datos/cache/osat" {
		t.Fatalf("con HOST_XDG_CACHE_HOME: %q", got)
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
