<script lang="ts">
  import type { PendingProduct } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'

  type Props = {
    /** What was sold without being in the inventory. There is at least one when it opens. */
    pending: PendingProduct[]
    /** The form of a product that is none of them. */
    addHref: string
  }

  let { pending, addHref }: Props = $props()

  /** The rest is only counted. */
  const SHOWN = 4

  const t = $derived(i18n.t.inventory)

  let dialog: Dialog

  export const open = () => dialog.open()
</script>

<Dialog bind:this={dialog} title={t.add}>
  <p class="text-ink-muted">{t.pending.question(pending.length)}</p>
  <ul class="mt-3 divide-y divide-line rounded-md border border-line px-3">
    {#each pending.slice(0, SHOWN) as { id, name, units } (id)}
      <li class="flex items-baseline gap-4 py-2">
        <span class="min-w-0 flex-1 truncate font-semibold">{name}</span>
        <span class="shrink-0 text-sm text-ink-muted">{t.units(units)}</span>
      </li>
    {/each}
    {#if pending.length > SHOWN}
      <li class="py-2 text-sm text-ink-muted">{t.pending.others(pending.length - SHOWN)}</li>
    {/if}
  </ul>
  <div class="mt-4 flex flex-col gap-2">
    <Button
      primary
      isDefault
      label={t.pending.start(pending.length)}
      href={hrefTo(paths.product, { pending: pending.at(0)?.id ?? '' })}
    />
    <Button action="add" label={t.add} href={addHref} />
  </div>
  {#snippet actions()}
    <Button action="back" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
  {/snippet}
</Dialog>
