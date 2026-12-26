/** Runs something now, and again some time after it ends, until the function that it returns is called. */
export function poll(run: () => Promise<void>, everyMs: number): () => void {
  let timer: number | undefined
  let isOver = false
  async function runAndWait() {
    await run()
    if (!isOver) timer = window.setTimeout(runAndWait, everyMs)
  }
  void runAndWait()
  return () => {
    isOver = true
    window.clearTimeout(timer)
  }
}
