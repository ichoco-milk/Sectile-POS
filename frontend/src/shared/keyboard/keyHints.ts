/** Long enough not to flash with Ctrl + C or Ctrl + 5. */
const DELAY_MS = 250

let timer: number | undefined

/** While Ctrl is held alone, the buttons without room for their key show it. */
export function showKeysOnControl(event: KeyboardEvent) {
  if (event.key === 'Control' && event.repeat) return
  hideKeys()
  if (event.key === 'Control') {
    timer = window.setTimeout(() => (document.documentElement.dataset.showsKeys = ''), DELAY_MS)
  }
}

export function hideKeys() {
  window.clearTimeout(timer)
  delete document.documentElement.dataset.showsKeys
}
