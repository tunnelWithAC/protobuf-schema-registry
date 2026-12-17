import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vitest/config'

// In development the UI talks to a locally running registry (`make up`), proxied
// so the browser sees one origin — the same shape nginx gives the container build.
const registry = process.env.PSR_REGISTRY ?? 'http://localhost:8080'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/v1': registry,
      '/healthz': registry,
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    css: false,
  },
})
