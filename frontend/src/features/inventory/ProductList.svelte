<script lang="ts">
  import { tick, untrack, type Snippet } from 'svelte'
  import type { Product } from '$contract'
  import { onArrival } from '$features/devices'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { focusSelected, moveFocus } from '$shared/keyboard/arrows'
  import { hrefTo } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Pagination from '$shared/ui/Pagination.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import SearchField from '$shared/ui/SearchField.svelte'
  import type { ProductPages } from './productPages.svelte'

  type Props = {
    title: string
    /** Its own path. The address keeps the page and the search, and can name a product to select. */
    path: string
    backHref: string
    pages: ProductPages
    /** What it says when no product matches a search, which may be empty. */
    emptyText: (search: string) => string
    /** The buttons of the title bar. */
    actions: Snippet
    card: Snippet<[Product]>
  }

  let { title, path, backHref, pages, emptyText, actions, card }: Props = $props()

  const requestedPage = $derived(Number(route.params.get('page')) || 1)
  const searchText = $derived(route.params.get('search') ?? '')
  // Changes when other products are shown, but not when one of them goes away.
  const shownList = $derived(pages.current && `${pages.current.page} ${pages.current.search}`)

  let list: HTMLElement

  const hrefToPage = (page: number) => hrefTo(path, { page, search: searchText })
  const load = () => pages.load(requestedPage, searchText)

  $effect(() => {
    void load()
  })

  $effect(() => {
    if (shownList !== undefined) untrack(selectInitial)
  })

  /** Selects the product that the address names, as after saving it, or else the first. */
  function selectInitial() {
    const id = route.params.get('product')
    pages.selectedIndex = Math.max(0, pages.current?.products.findIndex((product) => product.id === id) ?? 0)
    list.scrollTop = 0
    // While searching, the user is still writing.
    if (!document.activeElement?.matches('input')) void focusSelectedProduct()
  }

  /** It replaces the address, so that going back does not undo each letter. */
  const searchFor = (text: string) => location.replace(hrefTo(path, { search: text }))

  async function focusSelectedProduct() {
    await tick()
    focusSelected(list)
  }

  onArrival(async () => {
    const hadFocus = list.contains(document.activeElement)
    await load()
    await tick()
    // It may be of a product that is no longer here.
    if (hadFocus && !list.contains(document.activeElement)) focusSelected(list)
  })

  /** Reads the products again after one of them, which had the focus, went away. */
  export async function refresh() {
    await load()
    await focusSelectedProduct()
  }
</script>

<Screen hasOwnScroll {title} {backHref} {actions}>
  {#snippet search()}
    <SearchField
      label={i18n.t.inventory.search}
      value={searchText}
      onsearch={searchFor}
      onleave={focusSelectedProduct}
    />
  {/snippet}

  <main bind:this={list} tabindex="-1" class="min-h-0 flex-1 overflow-y-auto outline-none">
    {#if pages.error}
      <ErrorMessage error={pages.error} onretry={load} />
    {:else if !pages.current}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:else if pages.current.products.length === 0}
      <p class="text-ink-muted">{emptyText(pages.current.search)}</p>
    {:else}
      <ul
        class="grid grid-cols-[repeat(auto-fill,minmax(9rem,1fr))] gap-4 p-1"
        {@attach moveFocus('move', i18n.t.keyboard.move)}
      >
        {#each pages.current.products as product, index (product.id)}
          <li onfocusin={() => (pages.selectedIndex = index)}>{@render card(product)}</li>
        {/each}
      </ul>
    {/if}
  </main>

  {#if pages.current}
    <Pagination page={pages.current.page} pageCount={pages.current.pageCount} {hrefToPage} />
  {/if}
</Screen>
