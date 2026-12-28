<script lang="ts">
  import { ScanBarcode } from '@lucide/svelte'
  import type { Product } from '$contract'
  import { getProducts, highlight, looksLikeBarcode } from '$features/inventory'
  import { formatMoney } from '$shared/money'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { actionKeys } from '$shared/keyboard/actions'
  import { isBackKey } from '$shared/keyboard/keys'
  import { SCANNER_GAP_MS } from '$shared/keyboard/scanner'
  import { focusField, register } from '$shared/keyboard/shortcuts'
  import { boxClass } from '$shared/ui/Field.svelte'
  import KeyBadge from '$shared/ui/KeyBadge.svelte'
  import { readWritten } from './written'

  type Props = {
    onchoose: (product: Product, quantity: number) => void
    /** Runs with a barcode that was written by hand. */
    onbarcode: (barcode: string, quantity: number) => void
    /** Runs with a name that no product has, to sell it anyway. */
    onunlisted: (name: string, quantity: number) => void
    /** Runs with a quantity without a product, as in `3*`. */
    onquantity: (quantity: number) => void
    /** Runs with + and - while nothing is written. */
    onstep: (units: 1 | -1) => void
    /** Runs with Enter while nothing is written. */
    onaccept: () => void
  }

  let { onchoose, onbarcode, onunlisted, onquantity, onstep, onaccept }: Props = $props()

  /** A scan writes faster than this, and does not need the list. */
  const SEARCH_DELAY_MS = 100

  const t = $derived(i18n.t.sales)
  const id = $props.id()
  const listId = `${id}-list`
  const optionId = (index: number) => `${id}-option-${index}`

  let input: HTMLInputElement
  let focused = $state(false)
  let text = $state('')
  const written = $derived(readWritten(text))

  // While the next ones arrive, those of the text before stay.
  let found = $state.raw<{ search: string; products: Product[] }>()
  let error = $state.raw<unknown>()
  let active = $state(0)
  const products = $derived(found?.products ?? [])
  /** What the list offers to sell without being in the inventory, as nothing was found. */
  const unlisted = $derived(
    found && !error && products.length === 0 && !looksLikeBarcode(found.search) ? found.search : undefined,
  )
  const showsList = $derived(focused && written.search !== '' && (found !== undefined || error !== undefined))

  $effect(() => {
    const { search } = written
    if (!search) {
      found = undefined
      error = undefined
      return
    }
    const timer = window.setTimeout(() => void find(search), SEARCH_DELAY_MS)
    return () => window.clearTimeout(timer)
  })

  async function find(search: string) {
    try {
      const page = await getProducts(1, search)
      if (search !== written.search) return
      // The one with that very code goes first, because the names of others may have it too.
      const isOwner = ({ barcode }: Product) => Number(barcode === search)
      found = { search, products: page.products.toSorted((a, b) => isOwner(b) - isOwner(a)) }
      error = undefined
      active = 0
    } catch (cause) {
      if (search === written.search) error = cause
    }
  }

  function choose(product: Product) {
    const { quantity = 1 } = written
    text = ''
    onchoose(product, quantity)
  }

  let accepting = false

  async function accept() {
    // Otherwise a second Enter would add it twice, or charge.
    if (accepting) return
    const { quantity, search } = written
    if (!search) {
      text = ''
      return quantity === undefined ? onaccept() : onquantity(quantity)
    }
    if (looksLikeBarcode(search)) {
      text = ''
      return onbarcode(search, quantity ?? 1)
    }
    accepting = true
    try {
      if (found?.search !== search) await find(search)
    } finally {
      accepting = false
    }
    const product = found?.search === written.search ? products.at(active) : undefined
    if (product) choose(product)
    else if (unlisted === written.search) onunlisted(unlisted, quantity ?? 1)
  }

  let step: number | undefined
  let writtenAt = -Infinity

  /** The / of the link of a QR comes as soon as the rest of it. */
  function isScanning({ timeStamp }: KeyboardEvent) {
    return timeStamp - writtenAt < SCANNER_GAP_MS
  }

  function onkeydown(event: KeyboardEvent) {
    // What comes this soon after a + or a - is the rest of a scan.
    window.clearTimeout(step)
    if (event.key === 'Enter') {
      if (!event.repeat) void accept()
    } else if (text === '' && (event.key === '+' || event.key === '-')) {
      const units = event.key === '+' ? 1 : -1
      if (event.repeat) onstep(units)
      else step = window.setTimeout(onstep, SCANNER_GAP_MS, units)
    } else if (showsList && products.length > 0 && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
      active = (active + (event.key === 'ArrowDown' ? 1 : -1) + products.length) % products.length
    } else if (text !== '' && isBackKey(event) && !isScanning(event)) {
      text = ''
    } else {
      writtenAt = event.timeStamp
      return
    }
    // Otherwise the same key would also act on the screen.
    event.preventDefault()
  }

  export function focus() {
    // What is being written stays as it is.
    if (!focused) focusField(input)
  }

  /** Returns the quantity that waits for a scan, as in `3*`, and takes it out of the field. */
  export function takeQuantity(): number | undefined {
    const { quantity, search } = written
    if (quantity === undefined || search) return undefined
    text = ''
    return quantity
  }

  /** Returns what is written, which stays there. */
  export const read = () => written

  export function clear() {
    text = ''
  }

  const shortcut = (element: HTMLElement) =>
    register({ element, keys: actionKeys.search, label: t.product, repeats: false, run: focus })

  const focusFirst = (element: HTMLElement) => element.focus()

  const keepInView = (option: HTMLElement) => option.scrollIntoView({ block: 'nearest' })
</script>

<div class="relative">
  <label class={[boxClass, 'text-lg shadow-card']}>
    <ScanBarcode size={24} class="shrink-0 text-ink-muted" aria-hidden="true" />
    <input
      bind:this={input}
      type="text"
      role="combobox"
      aria-label={t.product}
      placeholder={t.productPlaceholder}
      autocomplete="off"
      spellcheck="false"
      maxlength={200}
      aria-autocomplete="list"
      aria-expanded={showsList}
      aria-controls={listId}
      aria-activedescendant={showsList && (products.length > 0 || unlisted) ? optionId(active) : undefined}
      data-leaves-quick={text === '' || undefined}
      bind:value={text}
      onfocus={() => (focused = true)}
      onblur={() => (focused = false)}
      {onkeydown}
      class="w-full min-w-0 bg-transparent py-3 outline-none"
      {@attach shortcut}
      {@attach focusFirst}
    />
    <KeyBadge keys={actionKeys.search} />
  </label>
  <div
    hidden={!showsList}
    class="absolute inset-x-0 top-full z-10 mt-1 max-h-72 overflow-y-auto rounded-md border border-line bg-raised py-1 shadow-lg"
  >
    {#if error}
      <p role="alert" class="px-3 py-2 font-semibold text-danger">{errorText(error)}</p>
    {:else if products.length === 0}
      <p role="status" class="px-3 py-2 text-ink-muted">{i18n.t.inventory.noMatches(found?.search ?? '')}</p>
    {/if}
    <ul id={listId} role="listbox" aria-label={i18n.t.inventory.title}>
      {#each products as product, index (product.id)}
        <!-- The focus stays in the text box, which handles the keys. -->
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <li
          id={optionId(index)}
          role="option"
          aria-selected={index === active}
          class="group/option flex cursor-pointer items-baseline gap-4 px-3 py-2 hover:bg-canvas aria-selected:bg-primary aria-selected:text-on-primary"
          onmousedown={(event) => event.preventDefault()}
          onclick={() => choose(product)}
          {@attach index === active && showsList && keepInView}
        >
          <span class="min-w-0 flex-1 truncate font-semibold"
            >{#each highlight(product.name, found?.search ?? '') as { text, matches }, part (part)}{#if matches}<mark
                  class="bg-transparent text-blue group-aria-selected/option:text-on-primary group-aria-selected/option:underline"
                  >{text}</mark
                >{:else}{text}{/if}{/each}</span
          >
          <span class="shrink-0 text-sm opacity-80">{t.stock(product.quantity.toLocaleString(i18n.language))}</span>
          <span class="min-w-20 shrink-0 text-right font-semibold tabular-nums">
            {product.priceCents ? formatMoney(product.priceCents) : i18n.t.inventory.withoutPrice}
          </span>
        </li>
      {:else}
        {#if unlisted}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li
            id={optionId(0)}
            role="option"
            aria-selected="true"
            class="cursor-pointer bg-primary px-3 py-2 font-semibold wrap-anywhere text-on-primary"
            onmousedown={(event) => event.preventDefault()}
            onclick={() => onunlisted(unlisted, written.quantity ?? 1)}
          >
            {t.unlisted.offer(unlisted)}
          </li>
        {/if}
      {/each}
    </ul>
  </div>
</div>
