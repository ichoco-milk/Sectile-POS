const STORAGE_KEY = 'pos.camera'

/** A camera of this PC. It stays on only between `start` and `stop`. */
export class Camera {
  stream = $state.raw<MediaStream>()
  /** The name of what failed, as the browser gives it. */
  error = $state<string>()
  /** The cameras that there are to choose from. */
  ids = $state.raw<string[]>([])
  #last = 0

  /** Turns on the camera that was used last or, without one, that of the system. */
  async start() {
    this.stop()
    this.error = undefined
    const request = ++this.#last
    try {
      const stream = await turnOn(localStorage.getItem(STORAGE_KEY))
      // It was closed, or changed, while it was turning on.
      if (request !== this.#last) return turnOff(stream)
      this.stream = stream
    } catch (error) {
      if (request !== this.#last) return
      this.error = error instanceof Error ? error.name : String(error)
    }
    // Also when it fails, since another one may work. Without permission they have no ID.
    const devices = (await navigator.mediaDevices?.enumerateDevices()) ?? []
    this.ids = devices.filter(({ kind, deviceId }) => kind === 'videoinput' && deviceId).map(({ deviceId }) => deviceId)
  }

  stop() {
    this.#last++
    if (this.stream) turnOff(this.stream)
    this.stream = undefined
  }

  /** Goes on to the next camera, which is remembered. */
  async startNext() {
    const current = this.stream?.getVideoTracks()[0]?.getSettings().deviceId ?? localStorage.getItem(STORAGE_KEY)
    localStorage.setItem(STORAGE_KEY, this.ids[(this.ids.indexOf(current ?? '') + 1) % this.ids.length])
    await this.start()
  }
}

async function turnOn(id: string | null): Promise<MediaStream> {
  const size = { width: { ideal: 1280 }, height: { ideal: 720 } }
  if (id) {
    try {
      // As a mere preference, the browser may ignore it.
      return await navigator.mediaDevices.getUserMedia({ video: { ...size, deviceId: { exact: id } } })
    } catch (error) {
      // It was unplugged.
      if (!(error instanceof Error) || error.name !== 'OverconstrainedError') throw error
    }
  }
  return navigator.mediaDevices.getUserMedia({ video: size })
}

const turnOff = (stream: MediaStream) => stream.getTracks().forEach((track) => track.stop())
