<script lang="ts">
  // Sección "Kubernetes" de la barra lateral: los contextos del kubeconfig de esta PC
  // y los servidores agregados por su kubectl. Un clic abre la pestaña del cluster.
  import { onMount } from 'svelte'
  import { t as tl, tr } from '../lib/i18n'
  import Icon from '../lib/Icon.svelte'
  import ContextMenu, { type MenuItem } from './ContextMenu.svelte'
  import { api, errorText, type KubeContext, type KubeContexts, type KubeServerEntry } from '../lib/api'
  import { choiceDialog, promptDialog } from '../lib/dialog'
  import { activeTabId, connections, openKube, tabs, toast } from '../lib/stores'
  import { treeNav } from '../lib/treenav'

  export let query = ''

  const KEY = 'osat.kubeCollapsed'
  let collapsed = (() => {
    try {
      return localStorage.getItem(KEY) === '1'
    } catch {
      return false
    }
  })()
  $: try {
    localStorage.setItem(KEY, collapsed ? '1' : '0')
  } catch {
    /* sin almacenamiento */
  }

  let data: KubeContexts | null = null
  let loading = false
  let menu: { x: number; y: number; items: MenuItem[] } | null = null

  async function load() {
    loading = true
    try {
      data = await api.kubeContexts()
    } catch (e) {
      toast(errorText(e), 'error')
    } finally {
      loading = false
    }
  }
  onMount(load)

  $: q = query.trim().toLowerCase()
  $: shownContexts = (data?.contexts ?? []).filter((c) => !q || c.name.toLowerCase().includes(q))
  $: shownServers = (data?.servers ?? []).filter((s) => !q || s.name.toLowerCase().includes(q))
  $: openKeys = new Set($tabs.filter((t) => t.kind === 'kube' && t.kube).map((t) => `${t.kube!.kind === 'server' ? 'server' : 'ctx'}:${t.kube!.context || t.kube!.connId}`))
  $: sshConns = $connections.filter((c) => (c.protocol ?? 'ssh') === 'ssh')

  function openContext(c: KubeContext) {
    openKube({ kind: c.via ? 'bastion' : 'local', context: c.name, prod: c.prod }, c.name)
  }
  function openServer(s: KubeServerEntry) {
    openKube({ kind: 'server', context: '', connId: s.connId, prod: s.prod }, s.name)
  }

  async function pickConn(title: string, message: string): Promise<string | null> {
    if (!sshConns.length) {
      toast(tr('kube.side.noSsh'), 'error')
      return null
    }
    return choiceDialog({
      title,
      message,
      choices: sshConns.slice(0, 30).map((c) => ({ value: c.id, label: c.group ? `${c.group} / ${c.name}` : c.name })),
    })
  }

  async function setBastion(c: KubeContext) {
    const id = await pickConn(tr('kube.side.bastionTitle'), tr('kube.side.bastionMsg', { name: c.name }))
    if (!id) return
    await save(() => api.kubeSetContextPrefs(c.name, id, c.prod))
  }
  const save = async (job: () => Promise<void>) => {
    try {
      await job()
      await load()
    } catch (e) {
      toast(errorText(e), 'error')
    }
  }

  async function addServer() {
    const id = await pickConn(tr('kube.side.addServerTitle'), tr('kube.side.addServerMsg'))
    if (id) await save(() => api.kubeAddServer(id, true, false))
  }

  async function chooseKubeconfig() {
    const cur = await api.kubeKubeconfig().catch(() => '')
    const v = await promptDialog({ title: tr('kube.side.kubeconfigTitle'), message: tr('kube.side.kubeconfigMsg'), value: cur })
    if (v !== null) await save(() => api.kubeSetKubeconfig(v))
  }

  function contextMenu(e: MouseEvent, c: KubeContext) {
    e.preventDefault()
    menu = {
      x: e.clientX,
      y: e.clientY,
      items: [
        { label: tr('common.open'), icon: 'kube', action: () => openContext(c) },
        { separator: true, label: '' },
        { label: tr('kube.side.setBastion'), icon: 'link', action: () => setBastion(c) },
        ...(c.via ? [{ label: tr('kube.side.noBastion'), icon: 'x', action: () => save(() => api.kubeSetContextPrefs(c.name, '', c.prod)) }] : []),
        {
          label: c.prod ? tr('kube.side.unmarkProd') : tr('kube.side.markProd'),
          icon: 'shield',
          action: () => save(() => api.kubeSetContextPrefs(c.name, c.via ?? '', !c.prod)),
        },
      ],
    }
  }

  function serverMenu(e: MouseEvent, s: KubeServerEntry) {
    e.preventDefault()
    menu = {
      x: e.clientX,
      y: e.clientY,
      items: [
        { label: tr('common.open'), icon: 'kube', action: () => openServer(s) },
        { label: s.prod ? tr('kube.side.unmarkProd') : tr('kube.side.markProd'), icon: 'shield', action: () => save(() => api.kubeAddServer(s.connId, true, !s.prod)) },
        { separator: true, label: '' },
        { label: tr('kube.side.removeServer'), icon: 'trash', danger: true, action: () => save(() => api.kubeAddServer(s.connId, false, false)) },
      ],
    }
  }

  const viaName = (id?: string) => $connections.find((c) => c.id === id)?.name ?? ''
  const isActive = (key: string) => {
    const t = $tabs.find((x) => x.id === $activeTabId)
    return !!t?.kube && `${t.kube.kind === 'server' ? 'server' : 'ctx'}:${t.kube.context || t.kube.connId}` === key
  }
</script>

{#if !q || shownContexts.length || shownServers.length}
  <div class="kube" role="tree" aria-label="Kubernetes" tabindex="-1" use:treeNav>
    <div
      class="group top head"
      role="treeitem"
      aria-level="1"
      aria-expanded={!collapsed}
      aria-selected="false"
      tabindex="-1"
      title={$tl('kube.side.tip')}
      on:click={() => (collapsed = !collapsed)}
      on:keydown={(e) => e.target === e.currentTarget && e.key === 'Enter' && (collapsed = !collapsed)}
    >
      <span class="chev">{collapsed ? '▸' : '▾'}</span>
      <span class="gname">Kubernetes</span>
      <button class="icon" tabindex="-1" title={$tl('kube.side.refresh')} aria-label={$tl('kube.side.refresh')} on:click|stopPropagation={load}>
        <Icon name="refresh" size={12} />
      </button>
      <button class="icon" tabindex="-1" title={$tl('kube.side.kubeconfig')} aria-label={$tl('kube.side.kubeconfig')} on:click|stopPropagation={chooseKubeconfig}>
        <Icon name="gear" size={12} />
      </button>
      <button class="icon" tabindex="-1" title={$tl('kube.side.addServer')} aria-label={$tl('kube.side.addServer')} on:click|stopPropagation={addServer}>
        <Icon name="plus" size={12} />
      </button>
    </div>
    {#if !collapsed || q}
      {#if data && !data.kubectl}
        <div class="note" title={$tl('kube.side.noKubectlTip')}>{$tl('kube.side.noKubectl')}</div>
      {:else if data?.error}
        <div class="note err" title={data.error}>{$tl('kube.side.readError')}</div>
      {:else if data && !data.contexts.length && !data.servers.length}
        <div class="note">{$tl('kube.side.empty')}</div>
      {:else if !data && loading}
        <div class="note">{$tl('kube.side.loading')}</div>
      {/if}
      {#each shownContexts as c (c.name)}
        <div
          class="item"
          class:active={isActive('ctx:' + c.name)}
          role="treeitem"
          aria-level="2"
          aria-selected="false"
          tabindex="-1"
          title={[c.server, c.via ? $tl('kube.side.viaTip', { name: viaName(c.via) }) : ''].filter(Boolean).join(' · ')}
          on:click={() => openContext(c)}
          on:keydown={(e) => e.target === e.currentTarget && e.key === 'Enter' && openContext(c)}
          on:contextmenu={(e) => contextMenu(e, c)}
        >
          <span class="dot" class:on={openKeys.has('ctx:' + c.name)} />
          <span class="name">{c.name}</span>
          {#if c.via}<span class="tag" title={$tl('kube.side.viaTip', { name: viaName(c.via) })}><Icon name="link" size={11} /></span>{/if}
          {#if c.prod}<span class="prod">{$tl('kube.prod')}</span>{/if}
        </div>
      {/each}
      {#each shownServers as s (s.connId)}
        <div
          class="item"
          class:active={isActive('server:' + s.connId)}
          role="treeitem"
          aria-level="2"
          aria-selected="false"
          tabindex="-1"
          title={$tl('kube.side.serverTip')}
          on:click={() => openServer(s)}
          on:keydown={(e) => e.target === e.currentTarget && e.key === 'Enter' && openServer(s)}
          on:contextmenu={(e) => serverMenu(e, s)}
        >
          <span class="dot" class:on={openKeys.has('server:' + s.connId)} />
          <span class="name">{s.name}</span>
          <span class="tag"><Icon name="server" size={11} /></span>
          {#if s.prod}<span class="prod">{$tl('kube.prod')}</span>{/if}
        </div>
      {/each}
    {/if}
  </div>
  <div class="divider" />
{/if}

{#if menu}
  <ContextMenu x={menu.x} y={menu.y} items={menu.items} on:close={() => (menu = null)} />
{/if}

<style>
  .divider {
    flex: none;
    height: 1px;
    background: var(--border);
    margin: 6px 10px;
  }
  .group {
    display: flex;
    align-items: center;
    width: 100%;
    height: 24px;
    padding: 0 10px 0 7px;
    color: var(--text-2);
    font-size: 12px;
    cursor: default;
  }
  .group:hover {
    color: var(--text);
  }
  .chev {
    display: flex;
    justify-content: center;
    width: 9px;
    margin-right: 1px;
    flex: none;
  }
  .gname {
    flex: 1;
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .head .icon {
    margin-left: 6px;
    padding: 0 3px;
    color: var(--text-2);
  }
  .head .icon:hover {
    color: var(--text);
  }
  .item {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 24px;
    padding: 0 10px 0 17px;
    cursor: default;
    outline: none;
  }
  .item:hover,
  .item:focus-visible {
    background: var(--bg-3);
  }
  .item.active {
    background: var(--bg-4);
  }
  .name {
    flex: 1;
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--border);
    flex: none;
  }
  .dot.on {
    background: var(--signal);
  }
  .tag {
    display: inline-flex;
    color: var(--text-2);
  }
  .prod {
    font-size: 10px;
    padding: 0 4px;
    border: 1px solid var(--danger);
    color: var(--danger);
    line-height: 14px;
  }
  .note {
    padding: 2px 10px 4px 17px;
    font-size: 11px;
    color: var(--text-2);
  }
  .note.err {
    color: var(--danger);
  }
</style>
