<script lang="ts">
  import { flip } from 'svelte/animate'
  import { prefersReducedMotion } from 'svelte/motion'
  import { scale } from 'svelte/transition'
  import SiteIcon from './SiteIcon.svelte'

  type Props = {
    /** Those that did not answer yet. Each one leaves when it does. */
    sites: string[]
    /** What it is doing, with the name of the site that it waits for first, if any. */
    label: (site: string | undefined) => string
  }

  let { sites, label }: Props = $props()

  /** The others are only counted. */
  const MAX_SHOWN = 3
  const STEP_MS = 150

  const shown = $derived(sites.slice(0, MAX_SHOWN))
  const duration = $derived(prefersReducedMotion.current ? 0 : 150)
</script>

<span class="inline-flex min-h-7 items-center gap-2">
  <span class="flex items-center" aria-hidden="true">
    {#each shown as site, index (site)}
      <span class="-ml-1.5 first:ml-0" animate:flip={{ duration }} in:scale={{ duration }} out:scale={{ duration }}>
        <span class="flex animate-hop motion-reduce:animate-none" style:animation-delay="{index * STEP_MS}ms" data-site={site}>
          <SiteIcon {site} />
        </span>
      </span>
    {/each}
    {#if sites.length > shown.length}
      <span class="ml-1 text-sm font-semibold tabular-nums" data-more>+{sites.length - shown.length}</span>
    {/if}
  </span>
  <span>{label(sites[0])}</span>
</span>
