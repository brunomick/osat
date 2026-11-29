<script lang="ts">
  import { focusTrap } from '../lib/focustrap'
  import { t, tr } from '../lib/i18n'
  import { createEventDispatcher, onDestroy, onMount } from 'svelte'
  import { api, errorText, type FileEntry } from '../lib/api'
  import { holdOverlay } from '../lib/overlay'
  import { bit, fromOctal, parseMode, toOctal } from '../lib/perms'
  import { toast } from '../lib/stores'
  import { askRoot, isPermissionError, withSudoPassword } from '../lib/sudo'

  onDestroy(holdOverlay())

  // Permisos, dueño y grupo de un archivo o carpeta del servidor: casillas de leer/escribir/ejecutar para dueño,
  // grupo y otros, el número en octal (se escriben uno u otro y se siguen) y el dueño y el grupo. Si el servidor
  // no deja cambiar algo (casi siempre el dueño), ofrece hacerlo como root con sudo.

  export let sessionId: string
  export let entry: FileEntry

  const dispatch = createEventDispatcher<{ close: void; done: void }>()

  const initialMode = parseMode(entry.mode)
  let mode = initialMode
  let octal = toOctal(mode)
  let owner = ''
  let group = ''
  let initialOwner = ''
  let initialGroup = ''
  let loading = true
  let saving = false

  const whos = [
    { who: 0, key: 'sftp.permOwner' },
    { who: 1, key: 'sftp.permGroup' },
    { who: 2, key: 'sftp.permOthers' },
  ]
  const whats = [
    { what: 4 as const, key: 'sftp.permRead' },
    { what: 2 as const, key: 'sftp.permWrite' },
    { what: 1 as const, key: 'sftp.permExec' },
  ]
  const specials = [
    { mask: 0o4000, key: 'sftp.permSetuid' },
    { mask: 0o2000, key: 'sftp.permSetgid' },
    { mask: 0o1000, key: 'sftp.permSticky' },
  ]

  function toggle(mask: number, on: boolean) {
    mode = on ? mode | mask : mode & ~mask
    octal = toOctal(mode)
  }

  function typedOctal() {
    const v = fromOctal(octal)
    if (v !== null) mode = v
  }

  $: octalOk = fromOctal(octal) !== null

  onMount(async () => {
    try {
      const o = await api.sftpOwnership(sessionId, entry.path)
      owner = initialOwner = o.user || String(o.uid)
      group = initialGroup = o.group || String(o.gid)
    } catch (e) {
      toast(errorText(e), 'error')
    } finally {
      loading = false
    }
  })

  /** Corre op y, si el servidor no lo permite, ofrece hacerlo como root. false = se canceló. */
  async function withRoot(op: () => Promise<void>, asRoot: (password: string) => Promise<void>): Promise<boolean> {
    try {
      await op()
      return true
    } catch (e) {
      if (!isPermissionError(e)) throw e
      if (!(await askRoot('save'))) return false
      await withSudoPassword(asRoot)
      return true
    }
  }

  async function apply() {
    const v = fromOctal(octal)
    if (v === null) return toast(tr('sftp.badMode'), 'error')
    saving = true
    try {
      if (v !== initialMode) {
        const ok = await withRoot(
          () => api.sftpChmod(sessionId, entry.path, v),
          (pw) => api.sftpSudoChmod(sessionId, entry.path, v, pw),
        )
        if (!ok) return
      }
      const o = owner.trim() === initialOwner ? '' : owner.trim()
      const g = group.trim() === initialGroup ? '' : group.trim()
      if (o || g) {
        const ok = await withRoot(
          () => api.sftpSetOwner(sessionId, entry.path, o, g),
          (pw) => api.sftpSudoSetOwner(sessionId, entry.path, o, g, pw),
        )
        if (!ok) return
      }
      dispatch('done')
    } catch (e) {
      toast(errorText(e), 'error')
    } finally {
      saving = false
    }
  }
</script>

<div class="backdrop" role="presentation" on:mousedown|self={() => dispatch('close')} on:keydown={(e) => e.key === 'Escape' && dispatch('close')}>
  <div class="modal" role="dialog" aria-modal="true" use:focusTrap aria-labelledby="perm-dialog-title">
    <h2 id="perm-dialog-title">{$t('sftp.permissions')}</h2>
    <p class="name mono" title={entry.path}>{entry.path}</p>
    <form on:submit|preventDefault={apply}>
      <table>
        <thead>
          <tr>
            <th />
            {#each whats as w}<th>{$t(w.key)}</th>{/each}
          </tr>
        </thead>
        <tbody>
          {#each whos as r}
            <tr>
              <th scope="row">{$t(r.key)}</th>
              {#each whats as w}
                <td>
                  <input
                    type="checkbox"
                    aria-label={$t(r.key) + ': ' + $t(w.key)}
                    checked={(mode & bit(r.who, w.what)) !== 0}
                    on:change={(e) => toggle(bit(r.who, w.what), e.currentTarget.checked)}
                  />
                </td>
              {/each}
            </tr>
          {/each}
        </tbody>
      </table>
      <div class="specials">
        {#each specials as s}
          <label class="check">
            <input type="checkbox" checked={(mode & s.mask) !== 0} on:change={(e) => toggle(s.mask, e.currentTarget.checked)} />
            {$t(s.key)}
          </label>
        {/each}
      </div>
      <label>
        {$t('sftp.permOctal')}
        <input class="mono" class:bad={!octalOk} bind:value={octal} on:input={typedOctal} maxlength="4" spellcheck="false" />
      </label>
      <div class="row">
        <label>
          {$t('sftp.permOwnerName')}
          <input class="mono" bind:value={owner} disabled={loading} spellcheck="false" autocomplete="off" />
        </label>
        <label>
          {$t('sftp.permGroupName')}
          <input class="mono" bind:value={group} disabled={loading} spellcheck="false" autocomplete="off" />
        </label>
      </div>
      <span class="dim">{$t('sftp.permHelp')}</span>
      <footer>
        <span class="spacer" />
        <button type="button" on:click={() => dispatch('close')}>{$t('common.cancel')}</button>
        <button class="primary" type="submit" disabled={saving || !octalOk}>{saving ? '…' : $t('sftp.apply')}</button>
      </footer>
    </form>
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
    width: 400px;
    max-width: 94vw;
    max-height: 92vh;
    overflow: auto;
    background: var(--bg-2);
    border: 1px solid var(--border);
    padding: 20px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  h2 {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
  }
  .name {
    margin: 0;
    color: var(--text-3);
    font-size: 12px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  form {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  table {
    border-collapse: collapse;
    font-size: 12px;
  }
  th {
    font-weight: 500;
    color: var(--text-2);
    padding: 4px 8px;
  }
  th[scope='row'] {
    text-align: left;
    padding-left: 0;
  }
  td {
    text-align: center;
    padding: 4px 8px;
  }
  .specials {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
    font-size: 12px;
  }
  .check {
    flex-direction: row;
    align-items: center;
    gap: 6px;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    color: var(--text-2);
    font-size: 12px;
  }
  label input {
    color: var(--text);
    font-size: 13px;
  }
  input.bad {
    border-color: var(--danger);
  }
  .row {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .dim {
    color: var(--text-3);
    font-size: 11px;
  }
  footer {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }
  .spacer {
    flex: 1;
  }
</style>
