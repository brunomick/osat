<script lang="ts">
  import { t, tr } from '../lib/i18n'
  import { onMount } from 'svelte'
  import { api, clipboardSet, errorText, type BridgeMode } from '../lib/api'
  import { confirmDialog } from '../lib/dialog'
  import { bridge, loadBridge, toast } from '../lib/stores'

  // Contenido de la sección "Puente MCP" de Configuración.

  let busy = false
  // Qué cliente MCP se está configurando: cambia lo que se muestra para agregarlo.
  let client: 'claude' | 'opencode' | 'codex' = 'claude'

  async function run(job: () => Promise<unknown>) {
    busy = true
    try {
      await job()
    } catch (e) {
      toast(errorText(e), 'error')
    } finally {
      await loadBridge().catch(() => {})
      busy = false
    }
  }

  const toggle = () => run(() => api.bridgeSetEnabled(!$bridge.enabled))

  const setMode = (mode: BridgeMode) => $bridge.mode !== mode && run(() => api.bridgeSetMode(mode))

  // Límite de las transferencias de la IA, en GB: se guarda al salir del campo.
  let maxGB: number | null = null
  $: if (maxGB === null && $bridge.maxTransferGB) maxGB = $bridge.maxTransferGB

  async function saveMax() {
    const gb = Math.min(10000, Math.max(1, Math.round(Number(maxGB) || 0)))
    if (gb !== $bridge.maxTransferGB) await run(() => api.bridgeSetMaxTransfer(gb))
    maxGB = $bridge.maxTransferGB
  }

  async function newToken() {
    const ok = await confirmDialog({
      title: tr('bridge.tokenTitle'),
      message: tr('bridge.tokenMsg'),
      okText: tr('bridge.change'),
    })
    if (ok) run(() => api.bridgeNewToken())
  }

  function copy() {
    clipboardSet($bridge.command)
    toast(tr('bridge.cmdCopied'), 'success')
  }

  function copyOpencode() {
    clipboardSet($bridge.opencodeConfig)
    toast(tr('bridge.ocCopied'), 'success')
  }

  function copyCodex() {
    clipboardSet($bridge.codexConfig)
    toast(tr('bridge.cxCopied'), 'success')
  }

  function copyPermissions() {
    clipboardSet($bridge.permissions)
    toast(tr('bridge.permCopied'), 'success')
  }

  onMount(() => {
    loadBridge().catch(() => {})
  })
</script>

<div class="body">
    <p class="muted">{$t('bridge.intro')}</p>

    <div class="state">
      <span>
        {#if $bridge.enabled}{$t('bridge.onAt')} <span class="mono">127.0.0.1:{$bridge.port}</span>{:else}{$t('bridge.off')}{/if}
      </span>
      <button class:primary={!$bridge.enabled} disabled={busy} on:click={toggle}>
        {$bridge.enabled ? $t('bridge.turnOff') : $t('bridge.turnOn')}
      </button>
    </div>

    {#if $bridge.enabled}
      {#if $bridge.preferredPort && $bridge.port !== $bridge.preferredPort}
        <p class="warn small">
          {$t('bridge.portBusy', { preferred: $bridge.preferredPort, port: $bridge.port })}
        </p>
      {/if}
      <div class="field" role="radiogroup" aria-label={$t('bridge.clientGroup')}>
        <span class="lbl">{$t('bridge.clientLabel')}</span>
        <div class="row">
          <label class="mode" class:on={client === 'claude'}>
            <input type="radio" name="client" checked={client === 'claude'} on:change={() => (client = 'claude')} />
            <span>{$t('bridge.clientClaude')}</span>
          </label>
          <label class="mode" class:on={client === 'opencode'}>
            <input type="radio" name="client" checked={client === 'opencode'} on:change={() => (client = 'opencode')} />
            <span>{$t('bridge.clientOpencode')}</span>
          </label>
          <label class="mode" class:on={client === 'codex'}>
            <input type="radio" name="client" checked={client === 'codex'} on:change={() => (client = 'codex')} />
            <span>{$t('bridge.clientCodex')}</span>
          </label>
        </div>
      </div>
      {#if client === 'claude'}
        <div class="field">
          <span class="lbl">{$t('bridge.addIt')}</span>
          <pre class="cmd mono">{$bridge.command}</pre>
          <div class="row">
            <button on:click={copy}>{$t('bridge.copyCmd')}</button>
            <button class="ghost" disabled={busy} on:click={newToken}>{$t('bridge.changeToken')}</button>
          </div>
        </div>
      {/if}
      <p class="muted small">
        {$t('bridge.afterwards')}
      </p>

      <div class="field" role="radiogroup" aria-label={$t('bridge.modeGroup')}>
        <span class="lbl">{$t('bridge.modeLabel')}</span>
        <label class="mode" class:on={$bridge.mode === 'ask'}>
          <input type="radio" name="mode" checked={$bridge.mode === 'ask'} disabled={busy} on:change={() => setMode('ask')} />
          <span><b>{$t('bridge.modeAskBold')}</b>{$t('bridge.modeAskRest')}</span>
        </label>
        <label class="mode" class:on={$bridge.mode === 'auto'} class:danger={$bridge.mode === 'auto'}>
          <input type="radio" name="mode" checked={$bridge.mode === 'auto'} disabled={busy} on:change={() => setMode('auto')} />
          <span><b>{$t('bridge.modeAutoBold')}</b>{$t('bridge.modeAutoRest')}</span>
        </label>
      </div>
      {#if $bridge.mode === 'auto'}
        <p class="warn small">
          {$t('bridge.autoWarn')}
        </p>
      {/if}

      <div class="field">
        <span class="lbl">{$t('bridge.maxXferLabel')}</span>
        <label class="row gb">
          <input class="mono" type="number" min="1" max="10000" step="1" bind:value={maxGB} disabled={busy} on:change={saveMax} />
          <span>{$t('bridge.gb')}</span>
        </label>
        <p class="muted small">{$t('bridge.maxXferNote')}</p>
      </div>

      {#if client === 'opencode'}
      <div class="field">
        <span class="lbl">{$t('bridge.ocAddIt')}</span>
        <pre class="cmd mono">{$bridge.opencodeConfig}</pre>
        <div class="row">
          <button on:click={copyOpencode}>{$t('bridge.copyOc')}</button>
          <button class="ghost" disabled={busy} on:click={newToken}>{$t('bridge.changeToken')}</button>
        </div>
      </div>
      <p class="muted small">
        {$t('bridge.ocPasteA')} <span class="mono">~/.config/opencode/opencode.json</span> {$t('bridge.ocPasteB')} <span class="mono">{$t('bridge.ocProjectFile')}</span> {$t('bridge.ocPasteC')}
        <b>{$t('bridge.ocPermBold')}</b>{$t('bridge.ocPermRest')}
      </p>
      {:else if client === 'codex'}
      <div class="field">
        <span class="lbl">{$t('bridge.cxAddIt')}</span>
        <pre class="cmd mono">{$bridge.codexConfig}</pre>
        <div class="row">
          <button on:click={copyCodex}>{$t('bridge.copyCx')}</button>
          <button class="ghost" disabled={busy} on:click={newToken}>{$t('bridge.changeToken')}</button>
        </div>
      </div>
      <p class="muted small">
        {$t('bridge.cxPasteA')} <span class="mono">{$t('bridge.cxFile')}</span> {$t('bridge.cxPasteB')}
        <b>{$t('bridge.cxPermBold')}</b>{$t('bridge.cxPermRest')}
      </p>
      {:else}
      <div class="field">
        <span class="lbl">
          {#if $bridge.mode === 'auto'}{$t('bridge.permsAuto')}
          {:else}{$t('bridge.permsAsk')}{/if}
        </span>
        <pre class="cmd mono">{$bridge.permissions}</pre>
        <div class="row"><button on:click={copyPermissions}>{$t('bridge.copyPerms')}</button></div>
      </div>
      <p class="muted small">
        {$t('bridge.pasteA')} <span class="mono">~/.claude/settings.json</span> {$t('bridge.pasteB')} <span class="mono">.claude/settings.json</span> {$t('bridge.pasteC')}
        <b>{$t('bridge.pasteBold')}</b>{$t('bridge.pasteD')}
        {#if $bridge.mode === 'ask'}
          {$t('bridge.askNote')}
        {:else}
          {$t('bridge.autoNote')}
        {/if}
      </p>
      {/if}
    {:else}
      <p class="muted small">{$t('bridge.offNote')}</p>
    {/if}
</div>

<style>
  .body {
    max-width: 760px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  p {
    margin: 0;
    line-height: 1.5;
  }
  .small {
    font-size: 12px;
  }
  .warn {
    padding: 8px 10px;
    border: 1px solid var(--warning);
    color: var(--warning);
  }
  .mode {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 8px 10px;
    border: 1px solid var(--border);
    color: var(--text-2);
    cursor: pointer;
  }
  .mode.on {
    border-color: var(--text-3);
    color: var(--text);
  }
  .mode.danger {
    border-color: var(--warning);
  }
  .state {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 10px 12px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12px;
    color: var(--text-2);
  }
  .cmd {
    margin: 0;
    padding: 10px 12px;
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--text);
    font-size: 12px;
    white-space: pre-wrap;
    word-break: break-all;
    user-select: text;
  }
  .row {
    display: flex;
    gap: 8px;
  }
  .gb {
    align-items: center;
  }
  .gb input {
    width: 90px;
  }
</style>
