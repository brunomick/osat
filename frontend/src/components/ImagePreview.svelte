<script lang="ts">
  import { focusTrap } from '../lib/focustrap'
  import { t } from '../lib/i18n'
  import { createEventDispatcher, onDestroy, onMount } from 'svelte'
  import { api, errorText, type FileEntry } from '../lib/api'
  import { humanSize } from '../lib/images'
  import { holdOverlay } from '../lib/overlay'

  onDestroy(holdOverlay())

  // Vista previa de una imagen del servidor (doble clic en un .png, .jpg, .svg…). La imagen llega como dirección
  // data: (ver internal/remote/image.go) y se muestra en un <img>, así un SVG no corre scripts.

  export let sessionId: string
  export let entry: FileEntry

  const dispatch = createEventDispatcher<{ close: void; download: void }>()

  let src = ''
  let error = ''
  let size = ''

  onMount(async () => {
    try {
      src = await api.sftpReadImage(sessionId, entry.path)
    } catch (e) {
      error = errorText(e)
    }
  })

  function loaded(e: Event) {
    const img = e.currentTarget as HTMLImageElement
    if (img.naturalWidth) size = `${img.naturalWidth} × ${img.naturalHeight}`
  }
</script>

<div class="backdrop" role="presentation" on:mousedown|self={() => dispatch('close')} on:keydown={(e) => e.key === 'Escape' && dispatch('close')}>
  <div class="modal" role="dialog" aria-modal="true" use:focusTrap aria-labelledby="img-preview-title">
    <header>
      <h2 id="img-preview-title" class="mono" title={entry.path}>{entry.name}</h2>
      <span class="dim">{humanSize(entry.size)}{size ? ' · ' + size : ''}</span>
    </header>
    <div class="view">
      {#if error}
        <p class="err">{error}</p>
      {:else if src}
        <img {src} alt={entry.name} on:load={loaded} />
      {:else}
        <p class="dim">…</p>
      {/if}
    </div>
    <footer>
      <span class="spacer" />
      <button type="button" on:click={() => dispatch('download')}>{$t('sftp.download')}</button>
      <button class="primary" type="button" on:click={() => dispatch('close')}>{$t('common.close')}</button>
    </footer>
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    display: grid;
    place-items: center;
    z-index: 400;
  }
  .modal {
    width: min(900px, 94vw);
    max-height: 92vh;
    background: var(--bg-2);
    border: 1px solid var(--border);
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  header {
    display: flex;
    align-items: baseline;
    gap: 10px;
    min-width: 0;
  }
  h2 {
    margin: 0;
    font-size: 14px;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .view {
    flex: 1;
    min-height: 120px;
    display: grid;
    place-items: center;
    overflow: auto;
    /* Damero para ver la transparencia. */
    background-color: var(--bg);
    background-image: linear-gradient(45deg, var(--bg-2) 25%, transparent 25%),
      linear-gradient(-45deg, var(--bg-2) 25%, transparent 25%), linear-gradient(45deg, transparent 75%, var(--bg-2) 75%),
      linear-gradient(-45deg, transparent 75%, var(--bg-2) 75%);
    background-size: 16px 16px;
    background-position: 0 0, 0 8px, 8px -8px, -8px 0;
  }
  img {
    max-width: 100%;
    max-height: 70vh;
    object-fit: contain;
  }
  .dim {
    color: var(--text-3);
    font-size: 12px;
    flex-shrink: 0;
  }
  .err {
    color: var(--danger);
    margin: 0;
    padding: 16px;
  }
  footer {
    display: flex;
    gap: 8px;
  }
  .spacer {
    flex: 1;
  }
</style>
