// The URL hash says which screen is open and its shareable state, as in
// `#/inventory?page=2`. Build those links with hrefTo.

let hash = $state(location.hash)
let isHeld = false
window.addEventListener('hashchange', () => {
  // Such as with the button of the mouse that goes back. Coming back here is another change, to the same screen.
  if (isHeld && location.hash !== hash) location.replace(hash || '#')
  else hash = location.hash
})

/** Stays in this screen until the function that it returns runs, for what must end before leaving. */
export function holdRoute(): () => void {
  isHeld = true
  return () => (isHeld = false)
}

const parts = $derived.by(() => {
  const [path, query] = hash.slice(1).split('?')
  return { path, params: new URLSearchParams(query) }
})

export const route = {
  get path() {
    return parts.path
  },
  get params() {
    return parts.params
  },
}
