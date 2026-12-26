let isFound = $state(false)

/** Whether the backend could not read some of the data of this PC. It lasts until they are repaired, or recovered from a copy. */
export const damage = {
  get isFound() {
    return isFound
  },
  note: () => (isFound = true),
  forget: () => (isFound = false),
}
