<script lang="ts">
  import { Minus, Plus, X } from '@lucide/svelte'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { actionKeys, directionOf } from '$shared/keyboard/actions'
  import { register } from '$shared/keyboard/shortcuts'
  import { cart } from './cart.svelte'

  const t = $derived(i18n.t.sales)

  /** Changes how many units there are of the selected item. */
  export const step = (units: 1 | -1) => add(cart.selectedIndex, units)

  function add(index: number, units: 1 | -1) {
    const item = cart.items.at(index)
    if (!item) return
    cart.select(index)
    cart.setQuantity(index, item.quantity + units)
  }

  const moveSelection = (list: HTMLElement) =>
    register({
      element: list,
      keys: actionKeys.moveInList,
      label: i18n.t.keyboard.move,
      repeats: true,
      run: (key) => cart.select(cart.selectedIndex + (directionOf(key) === 'ArrowDown' ? 1 : -1)),
    })

  const oneMore = (list: HTMLElement) =>
    register({ element: list, keys: actionKeys.add, label: t.oneMore, repeats: true, run: () => step(1) })

  const oneLess = (list: HTMLElement) =>
    register({ element: list, keys: actionKeys.remove, label: t.oneLess, repeats: true, run: () => step(-1) })

  // The one that changes may be out of sight.
  const keepInView = (item: HTMLElement) => item.scrollIntoView({ block: 'nearest' })
</script>

{#snippet button(label: string, Icon: typeof Plus, onclick: () => void)}
  <button
    type="button"
    tabindex="-1"
    aria-label={label}
    {onclick}
    class="rounded-md border border-line p-2 hover:border-ink"
  >
    <Icon size={18} aria-hidden="true" />
  </button>
{/snippet}

<!-- Its buttons are for the mouse. The keyboard has its own keys, so that the focus is always where
     the next product is written. -->
<ul
  aria-label={t.items}
  class="divide-y divide-line"
  {@attach moveSelection}
  {@attach oneMore}
  {@attach oneLess}
>
  {#each cart.items as item, index (index)}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
    <li
      aria-current={index === cart.selectedIndex}
      onclick={() => cart.select(index)}
      class="flex items-center gap-3 border-l-4 border-l-transparent px-3 py-2 aria-current:border-l-accent aria-current:bg-selected"
      {@attach index === cart.selectedIndex && keepInView}
    >
      <span class="flex items-center gap-1">
        {@render button(t.oneLessOf(item.name), Minus, () => add(index, -1))}
        <span class="min-w-10 text-center text-lg font-bold tabular-nums">{item.quantity.toLocaleString(i18n.language)}</span>
        {@render button(t.oneMoreOf(item.name), Plus, () => add(index, 1))}
      </span>
      <span class="min-w-0 flex-1">
        <span class="line-clamp-2 font-semibold wrap-anywhere">{item.name}</span>
        {#if item.unlisted}<span class="block text-sm font-semibold text-warning">{t.unlisted.mark}</span>{/if}
        {#if item.previousCents !== undefined}
          <span class="block text-sm font-semibold text-warning">{t.previousPrice(formatMoney(item.previousCents))}</span>
        {/if}
        {#if item.quantity > 1}
          <span class="block text-sm text-ink-muted tabular-nums">{t.each(formatMoney(item.priceCents))}</span>
        {/if}
      </span>
      <span class="shrink-0 text-lg font-semibold tabular-nums">{formatMoney(item.quantity * item.priceCents)}</span>
      {@render button(t.removeItem(item.name), X, () => cart.setQuantity(index, 0))}
    </li>
  {/each}
</ul>
