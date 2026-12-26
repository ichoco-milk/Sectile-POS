<script lang="ts">
  import { Camera as CameraIcon } from '@lucide/svelte'
  import { onDestroy } from 'svelte'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import { Camera } from './camera.svelte'
  import { takePhoto } from './photo'

  /** Receives the photo as a data URL. */
  let { onphoto }: { onphoto: (photo: string) => void } = $props()

  const t = $derived(i18n.t.inventory)
  const id = $props.id()
  const camera = new Camera()

  let dialog: HTMLDialogElement
  let video: HTMLVideoElement

  export function open() {
    dialog.showModal()
    dialog.querySelector<HTMLElement>('[data-default]')?.focus()
    void camera.start()
  }

  function take() {
    // It may still be turning on.
    if (!camera.stream || !video.videoWidth) return
    onphoto(takePhoto(video))
    dialog.close()
  }

  $effect(() => {
    video.srcObject = camera.stream ?? null
  })
  onDestroy(() => camera.stop())
</script>

<dialog
  bind:this={dialog}
  onclose={() => camera.stop()}
  aria-labelledby={id}
  class="m-0 size-full max-h-none max-w-none bg-camera text-on-camera"
>
  <div class="flex h-full flex-col items-center justify-center gap-4 p-4">
    <h2 {id} class="text-xl font-bold">{t.cameraFrame}</h2>
    <!-- The square is exactly what the photo will show. -->
    <div
      class="flex size-[min(100dvw-2rem,100dvh-9rem)] shrink-0 items-center justify-center border-4 border-dashed border-on-camera"
    >
      {#if camera.error}
        <p role="alert" class="max-w-sm p-4 text-center font-semibold">
          {t.cameraErrors[camera.error] ?? t.cameraFailed}
        </p>
      {/if}
      <video
        bind:this={video}
        autoplay
        muted
        playsinline
        hidden={!!camera.error}
        class="size-full object-cover"
      ></video>
    </div>
    <div class="flex flex-wrap justify-center gap-2 text-ink">
      <Button action="back" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
      {#if camera.ids.length > 1}
        <Button digit="4" label={t.otherCamera} onclick={() => camera.startNext()} />
      {/if}
      <Button primary isDefault Icon={CameraIcon} label={t.takePhoto} onclick={take} />
    </div>
  </div>
</dialog>
