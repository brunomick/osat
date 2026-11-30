// Pantalla completa: F11 en Linux, Ctrl+Cmd+F en macOS. En Windows F11 no llega acá: lo toma el gancho
// de teclado de Go (internal/fullkey) para que ande también en el escritorio remoto nativo y en los sitios.

import { writable } from 'svelte/store'
import type { Platform } from './platform'

/** Si la ventana está en pantalla completa (App.svelte lo actualiza al cambiar de tamaño). */
export const fullscreen = writable(false)

export async function syncFullscreen() {
  fullscreen.set(!!(await window.runtime?.WindowIsFullscreen?.()))
}

/** Si la tecla es el atajo de pantalla completa en este sistema. */
export function isFullscreenKey(e: KeyboardEvent, p: Platform) {
  if (p === 'darwin') return !!e.ctrlKey && !!e.metaKey && !e.shiftKey && !e.altKey && e.code === 'KeyF'
  if (p === 'linux') return e.key === 'F11' && !e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey
  return false
}
