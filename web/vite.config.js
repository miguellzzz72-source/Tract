import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The app is served by the Tract API under /studio, so every asset URL is
// prefixed accordingly. In development, `npm run dev` proxies the API paths to a
// locally running `tract start` so the editor talks to a real ledger.
export default defineConfig({
  plugins: [react()],
  base: '/studio/',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
  },
  server: {
    port: 5173,
    proxy: {
      '/workflows': 'http://127.0.0.1:5004',
      '/workflow-runs': 'http://127.0.0.1:5004',
      '/workflow-activities': 'http://127.0.0.1:5004',
    },
  },
})
