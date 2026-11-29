import { describe, expect, it } from 'vitest'
import { humanSize, isImage } from './images'

describe('isImage', () => {
  it('reconoce las imágenes por extensión', () => {
    for (const n of ['logo.png', 'FOTO.JPG', 'a.jpeg', 'x.gif', 'y.webp', 'z.bmp', 'favicon.ico', 'p.avif', 'icono.svg']) {
      expect(isImage(n)).toBe(true)
    }
  })
  it('lo demás, no', () => {
    for (const n of ['notas.txt', 'png', '.png', 'archivo.png.bak', 'svg.js', '']) expect(isImage(n)).toBe(false)
  })
})

describe('humanSize', () => {
  it('formatea', () => {
    expect(humanSize(512)).toBe('512 B')
    expect(humanSize(3500)).toBe('3.4 KB')
    expect(humanSize(1258291)).toBe('1.2 MB')
  })
})
