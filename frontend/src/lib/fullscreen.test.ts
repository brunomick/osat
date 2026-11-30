import { describe, expect, it } from 'vitest'
import { isFullscreenKey } from './fullscreen'

const k = (init: KeyboardEventInit) => init as KeyboardEvent

describe('isFullscreenKey', () => {
  it('Linux: F11 solo, sin modificadores', () => {
    expect(isFullscreenKey(k({ key: 'F11' }), 'linux')).toBe(true)
    expect(isFullscreenKey(k({ key: 'F11', shiftKey: true }), 'linux')).toBe(false)
    expect(isFullscreenKey(k({ key: 'F11', ctrlKey: true }), 'linux')).toBe(false)
    expect(isFullscreenKey(k({ key: 'F11', altKey: true }), 'linux')).toBe(false)
    expect(isFullscreenKey(k({ key: 'F10' }), 'linux')).toBe(false)
  })

  it('Windows: nunca (F11 lo toma el gancho de Go)', () => {
    expect(isFullscreenKey(k({ key: 'F11' }), 'windows')).toBe(false)
  })

  it('macOS: Ctrl+Cmd+F, no F11', () => {
    expect(isFullscreenKey(k({ code: 'KeyF', key: 'f', ctrlKey: true, metaKey: true }), 'darwin')).toBe(true)
    expect(isFullscreenKey(k({ code: 'KeyF', key: 'f', metaKey: true }), 'darwin')).toBe(false)
    expect(isFullscreenKey(k({ code: 'KeyF', key: 'f', ctrlKey: true, metaKey: true, shiftKey: true }), 'darwin')).toBe(false)
    expect(isFullscreenKey(k({ key: 'F11' }), 'darwin')).toBe(false)
  })
})
