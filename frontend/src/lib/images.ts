// Las imágenes que el explorador SFTP muestra en la vista previa (ImagePreview). La misma lista que
// internal/remote/image.go (imageTypes).
const IMAGE_EXT = ['.png', '.jpg', '.jpeg', '.gif', '.webp', '.bmp', '.ico', '.avif', '.svg']

/** ¿El archivo es una imagen que se puede previsualizar? Por la extensión, sin distinguir mayúsculas. */
export function isImage(name: string): boolean {
  const n = name.toLowerCase()
  return IMAGE_EXT.some((ext) => n.endsWith(ext) && n.length > ext.length)
}

/** Tamaño legible: 512 B, 3.4 KB, 1.2 MB. */
export function humanSize(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}
