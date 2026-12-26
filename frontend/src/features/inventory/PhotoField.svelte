<script lang="ts">
  import { Camera, ImageOff, ImageUp } from '@lucide/svelte'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import CameraDialog from './CameraDialog.svelte'
  import CropDialog from './CropDialog.svelte'
  import { shrinkPhoto } from './photo'

  /** `src` is the address of the photo: that of the saved one, or the data URL of a new one. */
  let { src = $bindable() }: { src: string | null } = $props()

  const t = $derived(i18n.t.inventory)

  let input: HTMLInputElement
  let camera: CameraDialog
  let cropDialog: CropDialog
  let failed = $state(false)

  async function onchange() {
    const file = input.files?.[0]
    if (!file) return
    try {
      const photo = await createImageBitmap(file)
      failed = false
      // A square one is already as it will be seen.
      if (photo.width === photo.height) src = await shrinkPhoto(file)
      else cropDialog.open(photo)
    } catch {
      failed = true
    }
    // So that choosing the same file again is a change.
    input.value = ''
  }
</script>

<div class="flex flex-col gap-3">
  <!-- As big as its column, while it fits in the window. What it holds is out of the flow,
       or a tall photo would stretch it. -->
  <div class="relative aspect-square w-[min(100%,max(10rem,100dvh-14rem))]">
    <div
      class="absolute inset-0 flex items-center justify-center overflow-hidden rounded-xl bg-surface text-ink-muted shadow-card"
    >
      {#if src}
        <img {src} alt={t.photo} class="size-full object-cover" draggable="false" />
      {:else}
        <ImageOff size={48} strokeWidth={1.5} aria-hidden="true" />
      {/if}
    </div>
    <div class="absolute bottom-3 left-3 flex flex-col gap-2 [&>button]:shadow-card">
      <Button
        iconOnly="left"
        digit="4"
        Icon={ImageUp}
        label={src ? t.changePhoto : t.choosePhoto}
        onclick={() => input.click()}
      />
      <Button iconOnly="left" digit="1" Icon={Camera} label={t.camera} onclick={() => camera.open()} />
    </div>
  </div>
  {#if failed}<p role="alert" class="text-sm font-semibold text-danger">{t.photoFailed}</p>{/if}
  <input
    bind:this={input}
    type="file"
    accept="image/jpeg,image/png,image/webp"
    hidden
    aria-label={t.photo}
    {onchange}
  />
</div>

<CameraDialog
  bind:this={camera}
  onphoto={(photo) => {
    src = photo
    failed = false
  }}
/>

<CropDialog bind:this={cropDialog} onphoto={(photo) => (src = photo)} />
