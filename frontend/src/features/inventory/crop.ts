/** The square of a photo that is shown, in pixels of the photo. */
export type Crop = { centerX: number; centerY: number; side: number }

type Size = { width: number; height: number }

/** How much closer than the whole width or height one can get. */
const MAX_ZOOM = 8

/** The biggest square that the photo fills, in its middle. */
export const initialCrop = ({ width, height }: Size): Crop => ({
  centerX: width / 2,
  centerY: height / 2,
  side: Math.min(width, height),
})

/** Moves the photo inside the square, by parts of its side. */
export const moved = (photo: Size, crop: Crop, right: number, down: number): Crop =>
  limited(photo, { ...crop, centerX: crop.centerX - right * crop.side, centerY: crop.centerY - down * crop.side })

/** Gets closer, or farther with less than 1. What is at that point of the square stays there. */
export function zoomed(photo: Size, crop: Crop, factor: number, x = 0.5, y = 0.5): Crop {
  const shortest = Math.min(photo.width, photo.height)
  // From afar the whole photo fits, with margins.
  const side = Math.min(Math.max(photo.width, photo.height), Math.max(shortest / MAX_ZOOM, crop.side / factor))
  return limited(photo, {
    side,
    centerX: crop.centerX + (x - 0.5) * (crop.side - side),
    centerY: crop.centerY + (y - 0.5) * (crop.side - side),
  })
}

/** Leaves no more margins than what the photo lacks to fill the square. */
const limited = ({ width, height }: Size, { centerX, centerY, side }: Crop): Crop => ({
  side,
  centerX: limitedCenter(centerX, width, side),
  centerY: limitedCenter(centerY, height, side),
})

const limitedCenter = (center: number, length: number, side: number) =>
  length <= side ? length / 2 : Math.min(length - side / 2, Math.max(side / 2, center))
