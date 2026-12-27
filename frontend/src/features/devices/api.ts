import type {
  DeviceInput,
  FindDeviceInput,
  NearbyDevice,
  NearbyResponse,
  NetworkResponse,
  PairingCodeInput,
  PairingCodeResponse,
  PairingInput,
} from '$contract'
import { getJson, request } from '$shared/api/client'

/** More than what the backend waits for another PC. */
const DEVICE_TIMEOUT_MS = 25_000

/** Windows waits for the user, who may be reading its question. */
const FIREWALL_TIMEOUT_MS = 5 * 60_000

export const getNetwork = () => getJson<NetworkResponse>('/api/network')

/** Returns the PCs that have the app open, and goes on looking for some seconds. */
export const getNearby = () => getJson<NearbyResponse>('/api/network/nearby')

/** Looks for a PC by its IP, for when a scan does not find it. */
export async function findDevice(address: string): Promise<NearbyDevice> {
  const input: FindDeviceInput = { address }
  return (await request('POST', '/api/network/nearby', input, DEVICE_TIMEOUT_MS)).json()
}

/** Asks Windows to let the other PCs connect with this one. The user may refuse. */
export async function openFirewall(): Promise<void> {
  await request('POST', '/api/network/firewall', undefined, FIREWALL_TIMEOUT_MS)
}

/** Makes another PC show a code. */
export async function startPairing(deviceId: string): Promise<void> {
  const input: PairingInput = { deviceId }
  await request('POST', '/api/network/pairing', input, DEVICE_TIMEOUT_MS)
}

/** Links this PC with the one that shows the code. It returns false if both have data, which have to be merged first. */
export async function enterPairingCode(code: string): Promise<boolean> {
  const input: PairingCodeInput = { code }
  const response = await request('POST', '/api/network/pairing/code', input, DEVICE_TIMEOUT_MS)
  return ((await response.json()) as PairingCodeResponse).isLinked
}

/** Forgets the code, or the merge that comes after it, in any of the two PCs. */
export async function cancelPairing(): Promise<void> {
  await request('DELETE', '/api/network/pairing')
}

export async function renameDevice(id: string, name: string): Promise<void> {
  const input: DeviceInput = { name }
  await request('PUT', `/api/network/devices/${id}`, input)
}

/** Takes a PC out of the network, which can be this one. It keeps its data. */
export async function removeDevice(id: string): Promise<void> {
  await request('DELETE', `/api/network/devices/${id}`)
}
