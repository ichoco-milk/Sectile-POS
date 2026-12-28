<script lang="ts">
  import type { Snippet } from 'svelte'

  type Props = {
    /** What it is, for a screen reader. */
    label: string
    /** That of the roll. */
    widthMm: number
    class?: string
    children: Snippet
  }

  let { label, widthMm, class: className, children }: Props = $props()

  // No printer reaches the edges: 72 mm of a paper of 80, and 48 of one of 58.
  const printableMm = $derived(widthMm - (widthMm < 70 ? 10 : 8))
</script>

<!-- The driver of some printers says that the paper is only as wide as what they reach. So on paper there are no margins, and it
     goes in the middle. -->
<article
  aria-label={label}
  style:--paper="{widthMm}mm"
  style:--printable="{printableMm}mm"
  class={[
    'w-(--paper) shrink-0 bg-paper px-[calc((var(--paper)-var(--printable))/2)] py-4 text-on-paper shadow-card wrap-anywhere tabular-nums select-text',
    'print:mx-auto print:w-(--printable) print:max-w-full print:px-0 print:py-2 print:shadow-none',
    className,
  ]}
>
  {@render children()}
</article>
