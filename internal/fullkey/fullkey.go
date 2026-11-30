// Package fullkey hace que F11 sea de osat en Windows: un gancho de teclado de bajo nivel se queda con
// la tecla cuando osat está en primer plano y alterna la pantalla completa, aunque el foco esté en una
// ventana nativa (el escritorio remoto de mstsc o un sitio en WebView2), adonde las teclas no le llegan
// a la página. En Linux y macOS el atajo lo maneja el frontend y Start no hace nada.
package fullkey

const vkF11 = 0x7A

// decider decide qué hacer con cada tecla. Alterna solo en la primera bajada de F11 (no con la
// auto-repetición) y se traga también la subida, para que el servidor remoto no reciba una suelta.
type decider struct{ down bool }

// key recibe la tecla (código virtual), si es una subida, si hay Ctrl/Alt/Shift/Win apretados y si la
// ventana en primer plano es de osat. Devuelve si hay que tragarse la tecla y si hay que alternar.
func (d *decider) key(vk uint32, up, mods, own bool) (swallow, toggle bool) {
	if vk != vkF11 {
		return false, false
	}
	if up {
		swallow = d.down
		d.down = false
		return swallow, false
	}
	if d.down {
		return true, false // auto-repetición
	}
	if mods || !own {
		return false, false
	}
	d.down = true
	return true, true
}
