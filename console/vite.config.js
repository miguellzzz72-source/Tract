import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The Tract API serves the build under /app. In development `npm run dev` proxies the
// API paths to a local `tract start`, so the session cookie stays on one origin.
const api = 'http://127.0.0.1:5004'

export default defineConfig({
  plugins: [react()],
  base: '/app/',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
    // The page's CSP allows files of its own and nothing inline.
    assetsInlineLimit: 0,
    modulePreload: { polyfill: false },
  },
  server: {
    port: 5174,
    proxy: { '/console': api, '/reconciliation': api, '/billing': api, '/api-keys': api },
  },
})
