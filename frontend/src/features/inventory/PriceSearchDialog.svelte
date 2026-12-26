<script lang="ts">
  import { ExternalLink, Search } from '@lucide/svelte'
  import { openPage } from '$shared/appWindow'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import { formatMoney } from '$shared/money'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { getOffers } from './api'
  import { looksLikeBarcode } from './barcodeSearch.svelte'
  import { groupOffers, type StoreOffer } from './prices'
  import SearchingSites from './SearchingSites.svelte'
  import SiteIcon from './SiteIcon.svelte'
  import { STORES_BY_BARCODE, STORES_BY_NAME } from './sites'

  type Props = {
    barcode: string
    name: string
    /** What the shop pays, if it is known. */
    costCents: number | null | undefined
    /** At what price the shop sells it now, if it has one. */
    priceCents: number | undefined
    onuse: (priceCents: number) => void
  }

  let { barcode, name, costCents, priceCents, onuse }: Props = $props()

  const t = $derived(i18n.t.inventory.onlinePrices)
  const formId = $props.id()

  let dialog: Dialog
  let field: TextField
  let text = $state('')
  /** What the results are of. Empty until something is searched. */
  let searched = $state('')
  let pending = $state.raw<string[]>([])
  let offers = $state.raw<StoreOffer[]>([])
  let failed = $state.raw<string[]>([])
  let error = $state.raw<unknown>()
  let last = 0

  const stores = $derived(looksLikeBarcode(searched) ? STORES_BY_BARCODE : STORES_BY_NAME)
  // In the order of the stores, whichever answers first.
  const products = $derived(groupOffers(stores.flatMap((store) => offers.filter((offer) => offer.store === store))))
  const isDone = $derived(searched !== '' && pending.length === 0)
  const canUseName = $derived(looksLikeBarcode(searched) && name.trim() !== '')

  export function open() {
    text = looksLikeBarcode(barcode.trim()) ? barcode.trim() : name.trim()
    clear()
    dialog.open()
    field.focus()
    search()
  }

  function clear() {
    last++
    searched = ''
    pending = failed = []
    offers = []
    error = undefined
  }

  function search() {
    clear()
    searched = text.trim()
    if (!searched) return
    const search = last
    pending = stores
    for (const store of stores) void ask(store, search)
  }

  async function ask(store: string, search: number) {
    const query = looksLikeBarcode(searched) ? { barcode: searched } : { text: searched }
    try {
      const found = await getOffers(store, query)
      if (search === last) offers = [...offers, ...found.map((offer) => ({ ...offer, store }))]
    } catch (cause) {
      if (search === last) [failed, error] = [[...failed, store], cause]
    } finally {
      if (search === last) pending = pending.filter((other) => other !== store)
    }
  }

  function submit(event: SubmitEvent) {
    event.preventDefault()
    search()
  }

  function searchByName() {
    text = name.trim()
    search()
    field.focus()
  }

  function use(cents: number) {
    dialog.close()
    onuse(cents)
  }
</script>

<Dialog bind:this={dialog} title={t.title} onclose={clear}>
  <form id={formId} onsubmit={submit} class="flex flex-col gap-3" {@attach moveInForm(i18n.t.keyboard.move)}>
    <TextField bind:this={field} label={t.what} Icon={Search} bind:value={text} maxlength={200} />
    {#if priceCents !== undefined}<p class="text-ink-muted">{t.yours(formatMoney(priceCents))}</p>{/if}
    <div role="status" class="text-ink-muted">
      {#if pending.length > 0}
        <SearchingSites sites={pending} label={t.searching} />
      {:else if isDone && failed.length === stores.length}
        <p class="font-semibold text-danger">{errorText(error)}</p>
      {:else if isDone && products.length === 0}
        <p>{t.none}</p>
      {/if}
      {#if isDone && failed.length > 0 && failed.length < stores.length}<p>{t.failed(failed.join(', '))}</p>{/if}
    </div>
    {#if isDone && products.length === 0 && canUseName}
      <div><Button label={t.byName} onclick={searchByName} /></div>
    {/if}
    {#if products.length > 0}
      <ul class="-mx-2 flex max-h-[max(11rem,calc(100vh-23rem))] flex-col gap-3 overflow-y-auto p-2">
        {#each products as product (product.barcode)}
          <li class="flex flex-col gap-2 rounded-lg border border-line p-3">
            <h3 class="font-semibold wrap-anywhere">{product.name}</h3>
            <ul class="flex flex-col gap-1">
              {#each product.offers as offer (offer.store)}
                <li class="flex items-center gap-2">
                  <SiteIcon site={offer.store} />
                  <span class="min-w-0 flex-1">
                    {offer.chainCount > 0 ? t.median(offer.store, offer.chainCount) : offer.store}
                  </span>
                  <span class="tabular-nums">{formatMoney(offer.priceCents)}</span>
                  {#if offer.url}
                    <button
                      type="button"
                      aria-label={t.open(offer.store)}
                      title={t.open(offer.store)}
                      class="rounded p-1 text-ink-muted hover:text-ink focus-visible:focus-ring"
                      onclick={() => openPage(offer.url)}
                    >
                      <ExternalLink size={16} aria-hidden="true" />
                    </button>
                  {:else}
                    <span class="w-6"></span>
                  {/if}
                </li>
              {/each}
            </ul>
            <!-- The one of a store that is missing may change it. -->
            {#if isDone}
              <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-2">
                <p>
                  {t.suggested}: <strong class="tabular-nums">{formatMoney(product.suggestedCents)}</strong>
                  {#if costCents != null && product.suggestedCents <= costCents}
                    <span class="block text-sm font-semibold text-danger">{t.belowCost}</span>
                  {/if}
                </p>
                <Button label={t.use(formatMoney(product.suggestedCents))} onclick={() => use(product.suggestedCents)} />
              </div>
            {/if}
          </li>
        {/each}
      </ul>
      <p class="text-sm text-ink-muted">{t.explanation}</p>
    {/if}
  </form>
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.keyboard.close} onclick={() => dialog.close()} />
    <Button primary submits={formId} label={t.search} />
  {/snippet}
</Dialog>
