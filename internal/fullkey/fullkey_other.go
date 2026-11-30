//go:build !windows

package fullkey

// Start no hace nada fuera de Windows: ahí F11 llega a la página y lo maneja el frontend.
func Start(toggle func()) (stop func()) { return func() {} }
