const STORAGE_KEY = 'pos.developerMode'

let isOn = $state(localStorage.getItem(STORAGE_KEY) === 'on')

/** Whether the settings show the tools for whoever develops the app. */
export const developerMode = {
  get isOn() {
    return isOn
  },
  set isOn(value: boolean) {
    isOn = value
    localStorage.setItem(STORAGE_KEY, value ? 'on' : 'off')
  },
}
