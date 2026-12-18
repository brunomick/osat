import { beforeEach, describe, expect, it, vi } from 'vitest'
import { get } from 'svelte/store'
import type { VpnInfo, VpnKind } from './api'

// El backend y la interfaz se simulan: acá se prueba qué hace el botón de la VPN según lo que haya configurado.
const m = vi.hoisted(() => ({
  vpnSetActive: vi.fn(),
  vpnGet: vi.fn(),
  openVpnDelete: vi.fn(),
  openAppTab: vi.fn(),
  toast: vi.fn(),
}))

vi.mock('./api', () => ({ api: { vpnSetActive: m.vpnSetActive, vpnGet: m.vpnGet, openVpnDelete: m.openVpnDelete }, errorText: String }))
vi.mock('./stores', () => ({ openAppTab: m.openAppTab, settingsSection: { set: vi.fn() }, toast: m.toast }))

import { configuredVpns, deleteOpenVpn, setVpnActive, toggleVpn, vpn } from './vpn'

const info = (wg: boolean, ovpn: boolean, active: VpnKind | '' = ''): VpnInfo => ({
  wireguard: { configured: wg, conf: wg ? '[Interface]' : '' },
  openvpn: { configured: ovpn, conf: ovpn ? 'client' : '' },
  active,
  status: active ? { state: 'on', kind: active } : { state: 'off' },
})

describe('botón de la VPN', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    m.vpnSetActive.mockImplementation(async (kind: VpnKind | '') => info(true, true, kind))
  })

  it('sin ninguna configurada abre Ajustes', async () => {
    vpn.set(info(false, false))
    expect(await toggleVpn()).toBeUndefined()
    expect(m.openAppTab).toHaveBeenCalledWith('settings')
    expect(m.vpnSetActive).not.toHaveBeenCalled()
  })

  it('con una sola configurada la activa', async () => {
    vpn.set(info(false, true))
    expect(await toggleVpn()).toBeUndefined()
    expect(m.vpnSetActive).toHaveBeenCalledWith('openvpn')
  })

  it('con las dos configuradas pide elegir', async () => {
    vpn.set(info(true, true))
    expect(await toggleVpn()).toBe('choose')
    expect(m.vpnSetActive).not.toHaveBeenCalled()
    expect(configuredVpns(info(true, true))).toEqual(['wireguard', 'openvpn'])
  })

  it('con una activada la desactiva', async () => {
    vpn.set(info(true, true, 'wireguard'))
    expect(await toggleVpn()).toBeUndefined()
    expect(m.vpnSetActive).toHaveBeenCalledWith('')
  })

  it('sin saber cuál está activada (no se pudo leer) la desactiva', async () => {
    vpn.set({ ...info(true, true), activeUnknown: true, status: { state: 'error' } })
    expect(await toggleVpn()).toBeUndefined()
    expect(m.vpnSetActive).toHaveBeenCalledWith('')
  })

  it('si activarla falla avisa y vuelve a leer el estado', async () => {
    m.vpnSetActive.mockRejectedValueOnce('falta la contraseña')
    m.vpnGet.mockResolvedValueOnce(info(true, true))
    await setVpnActive('openvpn')
    expect(m.toast).toHaveBeenCalledWith('falta la contraseña', 'error')
    expect(m.vpnGet).toHaveBeenCalled()
  })
})

describe('borrar OpenVPN', () => {
  beforeEach(() => vi.clearAllMocks())

  it('dice si se borró', async () => {
    m.openVpnDelete.mockResolvedValueOnce(info(true, false))
    expect(await deleteOpenVpn()).toBe(true)
  })

  it('si falla avisa y dice que no (el formulario no se vacía)', async () => {
    m.openVpnDelete.mockRejectedValueOnce('no se pudo borrar')
    vpn.set(info(true, true))
    m.vpnGet.mockResolvedValueOnce(info(true, false))
    expect(await deleteOpenVpn()).toBe(false)
    expect(m.toast).toHaveBeenCalledWith('no se pudo borrar', 'error')
    expect(m.vpnGet).toHaveBeenCalled() // vuelve a leer el estado
    expect(get(vpn)).toEqual(info(true, false))
  })
})
