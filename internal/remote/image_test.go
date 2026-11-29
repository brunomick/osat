package remote

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestReadImage(t *testing.T) {
	cl := memSFTP(t)
	m := newBridgeManager(t)
	// Sin CloseAll: memSFTP cierra el cliente después de sus pipes (si no, Close espera para siempre).
	m.register(&Session{ID: "srv", Kind: KindSFTP, ConnID: "c", sftp: cl})

	png := "\x89PNG\r\n\x1a\nresto"
	put(t, cl, "/logo.PNG", png)
	got, err := m.ReadImage("srv", "/logo.PNG")
	if err != nil {
		t.Fatal(err)
	}
	if want := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(png)); got != want {
		t.Fatalf("ReadImage = %q", got)
	}
	put(t, cl, "/icono.svg", "<svg/>")
	if got, err := m.ReadImage("srv", "/icono.svg"); err != nil || !strings.HasPrefix(got, "data:image/svg+xml;base64,") {
		t.Fatalf("svg: %q, %v", got, err)
	}

	// Lo que no es una imagen no se lee.
	put(t, cl, "/notas.txt", "hola")
	if _, err := m.ReadImage("srv", "/notas.txt"); err == nil {
		t.Fatal("un .txt no es una imagen")
	}
	// Demasiado grande: error (se baja en vez de mostrarla).
	prev := maxImageSize
	maxImageSize = 1 << 20
	t.Cleanup(func() { maxImageSize = prev })
	put(t, cl, "/grande.jpg", strings.Repeat("x", maxImageSize+1))
	if _, err := m.ReadImage("srv", "/grande.jpg"); err == nil || !strings.Contains(err.Error(), "MB") {
		t.Fatalf("imagen grande: %v", err)
	}
	if _, err := m.ReadImage("srv", "/no-existe.png"); err == nil {
		t.Fatal("una imagen que no existe")
	}
}
