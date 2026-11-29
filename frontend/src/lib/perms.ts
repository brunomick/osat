// Permisos Unix para el diálogo de Permisos del explorador (PermissionsDialog): de las letras de `ls -l` a un
// número y del número al octal que se escribe, con los bits especiales (setuid, setgid, sticky).

/** Los 12 bits de permisos de un modo como `ls -l` (drwxr-sr-x, -rwsr-xr-x, drwxrwxrwt…). */
export function parseMode(mode: string): number {
  const p = mode.slice(-9)
  if (p.length < 9) return 0
  let n = 0
  for (let who = 0; who < 3; who++) {
    const [r, w, x] = p.slice(who * 3, who * 3 + 3)
    const shift = (2 - who) * 3
    if (r === 'r') n |= 4 << shift
    if (w === 'w') n |= 2 << shift
    if (x === 'x' || x === 's' || x === 't') n |= 1 << shift
    // s/S en dueño y grupo son setuid/setgid; t/T en otros es sticky (en mayúscula, sin ejecución).
    if (who === 0 && (x === 's' || x === 'S')) n |= 0o4000
    if (who === 1 && (x === 's' || x === 'S')) n |= 0o2000
    if (who === 2 && (x === 't' || x === 'T')) n |= 0o1000
  }
  return n
}

/** El modo en octal: 3 cifras (755) o 4 si tiene bits especiales (2775). */
export function toOctal(n: number): string {
  const s = (n & 0o7777).toString(8)
  return n & 0o7000 ? s.padStart(4, '0') : s.padStart(3, '0')
}

/** El número de un octal escrito a mano (3 o 4 cifras), o null si no es válido. */
export function fromOctal(s: string): number | null {
  const v = s.trim()
  return /^[0-7]{3,4}$/.test(v) ? parseInt(v, 8) : null
}

/** El bit de quién (0 dueño, 1 grupo, 2 otros) y qué (4 leer, 2 escribir, 1 ejecutar). */
export const bit = (who: number, what: 4 | 2 | 1) => what << ((2 - who) * 3)
