import { resolve } from 'node:path'
import { defineConfig } from '@playwright/test'

const isWindows = process.platform === 'win32'
const root = resolve(import.meta.dirname, '..')
const port = 8099

export default defineConfig({
  testDir: 'e2e',
  // The tests share one backend, with its log and its inventory.
  workers: 1,
  use: {
    baseURL: `http://localhost:${port}`,
    // Use the installed browser, so nothing is downloaded. On Windows that is Edge,
    // which shares its engine with WebView2.
    channel: isWindows ? 'msedge' : 'chrome',
  },
  webServer: {
    // Built by `wails3 task build:server`.
    command: `"${resolve(root, 'bin', isWindows ? 'pos-server.exe' : 'pos-server')}"`,
    url: `http://localhost:${port}/api/health`,
    env: {
      WAILS_SERVER_PORT: String(port),
      POS_DATA_DIR: resolve(root, 'bin', 'e2e-data'),
      // Out of the reach of the real apps, which may be open in this PC or in the others.
      POS_NETWORK_ADDRESS: '127.0.0.1:43799',
      POS_NO_UPDATES: '1',
    },
  },
})
