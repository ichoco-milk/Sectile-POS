import { spawn, type ChildProcess } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, rm } from 'node:fs/promises'
import { createServer, type AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { expect, test as base, type APIRequestContext, type Page } from '@playwright/test'
import type { NetworkResponse } from '../src/contract'

/** A PC with the app, which keeps its data while it is off. */
export type PC = {
  url: string
  /** The folder of its data. */
  dir: string
  request: APIRequestContext
  turnOn: () => Promise<void>
  turnOff: () => Promise<void>
}

type Fixtures = { networkAddress: string; first: PC; second: PC; secondPage: Page }

/**
 * For the tests that need two PCs, which are not that of the other tests. As they are really the same one, only the
 * first has the place where the PCs look for each other. So the second has to look for it, and not the other way around.
 */
export const test = base.extend<Fixtures>({
  networkAddress: async ({}, use) => use(`127.0.0.1:${await freePort()}`),
  first: async ({ playwright, networkAddress }, use, { config }) => {
    await usePC(playwright.request, config.webServer!.command, networkAddress, use)
  },
  second: async ({ playwright, networkAddress, first }, use, { config }) => {
    await expect(async () => expect((await networkOf(first)).isFindable).toBe(true)).toPass()
    await usePC(playwright.request, config.webServer!.command, networkAddress, use)
  },
  baseURL: async ({ first }, use) => use(first.url),
  secondPage: async ({ browser, second }, use) => {
    const context = await browser.newContext({ baseURL: second.url })
    await use(await context.newPage())
    await context.close()
  },
})

type RequestFactory = { newContext: (options: { baseURL: string }) => Promise<APIRequestContext> }

async function usePC(factory: RequestFactory, command: string, networkAddress: string, use: (pc: PC) => Promise<void>) {
  const dir = await mkdtemp(join(tmpdir(), 'pos-pc-'))
  const port = await freePort()
  const url = `http://localhost:${port}`
  const request = await factory.newContext({ baseURL: url })
  const env = {
    ...process.env,
    WAILS_SERVER_PORT: String(port),
    POS_DATA_DIR: dir,
    POS_NETWORK_ADDRESS: networkAddress,
    POS_NO_UPDATES: '1',
  }
  let app: ChildProcess | undefined
  async function turnOn() {
    // The command is a path between quotes.
    app = spawn(command.slice(1, -1), { env, stdio: 'ignore' })
    // Any answer is enough, because its database may be damaged.
    await expect(async () => void (await request.get('/api/health'))).toPass()
  }
  async function turnOff() {
    if (!app) return
    const exit = once(app, 'exit')
    app.kill('SIGINT')
    await exit
    app = undefined
  }
  await turnOn()
  await use({ url, dir, request, turnOn, turnOff })
  await turnOff()
  await request.dispose()
  await rm(dir, { recursive: true, maxRetries: 5 })
}

async function freePort(): Promise<number> {
  const server = createServer().listen(0)
  await once(server, 'listening')
  const { port } = server.address() as AddressInfo
  server.close()
  await once(server, 'close')
  return port
}

export const networkOf = async (pc: PC): Promise<NetworkResponse> => (await pc.request.get('/api/network')).json()

/** Does what the user does to make them share their data, and waits until they do. */
export async function linkPCs(first: PC, second: PC) {
  const send = (path: string, data: object) => second.request.post(path, { data })
  const found = await (await send('/api/network/nearby', { address: '127.0.0.1' })).json()
  await send('/api/network/pairing', { deviceId: found.id })
  const { pairingRequest } = await networkOf(first)
  await send('/api/network/pairing/code', { code: pairingRequest!.code })
  await waitUntilShared(first, second)
}

/** Waits until each one has what the other did. */
export async function waitUntilShared(...pcs: PC[]) {
  await expect(async () => {
    for (const pc of pcs) {
      const { devices, unsharedChanges } = await networkOf(pc)
      expect(unsharedChanges).toBe(0)
      expect(devices).toHaveLength(pcs.length)
      for (const device of devices) {
        expect(device).toMatchObject({ status: 'connected', changesToSend: 0, changesToReceive: 0 })
      }
    }
  }).toPass()
}
