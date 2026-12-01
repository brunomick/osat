<script lang="ts">
  // Logs en vivo de un pod o de todos los pods de una aplicación (kubectl logs -f).
  import { createEventDispatcher, onDestroy, onMount, tick } from 'svelte'
  import { t } from '../lib/i18n'
  import Icon from '../lib/Icon.svelte'
  import { api, errorText, on } from '../lib/api'

  export let cluster: string
  export let ns: string
  export let target: string
  export let containers: string[] = []
  export let previous = false

  const dispatch = createEventDispatcher<{ close: void }>()
  const MAX = 5000

  let lines: string[] = []
  let container = ''
  let filter = ''
  let paused = false
  let follow = true
  let ended = ''
  let running = false
  let logId = ''
  let off: (() => void)[] = []
  let box: HTMLPreElement
  let pending: string[] = []

  async function start() {
    stop()
    lines = []
    pending = []
    ended = ''
    running = true
    try {
      logId = await api.kubeLogsStart(cluster, { namespace: ns, target, container: container || undefined, previous, follow: !previous, tail: 1000 })
    } catch (e) {
      running = false
      ended = errorText(e)
      return
    }
    const id = logId
    off = [
      on('kube:log:' + id, (batch: string[]) => {
        if (paused) {
          pending.push(...batch)
          return
        }
        push(batch)
      }),
      on('kube:logend:' + id, (msg: string) => {
        running = false
        ended = msg || ''
      }),
    ]
  }

  async function push(batch: string[]) {
    lines = lines.concat(batch)
    if (lines.length > MAX) lines = lines.slice(lines.length - MAX)
    if (follow) {
      await tick()
      if (box) box.scrollTop = box.scrollHeight
    }
  }

  function stop() {
    off.forEach((f) => f())
    off = []
    if (logId) api.kubeLogsStop(logId).catch(() => {})
    logId = ''
  }

  function togglePause() {
    paused = !paused
    if (!paused && pending.length) {
      const b = pending
      pending = []
      push(b)
    }
  }

  function onScroll() {
    if (!box) return
    follow = box.scrollTop + box.clientHeight >= box.scrollHeight - 8
  }

  $: shown = filter.trim() ? lines.filter((l) => l.toLowerCase().includes(filter.trim().toLowerCase())) : lines

  onMount(start)
  onDestroy(stop)
</script>

<section class="logs">
  <div class="bar">
    <Icon name="file" size={13} />
    <span class="mono what">{target}</span>
    {#if containers.length > 1 && target.startsWith('pod/')}
      <select bind:value={container} on:change={start} aria-label={$t('kube.logs.container')}>
        <option value="">{$t('kube.logs.allContainers')}</option>
        {#each containers as c}<option value={c}>{c}</option>{/each}
      </select>
    {/if}
    <label class="check" title={$t('kube.logs.previousTip')}>
      <input type="checkbox" bind:checked={previous} on:change={start} />
      {$t('kube.logs.previous')}
    </label>
    <input class="filter" placeholder={$t('kube.logs.filter')} bind:value={filter} />
    <button class="ghost" on:click={togglePause} disabled={previous}>{paused ? $t('kube.logs.resume') : $t('kube.logs.pause')}</button>
    <button class="icon" title={$t('kube.refresh')} aria-label={$t('kube.refresh')} on:click={start}><Icon name="refresh" size={13} /></button>
    <button class="icon" title={$t('common.close')} aria-label={$t('common.close')} on:click={() => dispatch('close')}><Icon name="x" size={13} /></button>
  </div>
  <pre bind:this={box} on:scroll={onScroll} class="mono">{#each shown as l}{l + '\n'}{/each}{#if !lines.length && running}<span class="dim">{$t('kube.logs.waiting')}</span>{/if}{#if !running && !lines.length && !ended}<span class="dim">{$t('kube.logs.empty')}</span>{/if}</pre>
  {#if ended}<div class="end">{ended}</div>{/if}
  {#if paused && pending.length}<div class="end dim">{$t('kube.logs.pending', { n: pending.length })}</div>{/if}
</section>

<style>
  .logs {
    display: flex;
    flex-direction: column;
    min-height: 0;
    height: 100%;
    border-top: 1px solid var(--border);
    background: var(--bg);
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 8px;
    border-bottom: 1px solid var(--border);
    background: var(--rail);
    flex-wrap: wrap;
  }
  .what {
    font-size: 12px;
  }
  .filter {
    flex: 1;
    min-width: 120px;
    height: 24px;
  }
  select {
    height: 24px;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: 12px;
    color: var(--text-2);
  }
  pre {
    flex: 1;
    min-height: 0;
    margin: 0;
    padding: 6px 10px;
    overflow: auto;
    font-size: 12px;
    line-height: 1.45;
    white-space: pre-wrap;
    word-break: break-all;
    user-select: text;
  }
  .end {
    padding: 4px 10px;
    font-size: 12px;
    color: var(--danger);
    border-top: 1px solid var(--border);
  }
  .dim {
    color: var(--text-2);
  }
</style>
