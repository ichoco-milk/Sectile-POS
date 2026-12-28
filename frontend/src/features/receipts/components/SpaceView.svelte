<script lang="ts">
  import type { ViewProps } from './definition'

  let { options }: ViewProps = $props()

  const heights: Record<string, string> = { small: 'h-[0.5em]', medium: 'h-[1.5em]', large: 'h-[3em]' }
</script>

<div class={heights[options.size]}></div>
