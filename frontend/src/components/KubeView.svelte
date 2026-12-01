<script lang="ts">
  // Pestaña de un cluster de Kubernetes, pensada para quien no vive en Kubernetes: las
  // aplicaciones del namespace con su estado en palabras, los arreglos a un clic (mostrando
  // antes el comando exacto), qué cambió, una revisión de salud/seguridad/costo y Claude.
  import { onDestroy, onMount } from 'svelte'
  import { get } from 'svelte/store'
  import { t, tr } from '../lib/i18n'
  import Icon from '../lib/Icon.svelte'
  import KubeLogs from './KubeLogs.svelte'
  import KubeFiles from './KubeFiles.svelte'
  import {
    api,
    clipboardSet,
    errorText,
    on,
    type KubeAction,
    type KubeApp,
    type KubeChange,
    type KubeCluster,
    type KubeFinding,
    type KubeForward,
    type KubeOverview,
    type KubePod,
    type KubeProblem,
    type KubeProposal,
    type KubeRevision,
    type KubeScan,
  } from '../lib/api'
  import { connectWith } from '../lib/connect'
  import { choiceDialog, confirmDialog, promptDialog } from '../lib/dialog'
  import { connections, LOCAL, openBrowser, openForConnection, openKubeShell, patchTab, toast, type Tab } from '../lib/stores'
  import { ago, connectHint, cpuText, fixesFor, forwardTarget, objName, type KubeFix } from '../lib/kube'

  export let tab: Tab
  export let active = true

  type View = 'apps' | 'changes' | 'scan' | 'advanced'

  let cluster: KubeCluster | null = null
  let error = ''
  let opening = true
  let ns = ''
  let view: View = 'apps'
  let overview: KubeOverview | null = null
  let loading = false
  let loadError = ''
  let expanded: Record<string, boolean> = {}
  let shared = false
  let proposals: KubeProposal[] = []
  let forwards: KubeForward[] = []
  let changes: KubeChange[] | null = null
  let hours = 24
  let scan: KubeScan | null = null
  let scanning = false
  let revisions: Record<string, KubeRevision[]> = {}
  let panel: { type: 'logs'; target: string; containers: string[]; previous: boolean } | { type: 'files'; pod: string; containers: string[] } | null = null
  let busy: Record<string, boolean> = {}
  let timer: ReturnType<typeof setInterval> | undefined
  let offs: (() => void)[] = []
  let now = Date.now()

  $: src = tab.kube!
  $: prod = cluster?.prod ?? src.prod ?? false

  // ---------- abrir ----------

  async function open() {
    opening = true
    error = ''
    try {
      const base = { kind: src.kind, context: src.context, connectionId: '', secret: '', saveSecret: false, cols: 0, rows: 0 }
      if (src.kind === 'local') {
        cluster = await api.kubeOpen(base)
      } else {
        const ctxs = src.kind === 'bastion' ? await api.kubeContexts() : null
        const connId = src.kind === 'bastion' ? ctxs?.contexts.find((c) => c.name === src.context)?.via : src.connId
        const conn = get(connections).find((c) => c.id === connId)
        if (!conn) throw new Error(tr('connect.gone'))
        cluster = await connectWith(conn, {}, (req) => api.kubeOpen({ ...req, kind: src.kind, context: src.context }))
      }
      ns = cluster.namespace
      patchTab(tab.id, { status: 'ready', sessionId: cluster.id, title: cluster.title })
      const id = cluster.id
      offs.push(
        on('kube:proposal:' + id, (p: KubeProposal) => {
          proposals = [p, ...proposals.filter((x) => x.id !== p.id)]
          toast(tr('kube.claude.newProposal'), 'info')
        }),
        on('kube:fwd:' + id, () => loadForwards()),
      )
      await refresh()
    } catch (e) {
      error = errorText(e)
      patchTab(tab.id, { status: 'error' })
    } finally {
      opening = false
    }
  }

  async function refresh() {
    if (!cluster || !ns) return
    loading = true
    now = Date.now()
    try {
      if (view === 'changes') changes = await api.kubeChanges(cluster.id, ns, hours)
      else if (view !== 'scan') overview = await api.kubeOverview(cluster.id, ns)
      loadError = ''
    } catch (e) {
      loadError = errorText(e)
    } finally {
      loading = false
    }
  }

  async function loadForwards() {
    if (cluster) forwards = await api.kubeForwards(cluster.id).catch(() => forwards)
  }

  function setNs(v: string) {
    ns = v
    overview = null
    changes = null
    scan = null
    revisions = {}
    refresh()
  }

  function setView(v: View) {
    view = v
    if (v === 'changes' && !changes) refresh()
    if (v === 'scan' && !scan) runScan()
  }

  onMount(() => {
    open()
    timer = setInterval(() => {
      if (active && cluster && !loading && view !== 'scan' && !document.hidden) refresh()
    }, 15000)
  })
  onDestroy(() => {
    clearInterval(timer)
    offs.forEach((f) => f())
  })

  // ---------- acciones ----------

  function actionText(a: KubeAction): string {
    const name = objName(a.target)
    switch (a.action) {
      case 'restart':
        return tr('kube.act.restart', { name })
      case 'undo':
        return a.revision ? tr('kube.act.undoTo', { name, rev: a.revision }) : tr('kube.act.undo', { name })
      case 'scale':
        return tr('kube.act.scale', { name, n: a.replicas ?? 0 })
      case 'memory':
        return tr('kube.act.memory', { name, mem: a.memory ?? '' })
      case 'runCron':
        return tr('kube.act.runCron', { name })
      case 'deletePod':
        return tr('kube.act.deletePod', { name })
    }
  }

  async function run(a: KubeAction): Promise<boolean> {
    if (!cluster) return false
    let cmd = ''
    try {
      cmd = await api.kubeActionPreview(cluster.id, a)
    } catch (e) {
      toast(errorText(e), 'error')
      return false
    }
    const details: [string, string][] = [[tr('kube.act.command'), cmd]]
    if (a.reason) details.unshift([tr('kube.act.reason'), a.reason])
    const ok = await confirmDialog({
      title: actionText(a),
      message: tr(`kube.act.explain.${a.action}`) + (prod ? '\n\n' + tr('kube.act.prodWarning', { name: cluster.title }) : ''),
      details,
      okText: tr('kube.act.run'),
      danger: prod || a.action === 'deletePod' || (a.action === 'scale' && a.replicas === 0),
    })
    if (!ok) return false
    if (prod) {
      const typed = await promptDialog({ title: tr('kube.act.prodConfirmTitle'), message: tr('kube.act.prodConfirmMsg', { ns: a.namespace }), value: '' })
      if (typed?.trim() !== a.namespace) {
        if (typed !== null) toast(tr('kube.act.prodMismatch'), 'error')
        return false
      }
    }
    busy = { ...busy, [a.target]: true }
    try {
      const out = await api.kubeActionRun(cluster.id, a)
      toast(out || tr('kube.act.done'), 'success', 6000)
      setTimeout(refresh, 1500)
      return true
    } catch (e) {
      toast(errorText(e), 'error', 8000)
      return false
    } finally {
      busy = { ...busy, [a.target]: false }
    }
  }

  async function scaleApp(app: KubeApp) {
    const v = await promptDialog({ title: tr('kube.act.scaleTitle', { name: app.name }), message: tr('kube.act.scaleMsg', { n: app.desired }), value: String(app.desired) })
    if (v === null) return
    const n = Number(v)
    if (!Number.isInteger(n) || n < 0 || n > 100) return toast(tr('kube.act.scaleBad'), 'error')
    run({ action: 'scale', namespace: ns, target: app.id, replicas: n })
  }

  async function memoryApp(app: KubeApp, suggested?: string) {
    const container = app.containers.length > 1 ? await choiceDialog({ title: tr('kube.act.pickContainer'), message: '', choices: app.containers.map((c) => ({ value: c, label: c })) }) : app.containers[0]
    if (!container) return
    const v = await promptDialog({
      title: tr('kube.act.memoryTitle', { name: app.name }),
      message: tr('kube.act.memoryMsg', { cur: app.memLimit || tr('kube.noLimit') }),
      value: suggested ?? app.memLimit ?? '512Mi',
    })
    if (v) run({ action: 'memory', namespace: ns, target: app.id, container, memory: v.trim() })
  }

  async function loadRevisions(app: KubeApp) {
    if (!cluster) return
    try {
      revisions = { ...revisions, [app.id]: await api.kubeRevisions(cluster.id, ns, app.name) }
    } catch (e) {
      toast(errorText(e), 'error')
    }
  }

  // ---------- logs, terminal, archivos, reenvíos ----------

  function showLogs(target: string, containers: string[], previous = false) {
    panel = null
    setTimeout(() => (panel = { type: 'logs', target, containers, previous }))
  }

  function shell(pod: KubePod) {
    if (!cluster) return
    openKubeShell({ cluster: cluster.id, ns, pod: pod.name, container: pod.containers[0] ?? '' }, cluster.kind === 'server' ? (src.connId ?? LOCAL) : LOCAL)
  }

  async function pickPod(app: KubeApp): Promise<KubePod | null> {
    const pods = app.pods.filter((p) => p.phase === 'Running')
    if (!pods.length) {
      toast(tr('kube.noRunningPod'), 'error')
      return null
    }
    if (pods.length === 1) return pods[0]
    const name = await choiceDialog({ title: tr('kube.pickPod'), message: '', choices: pods.map((p) => ({ value: p.name, label: p.name })) })
    return pods.find((p) => p.name === name) ?? null
  }

  async function forward(app: KubeApp, target?: string, port?: number) {
    if (!cluster) return
    const ft = target && port ? { target, port } : forwardTarget(app)
    if (!ft) return toast(tr('kube.fwd.noPort'), 'error')
    const existing = forwards.find((f) => f.target === ft.target && f.port === ft.port && f.status === 'running')
    const f = existing ?? (await api.kubeForwardStart(cluster.id, ns, ft.target, ft.port, ft.port < 1024 ? ft.port + 10000 : ft.port).catch((e) => {
      toast(errorText(e), 'error', 8000)
      return null
    }))
    if (!f) return
    await loadForwards()
    const hint = connectHint(app, f.localPort)
    await clipboardSet(hint).catch(() => {})
    toast(tr('kube.fwd.ready', { addr: hint }), 'success', 8000)
    if (hint.startsWith('http')) openBrowser({ connId: LOCAL }, undefined, { url: hint })
  }

  async function nodeSsh(node: string) {
    if (!cluster || !node) return
    try {
      const addrs = await api.kubeNodeAddresses(cluster.id, node)
      const conn = get(connections).find((c) => addrs.includes(c.host))
      if (conn) openForConnection(conn, 'terminal')
      else toast(tr('kube.nodeNoConn', { node, addrs: addrs.slice(1).join(', ') }), 'info', 9000)
    } catch (e) {
      toast(errorText(e), 'error')
    }
  }

  // ---------- Claude ----------

  async function toggleShare() {
    if (!cluster) return
    if (!shared) {
      const st = await api.bridgeStatus().catch(() => null)
      if (st && !st.enabled) toast(tr('kube.claude.bridgeOff'), 'info', 9000)
    }
    try {
      await api.kubeSetShared(cluster.id, !shared)
      shared = !shared
    } catch (e) {
      toast(errorText(e), 'error')
    }
  }

  async function askClaude(app?: KubeApp, p?: KubeProblem) {
    if (!cluster) return
    if (!shared) await toggleShare()
    const text = app
      ? tr('kube.claude.promptApp', { cluster: cluster.title, ns, app: app.name, problem: p ? problemText(p, app) : tr(`kube.health.${app.health}`) })
      : tr('kube.claude.promptScan', { cluster: cluster.title, ns })
    await clipboardSet(text).catch(() => {})
    toast(tr('kube.claude.copied'), 'success', 7000)
  }

  async function applyProposal(p: KubeProposal) {
    if (await run(p.action)) proposals = proposals.filter((x) => x.id !== p.id)
  }

  // ---------- escaneo y cambios ----------

  async function runScan() {
    if (!cluster) return
    scanning = true
    try {
      scan = await api.kubeScan(cluster.id, ns)
    } catch (e) {
      toast(errorText(e), 'error')
    } finally {
      scanning = false
    }
  }

  // ---------- textos ----------

  function problemText(p: KubeProblem, app?: KubeApp): string {
    return tr(`kube.problem.${p.code}`, { limit: p.limit || app?.memLimit || tr('kube.noLimit'), count: p.count ?? 0, pod: p.pod ?? '', container: p.container ?? '' })
  }

  function findingText(f: KubeFinding): string {
    const p = f.params ?? {}
    if (f.code.startsWith('problem.')) return tr(`kube.problem.${f.code.slice(8)}`, { limit: p.limit || tr('kube.noLimit'), count: p.count ?? '0', pod: p.pod ?? '', container: f.container ?? '' })
    return tr(`kube.scan.${f.code}`, { ...p, container: f.container ?? '' })
  }

  function since(iso?: string) {
    const a = ago(iso, now)
    return a ? tr(a.key, { n: a.n }) : ''
  }

  function readyText(app: KubeApp) {
    if (app.kind === 'CronJob') return app.suspended ? tr('kube.cron.suspended') : tr('kube.cron.schedule', { s: app.schedule ?? '' })
    if (app.kind === 'Job') return app.ready ? tr('kube.job.done') : tr('kube.job.running')
    if (app.desired === 0) return tr('kube.stopped')
    return tr('kube.copies', { ready: app.ready, desired: app.desired })
  }

  // La línea técnica, en gris: tipo, versión, servicios, direcciones y discos.
  function techLine(app: KubeApp, tt: typeof tr): string {
    const parts = [app.kind]
    if (app.version) parts.push(app.version)
    for (const sv of app.services) parts.push(sv.name + sv.ports.map((p) => `:${p.port}`).join(''))
    parts.push(...app.urls)
    for (const d of app.disks) parts.push(tt('kube.disk', { size: d.size || '?' }))
    if (app.kind === 'CronJob' && app.lastRun) parts.push(tt('kube.cron.last', { when: since(app.lastRun) }))
    return parts.join(' · ')
  }

  const roleLabel = (r: KubeApp['role']) => tr(`kube.role.${r}`)
  const fixLabel = (f: KubeFix) => tr(f.label, { mem: f.action.memory ?? '' })

  $: apps = overview?.apps ?? []
  $: counts = { bad: apps.filter((a) => a.health === 'bad').length, warn: apps.filter((a) => a.health === 'warn').length }
  $: allPods = apps.flatMap((a) => a.pods.map((p) => ({ app: a, pod: p })))
  $: allServices = apps.flatMap((a) => a.services.map((s) => ({ app: a, svc: s })))
  $: running = forwards.filter((f) => f.status === 'running')
</script>

<div class="kv" class:prod>
  <header>
    {#if prod}<span class="prod" title={$t('kube.prodTip')}>{$t('kube.prodBadge')}</span>{/if}
    <Icon name="kube" size={15} />
    <strong class="title">{cluster?.title ?? tab.title}</strong>
    {#if cluster}
      <span class="sep">›</span>
      <select value={ns} on:change={(e) => setNs(e.currentTarget.value)} aria-label="Namespace">
        {#each cluster.namespaces as n}<option value={n}>{n}</option>{/each}
      </select>
      <nav>
        <button class:on={view === 'apps'} on:click={() => setView('apps')}>
          {$t('kube.view.apps')}
          {#if counts.bad}<span class="count bad">{counts.bad}</span>{:else if counts.warn}<span class="count warn">{counts.warn}</span>{/if}
        </button>
        <button class:on={view === 'changes'} on:click={() => setView('changes')}>{$t('kube.view.changes')}</button>
        <button class:on={view === 'scan'} on:click={() => setView('scan')}>{$t('kube.view.scan')}</button>
        <button class:on={view === 'advanced'} class="adv" on:click={() => setView('advanced')}>{$t('kube.view.advanced')}</button>
      </nav>
      <span class="grow" />
      {#if running.length}
        <span class="fwds" title={running.map((f) => `localhost:${f.localPort} → ${f.target}:${f.port}`).join('\n')}>
          <Icon name="ports" size={13} />
          {$t('kube.fwd.count', { n: running.length })}
        </span>
      {/if}
      <button class="ghost share" class:on={shared} title={$t('kube.claude.shareTip')} on:click={toggleShare}>
        <Icon name="eye" size={13} />
        {shared ? $t('kube.claude.shared') : $t('kube.claude.share')}
      </button>
      <button class="icon" title={$t('kube.refresh')} aria-label={$t('kube.refresh')} on:click={() => (view === 'scan' ? runScan() : refresh())} disabled={loading || scanning}>
        <Icon name="refresh" size={14} />
      </button>
    {/if}
  </header>

  {#if proposals.length}
    <div class="proposals">
      {#each proposals as p (p.id)}
        <div class="proposal">
          <div class="ptext">
            <div><strong>{$t('kube.claude.proposes')}</strong> {actionText(p.action)}</div>
            {#if p.action.reason}<div class="reason">{p.action.reason}</div>{/if}
            <code>{p.command}</code>
          </div>
          <div class="pact">
            <button class="primary" on:click={() => applyProposal(p)}>{$t('kube.claude.review')}</button>
            <button class="ghost" on:click={() => (proposals = proposals.filter((x) => x.id !== p.id))}>{$t('kube.claude.dismiss')}</button>
          </div>
        </div>
      {/each}
    </div>
  {/if}

  <div class="body">
    {#if opening}
      <div class="note">{$t('kube.opening', { name: tab.title })}</div>
    {:else if error}
      <div class="note err">
        <p>{error}</p>
        <button class="primary" on:click={open}>{$t('kube.retry')}</button>
      </div>
    {:else if loadError && !overview && view !== 'scan'}
      <div class="note err"><p>{loadError}</p><button class="primary" on:click={refresh}>{$t('kube.retry')}</button></div>
    {:else if view === 'apps'}
      {#if overview?.partial?.length}<div class="banner">{$t('kube.partial', { kinds: overview.partial.join(', ') })}</div>{/if}
      {#if !overview}
        <div class="note">{$t('kube.loading')}</div>
      {:else if !apps.length}
        <div class="note">{$t('kube.emptyNs', { ns })}</div>
      {:else}
        <ul class="apps">
          {#each apps as app (app.id)}
            <li class="app {app.health}">
              <div class="row" role="button" tabindex="0" on:click={() => (expanded = { ...expanded, [app.id]: !expanded[app.id] })} on:keydown={(e) => e.key === 'Enter' && (expanded = { ...expanded, [app.id]: !expanded[app.id] })}>
                <span class="dot {app.health}" title={$t(`kube.health.${app.health}`)} />
                <div class="main">
                  <div class="line1">
                    <span class="name">{app.name}</span>
                    <span class="what">· {roleLabel(app.role)}</span>
                    <span class="state {app.health}">· {readyText(app)}</span>
                    {#if busy[app.id]}<span class="what">· {$t('kube.working')}</span>{/if}
                  </div>
                  <div class="tech">{techLine(app, $t)}</div>
                </div>
                <div class="acts" on:click|stopPropagation on:keydown|stopPropagation role="presentation">
                  {#if app.pods.length}
                    <button class="ghost" on:click={() => showLogs(app.kind === 'Pod' ? `pod/${app.name}` : app.id, app.containers)}>{$t('kube.logs.button')}</button>
                    <button class="ghost" on:click={async () => { const p = await pickPod(app); if (p) shell(p) }}>{$t('kube.terminal')}</button>
                  {/if}
                  {#if forwardTarget(app)}
                    <button class="ghost" on:click={() => forward(app)}>{app.role === 'database' || app.role === 'cache' || app.role === 'queue' ? $t('kube.fwd.connect') : $t('kube.fwd.open')}</button>
                  {/if}
                  {#if app.kind === 'CronJob'}
                    <button class="ghost" on:click={() => run({ action: 'runCron', namespace: ns, target: app.id })}>{$t('kube.cron.runNow')}</button>
                  {/if}
                </div>
              </div>
              {#each app.problems as p}
                <div class="problem {p.severity}">
                  <div class="ptxt">{problemText(p, app)}{#if p.since}<span class="when">{' · ' + $t('kube.since', { when: since(p.since) })}</span>{/if}</div>
                  {#if p.detail || p.pod}<div class="tech">{[p.detail, (p.pods ?? [p.pod]).join(', ')].filter(Boolean).join(' · ')}</div>{/if}
                  <div class="fixes">
                    {#each fixesFor(app, p, ns) as f}
                      <button class="ghost" on:click={() => run(f.action)}>{fixLabel(f)}…</button>
                    {/each}
                    {#if ['oom', 'crashloop', 'restarts'].includes(p.code) && p.pod}
                      <button class="ghost" on:click={() => showLogs(`pod/${p.pod}`, app.containers, true)}>{$t('kube.logs.previousButton')}</button>
                    {/if}
                    <button class="ghost claude" on:click={() => askClaude(app, p)}>{$t('kube.claude.ask')}</button>
                  </div>
                </div>
              {/each}
              {#if expanded[app.id]}
                <div class="detail">
                  {#if app.image}<div class="tech">{[`${$t('kube.image')}: ${app.image}`, app.memLimit ? $t('kube.memLimit', { mem: app.memLimit }) : ''].filter(Boolean).join(' · ')}</div>{/if}
                  {#if app.pods.length}
                    <table>
                      <thead><tr><th>{$t('kube.col.pod')}</th><th>{$t('kube.col.state')}</th><th>{$t('kube.col.restarts')}</th><th>{$t('kube.col.node')}</th><th>{$t('kube.col.age')}</th><th /></tr></thead>
                      <tbody>
                        {#each app.pods as pod (pod.name)}
                          <tr>
                            <td class="mono">{pod.name}</td>
                            <td class:badtxt={pod.problem?.severity === 'bad'}>{pod.problem ? pod.problem.detail?.split(' ')[0] || pod.phase : pod.phase}</td>
                            <td>{pod.restarts}</td>
                            <td><button class="link" title={$t('kube.nodeSshTip')} on:click={() => nodeSsh(pod.node)}>{pod.node}</button></td>
                            <td>{since(pod.started)}</td>
                            <td class="podacts">
                              <button class="icon" title={$t('kube.logs.button')} aria-label={$t('kube.logs.button')} on:click={() => showLogs(`pod/${pod.name}`, pod.containers)}><Icon name="file" size={12} /></button>
                              <button class="icon" title={$t('kube.terminal')} aria-label={$t('kube.terminal')} on:click={() => shell(pod)} disabled={pod.phase !== 'Running'}><Icon name="terminal" size={12} /></button>
                              <button class="icon" title={$t('kube.files.button')} aria-label={$t('kube.files.button')} on:click={() => (panel = { type: 'files', pod: pod.name, containers: pod.containers })} disabled={pod.phase !== 'Running'}><Icon name="folder" size={12} /></button>
                              {#if app.kind !== 'Pod'}<button class="icon" title={$t('kube.act.deletePodTip')} aria-label={$t('kube.act.deletePodTip')} on:click={() => run({ action: 'deletePod', namespace: ns, target: `pod/${pod.name}` })}><Icon name="trash" size={12} /></button>{/if}
                            </td>
                          </tr>
                        {/each}
                      </tbody>
                    </table>
                  {/if}
                  <div class="more">
                    {#each app.services as s}
                      {#each s.ports as p}
                        <button class="ghost" on:click={() => forward(app, `service/${s.name}`, p.port)}>{$t('kube.fwd.port', { name: s.name, port: p.port })}</button>
                      {/each}
                    {/each}
                    {#each app.urls as u}
                      <button class="ghost" on:click={() => api.webOpenExternal(u)}><Icon name="external" size={12} /> {u}</button>
                    {/each}
                    {#if ['Deployment', 'StatefulSet', 'DaemonSet'].includes(app.kind)}
                      <button class="ghost" on:click={() => run({ action: 'restart', namespace: ns, target: app.id })}>{$t('kube.act.restartButton')}…</button>
                      <button class="ghost" on:click={() => memoryApp(app)}>{$t('kube.act.memoryButton')}…</button>
                    {/if}
                    {#if app.kind === 'Deployment' || app.kind === 'StatefulSet'}
                      <button class="ghost" on:click={() => scaleApp(app)}>{$t('kube.act.scaleButton')}…</button>
                    {/if}
                    {#if app.kind === 'Deployment'}
                      <button class="ghost" on:click={() => loadRevisions(app)}>{$t('kube.rev.button')}</button>
                    {/if}
                    <button class="ghost claude" on:click={() => askClaude(app)}>{$t('kube.claude.ask')}</button>
                  </div>
                  {#if revisions[app.id]}
                    <ul class="revs">
                      {#each revisions[app.id] as r (r.revision)}
                        <li>
                          <span class="mono">#{r.revision}</span>
                          <span class="mono">{r.image}</span>
                          <span class="when">{since(r.created)}</span>
                          {#if r.current}<span class="cur">{$t('kube.rev.current')}</span>{:else}<button class="ghost" on:click={() => run({ action: 'undo', namespace: ns, target: app.id, revision: r.revision })}>{$t('kube.rev.back')}…</button>{/if}
                        </li>
                      {/each}
                    </ul>
                  {/if}
                </div>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    {:else if view === 'changes'}
      <div class="toolbar">
        <span>{$t('kube.changes.intro')}</span>
        <select bind:value={hours} on:change={refresh} aria-label={$t('kube.changes.window')}>
          <option value={1}>{$t('kube.changes.h1')}</option>
          <option value={6}>{$t('kube.changes.h6')}</option>
          <option value={24}>{$t('kube.changes.h24')}</option>
          <option value={72}>{$t('kube.changes.h72')}</option>
        </select>
        <button class="ghost claude" on:click={() => askClaude()}>{$t('kube.claude.ask')}</button>
      </div>
      {#if !changes}
        <div class="note">{$t('kube.loading')}</div>
      {:else if !changes.length}
        <div class="note">{$t('kube.changes.none')}</div>
      {:else}
        <ul class="changes">
          {#each changes as c}
            <li class={c.type}>
              <span class="when" title={new Date(c.time).toLocaleString()}>{since(c.time)}</span>
              <span class="ctype">{$t(`kube.changes.type.${c.type}`)}</span>
              <span class="mono obj">{c.object}</span>
              <span class="msg">{c.type === 'rollout' ? $t('kube.changes.rollout', { image: c.image ?? '' }) : [c.reason, c.message].filter(Boolean).join(' · ')}{#if c.count && c.count > 1}<span class="when">{` ×${c.count}`}</span>{/if}</span>
            </li>
          {/each}
        </ul>
      {/if}
    {:else if view === 'scan'}
      {#if scanning && !scan}
        <div class="note">{$t('kube.scan.running')}</div>
      {:else if scan}
        <div class="metrics">
          <div><span class="label">{$t('kube.scan.problems')}</span><span class="big" class:badtxt={scan.findings.some((f) => f.severity === 'bad')}>{scan.findings.filter((f) => f.severity === 'bad').length}</span></div>
          <div><span class="label">{$t('kube.scan.warnings')}</span><span class="big">{scan.findings.filter((f) => f.severity === 'warn').length}</span></div>
          <div>
            <span class="label">{$t('kube.scan.cpu')}</span>
            <span class="big">{cpuText(scan.cpuRequested) + (scan.metrics ? ' / ' + cpuText(scan.cpuUsed) : '')}</span>
          </div>
          <div><span class="label">{$t('kube.scan.savings')}</span><span class="big">{scan.findings.filter((f) => f.severity === 'save').length}</span></div>
        </div>
        {#if !scan.metrics}<div class="banner">{$t('kube.scan.noMetrics')}</div>{/if}
        <div class="toolbar">
          <span>{$t('kube.scan.intro')}</span>
          <button class="ghost claude" on:click={() => askClaude()}>{$t('kube.claude.askScan')}</button>
        </div>
        {#if !scan.findings.length}
          <div class="note">{$t('kube.scan.clean')}</div>
        {:else}
          <ul class="findings">
            {#each scan.findings as f}
              <li class={f.severity}>
                <span class="sev">{$t(`kube.sev.${f.severity}`)}</span>
                <div>
                  <div>{findingText(f)}</div>
                  <div class="tech">{[f.object, f.container].filter(Boolean).join(' · ')}</div>
                </div>
              </li>
            {/each}
          </ul>
        {/if}
      {/if}
    {:else if view === 'advanced'}
      {#if !overview}
        <div class="note">{$t('kube.loading')}</div>
      {:else}
        <h3>{$t('kube.adv.workloads')}</h3>
        <table class="adv">
          <thead><tr><th>{$t('kube.col.kind')}</th><th>{$t('kube.col.name')}</th><th>{$t('kube.col.ready')}</th><th>{$t('kube.image')}</th></tr></thead>
          <tbody>
            {#each apps as a (a.id)}<tr><td>{a.kind}</td><td class="mono">{a.name}</td><td>{a.ready}/{a.desired}</td><td class="mono">{a.image}</td></tr>{/each}
          </tbody>
        </table>
        <h3>{$t('kube.adv.pods')}</h3>
        <table class="adv">
          <thead><tr><th>{$t('kube.col.name')}</th><th>{$t('kube.col.state')}</th><th>{$t('kube.col.restarts')}</th><th>{$t('kube.col.node')}</th><th>{$t('kube.col.ip')}</th></tr></thead>
          <tbody>
            {#each allPods as { pod } (pod.name)}<tr><td class="mono">{pod.name}</td><td>{pod.phase}</td><td>{pod.restarts}</td><td>{pod.node}</td><td class="mono">{pod.ip}</td></tr>{/each}
          </tbody>
        </table>
        <h3>{$t('kube.adv.services')}</h3>
        <table class="adv">
          <thead><tr><th>{$t('kube.col.name')}</th><th>{$t('kube.col.kind')}</th><th>{$t('kube.col.ports')}</th></tr></thead>
          <tbody>
            {#each allServices as { svc } (svc.name)}<tr><td class="mono">{svc.name}</td><td>{svc.type}</td><td class="mono">{svc.ports.map((p) => p.port + (p.nodePort ? `:${p.nodePort}` : '')).join(', ')}</td></tr>{/each}
          </tbody>
        </table>
      {/if}
    {/if}
  </div>

  {#if panel && cluster}
    <div class="panel">
      {#if panel.type === 'logs'}
        <KubeLogs cluster={cluster.id} {ns} target={panel.target} containers={panel.containers} previous={panel.previous} on:close={() => (panel = null)} />
      {:else}
        <KubeFiles cluster={cluster.id} {ns} pod={panel.pod} containers={panel.containers} on:close={() => (panel = null)} />
      {/if}
    </div>
  {/if}
  {#if running.length}
    <div class="fwdbar">
      {#each running as f (f.id)}
        <span class="fwd mono">localhost:{f.localPort} → {f.target}:{f.port} <button class="icon" title={$t('kube.fwd.stop')} aria-label={$t('kube.fwd.stop')} on:click={() => api.kubeForwardStop(f.id)}><Icon name="x" size={11} /></button></span>
      {/each}
    </div>
  {/if}
</div>

<style>
  .kv {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
    background: var(--bg);
    font-size: 13px;
    border-top: 2px solid transparent;
  }
  .kv.prod {
    border-top-color: var(--danger);
  }
  header {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 12px;
    background: var(--rail);
    border-bottom: 1px solid var(--border);
    flex-wrap: wrap;
  }
  .title {
    font-weight: 600;
  }
  .sep {
    color: var(--text-2);
  }
  header select {
    height: 26px;
  }
  .prod {
    border: 1px solid var(--danger);
    color: var(--danger);
    font-size: 11px;
    padding: 0 6px;
    line-height: 18px;
  }
  nav {
    display: flex;
    gap: 2px;
    margin-left: 8px;
  }
  nav button {
    background: transparent;
    border: 0;
    border-bottom: 2px solid transparent;
    color: var(--text-2);
    padding: 4px 8px;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  nav button.on {
    color: var(--text);
    border-bottom-color: var(--signal);
  }
  nav button.adv:not(.on) {
    opacity: 0.75;
  }
  .count {
    font-size: 10px;
    padding: 0 5px;
    line-height: 15px;
    color: var(--bg);
  }
  .count.bad {
    background: var(--danger);
  }
  .count.warn {
    background: var(--warning);
  }
  .grow {
    flex: 1;
  }
  .fwds {
    display: flex;
    align-items: center;
    gap: 4px;
    color: var(--text-2);
    font-size: 12px;
  }
  .share.on {
    border-color: var(--signal);
    color: var(--signal);
  }
  .body {
    flex: 1;
    min-height: 0;
    overflow: auto;
  }
  .panel {
    height: 42%;
    min-height: 160px;
    display: flex;
    flex-direction: column;
  }
  .note {
    padding: 32px;
    color: var(--text-2);
    text-align: center;
  }
  .note.err p {
    color: var(--danger);
    white-space: pre-wrap;
  }
  .banner {
    padding: 6px 12px;
    font-size: 12px;
    color: var(--warning);
    border-bottom: 1px solid var(--border);
  }
  .apps {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .app {
    border-bottom: 1px solid var(--border);
  }
  .row {
    display: grid;
    grid-template-columns: 14px minmax(0, 1fr) auto;
    gap: 10px;
    align-items: start;
    padding: 9px 12px;
    cursor: default;
    outline: none;
  }
  .row:hover,
  .row:focus-visible {
    background: var(--bg-3);
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    margin-top: 5px;
    background: var(--text-2);
  }
  .dot.ok {
    background: var(--signal);
  }
  .dot.warn {
    background: var(--warning);
  }
  .dot.bad {
    background: var(--danger);
  }
  .name {
    font-weight: 600;
  }
  .what,
  .when {
    color: var(--text-2);
  }
  .state.bad,
  .badtxt {
    color: var(--danger);
  }
  .state.warn {
    color: var(--warning);
  }
  .tech {
    color: var(--text-2);
    font-size: 11px;
    font-family: var(--mono);
    margin-top: 2px;
    overflow-wrap: anywhere;
  }
  .acts,
  .fixes,
  .more {
    display: flex;
    gap: 4px;
    flex-wrap: wrap;
  }
  .acts button,
  .fixes button,
  .more button,
  .pact button,
  .toolbar button {
    font-size: 12px;
    padding: 2px 8px;
  }
  .claude {
    border-color: var(--accent) !important;
  }
  .problem {
    margin: 0 12px 10px 36px;
    padding: 8px 10px;
    border: 1px solid var(--danger);
    line-height: 1.5;
  }
  .problem.warn {
    border-color: var(--warning);
  }
  .fixes {
    margin-top: 6px;
  }
  .detail {
    padding: 4px 12px 12px 36px;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    margin: 6px 0;
    font-size: 12px;
  }
  th {
    text-align: left;
    font-weight: normal;
    color: var(--text-2);
    border-bottom: 1px solid var(--border);
    padding: 3px 6px;
  }
  td {
    padding: 3px 6px;
    border-bottom: 1px solid var(--border);
  }
  .podacts {
    white-space: nowrap;
    text-align: right;
  }
  .link {
    background: transparent;
    border: 0;
    padding: 0;
    color: var(--text);
    text-decoration: underline dotted;
  }
  .more {
    margin-top: 6px;
  }
  .revs {
    list-style: none;
    margin: 8px 0 0;
    padding: 0;
    font-size: 12px;
  }
  .revs li {
    display: flex;
    gap: 10px;
    align-items: center;
    padding: 3px 0;
  }
  .cur {
    color: var(--signal);
  }
  .proposals {
    border-bottom: 1px solid var(--border);
  }
  .proposal {
    display: flex;
    gap: 12px;
    align-items: center;
    padding: 8px 12px;
    border-left: 3px solid var(--accent);
    background: var(--bg-2);
  }
  .ptext {
    flex: 1;
    min-width: 0;
    line-height: 1.5;
  }
  .reason {
    color: var(--text-2);
  }
  code {
    font-family: var(--mono);
    font-size: 11px;
    overflow-wrap: anywhere;
  }
  .pact {
    display: flex;
    gap: 6px;
  }
  .toolbar {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 12px;
    color: var(--text-2);
    border-bottom: 1px solid var(--border);
  }
  .toolbar span {
    flex: 1;
  }
  .changes,
  .findings {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .changes li {
    display: grid;
    grid-template-columns: 90px 110px minmax(120px, 0.6fr) minmax(0, 1fr);
    gap: 10px;
    padding: 5px 12px;
    border-bottom: 1px solid var(--border);
    font-size: 12px;
    align-items: baseline;
  }
  .changes li.warning .ctype,
  .changes li.restart .ctype {
    color: var(--danger);
  }
  .changes li.rollout .ctype {
    color: var(--signal);
  }
  .obj,
  .msg {
    overflow-wrap: anywhere;
  }
  .metrics {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    border-bottom: 1px solid var(--border);
  }
  .metrics div {
    display: flex;
    flex-direction: column;
    padding: 10px 12px;
    border-right: 1px solid var(--border);
  }
  .label {
    color: var(--text-2);
    font-size: 11px;
  }
  .big {
    font-size: 18px;
  }
  .findings li {
    display: grid;
    grid-template-columns: 80px minmax(0, 1fr);
    gap: 10px;
    padding: 7px 12px;
    border-bottom: 1px solid var(--border);
    line-height: 1.5;
  }
  .sev {
    font-size: 11px;
    color: var(--text-2);
  }
  .findings li.bad .sev {
    color: var(--danger);
  }
  .findings li.warn .sev {
    color: var(--warning);
  }
  .findings li.save .sev {
    color: var(--signal);
  }
  h3 {
    font-size: 12px;
    font-weight: normal;
    color: var(--text-2);
    margin: 12px 12px 0;
  }
  table.adv {
    margin: 4px 12px 8px;
    width: calc(100% - 24px);
  }
  .fwdbar {
    display: flex;
    gap: 12px;
    flex-wrap: wrap;
    padding: 3px 12px;
    border-top: 1px solid var(--border);
    background: var(--rail);
    font-size: 11px;
  }
  .fwd {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
</style>
