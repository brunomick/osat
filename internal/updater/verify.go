package updater

// Verificación de las descargas: cada Release trae SHA256SUMS (el sha256 de cada archivo, como lo
// escribe sha256sum) y SHA256SUMS.sig (la firma ed25519 de SHA256SUMS, en base64). La firma la hace el
// workflow de release con la clave privada de osat (ver firmar/); acá está la pública. Solo se instala
// un archivo si la firma es válida y su sha256 es el de la lista: alguien que tome la cuenta de GitHub
// o la Release, sin la clave, no puede hacer que osat instale otra cosa.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"strings"

	"osat/internal/i18n"
)

// releaseKey es la clave pública con la que se firman las Releases (la privada está en el secreto
// OSAT_SIGNING_KEY del repositorio). Una variable para que los tests usen su propia clave.
var releaseKey = mustKey("Nolfk1ZGAxlzq8rwtJYMvZ8nnm+q9w66708SqYlOMZU=")

const sumsName = "SHA256SUMS"

func mustKey(b64 string) ed25519.PublicKey {
	k, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(k) != ed25519.PublicKeySize {
		panic("updater: clave pública inválida")
	}
	return k
}

// DownloadVerified baja asset de rel a dest como Download, pero antes comprueba la firma de la lista
// de sha256 de la Release y después que el archivo bajado sea el de la lista. Si algo no coincide,
// borra lo bajado y devuelve el error.
func DownloadVerified(ctx context.Context, rel Release, asset Asset, dest, userAgent string, progress func(done, total int64)) error {
	sums, err := fetchAsset(ctx, rel, sumsName, userAgent)
	if err != nil {
		return err
	}
	sig, err := fetchAsset(ctx, rel, sumsName+".sig", userAgent)
	if err != nil {
		return err
	}
	if !verifySums(sums, sig) {
		return i18n.Err("update.badSignature", rel.Version)
	}
	want, ok := sumFor(sums, asset.Name)
	if !ok {
		return i18n.Err("update.notInSums", rel.Version, asset.Name)
	}
	if err := Download(ctx, asset.URL, dest, userAgent, progress); err != nil {
		return err
	}
	got, err := fileSHA256(dest)
	if err != nil {
		os.Remove(dest)
		return err
	}
	if got != want {
		os.Remove(dest)
		return i18n.Err("update.badHash", asset.Name)
	}
	return nil
}

// verifySums dice si sig (base64) es la firma de sums con releaseKey.
func verifySums(sums, sig []byte) bool {
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	return err == nil && ed25519.Verify(releaseKey, sums, s)
}

// sumFor busca el sha256 de name en una lista como la de sha256sum ("<hex>  nombre" o "<hex> *nombre").
func sumFor(sums []byte, name string) (string, bool) {
	for _, line := range strings.Split(strings.ReplaceAll(string(sums), "\r\n", "\n"), "\n") {
		sum, file, ok := strings.Cut(line, " ")
		if !ok || len(sum) != 64 {
			continue
		}
		if _, err := hex.DecodeString(sum); err != nil {
			continue
		}
		file = strings.TrimPrefix(strings.TrimPrefix(file, " "), "*")
		if file == name {
			return strings.ToLower(sum), true
		}
	}
	return "", false
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// fetchAsset baja a memoria un archivo chico de la Release (la lista o su firma).
func fetchAsset(ctx context.Context, rel Release, name, userAgent string) ([]byte, error) {
	var url string
	for _, a := range rel.Assets {
		if a.Name == name {
			url = a.URL
		}
	}
	if url == "" {
		return nil, i18n.Err("update.unsigned", rel.Version, name)
	}
	if !secureURL(url) {
		return nil, i18n.Err("update.insecureURL", url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, i18n.Err("update.downloadStatus", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<10))
}
