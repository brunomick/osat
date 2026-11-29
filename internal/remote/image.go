package remote

import (
	"encoding/base64"
	"io"
	"path"
	"strings"

	"osat/internal/i18n"
)

// Vista previa de imágenes del explorador SFTP: se leen enteras (hasta maxImageSize) y van al frontend como una
// dirección data:, que se muestra en un <img> (un SVG ahí no corre scripts).

// maxImageSize es una variable para que las pruebas usen una más chica.
var maxImageSize = 20 << 20

// imageTypes: las extensiones que se previsualizan y su tipo MIME.
var imageTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".bmp": "image/bmp", ".ico": "image/x-icon", ".avif": "image/avif", ".svg": "image/svg+xml",
}

// ReadImage lee una imagen del servidor y la devuelve como dirección data:.
func (m *Manager) ReadImage(id, p string) (string, error) {
	mime, ok := imageTypes[strings.ToLower(path.Ext(p))]
	if !ok {
		return "", i18n.Err("remote.notAnImage", path.Base(p))
	}
	cl, err := m.sftpOf(id)
	if err != nil {
		return "", err
	}
	f, err := cl.Open(p)
	if err != nil {
		return "", permissionErr(err, "No tenés permiso para leer este archivo.", "read")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(maxImageSize)+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxImageSize {
		return "", i18n.Err("remote.imageTooBig", path.Base(p), maxImageSize>>20)
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
