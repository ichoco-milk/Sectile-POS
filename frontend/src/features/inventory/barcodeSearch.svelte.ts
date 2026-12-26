import type { Product } from '$contract'
import { getPendingSites, getProductsByBarcode, matchBarcode } from './api'
import { shrinkPhoto } from './photo'

/** What the internet knows about a product. The sources are empty for what it does not know. */
export type Match = {
  name: string
  nameSource: string
  /** A data URL. */
  photo: string | null
  photoSource: string
}

type State =
  | { step: 'idle' }
  /** With the sites that did not answer yet. It has none while it looks in the inventory. */
  | { step: 'searching'; sites: string[] }
  | { step: 'taken'; product: Product }
  | { step: 'matched'; match: Match }
  | { step: 'failed'; error: unknown }

/**
 * Whether a text is written like the codes of products, and not like a name. A QR has a link, and a scanner may write
 * its `://` as `Ñ--`: see barcodes.go.
 */
export const looksLikeBarcode = (text: string) => /^(\d{8,14}|https?[:Ñ][/-]{2}\S+)$/i.test(text)

/** How often it asks which sites are pending. It is on this same PC, and most searches take less than a second. */
const PROGRESS_MS = 100

/** Finds what a barcode identifies. A new search replaces the one before. */
export class BarcodeSearch {
  state = $state.raw<State>({ step: 'idle' })
  #last = 0

  reset() {
    this.#last++
    this.state = { step: 'idle' }
  }

  /**
   * Looks for a barcode in the inventory. If no product has it, apart from the one being
   * edited, it goes on to the internet on its own, and calls `onmatch` with the result. Returns
   * the barcode as it is saved, unless another search took its place.
   */
  async start(scanned: string, productId: string | undefined, onmatch: (match: Match) => void) {
    const search = ++this.#last
    const update = (state: State) => {
      if (search === this.#last) this.state = state
      return search === this.#last
    }
    update({ step: 'searching', sites: [] })
    let barcode: string
    try {
      const found = await getProductsByBarcode(scanned)
      barcode = found.barcode
      const product = found.products.find(({ id }) => id !== productId)
      if (product) return update({ step: 'taken', product }) ? barcode : undefined
    } catch (error) {
      update({ step: 'failed', error })
      return undefined
    }
    let isSearching = true
    const end = (state: State) => {
      isSearching = false
      return update(state)
    }
    void findMatch(barcode).then(
      (match) => {
        if (end({ step: 'matched', match })) onmatch(match)
      },
      (error) => end({ step: 'failed', error }),
    )
    void this.#follow(barcode, (sites) => isSearching && update({ step: 'searching', sites }))
    return search === this.#last ? barcode : undefined
  }

  /** Tells which sites are pending until `update` returns false. */
  async #follow(barcode: string, update: (sites: string[]) => boolean) {
    // Without it, the search goes on the same.
    while (update(await getPendingSites(barcode).catch(() => []))) {
      await new Promise((resolve) => setTimeout(resolve, PROGRESS_MS))
    }
  }
}

async function findMatch(barcode: string): Promise<Match> {
  const { name, nameSource, imageUrl, imageSource } = await matchBarcode(barcode)
  const photo = imageUrl && (await readPhoto(imageUrl))
  return { name, nameSource, photo, photoSource: photo ? imageSource : '' }
}

/** Returns null if the browser cannot read it. */
async function readPhoto(url: string): Promise<string | null> {
  try {
    return await shrinkPhoto(await (await fetch(url)).blob())
  } catch {
    return null
  }
}
