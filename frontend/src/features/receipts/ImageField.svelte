<script lang="ts">
  import { ImageUp } from '@lucide/svelte'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import { shrinkImage } from './image'

  type Props = {
    label: string
    hasImage: boolean
    /** Gives the data URL of the one that the user chose. */
    onchoose: (url: string) => void
  }

  let { label, hasImage, onchoose }: Props = $props()

  const t = $derived(i18n.t.receipts)

  let input: HTMLInputElement
  let hasFailed = $state(false)

  async function onchange() {
    const file = input.files?.[0]
    if (!file) return
    try {
      onchoose(await shrinkImage(file))
      hasFailed = false
    } catch {
      hasFailed = true
    }
    // So that choosing the same file again is a change.
    input.value = ''
  }
</script>

<div class="flex flex-col items-start gap-2">
  <Button digit="6" Icon={ImageUp} label={hasImage ? t.changeImage : t.chooseImage} onclick={() => input.click()} />
  {#if hasFailed}
    <p role="alert" class="text-sm font-semibold text-danger">{t.imageFailed}</p>
  {:else}
    <p class="text-sm text-ink-muted">{t.imageHint}</p>
  {/if}
  <input
    bind:this={input}
    type="file"
    accept="image/jpeg,image/png,image/webp"
    hidden
    aria-label={label}
    {onchange}
  />
</div>
