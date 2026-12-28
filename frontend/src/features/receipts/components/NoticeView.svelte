<script lang="ts">
  import { alignClasses, sizeClasses, type ViewProps } from './definition'

  let { options }: ViewProps = $props()
</script>

<p class={[sizeClasses[options.size], alignClasses[options.align]]}>{options.text}</p>
