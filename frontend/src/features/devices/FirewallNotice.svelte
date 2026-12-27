<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import { openFirewall } from './api'

  const t = $derived(i18n.t.devices)

  let error = $state.raw<unknown>()

  async function allow() {
    error = undefined
    try {
      await openFirewall()
    } catch (cause) {
      error = cause
    }
  }
</script>

<div class="flex max-w-3xl flex-col gap-3">
  <div class="flex items-center gap-4">
    <p class="flex-1 font-semibold">{t.firewall}</p>
    <Button label={t.openFirewall} onclick={allow} />
  </div>
  {#if error}<ErrorMessage {error} />{/if}
</div>
