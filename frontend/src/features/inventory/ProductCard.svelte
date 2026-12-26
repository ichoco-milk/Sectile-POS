<script lang="ts">
  import { ImageOff, X } from '@lucide/svelte'
  import type { Product } from '$contract'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { highlight } from './highlight'

  type Props = {
    product: Product
    /** What was searched to find it, which gets marked in its name. */
    search: string
    /** Where it leads. */
    href?: string
    /** What it does, if it leads nowhere. */
    onopen?: () => void
    selected: boolean
    /** Whether the app is asking to confirm its deletion. */
    deleting?: boolean
    /** Without it, there is no button to delete it. */
    ondelete?: () => void
  }

  let { product, search, href, onopen, selected, deleting = false, ondelete }: Props = $props()

  const t = $derived(i18n.t.inventory)
  const profit = $derived(product.profitCents ?? 0)
  const classes = $derived([
    'flex size-full flex-col overflow-hidden rounded-xl bg-surface shadow-card outline-none',
    deleting ? 'ring-4 ring-danger' : selected ? 'ring-4 ring-focus' : 'hover:ring-2 hover:ring-line',
  ])
</script>

{#snippet content()}
  <span class="flex aspect-square w-full items-center justify-center bg-canvas text-ink-muted">
    {#if product.imageUrl}
      <img src={product.imageUrl} alt="" class="size-full object-cover" draggable="false" />
    {:else}
      <ImageOff size={40} strokeWidth={1.5} aria-hidden="true" />
    {/if}
  </span>
  <span class="flex w-full flex-1 flex-col gap-1 p-3 text-center">
    <span class="line-clamp-2 font-semibold wrap-anywhere" title={product.name}
      >{#each highlight(product.name, search) as { text, matches }, index (index)}{#if matches}<mark
            class="bg-transparent text-blue">{text}</mark
          >{:else}{text}{/if}{/each}</span
    >
    {#if product.priceCents === null}
      <span class="mt-auto text-sm font-semibold text-danger">{t.withoutPrice}</span>
    {:else}
      <span
        class={['mt-auto font-semibold tabular-nums', profit > 0 && 'text-accent', profit < 0 && 'text-danger']}
        title={profit < 0 ? t.lossOf(formatMoney(-profit)) : undefined}
      >
        {formatMoney(product.priceCents)}
      </span>
    {/if}
  </span>
  <span
    class={[
      'absolute top-2 left-2 rounded-md bg-surface px-2 py-0.5 text-sm font-bold tabular-nums shadow-card',
      product.quantity <= 0 && 'text-danger',
    ]}
  >
    <span aria-hidden="true">x{product.quantity.toLocaleString(i18n.language)}</span>
    <span class="sr-only">{t.units(product.quantity)}</span>
  </span>
{/snippet}

<div class="group relative h-full">
  {#if href}
    <a {href} draggable="false" aria-current={selected} class={classes}>{@render content()}</a>
  {:else}
    <button type="button" onclick={onopen} aria-current={selected} class={classes}>{@render content()}</button>
  {/if}
  <!-- For the mouse, so it is out of the way of the keyboard, which has its own key.
       Touch screens cannot hover, so there it is always visible. -->
  {#if ondelete}
    <button
      type="button"
      tabindex="-1"
      class="absolute top-2 right-2 rounded border border-line bg-surface p-2 text-danger opacity-0 group-hover:opacity-100 hover:border-danger pointer-coarse:opacity-100"
      aria-label={i18n.t.common.deleteItem(product.name)}
      onclick={ondelete}
    >
      <X size={20} strokeWidth={2.5} aria-hidden="true" />
    </button>
  {/if}
</div>
