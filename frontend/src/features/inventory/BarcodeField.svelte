<script lang="ts">
  import { ScanBarcode } from '@lucide/svelte'
  import { onMount } from 'svelte'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import Field, { boxClass } from '$shared/ui/Field.svelte'
  import SearchingSites from './SearchingSites.svelte'
  import TextWithSites from './TextWithSites.svelte'
  import { BarcodeSearch, type Match } from './barcodeSearch.svelte'

  type Props = {
    value: string
    /** The product being edited, which can keep its barcode. */
    productId?: string
    /** Takes the focus when it appears. If it already has a barcode, it is as if it had been scanned. */
    focused?: boolean
    /** Runs when another barcode takes the place of the last one that was searched. */
    onsearch: () => void
    /** Runs when the internet answers. */
    onmatch: (match: Match) => void
    /** Takes the focus to the next field. */
    onleave: () => void
  }

  let { value = $bindable(), productId, focused = false, onsearch, onmatch, onleave }: Props = $props()

  const t = $derived(i18n.t.inventory)

  let input: HTMLInputElement
  const search = new BarcodeSearch()
  let searched = value

  const owner = $derived(search.state.step === 'taken' ? search.state.product : undefined)
  const hrefToOwner = $derived(owner && hrefTo(paths.product, { product: owner.id }))
  const status = $derived.by(() => {
    switch (search.state.step) {
      case 'matched':
        return t.barcodeMatched(search.state.match.nameSource, search.state.match.photoSource)
      case 'failed':
        return t.barcodeFailed(errorText(search.state.error))
      default:
        return undefined
    }
  })

  async function start() {
    if (value !== searched) onsearch()
    searched = value
    if (!value.trim()) return
    const saved = await search.start(value, productId, onmatch)
    if (saved !== undefined) value = searched = saved
  }

  /** A scanner ends with Enter, so it cannot save the form. */
  async function accept() {
    if (hrefToOwner) {
      location.hash = hrefToOwner
      return
    }
    await start()
    // If it is taken, what comes next is another barcode, or opening its product.
    if (owner) input.select()
    else onleave()
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.key !== 'Enter') return
    event.preventDefault()
    if (!event.repeat) void accept()
  }

  onMount(() => {
    if (!focused) return
    input.focus()
    if (value) void accept()
  })
</script>

{#snippet shownStatus()}
  {#if search.state.step === 'searching'}
    <SearchingSites sites={search.state.sites} label={t.barcodeSearching} />
  {:else if status}
    <TextWithSites text={status} />
  {/if}
{/snippet}

<Field
  digit="8"
  label={t.barcode}
  error={owner && t.barcodeTaken(owner.name)}
  status={search.state.step === 'searching' || status ? shownStatus : undefined}
  hint={t.barcodeHint}
>
  {#snippet control(props)}
    <span class="flex gap-2">
      <span class={[boxClass, 'min-w-0 flex-1']}>
        <ScanBarcode size={20} class="shrink-0 text-ink-muted" aria-hidden="true" />
        <input
          {...props}
          bind:this={input}
          type="text"
          autocomplete="off"
          spellcheck="false"
          maxlength={200}
          bind:value
          oninput={() => search.reset()}
          onchange={() => value !== searched && start()}
          {onkeydown}
          class="w-full min-w-0 bg-transparent py-2 outline-none"
        />
      </span>
      {#if hrefToOwner}<Button isDefault label={t.openProduct} href={hrefToOwner} />{/if}
    </span>
  {/snippet}
</Field>
