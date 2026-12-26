import { fileURLToPath } from 'node:url'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'

const source = (path: string) => fileURLToPath(new URL(`./src/${path}`, import.meta.url))

export default defineConfig({
  server: { host: '127.0.0.1' },
  // Keep in step with `paths` in tsconfig.json: Vite does not apply those to the
  // imports of a .svelte file.
  resolve: {
    alias: {
      $contract: source('contract/index.ts'),
      $features: source('features'),
      $shared: source('shared'),
    },
  },
  plugins: [tailwindcss(), svelte()],
})
