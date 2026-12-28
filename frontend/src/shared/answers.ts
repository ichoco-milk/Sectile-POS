/**
 * For what is asked again and again, whose answers may come in another order. Call the function that it returns before
 * asking, and what that one returns when the answer comes: it is false if a later one was already here.
 */
export function newestAnswer(): () => () => boolean {
  let lastAsked = 0
  let lastShown = 0
  return () => {
    const request = ++lastAsked
    return () => {
      if (request < lastShown) return false
      lastShown = request
      return true
    }
  }
}
