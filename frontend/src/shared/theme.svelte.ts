export type Theme = 'light' | 'dark'

// The script in index.html reads this key and sets data-theme before the first
// paint, so this module only has to continue from there.
const STORAGE_KEY = 'pos.theme'

let current = $state<Theme>(document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light')

export const theme = {
  get current() {
    return current
  },
  set current(value: Theme) {
    current = value
    document.documentElement.dataset.theme = value
    localStorage.setItem(STORAGE_KEY, value)
  },
}
