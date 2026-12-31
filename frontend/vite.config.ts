import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  server: {
    // 5173 is used by another project. strictPort: fail instead of moving,
    // because the API only allows this exact origin.
    port: 15173,
    strictPort: true,
    // The browser talks only to Vite, so the refresh cookie is same-origin.
    proxy: { '/api': 'http://localhost:18080' },
  },
})
