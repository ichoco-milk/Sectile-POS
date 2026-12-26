<script lang="ts">
  import { iconOf } from './sites'

  let { site }: { site: string } = $props()

  const icon = $derived(iconOf(site))
</script>

<!-- Its name is always beside it. -->
<span
  class="inline-flex size-6 shrink-0 items-center justify-center overflow-hidden rounded-full border border-line bg-paper align-middle"
  aria-hidden="true"
>
  {#if icon}
    <img src={icon} alt="" draggable="false" class="size-full object-cover" />
  {:else}
    <span class="text-xs font-bold text-on-paper before:content-[attr(data-letter)]" data-letter={site[0]}></span>
  {/if}
</span>
