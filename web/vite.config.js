import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

const target = 'http://127.0.0.1:8787'
export default defineConfig({
  plugins: [svelte()],
  build: { assetsInlineLimit: 0 },
  server: { proxy: { '/api': target, '/poster': target } },
})
