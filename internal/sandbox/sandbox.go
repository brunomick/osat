// Package sandbox se ocupa de lo que cambia cuando osat corre como Flatpak (Flathub): ahí osat vive en un
// sandbox con el runtime de GNOME, y lo que tiene que pasar en el sistema del usuario (la terminal local, el
// ProxyCommand) se abre afuera con flatpak-spawn --host. Fuera de Flatpak, nada de esto cambia el comportamiento.
package sandbox

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// flatpakInfo existe en todo sandbox de Flatpak (variable para los tests).
var flatpakInfo = "/.flatpak-info"

// hostRoot es donde el sandbox ve las carpetas del sistema que le dan los permisos host-etc/host-os.
const hostRoot = "/run/host"

// Flatpak dice si osat corre como Flatpak.
func Flatpak() bool {
	_, err := os.Stat(flatpakInfo)
	return err == nil
}

// ConfigDir es la carpeta de configuración del usuario (la de os.UserConfigDir). En Flatpak,
// XDG_CONFIG_HOME apunta a ~/.var/app/<id>/config; osat usa la del sistema (con el permiso
// --filesystem=host), así tiene las mismas conexiones que instalado con el .deb o el .rpm.
func ConfigDir() (string, error) {
	if !Flatpak() {
		return os.UserConfigDir()
	}
	if d := os.Getenv("HOST_XDG_CONFIG_HOME"); d != "" {
		return d, nil
	}
	home := os.Getenv("HOME")
	if home == "" {
		return "", errors.New("$HOME no está definida")
	}
	return home + "/.config", nil
}

// DataHome es la carpeta de datos del usuario ($XDG_DATA_HOME, o ~/.local/share), donde está su papelera. En
// Flatpak, XDG_DATA_HOME apunta a ~/.var/app/<id>/data; acá vale la del sistema.
func DataHome() string {
	if Flatpak() {
		if d := os.Getenv("HOST_XDG_DATA_HOME"); d != "" {
			return d
		}
	} else if d := os.Getenv("XDG_DATA_HOME"); strings.HasPrefix(d, "/") { // absoluta
		return d
	}
	return os.Getenv("HOME") + "/.local/share"
}

// TempDir es la carpeta para archivos temporales que tiene que leer un programa del sistema (los scripts de
// mongosh): en Flatpak, el /tmp del sandbox no es el del sistema, así que va en la caché del usuario
// (~/.cache/osat, que se ve igual de los dos lados). Fuera de Flatpak es "" (el temporal de siempre).
func TempDir() string {
	if !Flatpak() {
		return ""
	}
	if d := os.Getenv("HOST_XDG_CACHE_HOME"); d != "" {
		return d + "/osat"
	}
	return os.Getenv("HOME") + "/.cache/osat"
}

// HostPath da la ruta con la que se ve, desde acá, un archivo del sistema: en Flatpak, /etc/shells del
// sistema es /run/host/etc/shells (el /etc del sandbox es el del runtime).
func HostPath(p string) string {
	if Flatpak() {
		return hostRoot + p
	}
	return p
}

// Host hace que cmd corra en el sistema y no en el sandbox: en Flatpak lo reescribe como
// `flatpak-spawn --host`, con su carpeta y las variables que le agregó osat (no todo el entorno del sandbox,
// que tiene rutas del runtime). El programa se busca en el PATH del sistema. Fuera de Flatpak devuelve cmd.
//
// Para una terminal, la pty no tiene que ser la terminal de control de este lado (Setctty en falso): así
// la toma la shell del sistema y andan Ctrl+C, Ctrl+Z, /dev/tty y el cambio de tamaño.
func Host(cmd *exec.Cmd) *exec.Cmd {
	if !Flatpak() {
		return cmd
	}
	// --watch-bus: si osat se cierra o mata a flatpak-spawn (SIGKILL no pasa al sistema), el programa del
	// sistema termina igual, sin quedar colgado.
	args := []string{"--host", "--watch-bus"}
	if cmd.Dir != "" {
		args = append(args, "--directory="+cmd.Dir)
	}
	// Las variables que agregó osat: lo que sigue al entorno del sandbox (append(os.Environ(), ...)), aunque
	// el sandbox ya tenga el mismo valor (la shell del sistema no hereda el entorno de acá); si cmd.Env no
	// empieza con ese entorno, las que no están en él.
	env := os.Environ()
	extra := cmd.Env
	if len(cmd.Env) >= len(env) && slices.Equal(cmd.Env[:len(env)], env) {
		extra = cmd.Env[len(env):]
	} else {
		extra = slices.DeleteFunc(slices.Clone(cmd.Env), func(kv string) bool { return slices.Contains(env, kv) })
	}
	for _, kv := range extra {
		args = append(args, "--env="+kv)
	}
	args = append(args, cmd.Args...)
	host := exec.Command("flatpak-spawn", args...)
	host.Stdin, host.Stdout, host.Stderr = cmd.Stdin, cmd.Stdout, cmd.Stderr
	host.SysProcAttr = cmd.SysProcAttr
	return host
}
