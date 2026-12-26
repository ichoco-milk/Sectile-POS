<script lang="ts">
  import { ZoomIn, ZoomOut } from '@lucide/svelte'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { actionKeys, directionOf } from '$shared/keyboard/actions'
  import { register } from '$shared/keyboard/shortcuts'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import { initialCrop, moved, zoomed, type Crop } from './crop'
  import { drawCrop, PHOTO_SIDE, toDataUrl } from './photo'

  /** Receives the chosen square as a data URL. */
  let { onphoto }: { onphoto: (photo: string) => void } = $props()

  const t = $derived(i18n.t.inventory)

  const KEY_STEP = 0.05
  const ZOOM_STEP = 1.25

  let dialog: Dialog
  // It is also the result, so what the user sees is what they get.
  let canvas: HTMLCanvasElement
  let photo = $state.raw<ImageBitmap>()
  let crop = $state.raw<Crop>()

  /** Takes over the photo, and frees it when it closes. */
  export function open(chosen: ImageBitmap) {
    photo = chosen
    crop = initialCrop(chosen)
    dialog.open()
  }

  $effect(() => {
    if (photo && crop) drawCrop(canvas, photo, crop)
  })

  function move(right: number, down: number) {
    if (photo && crop) crop = moved(photo, crop, right, down)
  }

  function zoom(factor: number, x?: number, y?: number) {
    if (photo && crop) crop = zoomed(photo, crop, factor, x, y)
  }

  let last: { x: number; y: number } | undefined

  function onpointerdown(event: PointerEvent) {
    canvas.setPointerCapture(event.pointerId)
    last = { x: event.clientX, y: event.clientY }
  }

  function onpointermove({ clientX, clientY }: PointerEvent) {
    if (!last) return
    const { width } = canvas.getBoundingClientRect()
    move((clientX - last.x) / width, (clientY - last.y) / width)
    last = { x: clientX, y: clientY }
  }

  function onwheel(event: WheelEvent) {
    event.preventDefault()
    const { left, top, width } = canvas.getBoundingClientRect()
    zoom(Math.exp(-event.deltaY / 500), (event.clientX - left) / width, (event.clientY - top) / width)
  }

  const arrows = (element: HTMLElement) =>
    register({
      element,
      keys: actionKeys.move,
      label: i18n.t.keyboard.move,
      repeats: true,
      run: (key) => {
        const direction = directionOf(key)
        const step = direction === 'ArrowUp' || direction === 'ArrowLeft' ? -KEY_STEP : KEY_STEP
        if (direction === 'ArrowLeft' || direction === 'ArrowRight') move(step, 0)
        else move(0, step)
      },
    })

  function accept() {
    onphoto(toDataUrl(canvas))
    dialog.close()
  }

  function onclose() {
    photo?.close()
    photo = undefined
    last = undefined
  }
</script>

<Dialog bind:this={dialog} title={t.cropTitle} {onclose}>
  <p class="text-sm text-ink-muted">{t.cropHint}</p>
  <div class="relative mx-auto mt-3 aspect-square w-[min(100%,100dvh-16rem)]">
    <canvas
      bind:this={canvas}
      width={PHOTO_SIDE}
      height={PHOTO_SIDE}
      class="absolute inset-0 size-full cursor-grab touch-none rounded-lg shadow-card active:cursor-grabbing"
      {onpointerdown}
      {onpointermove}
      onpointerup={() => (last = undefined)}
      onpointercancel={() => (last = undefined)}
      {onwheel}
      {@attach arrows}
    ></canvas>
    <div class="absolute right-3 bottom-3 flex flex-col gap-2 [&>button]:shadow-card">
      <Button iconOnly="right" action="zoomIn" Icon={ZoomIn} label={t.zoomIn} onclick={() => zoom(ZOOM_STEP)} />
      <Button iconOnly="right" action="zoomOut" Icon={ZoomOut} label={t.zoomOut} onclick={() => zoom(1 / ZOOM_STEP)} />
    </div>
  </div>
  {#snippet actions()}
    <Button action="back" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    <Button primary isDefault label={t.usePhoto} onclick={accept} />
  {/snippet}
</Dialog>
