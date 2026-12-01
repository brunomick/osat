// Lógica de la pestaña de cluster (KubeView) que no depende de la pantalla: qué arreglos se
// ofrecen para cada problema, cuánta memoria sugerir, qué puerto reenviar y tiempos relativos.

import type { KubeAction, KubeApp, KubeProblem } from './api'

/** Un arreglo que se ofrece en un problema: la acción y la clave del texto del botón. */
export interface KubeFix {
  label: string
  action: KubeAction
}

const MEM_UNITS: Record<string, number> = { Ki: 1 << 10, Mi: 1 << 20, Gi: 1 << 30, Ti: 2 ** 40, k: 1e3, K: 1e3, M: 1e6, G: 1e9, T: 1e12 }

/** "512Mi" → bytes (0 si no se entiende). */
export function memBytes(q: string | undefined): number {
  const m = /^([0-9.]+)\s*([KMGT]i?|k)?$/.exec((q ?? '').trim())
  if (!m) return 0
  return parseFloat(m[1]) * (m[2] ? MEM_UNITS[m[2]] : 1)
}

/** bytes → "768Mi" / "1Gi" / "1.5Gi". */
export function memQty(b: number): string {
  if (b >= 1 << 30) return `${Math.round((b / (1 << 30)) * 10) / 10}Gi`
  return `${Math.max(1, Math.round(b / (1 << 20)))}Mi`
}

/** Memoria sugerida cuando un contenedor se queda sin memoria: el doble del límite, redondeado (o 512Mi sin límite). */
export function suggestMemory(limit: string | undefined): string {
  const b = memBytes(limit)
  if (!b) return '512Mi'
  const next = b * 2
  // Redondeo a 256Mi hasta 2Gi y a 512Mi más arriba.
  const step = next <= 2 * (1 << 30) ? 256 * (1 << 20) : 512 * (1 << 20)
  return memQty(Math.ceil(next / step) * step)
}

const workloads = new Set(['Deployment', 'StatefulSet', 'DaemonSet'])

/** Arreglos que tiene sentido ofrecer para un problema de una aplicación. */
export function fixesFor(app: KubeApp, p: KubeProblem, ns: string): KubeFix[] {
  const target = `${app.kind.toLowerCase()}/${app.name}`
  const out: KubeFix[] = []
  const isWorkload = workloads.has(app.kind)
  if (p.code === 'oom' && isWorkload) {
    const container = p.container || app.containers[0]
    out.push({ label: 'kube.fix.memory', action: { action: 'memory', namespace: ns, target, container, memory: suggestMemory(p.limit || app.memLimit) } })
  }
  if (app.kind === 'Deployment' && ['oom', 'crashloop', 'imagepull', 'config', 'notReady', 'restarts'].includes(p.code)) {
    out.push({ label: 'kube.fix.undo', action: { action: 'undo', namespace: ns, target } })
  }
  if (isWorkload && ['notReady', 'restarts', 'crashloop'].includes(p.code)) {
    out.push({ label: 'kube.fix.restart', action: { action: 'restart', namespace: ns, target } })
  }
  if (p.pod && ['evicted', 'failed', 'notReady'].includes(p.code) && app.kind !== 'Pod') {
    out.push({ label: 'kube.fix.deletePod', action: { action: 'deletePod', namespace: ns, target: `pod/${p.pod}` } })
  }
  return out
}

/** Puerto para "abrir en mi PC": el primero del servicio (si hay) o del pod. */
export function forwardTarget(app: KubeApp): { target: string; port: number } | null {
  const svc = app.services[0]
  if (svc?.ports.length) return { target: `service/${svc.name}`, port: svc.ports[0].port }
  const pod = app.pods.find((p) => p.ready) ?? app.pods[0]
  if (pod?.ports?.length) return { target: `pod/${pod.name}`, port: pod.ports[0] }
  return null
}

/** Cómo conectarse desde esta PC a una base de datos reenviada (para copiar). */
export function connectHint(app: KubeApp, localPort: number): string {
  const img = app.image.toLowerCase()
  const host = `localhost:${localPort}`
  if (img.includes('postgres') || img.includes('timescale')) return `postgresql://${host}/`
  if (img.includes('mysql') || img.includes('mariadb')) return `mysql://${host}/`
  if (img.includes('mongo')) return `mongodb://${host}/`
  if (img.includes('redis') || img.includes('valkey') || img.includes('keydb')) return `redis://${host}`
  if (app.role === 'app') return `http://${host}`
  return host
}

/** Hace cuánto: clave de i18n y número ('kube.ago.m', 5 → "hace 5 min"). */
export function ago(iso: string | undefined, now = Date.now()): { key: string; n: number } | null {
  if (!iso) return null
  const t = Date.parse(iso)
  if (Number.isNaN(t)) return null
  const s = Math.max(0, Math.round((now - t) / 1000))
  if (s < 60) return { key: 'kube.ago.s', n: s }
  if (s < 3600) return { key: 'kube.ago.m', n: Math.round(s / 60) }
  if (s < 86400 * 2) return { key: 'kube.ago.h', n: Math.round(s / 3600) }
  return { key: 'kube.ago.d', n: Math.round(s / 86400) }
}

/** "deployment/api" → "api". */
export const objName = (o: string) => o.slice(o.indexOf('/') + 1)

/** milicores → "2" / "150m". */
export function cpuText(m: number): string {
  if (m >= 1000) return `${Math.round(m / 100) / 10}`
  return `${m}m`
}
