//go:build !windows

package remote

import (
	"os/exec"

	"osat/internal/sandbox"
)

// shellCommand corre line con /bin/sh, como OpenSSH corre el ProxyCommand. En Flatpak, en el sistema (con
// sus programas), no en el sandbox.
func shellCommand(line string) *exec.Cmd { return sandbox.Host(exec.Command("/bin/sh", "-c", line)) }
