import { es, type Messages } from './es'

// To add a language, create its folder next to es and list it here.
const languages = {
  es: { name: 'Español', messages: es },
} satisfies Record<string, { name: string; messages: Messages }>

export type Language = keyof typeof languages

const STORAGE_KEY = 'pos.language'
const DEFAULT_LANGUAGE: Language = 'es'

export const languageOptions = Object.entries(languages).map(([value, { name }]) => ({
  value: value as Language,
  label: name,
}))

function savedLanguage(): Language {
  const saved = localStorage.getItem(STORAGE_KEY)
  return saved !== null && Object.hasOwn(languages, saved) ? (saved as Language) : DEFAULT_LANGUAGE
}

class I18n {
  #language = $state(savedLanguage())
  readonly t: Messages = $derived(languages[this.#language].messages)

  constructor() {
    document.documentElement.lang = this.#language
  }

  get language() {
    return this.#language
  }

  set language(language: Language) {
    this.#language = language
    document.documentElement.lang = language
    localStorage.setItem(STORAGE_KEY, language)
  }
}

export const i18n = new I18n()
