import { describe, expect, it } from 'vitest'
import type { KubeApp } from './api'
import { ago, connectHint, cpuText, fixesFor, forwardTarget, memBytes, suggestMemory } from './kube'

const app = (over: Partial<KubeApp> = {}): KubeApp => ({
  id: 'deployment/worker',
  kind: 'Deployment',
  name: 'worker',
  role: 'app',
  image: 'repo/worker:2.15.0',
  version: '2.15.0',
  desired: 2,
  ready: 0,
  health: 'bad',
  problems: [],
  pods: [],
  services: [],
  urls: [],
  disks: [],
  containers: ['worker'],
  ...over,
})

describe('kube', () => {
  it('sugiere el doble de memoria, redondeado', () => {
    expect(suggestMemory('512Mi')).toBe('1Gi')
    expect(suggestMemory('300Mi')).toBe('768Mi')
    expect(suggestMemory('2Gi')).toBe('4Gi')
    expect(suggestMemory('')).toBe('512Mi')
    expect(memBytes('1G')).toBe(1e9)
    expect(memBytes('nada')).toBe(0)
  })

  it('ofrece arreglos según el problema', () => {
    const a = app({ memLimit: '512Mi' })
    const fixes = fixesFor(a, { code: 'oom', severity: 'bad', container: 'worker', limit: '512Mi', pod: 'worker-1' }, 'pagos')
    expect(fixes.map((f) => f.action.action)).toEqual(['memory', 'undo'])
    expect(fixes[0].action).toMatchObject({ target: 'deployment/worker', container: 'worker', memory: '1Gi', namespace: 'pagos' })
    // Un StatefulSet no tiene "volver a la versión anterior".
    expect(fixesFor(app({ kind: 'StatefulSet' }), { code: 'crashloop', severity: 'bad' }, 'x').map((f) => f.action.action)).toEqual(['restart'])
    expect(fixesFor(app(), { code: 'evicted', severity: 'warn', pod: 'w-1' }, 'x').map((f) => f.action.target)).toEqual(['pod/w-1'])
    expect(fixesFor(app({ kind: 'CronJob' }), { code: 'cronFailed', severity: 'warn' }, 'x')).toEqual([])
  })

  it('elige qué reenviar', () => {
    expect(forwardTarget(app({ services: [{ name: 'api', type: 'ClusterIP', ports: [{ port: 80 }] }] }))).toEqual({ target: 'service/api', port: 80 })
    const pod = { name: 'w-1', phase: 'Running', ready: true, restarts: 0, node: '', ip: '', started: '', containers: ['w'], ports: [9090] }
    expect(forwardTarget(app({ pods: [pod] }))).toEqual({ target: 'pod/w-1', port: 9090 })
    expect(forwardTarget(app())).toBeNull()
  })

  it('arma cómo conectarse', () => {
    expect(connectHint(app({ image: 'postgres:16', role: 'database' }), 15432)).toBe('postgresql://localhost:15432/')
    expect(connectHint(app({ image: 'bitnami/redis', role: 'cache' }), 6379)).toBe('redis://localhost:6379')
    expect(connectHint(app(), 8080)).toBe('http://localhost:8080')
  })

  it('tiempos relativos', () => {
    const now = Date.parse('2026-12-01T16:00:00Z')
    expect(ago('2026-12-01T15:59:30Z', now)).toEqual({ key: 'kube.ago.s', n: 30 })
    expect(ago('2026-12-01T15:40:00Z', now)).toEqual({ key: 'kube.ago.m', n: 20 })
    expect(ago('2026-12-01T13:00:00Z', now)).toEqual({ key: 'kube.ago.h', n: 3 })
    expect(ago('2026-11-20T00:00:00Z', now)).toEqual({ key: 'kube.ago.d', n: 12 })
    expect(ago(undefined)).toBeNull()
    expect(cpuText(2000)).toBe('2')
    expect(cpuText(150)).toBe('150m')
  })
})
