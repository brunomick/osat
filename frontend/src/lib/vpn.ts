import { get, writable } from 'svelte/store'
import { api, errorText, type VpnInfo, type VpnKind } from './api'
import { openAppTab, settingsSection, toast } from './stores'

/** Las VPN guardadas y el estado del túnel (null hasta la primera consulta). */
export const vpn = writable<VpnInfo | null>(null)

/** Los tipos de VPN, en el orden en que se muestran. */
export const vpnKinds: VpnKind[] = ['wireguard', 'openvpn']

/** Las VPN configuradas. */
export function configuredVpns(v: VpnInfo | null): VpnKind[] {
  return v ? vpnKinds.filter((k) => v[k].configured) : []
}

/** Hay una VPN activada (también si no se pudo leer cuál: queda activada y en error). */
export function vpnOn(v: VpnInfo | null): v is VpnInfo {
  return !!v && (!!v.active || !!v.activeUnknown)
}

let timer: ReturnType<typeof setTimeout> | undefined

// Mientras hay una VPN activada se consulta el estado: seguido mientras conecta, más espaciado después.
function schedule() {
  clearTimeout(timer)
  const v = get(vpn)
  if (!vpnOn(v)) return
  timer = setTimeout(refreshVpn, v.status.state === 'connecting' ? 2000 : 10000)
}

export async function refreshVpn() {
  try {
    vpn.set(await api.vpnGet())
  } catch {
    // sin backend (vista previa): el botón queda como sin configurar
  }
  schedule()
}

function apply(v: VpnInfo) {
  vpn.set(v)
  schedule()
}

/**
 * Botón de la VPN: si hay una activada, la desactiva; si hay una sola configurada, la activa; si hay dos, devuelve
 * 'choose' (el botón muestra cuál activar). Sin ninguna configurada abre Ajustes → VPN.
 */
export async function toggleVpn(): Promise<'choose' | undefined> {
  const v = get(vpn)
  if (vpnOn(v)) {
    await setVpnActive('')
    return
  }
  const kinds = configuredVpns(v)
  if (kinds.length > 1) return 'choose'
  if (kinds.length === 1) await setVpnActive(kinds[0])
  else openVpnSettings()
}

/** Activa la VPN kind (la otra se apaga) o, con '', la desactiva. */
export async function setVpnActive(kind: VpnKind | '') {
  try {
    apply(await api.vpnSetActive(kind))
  } catch (e) {
    toast(errorText(e), 'error')
    await refreshVpn()
  }
}

/** Guarda el .conf de WireGuard. */
export async function saveVpn(conf: string): Promise<boolean> {
  try {
    apply(await api.vpnSave(conf))
    return true
  } catch (e) {
    toast(errorText(e), 'error')
    return false
  }
}

export async function deleteVpn() {
  try {
    apply(await api.vpnDelete())
  } catch (e) {
    toast(errorText(e), 'error')
  }
}

/** Guarda el .ovpn con los archivos que se importaron con él (nombre → contenido). */
export async function saveOpenVpn(conf: string, files: Record<string, string>, username: string, password: string): Promise<boolean> {
  try {
    apply(await api.openVpnSave(conf, files, username, password))
    return true
  } catch (e) {
    toast(errorText(e), 'error')
    return false
  }
}

/**
 * Borra la VPN OpenVPN guardada; false si no se pudo (y sigue como estaba). Con error se vuelve a leer el estado: se
 * pudo haber borrado igual (quedaron claves de una versión anterior).
 */
export async function deleteOpenVpn(): Promise<boolean> {
  try {
    apply(await api.openVpnDelete())
    return true
  } catch (e) {
    toast(errorText(e), 'error')
    await refreshVpn()
    return false
  }
}

/** Abre el selector de archivos del sistema para importar una VPN: nombre → contenido (vacío si se cancela o falla). */
export async function pickVpnFiles(kind: VpnKind): Promise<Record<string, string>> {
  try {
    return (await api.vpnPickFiles(kind)) ?? {}
  } catch (e) {
    toast(errorText(e), 'error')
    return {}
  }
}

export function openVpnSettings() {
  settingsSection.set('vpn')
  openAppTab('settings')
}
