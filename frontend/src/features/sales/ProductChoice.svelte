<script lang="ts">
  import { ImageOff } from '@lucide/svelte'
  import type { Product } from '$contract'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveFocus } from '$shared/keyboard/arrows'

  type Props = {
    products: Product[]
    onchoose: (product: Product) => void
  }

  let { products, onchoose }: Props = $props()
</script>

<ul class="mt-4 flex flex-col gap-2" {@attach moveFocus('move', i18n.t.keyboard.move)}>
  {#each products as product, index (product.id)}
    <li>
      <button
        type="button"
        onclick={() => onchoose(product)}
        data-default={index === 0 || undefined}
        class="flex w-full items-center gap-4 rounded-xl border border-line p-2 text-left outline-none hover:border-ink focus:ring-4 focus:ring-focus"
      >
        <span class="flex size-16 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-canvas text-ink-muted">
          {#if product.imageUrl}
            <img src={product.imageUrl} alt="" class="size-full object-cover" draggable="false" />
          {:else}
            <ImageOff size={24} strokeWidth={1.5} aria-hidden="true" />
          {/if}
        </span>
        <span class="min-w-0 flex-1 font-semibold wrap-anywhere">{product.name}</span>
        <span class="pr-2 font-semibold tabular-nums">
          {product.priceCents ? formatMoney(product.priceCents) : i18n.t.inventory.withoutPrice}
        </span>
      </button>
    </li>
  {/each}
</ul>
