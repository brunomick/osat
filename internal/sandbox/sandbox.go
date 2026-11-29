// Package sandbox se ocupa de lo que cambia cuando osat corre como Flatpak (Flathub): ahí osat vive en un
// sandbox con el runtime de GNOME, y lo que tiene que pasar en el sistema del usuario (la terminal local, el
// ProxyCommand) se abre afuera con flatpak-spawn --host. Fuera de Flatpak, nada de esto cambia el comportamiento.
package sandbox

import (
	"os"
	"os/exec"
	"slices"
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
	args := []string{"--host"}
	if cmd.Dir != "" {
		args = append(args, "--directory="+cmd.Dir)
	}
	env := os.Environ()
	for _, kv := range cmd.Env {
		if !slices.Contains(env, kv) {
			args = append(args, "--env="+kv)
		}
	}
	args = append(args, cmd.Args...)
	host := exec.Command("flatpak-spawn", args...)
	host.Stdin, host.Stdout, host.Stderr = cmd.Stdin, cmd.Stdout, cmd.Stderr
	host.SysProcAttr = cmd.SysProcAttr
	return host
}
