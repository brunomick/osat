import { describe, expect, it } from 'vitest'
import { bit, fromOctal, parseMode, toOctal } from './perms'

describe('perms', () => {
  it('lee las letras de ls -l', () => {
    expect(toOctal(parseMode('-rw-r--r--'))).toBe('644')
    expect(toOctal(parseMode('drwxr-xr-x'))).toBe('755')
    expect(toOctal(parseMode('-rwx------'))).toBe('700')
    expect(toOctal(parseMode('lrwxrwxrwx'))).toBe('777')
  })
  it('conserva los bits especiales', () => {
    expect(toOctal(parseMode('-rwsr-xr-x'))).toBe('4755') // setuid (passwd)
    expect(toOctal(parseMode('drwxrwsr-x'))).toBe('2775') // setgid en una carpeta compartida
    expect(toOctal(parseMode('drwxrwxrwt'))).toBe('1777') // sticky (/tmp)
    expect(toOctal(parseMode('-rwSr--r--'))).toBe('4644') // setuid sin ejecución
    expect(toOctal(parseMode('drwxr-xr-T'))).toBe('1754')
  })
  it('valida el octal escrito', () => {
    expect(fromOctal('755')).toBe(0o755)
    expect(fromOctal(' 2775 ')).toBe(0o2775)
    for (const bad of ['', '75', '888', '12345', 'rwx', '7a5']) expect(fromOctal(bad)).toBeNull()
  })
  it('arma cada bit', () => {
    expect(bit(0, 4) | bit(0, 2) | bit(0, 1) | bit(1, 4) | bit(1, 1) | bit(2, 4) | bit(2, 1)).toBe(0o755)
    expect(bit(2, 2)).toBe(0o002)
  })
  it('un modo corto no rompe nada', () => {
    expect(parseMode('')).toBe(0)
  })
})
