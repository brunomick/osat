package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// shellCommand corre line con cmd.exe, como `ssh` de Windows corre el ProxyCommand, y sin abrir una ventana.
// La línea va tal cual (CmdLine): las comillas son las que escribió la persona.
func shellCommand(line string) *exec.Cmd {
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	}
	cmd := exec.Command(comspec)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       `cmd.exe /d /s /c "` + line + `"`,
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	return cmd
}
