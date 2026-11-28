// @vitest-environment jsdom
// @vitest-environment-options { "url": "http://panel.empresa.com/login" }
import { beforeEach, describe, expect, it, vi } from 'vitest'
import source from './sitefill.js?raw'

// Una página por http de otro equipo: osat no rellena solo la contraseña (viajaría sin cifrar), pero la persona
// sí puede pedirlo desde el panel.
type Fill = (d: { domain?: string; user?: string; password?: string; auto?: boolean }) => string
const fill = (0, eval)(source) as Fill
const cred = { domain: 'empresa.com', user: 'admin', password: 'hunter2' }
const val = (id: string) => (document.getElementById(id) as HTMLInputElement).value

beforeEach(() => {
  vi.spyOn(Element.prototype, 'getClientRects').mockImplementation(() => [{}] as unknown as DOMRectList)
  document.body.innerHTML = `<input id="u" name="user"><input id="p" type="password">`
})

describe('sitefill por http', () => {
  it('el relleno automático no escribe nada', () => {
    expect(location.href).toBe('http://panel.empresa.com/login')
    expect(fill({ ...cred, auto: true })).toBe('insecure')
    expect([val('u'), val('p')]).toEqual(['', ''])
  })
  it('el que pide la persona, sí', () => {
    expect(fill(cred)).toBe('ok')
    expect([val('u'), val('p')]).toEqual(['admin', 'hunter2'])
  })
})
