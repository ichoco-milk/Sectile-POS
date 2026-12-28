<script lang="ts">
  import type { ViewProps } from './definition'

  let { options }: ViewProps = $props()
</script>

<hr class={['border-current', options.style === 'dashed' && 'border-dashed']} />
