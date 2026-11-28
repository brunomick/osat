package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// signedRelease arma una Release servida por un servidor local: el archivo, su SHA256SUMS firmado con
// una clave de prueba (que pasa a ser releaseKey durante el test) y la firma. edit cambia lo que se sirve
// antes de arrancar.
func signedRelease(t *testing.T, edit func(files map[string][]byte)) (Release, Asset) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	old := releaseKey
	releaseKey = pub
	t.Cleanup(func() { releaseKey = old })

	const name = "osat-v9.9.9-windows-x64-setup.exe"
	content := []byte("el instalador de verdad")
	sum := sha256.Sum256(content)
	sums := []byte(hex.EncodeToString(sum[:]) + "  " + name + "\n" +
		strings.Repeat("0", 64) + "  osat-v9.9.9-linux-x64.tar.gz\n")
	files := map[string][]byte{
		name:              content,
		sumsName:          sums,
		sumsName + ".sig": []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)) + "\n"),
	}
	if edit != nil {
		edit(files)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)

	rel := Release{Version: "9.9.9"}
	for n, b := range files {
		rel.Assets = append(rel.Assets, Asset{Name: n, URL: srv.URL + "/" + n, Size: int64(len(b))})
	}
	asset, _ := PickAsset(rel, KindWindowsInstaller)
	return rel, asset
}

func downloadTo(t *testing.T, rel Release, asset Asset) (string, error) {
	t.Helper()
	dest := filepath.Join(t.TempDir(), asset.Name)
	return dest, DownloadVerified(context.Background(), rel, asset, dest, "osat", nil)
}

func TestDownloadVerifiedAcceptsASignedFile(t *testing.T) {
	rel, asset := signedRelease(t, nil)
	dest, err := downloadTo(t, rel, asset)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "el instalador de verdad" {
		t.Fatalf("contenido: %q", b)
	}
}

func TestDownloadVerifiedRejectsATamperedFile(t *testing.T) {
	rel, asset := signedRelease(t, func(f map[string][]byte) {
		f["osat-v9.9.9-windows-x64-setup.exe"] = []byte("un instalador cambiado")
	})
	dest, err := downloadTo(t, rel, asset)
	if err == nil || !strings.Contains(err.Error(), "tampered") && !strings.Contains(err.Error(), "cambiada") {
		t.Fatalf("un archivo cambiado no se tiene que aceptar: %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("lo bajado que no coincide se tiene que borrar")
	}
}

func TestDownloadVerifiedRejectsABadSignature(t *testing.T) {
	// Quien cambia el archivo y también la lista, sin la clave privada, no puede firmarla.
	rel, asset := signedRelease(t, func(f map[string][]byte) {
		bad := []byte("un instalador cambiado")
		sum := sha256.Sum256(bad)
		f["osat-v9.9.9-windows-x64-setup.exe"] = bad
		f[sumsName] = []byte(hex.EncodeToString(sum[:]) + "  osat-v9.9.9-windows-x64-setup.exe\n")
	})
	if _, err := downloadTo(t, rel, asset); err == nil {
		t.Fatal("una lista que no coincide con la firma no se tiene que aceptar")
	}

	// Ni con una firma de otra clave.
	rel, asset = signedRelease(t, func(f map[string][]byte) {
		_, other, _ := ed25519.GenerateKey(rand.Reader)
		f[sumsName+".sig"] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(other, f[sumsName])))
	})
	if _, err := downloadTo(t, rel, asset); err == nil {
		t.Fatal("una firma de otra clave no se tiene que aceptar")
	}

	// Ni con una firma ilegible.
	rel, asset = signedRelease(t, func(f map[string][]byte) { f[sumsName+".sig"] = []byte("no es base64!") })
	if _, err := downloadTo(t, rel, asset); err == nil {
		t.Fatal("una firma ilegible no se tiene que aceptar")
	}
}

func TestDownloadVerifiedNeedsTheSignature(t *testing.T) {
	for _, missing := range []string{sumsName, sumsName + ".sig"} {
		rel, asset := signedRelease(t, nil)
		var kept []Asset
		for _, a := range rel.Assets {
			if a.Name != missing {
				kept = append(kept, a)
			}
		}
		rel.Assets = kept
		if _, err := downloadTo(t, rel, asset); err == nil || !strings.Contains(err.Error(), missing) {
			t.Fatalf("sin %s no se tiene que instalar: %v", missing, err)
		}
	}
}

func TestDownloadVerifiedNeedsTheFileInTheList(t *testing.T) {
	rel, asset := signedRelease(t, nil)
	asset.Name = "osat-v9.9.9-macos-universal.zip" // no está en SHA256SUMS
	if _, err := downloadTo(t, rel, asset); err == nil {
		t.Fatal("un archivo que no está en la lista firmada no se tiene que aceptar")
	}
}

func TestSumFor(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("B", 64)
	sums := []byte(a + "  osat.zip\r\n" + b + " *osat.exe\nbasura\n" + strings.Repeat("c", 63) + "  corto\n")
	if got, ok := sumFor(sums, "osat.zip"); !ok || got != a {
		t.Fatalf("osat.zip: %q %v", got, ok)
	}
	if got, ok := sumFor(sums, "osat.exe"); !ok || got != strings.ToLower(b) {
		t.Fatalf("osat.exe (modo binario de sha256sum): %q %v", got, ok)
	}
	for _, n := range []string{"corto", "basura", "osat", ""} {
		if _, ok := sumFor(sums, n); ok {
			t.Fatalf("%q no debería encontrarse", n)
		}
	}
}
