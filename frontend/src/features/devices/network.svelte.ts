import { untrack } from 'svelte'
import type { Device, NetworkResponse } from '$contract'
import { newestAnswer } from '$shared/answers'
import { i18n } from '$shared/i18n/i18n.svelte'
import { poll } from '$shared/poll'
import { getNetwork } from './api'

const POLL_MS = 2000

let current = $state.raw<NetworkResponse>()
const ask = newestAnswer()

const missing = $derived(current?.devices.filter(({ isThis, status }) => !isThis && status !== 'connected') ?? [])

function describe(devices: Device[]): { names: string; count: number } | null {
  if (devices.length === 0) return null
  const names = new Intl.ListFormat(i18n.language).format(devices.map(({ name }) => name))
  return { names, count: devices.length }
}

/** What this PC knows of the others that share its data. */
export const network = {
  /** Undefined until the backend answers. */
  get current() {
    return current
  },
  /** The PCs that do not get now what is done here, as in "Caja 2 y Caja 3". Null if they all do. */
  get missing() {
    return describe(missing)
  },
  /** Those that are missing, without counting one of them. */
  missingBesides: (id: string) => describe(missing.filter((device) => device.id !== id)),
  /** The name of a PC, which may no longer be in the network. */
  nameOf(id: string): string {
    const known = [...(current?.devices ?? []), ...(current?.formerDevices ?? [])]
    return known.find((device) => device.id === id)?.name ?? i18n.t.devices.unknownDevice
  },
  async refresh() {
    const isNewest = ask()
    // If it fails, the last answer is still the best one.
    const answer = await getNetwork().catch(() => undefined)
    if (answer && isNewest()) current = answer
  },
}

/** Keeps the network up to date until the function that it returns is called. */
export function watchNetwork() {
  const stop = poll(network.refresh, POLL_MS)
  // The timers of a window that is minimized go much slower, and it may be back because there is a code to see.
  const refreshIfVisible = () => {
    if (!document.hidden) void network.refresh()
  }
  document.addEventListener('visibilitychange', refreshIfVisible)
  return () => {
    stop()
    document.removeEventListener('visibilitychange', refreshIfVisible)
  }
}

/** Runs each time that something comes from another PC, while the component that calls it is on the screen. */
export function onArrival(run: () => void) {
  let seen: number | undefined
  $effect(() => {
    const arrivals = current?.arrivals
    if (arrivals === undefined || arrivals === seen) return
    const isFirst = seen === undefined
    seen = arrivals
    if (!isFirst) untrack(run)
  })
}
