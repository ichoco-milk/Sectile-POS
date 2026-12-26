import type { Crop } from './crop'

/** The biggest side of a saved photo. */
export const PHOTO_SIDE = 512
/** At this size, 0.85 looks the same and weighs a third more. */
const QUALITY = 0.75

/**
 * Makes a photo small enough for the grid, since those of a phone weigh several
 * megabytes. It returns a data URL, and fails if the file is not an image.
 */
export async function shrinkPhoto(file: Blob): Promise<string> {
  const image = await createImageBitmap(file)
  const photo = draw(image, 0, 0, image.width, image.height)
  image.close()
  return photo
}

/** Returns the square in the middle of what the camera shows, as a data URL. */
export function takePhoto(video: HTMLVideoElement): string {
  const { videoWidth, videoHeight } = video
  const side = Math.min(videoWidth, videoHeight)
  return draw(video, (videoWidth - side) / 2, (videoHeight - side) / 2, side, side)
}

/** Draws a part of an image, not larger than PHOTO_SIDE. */
function draw(source: CanvasImageSource, x: number, y: number, width: number, height: number): string {
  const scale = Math.min(1, PHOTO_SIDE / Math.max(width, height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(width * scale))
  canvas.height = Math.max(1, Math.round(height * scale))
  canvas.getContext('2d')!.drawImage(source, x, y, width, height, 0, 0, canvas.width, canvas.height)
  return toDataUrl(canvas)
}

/** Fills a square canvas with a part of a photo. What the photo lacks is white. */
export function drawCrop(canvas: HTMLCanvasElement, photo: ImageBitmap, { centerX, centerY, side }: Crop) {
  const context = canvas.getContext('2d')!
  const scale = canvas.width / side
  context.fillStyle = 'white'
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.imageSmoothingQuality = 'high'
  context.drawImage(
    photo,
    canvas.width / 2 - centerX * scale,
    canvas.height / 2 - centerY * scale,
    photo.width * scale,
    photo.height * scale,
  )
}

/** A browser that cannot write WebP gives PNG instead, which is valid too. */
export const toDataUrl = (canvas: HTMLCanvasElement) => canvas.toDataURL('image/webp', QUALITY)

/** The content of a data URL, as the API expects it. */
export const base64Of = (dataUrl: string) => dataUrl.slice(dataUrl.indexOf(',') + 1)
