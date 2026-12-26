<script lang="ts">
  import { Plus, Trash2 } from '@lucide/svelte'
  import { tick } from 'svelte'
  import type { Variable } from '$contract'
  import { onArrival } from '$features/devices'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { focusSelected, moveFocus } from '$shared/keyboard/arrows'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { deleteVariable, getVariables } from './api'
  import VariableDialog from './VariableDialog.svelte'

  const t = $derived(i18n.t.variables)

  let variables = $state.raw<Variable[]>()
  let error = $state.raw<unknown>()

  // By position, so that deleting a variable selects the one that takes its place.
  let selectedIndex = $state(0)
  const selected = $derived(variables?.at(selectedIndex) ?? variables?.at(-1))

  const deleteWarning = $derived.by(() => {
    if (!selected?.productCount) return i18n.t.common.cannotUndo
    const kept = t.deleteKeepsPrices(selected.productCount)
    return selected.isTax ? `${kept} ${t.deleteTax}` : kept
  })

  let list: HTMLElement
  let variableDialog: VariableDialog
  let deleteDialog: ConfirmDialog
  let deleting = $state(false)

  /** Reads the list again, and selects a variable if it is given. */
  async function load(id?: string) {
    try {
      variables = await getVariables()
      error = undefined
    } catch (cause) {
      error = cause
      return
    }
    if (id !== undefined) selectedIndex = Math.max(0, variables.findIndex((variable) => variable.id === id))
    await tick()
    focusSelected(list)
  }
  void load()

  // The question is about the selected one, so it cannot change meanwhile.
  onArrival(() => {
    if (!deleting) void load(selected?.id)
  })

  function askToDelete() {
    deleting = true
    deleteDialog.open()
  }
</script>

<Screen hasOwnScroll title={t.title} backHref={hrefTo(paths.home)}>
  {#snippet actions()}
    <Button iconOnly="right" Icon={Plus} action="add" label={t.add} onclick={() => variableDialog.open()} />
    <Button
      iconOnly="right"
      Icon={Trash2}
      danger
      action="remove"
      label={i18n.t.common.delete}
      disabled={!selected}
      onclick={askToDelete}
    />
  {/snippet}

  <main bind:this={list} class="min-h-0 flex-1 overflow-y-auto">
    {#if error}
      <ErrorMessage {error} onretry={() => load()} />
    {:else if !variables}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:else if variables.length === 0}
      <p class="text-ink-muted">{t.empty}</p>
    {:else}
      <ul class="flex flex-col gap-3 p-1" {@attach moveFocus('move', i18n.t.keyboard.move)}>
        {#each variables as variable, index (variable.id)}
          <li>
            <button
              type="button"
              aria-current={variable === selected}
              onfocus={() => (selectedIndex = index)}
              onclick={() => variableDialog.open(variable)}
              class={[
                'flex w-full items-center gap-4 rounded-xl bg-surface px-4 py-3 text-left shadow-card outline-none',
                variable !== selected
                  ? 'hover:ring-2 hover:ring-line'
                  : deleting
                    ? 'ring-4 ring-danger'
                    : 'ring-4 ring-focus',
              ]}
            >
              <span class="min-w-0 flex-1 wrap-anywhere">
                <span class="text-lg font-semibold">{variable.name}</span>
                <span class="text-ink-muted"> = {variable.formula}</span>
              </span>
              <span class="text-ink-muted">{t.productCount(variable.productCount)}</span>
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </main>
</Screen>

<VariableDialog bind:this={variableDialog} variables={variables ?? []} onsaved={load} />

<ConfirmDialog
  bind:this={deleteDialog}
  question={selected ? i18n.t.common.deleteQuestion(selected.name) : ''}
  warning={deleteWarning}
  confirmLabel={i18n.t.common.delete}
  action={async () => {
    if (selected) await deleteVariable(selected.id)
  }}
  onsuccess={load}
  onclose={() => (deleting = false)}
/>
