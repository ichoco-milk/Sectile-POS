<script lang="ts">
  import { Keyboard } from '@lucide/svelte'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { screenShortcuts } from '$shared/keyboard/shortcuts'
  import Button from './Button.svelte'
  import Dialog from './Dialog.svelte'
  import KeyBadge from './KeyBadge.svelte'

  const t = $derived(i18n.t.keyboard)

  let dialog: Dialog
  let shortcuts = $state.raw<ReturnType<typeof screenShortcuts>>([])

  function open() {
    shortcuts = screenShortcuts()
    dialog.open()
  }
</script>

<Button iconOnly="right" Icon={Keyboard} action="help" label={t.shortcuts} onclick={open} />

<Dialog bind:this={dialog} title={t.title}>
  <dl class="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-3">
    {#each shortcuts as { keys, label } (keys[0])}
      <dt class="flex justify-end"><KeyBadge {keys} /></dt>
      <dd>{label}</dd>
    {/each}
  </dl>
  {#snippet actions()}
    <Button action="back" label={t.close} onclick={() => dialog.close()} />
  {/snippet}
</Dialog>
