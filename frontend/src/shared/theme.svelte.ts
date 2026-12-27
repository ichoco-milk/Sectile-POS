export type Theme = 'light' | 'dark'

// The script in index.html reads this key and sets data-theme before the first
// paint, so this module only has to continue from there.
const STORAGE_KEY = 'pos.theme'

const system = window.matchMedia('(prefers-color-scheme: dark)')
const systemTheme = (): Theme => (system.matches ? 'dark' : 'light')

/** What the user chose, or undefined to follow Windows. */
let chosen = $state(readChosen())
let windows = $state(systemTheme())

function readChosen(): Theme | undefined {
  const saved = localStorage.getItem(STORAGE_KEY)
  return saved === 'light' || saved === 'dark' ? saved : undefined
}

system.addEventListener('change', () => {
  windows = systemTheme()
  show()
})

const show = () => (document.documentElement.dataset.theme = theme.current)

export const theme = {
  get current(): Theme {
    return chosen ?? windows
  },
  get isAutomatic() {
    return chosen === undefined
  },
  /** Goes on to the next option: automatic, the other one, that of Windows. So the first press always changes something. */
  next() {
    const other = windows === 'light' ? 'dark' : 'light'
    if (chosen === undefined) chosen = other
    else chosen = chosen === other ? windows : undefined
    if (chosen) localStorage.setItem(STORAGE_KEY, chosen)
    else localStorage.removeItem(STORAGE_KEY)
    show()
  },
}
