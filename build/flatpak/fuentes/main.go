// Command fuentes genera las listas de fuentes que usa el manifiesto de Flatpak para compilar osat sin red,
// como exige Flathub: los módulos de Go (go-sources.json y modules.txt) y los paquetes de npm del frontend
// (npm-sources.json). Se corre desde la raíz del repo cada vez que cambian go.sum o frontend/package-lock.json:
//
//	go run ./build/flatpak/fuentes
//
// Go: los módulos que usa el build (los de `go mod vendor`) se bajan del proxy de Go como .zip y se
// descomprimen en vendor/; el build usa -mod=vendor con el modules.txt generado acá.
// npm: cada paquete del package-lock (salvo los de otros sistemas o procesadores) se baja como .tgz a
// npm-cache/, y el build los carga con `npm cache add` antes de `npm ci --offline`.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

const out = "build/flatpak"

type source struct {
	Type           string `json:"type"`
	URL            string `json:"url"`
	SHA256         string `json:"sha256,omitempty"`
	SHA512         string `json:"sha512,omitempty"`
	Dest           string `json:"dest"`
	DestFilename   string `json:"dest-filename,omitempty"`
	StripComponent int    `json:"strip-components,omitempty"`
	ArchiveType    string `json:"archive-type,omitempty"`
}

func main() {
	log.SetFlags(0)
	if err := goSources(); err != nil {
		log.Fatal("go: ", err)
	}
	if err := npmSources(); err != nil {
		log.Fatal("npm: ", err)
	}
}

// goSources lista los módulos de `go mod vendor` (los que de verdad entran al build, de todos los sistemas)
// con el .zip del proxy de Go y su sha256.
func goSources() error {
	tmp, err := os.MkdirTemp("", "osat-vendor-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	vendor := filepath.Join(tmp, "vendor")
	cmd := exec.Command("go", "mod", "vendor", "-o", vendor)
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=https://proxy.golang.org") // los .zip y sha256 del proxy, que es de donde los baja Flathub
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	modulesTxt, err := os.ReadFile(filepath.Join(vendor, "modules.txt"))
	if err != nil {
		return err
	}
	var srcs []source
	sc := bufio.NewScanner(strings.NewReader(string(modulesTxt)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		// "# path version" (o "# path version => reemplazo version", que osat no usa).
		if len(f) < 3 || f[0] != "#" {
			continue
		}
		if len(f) > 3 {
			return fmt.Errorf("reemplazo no soportado: %s", sc.Text())
		}
		path, version := f[1], f[2]
		zip, err := downloadZip(path, version)
		if err != nil {
			return err
		}
		sum, err := fileSHA256(zip)
		if err != nil {
			return err
		}
		srcs = append(srcs, source{
			Type:           "archive",
			ArchiveType:    "zip",
			URL:            "https://proxy.golang.org/" + escape(path) + "/@v/" + escape(version) + ".zip",
			SHA256:         sum,
			Dest:           "vendor/" + path,
			StripComponent: strings.Count(path, "/") + 1, // el .zip trae todo dentro de "<path>@<versión>/"
		})
	}
	if err := os.WriteFile(filepath.Join(out, "modules.txt"), modulesTxt, 0o644); err != nil {
		return err
	}
	log.Printf("go: %d módulos", len(srcs))
	return writeJSON("go-sources.json", srcs)
}

// escape escribe una ruta o versión de módulo como la pide el proxy de Go: cada mayúscula pasa a "!" y su
// minúscula (github.com/BurntSushi → github.com/!burnt!sushi).
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func downloadZip(path, version string) (string, error) {
	cmd := exec.Command("go", "mod", "download", "-json", path+"@"+version)
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=https://proxy.golang.org") // los .zip y sha256 del proxy, que es de donde los baja Flathub
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go mod download %s@%s: %w", path, version, err)
	}
	var info struct{ Zip, Error string }
	if err := json.Unmarshal(b, &info); err != nil {
		return "", err
	}
	if info.Error != "" || info.Zip == "" {
		return "", fmt.Errorf("%s@%s: %s", path, version, info.Error)
	}
	return info.Zip, nil
}

func fileSHA256(name string) (string, error) {
	f, err := os.Open(name)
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

// npmSources lista los .tgz del package-lock con su sha512. Saltea los que son de otro sistema o procesador
// (los binarios de esbuild y rollup para Windows, macOS, ARM...): Flathub compila en Linux x86_64.
func npmSources() error {
	b, err := os.ReadFile("frontend/package-lock.json")
	if err != nil {
		return err
	}
	var lock struct {
		Packages map[string]struct {
			Resolved  string   `json:"resolved"`
			Integrity string   `json:"integrity"`
			OS        []string `json:"os"`
			CPU       []string `json:"cpu"`
			Link      bool     `json:"link"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return err
	}
	seen := map[string]bool{}
	var srcs []source
	for name, p := range lock.Packages {
		if name == "" || p.Link {
			continue
		}
		if !allows(p.OS, "linux") || !allows(p.CPU, "x64") {
			continue
		}
		alg, b64, ok := strings.Cut(p.Integrity, "-")
		if !ok || alg != "sha512" || p.Resolved == "" {
			return fmt.Errorf("%s: sin .tgz con sha512 (resolved %q, integrity %q)", name, p.Resolved, p.Integrity)
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		sum := hex.EncodeToString(raw)
		if seen[sum] {
			continue
		}
		seen[sum] = true
		srcs = append(srcs, source{Type: "file", URL: p.Resolved, SHA512: sum, Dest: "npm-cache", DestFilename: sum[:32] + ".tgz"})
	}
	slices.SortFunc(srcs, func(a, b source) int { return strings.Compare(a.URL, b.URL) })
	log.Printf("npm: %d paquetes", len(srcs))
	return writeJSON("npm-sources.json", srcs)
}

// allows dice si una lista "os" o "cpu" de npm acepta v ("!x" excluye; vacía acepta todo).
func allows(list []string, v string) bool {
	if slices.Contains(list, "!"+v) {
		return false
	}
	onlyExclusions := true
	for _, x := range list {
		if !strings.HasPrefix(x, "!") {
			onlyExclusions = false
		}
	}
	return onlyExclusions || slices.Contains(list, v)
}

func writeJSON(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, name), append(b, '\n'), 0o644)
}
