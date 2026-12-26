<script lang="ts">
  import SiteIcon from './SiteIcon.svelte'
  import { splitAtSites } from './sites'

  /** A text that names sites. Each one gets its icon. */
  let { text }: { text: string } = $props()
</script>

{#each splitAtSites(text) as part, index (index)}{#if index % 2 === 1}<span class="whitespace-nowrap"
      ><SiteIcon site={part} /> {part}</span
    >{:else}{part}{/if}{/each}
