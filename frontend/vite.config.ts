import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import wails from '@wailsio/runtime/plugins/vite'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react(), tailwindcss(), wails('./bindings')],
  resolve: {
    alias: {
      '@bindings': path.resolve(__dirname, './bindings/trackpf/internal'),
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    // `make dev` points the Wails window at this server via FRONTEND_DEVSERVER_URL.
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  build: {
    // Embedded into the Go binary by main.go (//go:embed all:frontend/dist).
    outDir: 'dist',
    emptyOutDir: true,
    // Loaded from disk inside the app, not over a network.
    chunkSizeWarningLimit: 2000,
  },
})
