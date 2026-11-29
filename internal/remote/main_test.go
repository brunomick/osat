package remote

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	// Las pruebas no leen el ~/.ssh/known_hosts de quien las corre: lo que hay ahí (por ejemplo, una clave vieja
	// para 127.0.0.1) cambiaría el resultado. Las que prueban esa lectura usan su propio archivo.
	systemKnownHosts = func() string { return "" }
	os.Exit(m.Run())
}
