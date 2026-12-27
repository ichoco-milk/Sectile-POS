<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { theme } from '$shared/theme.svelte'
  import dark from './logo-dark.svg'
  import light from './logo-light.svg'
</script>

<img src={theme.current === 'dark' ? dark : light} alt={i18n.t.common.appName} class="aspect-205/156 h-7" draggable="false" />
