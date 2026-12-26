// The URL hash says which screen is open and its shareable state, as in
// `#/inventory?page=2`. Build those links with hrefTo.

let hash = $state(location.hash)
window.addEventListener('hashchange', () => (hash = location.hash))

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
