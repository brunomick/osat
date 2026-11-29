//go:build !windows

package remote

import "os/exec"

// shellCommand corre line con /bin/sh, como OpenSSH corre el ProxyCommand.
func shellCommand(line string) *exec.Cmd { return exec.Command("/bin/sh", "-c", line) }
