//go:build !windows

package remote

import (
	"testing"

	"osat/internal/sandbox"
)

// En Flatpak el ProxyCommand corre en el sistema, con sus programas (nc, cloudflared...), no en el sandbox.
// Fuera de Flatpak, con /bin/sh como OpenSSH.
func TestShellCommandRunsOnTheSystem(t *testing.T) {
	cmd := shellCommand("nc %h %p")
	want := "/bin/sh"
	if sandbox.Flatpak() {
		want = "flatpak-spawn"
	}
	if cmd.Args[0] != want {
		t.Fatalf("shellCommand corre %q, quería %q (Flatpak: %v)", cmd.Args, want, sandbox.Flatpak())
	}
}
