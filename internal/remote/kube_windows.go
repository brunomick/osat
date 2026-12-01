package remote

import (
	"os/exec"
	"syscall"
)

// hideWindow evita que kubectl abra una ventana de consola.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
