<script lang="ts">
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from './Button.svelte'

  let { error, onretry }: { error: unknown; onretry?: () => void } = $props()
</script>

<div class="flex flex-wrap items-center gap-3">
  <p role="alert" class="font-semibold text-danger">{errorText(error)}</p>
  {#if onretry}
    <Button label={i18n.t.common.retry} onclick={onretry} />
  {/if}
</div>
