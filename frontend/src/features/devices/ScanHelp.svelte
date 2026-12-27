<script lang="ts">
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { findDevice } from './api'

  type Props = {
    /** Runs once the PC with an IP was found, and is in the list. */
    onfound: () => void
  }

  let { onfound }: Props = $props()

  const t = $derived(i18n.t.devices)
  const formId = $props.id()

  let address = $state('')
  let addressError = $state<string>()
  let finding = false

  async function find(event: SubmitEvent) {
    event.preventDefault()
    if (finding) return
    finding = true
    addressError = undefined
    try {
      await findDevice(address)
      onfound()
    } catch (cause) {
      addressError = errorText(cause)
    } finally {
      finding = false
    }
  }
</script>

<div class="flex max-w-3xl flex-col gap-4">
  <div>
    <h3 class="font-semibold">{t.helpTitle}</h3>
    <p class="text-ink-muted">{t.help}</p>
  </div>
  <form id={formId} onsubmit={find} class="flex items-start gap-3">
    <div class="w-72">
      <TextField label={t.address} bind:value={address} maxlength={30} error={addressError} />
    </div>
    <!-- Beside the text box, below the line of its label. -->
    <div class="mt-7"><Button label={t.find} submits={formId} /></div>
  </form>
</div>
