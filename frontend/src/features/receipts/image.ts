/** What a printer of receipts of 80 mm has across, in dots. More would not be seen. */
const MAX_WIDTH = 576
const MAX_HEIGHT = 576
const QUALITY = 0.9
/** The backend takes 128 KB (internal/receipts), and base64 makes it a third larger. */
const MAX_URL_CHARS = 170_000

/** Makes an image small enough to be kept with the settings, as a data URL. It fails if the file is not an image. */
export async function shrinkImage(file: Blob): Promise<string> {
  const image = await createImageBitmap(file)
  try {
    let scale = Math.min(1, MAX_WIDTH / image.width, MAX_HEIGHT / image.height)
    for (;;) {
      const url = draw(image, scale)
      if (url.length <= MAX_URL_CHARS) return url
      scale *= 0.8
    }
  } finally {
    image.close()
  }
}

/** A browser that cannot write WebP gives PNG instead, which is valid too. */
function draw(image: ImageBitmap, scale: number): string {
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(image.width * scale))
  canvas.height = Math.max(1, Math.round(image.height * scale))
  const context = canvas.getContext('2d')!
  context.imageSmoothingQuality = 'high'
  context.drawImage(image, 0, 0, canvas.width, canvas.height)
  return canvas.toDataURL('image/webp', QUALITY)
}
