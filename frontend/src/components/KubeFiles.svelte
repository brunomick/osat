<script lang="ts">
  // Archivos dentro de un contenedor (con el ls y el cat del propio contenedor): navegar, ver y bajar.
  import { createEventDispatcher, onMount } from 'svelte'
  import { t } from '../lib/i18n'
  import Icon from '../lib/Icon.svelte'
  import { api, errorText, type KubeFile } from '../lib/api'
  import { toast } from '../lib/stores'

  export let cluster: string
  export let ns: string
  export let pod: string
  export let containers: string[] = []

  const dispatch = createEventDispatcher<{ close: void }>()

  let container = containers[0] ?? ''
  let dir = '/'
  let files: KubeFile[] = []
  let error = ''
  let loading = false
  let viewing: { path: string; text: string } | null = null

  const join = (d: string, n: string) => (d.endsWith('/') ? d + n : `${d}/${n}`)
  const parent = (d: string) => (d === '/' ? '/' : d.replace(/\/[^/]+\/?$/, '') || '/')

  async function load(d = dir) {
    loading = true
    error = ''
    viewing = null
    try {
      files = await api.kubeFiles(cluster, ns, pod, container, d)
      dir = d
    } catch (e) {
      error = errorText(e)
    } finally {
      loading = false
    }
  }

  async function open(f: KubeFile) {
    const p = join(dir, f.name)
    if (f.dir || (f.link && !f.size)) return load(p)
    try {
      viewing = { path: p, text: await api.kubeReadFile(cluster, ns, pod, container, p) }
    } catch (e) {
      toast(errorText(e), 'error')
    }
  }

  async function download(p: string) {
    try {
      const out = await api.kubeDownload(cluster, ns, pod, container, p)
      if (out) toast($t('kube.files.saved', { path: out }), 'success')
    } catch (e) {
      toast(errorText(e), 'error')
    }
  }

  const size = (n: number) => (n < 1024 ? `${n} B` : n < 1 << 20 ? `${Math.round(n / 1024)} KB` : `${Math.round(n / (1 << 20))} MB`)

  onMount(() => load('/'))
</script>

<section class="files">
  <div class="bar">
    <Icon name="folder" size={13} />
    <span class="mono">{pod}</span>
    {#if containers.length > 1}
      <select bind:value={container} on:change={() => load(dir)} aria-label={$t('kube.logs.container')}>
        {#each containers as c}<option value={c}>{c}</option>{/each}
      </select>
    {/if}
    <button class="icon" title={$t('kube.files.up')} aria-label={$t('kube.files.up')} on:click={() => load(parent(dir))} disabled={dir === '/'}><Icon name="up" size={13} /></button>
    <input class="path mono" value={dir} on:change={(e) => load(e.currentTarget.value)} aria-label={$t('kube.files.path')} />
    <button class="icon" title={$t('kube.refresh')} aria-label={$t('kube.refresh')} on:click={() => load(dir)}><Icon name="refresh" size={13} /></button>
    <button class="icon" title={$t('common.close')} aria-label={$t('common.close')} on:click={() => dispatch('close')}><Icon name="x" size={13} /></button>
  </div>
  {#if viewing}
    <div class="viewbar">
      <button class="ghost" on:click={() => (viewing = null)}><Icon name="back" size={13} /> {$t('kube.files.back')}</button>
      <span class="mono">{viewing.path}</span>
      <button class="ghost" on:click={() => viewing && download(viewing.path)}><Icon name="download" size={13} /> {$t('kube.files.download')}</button>
    </div>
    <pre class="mono">{viewing.text}</pre>
  {:else if error}
    <div class="msg err">{error}</div>
  {:else if loading && !files.length}
    <div class="msg">{$t('kube.loading')}</div>
  {:else}
    <ul>
      {#each files as f (f.name)}
        <li>
          <button class="row" on:click={() => open(f)} title={f.link ? `${f.name} → ${f.link}` : f.name}>
            <Icon name={f.dir ? 'folder' : f.link ? 'link' : 'file'} size={13} />
            <span class="name mono">{f.name}</span>
            <span class="meta">{f.dir ? '' : size(f.size)}</span>
            <span class="meta">{f.modified}</span>
          </button>
          {#if !f.dir}
            <button class="icon" title={$t('kube.files.download')} aria-label={$t('kube.files.download')} on:click={() => download(join(dir, f.name))}><Icon name="download" size={12} /></button>
          {/if}
        </li>
      {/each}
      {#if !files.length}<li class="msg">{$t('kube.files.empty')}</li>{/if}
    </ul>
  {/if}
</section>

<style>
  .files {
    display: flex;
    flex-direction: column;
    min-height: 0;
    height: 100%;
    border-top: 1px solid var(--border);
    background: var(--bg);
  }
  .bar,
  .viewbar {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 8px;
    border-bottom: 1px solid var(--border);
    background: var(--rail);
  }
  .path {
    flex: 1;
    height: 24px;
  }
  select {
    height: 24px;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    overflow: auto;
    flex: 1;
  }
  li {
    display: flex;
    align-items: center;
  }
  .row {
    flex: 1;
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr) 80px 150px;
    gap: 8px;
    align-items: center;
    padding: 3px 10px;
    background: transparent;
    border: 0;
    text-align: left;
    color: var(--text);
    font-size: 12px;
  }
  .row:hover {
    background: var(--bg-3);
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .meta {
    color: var(--text-2);
    font-size: 11px;
    white-space: nowrap;
  }
  pre {
    flex: 1;
    margin: 0;
    padding: 8px 10px;
    overflow: auto;
    font-size: 12px;
    user-select: text;
  }
  .msg {
    padding: 10px;
    color: var(--text-2);
    font-size: 12px;
  }
  .msg.err {
    color: var(--danger);
  }
</style>
