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

  type View = 'apps' | 'changes' | 'scan'

  let cluster: KubeCluster | null = null
  let error = ''
  let opening = true
  let ns = ''
  let view: View = 'apps'
  let overview: KubeOverview | null = null
  let loading = false
  let loadError = ''
  let selected: string | null = null
  let moreOpen: Record<string, boolean> = {}
  let sideMore = false
  let sideTech = false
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
    selected = null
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

  function select(app: KubeApp) {
    if (selected !== app.id) revisions = {}
    selected = selected === app.id ? null : app.id
  }

  // Una frase con cómo está el namespace: "1 aplicación tiene un problema. 3 funcionan bien."
  function summaryText(att: KubeApp[], ok: number, off: number, tt: typeof tr): string {
    const bad = att.filter((a) => a.health === 'bad').length
    const warn = att.length - bad
    const plural = (key: string, n: number) => tt(`${key}.${n === 1 ? 'one' : 'other'}`, { n })
    if (!att.length && !off) return plural('kube.sum.allOk', ok)
    const parts: string[] = []
    if (bad) parts.push(plural('kube.sum.bad', bad))
    if (warn) parts.push(plural('kube.sum.warn', warn))
    if (ok) parts.push(plural('kube.sum.ok', ok))
    if (off) parts.push(plural('kube.sum.idle', off))
    return parts.join(' ')
  }

  const imageTag = (img: string) => img.slice(img.lastIndexOf('/') + 1)
  const roleLabel = (r: KubeApp['role']) => tr(`kube.role.${r}`)
  const fixLabel = (f: KubeFix) => tr(f.label, { mem: f.action.memory ?? '' })

  $: apps = overview?.apps ?? []
  $: counts = { bad: apps.filter((a) => a.health === 'bad').length, warn: apps.filter((a) => a.health === 'warn').length }
  $: attention = apps.filter((a) => a.health === 'bad' || a.health === 'warn')
  $: healthy = apps.filter((a) => a.health === 'ok')
  $: idle = apps.filter((a) => a.health === 'idle')
  $: sel = apps.find((a) => a.id === selected) ?? null
  $: summary = summaryText(attention, healthy.length, idle.length, $t)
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
        <div class="split" class:withside={!!sel}>
          <div class="list">
            <p class="summary">{summary}</p>

            {#each attention as app (app.id)}
              {@const p = app.problems[0]}
              {@const fixes = p ? fixesFor(app, p, ns) : []}
              <div class="card {app.health}" class:sel={sel?.id === app.id}>
                <button class="cardhead" on:click={() => select(app)}>
                  <span class="dot {app.health}" />
                  <span class="name">{app.name}</span>
                  <span class="what">{roleLabel(app.role)} · {readyText(app)}</span>
                  {#if busy[app.id]}<span class="what">{$t('kube.working')}</span>{/if}
                </button>
                {#if p}
                  <p class="ptxt">{problemText(p, app)}{#if p.since}<span class="when">{' ' + $t('kube.since', { when: since(p.since) })}</span>{/if}</p>
                  {#if p.detail}<p class="tech">{p.detail}</p>{/if}
                  {#if app.problems.length > 1 && !moreOpen[app.id]}<p class="what">{$t(app.problems.length === 2 ? 'kube.moreProblems.one' : 'kube.moreProblems.other', { n: app.problems.length - 1 })}</p>{/if}
                {:else}
                  <p class="ptxt">{$t('kube.notAllReady', { ready: app.ready, desired: app.desired })}</p>
                {/if}
                <div class="cardacts">
                  {#if fixes[0]}
                    <button class="primary" on:click={() => run(fixes[0].action)}>{fixLabel(fixes[0])}…</button>
                  {:else if app.pods.length}
                    <button class="primary" on:click={() => showLogs(app.kind === 'Pod' ? `pod/${app.name}` : app.id, app.containers, !!p?.pod && ['crashloop', 'restarts'].includes(p.code))}>{$t('kube.logs.button')}</button>
                  {/if}
                  {#if fixes.length > 1 || app.problems.length > 1 || (p?.pod && ['oom', 'crashloop', 'restarts'].includes(p.code))}
                    <button class="link" on:click={() => (moreOpen = { ...moreOpen, [app.id]: !moreOpen[app.id] })}>{moreOpen[app.id] ? $t('kube.lessOptions') : $t('kube.otherOptions')}</button>
                  {/if}
                  <button class="link" on:click={() => askClaude(app, p)}>{$t('kube.claude.ask')}</button>
                </div>
                {#if moreOpen[app.id]}
                  {#each app.problems.slice(1) as q}<p class="ptxt">{problemText(q, app)}</p>{/each}
                  <div class="cardacts more">
                    {#each fixes.slice(1) as f}<button class="ghost" on:click={() => run(f.action)}>{fixLabel(f)}…</button>{/each}
                    {#if p?.pod && ['oom', 'crashloop', 'restarts'].includes(p.code)}
                      <button class="ghost" on:click={() => p?.pod && showLogs(`pod/${p.pod}`, app.containers, true)}>{$t('kube.logs.previousButton')}</button>
                    {/if}
                  </div>
                {/if}
              </div>
            {/each}

            {#each [{ key: 'ok', list: healthy }, { key: 'idle', list: idle }] as group (group.key)}
              {#if group.list.length}
                <p class="sec">{$t(`kube.sec.${group.key}`)}</p>
                {#each group.list as app (app.id)}
                  <button class="row" class:sel={sel?.id === app.id} on:click={() => select(app)}>
                    <span class="dot {app.health}" />
                    <span class="name">{app.name}</span>
                    <span class="what">{roleLabel(app.role)} · {readyText(app)}</span>
                    {#if busy[app.id]}<span class="what">{$t('kube.working')}</span>{/if}
                  </button>
                {/each}
              {/if}
            {/each}
          </div>

          {#if sel}
            {@const app = sel}
            <aside class="side">
              <div class="sidehead">
                <div>
                  <strong>{app.name}</strong>
                  <div class="what">{roleLabel(app.role)} · {readyText(app)}</div>
                </div>
                <button class="icon" title={$t('common.close')} aria-label={$t('common.close')} on:click={() => (selected = null)}><Icon name="x" size={13} /></button>
              </div>
              {#each app.urls as u}
                <button class="link url" on:click={() => api.webOpenExternal(u)}><Icon name="external" size={12} /> {u}</button>
              {/each}
              <div class="sideacts">
                {#if forwardTarget(app)}
                  <button on:click={() => forward(app)}><Icon name="ports" size={13} /> {app.role === 'database' || app.role === 'cache' || app.role === 'queue' ? $t('kube.fwd.connect') : $t('kube.fwd.open')}</button>
                {/if}
                {#if app.pods.length}
                  <button on:click={() => showLogs(app.kind === 'Pod' ? `pod/${app.name}` : app.id, app.containers)}><Icon name="file" size={13} /> {$t('kube.logs.button')}</button>
                  <button on:click={async () => { const p = await pickPod(app); if (p) shell(p) }}><Icon name="terminal" size={13} /> {$t('kube.terminal')}</button>
                  <button on:click={async () => { const p = await pickPod(app); if (p) panel = { type: 'files', pod: p.name, containers: p.containers } }}><Icon name="folder" size={13} /> {$t('kube.files.button')}</button>
                {/if}
                {#if app.kind === 'CronJob'}
                  <button on:click={() => run({ action: 'runCron', namespace: ns, target: app.id })}><Icon name="refresh" size={13} /> {$t('kube.cron.runNow')}</button>
                {/if}
              </div>

              {#if ['Deployment', 'StatefulSet', 'DaemonSet'].includes(app.kind)}
                <button class="fold" on:click={() => (sideMore = !sideMore)}>{sideMore ? '▾' : '▸'} {$t('kube.moreActions')}</button>
                {#if sideMore}
                  <div class="sideacts small">
                    <button class="ghost" on:click={() => run({ action: 'restart', namespace: ns, target: app.id })}>{$t('kube.act.restartButton')}…</button>
                    {#if app.kind !== 'DaemonSet'}<button class="ghost" on:click={() => scaleApp(app)}>{$t('kube.act.scaleButton')}…</button>{/if}
                    <button class="ghost" on:click={() => memoryApp(app)}>{$t('kube.act.memoryButton')}…</button>
                    {#if app.kind === 'Deployment'}<button class="ghost" on:click={() => loadRevisions(app)}>{$t('kube.rev.button')}</button>{/if}
                  </div>
                  {#if revisions[app.id]}
                    <ul class="revs">
                      {#each revisions[app.id] as r (r.revision)}
                        <li>
                          <span class="mono">#{r.revision} {imageTag(r.image)}</span>
                          <span class="when">{since(r.created)}</span>
                          {#if r.current}<span class="cur">{$t('kube.rev.current')}</span>{:else}<button class="link" on:click={() => run({ action: 'undo', namespace: ns, target: app.id, revision: r.revision })}>{$t('kube.rev.back')}…</button>{/if}
                        </li>
                      {/each}
                    </ul>
                  {/if}
                {/if}
              {/if}

              <button class="fold" on:click={() => (sideTech = !sideTech)}>{sideTech ? '▾' : '▸'} {$t('kube.techDetails')}</button>
              {#if sideTech}
                <dl class="tech-list">
                  <dt>{$t('kube.col.kind')}</dt><dd>{app.kind}</dd>
                  {#if app.image}<dt>{$t('kube.image')}</dt><dd class="mono">{app.image}</dd>{/if}
                  {#if app.memLimit}<dt>{$t('kube.memLimitLabel')}</dt><dd>{app.memLimit}</dd>{/if}
                  {#each app.services as s}<dt>{$t('kube.serviceLabel')}</dt><dd class="mono">{s.name} ({s.type}) {s.ports.map((p) => p.port).join(', ')}</dd>{/each}
                  {#each app.disks as d}<dt>{$t('kube.diskLabel')}</dt><dd class="mono">{d.name} · {d.size || '?'}</dd>{/each}
                  {#if app.schedule}<dt>{$t('kube.scheduleLabel')}</dt><dd class="mono">{app.schedule}</dd>{/if}
                </dl>
                {#if app.pods.length}
                  <p class="sec">{$t('kube.adv.pods')}</p>
                  <ul class="pods">
                    {#each app.pods as pod (pod.name)}
                      <li>
                        <span class="dot {pod.problem ? pod.problem.severity : pod.ready ? 'ok' : 'warn'}" />
                        <span class="mono pname" title={pod.name}>{pod.name}</span>
                        <span class="what">{$t('kube.podLine', { restarts: pod.restarts, node: pod.node || '?' })}</span>
                        <span class="podacts">
                          <button class="icon" title={$t('kube.logs.button')} aria-label={$t('kube.logs.button')} on:click={() => showLogs(`pod/${pod.name}`, pod.containers)}><Icon name="file" size={12} /></button>
                          <button class="icon" title={$t('kube.terminal')} aria-label={$t('kube.terminal')} on:click={() => shell(pod)} disabled={pod.phase !== 'Running'}><Icon name="terminal" size={12} /></button>
                          {#if pod.node}<button class="icon" title={$t('kube.nodeSshTip')} aria-label={$t('kube.nodeSshTip')} on:click={() => nodeSsh(pod.node)}><Icon name="server" size={12} /></button>{/if}
                          {#if app.kind !== 'Pod'}<button class="icon" title={$t('kube.act.deletePodTip')} aria-label={$t('kube.act.deletePodTip')} on:click={() => run({ action: 'deletePod', namespace: ns, target: `pod/${pod.name}` })}><Icon name="trash" size={12} /></button>{/if}
                        </span>
                      </li>
                    {/each}
                  </ul>
                {/if}
              {/if}
            </aside>
          {/if}
        </div>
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
        <p class="summary">{$t('kube.changes.summary', { rollouts: changes.filter((c) => c.type === 'rollout').length, restarts: changes.filter((c) => c.type === 'restart').length, warnings: changes.filter((c) => c.type === 'warning').length })}</p>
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
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    min-height: 100%;
  }
  .split.withside {
    grid-template-columns: minmax(0, 1fr) 300px;
  }
  .list {
    padding: 4px 0 16px;
    min-width: 0;
  }
  .summary {
    margin: 14px 16px 10px;
    font-size: 15px;
  }
  .sec {
    margin: 14px 16px 4px;
    font-size: 11px;
    color: var(--text-2);
  }
  .card {
    margin: 8px 16px;
    padding: 12px 14px;
    border: 1px solid var(--danger);
  }
  .card.warn {
    border-color: var(--warning);
  }
  .card.sel {
    background: var(--bg-2);
  }
  .cardhead,
  .row {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    background: transparent;
    border: 0;
    padding: 0;
    color: var(--text);
    text-align: left;
    font: inherit;
  }
  .row {
    padding: 7px 16px;
  }
  .row:hover,
  .row.sel {
    background: var(--bg-3);
  }
  .ptxt {
    margin: 8px 0 0;
    line-height: 1.55;
  }
  .card .tech {
    margin: 2px 0 0;
  }
  .card > .what {
    margin: 4px 0 0;
  }
  .cardacts {
    display: flex;
    gap: 14px;
    align-items: center;
    flex-wrap: wrap;
    margin-top: 10px;
  }
  .cardacts.more {
    gap: 6px;
  }
  .cardacts button.primary,
  .cardacts button.ghost {
    font-size: 12px;
    padding: 3px 10px;
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    flex: none;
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
  .badtxt {
    color: var(--danger);
  }
  .tech {
    color: var(--text-2);
    font-size: 11px;
    font-family: var(--mono);
    overflow-wrap: anywhere;
  }
  .link {
    background: transparent;
    border: 0;
    padding: 0;
    color: var(--text-2);
    font-size: 12px;
    text-decoration: underline dotted;
  }
  .link:hover {
    color: var(--text);
  }
  .pact button,
  .toolbar button {
    font-size: 12px;
    padding: 2px 8px;
  }
  .claude {
    border-color: var(--accent) !important;
  }
  .side {
    border-left: 1px solid var(--border);
    background: var(--bg-2);
    padding: 12px 14px;
    display: flex;
    flex-direction: column;
    gap: 10px;
    min-width: 0;
  }
  .sidehead {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 8px;
  }
  .sidehead strong {
    font-size: 14px;
  }
  .url {
    display: flex;
    align-items: center;
    gap: 6px;
    text-align: left;
    overflow-wrap: anywhere;
  }
  .sideacts {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .sideacts button {
    display: flex;
    align-items: center;
    gap: 8px;
    justify-content: flex-start;
    font-size: 12px;
  }
  .sideacts.small {
    flex-direction: row;
    flex-wrap: wrap;
  }
  .fold {
    background: transparent;
    border: 0;
    border-top: 1px solid var(--border);
    padding: 8px 0 0;
    color: var(--text-2);
    text-align: left;
    font-size: 12px;
  }
  .fold:hover {
    color: var(--text);
  }
  .tech-list {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 3px 10px;
    margin: 0;
    font-size: 11px;
  }
  .tech-list dt {
    color: var(--text-2);
  }
  .tech-list dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .side .sec {
    margin: 4px 0 0;
  }
  .pods {
    list-style: none;
    margin: 0;
    padding: 0;
    font-size: 11px;
  }
  .pods li {
    display: grid;
    grid-template-columns: 10px minmax(0, 1fr) auto;
    gap: 6px;
    align-items: center;
    padding: 3px 0;
  }
  .pods .what {
    grid-column: 2;
  }
  .pods .podacts {
    grid-row: 1;
    grid-column: 3;
    white-space: nowrap;
  }
  .pname {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .revs {
    list-style: none;
    margin: 0;
    padding: 0;
    font-size: 11px;
  }
  .revs li {
    display: flex;
    gap: 8px;
    align-items: center;
    flex-wrap: wrap;
    padding: 2px 0;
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
