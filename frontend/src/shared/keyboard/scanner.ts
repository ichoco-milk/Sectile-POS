/**
 * A barcode scanner is a keyboard that writes a whole code at once, faster than any person, and
 * ends with Enter. Each of its keys comes this soon after the one before.
 */
export const SCANNER_GAP_MS = 50

/** From this many characters on, they are a scan. */
export const SCAN_LENGTH = 3

/**
 * Runs with each code that is scanned, wherever the focus is, even in a dialog unless `inDialogs` is false. The field that
 * had the focus stays as it was, and the Enter of the scanner does nothing else. It returns the
 * function that stops it.
 */
export function onScan(run: (code: string) => void, { inDialogs = true } = {}): () => void {
  let code = ''
  let lastAt = -Infinity
  let undo = () => {}

  function onkeydown(event: KeyboardEvent) {
    // What it writes is then as if nobody listened.
    if (!inDialogs && document.querySelector('dialog:modal')) return
    // It is held for the capitals of a code.
    if (event.key === 'Shift') return
    const isSoon = event.timeStamp - lastAt < SCANNER_GAP_MS
    const { key, repeat, ctrlKey, altKey, metaKey } = event
    if (key.length === 1 && !repeat && !ctrlKey && !altKey && !metaKey) {
      if (!isSoon) code = ''
      // Also right after another code, since a scanner with memory sends many in a row.
      if (code === '') undo = remember(event.target)
      code += key
      lastAt = event.timeStamp
    } else if (key === 'Enter' && isSoon && (code === '' || code.length >= SCAN_LENGTH)) {
      event.preventDefault()
      event.stopImmediatePropagation()
      const scanned = code
      code = ''
      // Without a code it is the second Enter of a scanner that ends with two.
      lastAt = event.timeStamp
      if (scanned) {
        undo()
        run(scanned)
      }
    } else {
      code = ''
      lastAt = -Infinity
    }
  }

  // Before anything else sees the keys.
  window.addEventListener('keydown', onkeydown, { capture: true })
  return () => window.removeEventListener('keydown', onkeydown, { capture: true })
}

/** Returns the function that leaves a field as it is now. */
function remember(target: EventTarget | null): () => void {
  if (!(target instanceof HTMLInputElement) || target.type !== 'text') return () => {}
  const { value, selectionStart, selectionEnd } = target
  return () => {
    target.value = value
    target.setSelectionRange(selectionStart, selectionEnd)
    target.dispatchEvent(new Event('input', { bubbles: true }))
  }
}
